package cc.bgb.tsuxray;
public final class PathLossTextTest {
    private static void eq(String want, String got, String name) {
        if (!want.equals(got))
            throw new AssertionError(name + ": want [" + want
                    + "] got [" + got + "]");
    }
    public static void main(String[] args) {
        // Screenshot-like rows: all known / mixed absent / zero.
        eq("丢包 ↑ 0.0 ↓10.9 %",
                LossFormulas.pathLossText(true, 0, true, 0.109), "known");
        eq("丢包 ↑ 3.1 ↓14.7 %",
                LossFormulas.pathLossText(true, 0.031, true, 0.147), "pair");
        eq("丢包 ↑--.- ↓--.- %",
                LossFormulas.pathLossText(false, 0, false, 0), "absent");
        eq("丢包 ↑ 2.8 ↓--.- %",
                LossFormulas.pathLossText(true, 0.028, false, 0), "in-absent");
        eq("丢包 ↑--.- ↓ 6.2 %",
                LossFormulas.pathLossText(false, 0, true, 0.062), "out-absent");
        eq("丢包 ↑ 0.0 ↓ 0.0 %",
                LossFormulas.pathLossText(true, 0, true, 0), "zero");
        int w = LossFormulas.pathLossText(true, 0, true, 0.109).length();
        if (w != LossFormulas.pathLossText(false, 0, false, 0).length()
                || w != LossFormulas.pathLossText(true, 0, true, 0).length()
                || w != LossFormulas.pathLossText(true, 0.028, false, 0).length())
            throw new AssertionError("fixed width across appear/disappear");
        System.out.println("PASS official-track-loss");
    }
}
