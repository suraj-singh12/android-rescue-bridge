"""Durable workspace transfer records and descriptor-relative local paths."""
from __future__ import annotations

import fcntl
import hashlib
import json
import os
import re
import sqlite3
import stat
import time
import unicodedata
import uuid
from contextlib import closing, contextmanager
from pathlib import Path

ACTIVE = ("queued", "preparing", "copying", "checking")
RECOVERABLE = ("interrupted", "partial", "failed", "cancelled")
DIR_FLAGS = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW
PULL_USAGE = 'pull "exact phone file" "absolute Mac directory/"'
# Two literal quoted arguments. Text is never handed to a command interpreter.
PULL = re.compile(r"""pull[ \t]+(["'])([^\r\n]+?)\1[ \t]+(["'])([^\r\n]+?)\3""")
CASE_IDENTITY = {
    "ro.serialno": "ro_serialno",
    "ro.build.fingerprint": "build_fingerprint",
    "ro.product.model": "model",
}


def parse_pull(line):
    match = PULL.fullmatch(line) if isinstance(line, str) else None
    if not match or match[1] in match[2] or match[3] in match[4]:
        raise ValueError("Use " + PULL_USAGE)
    source, destination = match[2], match[4]
    if not destination.endswith("/") or not destination.startswith(("/", "~/")):
        raise ValueError("Choose an absolute Mac directory ending in /")
    return source, destination


def directory_path(raw):
    if not isinstance(raw, str) or "\0" in raw or any(x in {".", ".."} for x in raw.split("/")):
        raise ValueError("Choose a directory without traversal components")
    path = Path(os.path.expanduser(raw))
    if not path.is_absolute() or path == Path("/"):
        raise ValueError("Choose an absolute destination directory below /")
    return path


@contextmanager
def open_dir(path, *, create=False):
    """Pin each directory without following a symlink, including ancestors."""
    if not path.is_absolute() or ".." in path.parts:
        raise ValueError("Unsafe local directory path")
    fd = os.open("/", DIR_FLAGS)
    try:
        for component in path.parts[1:]:
            if create:
                try:
                    os.mkdir(component, mode=0o700, dir_fd=fd)
                except FileExistsError:
                    pass
            next_fd = os.open(component, DIR_FLAGS, dir_fd=fd)
            os.close(fd)
            fd = next_fd
        yield fd
    finally:
        os.close(fd)


@contextmanager
def destination_dir(root, identity, relative=Path(), *, create=False):
    if relative.is_absolute() or ".." in relative.parts:
        raise ValueError("Unsafe case-relative destination")
    with open_dir(root) as root_fd:
        if inode(os.fstat(root_fd)) != identity:
            raise OSError("The reviewed destination moved or was replaced")
        fd = os.dup(root_fd)
        try:
            for component in relative.parts:
                if create:
                    try:
                        os.mkdir(component, mode=0o700, dir_fd=fd)
                        os.fsync(fd)
                    except FileExistsError:
                        pass
                child = os.open(component, DIR_FLAGS, dir_fd=fd)
                os.close(fd)
                fd = child
            yield fd
        finally:
            os.close(fd)


def inode(st):
    return [st.st_dev, st.st_ino]


def directory_identity(path, *, create=False):
    with open_dir(path, create=create) as fd:
        return inode(os.fstat(fd))


def name_key(text):
    return unicodedata.normalize("NFD", str(text)).casefold()


def lstat_at(fd, name):
    try:
        return os.stat(name, dir_fd=fd, follow_symlinks=False)
    except FileNotFoundError:
        return None


def receipt_at(fd, name):
    file_fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=fd)
    with os.fdopen(file_fd, "rb") as source:
        before = os.fstat(source.fileno())
        if not stat.S_ISREG(before.st_mode):
            raise OSError("The destination is not a regular file")
        digest = hashlib.sha256()
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
        after = os.fstat(source.fileno())
    current = lstat_at(fd, name)
    if (not current or inode(current) != inode(after)
            or (before.st_size, before.st_mtime_ns, before.st_ctime_ns)
            != (after.st_size, after.st_mtime_ns, after.st_ctime_ns)):
        raise OSError("The saved file changed during verification")
    return {"size": after.st_size, "sha256": digest.hexdigest(), "inode": inode(after)}


