package com.androidrescue.remote.companion.ui;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

import android.Manifest;
import android.app.Activity;
import android.app.Application;
import android.app.NotificationManager;
import android.content.Intent;
import android.net.Uri;
import android.os.Looper;
import android.provider.DocumentsContract;
import android.view.View;
import android.widget.TextView;

import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;
import com.androidrescue.remote.companion.session.CompanionSessionService;
import com.androidrescue.remote.companion.session.SessionModel;

import java.util.ArrayList;

import org.junit.After;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.annotation.Config;
import org.robolectric.shadows.ShadowActivity;

@RunWith(RobolectricTestRunner.class)
public class MainActivityTest {
    @Rule
    public TemporaryFolder tmp = new TemporaryFolder();

    @Before
    public void setUp() throws Exception {
        Core.setForTesting(new FakeCore());
        SessionModel.get().resetForTesting();
        FakeDocumentsProvider.install(tmp.newFolder());
    }

    @After
    public void tearDown() {
        Core.setForTesting(null);
    }

    static void configure(MainActivity a) {
        a.findViewById(R.id.settings).performClick();
        ((TextView) a.findViewById(R.id.relay_url)).setText("wss://relay.example.test");
        a.findViewById(R.id.done).performClick();
    }

    static void pickTree(MainActivity a, String docId) {
        ShadowActivity sa = shadowOf(a);
        ShadowActivity.IntentForResult req = sa.getNextStartedActivityForResult();
        assertNotNull(req);
        assertEquals(Intent.ACTION_OPEN_DOCUMENT_TREE, req.intent.getAction());
        Uri tree = DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, docId);
        sa.receiveResult(req.intent, Activity.RESULT_OK,
                new Intent().setData(tree).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
    }

    @Test
    public void addFolderDeDuplicatesNamesAndDoesNotPersistGrant() {
        MainActivity a = Robolectric.buildActivity(MainActivity.class).setup().get();
        a.findViewById(R.id.add_folder).performClick();
        pickTree(a, "root");
        a.findViewById(R.id.add_folder).performClick();
        pickTree(a, "root"); // same tree again: ignored
        String folders = ((TextView) a.findViewById(R.id.folder_name)).getText().toString();
        assertEquals("DCIM", folders);
        assertEquals(1, ((android.view.ViewGroup) a.findViewById(R.id.folders)).getChildCount());
        a.findViewById(R.id.remove).performClick();
        assertEquals(View.VISIBLE, a.findViewById(R.id.welcome).getVisibility());
        assertTrue(a.getContentResolver().getPersistedUriPermissions().isEmpty());
    }

    @Test
    public void startRequiresFoldersThenNotificationPermission() {
        Application app = RuntimeEnvironment.getApplication();
        MainActivity a = Robolectric.buildActivity(MainActivity.class).setup().get();
        a.findViewById(R.id.start).performClick();
        assertEquals(View.VISIBLE, a.findViewById(R.id.error).getVisibility());
        assertNull(shadowOf(app).getNextStartedService());

        a.findViewById(R.id.add_folder).performClick();
        pickTree(a, "root");
        configure(a);
        shadowOf(app).denyPermissions(Manifest.permission.POST_NOTIFICATIONS);
        a.findViewById(R.id.start).performClick();
        ShadowActivity.PermissionsRequest pr = shadowOf(a).getLastRequestedPermission();
        assertNotNull(pr);
        assertEquals(Manifest.permission.POST_NOTIFICATIONS, pr.requestedPermissions[0]);
        assertNull("not started without notifications", shadowOf(app).getNextStartedService());

        shadowOf(app).grantPermissions(Manifest.permission.POST_NOTIFICATIONS);
        a.findViewById(R.id.start).performClick();
        Intent svc = shadowOf(app).getNextStartedService();
        assertNotNull(svc);
        assertEquals(CompanionSessionService.ACTION_START, svc.getAction());
        ArrayList<String> names = svc.getStringArrayListExtra(CompanionSessionService.EXTRA_SCOPE_NAMES);
        assertEquals("DCIM", names.get(0));
        assertTrue(svc.getStringExtra(CompanionSessionService.EXTRA_CONFIG_JSON).contains("\"ttl_seconds\":1800"));
        shadowOf(Looper.getMainLooper()).idle();
    }

