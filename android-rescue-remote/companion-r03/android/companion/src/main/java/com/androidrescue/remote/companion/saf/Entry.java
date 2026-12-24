package com.androidrescue.remote.companion.saf;

import com.androidrescue.remote.companion.util.Json;

import java.util.List;

/** One file or folder as reported to the core (pure Java, JVM-testable). */
public final class Entry {
    public final String name;
    public final boolean dir;
    /** Bytes; 0 for folders or unknown. */
    public final long size;
    /** Milliseconds since the epoch; 0 if unknown. */
    public final long mtime;

    public Entry(String name, boolean dir, long size, long mtime) {
        this.name = name;
        this.dir = dir;
        this.size = dir ? 0 : Math.max(0, size);
        this.mtime = Math.max(0, mtime);
    }

    /** {"name":..,"dir":..,"size":..,"mtime":..} */
    public StringBuilder appendJson(StringBuilder sb) {
        sb.append("{\"name\":");
        Json.quote(sb, name);
        sb.append(",\"dir\":").append(dir);
        sb.append(",\"size\":").append(size);
        sb.append(",\"mtime\":").append(mtime);
        return sb.append('}');
    }

    public String toJson() {
        return appendJson(new StringBuilder()).toString();
    }

    /** JSON array of entries, in the given order. */
    public static String listToJson(List<Entry> entries) {
        StringBuilder sb = new StringBuilder(16 + entries.size() * 64).append('[');
        for (int i = 0; i < entries.size(); i++) {
            if (i > 0) sb.append(',');
            entries.get(i).appendJson(sb);
        }
        return sb.append(']').toString();
    }
}
