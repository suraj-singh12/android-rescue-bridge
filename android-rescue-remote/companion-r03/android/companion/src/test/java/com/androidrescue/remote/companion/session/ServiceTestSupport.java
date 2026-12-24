package com.androidrescue.remote.companion.session;

import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.provider.DocumentsContract;

import java.util.ArrayList;
import java.util.Arrays;

import org.robolectric.Robolectric;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.android.controller.ServiceController;

public final class ServiceTestSupport {
    private ServiceTestSupport() {}

    public static Intent startIntent() {
        Context ctx = RuntimeEnvironment.getApplication();
        SessionConfig cfg = new SessionConfig.Builder().scopes(Arrays.asList("DCIM")).ttlMinutes(30).build();
        ArrayList<Uri> uris = new ArrayList<>();
        uris.add(DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents", "primary:DCIM"));
        return new Intent(ctx, CompanionSessionService.class)
                .setAction(CompanionSessionService.ACTION_START)
                .putExtra(CompanionSessionService.EXTRA_CONFIG_JSON, cfg.toJson())
                .putStringArrayListExtra(CompanionSessionService.EXTRA_SCOPE_NAMES, new ArrayList<>(cfg.scopes))
                .putParcelableArrayListExtra(CompanionSessionService.EXTRA_SCOPE_URIS, uris)
                .putExtra(CompanionSessionService.EXTRA_TTL_SECONDS, cfg.ttlSeconds);
    }

    public static ServiceController<CompanionSessionService> startService() {
        Intent i = startIntent();
        ServiceController<CompanionSessionService> c = Robolectric.buildService(CompanionSessionService.class, i).create();
        int r = c.get().onStartCommand(i, 0, 1);
        if (r != android.app.Service.START_NOT_STICKY) throw new AssertionError("start returned " + r);
        return c;
    }
}
