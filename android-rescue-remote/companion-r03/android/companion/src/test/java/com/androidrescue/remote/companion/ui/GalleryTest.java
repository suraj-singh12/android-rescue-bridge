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

    private void capture(Activity a, String name, int action) throws Exception {
        View root = a.findViewById(R.id.root);
        root.measure(View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(height, View.MeasureSpec.EXACTLY));
        root.layout(0, 0, width, height);
        a.findViewById(R.id.scroll).animate().cancel();
        a.findViewById(R.id.scroll).setAlpha(1f);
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
    }
}
