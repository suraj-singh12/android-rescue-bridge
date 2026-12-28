package com.androidrescue.remote.companion.saf;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

import android.net.Uri;
import android.provider.DocumentsContract;

import java.io.FileNotFoundException;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.json.JSONObject;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;

/** R0.10 changes through SAF against a provider that renames clashes silently. */
@RunWith(RobolectricTestRunner.class)
public class SafFileManagerTest {
    @Rule public TemporaryFolder tmp = new TemporaryFolder();
    private SafFileManager fm;

    @Before
    public void setUp() throws Exception {
        FakeDocumentsProvider.install(tmp.newFolder());
        Map<String, Uri> trees = new LinkedHashMap<>();
        trees.put("DCIM", DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root"));
        fm = new SafFileManager(RuntimeEnvironment.getApplication().getContentResolver(), trees);
    }

    private static String id(String parent, String name) {
        List<String> ids = FakeDocumentsProvider.named(parent, name);
        assertEquals(name + " in " + parent, 1, ids.size());
        return ids.get(0);
    }

    private static void expect(String what, Runnable r) {
        try {
            r.run();
            fail(what + " accepted");
        } catch (RuntimeException expected) {
            // refused
        }
    }

    interface Op { void run() throws Exception; }

    private static Runnable wrap(Op op) {
        return () -> {
            try { op.run(); } catch (RuntimeException e) { throw e; } catch (Exception e) { throw new IllegalStateException(e); }
        };
    }

    @Test public void mkdirRefusesExistingNamesInsteadOfAcceptingSuffixes() throws Exception {
        fm.mkdir("DCIM", "", "Trip");
        id("root", "Trip");
        expect("duplicate folder", wrap(() -> fm.mkdir("DCIM", "", "Trip")));
        expect("folder over a file", wrap(() -> fm.mkdir("DCIM", "", "notes.txt")));
        assertTrue("no provider-renamed leftovers", FakeDocumentsProvider.named("root", "Trip (1)").isEmpty());
        assertTrue(FakeDocumentsProvider.named("root", "notes.txt (1)").isEmpty());
    }

    @Test public void renameMoveCopyAndRemove() throws Exception {
        fm.rename("DCIM", "notes.txt", "notes-2024.txt");
        assertEquals("synthetic", FakeDocumentsProvider.text("root", "notes-2024.txt"));
        expect("rename onto existing", wrap(() -> fm.rename("DCIM", "Camera/IMG_1.jpg", "IMG_2.jpg")));

        fm.copy("DCIM", "Camera/IMG_1.jpg", "DCIM", "", "IMG_1 copy.jpg");
        assertEquals("hello", FakeDocumentsProvider.text("root", "IMG_1 copy.jpg"));
        assertEquals("source kept", "hello", FakeDocumentsProvider.text("cam", "IMG_1.jpg"));
        expect("copy onto existing", wrap(() -> fm.copy("DCIM", "Camera/IMG_1.jpg", "DCIM", "", "IMG_1 copy.jpg")));
        expect("copy a folder", wrap(() -> fm.copy("DCIM", "Camera", "DCIM", "", "Camera2")));

        fm.move("DCIM", "Camera/IMG_2.jpg", "DCIM", "", "IMG_2.jpg");
        assertEquals("world!", FakeDocumentsProvider.text("root", "IMG_2.jpg"));
        assertTrue(FakeDocumentsProvider.named("cam", "IMG_2.jpg").isEmpty());

        // Move under a new name: copy, verify size, delete the source.
        fm.move("DCIM", "IMG_2.jpg", "DCIM", "Camera", "IMG_2 (1).jpg");
        assertEquals("world!", FakeDocumentsProvider.text("cam", "IMG_2 (1).jpg"));
        assertTrue(FakeDocumentsProvider.named("root", "IMG_2.jpg").isEmpty());

        fm.mkdir("DCIM", "", "Old");
        fm.move("DCIM", "Camera", "DCIM", "Old", "Camera");
        assertEquals("folders move natively", "hello", FakeDocumentsProvider.text(id(id("root", "Old"), "Camera"), "IMG_1.jpg"));

        fm.remove("DCIM", "IMG_1 copy.jpg");
        assertTrue(FakeDocumentsProvider.named("root", "IMG_1 copy.jpg").isEmpty());
        expect("remove a folder", wrap(() -> fm.remove("DCIM", "Old")));
    }

    @Test public void refusesBadNamesPathsAndOtherTrees() {
        String[] names = {"", ".", "..", "a/b", "a\\b", "x\u0000"};
        for (String n : names) {
            expect("mkdir " + n, wrap(() -> fm.mkdir("DCIM", "", n)));
            expect("rename " + n, wrap(() -> fm.rename("DCIM", "notes.txt", n)));
        }
        expect("escape", wrap(() -> fm.mkdir("DCIM", "..", "x")));
        expect("unknown scope", wrap(() -> fm.mkdir("Secret", "", "x")));
        expect("unreachable child", wrap(() -> fm.remove("DCIM", "Camera/secret.txt")));
        try {
            fm.remove("DCIM", "missing.txt");
            fail("missing accepted");
        } catch (FileNotFoundException | IllegalArgumentException expected) {
            // refused
        } catch (Exception other) {
            fail(other.toString());
        }
        assertEquals("do not leak", FakeDocumentsProvider.text("other", "secret.txt"));
    }

    @Test public void providerChosenNamesAreUndoneAndReportedAsTaken() throws Exception {
        FakeDocumentsProvider.renameEveryCreate = true;
        int before = FakeDocumentsProvider.NODES.size();
        expect("provider renamed the folder", wrap(() -> fm.mkdir("DCIM", "", "Trip")));
        expect("provider renamed the copy", wrap(() -> fm.copy("DCIM", "Camera/IMG_1.jpg", "DCIM", "", "copy.jpg")));
        assertEquals("nothing left behind", before, FakeDocumentsProvider.NODES.size());
        FakeDocumentsProvider.renameEveryCreate = false;
    }

    @Test public void reportsFreeAndTotalSpace() throws Exception {
        FakeDocumentsProvider.freeBytes = 123456789L;
        JSONObject s = new JSONObject(fm.spaceJSON("DCIM"));
        assertEquals(123456789L, s.getLong("free"));
        assertEquals(64L << 30, s.getLong("total"));
        FakeDocumentsProvider.freeBytes = 5L << 30;
    }
}
