package com.androidrescue.remote.companion.core;

import java.util.ArrayList;
import java.util.List;

/** Fake CoreBridge for host tests (the native gomobile core cannot load on the JVM). */
public final class FakeCore implements CoreBridge {
    public String lastConfig;
    public CoreFileSource lastFs;
    public CoreListener listener;
    public FakeSession session;
    public Exception failNewSession;

    @Override
    public CoreSession newSession(String configJson, CoreFileSource fs, CoreListener l) throws Exception {
        if (failNewSession != null) throw failNewSession;
        lastConfig = configJson;
        lastFs = fs;
        listener = l;
        session = new FakeSession();
        return session;
    }

    @Override
    public String version() {
        return "fake-core";
    }

    public static final class FakeSession implements CoreSession {
        public int startCalls;
        public int stopCalls;
        public int networkChangedCalls;
        public final List<Long> approved = new ArrayList<>();
        public final List<Long> denied = new ArrayList<>();
        public long expiresAt = System.currentTimeMillis() + 30 * 60_000L;
        public String state = "active";

        @Override public String invite() { return "ARR1-FAKE-INVITE"; }
        @Override public void start() { startCalls++; }
        @Override public void approve(long requestId) { approved.add(requestId); }
        @Override public void deny(long requestId) { denied.add(requestId); }
        @Override public void stop() { stopCalls++; state = "revoked"; }
        @Override public void networkChanged() { networkChangedCalls++; }
        @Override public long expiresAtUnixMs() { return expiresAt; }
        @Override public String state() { return state; }
    }
}
