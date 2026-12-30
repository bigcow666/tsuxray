package cc.bgb.tsuxray;

import java.io.File;
import java.io.FileInputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ConcurrentHashMap;

// 下载版 TUN 集成核心 (.so) 新能力门控的唯一判定处, MainActivity /
// CoreService / TunService 共用, 三处口径不许各写一份漂移。
//
// 新能力 = 核心认识 android.mode (安卓集成配置) 与 control-token
// (control 鉴权) 两个键。判定: 文件是 ELF 且字节里同时含
// "android.mode" 与 "control-token" 两个标记串才算具备; 缺任一
// (旧下载核心两者皆无)、非 ELF 的伪造文件、文件不存在/读不出
// 一律判不具备, 上层强制切回内置核心并删除旧入口文件。
// 只含单个标记不算: 半新核心写了它不认识的键可能起不来, 且
// control 无鉴权的老问题还在, 不放行。
final class CoreCapability {
    private CoreCapability() {}

    static final byte[] MARKER_ANDROID =
            "android.mode".getBytes(StandardCharsets.US_ASCII);
    static final byte[] MARKER_TOKEN =
            "control-token".getBytes(StandardCharsets.US_ASCII);
    // 分块扫描块大小; 块间保留 max(标记长)-1 字节重叠, 标记
    // 正好跨块边界也不会漏检。
    static final int CHUNK = 65536;
    private static final int OVERLAP =
            Math.max(MARKER_ANDROID.length, MARKER_TOKEN.length) - 1;

    // 判定缓存: 键 = 绝对路径 + 大小 + mtime。核心列表/设置页
    // 刷新会反复判定同一批已下载核心, 不缓存就是每次重扫十几 MB。
    // 文件被同名覆盖时大小/mtime 任一变化即失效重扫; 两者都
    // 恰好不变的覆盖 (极罕见) 会沿用旧判定, 重启进程即清。
    private static final ConcurrentHashMap<String, Boolean> CACHE =
            new ConcurrentHashMap<>();

    static boolean hasNewCapability(File f) {
        if (f == null || !f.isFile() || f.length() <= 0) return false;
        String key = f.getAbsolutePath() + "|" + f.length()
                + "|" + f.lastModified();
        Boolean cached = CACHE.get(key);
        if (cached != null) return cached;
        Boolean result;
        try (InputStream in = new FileInputStream(f)) {
            result = scan(in, CHUNK);
        } catch (Exception e) {
            // 读不出按不具备处理 (强制内置是安全侧), 但不进缓存:
            // 临时读失败不该把判定钉死到文件变化为止。
            return false;
        }
        if (CACHE.size() > 64) CACHE.clear();
        CACHE.put(key, result);
        return result;
    }

    // 流式扫描: 先验 ELF 魔数 (伪造的文本/任意文件即使塞了两个
    // 标记串也不算核心), 再分块找双标记, 找到齐了立即返回
    // 不扫完整个文件。包内可见供测试用小块大小验跨界。
    static boolean scan(InputStream in, int chunkSize) throws Exception {
        byte[] header = new byte[4];
        int got = 0;
        while (got < header.length) {
            int n = in.read(header, got, header.length - got);
            if (n < 0) return false;
            got += n;
        }
        if (header[0] != 0x7f || header[1] != 'E'
                || header[2] != 'L' || header[3] != 'F') {
            return false;
        }
        boolean foundAndroid = false;
        boolean foundToken = false;
        byte[] carry = header;
        byte[] buf = new byte[Math.max(1, chunkSize)];
        int n;
        while ((n = in.read(buf)) >= 0) {
            if (n == 0) continue;
            byte[] window = new byte[carry.length + n];
            System.arraycopy(carry, 0, window, 0, carry.length);
            System.arraycopy(buf, 0, window, carry.length, n);
            if (!foundAndroid) foundAndroid = contains(window, MARKER_ANDROID);
            if (!foundToken) foundToken = contains(window, MARKER_TOKEN);
            if (foundAndroid && foundToken) return true;
            int keep = Math.min(OVERLAP, window.length);
            carry = new byte[keep];
            System.arraycopy(window, window.length - keep, carry, 0, keep);
        }
        // 文件只有 ELF 头后紧跟标记、且总长不足一块时, 上面循环
        // 已把 carry+尾块拼窗查过; 这里只剩 header 本身不可能含标记。
        return foundAndroid && foundToken;
    }

