package com.androidrescue.remote.companion.saf;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.fail;

import java.util.Arrays;
import java.util.Collections;

import org.junit.Test;

/** Plain JVM tests (no Android runtime). */
public class PathValidatorTest {
    @Test
    public void rootIsEmptyList() {
        assertEquals(Collections.emptyList(), PathValidator.split(""));
    }

    @Test
    public void splitsValidPaths() {
        assertEquals(Arrays.asList("DCIM"), PathValidator.split("DCIM"));
        assertEquals(Arrays.asList("Camera", "IMG 1.jpg"), PathValidator.split("Camera/IMG 1.jpg"));
        assertEquals(Arrays.asList("a", "...", "b..c", ".hidden"), PathValidator.split("a/.../b..c/.hidden"));
        assertEquals(Arrays.asList("Ünïcødé", "日本"), PathValidator.split("Ünïcødé/日本"));
    }

    @Test
    public void rejectsTraversalAndMalformed() {
        String[] bad = {
                "..", ".", "../x", "x/..", "a/../b", "./a", "a/.", "/", "/abs", "a/", "a//b", "//",
                "a\\b", "..\\x", "a\u0000b", "\u0000", "a/b\u0000", null,
        };
        for (String p : bad) {
            try {
                PathValidator.split(p);
                fail("accepted " + (p == null ? "null" : p.replace("\u0000", "\\0")));
            } catch (IllegalArgumentException expected) {
                assertTrue(expected.getMessage().startsWith("invalid path"));
            }
        }
    }

    @Test
    public void rejectsOverlongInput() {
        StringBuilder seg = new StringBuilder();
        for (int i = 0; i < 256; i++) seg.append('x');
        try {
            PathValidator.split(seg.toString());
            fail();
        } catch (IllegalArgumentException expected) {
        }
        StringBuilder path = new StringBuilder();
        while (path.length() <= PathValidator.MAX_PATH_CHARS) path.append("ab/");
        try {
            PathValidator.split(path + "c");
            fail();
        } catch (IllegalArgumentException expected) {
        }
    }

    @Test
    public void names() {
        assertTrue(PathValidator.isValidName("IMG_1.jpg"));
        assertFalse(PathValidator.isValidName("a/b"));
        assertFalse(PathValidator.isValidName(""));
        assertFalse(PathValidator.isValidName(".."));
        assertFalse(PathValidator.isValidName("a\\b"));
        assertFalse(PathValidator.isValidName("nul\u0000"));
    }

    @Test
    public void scopes() {
        PathValidator.checkScope("DCIM");
        PathValidator.checkScope("Documents (2)");
        for (String s : new String[]{"", ".", "..", "a/b", "a\\b", "\u0000"}) {
            try {
                PathValidator.checkScope(s);
                fail(s);
            } catch (IllegalArgumentException expected) {
            }
        }
    }
}
