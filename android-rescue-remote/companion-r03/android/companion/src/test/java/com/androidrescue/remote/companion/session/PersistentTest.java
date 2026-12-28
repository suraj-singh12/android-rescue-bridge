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
import android.app.job.JobInfo;
import android.app.job.JobScheduler;
import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.os.Looper;
import android.provider.DocumentsContract;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;

import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;
import org.junit.After;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.android.controller.ServiceController;

/** R0.7 ongoing recovery on the JVM: real app code, fake core, simulated key store. */
@RunWith(RobolectricTestRunner.class)
public class PersistentTest {
    @Rule public TemporaryFolder temp = new TemporaryFolder();
    private FakeCore core;
    private Application app;

    @Before
    public void setUp() throws Exception {
        FakeAndroidKeyStore.install();
        FakeDocumentsProvider.install(temp.newFolder());
        core = new FakeCore();
        Core.setForTesting(core);
        app = RuntimeEnvironment.getApplication();
        shadowOf(app.getSystemService(NotificationManager.class)).setNotificationsEnabled(true);
    }

    @After
    public void tearDown() {
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        Core.setForTesting(null);
    }

    /** Saves a mailbox pairing for one synthetic folder with a persisted read grant. */
    public static PersonalStore.Record pair(Context ctx, boolean mailbox) throws Exception {
        Uri tree = DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root");
        PersonalStore store = new PersonalStore(ctx);
        store.save(PersonalStore.create(), "ab".repeat(32), mailbox ? "mbox:https://ntfy.sh" : "ws://192.168.1.20:8787",
                List.of("DCIM"), List.of(tree));
        return store.read();
    }

    public static PersistentStore enable(Context ctx) throws Exception {
        PersistentStore ps = new PersistentStore(ctx);
        PersistentStore.Consent c = new PersistentStore.Consent();
        c.servers.add("https://ntfy.sh");
        c.stop = new JSONObject().put("topic", "arr7sfake").put("key", "AAAA");
        c.since = System.currentTimeMillis() / 1000;
        c.until = System.currentTimeMillis() + 90 * PersistentStore.DAY;
        ps.enable(c);
        PersistentScheduler.ensure(ctx);
        return ps;
    }

    private JSONObject lastInput() throws Exception {
        return new JSONObject(core.checkInInputs.get(core.checkInInputs.size() - 1));
    }

    @Test public void consentIsSeparateFromPairingAndSurvivesNewProcessObjects() throws Exception {
        PersonalStore.Record r = pair(app, true);
        assertTrue(r.mailbox());
        PersistentStore ps = new PersistentStore(app);
        assertFalse("pairing alone never enables ongoing recovery", ps.enabled());
        PersistentController.Outcome o = PersistentController.checkIn(app);
        assertEquals("disabled", o.action);
        assertTrue("no check-in without consent", core.checkInInputs.isEmpty());

        enable(app);
        // A fresh process: new objects read the same encrypted consent.
        PersistentStore again = new PersistentStore(app);
        assertTrue(again.enabled());
        JSONObject e = new JSONObject(again.enrolmentJson(new PersonalStore(app).readAvailable(), again.consent()));
        assertEquals(r.window.getString("seed"), e.getString("seed"));
        assertEquals("https://ntfy.sh", e.getJSONArray("servers").getString(0));
        assertTrue(e.getJSONObject("stop").has("key"));
    }

    @Test public void periodicCheckInIsPersistedForRebootAndNeedsNetwork() throws Exception {
        pair(app, true);
        enable(app);
        JobScheduler js = app.getSystemService(JobScheduler.class);
        JobInfo job = js.getPendingJob(PersistentScheduler.JOB_PERIODIC);
        assertNotNull(job);
        assertTrue("restored by Android after reboot (after first unlock)", job.isPersisted());
        assertTrue(job.isPeriodic());
        assertEquals(PersistentStore.INTERVAL_MS, job.getIntervalMillis());
        assertEquals(JobInfo.NETWORK_TYPE_ANY, job.getNetworkType());
        assertFalse("no second schedule", PersistentScheduler.ensure(app));
        // Force-stop clears jobs; opening the app restores them.
        js.cancelAll();
        assertTrue(PersistentScheduler.ensure(app));
    }

    @Test public void serveStartsVisibleForegroundWindowWithinOriginalScope() throws Exception {
        pair(app, true);
        enable(app);
        core.checkInResults.add("{\"action\":\"serve\",\"job\":\"job-000000000001\",\"kind\":\"recover\",\"scopes\":[\"DCIM\",\"Secrets\"],"
                + "\"state\":{\"cursor\":5,\"jobs\":{}}}");
        PersistentController.Outcome o = PersistentController.checkIn(app);
        assertEquals("serve", o.action);
        assertFalse(o.hostInJob);
        Intent started = shadowOf(app).getNextStartedService();
        assertEquals(PersistentService.ACTION_SERVE, started.getAction());
        assertEquals("job-000000000001", started.getStringExtra(PersistentService.EXTRA_JOB));

        ServiceController<PersistentService> sc = Robolectric.buildService(PersistentService.class, started).create();
        sc.get().onStartCommand(started, 0, 1);
        shadowOf(Looper.getMainLooper()).idle();
        Notification n = shadowOf(sc.get()).getLastForegroundNotification();
        assertNotNull("visible foreground notification", n);
        assertTrue((n.flags & Notification.FLAG_ONGOING_EVENT) != 0);
        assertEquals("Stop", n.actions[0].title.toString());
        JSONObject cfg = new JSONObject(core.lastConfig);
        assertEquals("job-000000000001", cfg.getString("job"));
        assertEquals("foreground", cfg.getString("host"));
        JSONArray scopes = cfg.getJSONArray("scopes");
        assertEquals("never widened beyond authorised folders", 1, scopes.length());
        assertEquals("DCIM", scopes.getString(0));
        assertTrue(cfg.getJSONObject("personal_window").has("pin"));
        assertEquals(1, core.session.startCalls);
        assertEquals("job-000000000001", new PersistentStore(app).serving());

        // Owner taps Stop in the notification.
        Intent stop = new Intent(app, PersistentService.class).setAction(PersistentService.ACTION_STOP);
        sc.get().onStartCommand(stop, 0, 2);
        shadowOf(Looper.getMainLooper()).idle();
        assertEquals("stopped", core.session.cause);
        assertEquals("", new PersistentStore(app).serving());
        assertNull(PersistentServer.current());
    }

