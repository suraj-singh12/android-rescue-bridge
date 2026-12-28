package com.androidrescue.remote.companion.session;

import android.app.Notification;
import android.app.NotificationManager;
import android.content.Context;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.CoreListener;
import com.androidrescue.remote.companion.core.CoreSession;
import com.androidrescue.remote.companion.saf.SafFileManager;
import com.androidrescue.remote.companion.saf.SafFileSource;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.json.JSONArray;
import org.json.JSONObject;

/**
 * One visible serving window for a request from the trusted computer.
 * Hosted by PersistentService (foreground) or, when Android refuses a
 * foreground start, by the check-in job. The notification with Stop is
 * shown for the whole window in both cases. At most one exists.
 */
// Holds only the application context, so the static current window cannot leak an activity or service.
@android.annotation.SuppressLint("StaticFieldLeak")
public final class PersistentServer {
    /** Serving window length. The phone serves again at a later check-in if needed. */
    static final int WINDOW_SECONDS = 3600;
    static final int IDLE_SECONDS = 300;
    private static final Object LOCK = new Object();
    private static PersistentServer current;

    public interface Poster { void post(Notification n); }

    private final Context ctx;
    private final String job, kind, host;
    private final Runnable onEnd;
    private final PersistentStore ps;
    private final boolean wifiOnly, chargingOnly;
    private final List<String> scopes;
    private final Handler main = new Handler(Looper.getMainLooper());
    private CoreSession session;
    private Poster poster;
    private volatile long bytes;
    private volatile int changes;
    private long changeUntil, viewUntil;
    private boolean broad;
    private volatile boolean connected, ended, viaMailbox;
    private long lastPost;
    private ConnectivityManager.NetworkCallback callback;
    private long until;
    // R0.12 synchronisation window (kind "sync").
    private volatile long needBytes = -1, totalBytes, rate, eta = -1;
    private volatile boolean relayed, syncConnected;
    private volatile int needFiles;
    /** Synchronisation window length; the engine ends earlier once the Mac has everything. */
    static final int SYNC_MINUTES = 60;

    private PersistentServer(Context ctx, String job, String kind, String host, List<String> scopes,
                             boolean wifiOnly, boolean chargingOnly, Runnable onEnd) {
        this.ctx = ctx.getApplicationContext();
        this.job = job;
        this.kind = kind;
        this.host = host;
        this.scopes = scopes;
        this.wifiOnly = wifiOnly;
        this.chargingOnly = chargingOnly;
        this.onEnd = onEnd;
        this.ps = new PersistentStore(ctx);
    }

    public static PersistentServer current() { synchronized (LOCK) { return current; } }

    /** Stops the current window, if any (Stop in the app or notification). */
    public static boolean stopCurrent(String reason) {
        PersistentServer s = current();
        if (s == null) return false;
        s.stop(reason);
        return true;
    }

    public String job() { return job; }
    public String kind() { return kind; }
    public long bytes() { return bytes; }
    /** R0.10: changes made in this window (counts only). */
    public int changes() { return changes; }
    /** R0.10: when the owner's approval for changes ends (0 = read-only window). */
    public long changeUntil() { return changeUntil; }
    public boolean manage() { return "manage".equals(kind); }
    /** R0.12: a synchronisation window with the built-in engine. */
    public boolean sync() { return "sync".equals(kind); }
    public long needBytes() { return needBytes; }
    public long totalBytes() { return totalBytes; }
    public int needFiles() { return needFiles; }
    public long rate() { return rate; }
    public long eta() { return eta; }
    public boolean relayed() { return relayed; }
    public boolean syncConnected() { return syncConnected; }
    public boolean connected() { return connected || viaMailbox; }
    public boolean viaMailbox() { return viaMailbox; }
    public long until() { return until; }

    /**
     * Prepares a window if ongoing recovery is still consented, visible and
     * within the original folders. Returns null when it must not serve.
     */
    public static PersistentServer create(Context ctx, String job, String kind, List<String> requested,
                                          String host, Runnable onEnd) {
        return create(ctx, job, kind, requested, host, false, onEnd);
    }

    /**
     * R0.10: a file-management window the owner approved on this phone a
     * moment ago, for the folders opened for changes, until untilMs. It
     * never starts from a check-in by itself.
     */
    public static PersistentServer createManage(Context ctx, String job, long untilMs, String host, Runnable onEnd) {
        return createManage(ctx, job, untilMs, host, false, true, onEnd);
    }

