package cc.bgb.tsuxray;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

// via (官方加密链中转) 的纯逻辑层: TOML 值解码与落盘配置守卫。
// 不依赖 Android/JSON, JVM 可直接单测。核心 conf 解析器口径:
// 双引号字符串走 Go strconv.Unquote 转义, 裸 token 原样,
// transport/look 再 TrimSpace+ToLower。App 侧判定必须同口径,
// 否则 transport="AUTO" / "\u0061uto" / 裸 AUTO 能绕过守卫
// 而核心照样认成 auto。
final class ViaGuard {
    private ViaGuard() {}

    // 节能合并包: 直连集成隧道 TUN MTU 9000 (establish/核心
    // tun-mtu/gVisor 同值; 线上 wire mtu 仍 1452 不变, 外层
    // UDP 仍约 1400)。via 保持正式版 viaTunMtu (默认 1343,
    // 跟自定义 mtu), 不跟直连放大。establish 被 OEM 拒时
    // 单次回退 FALLBACK_TUN_MTU 并同步改核心 tun-mtu。
    // paths 不强制, 保持节点设置/正式版默认。
    static final int TUN_MTU = 9000;
    static final int FALLBACK_TUN_MTU = 1380;

    // 顶层键强制改写/插入 (文件头插入在顶层区)。
    static String forceTopKey(String config, String key, int value) {
        if (topValue(config, key) == null)
            return key + " = " + value + "\n" + config;
        return rewriteTopKeyRaw(config, key, String.valueOf(value));
    }

