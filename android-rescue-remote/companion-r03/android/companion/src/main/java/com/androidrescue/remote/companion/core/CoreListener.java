package com.androidrescue.remote.companion.core;

/** Mirrors com.androidrescue.core.mobile.Listener. Called on Go threads; must return quickly. */
public interface CoreListener {
    void onApprovalRequest(long requestId, String desktopName, String desktopKey, String sas);

    void onEvent(String json);
}