    /** Android 12 (minSdk): no POST_NOTIFICATIONS permission exists; app-level switch is checked. */
    @Test
    @Config(sdk = 31)
    public void api31UsesNotificationSwitchInsteadOfRuntimePermission() {
        Application app = RuntimeEnvironment.getApplication();
        NotificationManager nm = app.getSystemService(NotificationManager.class);
        MainActivity a = Robolectric.buildActivity(MainActivity.class).setup().get();
        a.findViewById(R.id.add_folder).performClick();
        pickTree(a, "root");

        configure(a);
        shadowOf(nm).setNotificationsEnabled(false);
        a.findViewById(R.id.start).performClick();
        assertNull(shadowOf(a).getLastRequestedPermission());
        assertNull(shadowOf(app).getNextStartedService());
        assertEquals(View.VISIBLE, a.findViewById(R.id.notif_settings).getVisibility());

        shadowOf(nm).setNotificationsEnabled(true);
        a.findViewById(R.id.start).performClick();
        assertNull(shadowOf(a).getLastRequestedPermission());
        assertNotNull(shadowOf(app).getNextStartedService());
    }

    @Test public void missingRelayGuidesOwnerAndRotationKeepsReview() {
        var activity = Robolectric.buildActivity(MainActivity.class).setup();
        MainActivity a = activity.get();
        a.findViewById(R.id.add_folder).performClick();
        pickTree(a, "root");
        a.findViewById(R.id.ttl_15).performClick();
        a.findViewById(R.id.start).performClick();
        assertEquals(View.VISIBLE, a.findViewById(R.id.error).getVisibility());
        a.findViewById(R.id.connection).performClick();
        assertEquals(View.VISIBLE, a.findViewById(R.id.settings_panel).getVisibility());
        ((TextView) a.findViewById(R.id.relay_url)).setText("https://example.test");
        a.findViewById(R.id.done).performClick();
        assertEquals(View.VISIBLE, a.findViewById(R.id.error).getVisibility());
        assertNull(shadowOf(RuntimeEnvironment.getApplication()).getNextStartedService());
        a.findViewById(R.id.back).performClick();
        configure(a);
        a = activity.recreate().get();
        assertEquals("DCIM", ((TextView) a.findViewById(R.id.folder_name)).getText().toString());
        assertTrue(((android.widget.RadioButton) a.findViewById(R.id.ttl_15)).isChecked());
        a.findViewById(R.id.settings).performClick();
        assertEquals("wss://relay.example.test", ((TextView) a.findViewById(R.id.relay_url)).getText().toString());
    }

    @Test public void personalSetupIsExplicitAndSeparate() {
        if (!com.androidrescue.remote.companion.BuildConfig.DEBUG) return;
        var activity = Robolectric.buildActivity(MainActivity.class).setup();
        MainActivity a = activity.get();
        a.findViewById(R.id.devices).performClick();
        a = activity.recreate().get();
        assertTrue(a.findViewById(R.id.device_action).getFilterTouchesWhenObscured());
        a.findViewById(R.id.device_action).performClick();
        assertEquals(a.getString(R.string.device_choose), ((TextView)a.findViewById(R.id.intro)).getText());
        a.findViewById(R.id.device_back).performClick();
        assertEquals(a.getString(R.string.intro), ((TextView)a.findViewById(R.id.intro)).getText());
        assertTrue(a.getContentResolver().getPersistedUriPermissions().isEmpty());
        assertNull(shadowOf(RuntimeEnvironment.getApplication()).getNextStartedService());
    }

    @Test public void privateMessageDoesNotStartPersonalSession() {
        Application app = RuntimeEnvironment.getApplication();
        shadowOf(app).grantPermissions(Manifest.permission.POST_NOTIFICATIONS);
        MainActivity a = Robolectric.buildActivity(MainActivity.class).setup().get();
        a.findViewById(R.id.add_folder).performClick();
        pickTree(a, "root");
        a.getSystemService(android.content.ClipboardManager.class).setPrimaryClip(
                android.content.ClipData.newPlainText("request", "ARRQ-SYNTHETIC"));
        a.findViewById(R.id.start).performClick();
        String cfg = shadowOf(app).getNextStartedService().getStringExtra(CompanionSessionService.EXTRA_CONFIG_JSON);
        assertTrue(cfg.contains("direct_request") && !cfg.contains("owner_mode") && !cfg.contains("personal_window"));
    }
}
