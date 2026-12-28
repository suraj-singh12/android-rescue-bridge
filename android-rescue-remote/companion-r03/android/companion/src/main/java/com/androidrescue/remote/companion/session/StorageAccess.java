package com.androidrescue.remote.companion.session;

import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Environment;
import android.os.storage.StorageManager;
import android.os.storage.StorageVolume;
import android.provider.Settings;

import com.androidrescue.remote.companion.BuildConfig;
import com.androidrescue.remote.companion.saf.ScopeNames;

import java.io.File;
import java.util.ArrayList;
import java.util.List;

/**
 * R0.11: which storage the owner may let a trusted computer reach in an
 * approved session. "folders" (default, every existing install) keeps the
 * folders chosen in Android's picker. "all" means all accessible shared
 * storage through Android's All files access: only after the owner's
 * informed consent here, only while Android still grants the permission,
 * and only inside a window the owner approves on the phone each time.
 * Unattended recovery never uses it. Not secret: a mode and a time.
 */
public final class StorageAccess {
    static final String PREFS = "arr.r011.storage";
    public static final String FOLDERS = "folders", ALL = "all";

    /** Volume roots override (tests: Robolectric has no storage volumes). */
    public static List<Root> rootsForTesting;
    /** All files access override (tests). */
    public static Boolean grantedForTesting;

    private final Context ctx;

    public StorageAccess(Context ctx) { this.ctx = ctx.getApplicationContext(); }

    private SharedPreferences prefs() { return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE); }

    /** Only the experimental build declares All files access. */
    public static boolean supported() { return BuildConfig.ALL_FILES; }

    public String mode() { return supported() && ALL.equals(prefs().getString("mode", FOLDERS)) ? ALL : FOLDERS; }

    public long consentedAt() { return prefs().getLong("consent", 0); }

    /** Android currently grants All files access to this app. */
    public boolean granted() {
        if (grantedForTesting != null) return grantedForTesting;
        if (!supported()) return false;
        try {
            return Environment.isExternalStorageManager();
        } catch (RuntimeException e) {
            return false; // no shared storage: never broad
        }
    }

    /** Broad access can be offered in an approval right now. */
    public boolean available() { return ALL.equals(mode()) && consentedAt() > 0 && granted(); }

    /** The owner read the explanation and chose all shared storage. */
    public void chooseAll() {
        if (!supported()) return;
        prefs().edit().putString("mode", ALL).putLong("consent", System.currentTimeMillis())
                .remove("seen_granted").remove("withdrawn").apply();
        new PersistentStore(ctx).log("storage_all", "");
    }

    /** Back to selected folders. Android's permission can be turned off in Settings. */
    public void chooseFolders() {
        boolean was = ALL.equals(mode());
        prefs().edit().putString("mode", FOLDERS).remove("consent").remove("seen_granted").remove("withdrawn").apply();
        if (was) new PersistentStore(ctx).log("storage_folders", "");
    }

    /**
     * Notices that Android's permission was withdrawn after it had been
     * granted while "all" was chosen; returns true once per withdrawal
     * (history entry). Before the first grant this is "not finished yet".
     */
    public boolean checkWithdrawn() {
        boolean all = ALL.equals(mode()), ok = granted();
        SharedPreferences p = prefs();
        if (all && ok) {
            p.edit().putBoolean("seen_granted", true).remove("withdrawn").apply();
            return false;
        }
        if (all && p.getBoolean("seen_granted", false) && !p.getBoolean("withdrawn", false)) {
            p.edit().putBoolean("withdrawn", true).apply();
            new PersistentStore(ctx).log("storage_withdrawn", "");
            return true;
        }
        return false;
    }

    /** All files access was turned off after it had been granted. */
    public boolean withdrawn() { return ALL.equals(mode()) && prefs().getBoolean("withdrawn", false) && !granted(); }

    /** Android's settings screen for this app's All files access. */
    public Intent settingsIntent() {
        return new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.parse("package:" + ctx.getPackageName()));
    }

    public static final class Root {
        public final String name, path;

        public Root(String name, String path) { this.name = name; this.path = path; }
    }

    /** Mounted shared storage volumes: internal shared storage and removable ones. */
    public List<Root> roots() {
        if (rootsForTesting != null) return rootsForTesting;
        List<Root> out = new ArrayList<>();
        List<String> names = new ArrayList<>();
        StorageManager sm = ctx.getSystemService(StorageManager.class);
        if (sm == null) return out;
        for (StorageVolume v : sm.getStorageVolumes()) {
            File dir = v.getDirectory();
            if (dir == null || !Environment.MEDIA_MOUNTED.equals(v.getState())) continue;
            String label = v.isPrimary() ? "Internal storage" : (v.isRemovable() ? "SD card" : v.getDescription(ctx));
            String name = ScopeNames.unique(label == null || label.isEmpty() ? "Storage" : label, names);
            names.add(name);
            out.add(new Root(name, dir.getAbsolutePath()));
        }
        return out;
    }
}
