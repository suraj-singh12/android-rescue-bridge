package com.androidrescue.remote.companion.session;

import android.app.Service;
import android.content.Intent;
import android.os.Binder;
import android.os.IBinder;

/**
 * UnifiedPush AND_3 "service to raise to the foreground". A distributor may
 * bind to it for a few seconds while delivering a wake, which lets Android
 * accept Companion's visible foreground start. It does nothing else.
 * Debug manifest only.
 */
public class RaiseService extends Service {
    public static final String ACTION = "org.unifiedpush.android.connector.RAISE_TO_FOREGROUND";
    private final Binder binder = new Binder();

    @Override
    public IBinder onBind(Intent intent) {
        return intent != null && ACTION.equals(intent.getAction()) ? binder : null;
    }
}