    /**
     * R0.11: all = the owner chose "All shared storage" on the approval
     * screen (offered only while StorageAccess.available()); changes =
     * the owner also allowed changes there (otherwise view and download
     * only). Folder windows keep the R0.10 behaviour.
     */
    public static PersistentServer createManage(Context ctx, String job, long untilMs, String host, boolean all, boolean changes,
                                                Runnable onEnd) {
        if (all) return createBroad(ctx, job, untilMs, host, changes, onEnd);
        PersistentStore ps = new PersistentStore(ctx);
        PersonalStore.Record r;
        PersistentStore.Consent c;
        try {
            if (!ps.enabled()) return null;
            r = new PersonalStore(ctx).readAvailable();
            c = ps.consent();
        } catch (Exception e) {
            ps.log("serve_refused", "record");
            return null;
        }
        PersistentController.Conditions cond = PersistentController.conditions(ctx, r);
        List<ManageStore.Folder> folders = new ManageStore(ctx).folders();
        long now = System.currentTimeMillis();
        if (cond.blocked || folders.isEmpty() || untilMs <= now + 60_000) {
            ps.log("serve_refused", cond.blocked ? String.join(",", cond.restrictions) : "manage");
            return null;
        }
        List<String> names = new ArrayList<>();
        Map<String, Uri> trees = new LinkedHashMap<>();
        for (ManageStore.Folder f : folders) {
            names.add(f.name);
            trees.put(f.name, f.tree);
        }
        PersistentServer s = new PersistentServer(ctx, job, "manage", host, names, false, false, onEnd);
        s.changeUntil = untilMs;
        try {
            JSONObject cfg = new JSONObject()
                    .put("scopes", new JSONArray(names)).put("ttl_seconds", Math.max(60, (untilMs - now) / 1000))
                    .put("personal_window", r.window).put("mailbox", new JSONArray(c.servers))
                    .put("job", job).put("host", host).put("idle_serve_seconds", IDLE_SECONDS).put("p2p", true)
                    .put("manage", new JSONObject().put("scopes", new JSONArray(names)).put("until_ms", untilMs));
            synchronized (LOCK) {
                if (current != null) return null;
                s.session = Core.get().newManageSession(cfg.toString(), new SafFileSource(ctx.getContentResolver(), trees),
                        new SafFileManager(ctx.getContentResolver(), trees), s.listener());
                current = s;
            }
        } catch (Exception e) {
            ps.log("serve_refused", "core");
            return null;
        }
        ps.log("manage_approved", names.size() + "," + Math.round((untilMs - now) / 60000.0));
        return s;
    }

    private static PersistentServer createBroad(Context ctx, String job, long untilMs, String host, boolean changes, Runnable onEnd) {
        PersistentStore ps = new PersistentStore(ctx);
        PersonalStore.Record r;
        PersistentStore.Consent c;
        try {
            if (!ps.enabled()) return null;
            r = new PersonalStore(ctx).readAvailable();
            c = ps.consent();
        } catch (Exception e) {
            ps.log("serve_refused", "record");
            return null;
        }
        StorageAccess sa = new StorageAccess(ctx);
        PersistentController.Conditions cond = PersistentController.conditions(ctx, r);
        List<StorageAccess.Root> roots = sa.available() ? sa.roots() : new ArrayList<>();
        long now = System.currentTimeMillis();
        if (cond.blocked || roots.isEmpty() || untilMs <= now + 60_000 || untilMs > now + 61 * 60_000L) {
            ps.log("serve_refused", cond.blocked ? String.join(",", cond.restrictions) : "all_files");
            return null;
        }
        List<String> names = new ArrayList<>();
        JSONArray rj = new JSONArray();
        try {
            for (StorageAccess.Root root : roots) {
                names.add(root.name);
                rj.put(new JSONObject().put("name", root.name).put("path", root.path));
            }
        } catch (Exception e) {
            return null;
        }
        PersistentServer s = new PersistentServer(ctx, job, "manage", host, names, false, false, onEnd);
        s.changeUntil = changes ? untilMs : 0;
        s.broad = true;
        s.viewUntil = untilMs;
        try {
            JSONObject cfg = new JSONObject()
                    .put("scopes", new JSONArray(names)).put("ttl_seconds", Math.max(60, (untilMs - now) / 1000))
                    .put("personal_window", r.window).put("mailbox", new JSONArray(c.servers))
                    .put("job", job).put("host", host).put("idle_serve_seconds", IDLE_SECONDS).put("p2p", true)
                    .put("broad", new JSONObject().put("roots", rj).put("changes", changes).put("until_ms", untilMs));
            synchronized (LOCK) {
                if (current != null) return null;
                s.session = Core.get().newBroadSession(cfg.toString(), s.listener());
                current = s;
            }
        } catch (Exception e) {
            ps.log("serve_refused", "core");
            return null;
        }
        ps.log("manage_approved", "all," + (changes ? "change" : "view") + "," + Math.round((untilMs - now) / 60000.0));
        return s;
    }

