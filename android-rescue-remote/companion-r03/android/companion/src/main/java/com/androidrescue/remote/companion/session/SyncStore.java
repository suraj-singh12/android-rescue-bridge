package com.androidrescue.remote.companion.session;

import android.content.Context;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Environment;
import android.provider.DocumentsContract;

import com.androidrescue.remote.companion.BuildConfig;
import com.androidrescue.remote.companion.core.Core;

import java.io.File;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;

/**
 * R0.12: the owner's choice to keep selected folders synchronised with the
 * paired Mac by Companion's built-in engine. Off by default; only folders
 * the owner already chose for recovery can be picked; nothing widens by
 * itself. The engine reads folders by path, which Android allows only with
 * All files access, so synchronisation exists only in the build that may
 * ask for it and only while Android grants it. Not secret: switches,
 * folder names and paths, and the engine's public device ID.
 */
public final class SyncStore {
    static final String PREFS = "arr.r012.sync";
    /** The engine as packaged: lib/&lt;abi&gt;/libsyncthingnative.so, extracted by Android at install. */
    public static final String ENGINE = "libsyncthingnative.so";
    /** At most this many folders fit in one sealed offer (rendezvous.MaxSyncFolders). */
    public static final int MAX_FOLDERS = 12;
    /** Overrides for tests: no engine runs under Robolectric. */
    public static String identityForTesting;

    private final Context ctx;

    public SyncStore(Context ctx) { this.ctx = ctx.getApplicationContext(); }

