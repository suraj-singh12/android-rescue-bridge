package com.androidrescue.remote.companion.session;

import android.app.NotificationManager;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.IBinder;
import android.util.Log;

import java.util.ArrayList;
import java.util.List;

/**
 * Foreground service (dataSync) hosting one R0.7 serving window. Declared
 * only in the debug manifest. Not exported, START_NOT_STICKY, never
 * started at boot. Android permits this start from the background only in
 * exempt cases, such as the owner setting Companion's battery use to
 * Unrestricted; otherwise the check-in job hosts the window itself.
 */
public class PersistentService extends Service {
    private static final String TAG = "PersistentService";
    static final String ACTION_SERVE = "com.androidrescue.remote.companion.PERSISTENT_SERVE";
    public static final String ACTION_STOP = "com.androidrescue.remote.companion.PERSISTENT_STOP";
    static final String EXTRA_JOB = "job", EXTRA_KIND = "kind", EXTRA_SCOPES = "scopes", EXTRA_FALLBACK = "fallback";
    static final String EXTRA_UNTIL = "until", EXTRA_ALL = "all_storage", EXTRA_CHANGES = "changes";
    /** R0.8: check at once after an instant-wake delivery (visible while it runs). */
    static final String ACTION_CHECK = "com.androidrescue.remote.companion.PERSISTENT_CHECK";

    /** Returns false when Android refuses a foreground start now. */
    static boolean start(Context ctx, String job, String kind, List<String> scopes, boolean fallback) {
        Intent i = new Intent(ctx, PersistentService.class).setAction(ACTION_SERVE)
                .putExtra(EXTRA_JOB, job).putExtra(EXTRA_KIND, kind).putExtra(EXTRA_FALLBACK, fallback)
                .putStringArrayListExtra(EXTRA_SCOPES, new ArrayList<>(scopes));
        return startFg(ctx, i);
    }

    /** R0.10: the owner approved a file-management window on this phone (foreground start from the activity). */
    public static boolean startManage(Context ctx, String job, long untilMs) {
        return startManage(ctx, job, untilMs, false, true);
    }

    /** R0.11: all = all shared storage; changes = changes allowed there too. */
    public static boolean startManage(Context ctx, String job, long untilMs, boolean all, boolean changes) {
        Intent i = new Intent(ctx, PersistentService.class).setAction(ACTION_SERVE)
                .putExtra(EXTRA_JOB, job).putExtra(EXTRA_KIND, "manage").putExtra(EXTRA_UNTIL, untilMs)
                .putExtra(EXTRA_ALL, all).putExtra(EXTRA_CHANGES, changes);
        return startFg(ctx, i);
    }

    /** R0.12: the owner's "Synchronise now" (foreground start from the app). */
    public static boolean startSync(Context ctx) {
        Intent i = new Intent(ctx, PersistentService.class).setAction(ACTION_SERVE)
                .putExtra(EXTRA_JOB, "").putExtra(EXTRA_KIND, "sync");
        return startFg(ctx, i);
    }

    /** Starts a visible check after a wake; false when Android refuses. */
    static boolean check(Context ctx) {
        return startFg(ctx, new Intent(ctx, PersistentService.class).setAction(ACTION_CHECK));
    }

    private static boolean startFg(Context ctx, Intent i) {
        try {
            ctx.startForegroundService(i);
            return true;
        } catch (RuntimeException e) {
            if (PersistentController.refused(e)) {
                new PersistentStore(ctx).log("foreground_refused", "");
                return false;
            }
            throw e;
        }
    }

    static void stop(Context ctx, String reason) {
        PersistentServer.stopCurrent(reason);
    }

    @Override public IBinder onBind(Intent intent) { return null; }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent == null ? null : intent.getAction();
        if (ACTION_STOP.equals(action)) {
            if (!PersistentServer.stopCurrent("stopped")) stopSelf();
            return START_NOT_STICKY;
        }
        if (ACTION_CHECK.equals(action)) {
            if (PersistentServer.current() != null) return START_NOT_STICKY;
            Notifications.ensureChannels(this);
            try {
                startForeground(Notifications.ID_PERSISTENT, Notifications.buildChecking(this), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
            } catch (RuntimeException e) {
                PersistentScheduler.wake(this);
                stopSelf();
                return START_NOT_STICKY;
            }
            new Thread(() -> {
                PersistentController.Outcome o = PersistentController.checkIn(getApplicationContext());
                if (!"serve".equals(o.action) || o.hostInJob) {
                    stopForeground(STOP_FOREGROUND_REMOVE);
                    stopSelf();
                }
            }, "arr-wake-check").start();
            return START_NOT_STICKY;
        }
        if (!ACTION_SERVE.equals(action) || PersistentServer.current() != null) {
            if (PersistentServer.current() == null) stopSelf();
            return START_NOT_STICKY;
        }
        Notifications.ensureChannels(this);
        try {
            startForeground(Notifications.ID_PERSISTENT, Notifications.buildPersistentStarting(this),
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
        } catch (RuntimeException e) {
            // Never serve without the visible notification.
            Log.w(TAG, "startForeground failed");
            stopSelf();
            return START_NOT_STICKY;
        }
        Runnable onEnd = () -> {
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
        };
        PersistentServer s = "manage".equals(intent.getStringExtra(EXTRA_KIND))
                ? PersistentServer.createManage(this, intent.getStringExtra(EXTRA_JOB), intent.getLongExtra(EXTRA_UNTIL, 0), "foreground",
                        intent.getBooleanExtra(EXTRA_ALL, false), intent.getBooleanExtra(EXTRA_CHANGES, true), onEnd)
                : PersistentServer.create(this, intent.getStringExtra(EXTRA_JOB), intent.getStringExtra(EXTRA_KIND),
                        intent.getStringArrayListExtra(EXTRA_SCOPES), "foreground", intent.getBooleanExtra(EXTRA_FALLBACK, false), onEnd);
        if (s == null) {
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
            return START_NOT_STICKY;
        }
        NotificationManager nm = getSystemService(NotificationManager.class);
        s.start(n -> nm.notify(Notifications.ID_PERSISTENT, n));
        return START_NOT_STICKY;
    }

    /** Android 15+: daily dataSync limit reached. */
    @Override
    public void onTimeout(int startId, int fgsType) {
        PersistentServer.stopCurrent("system");
    }

    @Override
    public void onDestroy() {
        PersistentServer.stopCurrent("system");
        super.onDestroy();
    }
}
