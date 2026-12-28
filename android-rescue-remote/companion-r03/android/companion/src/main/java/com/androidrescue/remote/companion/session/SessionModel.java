package com.androidrescue.remote.companion.session;

import android.os.Looper;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;

/**
 * In-process UI state of the (single) sharing session. Main thread only.
 * Owned by {@link CompanionSessionService}; observed by the activities.
 */
public final class SessionModel {
    public enum Phase { IDLE, STARTING, ACTIVE, ENDED }

    /** Actions the UI may take on the running session. */
    public interface Controller {
        void answer(long requestId, boolean allow);

        void stopSharing();
    }

    public interface Observer {
        void onSessionChanged(SessionModel m);
    }

    private static final SessionModel INSTANCE = new SessionModel();
    private static final int MAX_LOG = 50;

    public static SessionModel get() {
        return INSTANCE;
    }

    public Phase phase = Phase.IDLE;
    /** waiting|connected|transferring (core "state" events). */
    public boolean enrolling, personal, direct;
    public String coreState = "";
    public String approvedName = "";
    public boolean networkLost;
    /** p2p|relay|"" */
    public String path = "";
    public long bytesServed;
    public String lastFile = "";
    public String invite = "";
    public long expiresAtMs;
    public String endedReason = "";
    public String endedDetail = "";
    public String coreVersion = "";
    public List<String> scopes = new ArrayList<>();
    public ApprovalRequest pending;
    public Controller controller;
    private final ArrayDeque<String> log = new ArrayDeque<>();
    private final List<Observer> observers = new CopyOnWriteArrayList<>();

    private SessionModel() {}

    public void resetForStart(List<String> scopeNames) {
        checkMain();
        enrolling = personal = direct = false;
        phase = Phase.STARTING;
        coreState = "";
        approvedName = "";
        networkLost = false;
        path = "";
        bytesServed = 0;
        lastFile = "";
        invite = "";
        expiresAtMs = 0;
        endedReason = "";
        endedDetail = "";
        pending = null;
        scopes = new ArrayList<>(scopeNames);
        log.clear();
    }

    public boolean isLive() {
        return phase == Phase.STARTING || phase == Phase.ACTIVE;
    }

    public void addLog(String line) {
        checkMain();
        if (log.size() >= MAX_LOG) log.removeFirst();
        log.addLast(line);
    }

    public List<String> logLines() {
        return new ArrayList<>(log);
    }

    public void addObserver(Observer o) {
        observers.add(o);
    }

    public void removeObserver(Observer o) {
        observers.remove(o);
    }

    public void changed() {
        checkMain();
        for (Observer o : observers) o.onSessionChanged(this);
    }

    /** For tests. */
    public void resetForTesting() {
        phase = Phase.IDLE;
        enrolling = personal = direct = false;
        pending = null;
        controller = null;
        endedReason = "";
        observers.clear();
        log.clear();
    }

    private static void checkMain() {
        if (Looper.myLooper() != Looper.getMainLooper()) {
            throw new IllegalStateException("SessionModel is main-thread only");
        }
    }
}
