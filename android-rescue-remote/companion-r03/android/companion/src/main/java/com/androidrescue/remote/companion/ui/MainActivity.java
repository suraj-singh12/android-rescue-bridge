package com.androidrescue.remote.companion.ui;

import android.Manifest;
import android.app.Activity;
import android.app.NotificationManager;
import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.PersistableBundle;
import android.os.SystemClock;
import android.provider.DocumentsContract;
import android.provider.Settings;
import android.text.format.Formatter;
import android.view.View;
import android.view.WindowInsets;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.Chronometer;
import android.widget.EditText;
import android.widget.RadioGroup;
import android.widget.TextView;
import android.widget.Toast;

import com.androidrescue.remote.companion.BuildConfig;
import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.session.CompanionSessionService;
import com.androidrescue.remote.companion.session.SessionConfig;
import com.androidrescue.remote.companion.session.SessionModel;
import com.androidrescue.remote.companion.saf.ScopeNames;

import java.util.ArrayList;

/** Owner screen: pick folders, start/stop sharing, show the invite and status. */
public class MainActivity extends Activity implements SessionModel.Observer {
    static final int REQ_TREE = 1;
    static final int REQ_NOTIFICATIONS = 2;
    private static final String STATE_NAMES = "names";
    private static final String STATE_URIS = "uris";

