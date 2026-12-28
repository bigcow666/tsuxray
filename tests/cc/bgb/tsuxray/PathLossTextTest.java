package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.PathLossTextTest */
public final class PathLossTextTest {
    private static void eq(String got, String want, String name) {
        if (!want.equals(got)) throw new AssertionError(
                name + ": got " + got + " want " + want);
        System.out.println("PASS " + name + " = " + got);
    }
    public static void main(String[] args) {
        // Inbound-only path: downlink real, uplink --.
        eq(LossFormulas.pathLossText(false, true, 0.5, 0.12),
                "上-- 下12%", "inbound-only");
        // Outbound path: both real.
        eq(LossFormulas.pathLossText(true, false, 0.03, 0.12),
                "上3% 下12%", "outbound");
        // Neither: whole row --, no stale values.
        eq(LossFormulas.pathLossText(false, false, 0.03, 0.12),
                "上-- 下--", "unused");
        // No sample: -- not fake 0.
        eq(LossFormulas.pathLossText(true, true, Double.NaN, Double.NaN),
                "上-- 下--", "no-sample");
        // Small nonzero: <1% not fake 0.
        eq(LossFormulas.pathLossText(false, true, Double.NaN, 0.001),
                "上-- 下<1%", "small-down");
    }
}
