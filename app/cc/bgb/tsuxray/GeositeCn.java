package cc.bgb.tsuxray;

import android.content.Context;

import java.io.BufferedWriter;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStreamWriter;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.StandardCopyOption;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.TreeSet;

/**
 * 从 geosite.dat 抽 cn 条目, 生成 yamabiko 集成模式智能 DNS 用的国内域名
 * 后缀文件 smart-domains.txt (每行一个域名后缀, 去重排序)。
 * Go 核心配置键 android.smart-domains 指向该文件路径;
 * 手动规则优先于它, 答案按 IP 校验学习 (中国 IP 直连、其余隧道)。
 *
 * geosite.dat 是 v2ray GeoSiteList protobuf:
 *   GeoSiteList { repeated GeoSite entry = 1 }
 *   GeoSite { string country_code = 1; repeated Domain domain = 2 }
 *   Domain { Type type = 1; string value = 2; repeated Attribute = 3 }
 *   Type: 0=plain(关键词) 1=regex 2=domain(后缀) 3=full(精确主机)
 * 只取 country_code=CN 的条目, 与现行 Xray 规则 geosite:cn 同口径
 * (带 @ads 等属性的域名也包含, 属性只在 geosite:cn@ads 时才过滤)。
 *
 * 后缀文件没有精确匹配标记: domain 型原样写入; full 型也写入
 * (该主机本身智能解析, 代价是其子域名也智能, 这批主机多为 NTP/API
 * 入口, 子域名同属一家服务, 可接受; 不写则整条丢失)。
 * plain/regex 型无法用后缀表达, 跳过并计数记日志。
 *
 * 解析/写入失败不崩、不动旧文件: 先写 .tmp 再原子改名, 条数异常
 * 少也视为文件损坏拒绝覆盖。
 */
public final class GeositeCn {
    public static final String OUTPUT_NAME = "smart-domains.txt";
    private static final String GEOSITE_NAME = "geosite.dat";
    // Loyalsoldier 的 CN 条目有六千多条; 远低于此说明文件截断/损坏。
    private static final int MIN_DOMAINS = 100;
    // 外国黑名单 (与 Go 核心 foreignSuffixes 同口径): 更新版
    // geosite:cn 会带 google/github 等外国域名 (中国镜像), 写进
    // smart 表会让智能 DNS 问国内解析并学直连 (github 直连事故)。
    // 生成时剔除; 旧文件含黑名单行时 ensure 强制重新生成。
    private static final String[] FOREIGN = {
            "google.com", "googleapis.com", "gstatic.com",
            "googlevideo.com", "googleusercontent.com",
            "googlesyndication.com", "doubleclick.net",
            "youtube.com", "ytimg.com", "facebook.com", "fbcdn.net",
            "instagram.com", "twitter.com", "telegram.org",
            "github.com", "githubusercontent.com", "githubassets.com",
            "github.io", "github.dev", "github.blog"};

    static boolean isForeign(String name) {
        for (String s = name; ; ) {
            for (String f : FOREIGN) if (f.equals(s)) return true;
            int dot = s.indexOf('.');
            if (dot < 0) return false;
            s = s.substring(dot + 1);
        }
    }

    private static final Object LOCK = new Object();
    private static boolean ensuring = false;

    private GeositeCn() {}

    public static final class Result {
        public final TreeSet<String> domains = new TreeSet<>();
        public int domainRules;    // type=2 原始条数
        public int fullRules;      // type=3 原始条数
        public int skippedPlain;   // type=0, 后缀文件表达不了
        public int skippedRegex;   // type=1, 同上
        public int skippedInvalid; // 值不像域名/未知 type
    }

    public static File outputFile(Context ctx) {
        return new File(ctx.getFilesDir(), OUTPUT_NAME);
    }

    /**
     * 启动时后台确保规则文件存在且不旧于 filesDir/geosite.dat
     * (首次启动生成; geodata 被替换后若没走更新回调也会补生成)。
     */
    public static void ensureAsync(Context ctx) {
        final Context app = ctx.getApplicationContext();
        synchronized (LOCK) {
            if (ensuring) return;
            ensuring = true;
        }
        new Thread(() -> {
            try {
                ensure(app);
            } finally {
                synchronized (LOCK) { ensuring = false; }
            }
        }, "geosite-cn").start();
    }

    /**
     * 同步版确保: 文件已存在且不旧于 geosite.dat 时直接返回,
     * 否则重新生成。集成模式写核心配置前可调用, 保证路径指向
     * 的文件真实存在 (生成失败时返回的路径可能仍不存在)。
     */
    public static File ensure(Context ctx) {
        synchronized (LOCK) {
            File out = outputFile(ctx);
            File dat = new File(ctx.getFilesDir(), GEOSITE_NAME);
            boolean fresh = out.isFile() && out.length() > 0
                    && (!dat.isFile()
                            || out.lastModified() >= dat.lastModified())
                    && !containsForeign(out);
            if (!fresh) regenerateLocked(ctx);
            return out;
        }
    }

