package cc.bgb.tsuxray;

/**
 * Homepage loss rates, pure and unit-testable. Downlink dl
 * ledger (all traffic): full 10s window only (li 3845:
 * downlink comes out after accumulating 10s). The
 * cumulative ledger is never displayed: it freezes
 * early-session loss on screen (38% at idle while tracks
 * showed 12-19%). Before a full window, or when a full
 * window has too few samples (idle), no new rate is
 * produced; the UI keeps the most recent real window
 * rate, and only shows 0% when there is no recent rate
 * yet (start of session). Never cumulative. Formal
 * guard (3846, restored): a new rate only when the
 * full-window Δexpected>=50 and recovered/missing
 * deltas are both >=0 and their sum <= Δexpected.
 * Hole-filling (missing handed back, recovered flip)
 * makes a delta negative: that window produces no new
 * rate and the UI keeps the recent rate instead of a
 * clamped fake-high number (65% at 0.02MB/s).
 */
final class LossFormulas {
    private LossFormulas() {}

    static final long MIN_EXPECTED_DELTA = 10;
    static final long DL_MIN_EXPECTED_DELTA = 50;
    static final long BASE_WINDOW_MS = 10000;
    // 3847 small traffic: if the 10s window holds <50
    // expected, stretch the baseline back (max 60s) until
    // 50 accumulate, so small traffic still produces a
    // guarded real rate instead of freezing the recent
    // one forever. Recent rate expires after 60s with no
    // fresh rate -> back to start 0%, never frozen stale.
    static final long MAX_WINDOW_MS = 60000;
    static final long RECENT_TTL_MS = 60000;

    /** Dl baseline (3845 li: downlink accumulates a full
     *  10s before coming out): the latest sample at or
     *  before now-10s is the baseline, so the window is
     *  always at least 10s and then rolls every poll.
     *  Returns -1 (no new rate) when no sample is a full
     *  10s old yet, or when the full window holds <50
     *  expected (idle); the UI then keeps the most recent
     *  real rate, or 0% if none exists yet. A short burst
     *  inside the first seconds never shows early, and
     *  the baseline is never stretched to the session
     *  zero point / cumulative. */
    static int dlBaselineIndex(long[] times, long[] expected,
            long now) {
        int n = times.length;
        if (n == 0) return -1;
        int base = -1;
        for (int i = 0; i < n; i++) {
            long age = now - times[i];
            if (age < BASE_WINDOW_MS) break;
            if (age > MAX_WINDOW_MS) continue;
            // Newest baseline that already holds >=50 wins
            // (closest to the plain 10s window); older
            // baselines only as small-traffic fallback.
            if (expected[n - 1] - expected[i]
                    >= DL_MIN_EXPECTED_DELTA) base = i;
        }
        return base;
    }

    /** What the homepage shows for dl loss/recovered/
     *  residual (3845): a fresh full-window rate wins;
     *  otherwise the most recent real rate stays; only
     *  with no recent rate at all (session start) is it
     *  0%. Recent values are the caller's cache, which
     *  starts at 0% and is only overwritten by fresh
     *  rates or a session reset. */
    static String[] dlShownOrRecent(boolean fresh,
            String loss, String recovered, String residual,
            String recentLoss, String recentRecovered,
            String recentResidual) {
        return dlShownOrRecent(fresh, loss, recovered, residual,
                recentLoss, recentRecovered, recentResidual, 0);
    }

    /** 3847: recent rate older than RECENT_TTL_MS is
     *  expired stale, show start 0% instead of freezing. */
    static String[] dlShownOrRecent(boolean fresh,
            String loss, String recovered, String residual,
            String recentLoss, String recentRecovered,
            String recentResidual, long recentAgeMs) {
        if (fresh) return new String[]{loss, recovered, residual};
        if (recentAgeMs > RECENT_TTL_MS)
            return new String[]{"0%", "0%", "0%"};
        return new String[]{
                recentLoss == null || "--".equals(recentLoss)
                        ? "0%" : recentLoss,
                recentRecovered == null
                        || "--".equals(recentRecovered)
                        ? "0%" : recentRecovered,
                recentResidual == null
                        || "--".equals(recentResidual)
                        ? "0%" : recentResidual};
    }

    /** Clamp negative parts to 0, null only expected<=0. */
    static double[] dlRates(long expected, long recovered, long missing) {
        if (expected <= 0) return null;
        double rec = Math.max(0, recovered) * 100.0 / expected;
        double res = Math.max(0, missing) * 100.0 / expected;
        return new double[]{rec + res, rec, res};
    }

    /** Window only, formal guard (3846): null unless
     *  Δexpected>=max(50, minDelta), recovered>=0,
     *  missing>=0 and recovered+missing<=Δexpected.
     *  Otherwise no new rate: UI shows recent, start 0%.
     *  Cumulative parameters ignored. */
    static double[] dlDisplayRates(boolean hasDl, boolean hasWindow,
            long winExpected, long winRecovered, long winMissing,
            long cumExpected, long cumRecovered, long cumMissing,
            long minDelta) {
        if (!hasDl || !hasWindow) return null;
        if (winExpected < Math.max(DL_MIN_EXPECTED_DELTA, minDelta))
            return null;
        if (winRecovered < 0 || winMissing < 0) return null;
        if (winRecovered + winMissing > winExpected) return null;
        double[] rates = dlRates(winExpected, winRecovered, winMissing);
        if (rates != null) {
            for (int i = 0; i < rates.length; i++)
                rates[i] = Math.min(100, rates[i]);
        }
        return rates;
    }

    /** Uplink shown text (3847, same rule as downlink):
     *  fresh wins, else recent, start/expired 0%. */
    static String uplinkShownOrRecent(boolean fresh, String uplink,
            String recentUplink, long recentAgeMs) {
        if (fresh && uplink != null && !"--".equals(uplink))
            return uplink;
        if (recentAgeMs > RECENT_TTL_MS) return "0%";
        return recentUplink == null || "--".equals(recentUplink)
                ? "0%" : recentUplink;
    }

    /** Per-path up/down text: active=we send on it,
     *  activeIn=the peer sends on it (active_in). An
     *  inbound-only path shows its real downlink and
     *  up --, instead of the whole row --. No sample
     *  is --, never a fake 0. */
    static String pathLossText(boolean active, boolean activeIn,
            double up, double down) {
        String u = !active || Double.isNaN(up) ? "--"
                : pctText(Math.max(0, Math.min(100, up * 100)));
        String d = !(active || activeIn) || Double.isNaN(down) ? "--"
                : pctText(Math.max(0, Math.min(100, down * 100)));
        return "上" + u + " 下" + d;
    }

    static String pctText(double v) {
        if (Double.isNaN(v) || Double.isInfinite(v)) return "--";
        if (v > 0 && v < 0.5) return "<1%";
        return Math.round(Math.max(0, v)) + "%";
    }

    static double uplinkRate(long fatedDelta, long lostDelta) {
        if (fatedDelta < MIN_EXPECTED_DELTA) return Double.NaN;
        if (lostDelta < 0 || lostDelta > fatedDelta) return Double.NaN;
        return lostDelta * 100.0 / fatedDelta;
    }
}
