package com.androidrescue.remote.companion.ui;

import android.app.Activity;
import android.content.Intent;
import android.os.Bundle;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.TextView;

import com.androidrescue.remote.companion.R;
import com.androidrescue.remote.companion.session.ApprovalRequest;
import com.androidrescue.remote.companion.session.SessionModel;

/**
 * Two-step approval of a helper's computer: the owner compares the code the
 * helper reads aloud, ticks the confirmation, and only then can Allow.
 * Deny is always available. Closes itself when the request is no longer
 * pending (answered, timed out, or the session ended).
 */
public class ApprovalActivity extends Activity implements SessionModel.Observer {
    public static final String EXTRA_REQUEST_ID = "request_id";

    private final SessionModel model = SessionModel.get();
    private ApprovalRequest shown;
    private CheckBox confirm;
    private Button allow;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_approval);
        ReadingColumn.install(this);
        if (getResources().getConfiguration().screenHeightDp < 600) {
            findViewById(R.id.approval_art).setVisibility(android.view.View.GONE);
        }
        confirm = findViewById(R.id.confirm);
        allow = findViewById(R.id.allow);
        Button deny = findViewById(R.id.deny);
        confirm.setOnCheckedChangeListener((v, checked) -> allow.setEnabled(checked));
        allow.setOnClickListener(v -> answer(true));
        deny.setOnClickListener(v -> answer(false));
        bind();
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        bind();
    }

    @Override
    protected void onStart() {
        super.onStart();
        model.addObserver(this);
        onSessionChanged(model);
    }

    @Override
    protected void onStop() {
        model.removeObserver(this);
        super.onStop();
    }

    private void bind() {
        ApprovalRequest r = model.pending;
        if (r == null) {
            finish();
            return;
        }
        if (shown == null || shown.id != r.id) {
            // New request: the confirmation must be given again.
            confirm.setChecked(false);
            allow.setEnabled(false);
        }
        shown = r;
        ((TextView) findViewById(R.id.desktop_name)).setText(r.desktopName);
        String key = r.desktopKey;
        if (model.enrolling) {
            key = key.substring(0, Math.min(12, key.length())).toUpperCase(java.util.Locale.ROOT);
            ((TextView) findViewById(R.id.approval_title)).setText(R.string.trust_title);
            ((TextView) findViewById(R.id.approval_instructions)).setText(R.string.trust_detail);
            confirm.setText(R.string.trust_confirm);
            allow.setText(R.string.trust);
        }
        ((TextView) findViewById(R.id.desktop_key)).setText(key);
        ((TextView) findViewById(R.id.sas)).setText(r.sas);
        findViewById(R.id.sas).setContentDescription(r.sas.replace(" ", "").replaceAll("([0-9])", "$1 "));
        findViewById(R.id.desktop_key).setContentDescription(getString(R.string.key, key));
        ((TextView) findViewById(R.id.scopes)).setText(String.join("\n", model.scopes));
    }

    private void answer(boolean allowIt) {
        if (shown == null) return;
        if (allowIt && !confirm.isChecked()) return; // defence in depth
        SessionModel.Controller c = model.controller;
        if (c != null) c.answer(shown.id, allowIt);
        finish();
    }

    @Override
    public void onSessionChanged(SessionModel m) {
        if (isFinishing()) return;
        if (m.pending == null) {
            finish();
        } else if (shown == null || m.pending.id != shown.id) {
            bind();
        }
    }
}
