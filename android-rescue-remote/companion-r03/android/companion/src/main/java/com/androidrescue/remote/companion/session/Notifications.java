package com.androidrescue.remote.companion.session;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.graphics.drawable.Icon;
import android.text.format.Formatter;

import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.ui.ApprovalActivity;
import com.androidrescue.remote.companion.ui.MainActivity;

/** Notification channels and builders for the sharing session. */
public final class Notifications {
    public static final String CHANNEL_SESSION = "session";
    public static final String CHANNEL_APPROVAL = "approval";
    public static final int ID_SESSION = 1;
    public static final int ID_APPROVAL = 2;
    /** R0.7 ongoing recovery: the serving window and status changes. */
    public static final int ID_PERSISTENT = 3;
    public static final int ID_STATUS = 4;
    public static final String CHANNEL_STATUS = "recovery_status";
    /** R0.10: the trusted computer asks to change files. */
    public static final int ID_MANAGE_REQUEST = 5;

    private Notifications() {}

    public static void ensureChannels(Context ctx) {
        NotificationManager nm = ctx.getSystemService(NotificationManager.class);
        NotificationChannel session = new NotificationChannel(CHANNEL_SESSION,
                ctx.getString(R.string.channel_session), NotificationManager.IMPORTANCE_LOW);
        session.setDescription(ctx.getString(R.string.channel_session_desc));
        session.setShowBadge(false);
        session.setLockscreenVisibility(Notification.VISIBILITY_PUBLIC);
        NotificationChannel approval = new NotificationChannel(CHANNEL_APPROVAL,
                ctx.getString(R.string.channel_approval), NotificationManager.IMPORTANCE_HIGH);
        approval.setDescription(ctx.getString(R.string.channel_approval_desc));
        approval.setLockscreenVisibility(Notification.VISIBILITY_PRIVATE);
        nm.createNotificationChannel(session);
        nm.createNotificationChannel(approval);
        NotificationChannel status = new NotificationChannel(CHANNEL_STATUS,
                ctx.getString(R.string.channel_status), NotificationManager.IMPORTANCE_DEFAULT);
        status.setDescription(ctx.getString(R.string.channel_status_desc));
        status.setShowBadge(false);
        nm.createNotificationChannel(status);
    }

