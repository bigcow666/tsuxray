package cc.bgb.tsuxray;

import android.app.Application;
import android.content.Context;
import android.os.Build;

import java.io.BufferedWriter;
import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStreamWriter;
import java.io.RandomAccessFile;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.List;
import java.util.Locale;

// 日志总线: 内存 500 行 + 主进程落盘 (filesDir/tsuxray.log, 滚动
// 512KB)。进程被系统杀 (OOM/LMK/崩溃) 后重开, init 把文件尾部载回
// 内存, 断联前的日志还在。每行带 HH:mm:ss 时间戳。
// :tun 子进程不 init、不落盘: 它的日志经广播到主进程 LogBus,
// 落盘只在主进程做, 避免双进程写同一文件。
//
// 连接日志防刷屏 (与 Go 核心 [conn] 限流、Xray accepted 限流整合):
// - 普通连接行 (Xray accepted、[conn] 建立) 每秒最多 3 条;
// - 异常连接行 (Xray rejected/拨号失败、[conn] 断开/拨号失败/拒绝)
//   每秒最多 5 条, 优先保留;
// - Xray info 级逐连接噪声 (dialing/sniffed/connection opened 等,
//   每连接 5 行上下) 不逐条显示, 只聚合计数;
// - 被限流/聚合的条数每 10 秒汇总一行, 风暴读成计数不冲掉原因。
public final class LogBus {
    public interface Listener { void onLog(String line); }

    private static final int MAX_LINES = 500;
    private static final long MAX_FILE_BYTES = 512 * 1024;
    private static final long KEEP_TAIL_BYTES = 256 * 1024;
    private static final int NORMAL_PER_SECOND = 3;
    private static final int PRIORITY_PER_SECOND = 5;
    private static final long SUMMARY_EVERY_MS = 10000;

    private static final List<String> LINES = new ArrayList<>();
    private static Listener listener;

    private static boolean initialized = false;
    private static File logFile;
    private static BufferedWriter writer;
    private static long fileBytes = 0;

    private static long windowStart = 0;
    private static int normalInWindow = 0;
    private static int priorityInWindow = 0;
    private static int heldNormal = 0;
    private static int heldPriority = 0;
    private static int heldNoise = 0;
    private static long lastSummary = 0;

    private LogBus() {}

    // 主进程启动时调用 (MainActivity/CoreService onCreate, 幂等):
    // 载入落盘日志尾部, 之后每行同步落盘。:tun 子进程直接跳过。
    public static void init(Context ctx) {
        List<String> emit = new ArrayList<>();
        Listener l;
        synchronized (LogBus.class) {
            if (initialized || ctx == null) return;
            if (isTunProcess()) return;
            initialized = true;
            try {
                logFile = new File(ctx.getFilesDir(), "tsuxray.log");
                boolean hadHistory = logFile.exists() && logFile.length() > 0;
                if (hadHistory && LINES.isEmpty()) {
                    for (String line : readTail(logFile)) {
                        LINES.add(line);
                        while (LINES.size() > MAX_LINES) LINES.remove(0);
                    }
                }
                fileBytes = logFile.exists() ? logFile.length() : 0;
                openWriterLocked();
                if (hadHistory) {
                    appendLocked(emit, stamp("—— 日志恢复: 以上为进程重启前的记录 ——"));
                }
            } catch (Exception ignored) {
                // 落盘失败不挡日志本身: 退回纯内存。
                writer = null;
            }
            l = listener;
        }
        if (l != null) {
            for (String s : emit) l.onLog(s);
        }
    }

    private static boolean isTunProcess() {
        try {
            String name;
            if (Build.VERSION.SDK_INT >= 28) {
                name = Application.getProcessName();
            } else {
                byte[] buf = new byte[256];
                try (java.io.FileInputStream in =
                             new java.io.FileInputStream("/proc/self/cmdline")) {
                    int n = in.read(buf);
                    name = n > 0 ? new String(buf, 0, n, StandardCharsets.UTF_8) : "";
                }
            }
            return name != null && name.contains(":tun");
        } catch (Exception e) {
            return false;
        }
    }

    // 读文件尾部 (最多 KEEP_TAIL_BYTES) 的完整行。
    private static List<String> readTail(File f) {
        List<String> out = new ArrayList<>();
        try (RandomAccessFile raf = new RandomAccessFile(f, "r")) {
            long len = raf.length();
            long from = Math.max(0, len - KEEP_TAIL_BYTES);
            raf.seek(from);
            byte[] buf = new byte[(int) (len - from)];
            raf.readFully(buf);
            String text = new String(buf, StandardCharsets.UTF_8);
            String[] parts = text.split("\n", -1);
            // from>0 时第一段可能是半行, 丢掉。
            for (int i = from > 0 ? 1 : 0; i < parts.length; i++) {
                String line = parts[i].replace("\r", "");
                if (!line.isEmpty()) out.add(line);
            }
        } catch (Exception ignored) {}
        return out;
    }

    private static void openWriterLocked() throws Exception {
        writer = new BufferedWriter(new OutputStreamWriter(
                new FileOutputStream(logFile, true), StandardCharsets.UTF_8));
    }

