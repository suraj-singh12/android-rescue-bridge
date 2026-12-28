package com.androidrescue.remote.companion.session;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.Network;
import android.os.Looper;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;

import java.time.Duration;
import java.util.ArrayList;
import java.util.Set;

import org.junit.After;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.shadows.ShadowNetwork;

@RunWith(RobolectricTestRunner.class)
public class CompanionSessionServiceTest {
    private FakeCore core;

    @Before
    public void setUp() {
        core = new FakeCore();
        Core.setForTesting(core);
        SessionModel.get().resetForTesting();
    }

    @After
    public void tearDown() {
        Core.setForTesting(null);
    }

    private static Notification.Action stopAction(Notification n) {
        assertNotNull(n.actions);
        for (Notification.Action a : n.actions) {
            if ("Stop sharing".contentEquals(a.title)) return a;
        }
        return null;
    }

    @Test
    public void startGoesForegroundWithOngoingNotificationAndStopAction() {
        CompanionSessionService svc = ServiceTestSupport.startService().get();
        Notification n = shadowOf(svc).getLastForegroundNotification();
        assertNotNull("startForeground was called", n);
        assertEquals(Notifications.ID_SESSION, shadowOf(svc).getLastForegroundNotificationId());
        assertTrue("ongoing", (n.flags & Notification.FLAG_ONGOING_EVENT) != 0);
        assertNotNull("Stop action", stopAction(n));
        assertEquals(Notifications.CHANNEL_SESSION, n.getChannelId());
        assertEquals(ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC, svc.getForegroundServiceType());

        // The latest posted notification has the countdown to expiry.
        Notification posted = shadowOf(svc.getSystemService(NotificationManager.class))
                .getNotification(Notifications.ID_SESSION);
        assertTrue(posted.extras.getBoolean(Notification.EXTRA_SHOW_CHRONOMETER));
        assertTrue(posted.extras.getBoolean(Notification.EXTRA_CHRONOMETER_COUNT_DOWN));
        assertEquals(core.session.expiresAt, posted.when);
        assertTrue((posted.flags & Notification.FLAG_ONGOING_EVENT) != 0);

        assertEquals(1, core.session.startCalls);
        assertTrue(core.lastConfig.contains("\"scopes\":[\"DCIM\"]"));
        assertTrue(core.lastConfig.contains("\"ttl_seconds\":1800"));
        SessionModel m = SessionModel.get();
        assertEquals(SessionModel.Phase.ACTIVE, m.phase);
        assertEquals("ARR1-FAKE-INVITE", m.invite);
        assertFalse(shadowOf(svc).isStoppedBySelf());
    }

    @Test
    public void stopActionStopsSessionAndService() {
        CompanionSessionService svc = ServiceTestSupport.startService().get();
        Notification.Action stop = stopAction(shadowOf(svc).getLastForegroundNotification());
        PendingIntent pi = stop.actionIntent;
        assertTrue(shadowOf(pi).isServiceIntent());
        assertTrue(pi.isImmutable());
        Intent saved = shadowOf(pi).getSavedIntent();
        assertEquals(CompanionSessionService.ACTION_STOP, saved.getAction());

        int r = svc.onStartCommand(saved, 0, 2);
        assertEquals(Service.START_NOT_STICKY, r);
        assertEquals(1, core.session.stopCalls);
        assertTrue(shadowOf(svc).isStoppedBySelf());
        assertTrue(shadowOf(svc).isForegroundStopped());
        assertTrue(shadowOf(svc).getNotificationShouldRemoved());
        assertEquals(SessionModel.Phase.ENDED, SessionModel.get().phase);
        assertEquals("revoked", SessionModel.get().endedReason);

        // Idempotent: a second Stop does not call the core again.
        assertEquals(Service.START_NOT_STICKY, svc.onStartCommand(saved, 0, 3));
        assertEquals(1, core.session.stopCalls);
    }

