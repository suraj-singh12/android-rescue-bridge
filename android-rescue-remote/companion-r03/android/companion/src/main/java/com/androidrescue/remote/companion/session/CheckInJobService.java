package com.androidrescue.remote.companion.session;

import android.app.job.JobParameters;
import android.app.job.JobService;

/**
 * R0.7 periodic check-in. Declared only in the debug manifest. It polls the
 * sealed mailbox briefly and returns. When the trusted computer asked for
 * recovery it starts the visible PersistentService; if Android refuses a
 * foreground start from the background, it hosts the same visible serving
 * session itself for as long as JobScheduler allows, then asks for a
 * continuation.
 */
public class CheckInJobService extends JobService {
    private volatile Thread worker;
    private volatile PersistentServer hosted;

    @Override
    public boolean onStartJob(JobParameters params) {
        Thread t = new Thread(() -> {
            PersistentController.Outcome o = PersistentController.checkIn(getApplicationContext());
            if (o.hostInJob) {
                PersistentServer s = PersistentServer.create(getApplicationContext(), o.job, o.kind, o.scopes, "job", o.fallback,
                        () -> jobFinished(params, false));
                if (s != null) {
                    hosted = s;
                    s.start(n -> Notifications.notifyPersistent(getApplicationContext(), n));
                    return; // jobFinished when the session ends
                }
            }
            jobFinished(params, false);
        }, "arr-checkin");
        worker = t;
        t.start();
        return true;
    }

    @Override
    public boolean onStopJob(JobParameters params) {
        PersistentServer s = hosted;
        if (s != null) {
            // Android ended the work (quota, constraints or time limit).
            s.stop("system");
            PersistentScheduler.soon(getApplicationContext());
        }
        Thread t = worker;
        if (t != null) t.interrupt();
        return false;
    }
}
