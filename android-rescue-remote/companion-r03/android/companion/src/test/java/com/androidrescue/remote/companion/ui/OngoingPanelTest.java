package com.androidrescue.remote.companion.ui;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.Application;
import android.app.NotificationManager;
import android.view.View;
import android.widget.TextView;

import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;
import com.androidrescue.remote.companion.session.FakeAndroidKeyStore;
import com.androidrescue.remote.companion.session.PersistentScheduler;
import com.androidrescue.remote.companion.session.PersistentStore;
import com.androidrescue.remote.companion.session.PersistentTest;
import com.androidrescue.remote.companion.session.SessionModel;

import org.junit.After;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.shadows.ShadowAlertDialog;

@RunWith(RobolectricTestRunner.class)
public class OngoingPanelTest {
    @Rule public TemporaryFolder temp = new TemporaryFolder();
    private FakeCore core;

    @Before public void setUp() throws Exception {
        FakeAndroidKeyStore.install();
        FakeDocumentsProvider.install(temp.newFolder());
        core = new FakeCore();
        Core.setForTesting(core);
        SessionModel.get().resetForTesting();
        Application app = RuntimeEnvironment.getApplication();
        shadowOf(app.getSystemService(NotificationManager.class)).setNotificationsEnabled(true);
    }

    @After public void tearDown() { Core.setForTesting(null); }

    private static void idle() { shadowOf(android.os.Looper.getMainLooper()).idle(); }

    private MainActivity openDevices() {
        MainActivity a = Robolectric.buildActivity(MainActivity.class).setup().get();
        a.findViewById(R.id.devices).performClick();
        return a;
    }

    @Test public void enablingNeedsScreenLockThenExplicitConsentThenShowsStopCodeOnce() throws Exception {
        if (!com.androidrescue.remote.companion.BuildConfig.DEBUG) return;
        PersistentTest.pair(RuntimeEnvironment.getApplication(), true);
        MainActivity a = openDevices();
        View enable = a.findViewById(R.id.ongoing_enable);
        assertEquals(View.VISIBLE, enable.getVisibility());
        assertTrue(enable.getFilterTouchesWhenObscured());
        assertEquals("R0.7 pairings have no 30-minute local window", View.GONE, a.findViewById(R.id.device_action).getVisibility());
        PersistentStore ps = new PersistentStore(a);

        // A failed or cancelled screen-lock check changes nothing.
        a.onActivityResult(OngoingPanel.CONFIRM_ONGOING, Activity.RESULT_CANCELED, null);
        assertFalse(ps.enabled());
        assertTrue(ShadowAlertDialog.getShownDialogs().isEmpty());

        a.onActivityResult(OngoingPanel.CONFIRM_ONGOING, Activity.RESULT_OK, null);
        AlertDialog consent = (AlertDialog) ShadowAlertDialog.getLatestDialog();
        String text = shadowOf(consent).getMessage().toString();
                assertTrue(text.contains("DCIM") && text.contains("Stop") && text.contains("ntfy.sh") && text.contains("90 days"));
        assertFalse("consent alone is not enabling", ps.enabled());
        assertTrue(consent.getButton(AlertDialog.BUTTON_POSITIVE).getFilterTouchesWhenObscured());
        consent.getButton(AlertDialog.BUTTON_POSITIVE).performClick();
        idle();
        assertTrue(ps.enabled());
        assertTrue(PersistentScheduler.scheduled(a));
        AlertDialog code = (AlertDialog) ShadowAlertDialog.getLatestDialog();
        assertTrue(shadowOf(code).getMessage().toString().contains("ABCD-EFGH-JKLM-NPQR-STUV"));

        a.findViewById(R.id.devices).performClick();
        assertEquals(View.VISIBLE, a.findViewById(R.id.ongoing_off).getVisibility());
        assertEquals(View.VISIBLE, a.findViewById(R.id.ongoing_pause).getVisibility());
        assertEquals(View.VISIBLE, a.findViewById(R.id.device_action).getVisibility());
        assertEquals(a.getString(R.string.check_now), ((TextView) a.findViewById(R.id.device_action)).getText().toString());
    }

    @Test public void r06LocalPairingKeepsWindowsAndExplainsUpgrade() throws Exception {
        if (!com.androidrescue.remote.companion.BuildConfig.DEBUG) return;
        PersistentTest.pair(RuntimeEnvironment.getApplication(), false);
        MainActivity a = openDevices();
        assertEquals(a.getString(R.string.device_start), ((TextView) a.findViewById(R.id.device_action)).getText().toString());
        assertTrue(((TextView) a.findViewById(R.id.ongoing_detail)).getText().toString().contains("30-minute"));
        assertFalse(new PersistentStore(a).enabled());
    }

    @Test public void turnOffAndRemoveNotifyTheMacAndClearConsent() throws Exception {
        if (!com.androidrescue.remote.companion.BuildConfig.DEBUG) return;
        PersistentTest.pair(RuntimeEnvironment.getApplication(), true);
        MainActivity a = openDevices();
        a.onActivityResult(OngoingPanel.CONFIRM_ONGOING, Activity.RESULT_OK, null);
        ((AlertDialog) ShadowAlertDialog.getLatestDialog()).getButton(AlertDialog.BUTTON_POSITIVE).performClick();
        idle();
        a.findViewById(R.id.devices).performClick();
        a.findViewById(R.id.ongoing_off).performClick();
        AlertDialog off = (AlertDialog) ShadowAlertDialog.getLatestDialog();
        off.getButton(AlertDialog.BUTTON_POSITIVE).performClick();
        idle();
        assertFalse(new PersistentStore(a).enabled());
        assertFalse(PersistentScheduler.scheduled(a));
        for (int i = 0; i < 50 && core.notices.isEmpty(); i++) Thread.sleep(20);
        assertEquals("off", core.notices.get(0));
    }

    @Test public void forceStopIsRepairedWhenTheOwnerOpensCompanion() throws Exception {
        if (!com.androidrescue.remote.companion.BuildConfig.DEBUG) return;
        Application app = RuntimeEnvironment.getApplication();
        PersistentTest.pair(app, true);
        PersistentStore ps = new PersistentStore(app);
        PersistentStore.Consent c = new PersistentStore.Consent();
        c.servers.add("https://ntfy.sh");
        c.since = 1;
        ps.enable(c);
        assertFalse(PersistentScheduler.scheduled(app));
        Robolectric.buildActivity(MainActivity.class).setup();
        assertTrue(PersistentScheduler.scheduled(app));
        assertEquals("restored", ps.history().get(0).kind);
    }
}
