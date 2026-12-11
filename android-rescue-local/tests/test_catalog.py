import unittest

from rescue_app.catalog import CategoryCatalog


def file(path, size, root="/storage/emulated/0"):
    return {"path": path, "size": size, "root": {"remote": root}}


class CategoryCatalogTests(unittest.TestCase):
    def catalog(self):
        root = "/storage/emulated/0"
        albums = [file(f"{root}/Music/Live/{index:02}.mp3", index) for index in range(55)]
        files = albums + [file(f"{root}/Music/Live-set.flac", 20),
                          file(f"{root}/Music/Live/unreadable-size.ogg", None),
                          file("/storage/CAFE/Live/café.MP3", 15, "/storage/CAFE")]
        return CategoryCatalog({"files": sorted(files, key=lambda row: row["path"]), "coverage": [],
                                "exclusions": [], "partial": False})

    def test_folder_range_selection_totals_and_pagination(self):
        catalog = self.catalog()
        folder = "/storage/emulated/0/Music/Live"
        first = catalog.page(folder, "", "name", 0, "browse")
        self.assertEqual((first["total"], len(first["rows"]), first["selected"]), (56, 50, 0))
        catalog.change(0, folder=folder, checked=True)
        second = catalog.page(folder, "", "name", 50, "browse")
        self.assertEqual((second["selected"], second["selected_bytes"], second["selected_unknown"]),
                         (56, sum(range(55)), 1))
        last = second["rows"][-1]
        catalog.change(1, file_id=last["id"], checked=False)
        overview = catalog.page("/storage/emulated/0/Music", "", "name", 0, "browse")
        self.assertEqual([(row["name"], row["selected"]) for row in overview["rows"]], [
            ("Live", 55), ("Live-set.flac", False)])
        self.assertEqual(len(catalog.snapshot(2)), 55)
        with self.assertRaises(ValueError):
            catalog.snapshot(1)

    def test_filter_and_folders_never_rebind_selection(self):
        catalog = self.catalog()
        folder = "/storage/CAFE/Live"
        first = catalog.page(folder, "café", "size", 0, "browse")
        self.assertEqual(len(first["rows"]), 1)
        catalog.change(0, folder=folder, checked=True)
        filtered = catalog.page("/", "no matches", "name", 0, "selected")
        self.assertEqual((filtered["rows"], filtered["selected"]), ([], 1))
        for file_id in (True, -1, len(catalog.files), "0"):
            with self.assertRaises(ValueError):
                catalog.change(1, file_id=file_id, checked=True)
        self.assertEqual(list(catalog.snapshot(1)), ["/storage/CAFE/Live/café.MP3"])
        with self.assertRaises(ValueError):
            catalog.change(0, folder="/", checked=True)
        catalog.change(1, folder="/", checked=True)
        self.assertEqual(len(catalog.snapshot(2)), 58)

    def test_page_selection_is_atomic_and_deduplicated(self):
        catalog = self.catalog()
        catalog.change(0, file_ids=[0, 1, 1], checked=True)
        with self.assertRaises(ValueError):
            catalog.change(1, file_ids=[0, -1], checked=False)
        self.assertEqual(len(catalog.snapshot(1)), 2)
        catalog.change(1, file_ids=[1], checked=False)
        self.assertEqual(len(catalog.snapshot(2)), 1)
