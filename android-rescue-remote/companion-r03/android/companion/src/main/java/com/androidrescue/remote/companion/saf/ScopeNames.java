package com.androidrescue.remote.companion.saf;

import java.util.Collection;

/** Derives unique, valid scope names from folder display names (pure Java). */
public final class ScopeNames {
    private ScopeNames() {}

    public static String unique(String displayName, Collection<String> existing) {
        String base = sanitize(displayName);
        if (!existing.contains(base)) return base;
        for (int n = 2; ; n++) {
            String candidate = base + " (" + n + ")";
            if (!existing.contains(candidate)) return candidate;
        }
    }

    static String sanitize(String displayName) {
        String s = displayName == null ? "" : displayName.trim();
        StringBuilder sb = new StringBuilder(s.length());
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            sb.append(c == '/' || c == '\\' || c < 0x20 ? '_' : c);
        }
        s = sb.toString();
        if (s.length() > 64) s = s.substring(0, 64).trim();
        if (s.isEmpty() || s.equals(".") || s.equals("..")) s = "Folder";
        return s;
    }
}
