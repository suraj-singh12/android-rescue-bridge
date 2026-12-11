"""Bounded, in-memory category results for one verified connection."""
from bisect import bisect_left
from itertools import accumulate

PAGE_SIZE = 50


class CategoryCatalog:
    def __init__(self, result):
        # transfer_scope provides canonical, unique, path-sorted rows.
        self.files = result["files"]
        self.paths = [row["path"] for row in self.files]
        self.coverage = result["coverage"]
        self.exclusions = result["exclusions"]
        self.partial = result["partial"]
        self.bytes = list(accumulate((row["size"] or 0 for row in self.files), initial=0))
        self.unknown = list(accumulate((row["size"] is None for row in self.files), initial=0))
        roots = {row["root"]["remote"]: row["root"] for row in self.files}
        self.roots = {path: root for path, root in roots.items()
                      if not any(path.startswith(other + "/") for other in roots)}
        self.selected = []
        self.revision = 0

    def span(self, folder):
        if folder == "/":
            return 0, len(self.files)
        # The next ASCII character after "/" bounds all descendants.
        start = bisect_left(self.paths, folder + "/")
        end = bisect_left(self.paths, folder + "0", lo=start)
        return start, end

    def folder_row(self, path):
        start, end = self.span(path)
        picked = bisect_left(self.selected, end) - bisect_left(self.selected, start)
        storage = self.roots.get(path, {})
        name = ("Primary storage" if storage.get("label") == "user_0_primary" else
                f"User {storage['user_id']} storage" if storage.get("kind") == "emulated" else path.rsplit("/", 1)[-1])
        return {"kind": "folder", "path": path, "name": name,
                "size": self.bytes[end] - self.bytes[start], "count": end - start,
                "unknown": self.unknown[end] - self.unknown[start], "selected": picked}

    def file_row(self, index, picked):
        row = self.files[index]
        return {"kind": "file", "id": index, "path": row["path"], "name": row["path"].rsplit("/", 1)[-1],
                "size": row["size"], "selected": index in picked}

    def page(self, folder, query, sort, offset, section):
        picked = set(self.selected)
        if section == "coverage":
            rows = self.coverage
        elif section == "exclusions":
            rows = self.exclusions
        else:
            rows = self.browse(folder, section == "selected", picked)
            if query:
                rows = [row for row in rows if query in row["name"].casefold()]
            rows.sort(key=lambda row: (row["kind"] != "folder",
                      -(row["size"] if row["size"] is not None else -1) if sort == "size" else 0,
                      row["name"].casefold(), row["path"]))
        return {"rows": rows[offset:offset + PAGE_SIZE], "total": len(rows), "offset": offset,
                "folder": folder, "roots": list(self.roots), "revision": self.revision, "partial": self.partial,
                "count": len(self.files), "coverage_count": len(self.coverage),
                "exclusion_count": len(self.exclusions), "selected": len(picked),
                "selected_bytes": sum(self.files[i]["size"] or 0 for i in picked),
                "selected_unknown": sum(self.files[i]["size"] is None for i in picked)}

    def browse(self, folder, selected_only, picked):
        if selected_only:
            return [self.file_row(i, picked) for i in self.selected]
        if folder == "/":
            return [self.folder_row(root) for root in self.roots]
        start, end = self.span(folder)
        rows = []
        while start < end:
            child, divider, _ = self.paths[start][len(folder) + 1:].partition("/")
            if divider:
                path = folder + "/" + child
                rows.append(self.folder_row(path))
                start = self.span(path)[1]
            else:
                rows.append(self.file_row(start, picked))
                start += 1
        return rows

    def change(self, revision, *, file_id=None, folder=None, file_ids=None, checked):
        if type(revision) is not int or revision != self.revision:
            raise ValueError("The selection changed. Open the current selection and try again")
        if file_ids is not None:
            if file_id is not None or folder is not None or not isinstance(file_ids, list) or not 0 < len(file_ids) <= PAGE_SIZE:
                raise ValueError("Choose a page of catalog files")
            if any(type(index) is not int or not 0 <= index < len(self.files) for index in file_ids):
                raise ValueError("Choose files in the current catalog")
            picked = set(self.selected)
            self.selected = sorted(picked.union(file_ids) if checked else picked.difference(file_ids))
            self.revision += 1
            return
        if folder is not None and file_id is None:
            start, end = self.span(folder)
        elif folder is None and type(file_id) is int and 0 <= file_id < len(self.files):
            start, end = file_id, file_id + 1
        else:
            raise ValueError("Choose a file or folder in the current catalog")
        if start == end:
            raise ValueError("This folder has no matching files")
        before = bisect_left(self.selected, start)
        after = bisect_left(self.selected, end)
        self.selected[before:after] = range(start, end) if checked else []
        self.revision += 1

    def snapshot(self, revision):
        if type(revision) is not int or revision != self.revision or not self.selected:
            raise ValueError("Review the current selection of matching files")
        return {self.paths[i]: self.files[i] for i in self.selected}
