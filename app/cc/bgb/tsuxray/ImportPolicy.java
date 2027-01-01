package cc.bgb.tsuxray;

import java.io.ByteArrayOutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeSet;

// 导入归一 / IPv6 生效判定 / 覆盖 diff 的纯逻辑层:
// 不依赖 Android/JSON, JVM 可直接单测 (ImportPolicyTest)。
// MainActivity 只负责把节点字段喂进来、把结果落盘/打日志/弹窗。
final class ImportPolicy {
    private ImportPolicy() {}

    // 查询键名小写 (Look/HELLO/Paths/Route.IPv6 都认);
    // 普通节点已知驼峰键保留规范名, 不因小写化回归。
    static String canonicalQueryKey(String raw) {
        String k = raw == null ? "" : raw.trim().toLowerCase(Locale.ROOT);
        switch (k) {
            case "servicename": return "serviceName";
            case "headertype": return "headerType";
            case "packetencoding": return "packetEncoding";
            case "servername": return "serverName";
            case "publickey": return "publicKey";
            case "shortid": return "shortId";
            case "spiderx": return "spiderX";
            case "echconfiglist": return "echConfigList";
            case "pinnedpeercertsha256": return "pinnedPeerCertSha256";
            case "verifypeercertbyname": return "verifyPeerCertByName";
            case "alterid": return "alterId";
            case "allowinsecure": return "allowInsecure";
            default: return k;
        }
    }

