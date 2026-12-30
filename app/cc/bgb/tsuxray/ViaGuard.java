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

    // 直连集成隧道 TUN MTU 用官方 1380 (establish/核心
    // tun-mtu/gVisor 同值; 官方 tsubasa-tun -tun-mtu 默认
    // 1380)。via 保持 viaTunMtu (默认 1343, 跟自定义 mtu)。
    // paths 不强制, 保持节点设置/正式版默认。
    static final int TUN_MTU = 9000; // 3878: restore 3872-proven clone/main value (official 1380 labelled deviation)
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

    // transport 归一: tcp/auto 是 312 已删 TCP 通道迁移 udp;
    // udp/faketcp/faketcp-auto 原样。其余原样小写 (非法由校验拦)。
    static String normalizeTransport(String raw) {
        if (raw == null) return "";
        String t = raw.trim().toLowerCase(Locale.ROOT);
        if ("tcp".equals(t) || "auto".equals(t)) return "udp";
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

static void validateLookTransport(String look, String transport)
        throws Exception {
    String l = look == null ? ""
            : look.trim().toLowerCase(Locale.ROOT);
    String t = transport == null ? "udp"
            : transport.trim().toLowerCase(Locale.ROOT);
    if (l.isEmpty() || "none".equals(l)) return;
    if ("tls".equals(l) && !"faketcp".equals(t))
        throw new Exception("TLS 伪装只配 fake-TCP 传输, 当前 "
                + t + "; 请改传输为 fake-TCP (需 root) 或改伪装");
    if ("quic".equals(l) && !"udp".equals(t)
            && !"faketcp-auto".equals(t))
        throw new Exception("QUIC 伪装只配 UDP/fake-TCP 自动, 当前 "
                + t + "; 请改传输或改伪装为 TLS");
    if (!"tls".equals(l) && !"quic".equals(l))
        throw new Exception("look 只支持 quic/tls, 当前 " + l);
}

// 313.33 官方建议: look-name 若是 google/youtube/facebook
// (www. 前缀同) 宜换, 部分网络拦这些名字会全停 3 分钟;
// 官方只建议不禁止, App 只提醒不拦截 (li 定), 填了照常开。
// 去掉 [obfs] 段里 prefix = "tls" 一行 (313.33 迁移)。
static String stripObfsPrefixTls(String config) {
    if (config == null || config.isEmpty()) return config;
    StringBuilder sb = new StringBuilder();
    String section = "";
    for (String raw : config.split("\n", -1)) {
        String line = raw.trim();
        if (line.startsWith("[") && line.endsWith("]"))
            section = line.substring(1, line.length() - 1).trim();
        int eq = line.indexOf('=');
        if ("obfs".equals(section) && eq > 0
                && line.substring(0, eq).trim().equals("prefix")) {
            String v = decodeValue(line.substring(eq + 1));
            if (v != null && "tls".equalsIgnoreCase(v.trim()))
                continue;
        }
        sb.append(raw).append('\n');
    }
    return sb.toString();
}

// 只提醒不拦截: 命中返回提醒文案, 未命中返回 null。
static String lookNameWarning(String name) {
    if (name == null) return null;
    // 313.90 look-name 可逗号分隔多个站点, 逐个查提醒名单。
    for (String part : name.split(",")) {
    String n = part.trim().toLowerCase(Locale.ROOT);
    if (n.endsWith(".")) n = n.substring(0, n.length() - 1);
    if (n.startsWith("www.")) n = n.substring(4);
    if ("google.com".equals(n) || "youtube.com".equals(n)
            || "facebook.com".equals(n))
        return "提醒: 伪装域名 " + part.trim()
                + " 官方不建议 (部分网络拦此名会全停 3 分钟), "
                + "可换隧道外能直开的站点如 www.fastly.com; "
                + "不换也能开";
    }
    return null;
}

// hello=browser (313 官方链接参数): 服务端按浏览器原样
// 收 look 的 ClientHello (双钥匙 TwoKeys), 不必先发一遍
// 旧式握手探它收不收。核心无顶层 TOML hello 键
// (knownKeys 无此键, 写了核心拒启), 只认 nodes= 链接里
// 的 hello=browser (subscribe.go ParseURI -> nodes.go
// Hello=="browser" -> TwoKeys)。空/其余值同官方
// ParseURI 口径静默当关, 不拒绝导入。大小写/首尾空格
// 同官方 ToLower 口径归一。
static boolean parseHello(String raw) {
    return raw != null
            && "browser".equals(raw.trim().toLowerCase(Locale.ROOT));
}

// 新建/导入节点 hello 默认 (3850): 链接显式写了 hello
// 就按链接 (browser 开、其余关); 没写时只 look=quic
// 默认开 (安全档, 旧服务端照旧探测), TLS look 默认关
// (旧服务端 TLS 伪装握手可能直接失败), 无 look/obfs
// 默认关。存量已保存节点不走这里, 原值不动。
static boolean helloDefault(String raw, String look) {
    if (raw != null && !raw.trim().isEmpty())
        return parseHello(raw);
    return look != null
            && "quic".equals(look.trim().toLowerCase(Locale.ROOT));
}

// hello 只在 look 开时才有握手可改: look 关/obfs 时开着
// 只是存着不生效 (同 look-name 保留口径, 切回 QUIC/TLS
// 自动生效), 不拦截保存/导入, 表单与日志明说。
static boolean helloEffective(boolean hello, String look) {
    if (!hello || look == null) return false;
    String l = look.trim().toLowerCase(Locale.ROOT);
    return !l.isEmpty() && !"none".equals(l);
}

// 配置是否须改写 nodes= 链接形态: also 与生效 hello 都
// 只有 nodes URI 入口, exits 写法无此字段。
static boolean nodesFormNeeded(String also, boolean hello,
        String look) {
    return (also != null && !also.trim().isEmpty())
            || helloEffective(hello, look);
}

static void validateAlso(String also, String transport,
        boolean via) throws Exception {
    if (also == null || also.trim().isEmpty()) return;
    if (via) throw new Exception("also 多地址不能与中转 via "
            + "同用 (官方规则), 请二选一");
    if (!"udp".equals(transport)
            && !"faketcp-auto".equals(transport))
        throw new Exception("also 多地址只配 udp/faketcp-auto, "
                + "当前 transport=" + transport);
    for (String part : also.split(",", -1)) {
        String a = part.trim();
        if (a.isEmpty()) throw new Exception(
                "also 多地址有空项: " + also);
        if (!isIpOrIpPort(a)) throw new Exception(
                "also 多地址须 IP 或 IP:端口 (逗号分隔), 当前 "
                + a + " (域名不行, 官方只认 IP)");
    }
}

static boolean isIpOrIpPort(String a) {
    String host = a;
    if (a.startsWith("[")) {
        int close = a.indexOf(']');
        if (close < 0) return false;
        host = a.substring(1, close);
        String rest = a.substring(close + 1);
        // [IPv6] 无端口核心 Ways() 解析不了整链拒绝, 须带 :端口
        if (!validPortSuffix(rest)) return false;
        return isIpv6(host);
    }
    int colons = 0;
    for (int i = 0; i < a.length(); i++)
        if (a.charAt(i) == ':') colons++;
    if (colons == 1) {
        int c = a.indexOf(':');
        return isIpv4(a.substring(0, c))
                && validPortSuffix(a.substring(c));
    }
    return isIpv4(a) || isIpv6(a);
}

static boolean validPortSuffix(String rest) {
    if (!rest.startsWith(":")) return false;
    try {
        int port = Integer.parseInt(rest.substring(1));
        return port > 0 && port <= 65535;
    } catch (Exception e) { return false; }
}

static boolean isIpv4(String h) {
    String[] parts = h.split("\\.", -1);
    if (parts.length != 4) return false;
    for (String part : parts) {
        if (part.isEmpty() || part.length() > 3) return false;
        for (int i = 0; i < part.length(); i++)
            if (!Character.isDigit(part.charAt(i))) return false;
        if (Integer.parseInt(part) > 255) return false;
    }
    return true;
}

static boolean isIpv6(String h) {
    if (!h.contains(":") || h.contains(".")) return false;
    try {
        return java.net.InetAddress.getByName(h)
                instanceof java.net.Inet6Address;
    } catch (Exception e) { return false; }
}

    static final class GuardResult {
        String config;   // 守卫后配置 (tun-mtu 已改写)
        int tunMtu;      // establish 应使用的 MTU
        String error;    // 非空 = 拒绝启动的原因 (人话)
        String warning;  // 非空 = 只提醒不拦截 (look-name)
        boolean via;
        String origTunMtu; // 落盘原值 (日志报覆盖, 可空)
    }

    // 落盘配置守卫: 开机自启/被杀恢复直接复用 config.toml,
    // 不经 MainActivity 写配置路径, 必须在这里再过一遍:
    // via 非空只能 UDP (大小写/转义/裸值归一后判), TLS 伪装
    // 与 via 不共存。直连 tun-mtu 强制官方 1380 (旧落盘值与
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
        // 存量落盘迁移: transport 旧 tcp/auto 改 udp;
        // look=tls 保留不迁移 (联动校验在 App 侧)。
        if (topValue(r.config, "transport") != null)
            r.config = rewriteTopKey(r.config, "transport",
                    normalizeTransport(topValue(r.config,
                            "transport")));
        // 落盘自启也拦 look×transport (不经 MainActivity):
        // 核心会静默把 tls+udp 变 quic, 必须明说拒绝。
        // 存量落盘迁移 (313.33): [obfs] prefix="tls" 每包
        // 17 03 03 头一条规则全识别, 官方要求删; 不写时
        // 只在 TCP 头下才像 TLS。prefix="none" 保留。
        r.config = stripObfsPrefixTls(r.config);
        // look-name 黑名单只提醒不拦截自启 (li 定)。
        r.warning = lookNameWarning(topValue(r.config, "look-name"));
        try {
            String cfgTransport = topValue(r.config, "transport");
            validateLookTransport(topValue(r.config, "look"),
                    cfgTransport == null ? "udp"
                            : normalizeTransport(cfgTransport));
        } catch (Exception e) {
            r.error = e.getMessage() + "; 已拒绝自启/恢复启动, "
                    + "请打开 TsuXray 改好伪装/传输后再连接";
            return r;
        }
        if (!r.via) {
            r.tunMtu = TUN_MTU;
            r.config = forceTopKey(r.config, "tun-mtu", TUN_MTU);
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
