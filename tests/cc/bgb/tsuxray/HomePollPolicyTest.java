package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.HomePollPolicyTest */
public final class HomePollPolicyTest {
    private static void eq(long got, long want, String name) {
        if (got != want) throw new AssertionError(
                name + ": got " + got + " want " + want);
        System.out.println("PASS " + name + " = " + got);
    }
    private static void eq(boolean got, boolean want, String name) {
        if (got != want) throw new AssertionError(name + ": " + got);
        System.out.println("PASS " + name);
    }
    public static void main(String[] args) {
        long t0 = 1_000_000L;
        // dl shown: any finite of the three; all NaN = --/--/--.
        eq(HomePollPolicy.statsShown(false, false, false),
                false, "stats-all-nan-not-shown");
        eq(HomePollPolicy.statsShown(true, true, true), true, "stats-shown");
        eq(HomePollPolicy.statsShown(false, true, true),
                true, "stats-one-finite-shown");
        // Fast: home + foreground + tunnel active + not shown,
        // inside the 15s episode window.
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0),
                700, "fast-at-episode-start");
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0 + 14999),
                700, "fast-just-inside-cap");
        // Cap: at/after 15s back to 5s steady (3847) even if still no numbers.
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0 + 15000),
                5000, "cap-at-15s-steady");
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0 + 60000),
                5000, "past-cap-steady");
        // Shown numbers: steady immediately.
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0),
                5000, "shown-steady");
        // Background / non-home / no tunnel session: never fast.
        eq(HomePollPolicy.intervalMs(false, true, true, false, t0, t0),
                5000, "non-home-steady");
        eq(HomePollPolicy.intervalMs(true, false, true, false, t0, t0),
                5000, "background-steady");
        eq(HomePollPolicy.intervalMs(true, true, false, false, t0, t0),
                5000, "no-tunnel-steady");
        // No episode started (0) or clock before episode: steady.
        eq(HomePollPolicy.intervalMs(true, true, true, false, 0, t0),
                5000, "no-episode-steady");
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0 - 1),
                5000, "before-episode-steady");
        // Traffic flowing: 1s realtime; idle steady 5s.
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, true),
                1000, "traffic-1s");
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, false),
                5000, "idle-5s");
        // 3855 warmup: first waits one fast interval (real dt,
        // no spike), repeats respect 700ms cadence, cap stops.
        eq(HomePollPolicy.warmupDelayMs(t0, t0, 0), 700,
                "warmup-first-waits-fast-interval");
        eq(HomePollPolicy.warmupDelayMs(t0, t0 + 100, t0 + 50), 650,
                "warmup-respects-cadence");
        eq(HomePollPolicy.warmupDelayMs(t0, t0 + 1000, t0 + 100), 0,
                "warmup-due-now");
        eq(HomePollPolicy.warmupDelayMs(t0, t0 + 15000, t0 + 14000), -1,
                "warmup-cap-stops");
        eq(HomePollPolicy.warmupDelayMs(0, t0, 0), -1,
                "warmup-no-episode");
        // Speed min-dt window: <250ms no rate, >15s stale.
        eq(HomePollPolicy.speedDtOk(0), false, "speed-dt-0-no");
        eq(HomePollPolicy.speedDtOk(249), false, "speed-dt-249-no");
        eq(HomePollPolicy.speedDtOk(250), true, "speed-dt-250-ok");
        eq(HomePollPolicy.speedDtOk(700), true, "speed-dt-700-ok");
        eq(HomePollPolicy.speedDtOk(15001), false, "speed-dt-stale-no");
        // Heartbeat modes: 0 省电 steady10/traffic5,
        // 1 均衡 steady5/traffic1, 2 快速 steady2/traffic1.
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, false, 0),
                10000, "save-steady-10s");
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, true, 0),
                5000, "save-traffic-5s-not-1s");
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, false, 1),
                5000, "balanced-steady-5s");
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, true, 1),
                1000, "balanced-traffic-1s");
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, false, 2),
                2000, "fast-mode-steady-2s");
        eq(HomePollPolicy.intervalMs(true, true, true, true, t0, t0, true, 2),
                1000, "fast-mode-traffic-1s");
        // Fast first-stats bounded in 省电 too; cap -> 省电 steady.
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0, true, 0),
                700, "save-fast-first-stats");
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0 + 15000, true, 0),
                5000, "save-cap-traffic-5s");
        eq(HomePollPolicy.intervalMs(true, true, true, false, t0, t0 + 15000, false, 0),
                10000, "save-cap-steady-10s");
        // Background/non-home never fast, steady by mode
        // (caller schedules no tick there: zero poll).
        eq(HomePollPolicy.intervalMs(false, true, true, false, t0, t0, true, 0),
                10000, "save-non-home-no-fast");
        eq(HomePollPolicy.intervalMs(true, false, true, false, t0, t0, true, 0),
                10000, "save-background-no-fast");
        // Invalid mode clamps to 省电/快速 ends.
        eq(HomePollPolicy.steadyMs(-1), 10000, "mode-clamp-low");
        eq(HomePollPolicy.steadyMs(9), 2000, "mode-clamp-high");
        eq(HomePollPolicy.cacheFreshMs(0), 15000, "save-cache-fresh");
        System.out.println("ALL PASS");
    }
}
