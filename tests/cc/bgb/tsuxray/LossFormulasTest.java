package cc.bgb.tsuxray;

/** Plain-main unit test, no JUnit. Run: java cc.bgb.tsuxray.LossFormulasTest */
public final class LossFormulasTest {
    private static int fails = 0;
    private static void check(String name, boolean ok) {
        System.out.println((ok ? "ok " : "FAIL ") + name);
        if (!ok) fails++;
    }
    private static boolean near(double a, double b) { return Math.abs(a - b) < 1e-9; }
    public static void main(String[] args) {
        // Device sample: expected=366 direct=330 recovered=36 missing=0
        double[] d = LossFormulas.dlRates(366, 36, 0);
        check("dl-device", d != null && near(d[1], 3600.0/366)
                && near(d[2], 0) && near(d[0], d[1] + d[2]));
        double[] c = LossFormulas.dlRates(1000, 40, 10);
        check("dl-identity", c != null && near(c[0], 5) && near(c[1], 4)
                && near(c[2], 1));
        double[] z = LossFormulas.dlRates(1000, 0, 0);
        check("dl-zero", z != null && near(z[0], 0));
        check("dl-small-cum", LossFormulas.dlRates(9, 1, 0) != null);
        check("dl-ten-ok", LossFormulas.dlRates(10, 1, 0) != null);
        check("dl-zero-exp-null", LossFormulas.dlRates(0, 0, 0) == null);
        check("dl-over-raw", LossFormulas.dlRates(100, 80, 30) != null);
        check("dl-negative-clamp", LossFormulas.dlRates(100, -1, 5)[1] == 0);
        // Hole-filling Δmissing<0 (3846 formal guard): no new
        // rate, UI keeps recent / start 0%, never clamped fake.
        double[] fb = LossFormulas.dlDisplayRates(true,true,1000,100,-50,366,36,0,50);
        check("dl-holefill-missing-neg-null", fb == null);
        double[] win = LossFormulas.dlDisplayRates(true,true,1000,40,10,366,36,0,10);
        check("dl-window-preferred", win != null && near(win[0],5));
        // Clean window after a bad start: cumulative stays inflated,
        // window shows the recovered link.
        double[] clean = LossFormulas.dlDisplayRates(true,true,1000,5,0,2000,400,100,10);
        check("dl-clean-window-not-cum", clean != null && near(clean[0],0.5));
        // Window only: Δexpected>=50 shows window, below null,
        // never cumulative. Idle cum 38% must not hang.
        double[] idle = LossFormulas.dlDisplayRates(true,true,0,0,0,1000,380,0,10);
        check("dl-idle-null-not-cum38", idle == null);
        double[] small = LossFormulas.dlDisplayRates(true,true,9,9,0,366,36,0,10);
        check("dl-win9-null", small == null);
        double[] edge = LossFormulas.dlDisplayRates(true,true,10,1,0,366,36,0,10);
        check("dl-win10-null-guard50", edge == null);
        double[] w49 = LossFormulas.dlDisplayRates(true,true,49,0,0,366,36,0,50);
        check("dl-win49-null-guard50", w49 == null);
        double[] w50 = LossFormulas.dlDisplayRates(true,true,50,5,0,366,36,0,50);
        check("dl-win50-window", w50 != null && near(w50[0],10));
        // 65% fake-high regression: tiny window 17 expected,
        // 11 recovered = 65% at near-idle; guard50 -> null.
        check("dl-65-tiny-null", LossFormulas.dlDisplayRates(
                true,true,17,11,0,1000,650,0,50) == null);
        // Track-magnitude window: 1000 expected, 150 recovered
        // shows 15% even though cumulative is 38%.
        double[] mag = LossFormulas.dlDisplayRates(true,true,1000,150,0,2000,760,0,10);
        check("dl-window-track-magnitude", mag != null && near(mag[0],15));
        // Recovered flip Δrecovered<0: no new rate (guard).
        double[] negRec = LossFormulas.dlDisplayRates(true,true,1000,-20,30,366,36,0,50);
        check("dl-neg-recovered-null", negRec == null);
        // Sum > expected inconsistent: no new rate, not cap100.
        double[] over = LossFormulas.dlDisplayRates(true,true,100,80,30,1000,10,0,50);
        check("dl-window-over-null", over == null);
        check("dl-sum-eq-expected-ok", LossFormulas.dlDisplayRates(
                true,true,100,70,30,1000,10,0,50) != null);
        check("dl-no-window-null", LossFormulas.dlDisplayRates(true,false,0,0,0,100,150,20,10)==null);
        check("dl-no-dl-null", LossFormulas.dlDisplayRates(false,true,1000,10,0,1000,10,0,10)==null);
        // Baseline (3845 li: downlink accumulates a full
        // 10s before coming out; no new rate -> recent,
        // no recent yet -> 0%).
        // Burst inside first seconds: huge delta but the
        // window is not a full 10s, so no new rate yet.
        long[] dt = {0, 1000, 2000, 3000, 4000};
        long[] de = {100, 100, 100, 100, 2100};
        check("dl-full10-not-yet",
                LossFormulas.dlBaselineIndex(dt, de, 4000) == -1);
        check("dl-full10-9999ms",
                LossFormulas.dlBaselineIndex(dt, de, 9999) == -1);
        // At a full 10s the same burst comes out, baseline
        // is the sample 10s ago.
        int db = LossFormulas.dlBaselineIndex(dt, de, 10000);
        check("dl-full10-out", db == 0
                && de[4] - de[db] >= 50);
        double[] dr = LossFormulas.dlDisplayRates(true, true,
                de[4] - de[db], 100, 20, de[4], 100, 20, 50);
        check("dl-full10-rates", dr != null
                && near(dr[0], 6) && near(dr[1], 5) && near(dr[2], 1));
        // Rolling: 1s polls, baseline is latest sample at
        // or before now-10s (10-11s old), not session zero.
        long[] rt = new long[16]; long[] re = new long[16];
        for (int i = 0; i < 16; i++) { rt[i] = i * 1000L; re[i] = i * 100L; }
        check("dl-full10-rolling", LossFormulas
                .dlBaselineIndex(rt, re, 15000) == 5);
        // Full window but idle trickle <10 expected: no
        // new rate (UI keeps recent / start 0%).
        long[] tt = new long[13]; long[] ee = new long[13];
        for (int i = 0; i < 13; i++) { tt[i] = i * 5000L; ee[i] = i * 5L / 2; }
        check("dl-full10-trickle-null",
                LossFormulas.dlBaselineIndex(tt, ee, 60000) == -1);
        long[] zz = new long[13];
        check("dl-full10-zero-null",
                LossFormulas.dlBaselineIndex(tt, zz, 60000) == -1);
        // Shown-or-recent: fresh wins; no fresh keeps the
        // recent real rate; no recent yet shows 0%.
        String[] fresh = LossFormulas.dlShownOrRecent(true,
                "26%", "26%", "0%", "5%", "4%", "1%");
        check("dl-shown-fresh", "26%".equals(fresh[0])
                && "26%".equals(fresh[1]) && "0%".equals(fresh[2]));
        String[] recent = LossFormulas.dlShownOrRecent(false,
                "--", "--", "--", "26%", "26%", "0%");
        check("dl-shown-recent", "26%".equals(recent[0])
                && "26%".equals(recent[1]) && "0%".equals(recent[2]));
        String[] start = LossFormulas.dlShownOrRecent(false,
                "--", "--", "--", "0%", "0%", "0%");
        check("dl-shown-start-zero", "0%".equals(start[0])
                && "0%".equals(start[1]) && "0%".equals(start[2]));
        String[] none = LossFormulas.dlShownOrRecent(false,
                "--", "--", "--", null, "--", null);
        check("dl-shown-none-zero", "0%".equals(none[0])
                && "0%".equals(none[1]) && "0%".equals(none[2]));
        // Recovered flip inside full window: guard -> null,
        // UI keeps recent instead of clamped fake rate.
        double[] flip = LossFormulas.dlDisplayRates(true, true,
                2000, -30, 40, 2100, 0, 40, 50);
        check("dl-full10-recovered-flip-null", flip == null);
        check("uplink", near(LossFormulas.uplinkRate(1000, 30), 3));
        check("uplink-small-nan", Double.isNaN(LossFormulas.uplinkRate(9, 1)));
        check("uplink-bad-nan", Double.isNaN(LossFormulas.uplinkRate(100, 200)));
        // 3847 small traffic: 10s window <50, stretch to
        // older baseline (<=60s) until >=50 accumulate.
        long[] st = new long[13]; long[] se = new long[13];
        for (int i = 0; i < 13; i++) { st[i] = i * 5000L; se[i] = i * 10L; }
        int sb = LossFormulas.dlBaselineIndex(st, se, 60000);
        check("dl-small-traffic-stretch", sb >= 0
                && se[12] - se[sb] >= 50 && 60000 - st[sb] > 10000);
        // Recent expiry: >60s no fresh -> 0%, not frozen.
        String[] exp = LossFormulas.dlShownOrRecent(false,
                "--", "--", "--", "26%", "26%", "0%", 60001);
        check("dl-recent-expired-zero", "0%".equals(exp[0]));
        String[] keep = LossFormulas.dlShownOrRecent(false,
                "--", "--", "--", "26%", "26%", "0%", 60000);
        check("dl-recent-kept-60s", "26%".equals(keep[0]));
        // Uplink same rule: fresh / recent / start-expired 0.
        check("uplink-shown-fresh", "3%".equals(
                LossFormulas.uplinkShownOrRecent(true, "3%", "0%", 0)));
        check("uplink-shown-recent", "3%".equals(
                LossFormulas.uplinkShownOrRecent(false, "--", "3%", 1000)));
        check("uplink-shown-start-zero", "0%".equals(
                LossFormulas.uplinkShownOrRecent(false, "--", null, Long.MAX_VALUE)));
        check("uplink-shown-expired-zero", "0%".equals(
                LossFormulas.uplinkShownOrRecent(false, "--", "3%", 60001)));
        if (fails > 0) { System.out.println(fails + " FAILURES"); System.exit(1); }
        System.out.println("ALL PASS");
    }
}
