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
import android.net.Uri;
import android.os.Environment;
import android.os.Looper;
import android.provider.DocumentsContract;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;

import java.io.File;
import java.time.Duration;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;
import org.junit.After;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;

/** R0.12 integrated synchronisation on the JVM: real app code, fake core (no engine runs). */
@RunWith(RobolectricTestRunner.class)
public class SyncTest {
    private static final String MAC = "MFZWI3D-BONSGYC-YLTMRWG-C43ENR5-QXGZDMM-FZWI3DP-BONSGYY-LTMRWAD";
    @Rule public TemporaryFolder temp = new TemporaryFolder();
    private FakeCore core;
    private Application app;
    private File camera;

    @Before
    public void setUp() throws Exception {
        FakeAndroidKeyStore.install();
        FakeDocumentsProvider.install(temp.newFolder());
        core = new FakeCore();
        Core.setForTesting(core);
        app = RuntimeEnvironment.getApplication();
        shadowOf(app.getSystemService(NotificationManager.class)).setNotificationsEnabled(true);
        StorageAccess.grantedForTesting = true;
        camera = temp.newFolder("DCIM");
        PersistentTest.pair(app, true);
        PersistentTest.enable(app);
    }

    @After
    public void tearDown() {
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        Core.setForTesting(null);
        StorageAccess.grantedForTesting = null;
    }

    private JSONObject lastInput() throws Exception {
        return new JSONObject(core.checkInInputs.get(core.checkInInputs.size() - 1));
    }

    private SyncStore on() throws Exception {
        SyncStore ss = new SyncStore(app);
        ss.setFolders(List.of("DCIM"), List.of(camera.getAbsolutePath()));
        ss.setConditions(false, false);
        ss.setEnabled(true);
        return ss;
    }

    private void link() throws Exception {
        PersistentStore ps = new PersistentStore(app);
        ps.setState(new JSONObject(ps.stateJson()).put("sync_mac", new JSONObject().put("device", MAC).put("at", 1)).toString());
    }

    @Test public void offByDefaultAndNothingIsOffered() throws Exception {
        assertFalse(new SyncStore(app).enabled());
        PersistentController.checkIn(app);
        assertFalse("never turned on: no offer", lastInput().has("sync"));
        assertNull(PersistentServer.createSync(app, "", "foreground", null));
    }

    @Test public void offerCarriesIdsAndLabelsOnlyAndOffIsSent() throws Exception {
        SyncStore ss = on();
        PersistentController.checkIn(app);
        JSONObject sync = lastInput().getJSONObject("sync");
        assertTrue(sync.getBoolean("enabled"));
        JSONObject offer = sync.getJSONObject("offer");
        assertEquals(MAC, offer.getString("device"));
        JSONArray f = offer.getJSONArray("folders");
        assertEquals(1, f.length());
        assertEquals("DCIM", f.getJSONObject(0).getString("label"));
        assertTrue(f.getJSONObject(0).getString("id").startsWith("arr-"));
        assertFalse("paths never leave the phone", offer.toString().contains(camera.getAbsolutePath()));
        String id = f.getJSONObject(0).getString("id");
        // The same folder keeps its id when the choice changes.
        ss.setFolders(List.of("DCIM"), List.of(camera.getAbsolutePath()));
        assertEquals(id, ss.folders().get(0).id);
        ss.setEnabled(false);
        assertTrue("the engine's ignore file is removed from the owner's folders", camera.getAbsolutePath().equals(
                new JSONArray(core.cleaned.get(core.cleaned.size() - 1)).getJSONObject(0).getString("path")));
        PersistentController.checkIn(app);
        sync = lastInput().getJSONObject("sync");
        assertFalse(sync.getBoolean("enabled"));
        assertEquals("turning it off tells the Mac", 0, sync.getJSONObject("offer").getJSONArray("folders").length());
    }

