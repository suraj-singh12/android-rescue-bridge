package com.androidrescue.remote.companion.saf;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertTrue;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

import org.junit.Test;

public class ScopeNamesTest {
    @Test
    public void deDuplicates() {
        List<String> names = new ArrayList<>();
        names.add(ScopeNames.unique("DCIM", names));
        names.add(ScopeNames.unique("DCIM", names));
        names.add(ScopeNames.unique("DCIM", names));
        names.add(ScopeNames.unique("Documents", names));
        assertEquals(Arrays.asList("DCIM", "DCIM (2)", "DCIM (3)", "Documents"), names);
    }

    @Test
    public void sanitizesToValidScopeNames() {
        for (String raw : new String[]{"", "  ", ".", "..", "a/b", "a\\b", "x\u0000y", null}) {
            String s = ScopeNames.unique(raw, new ArrayList<>());
            assertTrue(raw + " -> " + s, PathValidator.isValidName(s));
        }
        assertEquals("a_b", ScopeNames.unique("a/b", new ArrayList<>()));
        assertEquals("Folder", ScopeNames.unique("..", new ArrayList<>()));
    }
}
