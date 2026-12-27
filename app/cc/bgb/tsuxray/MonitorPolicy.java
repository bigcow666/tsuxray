package cc.bgb.tsuxray;

/** Pure monitor sleep policy; no Android deps, unit-testable.
 *  Downclocking only applies when nothing can need recovery:
 *  suspended / ready / starting always poll at monitorMs so
 *  self-heal latency is unchanged. State flips also wake the
 *  sleeping monitor threads immediately (CoreService.wakeMonitors),
 *  so entering a fast state never waits out a 30s/300s sleep. */
final class MonitorPolicy {
    private MonitorPolicy() {}

    static long tunSleepMs(boolean suspended, boolean hasActive,
                           boolean desired, boolean stopRequested,
                           boolean switching, boolean ready,
                           boolean starting, long monitorMs) {
        boolean needFast = suspended || (hasActive && desired
                && !stopRequested && !switching && (ready || starting));
        return needFast ? monitorMs : 30_000;
    }

    static long memSleepMs(boolean activeMem) {
        return activeMem ? 60_000 : 300_000;
    }
}
