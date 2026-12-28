package com.androidrescue.remote.companion.session;

import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.UriPermission;
import android.net.Uri;

import com.androidrescue.remote.companion.saf.ScopeNames;

import java.util.ArrayList;
import java.util.List;

import org.json.JSONArray;
import org.json.JSONObject;

/**
 * R0.10: folders the owner opened for changes by the trusted computer.
 * Kept apart from the recovery folders (PersonalStore): reading never
 * needs these, and a write grant is used only inside a file-management
 * window the owner approves each time. A folder whose write grant Android
 * no longer holds simply drops out. Not secret: names and tree URIs only.
 */
public final class ManageStore {
    static final String PREFS = "arr.r010.manage";
    static final int RW = Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION;
    /** Durations the owner can approve, in minutes. */
    public static final int[] MINUTES = {15, 30, 60};

    private final Context ctx;

    public ManageStore(Context ctx) { this.ctx = ctx.getApplicationContext(); }

    private SharedPreferences prefs() { return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE); }

    public static final class Folder {
        public final String name;
        public final Uri tree;

        Folder(String name, Uri tree) { this.name = name; this.tree = tree; }
    }

    private JSONArray raw() {
        try { return new JSONArray(prefs().getString("folders", "[]")); } catch (Exception e) { return new JSONArray(); }
    }

    /** Folders whose persisted write grant still exists. */
    public List<Folder> folders() {
        List<UriPermission> grants = ctx.getContentResolver().getPersistedUriPermissions();
        List<Folder> out = new ArrayList<>();
        JSONArray a = raw();
        for (int i = 0; i < a.length(); i++) {
            JSONObject o = a.optJSONObject(i);
            if (o == null) continue;
            Uri u = Uri.parse(o.optString("uri"));
            boolean ok = false;
            for (UriPermission g : grants) ok |= g.isWritePermission() && g.isReadPermission() && u.equals(g.getUri());
            if (ok) out.add(new Folder(o.optString("name"), u));
        }
        return out;
    }

    /** Keeps the picked folder's read and write grant; returns its name. */
    public String add(Uri tree, String displayName) {
        ctx.getContentResolver().takePersistableUriPermission(tree, RW);
        List<String> names = new ArrayList<>();
        JSONArray a = raw(), out = new JSONArray();
        for (int i = 0; i < a.length(); i++) {
            JSONObject o = a.optJSONObject(i);
            if (o == null || tree.toString().equals(o.optString("uri"))) continue;
            names.add(o.optString("name"));
            out.put(o);
        }
        String name = ScopeNames.unique(displayName, names);
        try { out.put(new JSONObject().put("name", name).put("uri", tree.toString())); } catch (Exception ignored) { /* unreachable */ }
        prefs().edit().putString("folders", out.toString()).apply();
        new PersistentStore(ctx).log("manage_folder", "added");
        return name;
    }

    /** Ends changes in one folder and gives up its write grant. */
    public void remove(String name) {
        JSONArray a = raw(), out = new JSONArray();
        for (int i = 0; i < a.length(); i++) {
            JSONObject o = a.optJSONObject(i);
            if (o == null) continue;
            if (name.equals(o.optString("name"))) release(Uri.parse(o.optString("uri")));
            else out.put(o);
        }
        prefs().edit().putString("folders", out.toString()).apply();
        new PersistentStore(ctx).log("manage_folder", "removed");
    }

    private void release(Uri u) {
        try { ctx.getContentResolver().releasePersistableUriPermission(u, Intent.FLAG_GRANT_WRITE_URI_PERMISSION); }
        catch (SecurityException ignored) { /* already gone */ }
        // Keep the read grant only if the same folder is also shared for recovery.
        boolean shared = false;
        try {
            PersonalStore.Record r = new PersonalStore(ctx).readAvailable();
            shared = r.availableTrees.contains(u);
        } catch (Exception ignored) { /* no pairing */ }
        if (!shared) {
            try { ctx.getContentResolver().releasePersistableUriPermission(u, Intent.FLAG_GRANT_READ_URI_PERMISSION); }
            catch (SecurityException ignored) { /* already gone */ }
        }
    }

    /** Removes every folder (Remove computer, turning ongoing recovery off). */
    public void clear() {
        JSONArray a = raw();
        for (int i = 0; i < a.length(); i++) {
            JSONObject o = a.optJSONObject(i);
            if (o != null) release(Uri.parse(o.optString("uri")));
        }
        prefs().edit().clear().apply();
    }

    // ---- pending request from the computer --------------------------------

    /** Remembers the computer's latest change request until the owner answers. */
    public void setRequest(String job, long until) {
        prefs().edit().putString("request_job", job).putLong("request_until", until).apply();
    }

    public String requestJob() {
        return prefs().getLong("request_until", 0) > System.currentTimeMillis() ? prefs().getString("request_job", "") : "";
    }

    public void clearRequest() { prefs().edit().remove("request_job").remove("request_until").apply(); }
}
