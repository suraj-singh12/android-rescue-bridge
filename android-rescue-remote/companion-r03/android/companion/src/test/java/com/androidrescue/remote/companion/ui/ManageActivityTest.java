package com.androidrescue.remote.companion.ui;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;
import static org.robolectric.Shadows.shadowOf;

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
import com.androidrescue.remote.companion.session.FakeAndroidKeyStore;
import com.androidrescue.remote.companion.session.ManageStore;
import com.androidrescue.remote.companion.session.PersistentServer;
import com.androidrescue.remote.companion.session.PersistentStore;
import com.androidrescue.remote.companion.session.PersistentTest;

import org.junit.After;
import org.junit.Before;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;

@RunWith(RobolectricTestRunner.class)
public class ManageActivityTest {
    @Rule public TemporaryFolder temp = new TemporaryFolder();
    private FakeCore core;
    private Application app;
    private static final String JOB = "job-0000000000aa";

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
        com.androidrescue.remote.companion.session.StorageAccess.rootsForTesting = null;
        com.androidrescue.remote.companion.session.StorageAccess.grantedForTesting = null;
        PersistentServer.stopCurrent("stopped");
        shadowOf(Looper.getMainLooper()).idle();
        Core.setForTesting(null);
    }

    private ManageActivity open(String job) {
        Intent i = new Intent(app, ManageActivity.class).putExtra(ManageActivity.EXTRA_JOB, job);
        return Robolectric.buildActivity(ManageActivity.class, i).setup().get();
    }

    private void addFolder() {
        new ManageStore(app).add(DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root"), "DCIM");
    }

    @Test public void staleOrForgedRequestsCloseImmediately() {
        addFolder();
        assertTrue(open(JOB).isFinishing());
        new ManageStore(app).setRequest(JOB, System.currentTimeMillis() + 60_000);
        assertTrue("other job id", open("job-0000000000bb").isFinishing());
    }

    @Test public void allowStartsVisibleChangeWindowForChosenDuration() {
        addFolder();
        new ManageStore(app).setRequest(JOB, System.currentTimeMillis() + 60_000);
        ManageActivity a = open(JOB);
        assertEquals(View.VISIBLE, a.findViewById(R.id.manage_allow).getVisibility());
        assertTrue(a.findViewById(R.id.manage_allow).getFilterTouchesWhenObscured());
        assertTrue(((TextView) a.findViewById(R.id.manage_folders)).getText().toString().contains("DCIM"));
        a.findViewById(R.id.manage_60).performClick();
        long before = System.currentTimeMillis();
        a.findViewById(R.id.manage_allow).performClick();
        assertTrue(a.isFinishing());
        Intent started = shadowOf(app).getNextStartedService();
        assertEquals("manage", started.getStringExtra("kind"));
        assertEquals(JOB, started.getStringExtra("job"));
        long until = started.getLongExtra("until", 0);
        assertTrue(until >= before + 60 * 60_000L && until <= System.currentTimeMillis() + 60 * 60_000L);
        assertEquals("request answered", "", new ManageStore(app).requestJob());
    }

    @Test public void declineTellsTheComputerAndStartsNothing() throws Exception {
        addFolder();
        new ManageStore(app).setRequest(JOB, System.currentTimeMillis() + 60_000);
        ManageActivity a = open(JOB);
        a.findViewById(R.id.manage_decline).performClick();
        assertTrue(a.isFinishing());
        for (int i = 0; i < 100 && core.declined.isEmpty(); i++) Thread.sleep(20);
        assertEquals(JOB, core.declined.get(0));
        assertNull(shadowOf(app).getNextStartedService());
        boolean logged = false;
        for (PersistentStore.Entry e : new PersistentStore(app).history()) logged |= e.kind.equals("manage_declined");
        assertTrue(logged);
    }

    @Test public void withoutFoldersTheOwnerMustChooseOneFirst() {
        new ManageStore(app).setRequest(JOB, System.currentTimeMillis() + 60_000);
        ManageActivity a = open(JOB);
        assertEquals(View.GONE, a.findViewById(R.id.manage_allow).getVisibility());
        assertEquals(View.VISIBLE, a.findViewById(R.id.manage_choose).getVisibility());
        a.findViewById(R.id.manage_choose).performClick();
        Intent pick = shadowOf(a).getNextStartedActivity();
        assertEquals(Intent.ACTION_OPEN_DOCUMENT_TREE, pick.getAction());
        assertTrue((pick.getFlags() & Intent.FLAG_GRANT_WRITE_URI_PERMISSION) != 0);
        Uri u = DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root");
        shadowOf(a).receiveResult(pick, android.app.Activity.RESULT_OK, new Intent().setData(u)
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION));
        assertEquals(View.VISIBLE, a.findViewById(R.id.manage_allow).getVisibility());
    }

    @Test public void allSharedStorageIsOfferedOnlyWhenChosenAndGranted() {
        com.androidrescue.remote.companion.session.StorageAccess sa = new com.androidrescue.remote.companion.session.StorageAccess(app);
        com.androidrescue.remote.companion.session.StorageAccess.rootsForTesting = java.util.List.of(
                new com.androidrescue.remote.companion.session.StorageAccess.Root("Internal storage", "/storage/emulated/0"));
        com.androidrescue.remote.companion.session.StorageAccess.grantedForTesting = true;
        new ManageStore(app).setRequest(JOB, System.currentTimeMillis() + 60_000);
        ManageActivity a = open(JOB);
        assertEquals("folders mode: no choice shown", View.GONE, a.findViewById(R.id.manage_where_group).getVisibility());
        sa.chooseAll();
        com.androidrescue.remote.companion.session.StorageAccess.grantedForTesting = false;
        a = open(JOB);
        assertEquals(View.VISIBLE, a.findViewById(R.id.manage_where_group).getVisibility());
        assertTrue("not granted: offered disabled", !a.findViewById(R.id.manage_where_all).isEnabled());
        com.androidrescue.remote.companion.session.StorageAccess.grantedForTesting = true;
        a = open(JOB);
        assertTrue(a.findViewById(R.id.manage_where_all).getFilterTouchesWhenObscured());
        a.findViewById(R.id.manage_where_all).performClick();
        assertEquals(View.VISIBLE, a.findViewById(R.id.manage_changes).getVisibility());
        assertEquals(View.VISIBLE, a.findViewById(R.id.manage_allow).getVisibility());
        a.findViewById(R.id.manage_changes).performClick(); // view and download only
        a.findViewById(R.id.manage_allow).performClick();
        Intent started = shadowOf(app).getNextStartedService();
        assertTrue(started.getBooleanExtra("all_storage", false));
        assertTrue(!started.getBooleanExtra("changes", true));
    }
}
