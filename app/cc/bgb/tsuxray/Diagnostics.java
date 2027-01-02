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
    /** 内部版本号: 10秒监控按钮与监控日志统一带它, 便于区分
     *  同为 0.2.1.0 的包 (内部标记 3913)。改内部号时只改这一处;
     *  每打一包内部号 +1 不复用 (li 2027-01-02 定)。 */
    public static final String INTERNAL_BUILD = "3913";
    /** 隧道核心版本: 升核心时只改这一处, 各处文案引用它。 */
    public static final String CORE_VERSION = "314.75";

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
                long[] vals = {parse(p[1]), parse(p[2]), parse(p[9]), parse(p[10])};
                boolean bad = false;
                for (long x : vals) if (x < 0) bad = true;
                if (!bad) out.put(name, vals); // 解析失败不装 0
            }
        } catch (Exception ignored) {}
        return out;
    }

    private static long parse(String s) {
        try { return Long.parseLong(s); } catch (Exception e) { return -1L; }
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
        String[] keys = {"tend_wakes", "pumpwire_reads",
                "pumpwire_timeouts", "pumplocal_reads", "pumplocal_timeouts",
                "explore_looks", "watch_looks", "failover_looks", "wayout_looks",
                "stream_turns", "stream_timer_turns", "stream_pkt_turns",
                "stream_wake_turns", "keepalives", "dropped",
                "in_packets", "in_bytes", "out_packets", "out_bytes",
                "gc_cycles", "total_alloc"};
        StringBuilder sb = new StringBuilder();
        for (String k : keys) {
            // 核心没给的键不显假 0: 任一侧缺失标 --。
            Long va = jsonLongOrNull(a, k);
            Long vb = jsonLongOrNull(b, k);
            if (sb.length() > 0) sb.append(' ');
            sb.append(k).append('=')
                    .append(va == null || vb == null
                            ? "--" : String.valueOf(vb - va));
        }
        return sb.toString();
    }

    private static Long jsonLongOrNull(String json, String key) {
        String pat = "\"" + key + "\":";
        int i = json.indexOf(pat);
        if (i < 0) return null;
        int j = i + pat.length();
        long v = 0;
        while (j < json.length() && Character.isDigit(json.charAt(j))) {
            v = v * 10 + (json.charAt(j) - '0');
            j++;
        }
        return v;
    }
}
