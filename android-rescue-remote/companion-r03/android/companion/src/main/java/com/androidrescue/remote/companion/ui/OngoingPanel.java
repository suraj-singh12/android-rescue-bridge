package com.androidrescue.remote.companion.ui;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.KeyguardManager;
import android.content.Intent;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;
import android.text.format.DateUtils;
import android.text.format.Formatter;
import android.view.View;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.TextView;

import com.androidrescue.remote.companion.BuildConfig;
import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.session.ManageStore;
import com.androidrescue.remote.companion.session.StorageAccess;
import com.androidrescue.remote.companion.session.PersistentController;
import com.androidrescue.remote.companion.session.PersistentScheduler;
import com.androidrescue.remote.companion.session.PersistentServer;
import com.androidrescue.remote.companion.session.PersistentStore;
import com.androidrescue.remote.companion.session.PersonalStore;
import com.androidrescue.remote.companion.session.Notifications;
import com.androidrescue.remote.companion.session.PersistentService;
import com.androidrescue.remote.companion.session.SyncStore;
import com.androidrescue.remote.companion.session.UnifiedPush;

import java.util.ArrayList;
import java.util.List;
import org.json.JSONObject;

/**
 * My Devices · Ongoing recovery (R0.7, debug builds only). Explicit consent
 * after a screen-lock check, visible status, restrictions with guidance,
 * pause, turn off, scheduled copies and an activity history.
 */
final class OngoingPanel {
    static final int CONFIRM_ONGOING = 4;
    static final int CONSENT_DAYS = 90;
    /** Default rendezvous for R0.6 local pairings that the owner upgrades. */
    static final String DEFAULT_SERVER = "https://ntfy.sh";

    private final Activity a;
    private final PersonalStore store;
    private final PersistentStore ps;
    private final Runnable refresh;
    private final Handler main = new Handler(Looper.getMainLooper());
    private boolean binding;
    /** Visible only for tests and screenshots: the last shown stop code. */
    String shownCode = "";

    OngoingPanel(Activity a, PersonalStore store, Runnable refresh) {
        this.a = a;
        this.store = store;
        this.ps = new PersistentStore(a);
        this.refresh = refresh;
    }

    /** Called when the app opens: restores checks after a force stop. */
    void onOpen() {
        if (!BuildConfig.DEBUG || !ps.enabled()) return;
        if (PersistentScheduler.ensure(a)) ps.log("restored", "");
    }

