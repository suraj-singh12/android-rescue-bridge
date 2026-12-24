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
    }

    static PendingIntent serviceAction(Context ctx, String action, int requestCode) {
        Intent i = new Intent(ctx, CompanionSessionService.class).setAction(action);
        return PendingIntent.getService(ctx, requestCode, i,
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    static String stateText(Context ctx, SessionModel m) {
        if (m.phase == SessionModel.Phase.STARTING) return ctx.getString(R.string.notif_title_starting);
        String s;
        switch (m.coreState) {
            case "connected": s = "Helper connected"; break;
            case "transferring": s = "Helper is copying files"; break;
            case "waiting": s = "Waiting for helper"; break;
            default: s = "Sharing is on"; break;
        }
        if ("p2p".equals(m.path)) s += " · direct";
        else if ("relay".equals(m.path)) s += " · via relay";
        if (m.bytesServed > 0) s += " · " + Formatter.formatShortFileSize(ctx, m.bytesServed) + " sent";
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
        String folders = String.join(", ", m.scopes);
        Notification.Builder b = new Notification.Builder(ctx, CHANNEL_SESSION)
                .setSmallIcon(R.drawable.ic_stat_share)
                .setContentTitle(ctx.getString(m.phase == SessionModel.Phase.STARTING
                        ? R.string.notif_title_starting : R.string.notif_title_active))
                .setContentText(stateText(ctx, m))
                .setStyle(new Notification.BigTextStyle().bigText(stateText(ctx, m) + "\nFolders: " + folders))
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
                .setContentText(ctx.getString(R.string.notif_approval_text, r.desktopName, r.sas))
                .setCategory(Notification.CATEGORY_STATUS)
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setPublicVersion(pub)
                .setContentIntent(open)
                .setAutoCancel(true)
                .build();
    }
}
