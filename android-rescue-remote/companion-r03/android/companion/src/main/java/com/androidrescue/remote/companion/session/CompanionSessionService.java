package com.androidrescue.remote.companion.session;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.Uri;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.SystemClock;
import android.util.Log;

import com.androidrescue.remote.companion.core.Core;
import com.androidrescue.remote.companion.core.CoreListener;
import com.androidrescue.remote.companion.core.CoreSession;
import com.androidrescue.remote.companion.saf.SafFileSource;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.json.JSONObject;
import com.androidrescue.remote.companion.BuildConfig;

/**
 * Foreground service (type dataSync) that owns the one owner-started sharing
 * session. Not exported, START_NOT_STICKY, never auto-started: it only runs
 * after the owner taps "Start sharing" and ends on Stop, expiry, revoke,
 * denial, error, task removal or the Android 15 dataSync time limit.
 */
public class CompanionSessionService extends Service implements SessionModel.Controller {
    private static final String TAG = "CompanionSession";
    private static final String PKG = "com.androidrescue.remote.companion.";
    public static final String ACTION_START = PKG + "START";
    public static final String ACTION_STOP = PKG + "STOP";
    public static final String ACTION_REPOST = PKG + "REPOST";
    public static final String EXTRA_CONFIG_JSON = "config_json";
    public static final String EXTRA_SCOPE_NAMES = "scope_names";
    public static final String EXTRA_SCOPE_URIS = "scope_uris";
    public static final String EXTRA_TTL_SECONDS = "ttl_seconds";

    static final long NETWORK_DEBOUNCE_MS = 300;
    static final long PROGRESS_NOTIFY_INTERVAL_MS = 1000;
    /** Grace after the expected expiry before the app ends the session itself. */
    static final long EXPIRY_WATCHDOG_GRACE_MS = 5000;

    private final Handler main = new Handler(Looper.getMainLooper());
    private final SessionModel model = SessionModel.get();
    private CoreSession session;
    private boolean unmetered;
    private JSONObject pendingWindow;
    private List<Uri> pendingTrees;
    private String pendingPin, pendingAddress;
    private int generation;
    private boolean ended = true;
    private ConnectivityManager.NetworkCallback networkCallback;
    private long lastProgressNotify;

    private final Runnable networkChanged = () -> {
        if (session != null && !ended) session.networkChanged();
    };
    private final Runnable expiryWatchdog = () -> finish("expired", "app timer");
    private final Runnable progressNotify = this::updateNotification;

    /** Starts the service for a new session (call from a visible activity). */
    public static void start(Context ctx, String configJson, List<String> scopeNames, ArrayList<Uri> uris, int ttlSeconds) {
        Intent i = new Intent(ctx, CompanionSessionService.class)
                .setAction(ACTION_START)
                .putExtra(EXTRA_CONFIG_JSON, configJson)
                .putStringArrayListExtra(EXTRA_SCOPE_NAMES, new ArrayList<>(scopeNames))
                .putParcelableArrayListExtra(EXTRA_SCOPE_URIS, uris)
                .putExtra(EXTRA_TTL_SECONDS, ttlSeconds);
        ctx.startForegroundService(i);
    }

    public static void stop(Context ctx) {
        ctx.startService(new Intent(ctx, CompanionSessionService.class).setAction(ACTION_STOP));
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent == null ? null : intent.getAction();
        if (ACTION_START.equals(action)) {
            if (session != null && !ended) {
                updateNotification(); // already sharing; just keep it visible
            } else {
                startSession(intent);
            }
        } else if (ACTION_STOP.equals(action)) {
            if (session != null && !ended) {
                finish("revoked", "stopped by owner");
            } else {
                stopSelf();
            }
        } else if (ACTION_REPOST.equals(action)) {
            if (session != null && !ended) updateNotification();
        } else if (session == null || ended) {
            stopSelf();
        }
        return START_NOT_STICKY;
    }

