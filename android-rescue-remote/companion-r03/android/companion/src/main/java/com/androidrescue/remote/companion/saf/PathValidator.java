package com.androidrescue.remote.companion.saf;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

/**
 * Validates scope names and relative paths received from the core
 * (pure Java, JVM-testable). Paths are slash-separated and relative to the
 * scope root; "" means the root. Rejected: "..", ".", empty segments
 * (leading/trailing/double slash), backslash, NUL.
 */
public final class PathValidator {
    /** Upper bound on a whole path, in chars. */
    public static final int MAX_PATH_CHARS = 4096;
    /** Upper bound on one segment, in chars (most file systems use 255 bytes). */
    public static final int MAX_NAME_CHARS = 255;

    private PathValidator() {}

    /** Returns null if {@code name} is a valid single segment, else the reason. */
    public static String nameProblem(String name) {
        if (name == null) return "null name";
        if (name.isEmpty()) return "empty segment";
        if (name.equals(".") || name.equals("..")) return "dot segment";
        if (name.length() > MAX_NAME_CHARS) return "segment too long";
        for (int i = 0; i < name.length(); i++) {
            char c = name.charAt(i);
            if (c == '/') return "slash in name";
            if (c == '\\') return "backslash";
            if (c == 0) return "NUL";
        }
        return null;
    }

    public static boolean isValidName(String name) {
        return nameProblem(name) == null;
    }

    /** Throws if {@code scope} is not a valid scope name. */
    public static void checkScope(String scope) {
        String p = nameProblem(scope);
        if (p != null) throw new IllegalArgumentException("invalid scope: " + p);
    }

    /**
     * Splits a relative path into validated segments.
     * @return an empty list for "" (the scope root)
     * @throws IllegalArgumentException on any invalid input
     */
    public static List<String> split(String path) {
        if (path == null) throw new IllegalArgumentException("invalid path: null");
        if (path.isEmpty()) return Collections.emptyList();
        if (path.length() > MAX_PATH_CHARS) throw new IllegalArgumentException("invalid path: too long");
        List<String> out = new ArrayList<>();
        int start = 0;
        while (true) {
            int slash = path.indexOf('/', start);
            String seg = slash < 0 ? path.substring(start) : path.substring(start, slash);
            String p = nameProblem(seg);
            if (p != null) throw new IllegalArgumentException("invalid path: " + p);
            out.add(seg);
            if (slash < 0) break;
            start = slash + 1;
        }
        return out;
    }
}
