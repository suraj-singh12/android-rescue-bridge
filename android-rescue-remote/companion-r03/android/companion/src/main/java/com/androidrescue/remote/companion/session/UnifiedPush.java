package com.androidrescue.remote.companion.session;

import android.app.BroadcastOptions;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.os.Build;
import android.os.SystemClock;

import com.androidrescue.remote.companion.BuildConfig;
import com.androidrescue.remote.companion.core.Core;

import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

/**
 * R0.8 optional instant wake through a UnifiedPush distributor (for example
 * the ntfy app), following UnifiedPush AND_3.0.0. Debug builds only. A
 * delivery carries no instruction: it only makes Companion run its normal
 * authenticated check-in now instead of at the next scheduled one.
 */
public final class UnifiedPush {
    public static final String REGISTER = "org.unifiedpush.android.distributor.REGISTER";
    public static final String UNREGISTER = "org.unifiedpush.android.distributor.UNREGISTER";
    public static final String MESSAGE_ACK = "org.unifiedpush.android.distributor.MESSAGE_ACK";
    public static final String NEW_ENDPOINT = "org.unifiedpush.android.connector.NEW_ENDPOINT";
    public static final String MESSAGE = "org.unifiedpush.android.connector.MESSAGE";
    public static final String UNREGISTERED = "org.unifiedpush.android.connector.UNREGISTERED";
    public static final String REGISTRATION_FAILED = "org.unifiedpush.android.connector.REGISTRATION_FAILED";
    /** Wakes closer together than this only run one check-in. */
    static final long MIN_GAP_MS = 30_000;

    private UnifiedPush() {}

    /** Installed distributors (package names). */
    public static List<String> distributors(Context ctx) {
        List<String> out = new ArrayList<>();
        for (ResolveInfo ri : ctx.getPackageManager().queryBroadcastReceivers(new Intent(REGISTER), PackageManager.GET_RESOLVED_FILTER)) {
            if (ri.activityInfo != null && !ri.activityInfo.packageName.equals(ctx.getPackageName())) out.add(ri.activityInfo.packageName);
        }
        return out;
    }

    private static void send(Context ctx, String distributor, Intent i) {
        i.setPackage(distributor);
        if (Build.VERSION.SDK_INT >= 34) {
            // AND_3: share our identity instead of the dummy PendingIntent.
            BroadcastOptions o = BroadcastOptions.makeBasic();
            o.setShareIdentityEnabled(true);
            ctx.sendBroadcast(i, null, o.toBundle());
        } else {
            i.putExtra("pi", PendingIntent.getBroadcast(ctx, 0, new Intent("org.unifiedpush.dummy_app").setPackage("org.unifiedpush.dummy_app"),
                    PendingIntent.FLAG_IMMUTABLE));
            ctx.sendBroadcast(i);
        }
    }

    /** Starts a registration with the distributor; NEW_ENDPOINT completes it. */
    public static boolean register(Context ctx, String distributor) {
        if (!BuildConfig.DEBUG) return false;
        PersistentStore ps = new PersistentStore(ctx);
        if (!ps.enabled()) return false;
        String token = UUID.randomUUID().toString();
        ps.startWake(token, distributor, Core.get().newWakeKeys());
        send(ctx, distributor, new Intent(REGISTER).putExtra("token", token).putExtra("message", "Android Rescue · wake for recovery"));
        return true;
    }

    /** Ends instant wake locally and tells the distributor. */
    public static void unregister(Context ctx, String why) {
        PersistentStore ps = new PersistentStore(ctx);
        String token = ps.wakeToken(), d = ps.wakeDistributor();
        ps.stopWake(why);
        if (!token.isEmpty() && !d.isEmpty()) {
            try { send(ctx, d, new Intent(UNREGISTER).putExtra("token", token)); } catch (RuntimeException ignored) { /* distributor gone */ }
        }
    }

    /** Messaging receiver (debug manifest, exported as the spec requires). */
    public static final class Receiver extends BroadcastReceiver {
        @Override
        public void onReceive(Context ctx, Intent intent) {
            if (!BuildConfig.DEBUG || intent == null || intent.getAction() == null) return;
            PersistentStore ps = new PersistentStore(ctx);
            String token = intent.getStringExtra("token");
            // Unknown tokens are ignored (AND_3); another app cannot know ours.
            if (token == null || token.isEmpty() || !token.equals(ps.wakeToken()) || !ps.enabled()) return;
            String id = intent.getStringExtra("id");
            if (id != null && id.length() <= 100 && !ps.wakeDistributor().isEmpty()) {
                try { send(ctx, ps.wakeDistributor(), new Intent(MESSAGE_ACK).putExtra("token", token).putExtra("id", id)); }
                catch (RuntimeException ignored) { /* best effort */ }
            }
            switch (intent.getAction()) {
                case NEW_ENDPOINT: {
                    String ep = intent.getStringExtra("endpoint");
                    if (ep != null && ep.length() <= 1000 && ep.startsWith("https://")) ps.setWakeEndpoint(ep);
                    break;
                }
                case MESSAGE: {
                    long now = SystemClock.elapsedRealtime();
                    if (now - ps.lastWake() < MIN_GAP_MS && ps.lastWake() > 0) return;
                    ps.woke(now);
                    ps.log("woken", "");
                    // While the distributor raises us (bound service), Android
                    // allows a visible foreground start; otherwise an
                    // expedited job checks in, which may run during Doze.
                    if (!PersistentService.check(ctx)) PersistentScheduler.wake(ctx);
                    break;
                }
                case UNREGISTERED:
                    ps.stopWake("distributor ended it");
                    break;
                case REGISTRATION_FAILED:
                    ps.stopWake("registration failed: " + intent.getStringExtra("reason"));
                    break;
                default:
                    break;
            }
        }
    }
}
