package com.androidrescue.remote.companion;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;

import org.junit.Test;

/** R0.11: the restricted manifest is the debug manifest without All files access. */
public class ManifestSyncTest {
    private static String body(String p) throws Exception {
        String s = new String(Files.readAllBytes(Path.of(p)), StandardCharsets.UTF_8);
        s = s.replaceAll("(?s)<!--.*?-->", "");
        s = s.replaceAll("(?s)<uses-permission\\s+android:name=\"android.permission.MANAGE_EXTERNAL_STORAGE\".*?/>", "");
        return s.replaceAll("\\s+", " ").trim();
    }

    @Test public void restrictedDiffersOnlyByAllFilesAccess() throws Exception {
        String debug = new String(Files.readAllBytes(Path.of("src/debug/AndroidManifest.xml")), StandardCharsets.UTF_8);
        String restricted = new String(Files.readAllBytes(Path.of("src/restricted/AndroidManifest.xml")), StandardCharsets.UTF_8);
        assertTrue(debug.contains("android.permission.MANAGE_EXTERNAL_STORAGE"));
        assertFalse(restricted.replaceAll("(?s)<!--.*?-->", "").contains("MANAGE_EXTERNAL_STORAGE"));
        assertEquals(body("src/debug/AndroidManifest.xml"), body("src/restricted/AndroidManifest.xml"));
    }
}
