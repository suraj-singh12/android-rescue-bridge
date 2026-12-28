package com.androidrescue.remote.companion.session;

import android.content.Context;
import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import java.util.ArrayList;
import java.util.List;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;
import org.json.JSONArray;
import org.json.JSONObject;

/*
 * commit() is deliberate throughout: consent, its removal and the
 * pause state must be durable before the caller acts on them.
 */
/**
 * R0.7 explicit consent to ongoing personal recovery, separate from the
 * R0.6 pairing record. Its existence is the only thing that lets the
 * check-in job run; removing it (Turn off, Remove computer, emergency stop,
 * expiry or the computer's forget notice) ends ongoing recovery.
 *
 * The consent is encrypted with its own Android Keystore AES-256-GCM key.
 * Activity history and check-in bookkeeping are not secret and stay in
 * app-private preferences, excluded from backup and device transfer.
 */
@android.annotation.SuppressLint("ApplySharedPref")
public final class PersistentStore {
    private static final String ALIAS = "arr.r07.persistent";
    private static final String PROVIDER = "AndroidKeyStore";
    private static final String CIPHER = "AES/GCM/NoPadding";
    static final String PREFS = "arr.r07.state";
    static final int MAX_HISTORY = 100;
    public static final long DAY = 24L * 60 * 60 * 1000;
    /** Periodic check-in interval. 15 minutes is JobScheduler's minimum. */
    public static final long INTERVAL_MS = 15 * 60 * 1000;

    private final Context context;

    public PersistentStore(Context context) { this.context = context.getApplicationContext(); }

    SharedPreferences prefs() { return context.getSharedPreferences(PREFS, Context.MODE_PRIVATE); }

    /** Screenshots and tests only. */
    public SharedPreferences prefsForTesting() { return prefs(); }

    public boolean enabled() { return prefs().contains("consent"); }

    private static KeyStore keys() throws Exception {
        KeyStore k = KeyStore.getInstance(PROVIDER);
        k.load(null);
        return k;
    }

    /** Consent details chosen by the owner. */
    public static final class Consent {
        public final List<String> servers = new ArrayList<>();
        public JSONObject stop;
        public long since, until;
        public boolean backup, wifiOnly = true, chargingOnly = true;
        /** R0.8: slow encrypted mailbox fallback for small files (owner opt-in). */
        public boolean fallback;

        JSONObject toJson() throws Exception {
            JSONObject o = new JSONObject().put("servers", new JSONArray(servers)).put("since", since).put("until", until)
                    .put("backup", new JSONObject().put("enabled", backup).put("wifi_only", wifiOnly).put("charging_only", chargingOnly))
                    .put("fallback", fallback);
            if (stop != null) o.put("stop", stop);
            return o;
        }

        static Consent from(JSONObject o) throws Exception {
            Consent c = new Consent();
            JSONArray s = o.getJSONArray("servers");
            for (int i = 0; i < s.length(); i++) c.servers.add(s.getString(i));
            c.stop = o.optJSONObject("stop");
            c.since = o.getLong("since");
            c.until = o.optLong("until");
            c.fallback = o.optBoolean("fallback");
            JSONObject b = o.optJSONObject("backup");
            if (b != null) {
                c.backup = b.optBoolean("enabled");
                c.wifiOnly = b.optBoolean("wifi_only", true);
                c.chargingOnly = b.optBoolean("charging_only", true);
            }
            return c;
        }
    }

    /** Records explicit consent. Never called without the owner's confirmation. */
    public void enable(Consent c) throws Exception {
        if (c.servers.isEmpty() || c.servers.size() > 3) throw new SecurityException("servers");
        KeyGenerator kg = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, PROVIDER);
        kg.init(new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setKeySize(256)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
        write(kg.generateKey(), c);
        prefs().edit().remove("state").remove("paused_until").putLong("enabled_at", System.currentTimeMillis()).commit();
        log("enabled", "");
    }

    private void write(SecretKey key, Consent c) throws Exception {
        Cipher cipher = Cipher.getInstance(CIPHER);
        cipher.init(Cipher.ENCRYPT_MODE, key);
        byte[] ct = cipher.doFinal(c.toJson().toString().getBytes(StandardCharsets.UTF_8));
        byte[] blob = ByteBuffer.allocate(12 + ct.length).put(cipher.getIV()).put(ct).array();
        if (!prefs().edit().putString("consent", Base64.encodeToString(blob, Base64.NO_WRAP)).commit()) {
            throw new SecurityException("write");
        }
    }