    private SharedPreferences prefs() { return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE); }

    /** This build can synchronise (it may ask for All files access). */
    public static boolean supported() { return BuildConfig.ALL_FILES; }

    /** Android grants the access the engine needs right now. */
    public boolean ready() { return supported() && new StorageAccess(ctx).granted(); }

    public boolean enabled() { return supported() && prefs().getBoolean("enabled", false); }
    public boolean wifiOnly() { return prefs().getBoolean("wifi_only", true); }
    public boolean chargingOnly() { return prefs().getBoolean("charging_only", false); }
    /** The owner turned it on at least once, so an "off" must reach the Mac. */
    boolean everEnabled() { return prefs().getBoolean("ever", false); }

    public static final class Folder {
        public final String id, label, path;

        Folder(String id, String label, String path) { this.id = id; this.label = label; this.path = path; }

        JSONObject json() throws Exception { return new JSONObject().put("id", id).put("label", label).put("path", path); }
    }

    public List<Folder> folders() {
        List<Folder> out = new ArrayList<>();
        try {
            JSONArray a = new JSONArray(prefs().getString("folders", "[]"));
            for (int i = 0; i < a.length(); i++) {
                JSONObject o = a.getJSONObject(i);
                out.add(new Folder(o.getString("id"), o.getString("label"), o.getString("path")));
            }
        } catch (Exception ignored) { /* none */ }
        return out;
    }

    /** Folders as the core's [SyncFolderConfig] JSON. */
    public String foldersJson() {
        JSONArray a = new JSONArray();
        try { for (Folder f : folders()) a.put(f.json()); } catch (Exception ignored) { /* none */ }
        return a.toString();
    }

    /**
     * A recovery folder that can be synchronised: on this phone's shared
     * storage, reachable by path. Returns null for other providers.
     */
    public static String pathOf(Uri tree) {
        try {
            if (!"com.android.externalstorage.documents".equals(tree.getAuthority())) return null;
            String doc = DocumentsContract.getTreeDocumentId(tree);
            int c = doc.indexOf(':');
            if (c < 0 || !"primary".equals(doc.substring(0, c))) return null;
            String rel = doc.substring(c + 1);
            if (rel.contains("..") || rel.startsWith("/")) return null;
            File root = Environment.getExternalStorageDirectory();
            if (rel.isEmpty()) return null; // never the whole storage
            if (rel.equals("Android") || rel.startsWith("Android/")) return null; // Android's private app folders
            return new File(root, rel).getAbsolutePath();
        } catch (RuntimeException e) {
            return null;
        }
    }

    /**
     * The owner's choice, from the folders authorised for recovery only.
     * labels and paths are parallel; ids stay stable per path so the Mac
     * keeps its copies when the selection changes.
     */
    public void setFolders(List<String> labels, List<String> paths) throws Exception {
        if (labels.size() != paths.size() || labels.size() > MAX_FOLDERS) throw new IllegalArgumentException("folders");
        List<Folder> old = folders();
        JSONArray a = new JSONArray();
        for (int i = 0; i < labels.size(); i++) {
            String id = null;
            for (Folder f : old) if (f.path.equals(paths.get(i))) id = f.id;
            if (id == null) id = newId();
            String label = labels.get(i).length() > 48 ? labels.get(i).substring(0, 48) : labels.get(i);
            a.put(new Folder(id, label, paths.get(i)).json());
        }
        prefs().edit().putString("folders", a.toString()).apply();
        JSONArray dropped = new JSONArray();
        for (Folder f : old) if (!paths.contains(f.path)) dropped.put(f.json());
        if (dropped.length() > 0) clean(dropped.toString());
        new PersistentStore(ctx).log("sync_folders", String.valueOf(labels.size()));
    }

    private static String newId() {
        byte[] b = new byte[6];
        new SecureRandom().nextBytes(b);
        StringBuilder s = new StringBuilder("arr-");
        for (byte x : b) s.append(String.format("%02x", x));
        return s.toString();
    }

    public void setEnabled(boolean on) {
        if (!supported()) return;
        boolean was = enabled();
        SharedPreferences.Editor e = prefs().edit().putBoolean("enabled", on);
        if (on) e.putBoolean("ever", true).putLong("consent", System.currentTimeMillis());
        e.apply();
        if (!on) clean(foldersJson()); // nothing of the engine stays in the owner's folders
        if (was != on) new PersistentStore(ctx).log(on ? "sync_on" : "sync_off", "");
    }

    public void setConditions(boolean wifiOnly, boolean chargingOnly) {
        prefs().edit().putBoolean("wifi_only", wifiOnly).putBoolean("charging_only", chargingOnly).apply();
    }

    /** The engine's home (keys, settings, database) in app-private storage. */
    public File home() { return new File(ctx.getFilesDir(), "syncthing"); }

    public File tmp() { return new File(ctx.getCacheDir(), "syncthing"); }

    /** The packaged engine. */
    public String engine() { return new File(ctx.getApplicationInfo().nativeLibraryDir, ENGINE).getAbsolutePath(); }

    /** The engine's device ID, created on first use. Background thread only. */
    public String identity() throws Exception {
        String id = prefs().getString("device", "");
        if (!id.isEmpty()) return id;
        id = identityForTesting != null ? identityForTesting : Core.get().syncIdentity(engine(), home().getAbsolutePath(), tmp().getAbsolutePath());
        prefs().edit().putString("device", id).apply();
        return id;
    }

    /**
     * What a check-in tells the core (personal.SyncInput JSON), or null
     * when synchronisation was never turned on. Background thread only.
     */
    public JSONObject input() throws Exception {
        if (!supported() || !everEnabled()) return null;
        boolean on = enabled() && !folders().isEmpty();
        String offer = Core.get().syncOfferJson(identity(), on ? foldersJson() : "[]");
        return new JSONObject().put("enabled", on && ready()).put("wifi_only", wifiOnly()).put("charging_only", chargingOnly())
                .put("offer", new JSONObject(offer));
    }

    // ---- last window, for the owner ----

    public void recordWindow(String cause, long bytes) {
        prefs().edit().putLong("last_end", System.currentTimeMillis()).putString("last_cause", cause).putLong("last_bytes", bytes).apply();
        if ("done".equals(cause)) prefs().edit().putLong("last_done", System.currentTimeMillis()).apply();
    }

    public long lastDone() { return prefs().getLong("last_done", 0); }
    public long lastEnd() { return prefs().getLong("last_end", 0); }
    public String lastCause() { return prefs().getString("last_cause", ""); }

    /** Synchronisation stops with ongoing recovery; the owner turns it on again explicitly. */
    public void turnOff() {
        if (enabled()) setEnabled(false);
    }

    /** Remove computer: forget everything, including the engine's identity and database. */
    @android.annotation.SuppressLint("ApplySharedPref") // on disk before the removal is reported
    public void clearAll() {
        clean(foldersJson());
        prefs().edit().clear().commit();
        delete(home());
        delete(tmp());
    }

    private static void clean(String foldersJson) {
        try { Core.get().syncCleanFolders(foldersJson); } catch (RuntimeException ignored) { /* best effort */ }
    }

    private static void delete(File f) {
        File[] kids = f.listFiles();
        if (kids != null) for (File k : kids) delete(k);
        //noinspection ResultOfMethodCallIgnored
        f.delete();
    }
}