    /**
     * 同步重新生成 (geodata 手动/自动更新成功后调用, 须在重启
     * 连接前完成, 故不在这里另开线程)。失败保留旧文件, 返回
     * 是否成功; 不抛异常。
     */
    public static boolean regenerate(Context ctx) {
        synchronized (LOCK) {
            return regenerateLocked(ctx);
        }
    }

    // 优先 filesDir/geosite.dat (更新后的版本), 没有或解析失败且
    // 无旧规则文件可用时, 再用 assets 内置版兜底。
    private static boolean regenerateLocked(Context ctx) {
        File dir = ctx.getFilesDir();
        File out = new File(dir, OUTPUT_NAME);
        File dat = new File(dir, GEOSITE_NAME);
        if (dat.isFile() && dat.length() > 0) {
            try (InputStream in = new FileInputStream(dat)) {
                logGenerated(generate(dir, in), "filesDir");
                return true;
            } catch (Exception e) {
                LogBus.add("直连域名规则生成失败 (filesDir/geosite.dat): "
                        + msg(e));
                if (out.isFile() && out.length() > 0) {
                    LogBus.add("保留旧 " + OUTPUT_NAME);
                    return false;
                }
                // 无旧文件: 落到 assets 兜底, 有总比没有强。
            }
        }
        try (InputStream in = ctx.getAssets().open(GEOSITE_NAME)) {
            logGenerated(generate(dir, in), "内置 assets");
            return true;
        } catch (Exception e) {
            LogBus.add("直连域名规则生成失败 (内置 geosite.dat): "
                    + msg(e) + (out.isFile() && out.length() > 0
                            ? ", 保留旧 " + OUTPUT_NAME
                            : ", 尚无可用 " + OUTPUT_NAME));
            return false;
        }
    }

    private static void logGenerated(Result r, String source) {
        StringBuilder s = new StringBuilder("直连域名规则已生成: ")
                .append(OUTPUT_NAME).append(' ')
                .append(r.domains.size()).append(" 条 (geosite:cn, 来源 ")
                .append(source);
        if (r.skippedRegex > 0) {
            s.append(", 跳过 regex ").append(r.skippedRegex).append(" 条");
        }
        if (r.skippedPlain > 0) {
            s.append(", 跳过关键词 ").append(r.skippedPlain).append(" 条");
        }
        if (r.skippedInvalid > 0) {
            s.append(", 跳过无效 ").append(r.skippedInvalid).append(" 条");
        }
        LogBus.add(s.append(')').toString());
    }

    private static String msg(Exception e) {
        String m = e.getMessage();
        return m == null || m.isEmpty()
                ? e.getClass().getSimpleName() : m;
    }

    /**
     * 解析 geosite 并原子写入 dir/smart-domains.txt。
     * 条数过少或解析出错时抛 IOException 且不动旧文件。
     * 调用方负责关闭 in。
     */
    // 旧版生成的 smart 表可能含外国黑名单行 (github 等), 时间戳
    // 看着新也不能用, 须重新生成剔除。
    private static boolean containsForeign(File out) {
        try {
            String text = new String(Files.readAllBytes(out.toPath()),
                    StandardCharsets.UTF_8);
            for (String line : text.split("\n")) {
                if (isForeign(line.trim().toLowerCase(Locale.ROOT))) {
                    return true;
                }
            }
        } catch (Exception ignored) {
            return true; // 读不了就重新生成
        }
        return false;
    }

    static Result generate(File dir, InputStream in) throws IOException {
        Result r = parse(in);
        r.domains.removeIf(GeositeCn::isForeign);
        // 保底: 小米安装器/系统服务域名, geodata 更新丢条目也不丢
        for (String d : new String[]{"miui.com", "xiaomi.com",
                "xiaomi.net", "mi.com"}) r.domains.add(d);
        if (r.domains.size() < MIN_DOMAINS) {
            throw new IOException("geosite cn 域名仅 "
                    + r.domains.size() + " 条, 疑似文件损坏");
        }
        synchronized (LOCK) {
            File tmp = new File(dir, OUTPUT_NAME + ".tmp");
            try {
                try (BufferedWriter w = new BufferedWriter(
                        new OutputStreamWriter(new FileOutputStream(tmp),
                                StandardCharsets.UTF_8))) {
                    for (String d : r.domains) {
                        w.write(d);
                        w.write('\n');
                    }
                }
                File dest = new File(dir, OUTPUT_NAME);
                try {
                    Files.move(tmp.toPath(), dest.toPath(),
                            StandardCopyOption.ATOMIC_MOVE,
                            StandardCopyOption.REPLACE_EXISTING);
                } catch (Exception e) {
                    Files.move(tmp.toPath(), dest.toPath(),
                            StandardCopyOption.REPLACE_EXISTING);
                }
            } catch (IOException | RuntimeException e) {
                tmp.delete();
                throw e;
            }
        }
        return r;
    }

