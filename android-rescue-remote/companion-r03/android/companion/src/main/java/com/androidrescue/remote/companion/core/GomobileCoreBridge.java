package com.androidrescue.remote.companion.core;

import com.androidrescue.core.mobile.FileSource;
import com.androidrescue.core.mobile.Listener;
import com.androidrescue.core.mobile.Mobile;
import com.androidrescue.core.mobile.Session;

/**
 * Adapts the gomobile-generated classes in the AAR. Loading
 * {@link Mobile} runs System.loadLibrary("gojni"), so this class is only
 * touched on a device. Kept by R8 (see proguard-rules.pro).
 */
public final class GomobileCoreBridge implements CoreBridge {

    @Override
    public CoreSession newSession(String configJson, CoreFileSource fs, CoreListener listener) throws Exception {
        Session s = Mobile.newSession(configJson, new FsAdapter(fs), new ListenerAdapter(listener));
        if (s == null) throw new IllegalStateException("core returned no session");
        return new SessionAdapter(s);
    }

    @Override
    public String version() {
        return Mobile.version();
    }

    @Override public String checkIn(String inputJson) { return Mobile.checkIn(inputJson); }

    @Override public String recordServed(String stateJson, String job, String cause) {
        return Mobile.recordServed(stateJson, job, cause);
    }

    @Override public String newStopCode() { return Mobile.newStopCode(); }

    @Override public String stopKeysJson(String code) throws Exception { return Mobile.stopKeysJSON(code); }

    @Override public String notifyRemoved(String enrolmentJson, String kind) { return Mobile.notifyRemoved(enrolmentJson, kind); }

    @Override public String newWakeKeys() { return Mobile.newWakeKeys(); }

    static final class FsAdapter implements FileSource {
        private final CoreFileSource fs;

        FsAdapter(CoreFileSource fs) { this.fs = fs; }

        @Override public String listJSON(String scope, String path) throws Exception { return fs.listJSON(scope, path); }

        @Override public String statJSON(String scope, String path) throws Exception { return fs.statJSON(scope, path); }

        @Override public long openFd(String scope, String path) throws Exception { return fs.openFd(scope, path); }
    }

    static final class ListenerAdapter implements Listener {
        private final CoreListener l;

        ListenerAdapter(CoreListener l) { this.l = l; }

        @Override public void onApprovalRequest(long requestId, String desktopName, String desktopKey, String sas) {
            l.onApprovalRequest(requestId, desktopName, desktopKey, sas);
        }

        @Override public void onEvent(String json) { l.onEvent(json); }
    }

    static final class SessionAdapter implements CoreSession {
        private final Session s;

        SessionAdapter(Session s) { this.s = s; }

        @Override public String invite() { return s.invite(); }
        @Override public void start() throws Exception { s.start(); }
        @Override public void approve(long requestId) { s.approve(requestId); }
        @Override public void deny(long requestId) { s.deny(requestId); }
        @Override public void stop() { s.stop(); }
        @Override public void stopWithReason(String reason) { s.stopWithReason(reason); }
        @Override public String endCause() { return s.endCause(); }
        @Override public void networkChanged() { s.networkChanged(); }
        @Override public long expiresAtUnixMs() { return s.expiresAtUnixMs(); }
        @Override public String state() { return s.state(); }
    }
}
