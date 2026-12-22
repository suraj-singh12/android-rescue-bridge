"""Isolated acquisition worker invoked by the operator application.

The graphical application intentionally does not run large blocking acquisition
passes in its UI thread. Each invocation of this module is an independent
process that can be cancelled by the operation engine without affecting others.
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path
import posixpath
import signal
import sys
from typing import Dict

from .backend import close_context, finalize_context, prepare_context


CATEGORY_EXTENSIONS = {
    "photos": "IMAGE_EXTENSIONS",
    "videos": "VIDEO_EXTENSIONS",
    "audio": "AUDIO_EXTENSIONS",
    "documents": "DOCUMENT_EXTENSIONS",
    "backups": "BACKUP_ARCHIVE_EXTENSIONS",
}
NAMED_CATEGORIES = {
    "downloads": ["Download", "Downloads"],
    "app-media": ["Android/media", "WhatsApp", "Telegram", "Signal", "Viber", "LINE", "Kik", "WeChat"],
}


def parse_args(argv=None):
    parser = argparse.ArgumentParser(description="Android Rescue isolated worker")
    parser.add_argument("--serial")
    parser.add_argument("--reviewed", help=argparse.SUPPRESS)
    parser.add_argument("--result", help=argparse.SUPPRESS)
    parser.add_argument("--authorized", action="store_true", help="Confirm the operator explicitly authorized this selected operation")
    parser.add_argument("--action", choices=["auto", "fetch", "apks", "appdata", "providers", "metadata", "bugreport", "hash"] + sorted(CATEGORY_EXTENSIONS) + sorted(NAMED_CATEGORIES))
    parser.add_argument("--remote", action="append", help="Remote file/folder for fetch; may be repeated")
    parser.add_argument("--remote-list", help="JSON file containing targeted remote paths; removed after reading")
    parser.add_argument("--output", default="~/AndroidRescue")
    parser.add_argument("--case-name")
    parser.add_argument("--resume")
    parser.add_argument("--force-resume", action="store_true")
    parser.add_argument("--apk-mode", choices=["none", "third-party", "all"], default="all")
    parser.add_argument("--pull-timeout", type=int, default=3600)
    parser.add_argument("--no-debuggable-data", action="store_true")
    parser.add_argument("--no-providers", action="store_true")
    parser.add_argument("--no-bugreport", action="store_true")
    parser.add_argument("--no-hash", action="store_true")
    args = parser.parse_args(argv)
    if not args.reviewed and (not args.serial or not args.action):
        parser.error("--serial and --action are required for compatibility worker commands")
    if args.reviewed and (not args.result or args.action):
        parser.error("A reviewed operation needs a results path")
    return args


def run(args) -> int:
    signal.signal(signal.SIGTERM, lambda signum, frame: (_ for _ in ()).throw(KeyboardInterrupt()))
    if args.reviewed:
        from .advanced_worker import execute
        request = Path(args.reviewed)
        scope = json.loads(request.read_text(encoding="utf-8"))
        request.unlink()
        if scope["action"] in ("send", "install"):
            from .outbound_worker import execute
            return execute(scope, args.serial, Path(args.result))
        return execute(scope, args.serial, Path(args.result), args.pull_timeout)
    if args.remote_list:
        list_path = Path(args.remote_list)
        try:
            listed = json.loads(list_path.read_text(encoding="utf-8"))
            args.remote = list(args.remote or []) + [str(x) for x in listed]
        finally:
            try:
                approved_dir = (Path.home() / "Library" / "Application Support" / "AndroidRescue" / "transfer-requests").resolve()
                if list_path.resolve().parent == approved_dir and list_path.suffix == ".json":
                    list_path.unlink()
            except OSError:
                pass
    engine, adb, db, case, logger, identity = prepare_context(
        args.serial,
        output=args.output,
        case_name=args.case_name,
        resume=args.resume,
        force_resume=args.force_resume,
    )
    try:
        import json as _json
        acquisition = case / "metadata" / "acquisition.json"
        meta = _json.loads(acquisition.read_text(encoding="utf-8")) if acquisition.exists() else {}
        meta["operation"] = args.action
        meta.setdefault("operation_history", []).append({"operation": args.action, "started": meta.get("last_run_started"), "remotes": list(args.remote or [])})
        engine.atomic_json(acquisition, meta)
    except Exception:
        pass
    provider_status: Dict[str, Dict[str, object]] = {}
    failures = 0
    pending = 0
    try:
        print("Case: " + json.dumps(str(case)), flush=True)
        print(f"Device: {identity.get('manufacturer', '')} {identity.get('model', '')} ({args.serial})", flush=True)
        roots = engine.discover_storage_roots(adb, case, logger)
        print(f"Readable storage roots: {len(roots)}", flush=True)

        if args.action == "auto":
            engine.collect_metadata(adb, case, logger)
            for root in roots:
                indexed = engine.discover_storage_files(adb, db, case, root, logger)
                if indexed:
                    engine.acquire_storage_root(adb, db, case, root, args.pull_timeout, logger)
                else:
                    engine.fallback_pull_root(adb, case, root, args.pull_timeout, logger)
            engine.acquire_apks(adb, db, case, args.apk_mode, args.pull_timeout, logger)
            if not args.no_debuggable_data:
                engine.archive_debuggable_private_data(adb, case, args.pull_timeout, logger)
            if not args.no_providers:
                provider_status = engine.export_content_providers(adb, case, logger)
            if not args.no_bugreport:
                engine.run_bugreport(adb, case, args.pull_timeout, logger)
        elif args.action in CATEGORY_EXTENSIONS:
            extensions = getattr(engine, CATEGORY_EXTENSIONS[args.action])
            selected = engine.queue_extension_category(adb, db, roots, extensions, logger, args.action, {})
            engine.acquire_selected_map(adb, db, case, roots, selected, args.pull_timeout, logger, args.action)
        elif args.action in NAMED_CATEGORIES:
            selected = engine.queue_named_subtrees(adb, db, case, roots, NAMED_CATEGORIES[args.action], logger, args.action)
            engine.acquire_selected_map(adb, db, case, roots, selected, args.pull_timeout, logger, args.action)
        elif args.action == "fetch":
            if not args.remote:
                raise RuntimeError("--remote is required for fetch")
            for requested in args.remote:
                remote = posixpath.normpath(requested)
                if not remote.startswith("/"):
                    raise RuntimeError(f"Remote path must be absolute: {requested}")
                # Operators and older saved requests commonly use aliases such as
                # /sdcard while discovery records canonical roots. Preserve the
                # operator-selected path for case layout, but use its fully resolved
                # canonical target only for scope enforcement.
                selected_remote = remote
                for alias in ("/sdcard", "/storage/self/primary"):
                    if selected_remote == alias or selected_remote.startswith(alias + "/"):
                        canonical_root = posixpath.normpath(adb.canonical_path(alias) or alias).rstrip("/")
                        selected_remote = canonical_root + selected_remote[len(alias):]
                        break
                scoped_remote = posixpath.normpath(adb.canonical_path(selected_remote) or selected_remote)
                matching = None
                for root in roots:
                    remote_root = root["remote"].rstrip("/") or "/"
                    if scoped_remote == remote_root or scoped_remote.startswith(remote_root.rstrip("/") + "/"):
                        matching = root
                        break
                if matching is None:
                    raise RuntimeError(f"Remote path is outside discovered readable storage roots: {requested}")
                rows = engine.queue_subtree(adb, db, case, matching, selected_remote, logger, label="targeted-fetch")
                if not rows:
                    print(f"No copyable files were found at the requested path: {remote}", flush=True)
                else:
                    engine.acquire_storage_rows(adb, db, case, matching, rows, args.pull_timeout, logger, operation_name="Targeted fetch", live=False)
        elif args.action == "apks":
            engine.acquire_apks(adb, db, case, args.apk_mode, args.pull_timeout, logger)
        elif args.action == "appdata":
            engine.archive_debuggable_private_data(adb, case, args.pull_timeout, logger)
        elif args.action == "providers":
            provider_status = engine.export_content_providers(adb, case, logger)
        elif args.action == "metadata":
            engine.collect_metadata(adb, case, logger)
        elif args.action == "bugreport":
            engine.run_bugreport(adb, case, args.pull_timeout, logger)
        elif args.action == "hash":
            pass

        failures, pending = finalize_context(
            engine,
            db,
            case,
            logger,
            identity,
            provider_status=provider_status,
            do_hash=(args.action in ("auto", "hash") and not args.no_hash),
        )
        if args.action == "hash":
            print("SHA-256 manifest complete", flush=True)
        print(f"Worker complete: failures={failures} pending={pending}", flush=True)
        return 2 if failures or pending else 0
    except KeyboardInterrupt:
        try:
            finalize_context(engine, db, case, logger, identity, provider_status=provider_status, status="interrupted")
        except Exception:
            pass
        print("Worker interrupted safely; eligible completed files remain resumable", flush=True)
        return 130
    except Exception as exc:
        logger.log(f"Worker failed: {exc}", "ERROR")
        try:
            finalize_context(engine, db, case, logger, identity, provider_status=provider_status, status="failed")
        except Exception:
            pass
        print(f"ERROR: {exc}", file=sys.stderr, flush=True)
        return 1
    finally:
        close_context(db, logger)


def main(argv=None) -> int:
    return run(parse_args(argv))


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except RuntimeError as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        raise SystemExit(1)