    // 文件超上限时滚动: 只留尾部 KEEP_TAIL_BYTES, 重写后继续追加。
    // 在锁内做, 512KB 量级偶尔一次, 不卡日志路径。
    private static void rotateLocked() {
        try {
            if (writer != null) writer.close();
            List<String> tail = readTail(logFile);
            long bytes = 0;
            try (BufferedWriter w = new BufferedWriter(new OutputStreamWriter(
                    new FileOutputStream(logFile, false), StandardCharsets.UTF_8))) {
                for (String line : tail) {
                    w.write(line);
                    w.write('\n');
                    bytes += line.getBytes(StandardCharsets.UTF_8).length + 1;
                }
            }
            fileBytes = bytes;
            openWriterLocked();
        } catch (Exception ignored) {
            writer = null;
        }
    }

    private static String stamp(String line) {
        return new SimpleDateFormat("HH:mm:ss", Locale.US).format(new Date())
                + " " + line;
    }

    public static synchronized void setListener(Listener l) { listener = l; }

    public static synchronized List<String> snapshot() { return new ArrayList<>(LINES); }

    // 连接行分类: 0=普通日志照常, 1=普通连接行限流, 2=异常连接行
    // 优先限流, 3=Xray 逐连接噪声只聚合计数。
    private static int classify(String line) {
        if (line == null) return 0;
        if (line.contains("[conn] 建立")) return 1;
        if (line.contains("[conn] 断开") || line.contains("[conn] 拨号失败")
                || line.contains("[conn] 拒绝")) return 2;
        if (line.contains("[conn]")) return 0; // 聚合汇总/panic 照常
        if (line.contains(" accepted ")
                && (line.contains("accepted tcp:") || line.contains("accepted udp:"))) {
            return 1;
        }
        if (line.contains(" rejected ")
                && (line.contains("rejected tcp:") || line.contains("rejected udp:"))) {
            return 2;
        }
        // Xray 连接失败/拒绝类 (info 级才有): 优先保留, 这是断联原因。
        if (line.contains("failed to process outbound traffic")
                || line.contains("failed to open connection")
                || line.contains("failed to dial")
                || line.contains("target blocked by a finalrule")
                || line.contains("closed blackholed connection")
                || line.contains("connection ends")) {
            return 2;
        }
        // Xray info/debug 逐连接噪声: 每连接数行, 只计数不显示。
        if ((line.contains("[Info]") || line.contains("[Debug]"))
                && (line.contains("Connect request to")
                || line.contains("sniffed domain")
                || line.contains("default route for")
                || line.contains("taking detour")
                || line.contains("dialing TCP to")
                || line.contains("dialing UDP to")
                || line.contains("connection opened to")
                || line.contains("CopyRawConn"))) {
            return 3;
        }
        return 0;
    }

    private static void appendLocked(List<String> emit, String stamped) {
        LINES.add(stamped);
        while (LINES.size() > MAX_LINES) LINES.remove(0);
        emit.add(stamped);
        if (writer != null) {
            try {
                writer.write(stamped);
                writer.write('\n');
                writer.flush(); // 进程随时可能被杀, 不攒缓冲
                fileBytes += stamped.getBytes(StandardCharsets.UTF_8).length + 1;
                if (fileBytes > MAX_FILE_BYTES) rotateLocked();
            } catch (Exception ignored) {
                writer = null;
            }
        }
    }

    private static void flushSummaryLocked(List<String> emit, long now) {
        int held = heldNormal + heldPriority + heldNoise;
        if (held == 0 || now - lastSummary < SUMMARY_EVERY_MS) return;
        appendLocked(emit, stamp("连接日志限流聚合: 省略普通连接 " + heldNormal
                + " 条, 异常连接 " + heldPriority + " 条, Xray 逐连接噪声 "
                + heldNoise + " 条"));
        heldNormal = 0;
        heldPriority = 0;
        heldNoise = 0;
        lastSummary = now;
    }

    public static void add(String line) {
        if (line == null || line.isEmpty()) return;
        List<String> emit = new ArrayList<>();
        Listener l;
        synchronized (LogBus.class) {
            long now = System.currentTimeMillis();
            if (lastSummary == 0) lastSummary = now;
            if (now - windowStart >= 1000) {
                windowStart = now;
                normalInWindow = 0;
                priorityInWindow = 0;
            }
            flushSummaryLocked(emit, now);
            int kind = classify(line);
            boolean allow;
            if (kind == 3) {
                heldNoise++;
                allow = false;
            } else if (kind == 1) {
                if (normalInWindow < NORMAL_PER_SECOND) {
                    normalInWindow++;
                    allow = true;
                } else {
                    heldNormal++;
                    allow = false;
                }
            } else if (kind == 2) {
                if (priorityInWindow < PRIORITY_PER_SECOND) {
                    priorityInWindow++;
                    allow = true;
                } else {
                    heldPriority++;
                    allow = false;
                }
            } else {
                allow = true;
            }
            if (allow) appendLocked(emit, stamp(line));
            l = listener;
        }
        if (l != null) {
            for (String s : emit) l.onLog(s);
        }
    }

    // 用户显式清空: 内存与落盘一起清。连接路径不要用它 (会抹掉
    // 上次断联证据), 那里只加分隔行。
    public static synchronized void clear() {
        LINES.clear();
        windowStart = 0;
        normalInWindow = 0;
        priorityInWindow = 0;
        heldNormal = 0;
        heldPriority = 0;
        heldNoise = 0;
        lastSummary = 0;
        if (logFile != null) {
            try {
                if (writer != null) writer.close();
                writer = null;
                new FileOutputStream(logFile, false).close();
                fileBytes = 0;
                if (initialized) openWriterLocked();
            } catch (Exception ignored) {
                writer = null;
            }
        }
    }
}
