package cc.bgb.tsuxray;

import android.system.Os;
import android.system.OsConstants;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/** 临时监控: 按需10秒采样, 空闲不轮询。进程/线程CPU(%单核)+tun流量。 */
public final class Diagnostics {
    private Diagnostics() {}

    private static long clockTicks() {
        try { return Os.sysconf(OsConstants._SC_CLK_TCK); }
        catch (Throwable e) { return 100L; }
    }

    public static long procCpuTicks(int pid) {
        try {
            String text = new String(Files.readAllBytes(
                    new File("/proc/" + pid + "/stat").toPath()),
                    StandardCharsets.UTF_8);
            String[] rest = text.substring(text.lastIndexOf(')') + 2).split(" ");
            return Long.parseLong(rest[11]) + Long.parseLong(rest[12]);
        } catch (Exception e) { return -1L; }
    }

    public static Map<String, Long> threadCpuTicks(int pid) {
        Map<String, Long> out = new LinkedHashMap<>();
        File[] tasks = new File("/proc/" + pid + "/task").listFiles();
        if (tasks == null) return out;
        for (File t : tasks) {
            try {
                String comm = new String(Files.readAllBytes(
                        new File(t, "comm").toPath()), StandardCharsets.UTF_8).trim();
                String stat = new String(Files.readAllBytes(
                        new File(t, "stat").toPath()), StandardCharsets.UTF_8);
                String[] rest = stat.substring(stat.lastIndexOf(')') + 2).split(" ");
                long ticks = Long.parseLong(rest[11]) + Long.parseLong(rest[12]);
                out.put(comm + "#" + t.getName(), ticks);
            } catch (Exception ignored) {}
        }
        return out;
    }

    /** tun接口名 -> [rxBytes, rxPackets, txBytes, txPackets] */
    public static Map<String, long[]> tunTraffic() {
        Map<String, long[]> out = new LinkedHashMap<>();
        try {
            for (String line : Files.readAllLines(new File("/proc/net/dev").toPath())) {
                String[] p = line.trim().split("\\s+");
                if (p.length < 11) continue;
                String name = p[0].replace(":", "");
                if (!name.startsWith("tun")) continue;
                out.put(name, new long[]{parse(p[1]), parse(p[2]), parse(p[9]), parse(p[10])});
            }
        } catch (Exception ignored) {}
        return out;
    }

    private static long parse(String s) {
        try { return Long.parseLong(s); } catch (Exception e) { return 0L; }
    }

    public static String pct(long delta, double seconds) {
        if (delta < 0 || seconds <= 0) return "--";
        return String.format(Locale.US, "%.1f%%",
                delta / (double) clockTicks() / seconds * 100.0);
    }

    public static String mib(long bytes) {
        return String.format(Locale.US, "%.2fMiB", bytes / 1048576.0);
    }

    /** 采样一个进程10秒(工作线程调用): 总CPU+线程明细。 */
    public static List<String> sampleProcess(String label, int pid, int seconds) {
        List<String> lines = new ArrayList<>();
        if (pid <= 0) {
            lines.add("[监控] " + label + ": 无进程 (未运行)");
            return lines;
        }
        long cpu0 = procCpuTicks(pid);
        Map<String, Long> th0 = threadCpuTicks(pid);
        long t0 = System.nanoTime();
        try { Thread.sleep(seconds * 1000L); } catch (Exception ignored) {}
        double elapsed = (System.nanoTime() - t0) / 1e9;
        long cpu1 = procCpuTicks(pid);
        Map<String, Long> th1 = threadCpuTicks(pid);
        if (cpu0 < 0 || cpu1 < 0) {
            lines.add("[监控] " + label + " pid=" + pid + ": /proc读不到CPU");
            return lines;
        }
        lines.add("[监控] " + label + " pid=" + pid + " CPU " + pct(cpu1 - cpu0, elapsed)
                + " 单核 (" + String.format(Locale.US, "%.1f", elapsed) + "秒)");
        List<Map.Entry<String, Long>> deltas = new ArrayList<>();
        for (Map.Entry<String, Long> e : th1.entrySet()) {
            long d = e.getValue() - th0.getOrDefault(e.getKey(), 0L);
            if (d > 0) deltas.add(new java.util.AbstractMap.SimpleEntry<>(e.getKey(), d));
        }
        deltas.sort((a, b) -> Long.compare(b.getValue(), a.getValue()));
        int n = Math.min(12, deltas.size());
        for (int i = 0; i < n; i++) {
            lines.add("[监控]   线程 " + deltas.get(i).getKey() + " "
                    + pct(deltas.get(i).getValue(), elapsed) + " 单核");
        }
        if (deltas.isEmpty()) lines.add("[监控]   线程明细: 无可读增量");
        return lines;
    }

    /** Mobile.packetStats 两次 JSON 的差值: 哪条 loop 在醒、TUN 实际流量。 */
    public static String statsDiff(String a, String b) {
        if (a == null || b == null) return "无计数";
        String[] keys = {"ack_wakes", "fec_wakes", "pumpwire_reads",
                "pumpwire_timeouts", "pumplocal_reads", "explore_looks",
                "watch_looks", "failover_looks", "wayout_looks",
                "stream_turns", "stream_timer_turns", "stream_pkt_turns",
                "stream_wake_turns", "keepalives",
                "in_packets", "in_bytes", "out_packets", "out_bytes",
                "gc_cycles", "total_alloc"};
        StringBuilder sb = new StringBuilder();
        for (String k : keys) {
            long d = jsonLong(b, k) - jsonLong(a, k);
            if (sb.length() > 0) sb.append(' ');
            sb.append(k).append('=').append(d);
        }
        return sb.toString();
    }

    private static long jsonLong(String json, String key) {
        String pat = "\"" + key + "\":";
        int i = json.indexOf(pat);
        if (i < 0) return 0;
        int j = i + pat.length();
        long v = 0;
        while (j < json.length() && Character.isDigit(json.charAt(j))) {
            v = v * 10 + (json.charAt(j) - '0');
            j++;
        }
        return v;
    }
}