    @Test public void onlyInternalStorageFoldersCanBeSynchronised() {
        String root = Environment.getExternalStorageDirectory().getAbsolutePath();
        Uri dcim = DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents", "primary:DCIM");
        assertEquals(new File(root, "DCIM").getAbsolutePath(), SyncStore.pathOf(dcim));
        assertNull("whole storage", SyncStore.pathOf(DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents", "primary:")));
        assertNull("Android's app folders", SyncStore.pathOf(DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents", "primary:Android/data")));
        assertNull("escape", SyncStore.pathOf(DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents", "primary:DCIM/../Android")));
        assertNull("SD card", SyncStore.pathOf(DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents", "1234-ABCD:DCIM")));
        assertNull("other provider", SyncStore.pathOf(DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root")));
    }

    @Test public void windowNeedsOwnerChoiceAccessAnswerAndConditions() throws Exception {
        SyncStore ss = on();
        assertNull("the Mac has not answered", PersistentServer.createSync(app, "", "foreground", null));
        link();
        StorageAccess.grantedForTesting = false;
        assertNull("All files access withdrawn", PersistentServer.createSync(app, "", "foreground", null));
        StorageAccess.grantedForTesting = true;
        ss.setConditions(true, false);
        assertNull("Wi-Fi only on an unknown network", PersistentServer.createSync(app, "", "foreground", null));
        ss.setConditions(false, true);
        assertNull("charging only while not charging", PersistentServer.createSync(app, "", "foreground", null));
        ss.setConditions(false, false);
        new PersistentStore(app).pause(System.currentTimeMillis() + PersistentStore.DAY);
        assertNull("paused", PersistentServer.createSync(app, "", "foreground", null));
        new PersistentStore(app).resume();
        PersistentServer s = PersistentServer.createSync(app, "s1", "foreground", null);
        assertNotNull(s);
        JSONObject cfg = new JSONObject(core.lastSyncConfig);
        assertTrue(cfg.getString("binary").endsWith("/libsyncthingnative.so"));
        assertTrue(cfg.getString("home").startsWith(app.getFilesDir().getAbsolutePath()));
        assertEquals(camera.getAbsolutePath(), cfg.getJSONArray("folders").getJSONObject(0).getString("path"));
        assertEquals(MAC, cfg.getJSONObject("mac").getString("device"));
        assertEquals("s1", cfg.getString("job"));
        assertTrue("a request from the Mac is announced on the paired channel", cfg.has("personal_window"));
        long len = cfg.getLong("until_ms") - System.currentTimeMillis();
        assertTrue(len > 55 * 60_000L && len <= 60 * 60_000L);
        assertNull("one window at a time", PersistentServer.createSync(app, "", "foreground", null));
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        assertNotNull(PersistentServer.createSync(app, "", "foreground", null));
        assertFalse("owner-started windows are not announced", new JSONObject(core.lastSyncConfig).has("job"));
    }

    @Test public void progressIsShownAndStopEndsTheEngine() throws Exception {
        on();
        link();
        PersistentServer s = PersistentServer.createSync(app, "", "foreground", null);
        Notification[] last = new Notification[1];
        s.start(n -> last[0] = n);
        shadowOf(Looper.getMainLooper()).idle();
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"connected\",\"path\":\"relay\"}");
        String ev = "{\"type\":\"sync\",\"connected\":true,\"relayed\":true,\"need_bytes\":734003200,\"total_bytes\":1073741824,"
                + "\"need_files\":3,\"sent_bytes\":339738624,\"rate\":4194304,\"eta_s\":175,\"folders\":[]}";
        core.listener.onEvent(ev);
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofSeconds(2));
        core.listener.onEvent(ev); // updates are posted at most once a second
        shadowOf(Looper.getMainLooper()).idle();
        String text = String.valueOf(last[0].extras.getCharSequence(Notification.EXTRA_TEXT));
        assertTrue(text, text.contains("left to send") && text.contains("/s") && text.contains("about 3 minutes") && text.contains("relay"));
        assertEquals("Synchronising with your Mac", String.valueOf(last[0].extras.getCharSequence(Notification.EXTRA_TITLE)));
        assertTrue("Stop is always there", last[0].actions != null && last[0].actions.length == 1);
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        assertEquals("stopped", core.session.cause);
        assertNull(PersistentServer.current());
        SyncStore ss = new SyncStore(app);
        assertEquals("stopped", ss.lastCause());
        assertEquals("sync_ended", new PersistentStore(app).history().get(0).kind);
    }

    @Test public void turningOffOrWithdrawingAccessEndsARunningWindow() throws Exception {
        SyncStore ss = on();
        link();
        PersistentServer.createSync(app, "", "foreground", null).start(n -> { });
        shadowOf(Looper.getMainLooper()).idle();
        ss.setEnabled(false);
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofSeconds(3));
        assertNull("off ends the window", PersistentServer.current());
        assertEquals("stopped", core.session.cause);
        ss.setEnabled(true);
        PersistentServer.createSync(app, "", "foreground", null).start(n -> { });
        shadowOf(Looper.getMainLooper()).idle();
        StorageAccess.grantedForTesting = false;
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofSeconds(3));
        assertNull(PersistentServer.current());
        assertEquals("permission", core.session.cause);
    }

    @Test public void removingTheComputerForgetsTheEngineIdentity() throws Exception {
        SyncStore ss = on();
        assertTrue(ss.home().mkdirs() || ss.home().isDirectory());
        assertTrue(new File(ss.home(), "cert.pem").createNewFile());
        ss.clearAll();
        assertFalse(ss.home().exists());
        assertFalse(ss.enabled());
        assertTrue(ss.folders().isEmpty());
    }

    @Test public void endingOngoingRecoveryTurnsSynchronisationOff() throws Exception {
        on();
        PersistentController.endOngoing(app, new PersistentStore(app), "consent period ended");
        assertFalse(new SyncStore(app).enabled());
    }
}
