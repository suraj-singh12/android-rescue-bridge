package com.androidrescue.remote.companion.saf;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.DocumentsContract;

import java.io.FileInputStream;
import java.io.FileNotFoundException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.Map;

import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;

@RunWith(RobolectricTestRunner.class)
public class SafFileSourceTest {
    @Rule
    public TemporaryFolder tmp = new TemporaryFolder();

    private SafFileSource fs;

    @Before
    public void setUp() throws Exception {
        FakeDocumentsProvider.install(tmp.newFolder());
        Map<String, Uri> trees = new LinkedHashMap<>();
        trees.put("DCIM", DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root"));
        fs = new SafFileSource(RuntimeEnvironment.getApplication().getContentResolver(), trees);
    }

    @Test
    public void listsRootSortedAndSkipsUnaddressableNames() throws Exception {
        assertEquals("[{\"name\":\"Camera\",\"dir\":true,\"size\":0,\"mtime\":1700000000000},"
                + "{\"name\":\"notes.txt\",\"dir\":false,\"size\":9,\"mtime\":1700000001234}]", fs.listJSON("DCIM", ""));
    }

    @Test
    public void listsSubfolder() throws Exception {
        assertEquals("[{\"name\":\"IMG_1.jpg\",\"dir\":false,\"size\":5,\"mtime\":1700000001234},"
                + "{\"name\":\"IMG_2.jpg\",\"dir\":false,\"size\":6,\"mtime\":1700000001234}]", fs.listJSON("DCIM", "Camera"));
    }

    @Test
    public void stat() throws Exception {
        assertEquals("{\"name\":\"IMG_2.jpg\",\"dir\":false,\"size\":6,\"mtime\":1700000001234}",
                fs.statJSON("DCIM", "Camera/IMG_2.jpg"));
        // The root reports the scope name.
        assertEquals("{\"name\":\"DCIM\",\"dir\":true,\"size\":0,\"mtime\":1700000000000}", fs.statJSON("DCIM", ""));
    }

    @Test
    public void opensReadOnlyAndReadsContent() throws Exception {
        // ParcelFileDescriptor.detachFd() needs libcore internals that do not exist on
        // the host JVM; openFd() = openReadOnly(..).detachFd() is exercised on device.
        try (ParcelFileDescriptor pfd = fs.openReadOnly("DCIM", "Camera/IMG_1.jpg");
             InputStream in = new FileInputStream(pfd.getFileDescriptor())) {
            byte[] buf = new byte[16];
            int n = in.read(buf);
            assertEquals("hello", new String(buf, 0, n, StandardCharsets.UTF_8));
        }
    }

    @Test
    public void rejectsBadPathsUnknownScopesAndMissingFiles() {
        String[][] bad = {
                {"DCIM", ".."}, {"DCIM", "Camera/../.."}, {"DCIM", "./Camera"}, {"DCIM", "Camera//IMG_1.jpg"},
                {"DCIM", "Camera\\IMG_1.jpg"}, {"DCIM", "a/b"}, {"DCIM", "Camera/IMG_1.jpg\u0000"},
                {"DCIM", "/Camera"}, {"Secret", ""}, {"..", ""}, {"", ""}, {"DCIM", "missing.jpg"},
                {"DCIM", "notes.txt/x"}, {"DCIM", "Camera/secret.txt"},
        };
        for (String[] b : bad) {
            for (int op = 0; op < 3; op++) {
                try {
                    if (op == 0) fs.listJSON(b[0], b[1]);
                    else if (op == 1) fs.statJSON(b[0], b[1]);
                    else fs.openFd(b[0], b[1]);
                    fail("op " + op + " accepted " + b[0] + " / " + b[1].replace("\u0000", "\\0"));
                } catch (IllegalArgumentException | FileNotFoundException expected) {
                } catch (Exception other) {
                    fail("unexpected " + other);
                }
            }
        }
    }

    @Test
    public void folderVsFileOperations() throws Exception {
        try {
            fs.openFd("DCIM", "Camera");
            fail("opened a folder");
        } catch (IllegalArgumentException expected) {
        }
        try {
            fs.listJSON("DCIM", "notes.txt");
            fail("listed a file");
        } catch (IllegalArgumentException expected) {
        }
    }

    @Test
    public void noScopesNothingReachable() {
        SafFileSource empty = new SafFileSource(RuntimeEnvironment.getApplication().getContentResolver(),
                Collections.emptyMap());
        try {
            empty.listJSON("DCIM", "");
            fail();
        } catch (Exception expected) {
            assertTrue(expected instanceof IllegalArgumentException);
        }
    }
}
