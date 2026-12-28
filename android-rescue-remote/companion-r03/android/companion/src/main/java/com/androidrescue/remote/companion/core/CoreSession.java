package com.androidrescue.remote.companion.core;

/** Mirrors com.androidrescue.core.mobile.Session. */
public interface CoreSession {
    String invite();

    void start() throws Exception;

    void approve(long requestId);

    void deny(long requestId);

    /** Idempotent. */
    void stop();

    /** R0.7: ends a persistent serving window and reports why (stopped, system, conditions, revoked, idle). */
    void stopWithReason(String reason);

    /** R0.7: the recorded end cause of a persistent window, or "". */
    String endCause();

    void networkChanged();

    long expiresAtUnixMs();

    /** "active", "revoked", "expired" or "denied". */
    String state();
}
