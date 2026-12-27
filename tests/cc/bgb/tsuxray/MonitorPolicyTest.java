package cc.bgb.tsuxray;

/** Plain-main test: monitor downclocking must not delay recovery.
 *  Run: java cc.bgb.tsuxray.MonitorPolicyTest */
public final class MonitorPolicyTest {
    private static void check(String name, long got, long want) {
        if (got != want) throw new AssertionError(
                name + ": got " + got + " want " + want);
        System.out.println("PASS " + name + " = " + got);
    }
    public static void main(String[] args) {
        long m = 5000; // default heartbeat mode monitorMs
        // Recovery-relevant states: always fast, never 30s.
        check("suspended-fast", MonitorPolicy.tunSleepMs(
                true, true, true, false, false, false, false, m), m);
        check("suspended-noactive-fast", MonitorPolicy.tunSleepMs(
                true, false, false, false, false, false, false, m), m);
        check("ready-fast", MonitorPolicy.tunSleepMs(
                false, true, true, false, false, true, false, m), m);
        check("starting-fast", MonitorPolicy.tunSleepMs(
                false, true, true, false, false, false, true, m), m);
        // Nothing to recover: downclocked.
        check("idle-30s", MonitorPolicy.tunSleepMs(
                false, false, false, false, false, false, false, m), 30_000);
        check("not-desired-30s", MonitorPolicy.tunSleepMs(
                false, true, false, false, false, true, false, m), 30_000);
        check("stopping-30s", MonitorPolicy.tunSleepMs(
                false, true, true, true, false, true, false, m), 30_000);
        check("switching-30s", MonitorPolicy.tunSleepMs(
                false, true, true, false, true, true, false, m), 30_000);
        check("not-ready-30s", MonitorPolicy.tunSleepMs(
                false, true, true, false, false, false, false, m), 30_000);
        // Mem watchdog: connected checks at 60s, idle 300s.
        check("mem-active-60s", MonitorPolicy.memSleepMs(true), 60_000);
        check("mem-idle-300s", MonitorPolicy.memSleepMs(false), 300_000);
        System.out.println("ALL PASS");
    }
}
