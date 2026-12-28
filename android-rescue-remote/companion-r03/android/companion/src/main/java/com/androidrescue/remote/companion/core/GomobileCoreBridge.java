package com.androidrescue.remote.companion.core;

import com.androidrescue.core.mobile.FileManager;
import com.androidrescue.core.mobile.FileSource;
import com.androidrescue.core.mobile.Listener;
import com.androidrescue.core.mobile.Mobile;
import com.androidrescue.core.mobile.Session;
import com.androidrescue.core.mobile.SyncEngine;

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

    @Override
    public CoreSession newManageSession(String configJson, CoreFileSource fs, CoreFileManager fm, CoreListener listener) throws Exception {
        Session s = Mobile.newManageSession(configJson, new FsAdapter(fs), new FmAdapter(fm), new ListenerAdapter(listener));
        if (s == null) throw new IllegalStateException("core returned no session");
        return new SessionAdapter(s);
    }

    @Override public String declineRequest(String enrolmentJson, String job) { return Mobile.declineRequest(enrolmentJson, job); }

    @Override
    public CoreSession newBroadSession(String configJson, CoreListener listener) throws Exception {
        Session s = Mobile.newBroadSession(configJson, new ListenerAdapter(listener));
        if (s == null) throw new IllegalStateException("core returned no session");
        return new SessionAdapter(s);
    }

    @Override
    public CoreSession newSyncSession(String configJson, CoreListener listener) throws Exception {
        SyncEngine e = Mobile.newSyncEngine(configJson, new ListenerAdapter(listener));
        if (e == null) throw new IllegalStateException("core returned no engine");
        return new SyncAdapter(e);
    }

    @Override public String syncIdentity(String binary, String home, String tmp) throws Exception { return Mobile.syncIdentity(binary, home, tmp); }

    @Override public String syncOfferJson(String device, String foldersJson) throws Exception { return Mobile.syncOfferJSON(device, foldersJson); }

    @Override public long syncCleanFolders(String foldersJson) { return Mobile.syncCleanFolders(foldersJson); }

    /** A synchronisation window seen through the session interface PersistentServer uses. */
    static final class SyncAdapter implements CoreSession {
        private final SyncEngine e;

        SyncAdapter(SyncEngine e) { this.e = e; }

        @Override public String invite() { return ""; }
        @Override public void start() throws Exception { e.start(); }
        @Override public void approve(long requestId) { /* never asks */ }
        @Override public void deny(long requestId) { /* never asks */ }
        @Override public void stop() { e.stop(); }
        @Override public void stopWithReason(String reason) { e.stopWithReason(reason); }
        @Override public String endCause() { return e.endCause(); }
        @Override public void networkChanged() { e.networkChanged(); }
        @Override public long expiresAtUnixMs() { return e.expiresAtUnixMs(); }
        @Override public String state() { return e.endCause().isEmpty() ? "active" : "revoked"; }
    }

    static final class FmAdapter implements FileManager {
        private final CoreFileManager fm;

        FmAdapter(CoreFileManager fm) { this.fm = fm; }

        @Override public long createFd(String scope, String dir, String name) throws Exception { return fm.createFd(scope, dir, name); }
        @Override public long appendFd(String scope, String path) throws Exception { return fm.appendFd(scope, path); }
        @Override public void mkdir(String scope, String dir, String name) throws Exception { fm.mkdir(scope, dir, name); }
        @Override public void rename(String scope, String path, String name) throws Exception { fm.rename(scope, path, name); }
        @Override public void move(String scope, String path, String dstScope, String dstDir, String name) throws Exception {
            fm.move(scope, path, dstScope, dstDir, name);
        }
        @Override public void copy(String scope, String path, String dstScope, String dstDir, String name) throws Exception {
            fm.copy(scope, path, dstScope, dstDir, name);
        }
        @Override public void remove(String scope, String path) throws Exception { fm.remove(scope, path); }
        @Override public String spaceJSON(String scope) throws Exception { return fm.spaceJSON(scope); }
    }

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
