package com.androidrescue.remote.companion.session;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

import android.app.Application;
import android.app.NotificationManager;
import android.os.Looper;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.FakeCore;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;

import java.time.Duration;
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

/** R0.11 all shared storage: consent, Android's grant, approval-only use, withdrawal. */
@RunWith(RobolectricTestRunner.class)
public class StorageAccessTest {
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
        StorageAccess.rootsForTesting = List.of(new StorageAccess.Root("Internal storage", "/storage/emulated/0"),
                new StorageAccess.Root("SD card", "/storage/1A2B-3C4D"));
        StorageAccess.grantedForTesting = true;
        PersistentTest.pair(app, true);
        PersistentTest.enable(app);
    }

    @After
    public void tearDown() {
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        StorageAccess.rootsForTesting = null;
        StorageAccess.grantedForTesting = null;
        Core.setForTesting(null);
    }

    private long in(int minutes) { return System.currentTimeMillis() + minutes * 60_000L; }

    private boolean logged(String kind, String detail) {
        for (PersistentStore.Entry e : new PersistentStore(app).history()) if (e.kind.equals(kind) && e.detail.startsWith(detail)) return true;
        return false;
    }

    @Test public void existingInstallsNeverGainBroadAccess() throws Exception {
        StorageAccess sa = new StorageAccess(app);
        assertEquals("default for every install", StorageAccess.FOLDERS, sa.mode());
        assertFalse("Android's grant alone is not the owner's choice", sa.available());
        assertNull(PersistentServer.createManage(app, "job-00000000b001", in(30), "foreground", true, true, null));
        assertTrue(logged("serve_refused", "all_files"));
        assertNull(core.lastBroadConfig);
        // Unattended recovery stays on the folders chosen in Android's picker.
        PersistentServer s = PersistentServer.create(app, "job-00000000b002", "recover", null, "job", null);
        assertNotNull(s);
        assertFalse(new JSONObject(core.lastConfig).has("broad"));
        assertFalse(s.broad());
    }

    @Test public void consentAndGrantOfferBroadOnlyInApprovedWindows() throws Exception {
        StorageAccess sa = new StorageAccess(app);
        sa.chooseAll();
        StorageAccess.grantedForTesting = false;
        assertFalse("consent without Android's grant", sa.available());
        StorageAccess.grantedForTesting = true;
        assertTrue(sa.available());
        assertNull("at most an hour", PersistentServer.createManage(app, "job-00000000b003", in(120), "foreground", true, false, null));
        PersistentServer s = PersistentServer.createManage(app, "job-00000000b003", in(30), "foreground", true, false, null);
        assertNotNull(s);
        assertTrue(s.broad());
        assertEquals("view only: no changes", 0, s.changeUntil());
        JSONObject b = new JSONObject(core.lastBroadConfig).getJSONObject("broad");
        assertFalse(b.getBoolean("changes"));
        assertEquals(2, b.getJSONArray("roots").length());
        assertEquals("/storage/emulated/0", b.getJSONArray("roots").getJSONObject(0).getString("path"));
        assertFalse(new JSONObject(core.lastBroadConfig).has("manage"));
        assertTrue(logged("manage_approved", "all,view,30"));
        s.stop("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        s = PersistentServer.createManage(app, "job-00000000b004", in(15), "foreground", true, true, null);
        assertTrue(new JSONObject(core.lastBroadConfig).getJSONObject("broad").getBoolean("changes"));
        assertTrue(s.changeUntil() > 0);
    }

    @Test public void turningOffAllFilesAccessEndsTheWindowAtOnce() throws Exception {
        StorageAccess sa = new StorageAccess(app);
        sa.chooseAll();
        assertFalse(sa.checkWithdrawn());
        PersistentServer s = PersistentServer.createManage(app, "job-00000000b005", in(30), "foreground", true, true, null);
        s.start(n -> {});
        shadowOf(Looper.getMainLooper()).idle();
        StorageAccess.grantedForTesting = false;
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofSeconds(3));
        assertEquals("permission", core.session.cause);
        assertNull(PersistentServer.current());
        assertTrue(sa.withdrawn());
        assertTrue(logged("storage_withdrawn", ""));
        assertFalse(sa.available());
    }

    @Test public void choosingFoldersAgainForgetsTheConsent() {
        StorageAccess sa = new StorageAccess(app);
        sa.chooseAll();
        sa.chooseFolders();
        assertEquals(StorageAccess.FOLDERS, sa.mode());
        assertEquals(0, sa.consentedAt());
        assertFalse(sa.available());
        assertTrue(logged("storage_folders", ""));
    }
}