    public Consent consent() throws Exception {
        byte[] data = Base64.decode(prefs().getString("consent", ""), Base64.DEFAULT);
        Cipher c = Cipher.getInstance(CIPHER);
        c.init(Cipher.DECRYPT_MODE, keys().getKey(ALIAS, null), new GCMParameterSpec(128, data, 0, 12));
        return Consent.from(new JSONObject(new String(c.doFinal(data, 12, data.length - 12), StandardCharsets.UTF_8)));
    }

    /** Updates backup preferences inside the existing consent. */
    public void setBackup(boolean enabled, boolean wifiOnly, boolean chargingOnly) throws Exception {
        Consent c = consent();
        c.backup = enabled;
        c.wifiOnly = wifiOnly;
        c.chargingOnly = chargingOnly;
        write((SecretKey) keys().getKey(ALIAS, null), c);
        log("backup", enabled ? "on" : "off");
    }

    /** R0.8: allows or forbids the mailbox fallback inside the existing consent. */
    public void setFallback(boolean allow) throws Exception {
        Consent c = consent();
        c.fallback = allow;
        write((SecretKey) keys().getKey(ALIAS, null), c);
        log("fallback", allow ? "on" : "off");
    }

    // ---- R0.8 instant wake (UnifiedPush) ------------------------------------
    // The token, endpoint and keys are not secret from Android (they are
    // delivery capabilities, not credentials for reading files); they stay in
    // app-private preferences excluded from backup.

    public String wakeToken() { return prefs().getString("wake_token", ""); }
    public String wakeDistributor() { return prefs().getString("wake_distributor", ""); }
    public String wakeEndpoint() { return prefs().getString("wake_endpoint", ""); }

    public void startWake(String token, String distributor, String keysJson) {
        prefs().edit().putString("wake_token", token).putString("wake_distributor", distributor)
                .putString("wake_keys", keysJson).remove("wake_endpoint").commit();
        log("wake", "requested");
    }

    public void setWakeEndpoint(String endpoint) {
        prefs().edit().putString("wake_endpoint", endpoint).commit();
        log("wake", "on");
    }

    public void stopWake(String why) {
        boolean had = !wakeToken().isEmpty();
        prefs().edit().remove("wake_token").remove("wake_distributor").remove("wake_keys").remove("wake_endpoint")
                .putBoolean("wake_clear_pending", had).commit();
        if (had) log("wake", why);
    }

    /** The registration to send to the computer, or null when unchanged/none. */
    public JSONObject wakeJson() {
        try {
            if (!wakeEndpoint().isEmpty()) {
                JSONObject k = new JSONObject(prefs().getString("wake_keys", "{}"));
                return new JSONObject().put("endpoint", wakeEndpoint()).put("p256dh", k.optString("p256dh")).put("auth", k.optString("auth"));
            }
            if (prefs().getBoolean("wake_clear_pending", false)) return new JSONObject().put("endpoint", "");
        } catch (Exception ignored) { /* no wake */ }
        return null;
    }

    public long lastWake() { return prefs().getLong("last_wake", 0); }

    void woke(long now) { prefs().edit().putLong("last_wake", now).apply(); }

    public String fallbackBudget() { return prefs().getString("fb_budget", "{}"); }

    void setFallbackBudget(String json) { prefs().edit().putString("fb_budget", json).apply(); }

    /** Ends ongoing recovery. History stays until the computer is removed. */
    public void disable(String why) {
        prefs().edit().remove("consent").remove("state").remove("paused_until").remove("serving")
                .remove("wake_token").remove("wake_endpoint").remove("wake_keys").remove("wake_distributor").commit();
        try { keys().deleteEntry(ALIAS); } catch (Exception ignored) { /* nothing stored */ }
        log("disabled", why);
    }

    /** Removes everything, including history (Remove computer). */
    public void clearAll() {
        prefs().edit().clear().commit();
        try { keys().deleteEntry(ALIAS); } catch (Exception ignored) { /* nothing stored */ }
    }

