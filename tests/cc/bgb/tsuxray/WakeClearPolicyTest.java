package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.WakeClearPolicyTest */
public final class WakeClearPolicyTest {
    private static void eq(Object want, Object got, String what) {
        if (want == null ? got != null : !want.equals(got))
            throw new AssertionError(what + ": want " + want
                    + " got " + got);
        System.out.println("PASS " + what + "=" + got);
    }

    public static void main(String[] args) {
        // 没记到熄屏不触发 (核心重启已按代次清)。
        eq(false, WakeClearPolicy.shouldClear(0, 10_000_000L),
                "no screen-off record");
        // 瞥一眼 (<60 秒) 不触发, 免频繁扫流表。
        eq(false, WakeClearPolicy.shouldClear(1_000_000L,
                1_000_000L + 59_999L), "brief screen off");
        // 恰 60 秒触发; 长熄屏触发。
        eq(true, WakeClearPolicy.shouldClear(1_000_000L,
                1_000_000L + 60_000L), "60s screen off");
        eq(true, WakeClearPolicy.shouldClear(1_000_000L,
                1_000_000L + 3_600_000L), "1h screen off");
        // 长闲置门槛 300 秒, 核心据此只清长闲置、活跃流不动。
        eq(300L, WakeClearPolicy.IDLE_SECONDS, "idle seconds");
        System.out.println("WakeClearPolicyTest ALL PASS");
    }
}