    @Test
    public void endedEventFromCoreStopsService() {
        CompanionSessionService svc = ServiceTestSupport.startService().get();
        // Delivered on a "Go" thread in production; posted to the main looper.
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"ended\",\"path\":\"\",\"reason\":\"expired\"}");
        assertFalse(shadowOf(svc).isStoppedBySelf());
        shadowOf(Looper.getMainLooper()).idle();
        assertTrue(shadowOf(svc).isStoppedBySelf());
        assertTrue(shadowOf(svc).isForegroundStopped());
        assertEquals("expired", SessionModel.get().endedReason);
        assertNull(SessionModel.get().controller);
        assertEquals("", SessionModel.get().invite);
    }

    @Test
    public void stateAndProgressEventsUpdateModel() {
        ServiceTestSupport.startService();
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"connected\",\"path\":\"relay\",\"reason\":\"\"}");
        core.listener.onEvent("{\"type\":\"progress\",\"bytes_served\":5000000000,\"file\":\"DCIM/IMG_1.jpg\"}");
        core.listener.onEvent("{\"type\":\"log\",\"msg\":\"hello\"}");
        core.listener.onEvent("not json");
        shadowOf(Looper.getMainLooper()).idle();
        SessionModel m = SessionModel.get();
        assertEquals("connected", m.coreState);
        assertEquals("relay", m.path);
        assertEquals(5000000000L, m.bytesServed);
        assertEquals("DCIM/IMG_1.jpg", m.lastFile);
        assertTrue(m.logLines().contains("hello"));
    }

    @Test
    public void approvalRequestPostsNotificationAndIsDismissedByCoreState() {
        CompanionSessionService svc = ServiceTestSupport.startService().get();
        core.listener.onApprovalRequest(7, "Desk", "87E7-1B18-CD99", "557 059");
        shadowOf(Looper.getMainLooper()).idle();
        NotificationManager nm = svc.getSystemService(NotificationManager.class);
        Notification n = shadowOf(nm).getNotification(Notifications.ID_APPROVAL);
        assertNotNull(n);
        assertEquals(Notifications.CHANNEL_APPROVAL, n.getChannelId());
        assertFalse(n.extras.getCharSequence(Notification.EXTRA_TEXT).toString().contains("557 059"));
        assertEquals(NotificationManager.IMPORTANCE_HIGH,
                nm.getNotificationChannel(Notifications.CHANNEL_APPROVAL).getImportance());
        assertNotNull(n.contentIntent);
        assertEquals(7, SessionModel.get().pending.id);

        // A newer request replaces (and denies) the older one.
        core.listener.onApprovalRequest(8, "Desk2", "AAAA-BBBB-CCCC", "111 222");
        shadowOf(Looper.getMainLooper()).idle();
        assertEquals(8, SessionModel.get().pending.id);
        assertEquals(1, core.session.denied.size());
        assertEquals(7L, (long) core.session.denied.get(0));

        // R0.4 SR-02: another connection returning to "waiting" keeps the prompt.
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"waiting\",\"path\":\"p2p\",\"reason\":\"\"}");
        shadowOf(Looper.getMainLooper()).idle();
        assertEquals(8, SessionModel.get().pending.id);
        assertNotNull(shadowOf(nm).getNotification(Notifications.ID_APPROVAL));

        // The core timed the request out.
        core.listener.onEvent("{\"type\":\"approval_closed\",\"request_id\":8,\"reason\":\"timeout\"}");
        shadowOf(Looper.getMainLooper()).idle();
        assertNull(SessionModel.get().pending);
        assertNull(shadowOf(nm).getNotification(Notifications.ID_APPROVAL));
    }

    @Test
    public void networkChangesAreDebouncedAndCallbackUnregisteredOnStop() {
        CompanionSessionService svc = ServiceTestSupport.startService().get();
        ConnectivityManager cm = svc.getSystemService(ConnectivityManager.class);
        Set<ConnectivityManager.NetworkCallback> cbs = shadowOf(cm).getNetworkCallbacks();
        assertEquals(1, cbs.size());
        ConnectivityManager.NetworkCallback cb = new ArrayList<>(cbs).get(0);
        Network wifi = ShadowNetwork.newInstance(100);
        Network cell = ShadowNetwork.newInstance(101);

        cb.onAvailable(wifi); // initial default network: ignored
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofSeconds(1));
        assertEquals(0, core.session.networkChangedCalls);

        cb.onLost(wifi);
        cb.onAvailable(cell);
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(100));
        assertEquals("debounced", 0, core.session.networkChangedCalls);
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(400));
        assertEquals(1, core.session.networkChangedCalls);

        svc.onStartCommand(new Intent(svc, CompanionSessionService.class)
                .setAction(CompanionSessionService.ACTION_STOP), 0, 2);
        assertEquals(0, shadowOf(cm).getNetworkCallbacks().size());
    }

    @Test
    public void androidFgsTimeoutStopsSession() {
        CompanionSessionService svc = ServiceTestSupport.startService().get();
        svc.onTimeout(1, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
        assertEquals(1, core.session.stopCalls);
        assertTrue(shadowOf(svc).isStoppedBySelf());
        assertEquals("expired", SessionModel.get().endedReason);
    }

    @Test
    public void coreFailureEndsWithError() {
        core.failNewSession = new IllegalArgumentException("bad config");
        CompanionSessionService svc = ServiceTestSupport.startService().get();
        assertTrue(shadowOf(svc).isStoppedBySelf());
        assertEquals("error", SessionModel.get().endedReason);
        assertEquals("Unable to start", SessionModel.get().endedDetail);
    }

    @Test
    public void eventsAfterEndAreIgnored() {
        ServiceTestSupport.startService().get().stopSharing();
        core.listener.onApprovalRequest(9, "Late", "K", "000 000");
        shadowOf(Looper.getMainLooper()).idle();
        assertNull(SessionModel.get().pending);
        assertEquals("revoked", SessionModel.get().endedReason);
        assertNotNull(RuntimeEnvironment.getApplication());
    }

    @Test
    public void transferFilenameArrivesOnStateBeforeByteCounts() {
        ServiceTestSupport.startService();
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"transferring\",\"file\":\"DCIM/test.jpg\"}");
        core.listener.onEvent("{\"type\":\"progress\",\"bytes_served\":128}");
        shadowOf(Looper.getMainLooper()).idle();
        SessionModel m = SessionModel.get();
        assertEquals("DCIM/test.jpg", m.lastFile);
        assertEquals(SessionStatus.TRANSFER, SessionStatus.from(m));
        assertEquals(128, m.bytesServed);
    }
}
