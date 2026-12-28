package com.androidrescue.remote.companion.session;

import com.androidrescue.remote.companion.R;

/** Shared language for the foreground notification and the owner screen. */
public enum SessionStatus {
    STARTING(R.string.notif_title_starting, R.string.starting_detail, R.drawable.share),
    AVAILABLE(R.string.available, R.string.available_detail, R.drawable.computer),
    PREPARING(R.string.preparing, R.string.direct_wait, R.drawable.share),
    REPLY(R.string.reply, R.string.reply_detail, R.drawable.share),
    METERED(R.string.metered_end, R.string.metered_detail, R.drawable.signal),
    INTERRUPTED(R.string.interrupted, R.string.interrupted_detail, R.drawable.signal),
    WAITING(R.string.waiting, R.string.waiting_detail, R.drawable.share),
    REQUEST(R.string.notif_approval_title, R.string.pending_detail, R.drawable.computer),
    CONNECTED(R.string.connected, R.string.connected_detail, R.drawable.computer),
    TRANSFER(R.string.transfer, R.string.connected_detail, R.drawable.folder),
    OFFLINE(R.string.offline, R.string.offline_detail, R.drawable.signal),
    REJOIN(R.string.rejoin, R.string.rejoin_detail, R.drawable.signal),
    STOPPED(R.string.revoked, R.string.ended_detail, R.drawable.check),
    DENIED(R.string.denied, R.string.no_access, R.drawable.lock),
    EXPIRED(R.string.expired, R.string.ended_detail, R.drawable.clock),
    ERROR(R.string.failure, R.string.failure_detail, R.drawable.lock);

    public final int title, detail, icon;

    SessionStatus(int title, int detail, int icon) {
        this.title = title;
        this.detail = detail;
        this.icon = icon;
    }

    public static SessionStatus from(SessionModel m) {
        if (m.phase == SessionModel.Phase.ENDED) {
            switch (m.endedReason) {
                case "metered": return METERED;
                case "interrupted": return INTERRUPTED;
                case "revoked": return STOPPED;
                case "denied": return DENIED;
                case "expired": return EXPIRED;
                default: return ERROR;
            }
        }
        if (m.phase == SessionModel.Phase.STARTING) return STARTING;
        if (m.pending != null) return REQUEST;
        if (m.networkLost) return OFFLINE;
        if ("connected".equals(m.coreState)) return CONNECTED;
        if ("transferring".equals(m.coreState)) return TRANSFER;
        if (m.personal && m.approvedName.isEmpty()) return AVAILABLE;
        if (m.direct && m.approvedName.isEmpty()) return m.invite.isEmpty() ? PREPARING : REPLY;
        return m.approvedName.isEmpty() ? WAITING : REJOIN;
    }
}
