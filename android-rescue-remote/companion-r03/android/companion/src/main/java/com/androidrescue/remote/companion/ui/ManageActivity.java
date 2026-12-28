package com.androidrescue.remote.companion.ui;

import android.app.Activity;
import android.app.NotificationManager;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.provider.DocumentsContract;
import android.widget.RadioGroup;
import android.widget.TextView;

import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.session.ManageStore;
import com.androidrescue.remote.companion.session.Notifications;
import com.androidrescue.remote.companion.session.PersistentServer;
import com.androidrescue.remote.companion.session.PersistentService;
import com.androidrescue.remote.companion.session.PersistentStore;
import com.androidrescue.remote.companion.session.PersonalStore;
import com.androidrescue.remote.companion.session.StorageAccess;

import java.util.ArrayList;
import java.util.List;

/**
 * R0.10: the owner decides whether the trusted computer may change files.
 * Shows the computer, the folders opened for changes and a duration; Allow
 * starts a visible file-management window with Stop; Decline tells the
 * computer. Nothing changes without this screen. Taps through overlays
 * are refused (filterTouchesWhenObscured).
 */
public class ManageActivity extends Activity {
    public static final String EXTRA_JOB = "job";
    static final int PICK = 41;

    private String job;
    private ManageStore store;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_manage);
        ReadingColumn.install(this);
        if (getResources().getConfiguration().screenHeightDp < 600) findViewById(R.id.manage_art).setVisibility(android.view.View.GONE);
        store = new ManageStore(this);
        findViewById(R.id.manage_allow).setOnClickListener(v -> allow());
        findViewById(R.id.manage_decline).setOnClickListener(v -> decline());
        findViewById(R.id.manage_choose).setOnClickListener(v -> startActivityForResult(pickIntent(), PICK));
        ((android.widget.RadioGroup) findViewById(R.id.manage_where)).setOnCheckedChangeListener((g, id) -> bind(getIntent()));
        ((android.widget.CheckBox) findViewById(R.id.manage_changes)).setOnCheckedChangeListener((b, on) -> bind(getIntent()));
        bind(getIntent());
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        bind(intent);
    }

    /** The system picker asking for read and write access to one folder. */
    static Intent pickIntent() {
        return new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                        | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION | Intent.FLAG_GRANT_PREFIX_URI_PERMISSION);
    }

    private void bind(Intent intent) {
        job = intent.getStringExtra(EXTRA_JOB);
        if (job == null || job.isEmpty() || !job.equals(store.requestJob())) {
            finish(); // stale or unknown request
            return;
        }
        String who = getString(R.string.manage_who_default);
        try { who = getString(R.string.manage_who, new PersonalStore(this).readAvailable().fingerprint); } catch (Exception ignored) { /* no pairing */ }
        ((TextView) findViewById(R.id.manage_who)).setText(who);
        // R0.11: all shared storage is offered only after the owner chose it
        // in My Devices and while Android grants All files access.
        StorageAccess sa = new StorageAccess(this);
        findViewById(R.id.manage_where_group).setVisibility(StorageAccess.supported() && StorageAccess.ALL.equals(sa.mode())
                ? android.view.View.VISIBLE : android.view.View.GONE);
        findViewById(R.id.manage_where_all).setEnabled(sa.available());
        ((TextView) findViewById(R.id.manage_where_all)).setText(sa.available() ? R.string.manage_where_all : R.string.manage_where_all_off);
        if (!sa.available()) ((android.widget.RadioButton) findViewById(R.id.manage_where_folders)).setChecked(true);
        boolean all = all();
        int allVis = all ? android.view.View.VISIBLE : android.view.View.GONE, folderVis = all ? android.view.View.GONE : android.view.View.VISIBLE;
        findViewById(R.id.manage_changes).setVisibility(allVis);
        findViewById(R.id.manage_all_summary).setVisibility(allVis);
        findViewById(R.id.manage_folders_label).setVisibility(folderVis);
        boolean changes = !all || ((android.widget.CheckBox) findViewById(R.id.manage_changes)).isChecked();
        ((TextView) findViewById(R.id.manage_title)).setText(!all ? R.string.manage_title : changes ? R.string.manage_title_change_all : R.string.manage_title_view_all);
        ((TextView) findViewById(R.id.manage_detail)).setText(!all ? R.string.manage_detail : changes ? R.string.manage_detail_change_all : R.string.manage_detail_view_all);
        ((TextView) findViewById(R.id.manage_allow)).setText(changes ? R.string.manage_allow : R.string.manage_allow_view);
        List<String> names = new ArrayList<>();
        if (all) {
            for (StorageAccess.Root r : sa.roots()) names.add(r.name);
        } else {
            for (ManageStore.Folder f : store.folders()) names.add(f.name);
        }
        boolean none = names.isEmpty();
        ((TextView) findViewById(R.id.manage_folders)).setText(String.join("\n", names));
        findViewById(R.id.manage_folders).setVisibility(none ? android.view.View.GONE : android.view.View.VISIBLE);
        findViewById(R.id.manage_none).setVisibility(none ? android.view.View.VISIBLE : android.view.View.GONE);
        findViewById(R.id.manage_allow).setVisibility(none ? android.view.View.GONE : android.view.View.VISIBLE);
        findViewById(R.id.manage_choose).setVisibility(none ? android.view.View.VISIBLE : android.view.View.GONE);
    }

    boolean all() {
        return ((android.widget.RadioGroup) findViewById(R.id.manage_where)).getCheckedRadioButtonId() == R.id.manage_where_all
                && new StorageAccess(this).available();
    }

    int minutes() {
        int id = ((RadioGroup) findViewById(R.id.manage_minutes)).getCheckedRadioButtonId();
        return id == R.id.manage_15 ? 15 : id == R.id.manage_60 ? 60 : 30;
    }

    private void allow() {
        if (PersistentServer.current() != null) PersistentServer.stopCurrent("replaced");
        long until = System.currentTimeMillis() + minutes() * 60_000L;
        store.clearRequest();
        getSystemService(NotificationManager.class).cancel(Notifications.ID_MANAGE_REQUEST);
        boolean all = all(), changes = !all || ((android.widget.CheckBox) findViewById(R.id.manage_changes)).isChecked();
        if (!PersistentService.startManage(this, job, until, all, changes)) new PersistentStore(this).log("serve_refused", "foreground");
        finish();
    }

    private void decline() {
        store.clearRequest();
        getSystemService(NotificationManager.class).cancel(Notifications.ID_MANAGE_REQUEST);
        PersistentStore ps = new PersistentStore(this);
        ps.log("manage_declined", "");
        String j = job;
        try {
            String enrolment = ps.enrolmentJson(new PersonalStore(this).readAvailable(), ps.consent());
            new Thread(() -> {
                Core.get().declineRequest(enrolment, j);
                ps.setState(Core.get().recordServed(ps.stateJson(), j, "denied"));
            }, "arr-decline").start();
        } catch (Exception ignored) { /* the request expires on the computer */ }
        finish();
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode != PICK || resultCode != RESULT_OK || data == null || data.getData() == null) return;
        addFolder(this, store, data.getData());
        bind(getIntent());
    }

    /** Keeps a picked folder for changes; returns false if Android gave no write grant. */
    static boolean addFolder(Activity a, ManageStore store, Uri tree) {
        String name = "Folder";
        try {
            String id = DocumentsContract.getTreeDocumentId(tree);
            int colon = id.lastIndexOf(':');
            String tail = colon >= 0 ? id.substring(colon + 1) : id;
            int slash = tail.lastIndexOf('/');
            name = slash >= 0 ? tail.substring(slash + 1) : tail;
            if (name.isEmpty()) name = a.getString(R.string.manage_root_name);
        } catch (RuntimeException ignored) { /* keep the default */ }
        try {
            store.add(tree, name);
            return true;
        } catch (SecurityException e) {
            return false;
        }
    }
}