def matches(receipt, expected):
    return bool(receipt and expected and receipt["size"] == expected.get("size")
                and receipt["sha256"] == expected.get("sha256"))


def file_receipt(fd, name):
    try:
        return receipt_at(fd, name)
    except OSError:
        return None


def encode(data):
    return json.dumps(data, ensure_ascii=True, separators=(",", ":"))


class TransferStore:
    def __init__(self, path):
        self.path = path
        path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        os.close(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_NOFOLLOW, 0o600))
        with closing(sqlite3.connect(self.path)) as db:
            db.execute("PRAGMA journal_mode=WAL")
        with self.db() as db:
            db.executescript("""
                CREATE TABLE IF NOT EXISTS jobs (
                    id TEXT PRIMARY KEY, scope TEXT NOT NULL, created REAL NOT NULL,
                    destination_key TEXT NOT NULL, mode TEXT NOT NULL, tab TEXT
                );
                CREATE UNIQUE INDEX IF NOT EXISTS exact_destination
                    ON jobs(destination_key) WHERE mode='mac';
                CREATE TABLE IF NOT EXISTS attempts (
                    job TEXT NOT NULL REFERENCES jobs(id), number INTEGER NOT NULL,
                    operation TEXT NOT NULL UNIQUE, generation INTEGER NOT NULL,
                    state TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '',
                    started REAL NOT NULL, ended REAL, PRIMARY KEY(job,number)
                );
                CREATE TABLE IF NOT EXISTS files (
                    job TEXT NOT NULL REFERENCES jobs(id), seq INTEGER NOT NULL,
                    spec TEXT NOT NULL, current TEXT, publication TEXT,
                    status TEXT NOT NULL DEFAULT 'pending', PRIMARY KEY(job,seq)
                );
                CREATE TABLE IF NOT EXISTS outcomes (
                    job TEXT NOT NULL, number INTEGER NOT NULL, seq INTEGER NOT NULL,
                    result TEXT NOT NULL, status TEXT NOT NULL, PRIMARY KEY(job,number,seq),
                    FOREIGN KEY(job,number) REFERENCES attempts(job,number)
                );
                CREATE INDEX IF NOT EXISTS transfer_file_status ON files(job,status);
                CREATE INDEX IF NOT EXISTS transfer_outcome_status ON outcomes(job,number,status);
            """)

    @contextmanager
    def db(self, *, write=False):
        with closing(sqlite3.connect(self.path, timeout=10)) as db:
            db.row_factory = sqlite3.Row
            db.execute("PRAGMA foreign_keys=ON")
            db.execute("PRAGMA synchronous=FULL")
            with db:
                db.execute("BEGIN IMMEDIATE" if write else "BEGIN")
                yield db

    def lock(self, name):
        path = self.path.parent / (name + ".lock")
        lock = os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_NOFOLLOW, 0o600), "a")
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BaseException:
            lock.close()
            raise
        return lock

    def spec(self, job):
        with self.db() as db:
            row = db.execute("SELECT scope FROM jobs WHERE id=?", (job,)).fetchone()
        return json.loads(row["scope"]) if row else None

    def _reserve_attempt(self, db, job, generation, number):
        op = uuid.uuid4().hex[:12]
        db.execute("INSERT INTO attempts(job,number,operation,generation,state,started) VALUES(?,?,?,?,?,?)",
                   (job, number, op, generation, "queued", time.time()))
        return op

    def start(self, job, scope, files, generation, prepare_destination):
        with self.db(write=True) as db:
            prior = db.execute("SELECT operation FROM attempts WHERE job=? AND number=1", (job,)).fetchone()
            if prior:
                return prior["operation"], False
            scope["destination_key"] = prepare_destination(scope)
            try:
                db.execute("INSERT INTO jobs VALUES(?,?,?,?,?,?)",
                           (job, encode(scope), time.time(), scope["destination_key"], scope["mode"], scope.get("tab")))
            except sqlite3.IntegrityError as exc:
                raise ValueError("This exact destination is already reserved by a transfer") from exc
            db.executemany("INSERT INTO files(job,seq,spec) VALUES(?,?,?)",
                           ((job, i, encode(item)) for i, item in enumerate(files)))
            return self._reserve_attempt(db, job, generation, 1), True

    def retry(self, job, generation, *, available):
        with self.db(write=True) as db:
            latest = db.execute("SELECT * FROM attempts WHERE job=? ORDER BY number DESC LIMIT 1", (job,)).fetchone()
            if not latest or latest["state"] not in RECOVERABLE:
                raise ValueError("Only an ended incomplete transfer can be resumed")
            available()
            number = latest["number"] + 1
            return self._reserve_attempt(db, job, generation, number), number

    def set_attempt(self, job, number, state, detail=""):
        with self.db(write=True) as db:
            db.execute("UPDATE attempts SET state=?,detail=?,ended=? WHERE job=? AND number=? AND ended IS NULL",
                       (state, detail, None if state in ACTIVE else time.time(), job, number))

    def outstanding(self):
        with self.db() as db:
            return list(db.execute("SELECT * FROM attempts WHERE ended IS NULL"))

    def settle_cancelled(self, operation, detail):
        with self.db(write=True) as db:
            db.execute("UPDATE attempts SET state='cancelled',detail=? WHERE operation=? AND state='interrupted'",
                       (detail, operation))

    @staticmethod
    def file_record(row):
        return {"seq": row["seq"], "spec": json.loads(row["spec"]),
                "current": json.loads(row["current"] or "null"),
                "publication": json.loads(row["publication"] or "null")}

    def file_row(self, job, seq):
        with self.db() as db:
            row = db.execute("SELECT * FROM files WHERE job=? AND seq=?", (job, seq)).fetchone()
            if row is None:
                raise ValueError("Unknown transfer file")
            return self.file_record(row)

    def file_rows(self, job):
        return list(self.iter_file_rows(job))

    def iter_file_rows(self, job, *, staged_only=False):
        after = -1
        while True:
            where = " AND publication IS NOT NULL" if staged_only else ""
            with self.db() as db:
                page = list(db.execute(f"SELECT * FROM files WHERE job=? AND seq>?{where} ORDER BY seq LIMIT 100",
                                       (job, after)))
            if not page:
                return
            for row in page:
                yield self.file_record(row)
            after = page[-1]["seq"]

    def publication(self, job, seq, reservation):
        with self.db(write=True) as db:
            db.execute("UPDATE files SET publication=? WHERE job=? AND seq=?",
                       (encode(reservation) if reservation else None, job, seq))

    def outcome(self, job, number, seq, result, *, keep_stage=False):
        with self.db(write=True) as db:
            if keep_stage:
                db.execute("UPDATE files SET current=?,status=? WHERE job=? AND seq=?",
                           (encode(result), result["status"], job, seq))
            else:
                db.execute("UPDATE files SET current=?,status=?,publication=NULL WHERE job=? AND seq=?",
                           (encode(result), result["status"], job, seq))
            db.execute("INSERT OR REPLACE INTO outcomes VALUES(?,?,?,?,?)", (job, number, seq, encode(result), result["status"]))

    @staticmethod
    def counts(results):
        return {key: results.get(key, 0) for key in ("copied", "reused", "failed", "pending")}

    def job_page(self, job, section, offset=0, attempt=None):
        if offset < 0 or section not in {"files", "saved", "failed", "pending", "attempt", "exclusions", "coverage"}:
            raise ValueError("Invalid transfer page")
        if section in {"exclusions", "coverage"}:
            scope = self.spec(job)
            if scope is None:
                raise ValueError("Unknown transfer")
            rows = scope.get(section, [])
            return {"rows": rows[offset:offset + 50], "offset": offset, "total": len(rows)}
        with self.db() as db:
            if section == "attempt":
                if not db.execute("SELECT 1 FROM attempts WHERE job=? AND number=?", (job, attempt)).fetchone():
                    raise ValueError("Unknown transfer attempt")
                source = "files AS f JOIN outcomes AS o USING (job,seq) WHERE f.job=? AND o.number=?"
                arguments, columns = (job, attempt), "f.seq,f.spec,o.result AS current"
            else:
                status_filter = {"saved": " AND status IN ('copied','reused')", "failed": " AND status='failed'",
                                 "pending": " AND status='pending'"}
                source = "files WHERE job=?" + status_filter.get(section, "")
                arguments, columns = (job,), "seq,spec,current"
            total = db.execute(f"SELECT COUNT(*) FROM {source}", arguments).fetchone()[0]
            rows = [{"seq": row["seq"], **json.loads(row["spec"]),
                     "result": json.loads(row["current"] or '{"status":"pending"}')}
                    for row in db.execute(
                        f"SELECT {columns} FROM {source} ORDER BY seq LIMIT 50 OFFSET ?", (*arguments, offset))]
        return {"rows": rows, "offset": offset, "total": total}

    def job(self, job, *, include_files=True, compact=False, listing=False):
        with self.db() as db:
            row = db.execute("SELECT * FROM jobs WHERE id=?", (job,)).fetchone()
            if not row:
                raise ValueError("Unknown transfer")
            scope = json.loads(row["scope"])
            current = self.counts(dict(db.execute("SELECT status,COUNT(*) FROM files WHERE job=? GROUP BY status", (job,))))
            total = sum(current.values())
            order = "DESC LIMIT 1" if listing else "ASC"
            attempts = [dict(a) for a in db.execute(f"SELECT * FROM attempts WHERE job=? ORDER BY number {order}", (job,))]
            for attempt in attempts:
                key = (job, attempt["number"])
                counts = self.counts(dict(db.execute(
                    "SELECT status,COUNT(*) FROM outcomes WHERE job=? AND number=? GROUP BY status", key)))
                counts["pending"] += total - sum(counts.values())
                attempt["counts"] = counts
                if include_files:
                    attempt["outcomes"] = [{"seq": r["seq"], **json.loads(r["result"])} for r in db.execute(
                        "SELECT seq,result FROM outcomes WHERE job=? AND number=? ORDER BY seq", key)]
            files = [{"seq": f["seq"], **json.loads(f["spec"]), "result": json.loads(f["current"] or '{"status":"pending"}')}
                     for f in db.execute("SELECT seq,spec,current FROM files WHERE job=? ORDER BY seq", (job,))] if include_files else None
            verification = None
            if compact and not listing and attempts[-1]["state"] not in ACTIVE:
                verification = {}
                for entry in db.execute("SELECT current FROM files WHERE job=? AND current IS NOT NULL", (job,)):
                    result = json.loads(entry["current"])
                    for key in (result.get("comparison"), result.get("local_integrity")):
                        if key:
                            verification[key] = verification.get(key, 0) + 1
        payload = {
            "id": job, "scope": scope, "created": row["created"], "attempts": attempts,
            "state": attempts[-1]["state"], "unique_saved": current["copied"] + current["reused"],
            "failed": current["failed"], "pending": current["pending"], "excluded": len(scope["exclusions"]),
        }
        if include_files:
            payload["files"] = files
        if compact:
            payload["scope"] = {key: scope[key] for key in ("mode", "device", "identity", "destination", "partial")}
            payload["coverage"] = len(scope.get("coverage", []))
            payload["verification"] = verification
        return payload

    def list(self, *, compact=False):
        with self.db() as db:
            ids = [row["id"] for row in db.execute("SELECT id FROM jobs ORDER BY created DESC LIMIT 50")]
        return [self.job(job, include_files=False, compact=compact, listing=compact) for job in ids]