    @Test public void approvalRequestsAreNeverShownDuringOngoingRecovery() throws Exception {
        pair(app, true);
        enable(app);
        PersistentServer s = PersistentServer.create(app, "job-000000000002", "recover", null, "job", null);
        assertNotNull(s);
        s.start(n -> {});
        core.listener.onApprovalRequest(9, "Stranger", "ABCD", "123 456");
        assertEquals(List.of(9L), core.session.denied);
        s.stop("stopped");
        shadowOf(Looper.getMainLooper()).idle();
    }

    @Test public void hiddenNotificationsOrRevokedFoldersBlockServing() throws Exception {
        pair(app, true);
        enable(app);
        shadowOf(app.getSystemService(NotificationManager.class)).setNotificationsEnabled(false);
        PersistentController.checkIn(app);
        JSONObject in = lastInput();
        assertTrue(in.getBoolean("blocked"));
        assertTrue(in.getJSONObject("presence").getJSONArray("restrictions").toString().contains("notifications"));
        assertNull("never serve without a visible notification", PersistentServer.create(app, "j", "recover", null, "job", null));

        shadowOf(app.getSystemService(NotificationManager.class)).setNotificationsEnabled(true);
        for (android.content.UriPermission g : new ArrayList<>(app.getContentResolver().getPersistedUriPermissions())) {
            app.getContentResolver().releasePersistableUriPermission(g.getUri(), Intent.FLAG_GRANT_READ_URI_PERMISSION);
        }
        PersistentController.checkIn(app);
        in = lastInput();
        assertTrue("revoked folder access blocks", in.getBoolean("blocked"));
        assertEquals(0, in.getJSONObject("presence").getInt("folders"));
        assertNull(PersistentServer.create(app, "j", "recover", null, "job", null));
    }

    @Test public void pauseIsReportedAndForgetEndsOngoingRecovery() throws Exception {
        pair(app, true);
        PersistentStore ps = enable(app);
        ps.pause(System.currentTimeMillis() + PersistentStore.DAY);
        PersistentController.checkIn(app);
        assertTrue(lastInput().getBoolean("paused"));
        assertNull(PersistentServer.create(app, "j", "recover", null, "job", null));
        ps.resume();

        core.checkInResults.add("{\"action\":\"forget\",\"state\":{}}");
        PersistentController.checkIn(app);
        assertFalse(ps.enabled());
        assertNull(app.getSystemService(JobScheduler.class).getPendingJob(PersistentScheduler.JOB_PERIODIC));
        assertNotNull("owner is told", shadowOf(app.getSystemService(NotificationManager.class)).getNotification(Notifications.ID_STATUS));
        assertTrue("pairing itself is kept for the owner to remove", new PersonalStore(app).exists());
        boolean logged = false;
        for (PersistentStore.Entry e : ps.history()) logged |= e.kind.equals("disabled") && e.detail.contains("computer removed");
        assertTrue(logged);
    }

    @Test public void emergencyStopAndExpiryEndOngoingRecovery() throws Exception {
        pair(app, true);
        PersistentStore ps = enable(app);
        core.checkInResults.add("{\"action\":\"emergency_stop\",\"state\":{}}");
        PersistentController.checkIn(app);
        assertFalse(ps.enabled());
        enable(app);
        core.checkInResults.add("{\"action\":\"expired\",\"state\":{}}");
        PersistentController.checkIn(app);
        assertFalse(ps.enabled());
    }

    @Test public void foregroundRefusalFallsBackToJobHostedVisibleWindow() throws Exception {
        pair(app, true);
        enable(app);
        PersistentServer s = PersistentServer.create(app, "job-000000000003", "recover", new ArrayList<>(), "job", null);
        assertNotNull(s);
        List<Notification> shown = new ArrayList<>();
        s.start(shown::add);
        shadowOf(Looper.getMainLooper()).idle();
        assertFalse("job-hosted windows still show a notification", shown.isEmpty());
        assertEquals("Stop", shown.get(0).actions[0].title.toString());
        assertEquals("job", new JSONObject(core.lastConfig).getString("host"));
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"ended\",\"reason\":\"expired\"}");
        shadowOf(Looper.getMainLooper()).idle();
        assertNull(PersistentServer.current());
        assertNotNull("continuation requested after a full window",
                app.getSystemService(JobScheduler.class).getPendingJob(PersistentScheduler.JOB_SOON));
    }

    @Test public void historyNeverContainsFileNames() throws Exception {
        pair(app, true);
        PersistentStore ps = enable(app);
        PersistentServer s = PersistentServer.create(app, "job-000000000004", "recover", null, "job", null);
        s.start(n -> {});
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"transferring\",\"path\":\"p2p\",\"file\":\"DCIM/Camera/IMG_0001.jpg\"}");
        core.listener.onEvent("{\"type\":\"progress\",\"bytes_served\":12345,\"file\":\"DCIM/Camera/IMG_0001.jpg\"}");
        s.stop("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        for (PersistentStore.Entry e : ps.history()) assertFalse(e.detail.contains("IMG_0001"));
    }
}