    private final SessionModel model = SessionModel.get();
    /** Owner-picked folders. Grants are NOT persisted: they end with the process. */
    private ArrayList<String> folderNames = new ArrayList<>();
    private ArrayList<Uri> folderUris = new ArrayList<>();
    private long lastLaunchedApprovalId = Long.MIN_VALUE;
    private boolean resumed;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_main);
        View root = findViewById(R.id.root);
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            Insets i = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.ime()
                    | WindowInsets.Type.displayCutout());
            v.setPadding(i.left, i.top, i.right, i.bottom);
            return WindowInsets.CONSUMED;
        });
        if (savedInstanceState != null) {
            ArrayList<String> n = savedInstanceState.getStringArrayList(STATE_NAMES);
            ArrayList<Uri> u = urisFrom(savedInstanceState);
            if (n != null && u != null && n.size() == u.size()) {
                folderNames = n;
                folderUris = u;
            }
        }
        findViewById(R.id.add_folder).setOnClickListener(v -> addFolder());
        findViewById(R.id.clear_folders).setOnClickListener(v -> {
            folderNames.clear();
            folderUris.clear();
            render();
        });
        findViewById(R.id.start).setOnClickListener(v -> onStartClicked());
        findViewById(R.id.stop).setOnClickListener(v -> CompanionSessionService.stop(this));
        findViewById(R.id.copy).setOnClickListener(v -> copyInvite());
        findViewById(R.id.share).setOnClickListener(v -> shareInvite());
        findViewById(R.id.notif_settings).setOnClickListener(v -> startActivity(
                new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                        .putExtra(Settings.EXTRA_APP_PACKAGE, getPackageName())));
        findViewById(R.id.demo).setVisibility(BuildConfig.DEBUG ? View.VISIBLE : View.GONE);
        render();
    }

    @SuppressWarnings("deprecation")
    private static ArrayList<Uri> urisFrom(Bundle b) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            return b.getParcelableArrayList(STATE_URIS, Uri.class);
        }
        return b.getParcelableArrayList(STATE_URIS);
    }

    @Override
    protected void onSaveInstanceState(Bundle out) {
        super.onSaveInstanceState(out);
        out.putStringArrayList(STATE_NAMES, folderNames);
        out.putParcelableArrayList(STATE_URIS, folderUris);
    }

    @Override
    protected void onStart() {
        super.onStart();
        model.addObserver(this);
        render();
    }

    @Override
    protected void onResume() {
        super.onResume();
        resumed = true;
        maybeShowApproval();
    }

    @Override
    protected void onPause() {
        resumed = false;
        super.onPause();
    }

    @Override
    protected void onStop() {
        model.removeObserver(this);
        super.onStop();
    }

    @Override
    public void onSessionChanged(SessionModel m) {
        render();
        maybeShowApproval();
    }

    private void maybeShowApproval() {
        if (!resumed || model.pending == null || model.pending.id == lastLaunchedApprovalId) return;
        lastLaunchedApprovalId = model.pending.id;
        startActivity(new Intent(this, ApprovalActivity.class)
                .putExtra(ApprovalActivity.EXTRA_REQUEST_ID, model.pending.id));
    }

    // ---- folders -------------------------------------------------------------

    private void addFolder() {
        Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE);
        try {
            startActivityForResult(i, REQ_TREE);
        } catch (android.content.ActivityNotFoundException e) {
            showError(getString(R.string.err_folder));
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode != REQ_TREE || resultCode != RESULT_OK || data == null || data.getData() == null) return;
        Uri tree = data.getData();
        // Deliberately no takePersistableUriPermission(): access ends with this process.
        if (folderUris.contains(tree)) {
            render();
            return;
        }
        String display = queryTreeName(tree);
        if (display == null) {
            showError(getString(R.string.err_folder));
            return;
        }
        folderNames.add(ScopeNames.unique(display, folderNames));
        folderUris.add(tree);
        showError(null);
        render();
    }

    private String queryTreeName(Uri tree) {
        try {
            Uri doc = DocumentsContract.buildDocumentUriUsingTree(tree, DocumentsContract.getTreeDocumentId(tree));
            try (Cursor c = getContentResolver().query(doc,
                    new String[]{DocumentsContract.Document.COLUMN_DISPLAY_NAME}, (Bundle) null, null)) {
                if (c != null && c.moveToFirst()) return c.getString(0);
            }
        } catch (RuntimeException e) {
            return null;
        }
        return null;
    }

    // ---- start/stop ------------------------------------------------------------

    private int ttlMinutes() {
        int id = ((RadioGroup) findViewById(R.id.ttl_group)).getCheckedRadioButtonId();
        if (id == R.id.ttl_15) return 15;
        if (id == R.id.ttl_60) return 60;
        return 30;
    }

    void onStartClicked() {
        if (folderNames.isEmpty()) {
            showError(getString(R.string.err_no_folders));
            return;
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, REQ_NOTIFICATIONS);
                return;
            }
        } else if (!getSystemService(NotificationManager.class).areNotificationsEnabled()) {
            // Android 12/12L: no runtime permission, but notifications can be switched off.
            showNotificationsRequired();
            return;
        }
        startSharing();
    }

    private void showNotificationsRequired() {
        showError(getString(R.string.err_notifications));
        findViewById(R.id.notif_settings).setVisibility(View.VISIBLE);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode != REQ_NOTIFICATIONS) return;
        if (grantResults.length > 0 && grantResults[0] == PackageManager.PERMISSION_GRANTED) {
            findViewById(R.id.notif_settings).setVisibility(View.GONE);
            startSharing();
        } else {
            showNotificationsRequired();
        }
    }

    private void startSharing() {
        SessionConfig cfg;
        try {
            cfg = new SessionConfig.Builder()
                    .scopes(folderNames)
                    .ttlMinutes(ttlMinutes())
                    .relayUrl(((EditText) findViewById(R.id.relay_url)).getText().toString())
                    .relayToken(((EditText) findViewById(R.id.relay_token)).getText().toString())
                    .demo(BuildConfig.DEBUG && ((CheckBox) findViewById(R.id.demo)).isChecked())
                    .allowLoopbackWs(BuildConfig.DEBUG)
                    .build();
        } catch (IllegalArgumentException e) {
            showError(e.getMessage());
            return;
        }
        showError(null);
        CompanionSessionService.start(this, cfg.toJson(), folderNames, new ArrayList<>(folderUris), cfg.ttlSeconds);
    }

    // ---- invite ------------------------------------------------------------------

    private void copyInvite() {
        if (model.invite.isEmpty()) return;
        ClipboardManager cm = getSystemService(ClipboardManager.class);
        ClipData clip = ClipData.newPlainText(getString(R.string.invite_title), model.invite);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            // Keep the invite out of clipboard previews.
            PersistableBundle extras = new PersistableBundle();
            extras.putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true);
            clip.getDescription().setExtras(extras);
        }
        cm.setPrimaryClip(clip);
        Toast.makeText(this, R.string.copied, Toast.LENGTH_SHORT).show();
    }

    private void shareInvite() {
        if (model.invite.isEmpty()) return;
        Intent send = new Intent(Intent.ACTION_SEND)
                .setType("text/plain")
                .putExtra(Intent.EXTRA_TEXT, model.invite);
        startActivity(Intent.createChooser(send, getString(R.string.share)));
    }

    // ---- rendering -----------------------------------------------------------------

    private void showError(String msg) {
        TextView t = findViewById(R.id.error);
        t.setText(msg == null ? "" : msg);
        t.setVisibility(msg == null ? View.GONE : View.VISIBLE);
    }

    static String describePath(String path) {
        if ("p2p".equals(path)) return "direct (p2p)";
        if ("relay".equals(path)) return "via relay";
        return "—";
    }

    static String describeEnded(String reason) {
        switch (reason) {
            case "revoked": return "stopped";
            case "expired": return "time is up";
            case "denied": return "helper was denied";
            default: return "error";
        }
    }

    void render() {
        boolean live = model.isLive();
        findViewById(R.id.setup_panel).setVisibility(live ? View.GONE : View.VISIBLE);
        findViewById(R.id.active_panel).setVisibility(live ? View.VISIBLE : View.GONE);
        findViewById(R.id.start).setEnabled(!live);

        TextView ended = findViewById(R.id.ended);
        if (!live && model.phase == SessionModel.Phase.ENDED) {
            String text = getString(R.string.ended_fmt, describeEnded(model.endedReason));
            if (!model.endedDetail.isEmpty()) text += " (" + model.endedDetail + ")";
            ended.setText(text);
            ended.setVisibility(View.VISIBLE);
        } else {
            ended.setVisibility(View.GONE);
        }

        TextView folders = findViewById(R.id.folders);
        folders.setText(folderNames.isEmpty() ? getString(R.string.folders_none) : "• " + String.join("\n• ", folderNames));

        ((TextView) findViewById(R.id.invite)).setText(model.invite);
        String st = model.phase == SessionModel.Phase.STARTING ? "starting"
                : model.coreState.isEmpty() ? "active" : model.coreState;
        ((TextView) findViewById(R.id.state)).setText(getString(R.string.state_fmt, st));
        ((TextView) findViewById(R.id.path)).setText(getString(R.string.path_fmt, describePath(model.path)));
        ((TextView) findViewById(R.id.bytes)).setText(getString(R.string.bytes_fmt,
                Formatter.formatFileSize(this, model.bytesServed)));
        TextView lastFile = findViewById(R.id.last_file);
        lastFile.setText(model.lastFile.isEmpty() ? "" : getString(R.string.last_file_fmt, model.lastFile));
        ((TextView) findViewById(R.id.log)).setText(String.join("\n", model.logLines()));
        ((TextView) findViewById(R.id.core_version)).setText(model.coreVersion.isEmpty() ? ""
                : getString(R.string.core_version_fmt, model.coreVersion));

        Chronometer ch = findViewById(R.id.remaining);
        if (live && model.expiresAtMs > 0) {
            long left = model.expiresAtMs - System.currentTimeMillis();
            ch.setBase(SystemClock.elapsedRealtime() + Math.max(0, left));
            ch.setCountDown(true);
            ch.start();
        } else {
            ch.stop();
        }
    }
}
