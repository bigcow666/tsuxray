package cc.bgb.tsuxray;
public final class LossFormulasTest {
    private static int fails = 0;
    private static void check(String name, boolean ok) {
        System.out.println((ok ? "ok " : "FAIL ") + name);
        if (!ok) fails++;
    }
    public static void main(String[] args) {
        check("lost-inbound-official", "3.42%".equals(
                LossFormulas.lostInboundText(true, 3.42)));
        check("lost-inbound-two-decimals", "0.00%".equals(
                LossFormulas.lostInboundText(true, 0)));
        check("lost-inbound-absent", "--".equals(
                LossFormulas.lostInboundText(false, 3.42)));
        check("lost-inbound-nan", "--".equals(
                LossFormulas.lostInboundText(true, Double.NaN)));
        check("repaired-counts", "812/23996".equals(
                LossFormulas.repairedText(true, 812, true, 23996)));
        check("repaired-absent-recovered", "--".equals(
                LossFormulas.repairedText(false, 812, true, 23996)));
        check("repaired-absent-delivered", "--".equals(
                LossFormulas.repairedText(true, 812, false, 23996)));
        check("repaired-zero", "0/0".equals(
                LossFormulas.repairedText(true, 0, true, 0)));
        check("repaired-one-line", !LossFormulas.repairedText(
                true, 1, true, 2).contains("\n")
                && "1/2".equals(LossFormulas.repairedText(
                true, 1, true, 2)));
        check("repaired-long-one-line", "1234567/7654321".equals(
                LossFormulas.repairedText(true, 1234567, true, 7654321)));
        check("track-zero", "丢包 ↑ 0.0 ↓ 0.0 %".equals(
                LossFormulas.pathLossText(true, 0, true, 0)));
        check("track-pair", "丢包 ↑ 3.1 ↓14.7 %".equals(
                LossFormulas.pathLossText(true, 0.031, true, 0.147)));
        check("track-in-absent", "丢包 ↑ 2.8 ↓--.- %".equals(
                LossFormulas.pathLossText(true, 0.028, false, 0)));
        check("track-unknown", "丢包 ↑--.- ↓--.- %".equals(
                LossFormulas.pathLossText(false, 0, false, 0)));
        check("track-in-only", "丢包 ↑--.- ↓ 6.2 %".equals(
                LossFormulas.pathLossText(false, 0, true, 0.062)));
        check("track-fixed-width",
                LossFormulas.pathLossText(true, 0.031, true, 0.147).length()
                == LossFormulas.pathLossText(false, 0, false, 0).length()
                && LossFormulas.pathLossText(true, 0, true, 0).length()
                == LossFormulas.pathLossText(true, 0.028, false, 0).length());
        if (fails > 0) { System.out.println(fails + " FAILURES"); System.exit(1); }
        System.out.println("ALL PASS");
    }
}
