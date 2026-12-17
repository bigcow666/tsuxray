package cc.bgb.tsuxray;

import java.util.ArrayList;
import java.util.List;

public final class LogBus {
    public interface Listener { void onLog(String line); }

    private static final List<String> LINES = new ArrayList<>();
    private static Listener listener;

    // Xray 的 accepted 是逐连接信息日志。某个应用重连风暴时可达每秒数条,
    // 足以在几分钟内把 500 行日志全冲掉。只限流这一类, 错误/警告照常。
    private static final int ACCEPTED_PER_SECOND = 3;
    private static long acceptedWindowStart = 0;
    private static int acceptedInWindow = 0;
    private static int suppressedAccepted = 0;
    private static long lastAcceptedSummary = 0;

    private LogBus() {}

    public static synchronized void setListener(Listener l) { listener = l; }

    public static synchronized List<String> snapshot() { return new ArrayList<>(LINES); }

    private static boolean isAccepted(String line) {
        return line != null && line.contains(" accepted ")
                && (line.contains("accepted tcp:") || line.contains("accepted udp:"));
    }

    private static void appendLocked(List<String> emit, String line) {
        LINES.add(line);
        while (LINES.size() > 500) LINES.remove(0);
        emit.add(line);
    }

    private static void flushAcceptedSummaryLocked(List<String> emit, long now,
                                                   boolean force) {
        if (suppressedAccepted <= 0) return;
        if (!force && now - lastAcceptedSummary < 5000) return;
        appendLocked(emit, "[xray] accepted 日志限流: 已省略 "
                + suppressedAccepted + " 条同类连接记录");
        suppressedAccepted = 0;
        lastAcceptedSummary = now;
    }

    public static void add(String line) {
        List<String> emit = new ArrayList<>();
        Listener l;
        synchronized (LogBus.class) {
            long now = System.currentTimeMillis();
            if (isAccepted(line)) {
                if (now - acceptedWindowStart >= 1000) {
                    acceptedWindowStart = now;
                    acceptedInWindow = 0;
                    flushAcceptedSummaryLocked(emit, now, false);
                }
                if (acceptedInWindow < ACCEPTED_PER_SECOND) {
                    acceptedInWindow++;
                    appendLocked(emit, line);
                } else {
                    suppressedAccepted++;
                }
            } else {
                // 普通日志到来时把已攒的省略数带出来, 风暴停了也能看到汇总。
                if (now - acceptedWindowStart >= 1000) {
                    flushAcceptedSummaryLocked(emit, now, true);
                }
                appendLocked(emit, line);
            }
            l = listener;
        }
        if (l != null) {
            for (String s : emit) l.onLog(s);
        }
    }

    public static synchronized void clear() {
        LINES.clear();
        acceptedWindowStart = 0;
        acceptedInWindow = 0;
        suppressedAccepted = 0;
        lastAcceptedSummary = 0;
    }
}
