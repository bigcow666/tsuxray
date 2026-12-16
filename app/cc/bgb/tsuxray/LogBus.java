package cc.bgb.tsuxray;

import java.util.ArrayList;
import java.util.List;

public final class LogBus {
    public interface Listener { void onLog(String line); }

    private static final List<String> LINES = new ArrayList<>();
    private static Listener listener;

    private LogBus() {}

    public static synchronized void setListener(Listener l) { listener = l; }

    public static synchronized List<String> snapshot() { return new ArrayList<>(LINES); }

    public static void add(String line) {
        Listener l;
        synchronized (LogBus.class) {
            LINES.add(line);
            while (LINES.size() > 500) LINES.remove(0);
            l = listener;
        }
        if (l != null) l.onLog(line);
    }

    public static synchronized void clear() { LINES.clear(); }
}
