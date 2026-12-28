package cc.bgb.tsuxray;

/**
 * Homepage control poll cadence, pure and unit-testable.
 * Steady state polls every 5s (3847: outline panel tick,
 * 1s constant polling wasted power at idle); while real
 * traffic is flowing poll every 1s so speed/download
 * numbers stay realtime. While the homepage dl numbers
 * have not appeared yet (all three --, including when the
 * stats carry no dl fields at all) poll every 700ms so the
 * first numbers show within the first second instead of
 * waiting out a steady tick, but only on the home tab in the
 * foreground with a tunnel session active, and only for a
 * bounded fast window per episode (connect / reset / return
 * to home or foreground) so a session that never produces dl
 * numbers cannot fast-poll forever.
 */
final class HomePollPolicy {
    private HomePollPolicy() {}

    static final long FAST_MS = 700;
    static final long TRAFFIC_MS = 1000;
    static final long STEADY_MS = 5000;
    static final long FAST_MAX_MS = 15000;

    /** dl numbers are shown once any of the three is finite;
     *  all NaN renders --/--/-- and counts as not shown. */
    static boolean dlShown(double down, double recovered, double residual) {
        return Double.isFinite(down) || Double.isFinite(recovered)
                || Double.isFinite(residual);
    }

    static boolean fast(boolean home, boolean resumed,
            boolean tunnelActive, boolean dlShown,
            long episodeStartAt, long now) {
        return home && resumed && tunnelActive && !dlShown
                && episodeStartAt > 0 && now >= episodeStartAt
                && now - episodeStartAt < FAST_MAX_MS;
    }

    /** 3855 speed warmup: one scheduled re-poll at the fast
     *  cadence, never an immediate post loop. Returns the delay
     *  before the warmup poll, or -1 when the fast episode cap
     *  is spent (steady tick takes over). lastWarmupAt is when
     *  the previous warmup ran (0 = none this episode: first
     *  warmup waits one fast interval so the speed difference
     *  has a real dt, instead of a near-zero-dt spike). */
    static long warmupDelayMs(long episodeStartAt, long now,
            long lastWarmupAt) {
        if (episodeStartAt <= 0 || now < episodeStartAt
                || now - episodeStartAt >= FAST_MAX_MS) return -1;
        if (lastWarmupAt <= 0) return FAST_MS;
        long wait = lastWarmupAt + FAST_MS - now;
        return wait > 0 ? wait : 0;
    }

    /** A speed difference needs a minimum dt window: below
     *  250ms a byte burst reads as a spike, not a rate. The
     *  caller keeps the old baseline so dt accumulates. */
    static final long SPEED_MIN_DT_MS = 250;
    static boolean speedDtOk(long dtMs) {
        return dtMs >= SPEED_MIN_DT_MS && dtMs <= 15000;
    }

    static long intervalMs(boolean home, boolean resumed,
            boolean tunnelActive, boolean dlShown,
            long episodeStartAt, long now) {
        return intervalMs(home, resumed, tunnelActive, dlShown,
                episodeStartAt, now, false);
    }

    static long intervalMs(boolean home, boolean resumed,
            boolean tunnelActive, boolean dlShown,
            long episodeStartAt, long now, boolean trafficActive) {
        if (fast(home, resumed, tunnelActive, dlShown,
                episodeStartAt, now)) return FAST_MS;
        if (home && resumed && tunnelActive && trafficActive)
            return TRAFFIC_MS;
        return STEADY_MS;
    }
}