    /** The core's personal.Enrolment JSON for this consent and pairing. */
    public String enrolmentJson(PersonalStore.Record r, Consent c) throws Exception {
        JSONObject w = r.window;
        JSONObject e = new JSONObject()
                .put("seed", w.getString("seed")).put("secret", w.getString("secret")).put("pin", w.getString("pin"))
                .put("servers", new JSONArray(c.servers)).put("since", c.since).put("until", c.until)
                .put("backup", new JSONObject().put("enabled", c.backup).put("wifi_only", c.wifiOnly).put("charging_only", c.chargingOnly));
        if (c.stop != null) e.put("stop", c.stop);
        return e.toString();
    }

    // ---- non-secret bookkeeping ------------------------------------------------

    public String stateJson() { return prefs().getString("state", "{}"); }

    public void setState(String json) { prefs().edit().putString("state", json).apply(); }

    public long pausedUntil() { return prefs().getLong("paused_until", 0); }

    public boolean paused() { return pausedUntil() > System.currentTimeMillis(); }

    public void pause(long until) {
        prefs().edit().putLong("paused_until", until).apply();
        log("paused", "");
    }

    public void resume() {
        prefs().edit().remove("paused_until").apply();
        log("resumed", "");
    }

    /** R0.9: the newest saved copy the trusted Mac reported (counts and times only). */
    public static final class SavedCopy {
        public final long at;
        public final int files;
        public final long bytes;
        public final boolean complete, versions, offMac;

        SavedCopy(long at, int files, long bytes, boolean complete, boolean versions, boolean offMac) {
            this.at = at; this.files = files; this.bytes = bytes;
            this.complete = complete; this.versions = versions; this.offMac = offMac;
        }
    }

    /** Parses the saved-copy notice from the core's check-in state, or null. */
    public static SavedCopy savedCopy(String stateJson) {
        try {
            JSONObject o = new JSONObject(stateJson).optJSONObject("saved");
            if (o == null || o.optLong("at") <= 0) return null;
            return new SavedCopy(o.getLong("at"), Math.max(0, o.optInt("files")), Math.max(0, o.optLong("bytes")),
                    o.optBoolean("complete"), o.optBoolean("versions"), o.optBoolean("off_mac"));
        } catch (Exception e) {
            return null;
        }
    }

    public SavedCopy savedCopy() { return savedCopy(stateJson()); }

    public long lastCheckIn() { return prefs().getLong("last_checkin", 0); }

    public long lastContact() { return prefs().getLong("last_contact", 0); }

    public String lastProblem() { return prefs().getString("last_problem", ""); }

    void checkedIn(long now, boolean contact, String problem) {
        SharedPreferences.Editor e = prefs().edit().putLong("last_checkin", now).putString("last_problem", problem);
        if (contact) e.putLong("last_contact", now);
        e.apply();
    }

    /** The job currently being served, or "". */
    public String serving() { return prefs().getString("serving", ""); }

    void setServing(String job) {
        if (job.isEmpty()) prefs().edit().remove("serving").apply();
        else prefs().edit().putString("serving", job).apply();
    }

    /** One activity-history entry. Counts and reasons only, never file names. */
    public static final class Entry {
        public final long time;
        public final String kind, detail;

        Entry(long time, String kind, String detail) { this.time = time; this.kind = kind; this.detail = detail; }
    }

    public synchronized void log(String kind, String detail) {
        JSONArray h;
        try { h = new JSONArray(prefs().getString("history", "[]")); } catch (Exception e) { h = new JSONArray(); }
        JSONArray out = new JSONArray();
        int start = Math.max(0, h.length() - (MAX_HISTORY - 1));
        for (int i = start; i < h.length(); i++) out.put(h.opt(i));
        try {
            out.put(new JSONObject().put("t", System.currentTimeMillis()).put("k", kind).put("d", detail));
        } catch (Exception ignored) { return; }
        prefs().edit().putString("history", out.toString()).apply();
    }

    public List<Entry> history() {
        List<Entry> out = new ArrayList<>();
        try {
            JSONArray h = new JSONArray(prefs().getString("history", "[]"));
            for (int i = h.length() - 1; i >= 0; i--) {
                JSONObject o = h.getJSONObject(i);
                out.add(new Entry(o.getLong("t"), o.getString("k"), o.optString("d")));
            }
        } catch (Exception ignored) { /* empty history */ }
        return out;
    }
}