    // 去行尾 # 注释 (引号内 # 不算, 转义引号不切换状态), 同核心。
    static String stripComment(String s) {
        boolean inQuote = false;
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '"') {
                if (isEscaped(s, i)) continue;
                inQuote = !inQuote;
            } else if (c == '#' && !inQuote) {
                return s.substring(0, i);
            }
        }
        return s;
    }

    private static boolean isEscaped(String s, int i) {
        int n = 0;
        for (i--; i >= 0 && s.charAt(i) == '\\'; i--) n++;
        return n % 2 == 1;
    }

    // 解码一个 TOML 值 (已去注释): 双引号串按 Go 转义解码并
    // 保真 (首尾空格不 trim), 裸 token trim 后原样。
    // 格式坏 (引号未闭合/转义非法/引号后有垃圾) 返回 null。
    static String decodeValue(String raw) {
        if (raw == null) return null;
        String v = stripComment(raw).trim();
        if (v.isEmpty()) return "";
        if (v.charAt(0) != '"') return v;
        if (v.length() < 2 || v.charAt(v.length() - 1) != '"'
                || isEscaped(v, v.length() - 1)) return null;
        StringBuilder sb = new StringBuilder();
        int end = v.length() - 1;
        for (int i = 1; i < end; i++) {
            char c = v.charAt(i);
            if (c == '"') return null; // 未转义引号出现在中间
            if (c != '\\') { sb.append(c); continue; }
            if (++i >= end) return null;
            char e = v.charAt(i);
            switch (e) {
                case 'a': sb.append('\u0007'); break;
                case 'b': sb.append('\b'); break;
                case 'f': sb.append('\f'); break;
                case 'n': sb.append('\n'); break;
                case 'r': sb.append('\r'); break;
                case 't': sb.append('\t'); break;
                case 'v': sb.append('\u000B'); break;
                case '\\': sb.append('\\'); break;
                case '\'': sb.append('\''); break;
                case '"': sb.append('"'); break;
                case 'x': case 'u': case 'U': {
                    int digits = e == 'x' ? 2 : e == 'u' ? 4 : 8;
                    if (i + digits >= end + 1) return null;
                    int cp;
                    try {
                        cp = Integer.parseInt(
                                v.substring(i + 1, i + 1 + digits), 16);
                    } catch (Exception ex) { return null; }
                    if (cp > 0x10FFFF
                            || (cp >= 0xD800 && cp <= 0xDFFF))
                        return null;
                    sb.appendCodePoint(cp);
                    i += digits;
                    break;
                }
                default: {
                    // Go 八进制转义 \ooo (恰 3 位, 值 <=255)。
                    if (e >= '0' && e <= '7' && i + 2 < end) {
                        int cp;
                        try {
                            cp = Integer.parseInt(
                                    v.substring(i, i + 3), 8);
                        } catch (Exception ex) { return null; }
                        if (cp > 255) return null;
                        sb.append((char) cp);
                        i += 2;
                    } else return null;
                }
            }
        }
        return sb.toString();
    }

    // 段头行 -> 段名, 不是段头返回 null (同 MainActivity 口径)。
    static String sectionName(String line) {
        String t = line.trim();
        if (!t.startsWith("[")) return null;
        int close = t.indexOf(']');
        if (close < 0) return null;
        String rest = t.substring(close + 1).trim();
        if (!rest.isEmpty() && !rest.startsWith("#")) return null;
        String name = t.substring(1, close).trim();
        return name.isEmpty() || name.contains("=") ? null : name;
    }

    private static int bracketDelta(String line) {
        int d = 0;
        boolean inStr = false;
        for (int i = 0; i < line.length(); i++) {
            char c = line.charAt(i);
            if (c == '"' && !isEscaped(line, i)) inStr = !inStr;
            else if (!inStr && c == '#') break;
            else if (!inStr && c == '[') d++;
            else if (!inStr && c == ']') d--;
        }
        return d;
    }

    // 顶层 (无段) 某键的全部值 (解码后, 保真), 按出现顺序。
    // 段内同名键不算 (核心按 section.key 区分)。
    static List<String> topValues(String toml, String key) {
        List<String> out = new ArrayList<>();
        if (toml == null) return out;
        String section = "";
        int depth = 0;
        for (String raw : toml.split("\n", -1)) {
            String line = raw.trim();
            if (depth > 0) {
                depth += bracketDelta(line);
                continue;
            }
            if (line.isEmpty() || line.startsWith("#")) continue;
            String sec = sectionName(line);
            if (sec != null) { section = sec; continue; }
            int eq = line.indexOf('=');
            if (eq < 0) continue;
            depth = Math.max(0, bracketDelta(line.substring(eq + 1)));
            if (!section.isEmpty()) continue;
            if (!line.substring(0, eq).trim().equals(key)) continue;
            String v = decodeValue(line.substring(eq + 1));
            out.add(v == null ? "\0bad" : v);
        }
        return out;
    }

    // 顶层某键最后一遍的值 (解码保真), 无则 null。
    static String topValue(String toml, String key) {
        List<String> vs = topValues(toml, key);
        return vs.isEmpty() ? null : vs.get(vs.size() - 1);
    }

    // transport 归一 (核心口径): trim+小写, faketcp 安卓转 tcp,
    // faketcp-auto 转 auto。其余原样小写返回 (含非法值)。
    static String normalizeTransport(String raw) {
        if (raw == null) return "";
        String t = raw.trim().toLowerCase(Locale.ROOT);
        if ("faketcp".equals(t)) return "tcp";
        if ("faketcp-auto".equals(t)) return "auto";
        return t;
    }

    static boolean isKnownTransport(String raw) {
        if (raw == null) return false;
        String t = raw.trim().toLowerCase(Locale.ROOT);
        return "udp".equals(t) || "tcp".equals(t) || "auto".equals(t)
                || "faketcp".equals(t) || "faketcp-auto".equals(t);
    }

    // via 时 TUN MTU 跟自定义 mtu 走 (官方 CarriedSizes):
    // tun = mtu - 109 (默认 mtu 1452 -> 1343)。mtu 缺失/坏值/
    // 非正按官方默认 1452; 结果钳到可 establish 的范围。
    static int viaTunMtu(String mtuRaw) {
        int mtu = 1452;
        if (mtuRaw != null) {
            try {
                int v = Integer.parseInt(mtuRaw.trim());
                if (v > 0) mtu = v;
            } catch (Exception ignored) {}
        }
        return Math.max(128, Math.min(65535, mtu - 109));
    }

    // 删顶层某键的全部行 (段内同名不动), 其余原样。
    static String stripTopKey(String toml, String key) {
        if (toml == null || toml.isEmpty()) return toml == null ? "" : toml;
        StringBuilder sb = new StringBuilder();
        String section = "";
        int depth = 0;
        boolean dropping = false;
        for (String raw : toml.split("\n", -1)) {
            String line = raw.trim();
            if (depth > 0) {
                depth += bracketDelta(line);
                if (!dropping) sb.append(raw).append('\n');
                if (depth <= 0) dropping = false;
                continue;
            }
            String sec = sectionName(line);
            if (sec != null) {
                section = sec;
                sb.append(raw).append('\n');
                continue;
            }
            int eq = line.indexOf('=');
            boolean hit = section.isEmpty() && eq > 0
                    && line.substring(0, eq).trim().equals(key)
                    && !line.startsWith("#");
            depth = eq >= 0
                    ? Math.max(0, bracketDelta(line.substring(eq + 1))) : 0;
            dropping = hit && depth > 0;
            if (!hit) sb.append(raw).append('\n');
            if (depth <= 0) dropping = false;
        }
        return sb.toString();
    }

    // 顶层某键改写成 canonical 值: 已有行原地换成一行
    // key = "value" (多遍只留一遍), 没有则不加 (调用方决定)。
    static String rewriteTopKey(String toml, String key, String value) {
        return rewriteTopKeyRaw(toml, key, "\"" + value + "\"");
    }

    static String rewriteTopKeyRaw(String toml, String key,
                                   String rawValue) {
        if (toml == null) return "";
        StringBuilder sb = new StringBuilder();
        String section = "";
        int depth = 0;
        boolean done = false;
        boolean dropping = false;
        for (String raw : toml.split("\n", -1)) {
            String line = raw.trim();
            if (depth > 0) {
                depth += bracketDelta(line);
                if (!dropping) sb.append(raw).append('\n');
                if (depth <= 0) dropping = false;
                continue;
            }
            String sec = sectionName(line);
            if (sec != null) {
                section = sec;
                sb.append(raw).append('\n');
                continue;
            }
            int eq = line.indexOf('=');
            boolean hit = section.isEmpty() && eq > 0
                    && line.substring(0, eq).trim().equals(key)
                    && !line.startsWith("#");
            depth = eq >= 0
                    ? Math.max(0, bracketDelta(line.substring(eq + 1))) : 0;
            dropping = hit && depth > 0;
            if (hit) {
                if (!done) {
                    sb.append(key).append(" = ").append(rawValue)
                            .append("\n");
                    done = true;
                }
            } else {
                sb.append(raw).append('\n');
            }
            if (depth <= 0) dropping = false;
        }
        return sb.toString();
    }

    static final class GuardResult {
        String config;   // 守卫后配置 (tun-mtu 已改写)
        int tunMtu;      // establish 应使用的 MTU
        String error;    // 非空 = 拒绝启动的原因 (人话)
        boolean via;
        String origTunMtu; // 落盘原值 (日志报覆盖, 可空)
    }

    // 落盘配置守卫: 开机自启/被杀恢复直接复用 config.toml,
    // 不经 MainActivity 写配置路径, 必须在这里再过一遍:
    // via 非空只能 UDP (大小写/转义/裸值归一后判), TLS 伪装
    // 与 via 不共存。直连 tun-mtu 强制 9000 (旧落盘 1380 与
    // 粘贴值都不生效, 原值记下供日志报覆盖); via 时 tun-mtu
    // 按 mtu 改写 (正式版口径)。
    static GuardResult guardConfig(String config) {
        GuardResult r = new GuardResult();
        r.config = config == null ? "" : config;
        r.origTunMtu = topValue(r.config, "tun-mtu");
        String via = null;
        for (String v : topValues(r.config, "via-password")) {
            if (!v.isEmpty()) via = v;
        }
        r.via = via != null;
        if (!r.via) {
            r.tunMtu = TUN_MTU;
            r.config = forceTopKey(r.config, "tun-mtu", TUN_MTU);
            return r;
        }
        String lookRaw = topValue(r.config, "look");
        String look = lookRaw == null ? ""
                : lookRaw.trim().toLowerCase(Locale.ROOT);
        if ("tls".equals(look)) {
            r.error = "官方加密链中转 (via) 不能配 TLS 伪装: "
                    + "TLS 伪装须 TCP 传输, 链只能走 UDP; "
                    + "请打开 TsuXray 把伪装改 Chrome QUIC/obfs/关闭"
                    + "且传输改 UDP 后再连接";
            return r;
        }
        List<String> transports = topValues(r.config, "transport");
        String eff = transports.isEmpty() ? "udp"
                : normalizeTransport(transports.get(transports.size() - 1));
        for (String t : transports) {
            if (!"udp".equals(normalizeTransport(t))) {
                eff = normalizeTransport(t);
                break;
            }
        }
        if (!"udp".equals(eff)) {
            r.error = "官方加密链中转 (via) 只能配 UDP 传输, "
                    + "落盘配置生效 transport=" + eff
                    + "; 已拒绝自启/恢复启动, 请打开 TsuXray "
                    + "把传输改 UDP 后再连接";
            return r;
        }
        r.tunMtu = viaTunMtu(topValue(r.config, "mtu"));
        String fixed;
        if (topValue(r.config, "tun-mtu") == null) {
            // 无 tun-mtu 行: 插到文件头 (顶层区), 核心与
            // establish 同值。
            fixed = "tun-mtu = " + r.tunMtu + "\n" + r.config;
        } else {
            fixed = rewriteTopKeyRaw(r.config, "tun-mtu",
                    String.valueOf(r.tunMtu));
        }
        r.config = fixed;
        return r;
    }
}
