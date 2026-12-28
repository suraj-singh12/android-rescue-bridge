package com.androidrescue.remote.companion.session;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

import android.app.Application;
import android.app.Notification;
import android.app.NotificationManager;
import android.content.Intent;
import android.content.UriPermission;
import android.net.Uri;
import android.os.Looper;
import android.provider.DocumentsContract;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;
import com.androidrescue.remote.companion.ui.ManageActivity;

import org.json.JSONObject;
import org.junit.After;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;

/** R0.10 owner-approved file management: requests, grants and windows. */
@RunWith(RobolectricTestRunner.class)
public class ManageTest {
    @Rule public TemporaryFolder temp = new TemporaryFolder();
    private FakeCore core;
    private Application app;
    private Uri tree;

    @Before
    public void setUp() throws Exception {
        FakeAndroidKeyStore.install();
        FakeDocumentsProvider.install(temp.newFolder());
        core = new FakeCore();
        Core.setForTesting(core);
        app = RuntimeEnvironment.getApplication();
        shadowOf(app.getSystemService(NotificationManager.class)).setNotificationsEnabled(true);
        tree = DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root");
    }

    @After
    public void tearDown() {
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        Core.setForTesting(null);
    }

    private UriPermission grant(Uri u) {
        for (UriPermission g : app.getContentResolver().getPersistedUriPermissions()) if (g.getUri().equals(u)) return g;
        return null;
    }

    @Test public void askNeverServesAndOnlyNotifiesTheOwner() throws Exception {
        PersistentTest.pair(app, true);
        PersistentTest.enable(app);
        new ManageStore(app).add(tree, "DCIM");
        core.checkInResults.add("{\"action\":\"ask\",\"job\":\"job-00000000000a\",\"kind\":\"manage\",\"scopes\":[\"DCIM\"],\"state\":{}}");
        PersistentController.Outcome o = PersistentController.checkIn(app);
        assertEquals("ask", o.action);
        assertNull("no service is started for a change request", shadowOf(app).getNextStartedService());
        assertNull(PersistentServer.current());
        Notification n = shadowOf(app.getSystemService(NotificationManager.class)).getNotification(Notifications.ID_MANAGE_REQUEST);
        assertNotNull("owner sees the request", n);
        Intent open = shadowOf(n.contentIntent).getSavedIntent();
        assertEquals(ManageActivity.class.getName(), open.getComponent().getClassName());
        assertEquals("job-00000000000a", open.getStringExtra(ManageActivity.EXTRA_JOB));
        assertEquals("job-00000000000a", new ManageStore(app).requestJob());
        // A computer cannot reach the write path through the read-only entry point.
        assertNull(PersistentServer.create(app, "job-00000000000a", "manage", null, "job", null));
    }

    @Test public void approvedWindowUsesOnlyFoldersOpenedForChanges() throws Exception {
        PersistentTest.pair(app, true);
        PersistentTest.enable(app);
        long until = System.currentTimeMillis() + 30 * 60_000L;
        assertNull("no folders opened for changes", PersistentServer.createManage(app, "job-00000000000b", until, "foreground", null));
        ManageStore m = new ManageStore(app);
        assertEquals("DCIM", m.add(tree, "DCIM"));
        assertTrue(grant(tree).isWritePermission());
        assertNull("too short", PersistentServer.createManage(app, "job-00000000000b", System.currentTimeMillis() + 1000, "foreground", null));

        PersistentServer s = PersistentServer.createManage(app, "job-00000000000b", until, "foreground", null);
        assertNotNull(s);
        assertTrue(s.manage());
        assertEquals(until, s.changeUntil());
        assertNotNull("write path handed to the core", core.lastFm);
        JSONObject cfg = new JSONObject(core.lastConfig);
        assertEquals("DCIM", cfg.getJSONObject("manage").getJSONArray("scopes").getString(0));
        assertEquals(until, cfg.getJSONObject("manage").getLong("until_ms"));
        assertEquals("job-00000000000b", cfg.getString("job"));
        assertNull("one window at a time", PersistentServer.createManage(app, "job-00000000000c", until, "foreground", null));
        s.stop("stopped");
        shadowOf(Looper.getMainLooper()).idle();
    }

    @Test public void removingChangeFolderKeepsRecoveryReadButDropsWrite() throws Exception {
        PersistentTest.pair(app, true); // DCIM shared for recovery (read)
        ManageStore m = new ManageStore(app);
        m.add(tree, "DCIM");
        m.remove("DCIM");
        assertTrue(m.folders().isEmpty());
        UriPermission g = grant(tree);
        assertNotNull("recovery read grant kept", g);
        assertTrue(g.isReadPermission());
        assertFalse("write grant released", g.isWritePermission());

        m.add(tree, "DCIM");
        assertFalse(m.folders().isEmpty());
        new PersonalStore(app).remove();
        assertNull("removing the pairing releases read and write", grant(tree));
        assertTrue(m.folders().isEmpty());
    }

    @Test public void requestsExpireAndClearWhenOngoingRecoveryEnds() throws Exception {
        PersistentTest.pair(app, true);
        PersistentStore ps = PersistentTest.enable(app);
        ManageStore m = new ManageStore(app);
        m.setRequest("job-00000000000d", System.currentTimeMillis() - 1);
        assertEquals("expired request is ignored", "", m.requestJob());
        m.setRequest("job-00000000000d", System.currentTimeMillis() + 60_000);
        core.checkInResults.add("{\"action\":\"forget\",\"state\":{}}");
        PersistentController.checkIn(app);
        assertFalse(ps.enabled());
        assertEquals("", m.requestJob());
    }
}