    /** R0.11: a window over all shared storage. */
    public boolean broad() { return broad; }
    /** R0.11: when a broad window's approval ends (view or change). */
    public long viewUntil() { return viewUntil; }

    /**
     * R0.12: one synchronisation window, for a request from the paired Mac
     * (job) or the owner's "Synchronise now" (job ""). Only while the owner
     * keeps synchronisation on, Android grants the access the engine needs,
     * the Mac has answered, and within the owner's Wi-Fi, charging and
     * battery choices. The engine only sends; it never changes the phone.
     */
    public static PersistentServer createSync(Context ctx, String job, String host, Runnable onEnd) {
        PersistentStore ps = new PersistentStore(ctx);
        SyncStore ss = new SyncStore(ctx);
        PersonalStore.Record r;
        PersistentStore.Consent c;
        try {
            if (!ps.enabled() || ps.paused() || !ss.enabled()) return null;
            r = new PersonalStore(ctx).readAvailable();
            c = ps.consent();
        } catch (Exception e) {
            ps.log("serve_refused", "record");
            return null;
        }
        String refusal = null;
        PersistentController.Conditions cond = PersistentController.conditions(ctx, r);
        JSONObject mac = null;
        try { mac = new JSONObject(ps.stateJson()).optJSONObject("sync_mac"); } catch (Exception ignored) { /* none */ }
        JSONArray folders = new JSONArray();
        try {
            for (SyncStore.Folder f : ss.folders()) {
                java.io.File d = new java.io.File(f.path);
                if (d.isDirectory() && d.canRead()) folders.put(f.json());
            }
        } catch (Exception ignored) { /* none */ }
        if (cond.restrictions.contains("notifications")) refusal = "notifications";
        else if (!ss.ready()) refusal = "all_files";
        else if (mac == null) refusal = "sync_unlinked";
        else if (folders.length() == 0) refusal = "folders";
        else if (ss.wifiOnly() && !cond.unmetered) refusal = "conditions";
        else if (ss.chargingOnly() && !cond.charging) refusal = "conditions";
        else if (!cond.charging && cond.battery >= 0 && cond.battery < 20) refusal = "low_battery";
        if (refusal != null) {
            ps.log("serve_refused", refusal);
            if (!job.isEmpty()) ps.setState(Core.get().recordServed(ps.stateJson(), job, "error"));
            return null;
        }
        List<String> labels = new ArrayList<>();
        for (int i = 0; i < folders.length(); i++) labels.add(folders.optJSONObject(i).optString("label"));
        PersistentServer s = new PersistentServer(ctx, job, "sync", host, labels, ss.wifiOnly(), ss.chargingOnly(), onEnd);
        long untilMs = System.currentTimeMillis() + SYNC_MINUTES * 60_000L;
        try {
            JSONObject cfg = new JSONObject().put("binary", ss.engine()).put("home", ss.home().getAbsolutePath())
                    .put("tmp", ss.tmp().getAbsolutePath()).put("folders", folders).put("mac", mac)
                    .put("until_ms", untilMs).put("idle_seconds", IDLE_SECONDS).put("host", host);
            if (!job.isEmpty()) cfg.put("job", job).put("personal_window", r.window).put("mailbox", new JSONArray(c.servers));
            synchronized (LOCK) {
                if (current != null) return null;
                s.session = Core.get().newSyncSession(cfg.toString(), s.listener());
                current = s;
            }
        } catch (Exception e) {
            ps.log("serve_refused", "core");
            return null;
        }
        s.until = untilMs;
        return s;
    }

    /** Storage behind each folder for the computer's display (read-only windows). */
    static JSONObject space(Context ctx, Map<String, Uri> trees) throws Exception {
        JSONObject out = new JSONObject();
        for (Map.Entry<String, Uri> e : trees.entrySet()) {
            long[] sp = SafFileManager.space(ctx.getContentResolver(), e.getValue());
            out.put(e.getKey(), new JSONObject().put("free", sp[0]).put("total", sp[1]));
        }
        return out;
    }

