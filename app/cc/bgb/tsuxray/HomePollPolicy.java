package cc.bgb.tsuxray;

/**
 * Homepage control poll cadence, pure and unit-testable.
 * Cadence follows the heartbeat resource mode
 * (0 省电 default / 1 均衡 / 2 快速): steady
 * 10s/5s/2s, traffic 5s/1s/1s. 省电 must not poll
 * every 1s just because traffic is flowing. While the official homepage stats
 * have not appeared yet (no loss_pct / recovered /
 * delivered fields at all) poll every 700ms so the
 * first numbers show within the first second instead of
 * waiting out a steady tick, but only on the home tab in the
 * foreground with a tunnel session active, and only for a
 * bounded fast window per episode (connect / reset / return
 * to home or foreground) so a session that never produces stats cannot fast-poll forever.
 */
final class HomePollPolicy {
    private HomePollPolicy() {}

    static final long FAST_MS = 700;
    static final long FAST_MAX_MS = 15000;
    // Heartbeat modes: 0 省电, 1 均衡, 2 快速.
    static int clampMode(int mode) {
        return Math.min(2, Math.max(0, mode));
    }
    static long steadyMs(int mode) {
        return new long[]{10000, 5000, 2000}[clampMode(mode)];
    }
    static long trafficMs(int mode) {
        return new long[]{5000, 1000, 1000}[clampMode(mode)];
    }
    /** Display cache stays fresh across one steady
     *  interval plus slack, so 省电 10s polling does
     *  not flicker to -- between polls. */
    static long cacheFreshMs(int mode) {
        return steadyMs(mode) + 5000;
    }

    /** Official stats are shown once loss_pct is present
     *  or both repaired counts are present. */
    static boolean statsShown(boolean hasLossPct,
            boolean hasRecovered, boolean hasDelivered) {
        return hasLossPct || (hasRecovered && hasDelivered);
    }

    static boolean fast(boolean home, boolean resumed,
            boolean tunnelActive, boolean statsShown,
            long episodeStartAt, long now) {
        return home && resumed && tunnelActive && !statsShown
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
            boolean tunnelActive, boolean statsShown,
            long episodeStartAt, long now) {
        return intervalMs(home, resumed, tunnelActive, statsShown,
                episodeStartAt, now, false, 1);
    }

    static long intervalMs(boolean home, boolean resumed,
            boolean tunnelActive, boolean statsShown,
            long episodeStartAt, long now, boolean trafficActive) {
        return intervalMs(home, resumed, tunnelActive, statsShown,
                episodeStartAt, now, trafficActive, 1);
    }

    static long intervalMs(boolean home, boolean resumed,
            boolean tunnelActive, boolean statsShown,
            long episodeStartAt, long now, boolean trafficActive,
            int heartbeatMode) {
        // Fast first-stats window bounded as before in
        // every mode; background/non-home never fast and
        // the caller schedules no tick there at all.
        if (fast(home, resumed, tunnelActive, statsShown,
                episodeStartAt, now)) return FAST_MS;
        if (home && resumed && tunnelActive && trafficActive)
            return trafficMs(heartbeatMode);
        return steadyMs(heartbeatMode);
    }
}