    void bind() {
        if (binding || a.findViewById(R.id.ongoing) == null) return;
        binding = true;
        a.findViewById(R.id.ongoing_enable).setOnClickListener(v -> askCredential());
        a.findViewById(R.id.ongoing_pause).setOnClickListener(v -> {
            if (ps.paused()) ps.resume();
            else ps.pause(System.currentTimeMillis() + PersistentStore.DAY);
            refresh.run();
        });
        a.findViewById(R.id.ongoing_stop).setOnClickListener(v -> {
            PersistentServer.stopCurrent("stopped");
            main.postDelayed(refresh, 300);
        });
        a.findViewById(R.id.ongoing_off).setOnClickListener(v -> confirmOff());
        StorageAccess sa = new StorageAccess(a);
        a.findViewById(R.id.storage_folders).setOnClickListener(v -> { sa.chooseFolders(); refresh.run(); });
        a.findViewById(R.id.storage_all).setOnClickListener(v -> {
            if (StorageAccess.ALL.equals(sa.mode()) && sa.granted()) return;
            AlertDialog d = new AlertDialog.Builder(a).setTitle(R.string.storage_consent_title).setMessage(R.string.storage_consent_text)
                    .setNegativeButton(android.R.string.cancel, (x, w) -> refresh.run())
                    .setOnCancelListener(x -> refresh.run())
                    .setPositiveButton(R.string.storage_consent_ok, (x, w) -> {
                        sa.chooseAll();
                        openStorageSettings(sa);
                        refresh.run();
                    }).show();
            d.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
        });
        a.findViewById(R.id.storage_settings).setOnClickListener(v -> openStorageSettings(sa));
        a.findViewById(R.id.manage_add).setOnClickListener(v -> a.startActivityForResult(ManageActivity.pickIntent(), ManageActivity.PICK));
        a.findViewById(R.id.manage_remove).setOnClickListener(v -> new android.app.AlertDialog.Builder(a)
                .setTitle(R.string.manage_remove_title).setMessage(R.string.manage_remove_detail)
                .setPositiveButton(R.string.manage_remove, (x, w) -> {
                    PersistentServer s = PersistentServer.current();
                    if (s != null && s.manage()) PersistentServer.stopCurrent("stopped");
                    ManageStore m = new ManageStore(a);
                    for (ManageStore.Folder f : m.folders()) m.remove(f.name);
                    refresh.run();
                })
                .setNegativeButton(android.R.string.cancel, null).show());
        a.findViewById(R.id.battery_settings).setOnClickListener(v -> a.startActivity(
                new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + a.getPackageName()))));
        View.OnClickListener backup = v -> {
            CheckBox allow = a.findViewById(R.id.backup_allow);
            try {
                ps.setBackup(allow.isChecked(), ((CheckBox) a.findViewById(R.id.backup_wifi)).isChecked(),
                        ((CheckBox) a.findViewById(R.id.backup_charging)).isChecked());
            } catch (Exception e) {
                allow.setChecked(false);
            }
            refresh.run();
        };
        for (int id : new int[]{R.id.backup_allow, R.id.backup_wifi, R.id.backup_charging}) a.findViewById(id).setOnClickListener(backup);
        a.findViewById(R.id.fallback_allow).setOnClickListener(v -> {
            try { ps.setFallback(((CheckBox) v).isChecked()); } catch (Exception e) { ((CheckBox) v).setChecked(false); }
            refresh.run();
        });
        bindSync();
        a.findViewById(R.id.wake_allow).setOnClickListener(v -> {
            if (((CheckBox) v).isChecked()) {
                List<String> d = UnifiedPush.distributors(a);
                if (d.isEmpty() || !UnifiedPush.register(a, d.get(0))) ((CheckBox) v).setChecked(false);
            } else {
                UnifiedPush.unregister(a, "turned off by owner");
            }
            refresh.run();
        });
    }

    /** Primary device action for an R0.7 mailbox pairing. */
    boolean mailboxPairing(PersonalStore.Record r) { return r != null && r.mailbox(); }

    /** Runs one check-in in the background, then refreshes. */
    void checkNow() {
        new Thread(() -> {
            PersistentController.checkIn(a.getApplicationContext());
            main.post(refresh);
        }, "arr-check-now").start();
    }

    @SuppressWarnings("deprecation")
    private void askCredential() {
        KeyguardManager km = a.getSystemService(KeyguardManager.class);
        Intent verify = km == null ? null : km.createConfirmDeviceCredentialIntent(a.getString(R.string.ongoing_title), a.getString(R.string.credential));
        if (verify == null) {
            label(R.id.ongoing_detail).setText(R.string.credential);
            return;
        }
        a.startActivityForResult(verify, CONFIRM_ONGOING);
    }

    void onCredential(boolean ok) {
        if (ok) showConsent();
    }

    private void showConsent() {
        PersonalStore.Record r;
        try { r = store.read(); } catch (Exception e) {
            label(R.id.ongoing_detail).setText(R.string.device_error);
            return;
        }
        List<String> servers = r.mailbox() ? r.servers() : List.of(DEFAULT_SERVER);
        String host = Uri.parse(servers.get(0)).getHost();
        AlertDialog d = new AlertDialog.Builder(a)
                .setTitle(R.string.consent_title)
                .setMessage(a.getString(R.string.consent_text, r.fingerprint, String.join("\n", r.names),
                        a.getResources().getQuantityString(R.plurals.days, CONSENT_DAYS, CONSENT_DAYS), host))
                .setNegativeButton(android.R.string.cancel, null)
                .setPositiveButton(R.string.consent_allow, (x, w) -> enable(servers))
                .show();
        d.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
    }

    void enable(List<String> servers) {
        String code;
        try {
            code = Core.get().newStopCode();
            PersistentStore.Consent c = new PersistentStore.Consent();
            c.servers.addAll(servers);
            c.stop = new JSONObject(Core.get().stopKeysJson(code));
            c.since = System.currentTimeMillis() / 1000;
            c.until = System.currentTimeMillis() + CONSENT_DAYS * PersistentStore.DAY;
            ps.enable(c);
        } catch (Exception e) {
            android.util.Log.w("OngoingPanel", "consent not saved", e);
            ps.disable("could not save consent");
            label(R.id.ongoing_detail).setText(R.string.device_error);
            return;
        }
        PersistentScheduler.ensure(a);
        shownCode = code;
        AlertDialog d = new AlertDialog.Builder(a)
                .setTitle(R.string.stop_code_title)
                .setMessage(a.getString(R.string.stop_code_text, code))
                .setCancelable(false)
                .setPositiveButton(R.string.stop_code_done, null)
                .show();
        d.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
        checkNow();
        refresh.run();
    }

    private void confirmOff() {
        AlertDialog d = new AlertDialog.Builder(a)
                .setTitle(R.string.turn_off_question).setMessage(R.string.turn_off_explain)
                .setNegativeButton(android.R.string.cancel, null)
                .setPositiveButton(R.string.turn_off, (x, w) -> turnOff("turned off by owner", "off"))
                .show();
        d.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
    }

    /** Ends ongoing recovery locally, then tells the Mac (best effort). */
    void turnOff(String why, String notice) {
        String enrolment = null;
        try { enrolment = ps.enrolmentJson(store.readAvailable(), ps.consent()); } catch (Exception ignored) { /* nothing to notify */ }
        PersistentServer.stopCurrent("revoked");
        new ManageStore(a).clear();
        new SyncStore(a).turnOff();
        UnifiedPush.unregister(a, why);
        ps.disable(why);
        PersistentScheduler.cancel(a);
        if (enrolment != null) {
            String e = enrolment;
            new Thread(() -> Core.get().notifyRemoved(e, notice), "arr-notify").start();
        }
        refresh.run();
    }

    void render(PersonalStore.Record r) {
        bind();
        boolean on = ps.enabled();
        show(R.id.ongoing, BuildConfig.DEBUG && r != null);
        if (r == null) return;
        PersistentServer serving = PersistentServer.current();
        show(R.id.ongoing_enable, !on);
        show(R.id.ongoing_pause, on && serving == null);
        show(R.id.ongoing_off, on);
        show(R.id.ongoing_stop, serving != null);
        label(R.id.ongoing_stop).setText(serving != null && serving.manage() ? R.string.manage_stop
                : serving != null && serving.sync() ? R.string.sync_stop : R.string.stop_now);
        show(R.id.backup_group, on);
        show(R.id.sync_group, on);
        if (on) renderSync(r, serving);
        show(R.id.faster_group, on);
        show(R.id.manage_group, on);
        renderStorage(on);
        label(R.id.ongoing_pause).setText(ps.paused() ? R.string.resume : R.string.pause_day);
        TextView status = label(R.id.ongoing_status), detail = label(R.id.ongoing_detail);
        if (!on) {
            status.setText(R.string.ongoing_off);
            detail.setText(r.mailbox() ? a.getString(R.string.ongoing_explain)
                    : a.getString(R.string.ongoing_explain) + "\n\n" + a.getString(R.string.ongoing_r06));
        } else if (serving != null && serving.broad()) {
            status.setText(a.getString(serving.changeUntil() > 0 ? R.string.ongoing_broad_change : R.string.ongoing_broad_view,
                    DateUtils.formatDateTime(a, serving.viewUntil(), DateUtils.FORMAT_SHOW_TIME)));
            detail.setText(a.getResources().getQuantityString(R.plurals.notif_changes, serving.changes(), serving.changes()));
        } else if (serving != null && serving.manage()) {
            status.setText(a.getString(R.string.ongoing_manage,
                    DateUtils.formatDateTime(a, serving.changeUntil(), DateUtils.FORMAT_SHOW_TIME)));
            detail.setText(a.getResources().getQuantityString(R.plurals.notif_changes, serving.changes(), serving.changes()));
        } else if (serving != null && serving.sync()) {
            status.setText(R.string.notif_sync_title);
            detail.setText(Notifications.syncText(a, serving));
        } else if (serving != null) {
            status.setText(R.string.ongoing_serving);
            detail.setText(a.getString(R.string.sent, Formatter.formatShortFileSize(a, serving.bytes())));
        } else if (ps.paused()) {
            status.setText(a.getString(R.string.ongoing_paused, when(ps.pausedUntil())));
            detail.setText("");
        } else {
            long last = ps.lastContact();
            status.setText(last > 0 ? a.getString(R.string.ongoing_on, ago(last)) : a.getString(R.string.ongoing_waiting));
            List<String> lines = new ArrayList<>();
            if (PersistentController.conditions(a, null).charging) lines.add(a.getString(R.string.ongoing_fast));
            if (!ps.lastProblem().isEmpty()) lines.add(a.getString(R.string.ongoing_problem, problem(ps.lastProblem())));
            long base = Math.max(ps.lastCheckIn(), last);
            if (base > 0) lines.add(a.getString(R.string.ongoing_next, when(base + PersistentStore.INTERVAL_MS)));
            try { lines.add(a.getString(R.string.ongoing_until, when(ps.consent().until))); } catch (Exception ignored) { /* no consent */ }
            detail.setText(String.join("\n", lines));
        }
        PersistentController.Conditions c = on ? PersistentController.conditions(a, safe(r)) : null;
        List<String> attention = new ArrayList<>();
        if (c != null) for (String k : c.restrictions) attention.add(a.getString(restriction(k)));
        show(R.id.attention_title, !attention.isEmpty());
        show(R.id.attention, !attention.isEmpty());
        label(R.id.attention).setText(String.join("\n\n", attention));
        show(R.id.battery_settings, c != null && c.restrictions.contains("battery"));
        if (on) {
            try {
                PersistentStore.Consent k = ps.consent();
                ((CheckBox) a.findViewById(R.id.backup_allow)).setChecked(k.backup);
                ((CheckBox) a.findViewById(R.id.backup_wifi)).setChecked(k.wifiOnly);
                ((CheckBox) a.findViewById(R.id.backup_charging)).setChecked(k.chargingOnly);
                a.findViewById(R.id.backup_wifi).setEnabled(k.backup);
                a.findViewById(R.id.backup_charging).setEnabled(k.backup);
                ((CheckBox) a.findViewById(R.id.fallback_allow)).setChecked(k.fallback);
            } catch (Exception ignored) { /* consent unreadable: shown as error elsewhere */ }
            label(R.id.backup_saved).setText(saved(ps.savedCopy()));
            List<String> mf = new ArrayList<>();
            for (ManageStore.Folder f : new ManageStore(a).folders()) mf.add(f.name);
            label(R.id.manage_folder_list).setText(mf.isEmpty() ? a.getString(R.string.manage_folders_none)
                    : a.getString(R.string.manage_folders_some, String.join(", ", mf)));
            show(R.id.manage_remove, !mf.isEmpty());
        }
        renderWake();
        label(R.id.activity).setText(history());
    }

    /** R0.9: what the Mac keeps, from its last "done" notice. Never file names. */
    String saved(PersistentStore.SavedCopy sc) {
        if (sc == null) return a.getString(R.string.backup_saved_none);
        List<String> lines = new ArrayList<>();
        lines.add(a.getResources().getQuantityString(R.plurals.backup_saved, sc.files, ago(sc.at), sc.files, Formatter.formatShortFileSize(a, sc.bytes)));
        if (!sc.complete) lines.add(a.getString(R.string.backup_saved_partial));
        if (sc.versions) lines.add(a.getString(R.string.backup_saved_versions));
        if (sc.offMac) lines.add(a.getString(R.string.backup_saved_offmac));
        return String.join("\n", lines);
    }

    /** R0.10: a folder picked for changes (from MainActivity's picker result). */
    void onManageFolder(android.net.Uri tree) {
        if (!ManageActivity.addFolder(a, new ManageStore(a), tree)) {
            android.widget.Toast.makeText(a, R.string.manage_no_write, android.widget.Toast.LENGTH_LONG).show();
        }
        refresh.run();
    }

    private void renderWake() {
        CheckBox box = a.findViewById(R.id.wake_allow);
        TextView status = label(R.id.wake_status);
        List<String> ds = UnifiedPush.distributors(a);
        boolean registered = !ps.wakeToken().isEmpty();
        box.setChecked(registered);
        box.setEnabled(registered || !ds.isEmpty());
        if (registered) {
            String name = appName(ps.wakeDistributor());
            status.setText(ps.wakeEndpoint().isEmpty() ? a.getString(R.string.wake_pending, name) : a.getString(R.string.wake_on, name));
        } else {
            status.setText(ds.isEmpty() ? a.getString(R.string.wake_none) : "");
        }
        show(R.id.wake_status, status.getText().length() > 0);
    }

    private String appName(String pkg) {
        try {
            return a.getPackageManager().getApplicationLabel(a.getPackageManager().getApplicationInfo(pkg, 0)).toString();
        } catch (Exception e) {
            return pkg;
        }
    }

    private PersonalStore.Record safe(PersonalStore.Record r) {
        try { return store.readAvailable(); } catch (Exception e) { return r; }
    }

    private String history() {
        List<PersistentStore.Entry> h = ps.history();
        if (h.isEmpty()) return a.getString(R.string.activity_empty);
        List<String> lines = new ArrayList<>();
        for (int i = 0; i < Math.min(8, h.size()); i++) {
            PersistentStore.Entry e = h.get(i);
            lines.add(ago(e.time) + " · " + describe(e));
        }
        return String.join("\n", lines);
    }

    String describe(PersistentStore.Entry e) {
        switch (e.kind) {
            case "enabled": return a.getString(R.string.h_enabled);
            case "disabled": return a.getString(R.string.h_disabled, e.detail);
            case "request": return a.getString(R.string.h_request, "backup".equals(e.detail) ? "keep a copy" : "recover files");
            case "serving": return a.getString(R.string.h_serving);
            case "connected": return a.getString(R.string.h_connected, e.detail);
            case "ended": {
                String[] p = e.detail.split(",", 2);
                long b = p.length > 1 ? parse(p[1]) : 0;
                return a.getString(R.string.h_ended, cause(p[0]), Formatter.formatShortFileSize(a, b));
            }
            case "paused": return a.getString(R.string.h_paused);
            case "resumed": return a.getString(R.string.h_resumed);
            case "check_failed": return a.getString(R.string.h_check_failed, problem(e.detail));
            case "check_ok": return a.getString(R.string.h_check_ok);
            case "serve_refused": return a.getString(R.string.h_refused, e.detail);
            case "foreground_refused": return a.getString(R.string.h_foreground);
            case "backup": return a.getString(R.string.h_backup, e.detail);
            case "restored": return a.getString(R.string.h_restored);
            case "woken": return a.getString(R.string.h_woken);
            case "wake": return a.getString(R.string.h_wake, e.detail);
            case "fallback": return a.getString(R.string.h_fallback, e.detail);
            case "manage_request": return a.getString(R.string.h_manage_request);
            case "storage_all": return a.getString(R.string.h_storage_all);
            case "storage_folders": return a.getString(R.string.h_storage_folders);
            case "storage_withdrawn": return a.getString(R.string.h_storage_withdrawn);
            case "manage_approved": {
                if (e.detail.startsWith("all,")) {
                    String[] q = e.detail.split(",");
                    return a.getString("change".equals(q[1]) ? R.string.h_broad_change : R.string.h_broad_view, q.length > 2 ? q[2] : "?");
                }
                String[] p = e.detail.split(",", 2);
                return a.getString(R.string.h_manage_approved, p.length > 1 ? p[1] : "?");
            }
            case "manage_declined": return a.getString(R.string.h_manage_declined);
            case "manage_folder": return a.getString("added".equals(e.detail) ? R.string.h_manage_added : R.string.h_manage_removed);
            case "changed": return a.getString(R.string.h_changed, e.detail);
            case "sync_on": return a.getString(R.string.h_sync_on);
            case "sync_off": return a.getString(R.string.h_sync_off);
            case "sync_folders": return a.getString(R.string.h_sync_folders, e.detail);
            case "sync_request": return a.getString(R.string.h_sync_request);
            case "sync_ended": {
                String[] p = e.detail.split(",", 2);
                long b = p.length > 1 ? parse(p[1]) : 0;
                return a.getString(R.string.h_sync_ended, syncCause(p[0]), Formatter.formatShortFileSize(a, b));
            }
            default: return e.kind;
        }
    }

    private String cause(String c) {
        switch (c) {
            case "window": return a.getString(R.string.cause_window);
            case "done": return a.getString(R.string.cause_done);
            case "stopped": return a.getString(R.string.cause_stopped);
            case "idle": return a.getString(R.string.cause_idle);
            case "system": return a.getString(R.string.cause_system);
            case "conditions": return a.getString(R.string.cause_conditions);
            case "revoked": return a.getString(R.string.cause_revoked);
            default: return a.getString(R.string.cause_error);
        }
    }

    private String syncCause(String c) {
        if ("done".equals(c)) return a.getString(R.string.cause_sync_done);
        if ("permission".equals(c)) return a.getString(R.string.cause_permission);
        return cause(c);
    }

    // ---- R0.12 synchronisation ----

    private void bindSync() {
        SyncStore ss = new SyncStore(a);
        CheckBox allow = a.findViewById(R.id.sync_allow);
        allow.setOnClickListener(v -> {
            if (!allow.isChecked()) {
                ss.setEnabled(false);
                PersistentServer cur = PersistentServer.current();
                if (cur != null && cur.sync()) PersistentServer.stopCurrent("stopped");
                checkNow(); // tells the Mac to stop receiving
                refresh.run();
                return;
            }
            allow.setChecked(false);
            if (!ss.ready()) { refresh.run(); return; }
            if (ss.folders().isEmpty()) chooseSyncFolders(true);
            else confirmSync();
        });
        a.findViewById(R.id.sync_choose).setOnClickListener(v -> chooseSyncFolders(false));
        View.OnClickListener cond = v -> {
            ss.setConditions(((CheckBox) a.findViewById(R.id.sync_wifi)).isChecked(), ((CheckBox) a.findViewById(R.id.sync_charging)).isChecked());
            refresh.run();
        };
        a.findViewById(R.id.sync_wifi).setOnClickListener(cond);
        a.findViewById(R.id.sync_charging).setOnClickListener(cond);
        a.findViewById(R.id.sync_now).setOnClickListener(v -> {
            PersistentService.startSync(a);
            main.postDelayed(refresh, 500);
        });
    }

    /** Only folders already chosen for recovery and on internal shared storage. */
    void chooseSyncFolders(boolean thenConfirm) {
        PersonalStore.Record r;
        try { r = store.readAvailable(); } catch (Exception e) { return; }
        SyncStore ss = new SyncStore(a);
        List<String> labels = new ArrayList<>(), paths = new ArrayList<>();
        for (int i = 0; i < r.available.size(); i++) {
            String p = SyncStore.pathOf(r.availableTrees.get(i));
            if (p != null && !paths.contains(p)) { labels.add(r.available.get(i)); paths.add(p); }
        }
        if (labels.isEmpty()) {
            new AlertDialog.Builder(a).setTitle(R.string.sync_choose_title).setMessage(R.string.sync_choose_none)
                    .setPositiveButton(android.R.string.ok, null).show();
            return;
        }
        boolean[] checked = new boolean[labels.size()];
        List<String> current = new ArrayList<>();
        for (SyncStore.Folder f : ss.folders()) current.add(f.path);
        for (int i = 0; i < paths.size(); i++) checked[i] = current.contains(paths.get(i)) || (current.isEmpty() && thenConfirm);
        AlertDialog d = new AlertDialog.Builder(a).setTitle(R.string.sync_choose_title)
                .setMultiChoiceItems(labels.toArray(new String[0]), checked, (x, i, c) -> checked[i] = c)
                .setNegativeButton(android.R.string.cancel, null)
                .setPositiveButton(android.R.string.ok, (x, w) -> {
                    List<String> l = new ArrayList<>(), p = new ArrayList<>();
                    for (int i = 0; i < checked.length && l.size() < SyncStore.MAX_FOLDERS; i++) {
                        if (checked[i]) { l.add(labels.get(i)); p.add(paths.get(i)); }
                    }
                    try { ss.setFolders(l, p); } catch (Exception e) { return; }
                    if (thenConfirm && !l.isEmpty()) confirmSync();
                    else if (ss.enabled()) checkNow(); // the Mac follows the new choice
                    refresh.run();
                }).show();
        d.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
    }

    private void confirmSync() {
        SyncStore ss = new SyncStore(a);
        List<String> names = new ArrayList<>();
        for (SyncStore.Folder f : ss.folders()) names.add(f.label);
        String mac;
        try { mac = store.read().fingerprint; } catch (Exception e) { mac = "your Mac"; }
        AlertDialog d = new AlertDialog.Builder(a).setTitle(R.string.sync_consent_title)
                .setMessage(a.getString(R.string.sync_consent_text, String.join(", ", names), a.getString(R.string.sync_your_mac, mac)))
                .setNegativeButton(android.R.string.cancel, null)
                .setPositiveButton(R.string.sync_consent_ok, (x, w) -> {
                    ss.setEnabled(true);
                    checkNow(); // sends the offer; the Mac sets itself up
                    refresh.run();
                }).show();
        d.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
    }

    private void renderSync(PersonalStore.Record r, PersistentServer serving) {
        SyncStore ss = new SyncStore(a);
        boolean supported = SyncStore.supported(), ready = ss.ready(), on = ss.enabled();
        CheckBox allow = a.findViewById(R.id.sync_allow);
        allow.setChecked(on);
        allow.setEnabled(supported && (ready || on));
        show(R.id.sync_choose, supported);
        show(R.id.sync_wifi, supported && on);
        show(R.id.sync_charging, supported && on);
        ((CheckBox) a.findViewById(R.id.sync_wifi)).setChecked(ss.wifiOnly());
        ((CheckBox) a.findViewById(R.id.sync_charging)).setChecked(ss.chargingOnly());
        List<String> names = new ArrayList<>();
        for (SyncStore.Folder f : ss.folders()) names.add(f.label);
        TextView list = label(R.id.sync_folder_list);
        list.setText(names.isEmpty() ? a.getString(R.string.sync_folders_none) : a.getString(R.string.sync_folders_some, String.join(", ", names)));
        show(R.id.sync_folder_list, supported);
        boolean linked = false;
        try { linked = new JSONObject(ps.stateJson()).optJSONObject("sync_mac") != null; } catch (Exception ignored) { /* no state */ }
        boolean running = serving != null && serving.sync();
        String st;
        if (!supported) st = a.getString(R.string.sync_unsupported);
        else if (running) st = a.getString(R.string.sync_status_running);
        else if (!ready) st = a.getString(R.string.sync_needs_access);
        else if (!on) st = a.getString(R.string.sync_status_off);
        else if (!linked) st = a.getString(R.string.sync_status_waiting);
        else if (ss.lastDone() > 0 && ss.lastDone() >= ss.lastEnd()) st = a.getString(R.string.sync_status_on,
                System.currentTimeMillis() - ss.lastDone() < 60_000 ? a.getString(R.string.just_now) : ago(ss.lastDone()));
        else if (ss.lastEnd() > 0) st = a.getString(R.string.sync_status_last, syncCause(ss.lastCause()));
        else st = a.getString(R.string.sync_status_never);
        label(R.id.sync_status).setText(st);
        show(R.id.sync_now, supported && on && ready && linked && !running && serving == null);
    }

    private static long parse(String s) { try { return Long.parseLong(s); } catch (NumberFormatException e) { return 0; } }

    private static String problem(String code) {
        switch (code) {
            case "mailbox": return "mailbox unreachable";
            case "mailbox_rate_limited": return "mailbox busy, will retry";
            case "mailbox_post": return "could not report status";
            case "record": return "saved pairing unreadable";
            default: return code;
        }
    }

    private static int restriction(String k) {
        switch (k) {
            case "notifications": return R.string.r_notifications;
            case "folders": return R.string.r_folders;
            case "battery": return R.string.r_battery;
            case "background": return R.string.r_background;
            case "data_saver": return R.string.r_data_saver;
            case "battery_saver": return R.string.r_battery_saver;
            default: return R.string.r_low_battery;
        }
    }

    private String ago(long t) {
        return DateUtils.getRelativeTimeSpanString(t, System.currentTimeMillis(), DateUtils.MINUTE_IN_MILLIS).toString();
    }

    private void openStorageSettings(StorageAccess sa) {
        try {
            a.startActivity(sa.settingsIntent());
        } catch (android.content.ActivityNotFoundException e) {
            a.startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + a.getPackageName())));
        }
    }

    /** R0.11: the owner's storage choice and whether Android still grants it. */
    private void renderStorage(boolean on) {
        show(R.id.storage_group, on && StorageAccess.supported());
        if (!on || !StorageAccess.supported()) return;
        StorageAccess sa = new StorageAccess(a);
        sa.checkWithdrawn();
        boolean withdrawn = sa.withdrawn();
        boolean all = StorageAccess.ALL.equals(sa.mode());
        ((android.widget.RadioButton) a.findViewById(all ? R.id.storage_all : R.id.storage_folders)).setChecked(true);
        TextView status = label(R.id.storage_status);
        if (!all) status.setText(R.string.storage_status_folders);
        else if (sa.available()) status.setText(R.string.storage_status_all);
        else status.setText(withdrawn ? R.string.storage_status_withdrawn : R.string.storage_status_needs);
        show(R.id.storage_settings, all && !sa.granted());
        label(R.id.storage_access_detail).setText(sa.available() ? R.string.storage_access_detail_all : R.string.storage_access_detail);
    }

    private String when(long t) {
        return DateUtils.formatDateTime(a, t, DateUtils.FORMAT_SHOW_TIME | DateUtils.FORMAT_SHOW_DATE | DateUtils.FORMAT_ABBREV_MONTH);
    }

    private TextView label(int id) { return a.findViewById(id); }

    private void show(int id, boolean v) { a.findViewById(id).setVisibility(v ? View.VISIBLE : View.GONE); }
}