    private static PendingIntent openApp(Context ctx) {
        return PendingIntent.getActivity(ctx, 0,
                new Intent(ctx, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    private static Notification.Action persistentStop(Context ctx) {
        Intent i = new Intent(ctx, PersistentService.class).setAction(PersistentService.ACTION_STOP);
        PendingIntent p = PendingIntent.getService(ctx, 5, i, PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        return new Notification.Action.Builder(Icon.createWithResource(ctx, R.drawable.ic_stat_share),
                ctx.getString(R.string.stop_recovery), p).build();
    }

    private static Notification.Builder persistentBase(Context ctx) {
        return new Notification.Builder(ctx, CHANNEL_SESSION)
                .setSmallIcon(R.drawable.ic_stat_share)
                .setColor(ctx.getColor(R.color.brand))
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setCategory(Notification.CATEGORY_SERVICE)
                .setVisibility(Notification.VISIBILITY_PUBLIC)
                .setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE)
                .setContentIntent(openApp(ctx))
                .addAction(persistentStop(ctx));
    }

    /** Shown while Android starts the window, before the core is ready. */
    public static Notification buildPersistentStarting(Context ctx) {
        return persistentBase(ctx).setContentTitle(ctx.getString(R.string.notif_persistent_title))
                .setContentText(ctx.getString(R.string.notif_persistent_waiting)).build();
    }

    /** R0.8: shown while a wake-triggered check-in runs. */
    public static Notification buildChecking(Context ctx) {
        return persistentBase(ctx).setContentTitle(ctx.getString(R.string.notif_checking_title))
                .setContentText(ctx.getString(R.string.notif_checking_text)).build();
    }

    /** R0.12: plain progress of a synchronisation window. */
    public static String syncText(Context ctx, PersistentServer s) {
        if (!s.syncConnected()) return ctx.getString(R.string.notif_sync_looking);
        if (s.needBytes() == 0) return ctx.getString(R.string.notif_sync_done);
        if (s.needBytes() < 0) return ctx.getString(R.string.notif_sync_checking);
        String t = ctx.getString(R.string.notif_sync_sending, Formatter.formatShortFileSize(ctx, s.needBytes()));
        if (s.rate() > 0) t += " · " + ctx.getString(R.string.notif_sync_rate, Formatter.formatShortFileSize(ctx, s.rate()));
        if (s.eta() > 0) t += " · " + ctx.getString(R.string.notif_sync_eta, eta(ctx, s.eta()));
        if (s.relayed()) t += " · " + ctx.getString(R.string.notif_sync_relay);
        return t;
    }

    public static String eta(Context ctx, long seconds) {
        if (seconds < 90) return ctx.getString(R.string.eta_minute);
        if (seconds < 5400) return ctx.getResources().getQuantityString(R.plurals.eta_minutes, (int) ((seconds + 30) / 60), (int) ((seconds + 30) / 60));
        int h = (int) Math.round(seconds / 3600.0);
        return ctx.getResources().getQuantityString(R.plurals.eta_hours, h, h);
    }

    /** R0.7 serving window: who may read, progress and Stop. */
    public static Notification buildPersistent(Context ctx, PersistentServer s) {
        if (s.sync()) {
            Notification.Builder b = persistentBase(ctx).setContentTitle(ctx.getString(R.string.notif_sync_title)).setContentText(syncText(ctx, s));
            if (s.syncConnected() && s.totalBytes() > 0 && s.needBytes() >= 0) {
                b.setProgress(1000, (int) (1000 - Math.min(1000, s.needBytes() * 1000 / s.totalBytes())), false);
            }
            return b.build();
        }
        String text = ctx.getString(s.viaMailbox() ? R.string.notif_persistent_mailbox
                : s.manage() ? (s.connected() ? R.string.notif_manage_connected : R.string.notif_persistent_waiting)
                : s.connected() ? R.string.notif_persistent_connected : R.string.notif_persistent_waiting);
        if (s.bytes() > 0) text += " · " + ctx.getString(R.string.sent, Formatter.formatShortFileSize(ctx, s.bytes()));
        if (s.changes() > 0) text += " · " + ctx.getResources().getQuantityString(R.plurals.notif_changes, s.changes(), s.changes());
        int title = s.broad() ? (s.changeUntil() > 0 ? R.string.notif_broad_change_title : R.string.notif_broad_view_title)
                : s.manage() ? R.string.notif_manage_title
                : "backup".equals(s.kind()) ? R.string.notif_backup_title : R.string.notif_persistent_title;
        Notification.Builder b = persistentBase(ctx).setContentTitle(ctx.getString(title)).setContentText(text);
        if (s.until() > 0) b.setWhen(s.until()).setShowWhen(true).setUsesChronometer(true).setChronometerCountDown(true);
        return b.build();
    }

    /** Job-hosted windows post the same notification without a foreground service. */
    public static void notifyPersistent(Context ctx, Notification n) {
        ctx.getSystemService(NotificationManager.class).notify(ID_PERSISTENT, n);
    }

    /** R0.10: the trusted computer asks to change files; opens the approval screen. */
    public static void notifyManageRequest(Context ctx, String job) {
        ensureChannels(ctx);
        Intent i = new Intent(ctx, com.androidrescue.remote.companion.ui.ManageActivity.class)
                .putExtra(com.androidrescue.remote.companion.ui.ManageActivity.EXTRA_JOB, job)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        PendingIntent p = PendingIntent.getActivity(ctx, 7, i, PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification n = new Notification.Builder(ctx, CHANNEL_APPROVAL)
                .setSmallIcon(R.drawable.ic_stat_share)
                .setColor(ctx.getColor(R.color.brand))
                .setContentTitle(ctx.getString(R.string.notif_manage_request_title))
                .setContentText(ctx.getString(R.string.notif_manage_request_text))
                .setCategory(Notification.CATEGORY_RECOMMENDATION)
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setContentIntent(p)
                .setAutoCancel(true)
                .build();
        ctx.getSystemService(NotificationManager.class).notify(ID_MANAGE_REQUEST, n);
    }

    /** Owner-visible notice that ongoing recovery ended or changed. */
    public static void notifyStatus(Context ctx, String why) {
        ensureChannels(ctx);
        Notification n = new Notification.Builder(ctx, CHANNEL_STATUS)
                .setSmallIcon(R.drawable.ic_stat_share)
                .setContentTitle(ctx.getString(R.string.notif_status_title))
                .setContentText(ctx.getString(R.string.notif_status_text, why))
                .setContentIntent(openApp(ctx))
                .setAutoCancel(true)
                .build();
        ctx.getSystemService(NotificationManager.class).notify(ID_STATUS, n);
    }

    static PendingIntent serviceAction(Context ctx, String action, int requestCode) {
        Intent i = new Intent(ctx, CompanionSessionService.class).setAction(action);
        return PendingIntent.getService(ctx, requestCode, i,
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    static String stateText(Context ctx, SessionModel m) {
        String s = ctx.getString(SessionStatus.from(m).title);
        if (m.bytesServed > 0) s += " · " + ctx.getString(R.string.sent,
                Formatter.formatShortFileSize(ctx, m.bytesServed));
        return s;
    }

    /** The ongoing foreground-service notification (countdown + Stop action). */
    public static Notification buildSession(Context ctx, SessionModel m) {
        PendingIntent open = PendingIntent.getActivity(ctx, 0,
                new Intent(ctx, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification.Action stop = new Notification.Action.Builder(
                Icon.createWithResource(ctx, R.drawable.ic_stat_share),
                ctx.getString(R.string.stop_sharing),
                serviceAction(ctx, CompanionSessionService.ACTION_STOP, 1)).build();

        Notification.Builder b = new Notification.Builder(ctx, CHANNEL_SESSION)
                .setSmallIcon(R.drawable.ic_stat_share)
                .setContentTitle(ctx.getString(R.string.notif_title_active))
                .setContentText(stateText(ctx, m))
                .setColor(ctx.getColor(R.color.brand))
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setCategory(Notification.CATEGORY_SERVICE)
                .setVisibility(Notification.VISIBILITY_PUBLIC)
                .setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE)
                .setContentIntent(open)
                // Android 14+ lets users dismiss FGS notifications; re-post it so the
                // owner can always see that sharing is on and reach Stop.
                .setDeleteIntent(serviceAction(ctx, CompanionSessionService.ACTION_REPOST, 2))
                .addAction(stop);
        if (m.expiresAtMs > 0) {
            b.setWhen(m.expiresAtMs)
                    .setShowWhen(true)
                    .setUsesChronometer(true)
                    .setChronometerCountDown(true);
        }
        return b.build();
    }

    public static Notification buildApproval(Context ctx, ApprovalRequest r) {
        Intent i = new Intent(ctx, ApprovalActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP)
                .putExtra(ApprovalActivity.EXTRA_REQUEST_ID, r.id);
        PendingIntent open = PendingIntent.getActivity(ctx, 3, i,
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification pub = new Notification.Builder(ctx, CHANNEL_APPROVAL)
                .setSmallIcon(R.drawable.ic_stat_share)
                .setContentTitle(ctx.getString(R.string.notif_approval_title))
                .build();
        return new Notification.Builder(ctx, CHANNEL_APPROVAL)
                .setSmallIcon(R.drawable.ic_stat_share)
                .setContentTitle(ctx.getString(R.string.notif_approval_title))
                .setContentText(ctx.getString(R.string.notif_approval_text, r.desktopName))
                .setCategory(Notification.CATEGORY_STATUS)
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setPublicVersion(pub)
                .setContentIntent(open)
                .setAutoCancel(true)
                .build();
    }
}
