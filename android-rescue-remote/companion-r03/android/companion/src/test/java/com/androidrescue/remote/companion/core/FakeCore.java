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

    /** Scripted check-in results (FIFO); default "none". */
    public final java.util.ArrayDeque<String> checkInResults = new java.util.ArrayDeque<>();
    public final List<String> checkInInputs = new ArrayList<>();
    public final List<String> notices = new ArrayList<>();

    @Override public String checkIn(String inputJson) {
        checkInInputs.add(inputJson);
        String r = checkInResults.poll();
        return r != null ? r : "{\"action\":\"none\",\"state\":{\"cursor\":1,\"jobs\":{},\"last_contact\":"
                + System.currentTimeMillis() + "},\"posted_presence\":true}";
    }

    @Override public String recordServed(String stateJson, String job, String cause) { return stateJson; }

    @Override public String newStopCode() { return "ABCD-EFGH-JKLM-NPQR-STUV"; }

    @Override public String stopKeysJson(String code) { return "{\"topic\":\"arr7sfake\",\"key\":\"AAAA\"}"; }

    @Override public String notifyRemoved(String enrolmentJson, String kind) { notices.add(kind); return ""; }

    public CoreFileManager lastFm;
    public final List<String> declined = new ArrayList<>();

    @Override
    public CoreSession newManageSession(String configJson, CoreFileSource fs, CoreFileManager fm, CoreListener l) throws Exception {
        CoreSession s = newSession(configJson, fs, l);
        lastFm = fm;
        return s;
    }

    @Override public String declineRequest(String enrolmentJson, String job) { declined.add(job); return ""; }

    public String lastBroadConfig;

    @Override
    public CoreSession newBroadSession(String configJson, CoreListener l) throws Exception {
        CoreSession s = newSession(configJson, null, l);
        lastBroadConfig = configJson;
        lastFm = null;
        return s;
    }

    @Override public String newWakeKeys() {
        return "{\"p256dh\":\"BFAKEFAKEFAKE\",\"auth\":\"AUTHAUTHAUTHAUTHAUTHAA\"}";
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
        public String cause = "";
        @Override public void stopWithReason(String reason) { if (cause.isEmpty()) cause = reason; stop(); }
        @Override public String endCause() { return cause; }
        @Override public void networkChanged() { networkChangedCalls++; }
        @Override public long expiresAtUnixMs() { return expiresAt; }
        @Override public String state() { return state; }
    }
}