    // userinfo percent-only 解码: + 是密码本身不是空格
    // (URLDecoder 的表单语义会把含 + 密码解错)。坏 % 序列
    // 原样保留, 不整条拒绝导入。
    static String percentDecode(String s) {
        if (s == null) return "";
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '%' && i + 2 < s.length()) {
                int hi = Character.digit(s.charAt(i + 1), 16);
                int lo = Character.digit(s.charAt(i + 2), 16);
                if (hi >= 0 && lo >= 0) {
                    out.write(hi * 16 + lo);
                    i += 2;
                    continue;
                }
            }
            byte[] b = String.valueOf(c).getBytes(StandardCharsets.UTF_8);
            out.write(b, 0, b.length);
        }
        return new String(out.toByteArray(), StandardCharsets.UTF_8);
    }

    // sni=auto 是旧脚本自动选站写法, 不是主机名:
    // 归一为空 (核心自动选站), 真域名原样保留。
    static String normalizeSni(String sni) {
        String v = sni == null ? "" : sni.trim();
        return "auto".equalsIgnoreCase(v) ? "" : v;
    }

    // obfs=quic/tls-look 是旧脚本 look 写法, 翻译成 look;
    // obfs=tls/none/1/0 不是 look, 返回空。
    static String obfsLookTranslation(String obfsParam) {
        String v = obfsParam == null ? ""
                : obfsParam.trim().toLowerCase(Locale.ROOT);
        if ("quic".equals(v)) return "quic";
        if ("tls-look".equals(v)) return "tls";
        return "";
    }

    // hop 端口段形态 (20000-20007): 核心 hop 只认时长,
    // 端口段导入时忽略并明说, 不写进配置。
    static boolean isHopPortRange(String v) {
        if (v == null) return false;
        String t = v.trim();
        int dash = t.indexOf('-');
        if (dash <= 0 || dash != t.lastIndexOf('-')) return false;
        String a = t.substring(0, dash).trim();
        String b = t.substring(dash + 1).trim();
        if (!a.matches("\\d{1,5}") || !b.matches("\\d{1,5}"))
            return false;
        int lo = Integer.parseInt(a);
        int hi = Integer.parseInt(b);
        return lo >= 1 && hi <= 65535 && lo <= hi;
    }

    // ip=/x-tun-addr 导入归一, 返回 {地址或null, 说明}:
    // 双栈逗号取 IPv4 段 (不整条拒绝); 剥 /前缀;
    // 10.9.0.0 网络地址/.1 服务端地址 -> .2,
    // 10.9.0.255 广播地址 -> .254。其它形态原样返回,
    // 由 parseTunAddr 按 10.9.0.2-254 校验拒绝。
    // 只有 IPv6 段时地址为 null (调用方明说拒绝原因)。
    static String[] normalizeTunAddrImport(String raw) {
        String v = raw == null ? "" : raw.trim();
        if (v.isEmpty()) return new String[]{"", ""};
        StringBuilder note = new StringBuilder();
        if (v.contains(",")) {
            String v4 = null;
            for (String seg : v.split(",")) {
                String t = seg.trim();
                if (t.contains(".") && !t.contains(":")) {
                    v4 = t;
                    break;
                }
            }
            if (v4 == null)
                return new String[]{null, "ip=只有IPv6段, 无IPv4隧道地址"};
            v = v4;
            note.append("ip=双栈已取IPv4段");
        }
        if (v.contains(":"))
            return new String[]{null, "ip=只有IPv6段, 无IPv4隧道地址"};
        int slash = v.indexOf('/');
        if (slash > 0) v = v.substring(0, slash).trim();
        if ("10.9.0.0".equals(v) || "10.9.0.1".equals(v)) {
            v = "10.9.0.2";
            if (note.length() > 0) note.append("; ");
            note.append("ip=网络/服务端地址已归一到可用主机地址");
        } else if ("10.9.0.255".equals(v)) {
            v = "10.9.0.254";
            if (note.length() > 0) note.append("; ");
            note.append("ip=广播地址已归一到可用主机地址");
        }
        return new String[]{v, note.toString()};
    }

    // TsuRouter 导出扩展别名 -> 本 App 生效键; 未知返回空。
    static String xAliasTarget(String key) {
        if (key == null) return "";
        switch (key.trim().toLowerCase(Locale.ROOT)) {
            case "x-fec": return "fec";
            case "x-fec-min": return "fec.min";
            case "x-fec-gen": return "fec.gen";
            case "x-keepalive": return "keepalive";
            default: return "";
        }
    }

    // NAT64/DNS64 前缀键识别 (只看键名, 不看值):
    // nat64-prefix/x-dns64/route.nat64/nat64prefix 等。
    static boolean isNat64Key(String key) {
        if (key == null) return false;
        String k = key.trim().toLowerCase(Locale.ROOT)
                .replace("-", "").replace("_", "").replace(".", "");
        return k.contains("nat64") || k.contains("dns64");
    }

    static List<String> nat64Keys(Collection<String> keys) {
        List<String> out = new ArrayList<>();
        if (keys == null) return out;
        for (String k : keys) {
            if (isNat64Key(k) && !out.contains(k)) out.add(k);
        }
        return out;
    }

    // 实际生效 route.ipv6 + 来源 {值, 来源}:
    // 粘贴高级TOML > 节点高级参数 > App档位;
    // 粘贴空值视为未写 (穿透到 adv/档位);
    // legacy TOML-only 节点 adv 不生效。
    // App档位: 允许(2)=tunnel, 自动(0)/禁止(1)同为 block。
    static String[] effectiveRouteIpv6(String pasteVal, String advVal,
                                       boolean legacyTomlOnly,
                                       int ipv6Mode) {
        return effectiveRouteIpv6(pasteVal, advVal, legacyTomlOnly,
                ipv6Mode, false);
    }

    // 纯 IPv6 标记 (x-pure-v6=1): 服务端只有 IPv6、无 IPv4
    // 出口。标记时强制 tunnel 覆盖档位与节点 route.ipv6
    // (block 逼回 IPv4 在纯 v6 服务端方向反转致命)。
    static String[] effectiveRouteIpv6(String pasteVal, String advVal,
                                       boolean legacyTomlOnly,
                                       int ipv6Mode, boolean pureV6) {
        if (pureV6)
            return new String[]{"tunnel", "纯IPv6标记强制"};
        String paste = pasteVal == null ? ""
                : pasteVal.trim().toLowerCase(Locale.ROOT);
        if (!paste.isEmpty())
            return new String[]{paste, "粘贴高级TOML"};
        String adv = advVal == null ? ""
                : advVal.trim().toLowerCase(Locale.ROOT);
        if (!legacyTomlOnly && !adv.isEmpty())
            return new String[]{adv, "节点高级参数"};
        return new String[]{ipv6Mode == 2 ? "tunnel" : "block",
                "App档位"};
    }

    // x-pure-v6 链接参解析: 1/true 开, 0/false 关,
    // 缺省/坏值返回 null (调用方明说忽略坏值)。
    static Boolean parsePureV6Param(String v) {
        if (v == null) return null;
        String t = v.trim().toLowerCase(Locale.ROOT);
        if ("1".equals(t) || "true".equals(t)) return Boolean.TRUE;
        if ("0".equals(t) || "false".equals(t)) return Boolean.FALSE;
        return null;
    }

    // 纯 IPv6 标记节点提示: 强制 tunnel 后双栈网页走 IPv6,
    // 纯 IPv4 站服务端无出口仍打不开 (须 WARP/中转/NAT64)。
    static String pureV6MarkedWarning() {
        return "纯IPv6节点: 已强制 route.ipv6=tunnel, 网页走IPv6, "
                + "纯IPv4站打不开 (服务端无IPv4出口, "
                + "须套WARP/中转双栈出口/提供商NAT64; "
                + "隧道名A记录本地NODATA/IPv4目的地立即明确拒绝, 不假通)";
    }

    // 服务端地址族 (只按字面判, 域名不解析不猜)。
    static String serverFamily(String host) {
        String h = host == null ? "" : host.trim();
        if (h.startsWith("[") && h.endsWith("]"))
            h = h.substring(1, h.length() - 1);
        if (h.contains(":")) return "IPv6";
        if (h.matches("\\d{1,3}(\\.\\d{1,3}){3}")) return "IPv4";
        return "域名(地址族未知)";
    }

    // 纯 IPv6 服务端 (无 IPv4 出口) 与生效档位组合警告。
    // 提示层: 不自动改档位。服务端为域名时地址族未知,
    // 不断言纯 v6, 返回空。
    static String pureV6Warning(String family, String effective) {
        if (!"IPv6".equals(family)) return "";
        String eff = effective == null ? ""
                : effective.trim().toLowerCase(Locale.ROOT);
        if ("tunnel".equals(eff))
            return "服务端为IPv6地址: 若服务端纯IPv6无IPv4出口, "
                    + "IPv6目的地走隧道, IPv4目的地仍需服务端"
                    + "NAT64/DNS64才可达; 若确无IPv4出口请打纯IPv6标记"
                    + " (节点设置纯IPv6服务端或链接参x-pure-v6=1)";
        if ("direct".equals(eff))
            return "服务端为IPv6地址: route.ipv6=direct 时IPv6走"
                    + "物理直连不经服务端, IPv4目的地经隧道仍需"
                    + "服务端有IPv4出口或NAT64/DNS64; "
                    + "若确无IPv4出口请打纯IPv6标记";
        return "服务端为IPv6地址: 若服务端纯IPv6无IPv4出口, "
                + "当前档位逼回IPv4后IPv4目的地经服务端可能不可达, "
                + "需服务端NAT64/DNS64或改允许档走隧道IPv6; "
                + "若确无IPv4出口请打纯IPv6标记"
                + " (节点设置纯IPv6服务端或链接参x-pure-v6=1, 未自动改档位)";
    }

    // 覆盖 diff (键名级, 脱敏不带值): 快照 Map 键->值,
    // 空值视为未写。返回 清掉/改变/新增 三类行 (无差异空表)。
    static List<String> diffKeys(Map<String, String> oldSnap,
                                 Map<String, String> newSnap) {
        TreeSet<String> cleared = new TreeSet<>();
        TreeSet<String> changed = new TreeSet<>();
        TreeSet<String> added = new TreeSet<>();
        TreeSet<String> keys = new TreeSet<>();
        if (oldSnap != null) keys.addAll(oldSnap.keySet());
        if (newSnap != null) keys.addAll(newSnap.keySet());
        for (String k : keys) {
            String ov = oldSnap == null ? null : oldSnap.get(k);
            String nv = newSnap == null ? null : newSnap.get(k);
            boolean oHas = ov != null && !ov.trim().isEmpty();
            boolean nHas = nv != null && !nv.trim().isEmpty();
            if (oHas && !nHas) cleared.add(k);
            else if (!oHas && nHas) added.add(k);
            else if (oHas && !ov.trim().equals(nv.trim()))
                changed.add(k);
        }
        List<String> out = new ArrayList<>();
        if (!changed.isEmpty())
            out.add("改变: " + String.join(", ", changed));
        if (!cleared.isEmpty())
            out.add("清掉: " + String.join(", ", cleared));
        if (!added.isEmpty())
            out.add("新增: " + String.join(", ", added));
        return out;
    }
}