    private static boolean contains(byte[] hay, byte[] needle) {
        outer:
        for (int i = 0; i + needle.length <= hay.length; i++) {
            if (hay[i] != needle[0]) continue;
            for (int j = 1; j < needle.length; j++) {
                if (hay[i + j] != needle[j]) continue outer;
            }
            return true;
        }
        return false;
    }

    // 门控决策 (纯函数, 三处生效点与测试共用): 选中 builtin 原样
    // 返回; 选中下载核心且具备新能力原样返回; 其余 (过旧/缺失/
    // 伪造) 一律回 "builtin"。只做决策不写 prefs、不删文件,
    // 落盘与提示由调用方按所在进程的方式做。
    static String effectiveSelection(File coresDir, String selected) {
        if (selected == null || selected.isEmpty()
                || "builtin".equals(selected)) {
            return "builtin";
        }
        File f = new File(coresDir, "gojni-" + selected);
        return hasNewCapability(f) ? selected : "builtin";
    }

    // 删除 coresDir 下全部不具备新能力的 gojni 入口文件,
    // 返回删掉的名字。只删 gojni-* 普通文件, 不碰 xray/内置/
    // 临时文件; 具备双标记的新下载核心保留。删除失败的名字
    // 不返回 (调用方仍按门控切内置, 下次生效点再删)。
    static java.util.List<String> deleteOutdated(File coresDir) {
        java.util.List<String> deleted = new java.util.ArrayList<>();
        if (coresDir == null) return deleted;
        File[] files = coresDir.listFiles();
        if (files == null) return deleted;
        for (File f : files) {
            String n = f.getName();
            if (!n.startsWith("gojni-") || !f.isFile()) continue;
            if (hasNewCapability(f)) continue;
            if (f.delete()) {
                CACHE.keySet().removeIf(k -> k.startsWith(
                        f.getAbsolutePath() + "|"));
                deleted.add(n.substring("gojni-".length()));
            }
        }
        return deleted;
    }

    // GitHub 已知旧 release 过滤: 双标记能力 2026-12-18 下午
    // 才有, 但同日上午定时构建的 89c9a6e 也是旧核心无双标记,
    // 只按日期 <20261218 拦不住它。故精确黑名单已知旧 tag
    // (89c9a6e 及更早已知 f6acd03) + 日期早于 20261218 全拦;
    // 同日新版 d93d9f7 与未来新版不误杀, 放行展示, 下载后
    // 仍按双标记验, 不合格删文件不进连接 (纵深)。
    private static final java.util.Set<String> KNOWN_OLD_TAGS =
            new java.util.HashSet<>(java.util.Arrays.asList(
                    "android-20261218-89c9a6e",
                    "android-20261217-f6acd03"));

    static boolean isKnownOldReleaseTag(String tag) {
        if (tag == null) return false;
        String t = tag.trim();
        if (KNOWN_OLD_TAGS.contains(t)) return true;
        java.util.regex.Matcher m = java.util.regex.Pattern
                .compile("^android-([0-9]{8})(?:-|$)")
                .matcher(t);
        if (!m.find()) return false;
        return m.group(1).compareTo("20261218") < 0;
    }

    // 已下载核心是否过旧失效 (列表标注/设置页提示过滤共用)。
    // 未下载返回 false: 没下载的 release 无法判定, 不乱标。
    static boolean isDownloadedOutdated(File coresDir, String name) {
        if (name == null || "builtin".equals(name)) return false;
        File f = new File(coresDir, "gojni-" + name);
        return f.isFile() && !hasNewCapability(f);
    }

    // 核心列表行状态文案: 已下载过旧本应已被删除, 竞态残留行也只报已切内置 (哪怕 prefs 残留
    // 它是当前选中, 门控切走前也不许显示"当前使用"误导);
    // 未下载只报可下载, 不判定新旧。
    static String gojniRowState(boolean current, boolean downloaded,
                                boolean capable) {
        if (downloaded && !capable) return "已自动切换至内置核心";
        if (current) return "当前使用";
        if (downloaded) return "已下载 · 点此切换";
        return "⬇ 点此下载";
    }

    // control-token 是否可写进配置: 内置恒可写; 下载核心具备
    // 新能力才写 (它认识该键并校验 Bearer), 过旧核心不写
    // (不认识的键可能起不来), 且过旧核心本就被门控切走,
    // 这里只是纵深兜底。
    static boolean shouldWriteControlToken(File coresDir, String selected) {
        if (selected == null || selected.isEmpty()
                || "builtin".equals(selected)) {
            return true;
        }
        return hasNewCapability(new File(coresDir, "gojni-" + selected));
    }
}
