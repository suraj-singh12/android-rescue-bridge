package com.androidrescue.remote.companion.session;

import android.app.ActivityManager;
import android.app.ForegroundServiceStartNotAllowedException;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.net.ConnectivityManager;
import android.net.NetworkCapabilities;
import android.os.BatteryManager;
import android.os.PowerManager;

import com.androidrescue.remote.companion.BuildConfig;
import com.androidrescue.remote.companion.core.Core;

import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;

/**
 * One R0.7 check-in: read local restrictions, ask the core to poll the
 * sealed mailbox, then act on its decision. Runs on a background thread
 * from the check-in job or from "Check now" in the app.
 */
public final class PersistentController {
    private PersistentController() {}

    /** Outcome of a check-in for the caller. */
    public static final class Outcome {
        public String action = "none";
        public String job = "", kind = "", error = "";
        /** R0.8: the request allows the mailbox fallback. */
        public boolean fallback;
        public final ArrayList<String> scopes = new ArrayList<>();
        /** True when serving must be hosted by the caller (foreground start not allowed). */
        public boolean hostInJob;
    }

    /** Local conditions that limit or block ongoing recovery. */
    public static final class Conditions {
        public final List<String> restrictions = new ArrayList<>();
        public boolean blocked;
        public int battery = -1;
        public boolean charging, unmetered;
        public String network = "";
    }

    public static boolean notificationsVisible(Context ctx) {
        NotificationManager nm = ctx.getSystemService(NotificationManager.class);
        if (nm == null || !nm.areNotificationsEnabled()) return false;
        Notifications.ensureChannels(ctx);
        NotificationChannel ch = nm.getNotificationChannel(Notifications.CHANNEL_SESSION);
        return ch != null && ch.getImportance() != NotificationManager.IMPORTANCE_NONE;
    }