    /** fallbackRequested: the computer's request allows the mailbox fallback. */
    public static PersistentServer create(Context ctx, String job, String kind, List<String> requested,
                                          String host, boolean fallbackRequested, Runnable onEnd) {
        if ("manage".equals(kind)) return null; // only createManage, after the owner approves
        if ("sync".equals(kind)) return createSync(ctx, job, host, onEnd);
        PersistentStore ps = new PersistentStore(ctx);
        PersonalStore.Record r;
        PersistentStore.Consent c;
        try {
            if (!ps.enabled() || ps.paused()) return null;
            r = new PersonalStore(ctx).readAvailable();
            c = ps.consent();
        } catch (Exception e) {
            ps.log("serve_refused", "record");
            return null;
        }
        PersistentController.Conditions cond = PersistentController.conditions(ctx, r);
        if (cond.blocked) {
            ps.log("serve_refused", String.join(",", cond.restrictions));
            ps.setState(Core.get().recordServed(ps.stateJson(), job, "error"));
            return null;
        }
        // Never widen scope: only originally authorised folders whose grant remains.
        List<String> names = new ArrayList<>();
        for (String n : r.available) if (requested == null || requested.isEmpty() || requested.contains(n)) names.add(n);
        if (names.isEmpty()) {
            ps.log("serve_refused", "folders");
            ps.setState(Core.get().recordServed(ps.stateJson(), job, "error"));
            return null;
        }
        boolean backup = "backup".equals(kind);
        PersistentServer s = new PersistentServer(ctx, job, kind, host, names,
                backup && c.wifiOnly, backup && c.chargingOnly, onEnd);
        Map<String, Uri> trees = new LinkedHashMap<>();
        for (int i = 0; i < r.available.size(); i++) {
            if (names.contains(r.available.get(i))) trees.put(r.available.get(i), r.availableTrees.get(i));
        }
        try {
            JSONObject cfg = new JSONObject()
                    .put("scopes", new JSONArray(names)).put("ttl_seconds", WINDOW_SECONDS)
                    .put("personal_window", r.window).put("mailbox", new JSONArray(c.servers))
                    .put("job", job).put("host", host).put("idle_serve_seconds", IDLE_SECONDS).put("p2p", true)
                    .put("space", space(ctx, trees));
            if (fallbackRequested && c.fallback) {
                cfg.put("fallback", true).put("fallback_budget", new JSONObject(ps.fallbackBudget()));
            }
            synchronized (LOCK) {
                if (current != null) return null;
                s.session = Core.get().newSession(cfg.toString(), new SafFileSource(ctx.getContentResolver(), trees), s.listener());
                current = s;
            }
        } catch (Exception e) {
            ps.log("serve_refused", "core");
            return null;
        }
        return s;
    }

    private CoreListener listener() {
        return new CoreListener() {
            @Override public void onApprovalRequest(long requestId, String desktopName, String desktopKey, String sas) {
                // Ongoing recovery never asks the owner; anything that would is refused.
                session.deny(requestId);
            }

            @Override public void onEvent(String json) { main.post(() -> handle(json)); }
        };
    }

    public void start(Poster poster) {
        this.poster = poster;
        ps.setServing(job);
        ps.log("serving", host + "," + kind);
        if (sync()) {
            // The engine takes about a second to answer: never on the main thread.
            new Thread(() -> {
                try {
                    session.start();
                } catch (Exception e) {
                    main.post(() -> stop("error"));
                }
            }, "arr-sync-start").start();
            main.post(this::registerNetwork);
            post(true);
            main.postDelayed(this::watchPermission, 2000);
            return;
        }
        try {
            session.start();
        } catch (Exception e) {
            stop("error");
            return;
        }
        until = session.expiresAtUnixMs();
        main.post(this::registerNetwork);
        post(true);
        if (broad) main.postDelayed(this::watchPermission, 2000);
    }

    /** R0.11: turning off All files access in Android settings ends the window at once. */
    private void watchPermission() {
        if (ended) return;
        StorageAccess sa = new StorageAccess(ctx);
        if (!sa.granted() || (sync() && !new SyncStore(ctx).enabled())) {
            sa.checkWithdrawn();
            stop(sa.granted() ? "stopped" : "permission");
            return;
        }
        main.postDelayed(this::watchPermission, 2000);
    }

    public void stop(String reason) {
        CoreSession s = session;
        if (s != null && !ended) s.stopWithReason(reason);
        main.post(() -> finish(reason));
    }