    /** 只解 CN 条目, 其余条目按长度跳过, 不逐条解码。 */
    static Result parse(InputStream in) throws IOException {
        byte[] data = readAll(in);
        Result r = new Result();
        Reader top = new Reader(data, 0, data.length);
        while (top.pos < top.end) {
            long tag = top.readVarint();
            int field = (int) (tag >>> 3);
            int wire = (int) (tag & 7);
            if (field == 1 && wire == 2) {
                int len = top.readLength();
                parseEntry(new Reader(data, top.pos, top.pos + len), r);
                top.pos += len;
            } else {
                top.skip(wire);
            }
        }
        return r;
    }

    private static void parseEntry(Reader e, Result r) throws IOException {
        String code = null;
        // domain 子消息先记字节范围, 确认是 CN 条目后再逐条解
        // (country_code 字段顺序不保证在 domain 之前)。
        List<int[]> domainRanges = new ArrayList<>();
        while (e.pos < e.end) {
            long tag = e.readVarint();
            int field = (int) (tag >>> 3);
            int wire = (int) (tag & 7);
            if (field == 1 && wire == 2) {
                code = e.readString();
            } else if (field == 2 && wire == 2) {
                int len = e.readLength();
                domainRanges.add(new int[]{e.pos, e.pos + len});
                e.pos += len;
            } else {
                e.skip(wire);
            }
        }
        if (!"CN".equalsIgnoreCase(code)) return;
        for (int[] range : domainRanges) {
            parseDomain(new Reader(e.data, range[0], range[1]), r);
        }
    }

    private static void parseDomain(Reader d, Result r) throws IOException {
        int type = 0; // proto3 缺省值即 plain
        String value = null;
        while (d.pos < d.end) {
            long tag = d.readVarint();
            int field = (int) (tag >>> 3);
            int wire = (int) (tag & 7);
            if (field == 1 && wire == 0) {
                type = (int) d.readVarint();
            } else if (field == 2 && wire == 2) {
                value = d.readString();
            } else {
                d.skip(wire); // attribute 等一概跳过
            }
        }
        switch (type) {
            case 2:
                r.domainRules++;
                addDomain(r, value);
                break;
            case 3:
                r.fullRules++;
                addDomain(r, value);
                break;
            case 0:
                r.skippedPlain++;
                break;
            case 1:
                r.skippedRegex++;
                break;
            default:
                r.skippedInvalid++;
                break;
        }
    }

    private static void addDomain(Result r, String value) {
        if (value == null) {
            r.skippedInvalid++;
            return;
        }
        String v = value.trim().toLowerCase(Locale.ROOT);
        if (v.startsWith("*.")) v = v.substring(2);
        while (v.startsWith(".")) v = v.substring(1);
        while (v.endsWith(".")) v = v.substring(0, v.length() - 1);
        if (v.isEmpty() || v.contains("..")
                || v.startsWith("-") || v.endsWith("-")) {
            r.skippedInvalid++;
            return;
        }
        for (int i = 0; i < v.length(); i++) {
            char c = v.charAt(i);
            boolean ok = (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
                    || c == '-' || c == '.' || c == '_';
            if (!ok) {
                r.skippedInvalid++;
                return;
            }
        }
        r.domains.add(v);
    }

    private static byte[] readAll(InputStream in) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream(1 << 20);
        byte[] buf = new byte[65536];
        int n;
        while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
        return out.toByteArray();
    }

    /** 带边界检查的 protobuf 字节读取器, 截断/坏数据直接抛错。 */
    private static final class Reader {
        final byte[] data;
        int pos;
        final int end;

        Reader(byte[] data, int pos, int end) {
            this.data = data;
            this.pos = pos;
            this.end = end;
        }

        long readVarint() throws IOException {
            long result = 0;
            for (int shift = 0; shift < 64; shift += 7) {
                if (pos >= end) throw new IOException("geosite.dat 截断");
                int b = data[pos++] & 0xFF;
                result |= (long) (b & 0x7F) << shift;
                if ((b & 0x80) == 0) return result;
            }
            throw new IOException("geosite.dat varint 过长");
        }

        int readLength() throws IOException {
            long len = readVarint();
            if (len < 0 || len > end - pos) {
                throw new IOException("geosite.dat 长度越界");
            }
            return (int) len;
        }

        String readString() throws IOException {
            int len = readLength();
            String s = new String(data, pos, len, StandardCharsets.UTF_8);
            pos += len;
            return s;
        }

        void skip(int wire) throws IOException {
            switch (wire) {
                case 0:
                    readVarint();
                    break;
                case 1:
                    skipBytes(8);
                    break;
                case 2:
                    skipBytes(readLength());
                    break;
                case 5:
                    skipBytes(4);
                    break;
                default:
                    throw new IOException("geosite.dat 未知 wire type "
                            + wire);
            }
        }

        private void skipBytes(int n) throws IOException {
            if (n > end - pos) throw new IOException("geosite.dat 截断");
            pos += n;
        }
    }
}
