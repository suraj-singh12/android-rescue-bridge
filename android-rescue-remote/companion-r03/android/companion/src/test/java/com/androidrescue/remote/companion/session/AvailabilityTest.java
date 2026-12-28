package com.androidrescue.remote.companion.session;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

import android.app.Application;
import android.app.NotificationManager;
import android.app.job.JobInfo;
import android.app.job.JobScheduler;
import android.content.ComponentName;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.ActivityInfo;
import android.content.pm.ResolveInfo;
import android.os.BatteryManager;
import android.os.Looper;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;

import java.util.List;
import org.json.JSONObject;
import org.junit.After;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;

/** R0.8 faster availability and fallback consent on the JVM (fake core). */
@RunWith(RobolectricTestRunner.class)
public class AvailabilityTest {
    @Rule public TemporaryFolder temp = new TemporaryFolder();
    private FakeCore core;
    private Application app;
    private static final String DISTRIBUTOR = "io.heckel.ntfy";

    @Before
    public void setUp() throws Exception {
        FakeAndroidKeyStore.install();
        FakeDocumentsProvider.install(temp.newFolder());
        core = new FakeCore();
        Core.setForTesting(core);
        app = RuntimeEnvironment.getApplication();
        shadowOf(app.getSystemService(NotificationManager.class)).setNotificationsEnabled(true);
        PersistentTest.pair(app, true);
        PersistentTest.enable(app);
    }

    @After
    public void tearDown() {
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        Core.setForTesting(null);
    }

    private void charging(boolean on) {
        app.sendStickyBroadcast(new Intent(Intent.ACTION_BATTERY_CHANGED)
                .putExtra(BatteryManager.EXTRA_LEVEL, 70).putExtra(BatteryManager.EXTRA_SCALE, 100)
                .putExtra(BatteryManager.EXTRA_STATUS, on ? BatteryManager.BATTERY_STATUS_CHARGING : BatteryManager.BATTERY_STATUS_DISCHARGING));
    }

    private JSONObject lastInput() throws Exception {
        return new JSONObject(core.checkInInputs.get(core.checkInInputs.size() - 1));
    }

    private void installDistributor() {
        ResolveInfo ri = new ResolveInfo();
        ri.activityInfo = new ActivityInfo();
        ri.activityInfo.packageName = DISTRIBUTOR;
        ri.activityInfo.name = DISTRIBUTOR + ".Receiver";
        shadowOf(app.getPackageManager()).addResolveInfoForIntent(new Intent(UnifiedPush.REGISTER), ri);
    }

    @Test public void chargingSchedulesFastChecksWithChargingConstraint() throws Exception {
        charging(false);
        PersistentController.checkIn(app);
        JobScheduler js = app.getSystemService(JobScheduler.class);
        assertNull("no fast checks on battery", js.getPendingJob(PersistentScheduler.JOB_FAST));
        assertFalse(lastInput().getJSONObject("presence").getBoolean("fast"));
        charging(true);
        PersistentController.checkIn(app);
        JobInfo fast = js.getPendingJob(PersistentScheduler.JOB_FAST);
        assertNotNull(fast);
        assertTrue("waits while unplugged", fast.isRequireCharging());
        assertEquals(PersistentScheduler.FAST_MS, fast.getMinLatencyMillis());
        assertTrue(lastInput().getJSONObject("presence").getBoolean("fast"));
        PersistentScheduler.cancel(app);
        assertNull(js.getPendingJob(PersistentScheduler.JOB_FAST));
    }