    private void handle(String json) {
        if (ended) return;
        CoreEvent ev = CoreEvent.parse(json);
        if (ev == null) return;
        switch (ev.type) {
            case "state":
                if ("ended".equals(ev.state)) {
                    finish("");
                    return;
                }
                if ("connected".equals(ev.state) && !connected) {
                    connected = true;
                    ps.log("connected", "p2p".equals(ev.path) ? "direct" : ev.path);
                    post(true);
                }
                if (sync() && "waiting".equals(ev.state)) syncConnected = false;
                break;
            case "sync":
                try {
                    JSONObject o = new JSONObject(json);
                    syncConnected = o.optBoolean("connected");
                    relayed = o.optBoolean("relayed");
                    needBytes = o.optLong("need_bytes", -1);
                    totalBytes = o.optLong("total_bytes");
                    needFiles = o.optInt("need_files");
                    rate = o.optLong("rate");
                    eta = o.optLong("eta_s", -1);
                    bytes = o.optLong("sent_bytes", bytes);
                } catch (Exception ignored) { /* keep the previous view */ }
                post(false);
                break;
            case "progress":
                if (ev.bytesServed >= 0) bytes = ev.bytesServed;
                post(false);
                break;
            case "change":
                changes++;
                post(false);
                break;
            case "fallback":
                try {
                    JSONObject b = new JSONObject(json).optJSONObject("budget");
                    if (b != null) ps.setFallbackBudget(b.toString());
                } catch (Exception ignored) { /* keep the previous budget */ }
                if (!viaMailbox) {
                    viaMailbox = true;
                    ps.log("connected", "mailbox");
                    post(true);
                }
                break;
            default:
                break;
        }
    }

    private void post(boolean force) {
        if (poster == null || ended) return;
        long now = SystemClock.elapsedRealtime();
        if (!force && now - lastPost < 1000) return;
        lastPost = now;
        poster.post(Notifications.buildPersistent(ctx, this));
    }

    private void finish(String reason) {
        if (ended) return;
        ended = true;
        unregisterNetwork();
        String cause = session != null ? session.endCause() : "";
        if (cause == null || cause.isEmpty()) cause = reason.isEmpty() ? "window" : reason;
        if (session != null && !sync()) session.stop(); // a sync engine is already stopping
        if (!job.isEmpty()) ps.setState(Core.get().recordServed(ps.stateJson(), job, cause));
        ps.setServing("");
        ps.log(sync() ? "sync_ended" : "ended", cause + "," + bytes);
        if (sync()) new SyncStore(ctx).recordWindow(cause, bytes);
        if (changes > 0) ps.log("changed", String.valueOf(changes));
        ctx.getSystemService(NotificationManager.class).cancel(Notifications.ID_PERSISTENT);
        synchronized (LOCK) {
            if (current == this) current = null;
        }
        if ("window".equals(cause) || "system".equals(cause)) PersistentScheduler.soon(ctx);
        if (onEnd != null) onEnd.run();
    }

    private void registerNetwork() {
        ConnectivityManager cm = ctx.getSystemService(ConnectivityManager.class);
        if (cm == null || ended) return;
        callback = new ConnectivityManager.NetworkCallback() {
            private boolean initial = true;

            @Override public void onAvailable(Network n) {
                if (initial) { initial = false; return; }
                changed();
            }

            @Override public void onLost(Network n) { changed(); }

            @Override public void onCapabilitiesChanged(Network n, NetworkCapabilities caps) {
                if (wifiOnly && !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)) stop("conditions");
            }
        };
        try {
            cm.registerDefaultNetworkCallback(callback, main);
        } catch (RuntimeException e) {
            callback = null;
        }
        if (chargingOnly) main.postDelayed(this::checkCharging, 30_000);
    }

    private final Runnable debounced = () -> { if (!ended && session != null) session.networkChanged(); };

    private void changed() {
        main.removeCallbacks(debounced);
        main.postDelayed(debounced, 300);
    }

    private void checkCharging() {
        if (ended) return;
        if (!PersistentController.conditions(ctx, null).charging) stop("conditions");
        else main.postDelayed(this::checkCharging, 30_000);
    }

    private void unregisterNetwork() {
        main.removeCallbacks(debounced);
        if (callback == null) return;
        try { ctx.getSystemService(ConnectivityManager.class).unregisterNetworkCallback(callback); }
        catch (RuntimeException ignored) { /* already gone */ }
        callback = null;
    }
}
