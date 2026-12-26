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
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.PersistableBundle;
import android.os.SystemClock;
import android.provider.DocumentsContract;
import android.provider.Settings;
import android.text.format.Formatter;
import android.view.HapticFeedbackConstants;
import android.view.View;
import android.view.inputmethod.InputMethodManager;
import android.widget.Button;
import android.widget.Chronometer;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.RadioGroup;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;
import com.androidrescue.remote.companion.BuildConfig;
import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.saf.ScopeNames;
import com.androidrescue.remote.companion.session.CompanionSessionService;
import com.androidrescue.remote.companion.session.SessionConfig;
import com.androidrescue.remote.companion.session.SessionModel;
import com.androidrescue.remote.companion.session.SessionStatus;
import java.util.ArrayList;

/** Owner screen: pick folders, start/stop sharing, show the invite and status. */
public class MainActivity extends Activity implements SessionModel.Observer {
    static final int REQ_TREE = 1;
    static final int REQ_NOTIFICATIONS = 2;
    // Never restore a previous process's temporary SAF selections.
    private static final String PROCESS = java.util.UUID.randomUUID().toString();
    private static final String STATE_NAMES = "names";
    private static final String STATE_URIS = "uris";

    private final SessionModel model = SessionModel.get();
    /** Owner-picked folders. Grants are NOT persisted: they end with the process. */
    private ArrayList<String> folderNames = new ArrayList<>();
    private ArrayList<Uri> folderUris = new ArrayList<>();
    private long lastLaunchedApprovalId = Long.MIN_VALUE;
    private boolean resumed;
    private boolean settings;
    private boolean reviewed;
    private String address = "";
    private String page = "";
    private long countdown;
    private EditText url;
    private android.window.OnBackInvokedCallback backCallback;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_main);
        ReadingColumn.install(this);
        if (getResources().getConfiguration().screenHeightDp < 600) {
            show(R.id.welcome_art, false);
            show(R.id.symbol, false);
        }
        url = findViewById(R.id.relay_url);
        if (savedInstanceState != null && PROCESS.equals(savedInstanceState.getString("process"))) {
            settings = savedInstanceState.getBoolean("settings");
            address = savedInstanceState.getString("address", "");
            reviewed = savedInstanceState.getBoolean("reviewed") && !model.isLive();
            ArrayList<String> n = savedInstanceState.getStringArrayList(STATE_NAMES);
            ArrayList<Uri> u = urisFrom(savedInstanceState);
            if (n != null && u != null && n.size() == u.size()) {
                folderNames = n;
                folderUris = u;
            }
        }
        if (BuildConfig.DEBUG) label(R.id.url_hint).setText(R.string.debug_hint);
        label(R.id.version).setText(getString(R.string.version, BuildConfig.VERSION_NAME));
        findViewById(R.id.settings).setOnClickListener(v -> openSettings());
        findViewById(R.id.connection).setOnClickListener(v -> openSettings());
        findViewById(R.id.done).setOnClickListener(v -> closeSettings(true));
        findViewById(R.id.back).setOnClickListener(v -> closeSettings(false));
        url.setOnEditorActionListener((v, action, event) -> {
            closeSettings(true);
            return true;
        });
        findViewById(R.id.again).setOnClickListener(v -> {
            reviewed = true;
            render();
        });
        findViewById(R.id.compare).setOnClickListener(v -> {
            lastLaunchedApprovalId = Long.MIN_VALUE;
            maybeShowApproval();
        });
        findViewById(R.id.add_folder).setOnClickListener(v -> addFolder());
        findViewById(R.id.clear_folders).setOnClickListener(v -> {
            folderNames.clear();
            folderUris.clear();
            showError(null);
            render();
        });
        findViewById(R.id.start).setOnClickListener(v -> onStartClicked());
        findViewById(R.id.stop).setOnClickListener(v -> CompanionSessionService.stop(this));
        findViewById(R.id.copy).setOnClickListener(v -> copyInvite());
        findViewById(R.id.share).setOnClickListener(v -> shareInvite());
        findViewById(R.id.notif_settings).setOnClickListener(v -> startActivity(
                new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                        .putExtra(Settings.EXTRA_APP_PACKAGE, getPackageName())));
        if (settings) registerBack();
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
        out.putString("process", PROCESS);
        out.putBoolean("reviewed", reviewed);
        out.putBoolean("settings", settings);
        out.putString("address", address);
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
        if (findViewById(R.id.notif_settings).getVisibility() == View.VISIBLE
                && getSystemService(NotificationManager.class).areNotificationsEnabled()) {
            showError(null);
        }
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
        if (model.pending == null) lastLaunchedApprovalId = Long.MIN_VALUE;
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
            showError(getString(R.string.duplicate));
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
        if (model.isLive()) return;
        if (folderNames.isEmpty()) {
            showError(getString(R.string.err_no_folders));
            return;
        }
        if (address.isEmpty()) {
            openSettings();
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
                    .relayUrl(address)
                    .allowLoopbackWs(BuildConfig.DEBUG)
                    .build();
        } catch (IllegalArgumentException e) {
            showError(e.getMessage());
            return;
        }
        showError(null);
        try {
            CompanionSessionService.start(this, cfg.toJson(), folderNames, new ArrayList<>(folderUris), cfg.ttlSeconds);
        } catch (RuntimeException unavailable) {
            showError(getString(R.string.err_start));
        }
    }

    // ---- invite ------------------------------------------------------------------

    private void copyInvite() {
        if (model.invite.isEmpty() || SessionStatus.from(model) != SessionStatus.WAITING) return;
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
        if (model.invite.isEmpty() || SessionStatus.from(model) != SessionStatus.WAITING) return;
        Intent send = new Intent(Intent.ACTION_SEND)
                .setType("text/plain")
                .putExtra(Intent.EXTRA_TEXT, model.invite);
        startActivity(Intent.createChooser(send, getString(R.string.share)));
    }

    // ---- rendering -----------------------------------------------------------------

    private void showError(String msg) {
        show(R.id.notif_settings, false);
        TextView t = findViewById(R.id.error);
        t.setText(msg == null ? "" : msg);
        t.setVisibility(msg == null ? View.GONE : View.VISIBLE);
        if (msg != null) {
            ScrollView scroll = findViewById(R.id.scroll);
            scroll.post(() -> scroll.fullScroll(View.FOCUS_DOWN));
        }
    }

    private void registerBack() {
        if (Build.VERSION.SDK_INT >= 33 && backCallback == null) {
            backCallback = () -> closeSettings(false);
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT, backCallback);
        }
    }

    @SuppressWarnings("deprecation")
    // API 31–32 fallback only. API 33+ gestures use registerBack() above.
    @android.annotation.SuppressLint("GestureBackNavigation")
    @Override public void onBackPressed() {
        if (settings) closeSettings(false);
        else super.onBackPressed();
    }

    private void openSettings() {
        settings = true;
        registerBack();
        url.setText(address);
        showError(null);
        render();
    }

    private void closeSettings(boolean save) {
        if (save) {
            String value = url.getText().toString().trim();
            String problem = SessionConfig.relayUrlProblem(value, BuildConfig.DEBUG);
            if (problem != null || value.isEmpty()) {
                showError(problem == null ? getString(R.string.err_relay) : problem);
                return;
            }
            address = value;
        }
        if (Build.VERSION.SDK_INT >= 33 && backCallback != null) {
            getOnBackInvokedDispatcher().unregisterOnBackInvokedCallback(backCallback);
            backCallback = null;
        }
        getSystemService(InputMethodManager.class).hideSoftInputFromWindow(url.getWindowToken(), 0);
        settings = false;
        showError(null);
        render();
    }

    private TextView label(int id) {
        return findViewById(id);
    }

    private void show(int id, boolean visible) {
        findViewById(id).setVisibility(visible ? View.VISIBLE : View.GONE);
    }

    private void renderFolders() {
        LinearLayout group = findViewById(R.id.folders);
        group.removeAllViews();
        for (String name : folderNames) {
            View row = getLayoutInflater().inflate(R.layout.folder_row, group, false);
            ((TextView) row.findViewById(R.id.folder_name)).setText(name);
            View remove = row.findViewById(R.id.remove);
            remove.setContentDescription(getString(R.string.remove_named, name));
            remove.setOnClickListener(v -> {
                int index = folderNames.indexOf(name);
                folderNames.remove(index);
                folderUris.remove(index);
                showError(null);
                render();
            });
            group.addView(row);
        }
        show(R.id.clear_folders, folderNames.size() > 1);
    }

    void render() {
        boolean live = model.isLive();
        if (live) {
            reviewed = false;
            showError(null);
        }
        boolean summary = !reviewed && model.phase == SessionModel.Phase.ENDED;
        boolean setup = !settings && !live && !summary;
        boolean empty = folderNames.isEmpty();
        show(R.id.header, !settings);
        show(R.id.settings, setup);
        show(R.id.settings_panel, settings);
        show(R.id.done, settings);
        show(R.id.setup_panel, setup);
        show(R.id.welcome, empty);
        show(R.id.review, !empty);
        show(R.id.active_panel, live || summary);
        show(R.id.stop, live);
        show(R.id.again, summary);
        show(R.id.add_folder, setup);
        show(R.id.start, setup && !empty);
        if (setup) {
            renderFolders();
            Button add = findViewById(R.id.add_folder);
            add.setText(empty ? R.string.add_folder : R.string.another);
            add.setBackgroundResource(empty ? R.drawable.primary : R.drawable.plain);
            add.setTextColor(getColor(empty ? R.color.inverse : R.color.brand));
            show(R.id.connection, !address.isEmpty());
            label(R.id.start).setText(address.isEmpty() ? R.string.connection : R.string.start);
        }
        if (live || summary) renderSession(live);
        String next = settings ? "settings" : setup ? (empty ? "welcome" : "review")
                : SessionStatus.from(model).name();
        if (!next.equals(page)) {
            ScrollView scroll = findViewById(R.id.scroll);
            scroll.scrollTo(0, 0);
            if (!page.isEmpty() && android.animation.ValueAnimator.areAnimatorsEnabled()) {
                scroll.setAlpha(0.75f);
                scroll.animate().alpha(1f).setDuration(150).start();
            }
            if (summary && !page.isEmpty()) scroll.performHapticFeedback(HapticFeedbackConstants.CONFIRM);
            page = next;
        }
    }

    private void renderSession(boolean live) {
        SessionStatus status = SessionStatus.from(model);
        label(R.id.state).setText(status.title);
        label(R.id.detail).setText(status.detail);
        ((ImageView) findViewById(R.id.symbol)).setImageResource(status.icon);
        show(R.id.busy, status == SessionStatus.STARTING);
        show(R.id.compare, model.pending != null);
        show(R.id.invite_actions, status == SessionStatus.WAITING && !model.invite.isEmpty());
        label(R.id.scopes).setText(String.join("\n", model.scopes));
        label(R.id.scope_label).setText(live ? R.string.scope_label : R.string.last_shared);
        label(R.id.helper).setText(model.approvedName);
        show(R.id.helper, !model.approvedName.isEmpty());
        boolean connected = status == SessionStatus.CONNECTED || status == SessionStatus.TRANSFER;
        show(R.id.path, connected && !model.path.isEmpty());
        label(R.id.path).setText("p2p".equals(model.path) ? R.string.direct : R.string.via_relay);
        show(R.id.bytes, connected || model.bytesServed > 0);
        label(R.id.bytes).setText(getString(R.string.sent, Formatter.formatFileSize(this, model.bytesServed)));
        show(R.id.last_file, !model.lastFile.isEmpty());
        label(R.id.last_file).setText(getString(R.string.file, model.lastFile));

        Chronometer ch = findViewById(R.id.remaining);
        show(R.id.timer, live && model.expiresAtMs > 0);
        if (!live || model.expiresAtMs <= 0) {
            ch.stop();
            countdown = 0;
        } else if (countdown != model.expiresAtMs) {
            countdown = model.expiresAtMs;
            ch.setBase(SystemClock.elapsedRealtime() + Math.max(0, countdown - System.currentTimeMillis()));
            ch.setOnChronometerTickListener(clock -> {
                if (clock.getBase() <= SystemClock.elapsedRealtime()) {
                    clock.stop();
                    clock.setText(android.text.format.DateUtils.formatElapsedTime(0));
                }
            });
            ch.start();
        }
    }
}
