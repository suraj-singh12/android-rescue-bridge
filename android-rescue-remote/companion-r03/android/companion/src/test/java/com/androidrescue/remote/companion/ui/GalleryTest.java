package com.androidrescue.remote.companion.ui;

import static org.junit.Assert.*;
import android.app.Activity;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.view.View;
import android.widget.TextView;

import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.saf.FakeDocumentsProvider;
import com.androidrescue.remote.companion.session.ApprovalRequest;
import com.androidrescue.remote.companion.session.SessionModel;

import java.io.File;
import java.io.FileOutputStream;
import java.util.List;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.annotation.GraphicsMode;

/** Draw the actual inflated activities. No system chrome, real files, network or device. */
@RunWith(RobolectricTestRunner.class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
public class GalleryTest {
    @Rule public TemporaryFolder temp = new TemporaryFolder();
    private int width, height;
    private File directory;

    private void capture(Activity a, String name, int action) throws Exception { capture(a, name, action, 0); }

    /** anchor: scroll so this view is near the top (long R0.7 panels). */
    private void capture(Activity a, String name, int action, int anchor) throws Exception {
        View root = a.findViewById(R.id.root);
        root.measure(View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(height, View.MeasureSpec.EXACTLY));
        root.layout(0, 0, width, height);
        a.findViewById(R.id.scroll).animate().cancel();
        a.findViewById(R.id.scroll).setAlpha(1f);
        if (anchor != 0) {
            View v = a.findViewById(anchor);
            int y = 0;
            for (View p = v; p != null && p.getId() != R.id.scroll; p = (View) p.getParent()) y += p.getTop();
            a.findViewById(R.id.scroll).scrollTo(0, Math.max(0, y - 24));
        }
        View target = a.findViewById(action);
        assertTrue(name, target.isShown());
        int[] location = new int[2];
        target.getLocationInWindow(location);
        assertTrue(name, target.getHeight() >= 48 && target.getWidth() >= 48);
        assertTrue(name, location[0] >= 0 && location[0] + target.getWidth() <= width);
        Bitmap frame = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888);
        frame.eraseColor(a.getColor(R.color.canvas)); // Activity window background outside the root view
        root.jumpDrawablesToCurrentState();
        root.draw(new Canvas(frame));
        try (FileOutputStream out = new FileOutputStream(new File(directory, name + ".png"))) {
            assertTrue(frame.compress(Bitmap.CompressFormat.PNG, 100, out));
        }
        frame.recycle();
    }

    @Test public void journey() throws Exception {
        FakeDocumentsProvider.install(temp.newFolder());
        run("light", 390, 800, 1, false);
        run("dark", 390, 800, 1, true);
        run("compact", 320, 568, 1.5f, false);
        run("landscape", 800, 360, 1, true);
        run("tablet", 800, 1024, 1, false);
    }

    private void run(String name, int w, int h, float scale, boolean dark) throws Exception {
        width = w;
        height = h;
        directory = new File("build/gallery", name);
        assertTrue(directory.mkdirs() || directory.isDirectory());
        RuntimeEnvironment.setQualifiers("w" + w + "dp-h" + h + "dp-" +
                (w > h ? "land" : "port") + (dark ? "-night" : "-notnight") + "-mdpi");
        RuntimeEnvironment.setFontScale(scale);
        SessionModel m = SessionModel.get();
        m.resetForTesting();
        var main = Robolectric.buildActivity(MainActivity.class).setup();
        MainActivity a = main.get();
        capture(a, "01-welcome", R.id.add_folder);
        if (com.androidrescue.remote.companion.BuildConfig.DEBUG) {
            a.findViewById(R.id.devices).performClick();
            capture(a, "19-devices", R.id.device_action);
            a.findViewById(R.id.device_action).performClick();
            capture(a, "20-pair", R.id.add_folder);
            a.findViewById(R.id.device_back).performClick();
        }
        a.findViewById(R.id.add_folder).performClick();
        MainActivityTest.pickTree(a, "root");
        capture(a, "02-review", R.id.start);
        a.findViewById(R.id.connection).performClick();
        capture(a, "03-settings", R.id.done);
        ((TextView) a.findViewById(R.id.relay_url)).setText("https://invalid.test");
        a.findViewById(R.id.done).performClick();
        capture(a, "04-invalid", R.id.done);
        ((TextView) a.findViewById(R.id.relay_url)).setText("wss://relay.example.test");
        a.findViewById(R.id.done).performClick();
        capture(a, "04-ready", R.id.start);
        a.onRequestPermissionsResult(MainActivity.REQ_NOTIFICATIONS, new String[0], new int[0]);
        capture(a, "05-permission", R.id.start);
        main.destroy();
        m.resetForStart(List.of("DCIM", "Family albums"));
        main = Robolectric.buildActivity(MainActivity.class).setup();
        a = main.get();
        capture(a, "06-starting", R.id.stop);
        m.phase = SessionModel.Phase.ACTIVE;
        m.expiresAtMs = System.currentTimeMillis() + 1472000;
        m.invite = "ARR1-SYNTHETIC";
        m.coreState = "waiting";
        m.changed();
        capture(a, "07-invite", R.id.stop);
        m.direct = true;
        m.invite = "";
        m.changed();
        capture(a, "21-preparing", R.id.stop);
        m.invite = "synthetic";
        m.changed();
        capture(a, "22-reply", R.id.stop);
        m.direct = false;
        m.personal = true;
        m.invite = "";
        m.changed();
        capture(a, "23-available", R.id.stop);
        m.personal = false;
        m.enrolling = true;
        m.pending = new ApprovalRequest(16, "Rescue on Mac", "31A4B5813DC2", "341 829");
        var pair = Robolectric.buildActivity(ApprovalActivity.class).setup();
        capture(pair.get(), "24-trust", R.id.deny);
        pair.destroy();
        m.enrolling = false;
        m.pending = new ApprovalRequest(17, "Mira’s MacBook", "31A4-B581-3DC2", "572 384");
        var request = Robolectric.buildActivity(ApprovalActivity.class).setup();
        capture(request.get(), "08-compare", R.id.deny);
        request.get().findViewById(R.id.confirm).performClick();
        capture(request.get(), "09-confirm", R.id.allow);
        m.pending = new ApprovalRequest(18, "New request", "ABCD", "111 222");
        m.changed();
        assertFalse(request.get().findViewById(R.id.allow).isEnabled());
        request.destroy();
        m.pending = null;
        m.approvedName = "Mira’s MacBook";
        m.coreState = "connected";
        m.path = "p2p";
        m.changed();
        capture(a, "10-connected", R.id.stop);
        m.coreState = "transferring";
        m.bytesServed = 114000000;
        m.lastFile = "DCIM/Camera/IMG_0258.jpg";
        m.changed();
        capture(a, "11-transfer", R.id.stop);
        m.networkLost = true;
        m.changed();
        capture(a, "12-offline", R.id.stop);
        m.networkLost = false;
        m.coreState = "waiting";
        m.changed();
        capture(a, "13-reconnect", R.id.stop);
        m.path = "relay";
        m.coreState = "connected";
        m.changed();
        capture(a, "14-relay", R.id.stop);
        m.phase = SessionModel.Phase.ENDED;
        m.endedReason = "interrupted";
        m.changed();
        capture(a, "25-interrupted", R.id.again);
        m.endedReason = "metered";
        m.changed();
        capture(a, "26-network-limit", R.id.again);
        int i = 15;
        for (String reason : List.of("expired", "revoked", "denied", "error")) {
            if ("denied".equals(reason)) {
                m.bytesServed = 0;
                m.approvedName = m.lastFile = "";
            }
            m.endedReason = reason;
            m.changed();
            capture(a, i++ + "-" + reason, R.id.again);
        }
        main.destroy();
        m.resetForTesting();
        if (com.androidrescue.remote.companion.BuildConfig.DEBUG) ongoing();
    }

    /** R0.10 owner-approved file management: request, folders and an active window. */
    private void manage(android.app.Application app, MainActivity a, com.androidrescue.remote.companion.core.FakeCore core,
                        com.androidrescue.remote.companion.session.PersistentStore ps) throws Exception {
        var store = new com.androidrescue.remote.companion.session.ManageStore(app);
        String job = "job-gallery-0010";
        store.setRequest(job, System.currentTimeMillis() + 60_000);
        android.content.Intent ask = new android.content.Intent(app, ManageActivity.class).putExtra(ManageActivity.EXTRA_JOB, job);
        var none = Robolectric.buildActivity(ManageActivity.class, ask).setup();
        capture(none.get(), "39-manage-choose", R.id.manage_choose);
        none.destroy();
        store.add(android.provider.DocumentsContract.buildTreeDocumentUri(FakeDocumentsProvider.AUTHORITY, "root"), "DCIM");
        var request = Robolectric.buildActivity(ManageActivity.class, ask).setup();
        capture(request.get(), "40-manage-request", R.id.manage_allow);
        request.destroy();
        a.findViewById(R.id.devices).performClick();
        capture(a, "41-manage-folders", R.id.manage_add, R.id.manage_group);
        var server = com.androidrescue.remote.companion.session.PersistentServer.createManage(app, job,
                System.currentTimeMillis() + 30 * 60_000L, "foreground", null);
        server.start(n -> {});
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"connected\",\"path\":\"p2p\"}");
        for (String op : List.of("put", "mkdir", "move")) core.listener.onEvent("{\"type\":\"change\",\"op\":\"" + op + "\"}");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        a.findViewById(R.id.devices).performClick();
        capture(a, "42-manage-serving", R.id.ongoing_stop, R.id.ongoing);
        server.stop("stopped");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        // R0.11 storage choice: selected folders, all shared storage before
        // and after Android's grant, the approval offering it, a broad window.
        var SA = com.androidrescue.remote.companion.session.StorageAccess.class;
        com.androidrescue.remote.companion.session.StorageAccess.rootsForTesting = List.of(
                new com.androidrescue.remote.companion.session.StorageAccess.Root("Internal storage", "/storage/emulated/0"),
                new com.androidrescue.remote.companion.session.StorageAccess.Root("SD card", "/storage/1A2B-3C4D"));
        var sa = new com.androidrescue.remote.companion.session.StorageAccess(app);
        sa.chooseFolders();
        a.findViewById(R.id.devices).performClick();
        capture(a, "43-storage-folders", R.id.storage_folders, R.id.storage_group);
        com.androidrescue.remote.companion.session.StorageAccess.grantedForTesting = false;
        sa.chooseAll();
        a.findViewById(R.id.devices).performClick();
        capture(a, "44-storage-all-needs-setting", R.id.storage_settings, R.id.storage_group);
        com.androidrescue.remote.companion.session.StorageAccess.grantedForTesting = true;
        a.findViewById(R.id.devices).performClick();
        capture(a, "45-storage-all-on", R.id.storage_all, R.id.storage_group);
        store.setRequest(job + "b", System.currentTimeMillis() + 60_000);
        var all = Robolectric.buildActivity(ManageActivity.class,
                new android.content.Intent(app, ManageActivity.class).putExtra(ManageActivity.EXTRA_JOB, job + "b")).setup();
        all.get().findViewById(R.id.manage_where_all).performClick();
        capture(all.get(), "46-manage-request-all", R.id.manage_allow, R.id.manage_where_group);
        all.destroy();
        var broad = com.androidrescue.remote.companion.session.PersistentServer.createManage(app, job + "b",
                System.currentTimeMillis() + 30 * 60_000L, "foreground", true, false, null);
        broad.start(n -> {});
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"connected\",\"path\":\"p2p\"}");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        a.findViewById(R.id.devices).performClick();
        capture(a, "47-broad-serving", R.id.ongoing_stop, R.id.ongoing);
        broad.stop("stopped");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        sync(app, a, core, ps);
        sa.chooseFolders();
        com.androidrescue.remote.companion.session.StorageAccess.grantedForTesting = null;
        com.androidrescue.remote.companion.session.StorageAccess.rootsForTesting = null;
        store.clear();
        store.clearRequest();
        a.findViewById(R.id.devices).performClick();
    }

    /** R0.12 integrated synchronisation: off, waiting for the Mac, on, a running window. */
    private void sync(android.app.Application app, MainActivity a, com.androidrescue.remote.companion.core.FakeCore core,
                      com.androidrescue.remote.companion.session.PersistentStore ps) throws Exception {
        var ss = new com.androidrescue.remote.companion.session.SyncStore(app);
        ss.clearAll();
        a.findViewById(R.id.devices).performClick();
        capture(a, "48-sync-off", R.id.sync_allow, R.id.sync_group);
        File dcim = new File(temp.getRoot(), "gallery-DCIM"), docs = new File(temp.getRoot(), "gallery-Documents");
        assertTrue((dcim.mkdirs() || dcim.isDirectory()) && (docs.mkdirs() || docs.isDirectory()));
        ss.setFolders(List.of("Camera", "Documents"), List.of(dcim.getAbsolutePath(), docs.getAbsolutePath()));
        ss.setConditions(false, false);
        ss.setEnabled(true);
        a.findViewById(R.id.devices).performClick();
        capture(a, "49-sync-waiting", R.id.sync_allow, R.id.sync_group);
        ps.setState(new org.json.JSONObject(ps.stateJson()).put("sync_mac", new org.json.JSONObject()
                .put("device", "MFZWI3D-BONSGYC-YLTMRWG-C43ENR5-QXGZDMM-FZWI3DP-BONSGYY-LTMRWAD").put("at", 1)).toString());
        ss.recordWindow("done", 734_003_200L);
        a.findViewById(R.id.devices).performClick();
        capture(a, "50-sync-on", R.id.sync_now, R.id.sync_group);
        var w = com.androidrescue.remote.companion.session.PersistentServer.createSync(app, "", "foreground", null);
        w.start(n -> {});
        core.listener.onEvent("{\"type\":\"sync\",\"connected\":true,\"relayed\":false,\"need_bytes\":734003200,\"total_bytes\":1073741824,"
                + "\"need_files\":3,\"sent_bytes\":339738624,\"rate\":41943040,\"eta_s\":18,\"folders\":[]}");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        a.findViewById(R.id.devices).performClick();
        capture(a, "51-sync-running", R.id.ongoing_stop, R.id.ongoing);
        w.stop("stopped");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        ss.clearAll();
    }

    /** R0.7 ongoing recovery states with a synthetic mailbox pairing. */
    private void ongoing() throws Exception {
        var app = RuntimeEnvironment.getApplication();
        com.androidrescue.remote.companion.session.FakeAndroidKeyStore.install();
        var core = new com.androidrescue.remote.companion.core.FakeCore();
        com.androidrescue.remote.companion.core.Core.setForTesting(core);
        var nm = app.getSystemService(android.app.NotificationManager.class);
        org.robolectric.Shadows.shadowOf(nm).setNotificationsEnabled(true);
        new com.androidrescue.remote.companion.session.PersistentStore(app).clearAll();
        new com.androidrescue.remote.companion.session.PersonalStore(app).remove();
        // Pairing review through the mailbox (no local listener address).
        var main = Robolectric.buildActivity(MainActivity.class).setup();
        MainActivity a = main.get();
        a.findViewById(R.id.devices).performClick();
        a.findViewById(R.id.device_action).performClick();
        a.findViewById(R.id.add_folder).performClick();
        MainActivityTest.pickTree(a, "root");
        capture(a, "27-pair-mailbox", R.id.start);
        main.destroy();
        com.androidrescue.remote.companion.session.PersistentTest.pair(app, true);
        main = Robolectric.buildActivity(MainActivity.class).setup();
        a = main.get();
        a.findViewById(R.id.devices).performClick();
        capture(a, "28-ongoing-off", R.id.ongoing_enable, R.id.ongoing);
        var ps = new com.androidrescue.remote.companion.session.PersistentStore(app);
        var c = new com.androidrescue.remote.companion.session.PersistentStore.Consent();
        c.servers.add("https://ntfy.sh");
        c.since = System.currentTimeMillis() / 1000;
        c.until = System.currentTimeMillis() + 90 * com.androidrescue.remote.companion.session.PersistentStore.DAY;
        ps.enable(c);
        com.androidrescue.remote.companion.session.PersistentScheduler.ensure(app);
        ps.log("request", "recover");
        ps.log("serving", "foreground,recover");
        ps.log("connected", "direct");
        ps.log("ended", "window,48213000");
        ps.prefsForTesting().edit().putLong("last_contact", System.currentTimeMillis() - 6 * 60000)
                .putLong("last_checkin", System.currentTimeMillis() - 6 * 60000).commit();
        org.robolectric.Shadows.shadowOf(app.getSystemService(android.os.PowerManager.class))
                .setIgnoringBatteryOptimizations(app.getPackageName(), true);
        a.findViewById(R.id.devices).performClick();
        capture(a, "29-ongoing-on", R.id.ongoing_pause, R.id.ongoing);
        capture(a, "30-ongoing-activity", R.id.ongoing_off, R.id.backup_group);
        // R0.9: the Mac reported a verified copy with encrypted versions.
        ps.setBackup(true, true, false);
        ps.setState("{\"cursor\":1,\"jobs\":{},\"saved\":{\"at\":" + (System.currentTimeMillis() - 40 * 60000)
                + ",\"files\":1342,\"bytes\":5368709120,\"complete\":true,\"versions\":true,\"off_mac\":true}}");
        a.findViewById(R.id.devices).performClick();
        capture(a, "38-saved-copy", R.id.backup_saved, R.id.backup_group);
        ps.setState("{\"cursor\":1,\"jobs\":{}}");
        ps.setBackup(false, true, true);
        manage(app, a, core, ps);
        // R0.8: faster response and slow fallback, before and after opting in.
        capture(a, "36-faster-off", R.id.fallback_allow, R.id.faster_group);
        ps.setFallback(true);
        ps.startWake("gallery-token", "io.heckel.ntfy", "{\"p256dh\":\"x\",\"auth\":\"y\"}");
        ps.setWakeEndpoint("https://ntfy.sh/upGALLERY");
        a.findViewById(R.id.devices).performClick();
        capture(a, "37-faster-on", R.id.fallback_allow, R.id.faster_group);
        ps.stopWake("gallery");
        ps.setFallback(false);
        org.robolectric.Shadows.shadowOf(app.getSystemService(android.os.PowerManager.class))
                .setIgnoringBatteryOptimizations(app.getPackageName(), false);
        a.findViewById(R.id.devices).performClick();
        capture(a, "31-ongoing-battery", R.id.battery_settings, R.id.ongoing);
        org.robolectric.Shadows.shadowOf(app.getSystemService(android.os.PowerManager.class))
                .setIgnoringBatteryOptimizations(app.getPackageName(), true);
        ps.pause(System.currentTimeMillis() + com.androidrescue.remote.companion.session.PersistentStore.DAY);
        a.findViewById(R.id.devices).performClick();
        capture(a, "32-ongoing-paused", R.id.ongoing_pause, R.id.ongoing);
        ps.resume();
        var server = com.androidrescue.remote.companion.session.PersistentServer.create(app, "job-gallery-0001", "recover", null, "foreground", null);
        server.start(n -> {});
        core.listener.onEvent("{\"type\":\"state\",\"state\":\"connected\",\"path\":\"p2p\"}");
        core.listener.onEvent("{\"type\":\"progress\",\"bytes_served\":73400320}");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        a.findViewById(R.id.devices).performClick();
        capture(a, "33-ongoing-serving", R.id.ongoing_stop, R.id.ongoing);
        server.stop("stopped");
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle();
        org.robolectric.Shadows.shadowOf(nm).setNotificationsEnabled(false);
        a.findViewById(R.id.devices).performClick();
        capture(a, "34-ongoing-blocked", R.id.ongoing_pause, R.id.ongoing);
        org.robolectric.Shadows.shadowOf(nm).setNotificationsEnabled(true);
        main.destroy();
        ps.clearAll();
        new com.androidrescue.remote.companion.session.PersonalStore(app).remove();
        com.androidrescue.remote.companion.session.PersistentTest.pair(app, false);
        main = Robolectric.buildActivity(MainActivity.class).setup();
        a = main.get();
        a.findViewById(R.id.devices).performClick();
        capture(a, "35-ongoing-r06-upgrade", R.id.ongoing_enable, R.id.ongoing);
        main.destroy();
        new com.androidrescue.remote.companion.session.PersonalStore(app).remove();
        com.androidrescue.remote.companion.core.Core.setForTesting(null);
    }
}
