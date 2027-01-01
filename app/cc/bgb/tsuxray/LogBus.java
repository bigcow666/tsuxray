package cc.bgb.tsuxray;

import android.app.Application;
import android.content.Context;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;

import java.io.BufferedWriter;
import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStreamWriter;
import java.io.RandomAccessFile;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.util.ArrayDeque;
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
    // 落盘批量: 普通行攒满 FLUSH_LINES 行或 FLUSH_EVERY_MS 毫秒才
    // writer.flush(), 不再每行同步刷盘; 异常/错误行立即 flush。
    // 内存与界面 emit 不受影响, 日志界面仍逐行实时; 进程被杀最多
    // 丢最后一批 (<=5 秒) 普通日志, 异常行不丢。
    private static final int FLUSH_LINES = 32;
    private static final long FLUSH_EVERY_MS = 5000;
    private static int pendingFlush = 0;
    private static boolean flushScheduled = false;
    private static final Handler FLUSH_HANDLER =
            new Handler(Looper.getMainLooper());
    private static final Runnable FLUSH_RUNNABLE = () -> {
        synchronized (LogBus.class) {
            flushScheduled = false;
            flushWriterLocked();
        }
    };

    private static final ArrayDeque<String> LINES = new ArrayDeque<>();
    private static Listener listener;

    private static boolean initialized = false;
    private static File logFile;
    private static BufferedWriter writer;
    private static long fileBytes = 0;

    // 空口版本不符 (310 换代): 核心只打英文 no protocol version,
    // 这里识别后置标志供主页显示中文状态, 日志补中文行 (60 秒节流,
    // 英文原文保留)。隧道建立/新连接/配置变更时清标志。
    public static volatile boolean versionMismatch = false;
    public static volatile String versionMismatchHint = "";
    public static volatile String versionMismatchShort = "";
    private static long lastMismatchHintAt = 0;

    private static long windowStart = 0;
    private static int normalInWindow = 0;
    private static int priorityInWindow = 0;
    private static int heldNormal = 0;
    private static int heldPriority = 0;
    private static int heldNoise = 0;
    private static int v6Conns = 0; // 期间 IPv6 连接数 (聚合行报)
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
                        // 旧版落盘行未脱敏, 载回内存先脱敏。
                        LINES.add(LogRedactor.redact(line));
                        while (LINES.size() > MAX_LINES) LINES.removeFirst();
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
            pendingFlush = 0;
            if (writer != null) writer.close();
            List<String> tail = readTail(logFile);
            long bytes = 0;
            try (BufferedWriter w = new BufferedWriter(new OutputStreamWriter(
                    new FileOutputStream(logFile, false), StandardCharsets.UTF_8))) {
                for (String line : tail) {
                    // 滚动重写顺带脱敏旧版未脱敏行。
                    line = LogRedactor.redact(line);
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

    private static final SimpleDateFormat STAMP_FMT =
            new SimpleDateFormat("HH:mm:ss", Locale.US);

    private static String stamp(String line) {
        // 墙钟 + 单调时钟 (elapsedRealtime 毫秒): 竞态验收按
        // 单调时间排序, 墙钟跳变/跨进程广播乱序可判读。
        // 格式器复用 (旧版每行 new 一个), 同步防多线程串格式。
        String time;
        synchronized (STAMP_FMT) { time = STAMP_FMT.format(new Date()); }
        return time + " [mono=" + SystemClock.elapsedRealtime() + "] " + line;
    }

    public static synchronized void setListener(Listener l) { listener = l; }

    public static synchronized List<String> snapshot() { return new ArrayList<>(LINES); }

    // 导出用完整日志: 落盘文件 (滚动 512KB, 含上次进程的)
    // 比内存 500 行全, 优先读文件; 先 flush 保证尾部不缺。
    // 文件不存在/为空时回退内存快照。
    public static synchronized String exportText() {
        flushWriterLocked();
        if (logFile != null && logFile.isFile() && logFile.length() > 0) {
            try {
                byte[] data = new byte[(int) logFile.length()];
                try (java.io.FileInputStream in =
                             new java.io.FileInputStream(logFile)) {
                    int off = 0;
                    int n;
                    while (off < data.length
                            && (n = in.read(data, off, data.length - off)) > 0) {
                        off += n;
                    }
                    // 导出再脱敏一遍: 文件里可能有旧版未脱敏行。
                    return LogRedactor.redact(new String(
                            data, 0, off, StandardCharsets.UTF_8));
                }
            } catch (Exception ignored) {}
        }
        StringBuilder sb = new StringBuilder();
        for (String line : LINES) sb.append(line).append('\n');
        return LogRedactor.redact(sb.toString());
    }

    // 连接行分类: 0=普通日志照常, 1=普通连接行限流, 2=异常连接行
    // 优先限流, 3=Xray 逐连接噪声只聚合计数。
    private static int classify(String line) {
        if (line == null) return 0;
        // 高频关路噪声先判, 不先扫十余个 contains。
        if (line.contains("closed while quiet")) return 3;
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

    // 目标是 IPv6 的连接行: [conn] 建立/断开/拨号失败 (集成核心)
    // 与 Xray accepted/rejected (普通节点)。目标含至少两个冒号的
    // 十六进制段即 v6 字面 (域名/IPv4 只有一个端口冒号)。
    static boolean isV6ConnLine(String line) {
        if (line == null) return false;
        boolean conn = line.contains("[conn] 建立")
                || line.contains("[conn] 断开")
                || line.contains("[conn] 拨号失败")
                || line.contains("accepted tcp:")
                || line.contains("accepted udp:")
                || line.contains("rejected tcp:")
                || line.contains("rejected udp:");
        if (!conn) return false;
        for (String tok : line.split("[\\s()]+")) {
            int colons = 0;
            for (int i = 0; i < tok.length(); i++) {
                if (tok.charAt(i) == ':') colons++;
            }
            // tcp:[v6]:443 / [v6]:443 / name 后的 [v6]:443 都 >=3 个冒号;
            // 裸 v6:port 也 >=3。IPv4/域名目标只有 1-2 个 (含 tcp: 前缀)。
            if (colons >= 3 && tok.matches(".*[0-9a-fA-F]*:[0-9a-fA-F]*:.*")) {
                return true;
            }
        }
        return false;
    }

    static String markV6(String line) {
        return isV6ConnLine(line) && !line.contains("[IPv6]")
                ? line + " [IPv6]" : line;
    }

    private static void flushWriterLocked() {
        if (writer == null || pendingFlush == 0) return;
        try {
            writer.flush();
        } catch (Exception ignored) {
            writer = null;
        }
        pendingFlush = 0;
        if (fileBytes > MAX_FILE_BYTES) rotateLocked();
    }

    private static void appendLocked(List<String> emit, String stamped) {
        appendLocked(emit, stamped, false);
    }

    private static void appendLocked(List<String> emit, String stamped,
                                     boolean urgent) {
        // 脱敏在落内存/落盘/上屏之前统一做 (分类与 IPv6 判定
        // 已在 add() 用原文完成): 节点名/地址、look 站点、
        // 连接域名/IP、分应用包名、密码/token 不进日志。
        stamped = LogRedactor.redact(stamped);
        LINES.add(stamped);
        while (LINES.size() > MAX_LINES) LINES.removeFirst();
        emit.add(stamped);
        if (writer != null) {
            try {
                writer.write(stamped);
                writer.write('\n');
                fileBytes += stamped.getBytes(StandardCharsets.UTF_8).length + 1;
                pendingFlush++;
                if (urgent || pendingFlush >= FLUSH_LINES) {
                    flushWriterLocked();
                } else if (!flushScheduled) {
                    flushScheduled = true;
                    FLUSH_HANDLER.postDelayed(FLUSH_RUNNABLE, FLUSH_EVERY_MS);
                }
            } catch (Exception ignored) {
                writer = null;
            }
        }
    }

    private static void flushSummaryLocked(List<String> emit, long now) {
        int held = heldNormal + heldPriority + heldNoise;
        if (held == 0 || now - lastSummary < SUMMARY_EVERY_MS) return;
        appendLocked(emit, stamp("连接日志限流聚合: 省略普通连接 " + heldNormal
                + " 条, 异常连接 " + heldPriority + " 条, 逐连接/关路噪声 "
                + heldNoise + " 条"
                + (v6Conns > 0 ? ", 期间 IPv6 连接 " + v6Conns + " 条" : "")));
        heldNormal = 0;
        heldPriority = 0;
        heldNoise = 0;
        v6Conns = 0;
        lastSummary = now;
    }

    // 解析 "peer speaks 1 to 1, this build 2 to 2" 判方向:
    // 对端上限 < 本机下限 = 服务端旧版; 对端下限 > 本机上限 =
    // 服务端新版。解析不出给通用提示。
    private static String mismatchHint(String line) {
        try {
            java.util.regex.Matcher m = java.util.regex.Pattern.compile(
                    "peer speaks (\\d+) to (\\d+), this build (\\d+) to (\\d+)")
                    .matcher(line);
            if (m.find()) {
                int peerLo = Integer.parseInt(m.group(1));
                int peerHi = Integer.parseInt(m.group(2));
                int myLo = Integer.parseInt(m.group(3));
                int myHi = Integer.parseInt(m.group(4));
                if (peerHi < myLo) {
                    return "服务端旧版 (空口 v" + peerHi + "), 本 App 空口 v"
                            + myLo + ": 旧服务端可连但速度/新功能需两端"
                            + "同升, 请把服务端同步升级到 " + Diagnostics.CORE_VERSION
                            + " (s.sh 一键更新)";
                }
                if (peerLo > myHi) {
                    return "服务端新版 (空口 v" + peerLo + "), 本 App 空口 v"
                            + myHi + ": 须升级 App, 或服务端切回旧档";
                }
            }
        } catch (Exception ignored) {}
        return "服务端与 App 空口版本不符 (本 App 核心 " + Diagnostics.CORE_VERSION + ","
                + " 旧服务端可连但速度/新功能需两端同升,"
                + " 请把服务端同步升级到 " + Diagnostics.CORE_VERSION + ")";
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
            boolean mismatch = line.contains("no protocol version in common");
            if (mismatch) {
                versionMismatch = true;
                versionMismatchHint = mismatchHint(line);
                versionMismatchShort = versionMismatchHint.startsWith("服务端旧版")
                        ? "版本不符·建议升服务端"
                        : versionMismatchHint.startsWith("服务端新版")
                        ? "版本不符·须升 App" : "版本不符";
            } else if (line.contains("tunnel up")
                    || line.contains("隧道已建立")
                    || line.contains("—— 新连接 ——")
                    || line.contains("配置变更")) {
                versionMismatch = false;
                versionMismatchHint = "";
                versionMismatchShort = "";
                lastMismatchHintAt = 0;
            }
            int kind = classify(line);
            boolean v6 = isV6ConnLine(line);
            if (v6 && (line.contains("[conn] 建立")
                    || line.contains(" accepted "))) v6Conns++;
            if (v6 && !line.contains("[IPv6]")) line = line + " [IPv6]";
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
            if (allow) {
                boolean urgent = kind == 2
                        || line.contains("panic") || line.contains("Exception")
                        || line.contains("失败") || line.contains("异常")
                        || line.contains("错误") || line.contains("拒绝")
                        || line.contains("断开") || line.contains("error");
                appendLocked(emit, stamp(line), urgent);
                if (mismatch && now - lastMismatchHintAt >= 60000) {
                    lastMismatchHintAt = now;
                    appendLocked(emit, stamp("版本不符: "
                            + versionMismatchHint), true);
                }
            }
            l = listener;
        }
        if (l != null) {
            for (String s : emit) l.onLog(s);
        }
    }

    // 用户显式清空: 内存与落盘一起清。连接路径不要用它 (会抹掉
    // 上次断联证据), 那里只加分隔行。
    public static synchronized void clear() {
        versionMismatch = false;
        versionMismatchHint = "";
        versionMismatchShort = "";
        lastMismatchHintAt = 0;
        LINES.clear();
        windowStart = 0;
        normalInWindow = 0;
        priorityInWindow = 0;
        heldNormal = 0;
        heldPriority = 0;
        heldNoise = 0;
        v6Conns = 0;
        lastSummary = 0;
        pendingFlush = 0;
        flushScheduled = false;
        FLUSH_HANDLER.removeCallbacks(FLUSH_RUNNABLE);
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