    @Test public void fallbackNeedsOwnerConsentAndTheRequest() throws Exception {
        PersistentServer s = PersistentServer.create(app, "job-fb-000000001", "recover", null, "job", true, null);
        assertFalse("owner has not allowed it", new JSONObject(core.lastConfig).optBoolean("fallback"));
        s.stop("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        new PersistentStore(app).setFallback(true);
        s = PersistentServer.create(app, "job-fb-000000002", "recover", null, "job", false, null);
        assertFalse("request did not ask", new JSONObject(core.lastConfig).optBoolean("fallback"));
        s.stop("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        s = PersistentServer.create(app, "job-fb-000000003", "recover", null, "job", true, null);
        JSONObject cfg = new JSONObject(core.lastConfig);
        assertTrue(cfg.getBoolean("fallback"));
        assertTrue(cfg.has("fallback_budget"));
        s.start(n -> {});
        core.listener.onEvent("{\"type\":\"fallback\",\"budget\":{\"day_used\":123,\"window_used\":123}}");
        shadowOf(Looper.getMainLooper()).idle();
        assertEquals(123, new JSONObject(new PersistentStore(app).fallbackBudget()).getInt("day_used"));
        assertTrue(lastPresenceFallbackAfterCheckIn());
    }

    private boolean lastPresenceFallbackAfterCheckIn() throws Exception {
        PersistentController.checkIn(app);
        return lastInput().getJSONObject("presence").getBoolean("fallback");
    }

    @Test public void instantWakeRegistersAndOnlyHonoursOurToken() throws Exception {
        installDistributor();
        assertEquals(List.of(DISTRIBUTOR), UnifiedPush.distributors(app));
        assertTrue(UnifiedPush.register(app, DISTRIBUTOR));
        Intent reg = shadowOf(app).getBroadcastIntents().stream().filter(i -> UnifiedPush.REGISTER.equals(i.getAction())).findFirst().orElse(null);
        assertNotNull(reg);
        assertEquals(DISTRIBUTOR, reg.getPackage());
        PersistentStore ps = new PersistentStore(app);
        String token = reg.getStringExtra("token");
        assertEquals(token, ps.wakeToken());

        UnifiedPush.Receiver rx = new UnifiedPush.Receiver();
        rx.onReceive(app, new Intent(UnifiedPush.NEW_ENDPOINT).putExtra("token", "someone-else").putExtra("endpoint", "https://evil.example/x"));
        assertEquals("", ps.wakeEndpoint());
        rx.onReceive(app, new Intent(UnifiedPush.NEW_ENDPOINT).putExtra("token", token).putExtra("endpoint", "http://plain.example/x"));
        assertEquals("plain http refused", "", ps.wakeEndpoint());
        rx.onReceive(app, new Intent(UnifiedPush.NEW_ENDPOINT).putExtra("token", token).putExtra("endpoint", "https://ntfy.sh/upABC123").putExtra("id", "m1"));
        assertEquals("https://ntfy.sh/upABC123", ps.wakeEndpoint());
        assertTrue("acknowledged", shadowOf(app).getBroadcastIntents().stream().anyMatch(i -> UnifiedPush.MESSAGE_ACK.equals(i.getAction()) && "m1".equals(i.getStringExtra("id"))));

        PersistentController.checkIn(app);
        JSONObject wake = lastInput().getJSONObject("wake");
        assertEquals("https://ntfy.sh/upABC123", wake.getString("endpoint"));
        assertTrue(wake.has("p256dh") && wake.has("auth"));

        // A delivery with a wrong token does nothing; ours starts a visible check.
        rx.onReceive(app, new Intent(UnifiedPush.MESSAGE).putExtra("token", "wrong").putExtra("bytesMessage", new byte[]{1}));
        assertNull(shadowOf(app).getNextStartedService());
        rx.onReceive(app, new Intent(UnifiedPush.MESSAGE).putExtra("token", token).putExtra("bytesMessage", new byte[]{1}));
        Intent started = shadowOf(app).getNextStartedService();
        assertNotNull(started);
        assertEquals(PersistentService.ACTION_CHECK, started.getAction());
        // A burst of wakes runs one check-in.
        rx.onReceive(app, new Intent(UnifiedPush.MESSAGE).putExtra("token", token).putExtra("bytesMessage", new byte[]{1}));
        assertNull("rate limited", shadowOf(app).getNextStartedService());

        // Turning ongoing recovery off unregisters and clears the endpoint.
        PersistentController.endOngoing(app, ps, "test");
        assertEquals("", ps.wakeToken());
        assertTrue(shadowOf(app).getBroadcastIntents().stream().anyMatch(i -> UnifiedPush.UNREGISTER.equals(i.getAction())));
        rx.onReceive(app, new Intent(UnifiedPush.MESSAGE).putExtra("token", token).putExtra("bytesMessage", new byte[]{1}));
        assertNull("old token ignored after revocation", shadowOf(app).getNextStartedService());
    }

    @Test public void distributorUnregistrationClearsWakeAndTellsTheMac() throws Exception {
        installDistributor();
        UnifiedPush.register(app, DISTRIBUTOR);
        PersistentStore ps = new PersistentStore(app);
        String token = ps.wakeToken();
        UnifiedPush.Receiver rx = new UnifiedPush.Receiver();
        rx.onReceive(app, new Intent(UnifiedPush.NEW_ENDPOINT).putExtra("token", token).putExtra("endpoint", "https://ntfy.sh/upX"));
        rx.onReceive(app, new Intent(UnifiedPush.UNREGISTERED).putExtra("token", token));
        assertEquals("", ps.wakeEndpoint());
        PersistentController.checkIn(app);
        assertEquals("the Mac is told to forget the endpoint", "", lastInput().getJSONObject("wake").getString("endpoint"));
    }
}
