package com.androidrescue.remote.companion.core;

/** Mirrors com.androidrescue.core.mobile.Session. */
public interface CoreSession {
    String invite();

    void start() throws Exception;

    void approve(long requestId);

    void deny(long requestId);

    /** Idempotent. */
    void stop();

    void networkChanged();

    long expiresAtUnixMs();

    /** "active", "revoked", "expired" or "denied". */
    String state();
}
