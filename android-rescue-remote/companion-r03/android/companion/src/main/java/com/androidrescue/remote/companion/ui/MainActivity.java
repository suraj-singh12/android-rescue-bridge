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
import com.androidrescue.remote.companion.session.PersonalStore;
import com.androidrescue.remote.companion.session.PersistentStore;
import org.json.JSONObject;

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
    private boolean devices, pairing;
    private PersonalStore store;
    private OngoingPanel ongoing;
    private String request = "";
    private static final int CONFIRM_DEVICE = 3;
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
        store = new PersonalStore(this);
        if (!store.exists() && !getContentResolver().getPersistedUriPermissions().isEmpty()) {
            new com.androidrescue.remote.companion.session.ManageStore(this).clear();
            store.remove();
        }
        ongoing = new OngoingPanel(this, store, this::render);
        ongoing.onOpen();
        url = findViewById(R.id.relay_url);
        if (savedInstanceState != null && PROCESS.equals(savedInstanceState.getString("process"))) {
            devices = BuildConfig.DEBUG && savedInstanceState.getBoolean("devices");
            pairing = BuildConfig.DEBUG && savedInstanceState.getBoolean("pairing");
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
            if (pairing || devices || model.personal || model.enrolling) {
                pairing = false;
                devices = true;
                folderNames.clear();
                folderUris.clear();
                registerBack();
            }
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
        findViewById(R.id.devices).setOnClickListener(v -> {
            devices = true;
            registerBack();
            showError(null);
            render();
        });
        findViewById(R.id.device_back).setOnClickListener(v -> leaveDevices());
        findViewById(R.id.device_action).setOnClickListener(v -> {
            if (store.exists() && mailboxPairing()) ongoing.checkNow();
            else if (store.exists()) onStartClicked();
            else {
                devices = false;
                pairing = true;
                folderNames.clear();
                folderUris.clear();
                render();
            }
        });
        findViewById(R.id.use_messages).setOnClickListener(v -> {
            address = "";
            showError(null);
            render();
        });
        if (settings || devices || pairing) registerBack();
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
        out.putBoolean("devices", devices);
        out.putBoolean("pairing", pairing);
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
        if (requestCode == ManageActivity.PICK) {
            if (resultCode == RESULT_OK && data != null && data.getData() != null) ongoing.onManageFolder(data.getData());
            return;
        }
        if (requestCode == OngoingPanel.CONFIRM_ONGOING) {
            ongoing.onCredential(resultCode == RESULT_OK);
            return;
        }
        if (requestCode == CONFIRM_DEVICE) {
            if (resultCode == RESULT_OK && (pairing || devices) && !model.isLive()) startSharing();
            return;
        }
        if (requestCode != REQ_TREE || resultCode != RESULT_OK || data == null || data.getData() == null) return;
        Uri tree = data.getData();
        // Only the service can retain read access, after explicit personal pairing.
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
        if (!devices && folderNames.isEmpty()) {
            showError(getString(R.string.err_no_folders));
            return;
        }
        request = "";
        if (!devices && !pairing && address.isEmpty()) {
            ClipData clip = getSystemService(ClipboardManager.class).getPrimaryClip();
            CharSequence text = clip != null && clip.getItemCount() > 0 ? clip.getItemAt(0).getText() : null;
            if (text == null || text.length() > 16384 || !text.toString().trim().matches("ARRQ-[A-Za-z0-9_-]+")) {
                showError(getString(R.string.bad_request));
                return;
            }
            request = text.toString().trim();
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
        authorizeStart();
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
            authorizeStart();
        } else {
            showNotificationsRequired();
        }
    }

    @SuppressWarnings("deprecation")
    private void authorizeStart() {
        if (model.isLive()) return;
        if (devices || pairing) {
            Intent verify = getSystemService(android.app.KeyguardManager.class)
                    .createConfirmDeviceCredentialIntent(getString(R.string.devices), getString(R.string.credential));
            if (verify == null) { showError(getString(R.string.credential)); return; }
            startActivityForResult(verify, CONFIRM_DEVICE);
        } else if (!request.isEmpty() || !address.isEmpty()) startSharing();
        else showError(getString(R.string.bad_request));
    }

    private void startSharing() {
        SessionConfig cfg;
        try {
            if (devices) {
                PersonalStore.Record r = store.read();
                folderNames = r.names;
                folderUris = r.trees;
                address = r.address;
            }
            cfg = new SessionConfig.Builder()
                    .scopes(folderNames)
                    .ttlMinutes(devices ? 30 : ttlMinutes())
                    .relayUrl(address)
                    .allowLoopbackWs(BuildConfig.DEBUG)
                    .build();
        } catch (IllegalArgumentException e) {
            showError(e.getMessage());
            return;
        } catch (Exception e) {
            showError(getString(R.string.device_error));
            return;
        }
        showError(null);
        try {
            JSONObject options = new JSONObject(cfg.toJson());
            if (pairing || devices) {
                options.put("owner_mode", devices ? "trusted" : "pair");
                // R0.7: without a local listener, pair through the encrypted mailbox.
                if (pairing && address.isEmpty()) options.put("mailbox", new org.json.JSONArray().put(OngoingPanel.DEFAULT_SERVER));
                if (devices && ((android.widget.CheckBox) findViewById(R.id.unmetered)).isChecked()) {
                    if (getSystemService(android.net.ConnectivityManager.class).isActiveNetworkMetered()) {
                        showError(getString(R.string.restricted));
                        return;
                    }
                    options.put("unmetered", true);
                }
            }
            else if (!request.isEmpty()) options.put("direct_request", request);
            request = "";
            CompanionSessionService.start(this, options.toString(), folderNames, new ArrayList<>(folderUris), cfg.ttlSeconds);
        } catch (Exception unavailable) {
            showError(getString(R.string.err_start));
        }
    }

    // ---- invite ------------------------------------------------------------------

    private boolean canShare() {
        SessionStatus status = SessionStatus.from(model);
        return status == SessionStatus.WAITING || status == SessionStatus.REPLY;
    }

    private void copyInvite() {
        if (model.invite.isEmpty() || !canShare()) return;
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
        if (model.invite.isEmpty() || !canShare()) return;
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
            backCallback = () -> { if (settings) closeSettings(false); else leaveDevices(); };
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT, backCallback);
        }
    }

    @SuppressWarnings("deprecation")
    // API 31–32 fallback only. API 33+ gestures use registerBack() above.
    @android.annotation.SuppressLint("GestureBackNavigation")
    @Override public void onBackPressed() {
        if (settings) closeSettings(false);
        else if (devices || pairing) leaveDevices();
        else super.onBackPressed();
    }

    private void leaveDevices() {
        if (pairing || store.exists()) { folderNames.clear(); folderUris.clear(); }
        devices = pairing = false;
        closeSettings(false);
    }

    private void confirmRemoval() {
        android.app.AlertDialog dialog = new android.app.AlertDialog.Builder(this)
                .setTitle(R.string.remove_question).setMessage(R.string.remove_explain)
                .setNegativeButton(android.R.string.cancel, null)
                .setPositiveButton(R.string.device_remove, (d, which) -> {
                    if (model.isLive()) CompanionSessionService.stop(this);
                    ongoing.turnOff("computer removed", "removed");
                    new PersistentStore(this).clearAll();
                    new com.androidrescue.remote.companion.session.SyncStore(this).clearAll();
                    boolean ok = store.remove();
                    folderNames.clear();
                    folderUris.clear();
                    render();
                    if (ok) Toast.makeText(this, R.string.removed, Toast.LENGTH_SHORT).show();
                    else showError(getString(R.string.remove_failed));
                }).show();
        dialog.getButton(android.app.AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
    }

    private void renderDevices() {
        boolean saved = store.exists();
        show(R.id.remove_device, saved);
        show(R.id.unmetered, saved);
        show(R.id.history, saved);
        show(R.id.history_info, saved);
        label(R.id.device_action).setText(saved ? R.string.device_start : R.string.device_add);
        label(R.id.device_action).setEnabled(true);
        label(R.id.device_title).setText(R.string.device_intro);
        label(R.id.device_text).setText(R.string.device_detail);
        if (!saved) {
            ongoing.render(null);
            return;
        }
        label(R.id.history_info).setText(store.last() <= 0 ? getString(R.string.history_none) : getString(R.string.history_detail,
                java.text.DateFormat.getDateTimeInstance().format(new java.util.Date(store.last())), store.connections()));
        label(R.id.device_control).setText(R.string.device_control);
        label(R.id.device_limits).setText(R.string.device_limits);
        PersonalStore.Record r = null;
        try {
            r = store.readAvailable();
            label(R.id.device_title).setText(getString(R.string.device_key, r.fingerprint));
            label(R.id.device_text).setText(String.join("\n", getString(R.string.device_off), "", String.join("\n", r.names)));
            if (r.available.size() != r.names.size() && !r.mailbox()) label(R.id.device_action).setEnabled(false);
        } catch (Exception e) {
            label(R.id.device_text).setText(R.string.device_error);
            label(R.id.device_action).setEnabled(false);
        }
        if (r != null && r.mailbox()) {
            // R0.7 pairing: ongoing recovery replaces 30-minute local windows.
            show(R.id.unmetered, false);
            label(R.id.device_control).setText(R.string.mailbox_control);
            label(R.id.device_limits).setText(R.string.mailbox_limits);
            boolean on = new PersistentStore(this).enabled();
            show(R.id.device_action, on);
            label(R.id.device_action).setText(R.string.check_now);
        }
        ongoing.render(r);
    }

    private boolean mailboxPairing() {
        try { return store.readAvailable().mailbox(); } catch (Exception e) { return false; }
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
        if (pairing || devices) registerBack();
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
        boolean manage = devices && !settings && !live && !summary;
        boolean setup = !manage && !settings && !live && !summary;
        if (manage && findViewById(R.id.devices_panel) == null) {
            ((android.view.ViewStub) findViewById(R.id.devices_stub)).inflate();
            findViewById(R.id.remove_device).setOnClickListener(v -> confirmRemoval());
        }
        if (findViewById(R.id.devices_panel) != null) show(R.id.devices_panel, manage);
        show(R.id.device_action, manage);
        show(R.id.device_back, manage || (pairing && setup && folderNames.isEmpty()));
        show(R.id.devices, BuildConfig.DEBUG && !pairing && folderNames.isEmpty());
        if (manage) renderDevices();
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
            label(R.id.intro).setText(pairing ? R.string.device_choose : R.string.intro);
            label(R.id.guidance).setText(pairing ? (address.isEmpty() ? getString(R.string.pair_review) + "\n\n" + getString(R.string.pair_mailbox)
                    : getString(R.string.pair_review)) : getString(R.string.guidance));
            label(R.id.review_detail).setText(pairing ? R.string.pair_review : R.string.review_detail);
            label(R.id.connection).setText(address.isEmpty() ? R.string.connection : R.string.configured);
            show(R.id.use_messages, !pairing && !address.isEmpty());
            show(R.id.paste_help, !pairing && address.isEmpty());
            label(R.id.start).setText(pairing ? R.string.pair_start
                    : address.isEmpty() ? R.string.paste : R.string.start);
        }
        if (live || summary) renderSession(live);
        String next = manage ? "devices" : settings ? "settings" : setup ? (empty ? "welcome" : "review")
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
        show(R.id.busy, status == SessionStatus.STARTING || status == SessionStatus.PREPARING);
        show(R.id.compare, model.pending != null);
        show(R.id.invite_actions, canShare() && !model.invite.isEmpty());
        label(R.id.share).setText(model.direct ? R.string.share_reply : R.string.share);
        label(R.id.copy).setText(model.direct ? R.string.copy_reply : R.string.copy);
        if (model.enrolling && status == SessionStatus.WAITING) {
            if (model.invite.length() == 9) {
                label(R.id.detail).setText(getString(R.string.pair_short, model.invite));
                show(R.id.invite_actions, false);
            } else {
                label(R.id.detail).setText(model.invite.isEmpty() ? R.string.pair_connecting : R.string.pair_invite);
            }
        }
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