    private void startSession(Intent intent) {
        ArrayList<String> names = intent.getStringArrayListExtra(EXTRA_SCOPE_NAMES);
        ArrayList<Uri> uris = urisExtra(intent);
        String config = intent.getStringExtra(EXTRA_CONFIG_JSON);
        int ttl = intent.getIntExtra(EXTRA_TTL_SECONDS, 0);
        if (names == null) names = new ArrayList<>();

        ended = false;
        generation++;
        model.resetForStart(names);
        model.controller = this;
        Notifications.ensureChannels(this);
        try {
            startForeground(Notifications.ID_SESSION, Notifications.buildSession(this, model),
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
        } catch (RuntimeException e) {
            // ForegroundServiceStartNotAllowedException / SecurityException: never run hidden.
            Log.w(TAG, "startForeground failed", e);
            finish("error", "could not show the sharing notification");
            return;
        }
        if (config == null || uris == null || uris.size() != names.size() || names.isEmpty()) {
            finish("error", "invalid start request");
            return;
        }
        Map<String, Uri> trees = new LinkedHashMap<>();
        for (int i = 0; i < names.size(); i++) trees.put(names.get(i), uris.get(i));

        try {
            JSONObject options = new JSONObject(config);
            String mode = options.optString("owner_mode");
            options.remove("personal_window");
            model.direct = options.has("direct_request");
            model.enrolling = "pair".equals(mode);
            model.personal = "trusted".equals(mode);
            unmetered = model.personal && options.optBoolean("unmetered");
            if (unmetered && getSystemService(ConnectivityManager.class).isActiveNetworkMetered()) {
                finish("metered", "");
                return;
            }
            if (model.enrolling || model.personal) {
                if (!BuildConfig.DEBUG || model.direct || !getSystemService(NotificationManager.class).areNotificationsEnabled()
                        || getSystemService(NotificationManager.class).getNotificationChannel(Notifications.CHANNEL_SESSION)
                            .getImportance() == NotificationManager.IMPORTANCE_NONE) throw new SecurityException();
                PersonalStore store = new PersonalStore(this);
                if (model.enrolling) {
                    if (store.exists()) throw new SecurityException();
                    pendingTrees = uris;
                    org.json.JSONArray mailbox = options.optJSONArray("mailbox");
                    pendingAddress = mailbox != null && mailbox.length() == 1
                            ? "mbox:" + mailbox.getString(0) : options.getString("relay_url");
                    pendingWindow = PersonalStore.create();
                    options.put("personal_window", pendingWindow);
                } else {
                    PersonalStore.Record r = store.read();
                    if (!names.equals(r.names) || !uris.equals(r.trees)
                            || !r.address.equals(options.getString("relay_url"))) throw new SecurityException();
                    options.put("personal_window", r.window);
                }
                config = options.toString();
            }
            model.coreVersion = Core.get().version();
            session = Core.get().newSession(config, new SafFileSource(getContentResolver(), trees),
                    new ListenerImpl(generation));
            model.invite = session.invite();
            session.start();
        } catch (Exception e) {
            Log.w(TAG, "core start failed");
            finish("error", "Unable to start");
            return;
        }
        long expires = session.expiresAtUnixMs();
        if (expires <= 0 && ttl > 0) expires = System.currentTimeMillis() + ttl * 1000L;
        model.expiresAtMs = expires;
        model.phase = SessionModel.Phase.ACTIVE;
        if (expires > 0) {
            main.postDelayed(expiryWatchdog,
                    Math.max(0, expires - System.currentTimeMillis()) + EXPIRY_WATCHDOG_GRACE_MS);
        }
        registerNetworkCallback();
        updateNotification();
        model.changed();
    }

    @SuppressWarnings("deprecation")
    private static ArrayList<Uri> urisExtra(Intent intent) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            return intent.getParcelableArrayListExtra(EXTRA_SCOPE_URIS, Uri.class);
        }
        return intent.getParcelableArrayListExtra(EXTRA_SCOPE_URIS);
    }

    /** Listener for one session generation; posts everything to the main thread. */
    private final class ListenerImpl implements CoreListener {
        private final int gen;

        ListenerImpl(int gen) {
            this.gen = gen;
        }

        @Override
        public void onApprovalRequest(long requestId, String desktopName, String desktopKey, String sas) {
            ApprovalRequest r = new ApprovalRequest(requestId, desktopName, desktopKey, sas);
            main.post(() -> {
                if (gen == generation) handleApproval(r);
            });
        }

        @Override
        public void onEvent(String json) {
            main.post(() -> {
                if (gen == generation) handleEvent(json);
            });
        }
    }

    void handleApproval(ApprovalRequest r) {
        if (ended || session == null) return;
        ApprovalRequest old = model.pending;
        if (old != null && old.id != r.id) {
            // Only one request is ever shown; an older unanswered one is denied.
            session.deny(old.id);
            model.addLog("Earlier request denied (a newer one arrived)");
        }
        model.pending = r;
        model.addLog("Request from " + r.desktopName);
        NotificationManager nm = getSystemService(NotificationManager.class);
        nm.notify(Notifications.ID_APPROVAL, Notifications.buildApproval(this, r));
        model.changed();
    }

    void handleEvent(String json) {
        if (ended) return;
        if (model.direct) {
            try {
                JSONObject o = new JSONObject(json);
                if ("direct_reply".equals(o.optString("type"))) {
                    model.invite = o.getString("reply");
                    model.changed();
                    return;
                }
                if ("direct_closed".equals(o.optString("type"))) {
                    finish("interrupted", "");
                    return;
                }
            } catch (org.json.JSONException ignored) { return; }
        }
        CoreEvent ev = CoreEvent.parse(json);
        if (ev == null) return;
        switch (ev.type) {
            case "state":
                if ("ended".equals(ev.state)) {
                    finish(ev.reason.isEmpty() ? "error" : ev.reason, "");
                    return;
                }
                if ("connected".equals(ev.state)) {
                    model.invite = "";
                    if (model.enrolling || model.personal) {
                        PersonalStore store = new PersonalStore(this);
                        if (model.enrolling) {
                            try {
                                store.save(pendingWindow, pendingPin, pendingAddress, model.scopes, pendingTrees);
                            } catch (Exception e) {
                                finish("error", "Pairing could not be saved");
                                return;
                            }
                            pendingWindow = null;
                            model.enrolling = false;
                            model.personal = true;
                        }
                        store.connected();
                        model.approvedName = getString(com.androidrescue.remote.companion.R.string.trusted);
                    }
                }
                model.coreState = ev.state;
                if (!ev.file.isEmpty()) model.lastFile = ev.file;
                model.path = ev.path;
                // Only "connected" means the shown request was answered (approved).
                // "waiting"/"transferring" also come from unrelated connections
                // (an abandoned parallel dial, a closed lane) and must not remove
                // a prompt the owner is still reading. Denial and timeout end the
                // session ("ended") or send approval_closed.
                if (model.pending != null && "connected".equals(ev.state)) clearPending();
                updateNotification();
                break;
            case "pair_code_used":
                model.invite = "";
                break;
            case "approval_closed": // core timed the request out (contract since R0.4)
                if (model.pending != null && (ev.requestId < 0 || ev.requestId == model.pending.id)) clearPending();
                break;
            case "progress":
                if (ev.bytesServed >= 0) model.bytesServed = ev.bytesServed;
                if (!ev.file.isEmpty()) model.lastFile = ev.file;
                throttledNotify();
                break;
            case "log":
                if (!ev.msg.isEmpty()) model.addLog(ev.msg);
                break;
            default:
                return;
        }
        model.changed();
    }

    private void clearPending() {
        model.pending = null;
        getSystemService(NotificationManager.class).cancel(Notifications.ID_APPROVAL);
    }

    // ---- SessionModel.Controller -------------------------------------------

    @Override
    public void answer(long requestId, boolean allow) {
        if (ended || session == null) return;
        ApprovalRequest p = model.pending;
        if (p == null || p.id != requestId) return;
        clearPending();
        if (allow) {
            if (model.enrolling) pendingPin = p.desktopKey;
            session.approve(requestId);
            model.approvedName = p.desktopName;
            model.addLog("Allowed " + p.desktopName);
        } else {
            session.deny(requestId);
            model.addLog("Denied " + p.desktopName);
        }
        model.changed();
    }

    @Override
    public void stopSharing() {
        if (!ended) finish("revoked", "stopped by owner");
    }

    // ---- lifecycle -----------------------------------------------------------

    /** Android 15+: dataSync foreground time limit reached. */
    @Override
    public void onTimeout(int startId, int fgsType) {
        finish("expired", "Android time limit for background transfers");
    }

    @Override
    public void onTaskRemoved(Intent rootIntent) {
        // Owner swiped the app away: do not keep sharing in the background.
        finish("revoked", "app closed");
    }

    @Override
    public void onDestroy() {
        finish("revoked", "service destroyed");
        super.onDestroy();
    }

    /** Ends the session (idempotent), removes notifications and stops the service. */
    void finish(String reason, String detail) {
        if (ended) return;
        ended = true;
        generation++;
        main.removeCallbacks(expiryWatchdog);
        main.removeCallbacks(networkChanged);
        main.removeCallbacks(progressNotify);
        unregisterNetworkCallback();
        if (session != null) {
            try {
                session.stop();
            } catch (RuntimeException e) {
                Log.w(TAG, "stop failed", e);
            }
        }
        pendingWindow = null;
        pendingTrees = null;
        pendingPin = null;
        session = null;
        NotificationManager nm = getSystemService(NotificationManager.class);
        nm.cancel(Notifications.ID_APPROVAL);
        model.pending = null;
        model.controller = null;
        model.invite = "";
        model.phase = SessionModel.Phase.ENDED;
        model.endedReason = reason;
        model.endedDetail = detail == null ? "" : detail;
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
        model.changed();
    }

    private void updateNotification() {
        if (ended) return;
        lastProgressNotify = SystemClock.elapsedRealtime();
        Notification n = Notifications.buildSession(this, model);
        getSystemService(NotificationManager.class).notify(Notifications.ID_SESSION, n);
    }

    private void throttledNotify() {
        long since = SystemClock.elapsedRealtime() - lastProgressNotify;
        main.removeCallbacks(progressNotify);
        if (since >= PROGRESS_NOTIFY_INTERVAL_MS) updateNotification();
        else main.postDelayed(progressNotify, PROGRESS_NOTIFY_INTERVAL_MS - since);
    }

    // ---- network ---------------------------------------------------------------

    private void scheduleNetworkChanged() {
        main.removeCallbacks(networkChanged);
        main.postDelayed(networkChanged, NETWORK_DEBOUNCE_MS);
    }

    private void registerNetworkCallback() {
        ConnectivityManager cm = getSystemService(ConnectivityManager.class);
        if (cm == null) return;
        networkCallback = new ConnectivityManager.NetworkCallback() {
            private boolean sawInitial;
            private Boolean lastValidated;
            private void showNetworkLoss(boolean lost) {
                if (ended || networkCallback != this || model.networkLost == lost) return;
                model.networkLost = lost;
                updateNotification();
                model.changed();
            }

            @Override
            public void onAvailable(Network network) {
                showNetworkLoss(false);
                // The first callback just reports the current default network.
                if (!sawInitial) {
                    sawInitial = true;
                    return;
                }
                lastValidated = null;
                scheduleNetworkChanged();
            }

            @Override
            public void onLost(Network network) {
                showNetworkLoss(true);
                sawInitial = true;
                lastValidated = null;
                scheduleNetworkChanged();
            }

            @Override
            public void onCapabilitiesChanged(Network network, NetworkCapabilities caps) {
                if (networkCallback != this || ended) return;
                if (unmetered && !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)) {
                    finish("metered", "");
                    return;
                }
                boolean v = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED);
                if (lastValidated != null && lastValidated != v) scheduleNetworkChanged();
                lastValidated = v;
            }
        };
        try {
            cm.registerDefaultNetworkCallback(networkCallback, main);
        } catch (RuntimeException e) {
            Log.w(TAG, "registerDefaultNetworkCallback failed", e);
            networkCallback = null;
        }
    }

    private void unregisterNetworkCallback() {
        if (networkCallback == null) return;
        ConnectivityManager cm = getSystemService(ConnectivityManager.class);
        try {
            if (cm != null) cm.unregisterNetworkCallback(networkCallback);
        } catch (RuntimeException ignored) {
            // already unregistered
        }
        networkCallback = null;
    }
}
