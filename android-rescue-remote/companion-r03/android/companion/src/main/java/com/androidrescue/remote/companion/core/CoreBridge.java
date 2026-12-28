package com.androidrescue.remote.companion.core;

/**
 * App-side view of the gomobile core (r03/spec/mobile_api.go). Production
 * uses {@link GomobileCoreBridge}; tests substitute a fake via {@link Core}.
 * Go {@code int} maps to Java {@code long} in gomobile, hence the long ids/fds.
 */
public interface CoreBridge {
    CoreSession newSession(String configJson, CoreFileSource fs, CoreListener listener) throws Exception;

    String version();

    // ---- R0.7 ongoing personal recovery (debug builds only) ----

    /** One blocking check-in; returns the core's JSON result. Background thread only. */
    String checkIn(String inputJson);

    /** Updates persisted check-in state after a serving window ended. */
    String recordServed(String stateJson, String job, String cause);

    /** A fresh emergency stop code for the owner to keep. */
    String newStopCode();

    /** Derived check material for a stop code (JSON). */
    String stopKeysJson(String code) throws Exception;

    /** Best-effort notice to the trusted computer: kind "removed" or "off". Background thread only. */
    String notifyRemoved(String enrolmentJson, String kind);

    /** R0.8: {"p256dh","auth"} for a UnifiedPush registration (no private key kept). */
    String newWakeKeys();

    // ---- R0.10 file management (debug builds only) ----

    /** A window the owner approved for changes in the folders named by config "manage". */
    CoreSession newManageSession(String configJson, CoreFileSource fs, CoreFileManager fm, CoreListener listener) throws Exception;

    /** Best-effort notice that the owner declined a change request. Background thread only. */
    String declineRequest(String enrolmentJson, String job);

    /** R0.11: a window over all shared storage, after the owner approved it on the phone. */
    CoreSession newBroadSession(String configJson, CoreListener listener) throws Exception;

    // ---- R0.12 integrated synchronisation (builds with All files access) ----

    /** One synchronisation window with the built-in engine (config: mobile.syncConfig). */
    CoreSession newSyncSession(String configJson, CoreListener listener) throws Exception;

    /** The engine's device ID, creating its keys on first use. Background thread only. */
    String syncIdentity(String binary, String home, String tmp) throws Exception;

    /** The sealed offer body for the computer: device ID and folder ids and labels, never paths. */
    String syncOfferJson(String device, String foldersJson) throws Exception;

    /** Removes the engine's .stignore from these folders (only one Companion wrote). */
    long syncCleanFolders(String foldersJson);
}
