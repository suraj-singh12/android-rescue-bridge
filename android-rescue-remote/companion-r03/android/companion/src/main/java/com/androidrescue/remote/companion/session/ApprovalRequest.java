package com.androidrescue.remote.companion.session;

/** A pending helper request delivered by Listener.OnApprovalRequest. */
public final class ApprovalRequest {
    public final long id;
    public final String desktopName;
    public final String desktopKey;
    public final String sas;

    public ApprovalRequest(long id, String desktopName, String desktopKey, String sas) {
        this.id = id;
        this.desktopName = desktopName == null ? "" : desktopName;
        this.desktopKey = desktopKey == null ? "" : desktopKey;
        this.sas = sas == null ? "" : sas;
    }
}
