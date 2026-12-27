package com.androidrescue.remote.companion.session;

import android.app.job.JobInfo;
import android.app.job.JobScheduler;
import android.content.ComponentName;
import android.content.Context;

import com.androidrescue.remote.companion.BuildConfig;

/**
 * Schedules the R0.7 check-in with JobScheduler. The periodic job is
 * persisted, so Android restores it after a reboot and runs it once the
 * owner has unlocked the phone (Companion is not direct-boot aware).
 * There is no boot receiver. Force-stop cancels the jobs until the owner
 * opens Companion again, which reschedules them.
 */
public final class PersistentScheduler {
    public static final int JOB_PERIODIC = 7001;
    public static final int JOB_SOON = 7002;
    /** Allowed delay inside each period, so Android can batch work. */
    static final long FLEX_MS = 5 * 60 * 1000;

    private PersistentScheduler() {}

    private static JobScheduler js(Context ctx) { return ctx.getSystemService(JobScheduler.class); }

    private static ComponentName service(Context ctx) { return new ComponentName(ctx, CheckInJobService.class); }

    /** Ensures the periodic check-in exists. Returns true if it had to be (re)created. */
    public static boolean ensure(Context ctx) {
        if (!BuildConfig.DEBUG) return false;
        JobScheduler s = js(ctx);
        if (s == null) return false;
        if (s.getPendingJob(JOB_PERIODIC) != null) return false;
        JobInfo job = new JobInfo.Builder(JOB_PERIODIC, service(ctx))
                .setPeriodic(PersistentStore.INTERVAL_MS, FLEX_MS)
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setPersisted(true)
                .build();
        return s.schedule(job) == JobScheduler.RESULT_SUCCESS;
    }

    /** A one-off check-in as soon as a network is available (continuation). */
    public static void soon(Context ctx) {
        if (!BuildConfig.DEBUG) return;
        JobScheduler s = js(ctx);
        if (s == null) return;
        s.schedule(new JobInfo.Builder(JOB_SOON, service(ctx))
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setMinimumLatency(1000)
                .build());
    }

    public static void cancel(Context ctx) {
        JobScheduler s = js(ctx);
        if (s == null) return;
        s.cancel(JOB_PERIODIC);
        s.cancel(JOB_SOON);
    }

    public static boolean scheduled(Context ctx) {
        JobScheduler s = js(ctx);
        return s != null && s.getPendingJob(JOB_PERIODIC) != null;
    }
}