    public static Conditions conditions(Context ctx, PersonalStore.Record r) {
        Conditions c = new Conditions();
        if (!notificationsVisible(ctx)) {
            c.restrictions.add("notifications");
            c.blocked = true; // recovery must always be visible with Stop
        }
        if (r == null || r.available.isEmpty()) {
            c.restrictions.add("folders");
            c.blocked = true;
        } else if (r.available.size() < r.names.size()) {
            c.restrictions.add("folders");
        }
        PowerManager pm = ctx.getSystemService(PowerManager.class);
        if (pm != null && !pm.isIgnoringBatteryOptimizations(ctx.getPackageName())) c.restrictions.add("battery");
        if (pm != null && pm.isPowerSaveMode()) c.restrictions.add("battery_saver");
        ActivityManager am = ctx.getSystemService(ActivityManager.class);
        if (am != null && am.isBackgroundRestricted()) c.restrictions.add("background");
        ConnectivityManager cm = ctx.getSystemService(ConnectivityManager.class);
        if (cm != null) {
            if (cm.getRestrictBackgroundStatus() == ConnectivityManager.RESTRICT_BACKGROUND_STATUS_ENABLED) c.restrictions.add("data_saver");
            NetworkCapabilities caps = cm.getNetworkCapabilities(cm.getActiveNetwork());
            if (caps != null) {
                c.unmetered = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED);
                c.network = caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ? "wifi"
                        : caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) ? "cellular" : "other";
            }
        }
        // Sticky broadcast read without registering a receiver.
        Intent b = ctx.registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
        if (b != null) {
            int level = b.getIntExtra(BatteryManager.EXTRA_LEVEL, -1), scale = b.getIntExtra(BatteryManager.EXTRA_SCALE, -1);
            if (level >= 0 && scale > 0) c.battery = level * 100 / scale;
            int status = b.getIntExtra(BatteryManager.EXTRA_STATUS, -1);
            c.charging = status == BatteryManager.BATTERY_STATUS_CHARGING || status == BatteryManager.BATTERY_STATUS_FULL;
        }
        if (c.battery >= 0 && c.battery < 15 && !c.charging) c.restrictions.add("low_battery");
        return c;
    }

    static String input(Context ctx, PersistentStore ps, PersonalStore.Record r, PersistentStore.Consent consent, Conditions c) throws Exception {
        JSONObject presence = new JSONObject().put("battery", c.battery).put("charging", c.charging)
                .put("network", c.network).put("unmetered", c.unmetered)
                .put("checkin_s", PersistentStore.INTERVAL_MS / 1000).put("folders", r == null ? 0 : r.available.size())
                .put("restrictions", new JSONArray(c.restrictions)).put("version", BuildConfig.VERSION_NAME)
                .put("fast", c.charging).put("wake", !ps.wakeEndpoint().isEmpty()).put("fallback", consent.fallback);
        JSONObject in = new JSONObject()
                .put("enrolment", new JSONObject(ps.enrolmentJson(r, consent)))
                .put("state", new JSONObject(ps.stateJson()))
                .put("presence", presence)
                .put("presence_every_s", 3600)
                .put("paused", ps.paused())
                .put("blocked", c.blocked);
        JSONObject wake = ps.wakeJson();
        if (wake != null) in.put("wake", wake);
        // R0.12: the owner's synchronisation choice (and an "off" once it was on).
        try {
            JSONObject sync = new SyncStore(ctx).input();
            if (sync != null) in.put("sync", sync);
        } catch (Exception e) {
            ps.log("check_failed", "sync");
        }
        return in.toString();
    }

    /** Runs one check-in. Never throws; problems are logged and returned. */
    public static Outcome checkIn(Context ctx) {
        Outcome out = new Outcome();
        PersistentStore ps = new PersistentStore(ctx);
        if (!BuildConfig.DEBUG || !ps.enabled()) {
            PersistentScheduler.cancel(ctx);
            out.action = "disabled";
            return out;
        }
        PersonalStore store = new PersonalStore(ctx);
        if (!store.exists()) {
            ps.disable("pairing missing");
            PersistentScheduler.cancel(ctx);
            out.action = "disabled";
            return out;
        }
        PersonalStore.Record r;
        PersistentStore.Consent consent;
        try {
            r = store.readAvailable();
            consent = ps.consent();
        } catch (Exception e) {
            ps.checkedIn(System.currentTimeMillis(), false, "record");
            ps.log("check_failed", "record");
            out.error = "record";
            return out;
        }
        Conditions c = conditions(ctx, r);
        String result;
        try {
            result = Core.get().checkIn(input(ctx, ps, r, consent, c));
        } catch (Exception e) {
            out.error = "core";
            ps.checkedIn(System.currentTimeMillis(), false, out.error);
            return out;
        }
        try {
            JSONObject res = new JSONObject(result);
            out.action = res.optString("action", "none");
            out.error = res.optString("error");
            out.job = res.optString("job");
            out.kind = res.optString("kind");
            out.fallback = res.optBoolean("fallback");
            JSONArray sc = res.optJSONArray("scopes");
            if (sc != null) for (int i = 0; i < sc.length(); i++) out.scopes.add(sc.getString(i));
            JSONObject st = res.optJSONObject("state");
            if (st != null) ps.setState(st.toString());
        } catch (Exception e) {
            out.error = "core";
        }
        if (c.charging) PersistentScheduler.fast(ctx);
        long now = System.currentTimeMillis();
        boolean contact = out.error.isEmpty() || out.error.equals("mailbox_post");
        String previous = ps.lastProblem();
        ps.checkedIn(now, contact, out.error);
        if (!out.error.isEmpty() && !out.error.equals(previous)) ps.log("check_failed", out.error);
        if (out.error.isEmpty() && !previous.isEmpty()) ps.log("check_ok", "");
        switch (out.action) {
            case "forget":
                endOngoing(ctx, ps, "computer removed this phone");
                break;
            case "emergency_stop":
                endOngoing(ctx, ps, "emergency stop code");
                break;
            case "expired":
                endOngoing(ctx, ps, "consent period ended");
                break;
            case "ask":
                // R0.10: changes always need the owner; never served unattended.
                ps.log("manage_request", "");
                new ManageStore(ctx).setRequest(out.job, System.currentTimeMillis() + 3 * 86_400_000L);
                Notifications.notifyManageRequest(ctx, out.job);
                break;
            case "serve":
                ps.log("sync".equals(out.kind) ? "sync_request" : "request", out.kind);
                if (!PersistentService.start(ctx, out.job, out.kind, out.scopes, out.fallback)) out.hostInJob = true;
                break;
            default:
                break;
        }
        return out;
    }

    static void endOngoing(Context ctx, PersistentStore ps, String why) {
        new ManageStore(ctx).clearRequest();
        new SyncStore(ctx).turnOff();
        UnifiedPush.unregister(ctx, why);
        ps.disable(why);
        PersistentScheduler.cancel(ctx);
        PersistentService.stop(ctx, "revoked");
        Notifications.notifyStatus(ctx, why);
    }

    /** Foreground start from the background may be refused by Android. */
    static boolean refused(RuntimeException e) {
        return e instanceof ForegroundServiceStartNotAllowedException || e instanceof IllegalStateException
                || e instanceof SecurityException;
    }
}
