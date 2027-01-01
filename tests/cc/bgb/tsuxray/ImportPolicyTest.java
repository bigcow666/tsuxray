package cc.bgb.tsuxray;

import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.ImportPolicyTest */
public final class ImportPolicyTest {
    private static void eq(Object want, Object got, String what) {
        if (want == null ? got != null : !want.equals(got))
            throw new AssertionError(what + ": want " + want
                    + " got " + got);
        System.out.println("PASS " + what + "=" + got);
    }
    private static void has(String hay, String needle, String what) {
        if (hay == null || !hay.contains(needle))
            throw new AssertionError(what + ": missing " + needle
                    + " in " + hay);
        System.out.println("PASS " + what);
    }

    public static void main(String[] args) throws Exception {
        // 查询键名小写, 已知驼峰键保留规范名 (不回归普通节点)。
        eq("look", ImportPolicy.canonicalQueryKey("Look"), "key Look");
        eq("hello", ImportPolicy.canonicalQueryKey(" HELLO "), "key HELLO");
        eq("paths", ImportPolicy.canonicalQueryKey("Paths"), "key Paths");
        eq("route.ipv6", ImportPolicy.canonicalQueryKey("Route.IPv6"),
                "key route.ipv6");
        eq("headerType", ImportPolicy.canonicalQueryKey("Headertype"),
                "key headerType kept");
        eq("serviceName", ImportPolicy.canonicalQueryKey("SERVICENAME"),
                "key serviceName kept");
        eq("publicKey", ImportPolicy.canonicalQueryKey("publickey"),
                "key publicKey kept");

        // userinfo percent-only: + 是密码本身, 不是空格。
        eq("a+b", ImportPolicy.percentDecode("a+b"), "userinfo plus");
        eq("a b", ImportPolicy.percentDecode("a%20b"), "userinfo %20");
        eq("a+b", ImportPolicy.percentDecode("a%2Bb"), "userinfo %2B");
        eq("中", ImportPolicy.percentDecode("%E4%B8%AD"), "userinfo utf8");
        eq("a%zz", ImportPolicy.percentDecode("a%zz"), "userinfo bad pct kept");

        // sni=auto -> 空 (自动选站); 真域名保留。
        eq("", ImportPolicy.normalizeSni("auto"), "sni auto");
        eq("", ImportPolicy.normalizeSni(" AUTO "), "sni AUTO");
        eq("example.com", ImportPolicy.normalizeSni(" example.com "),
                "sni host");

        // obfs 旧写法翻译 look。
        eq("quic", ImportPolicy.obfsLookTranslation("quic"), "obfs quic");
        eq("tls", ImportPolicy.obfsLookTranslation("tls-look"),
                "obfs tls-look");
        eq("", ImportPolicy.obfsLookTranslation("tls"), "obfs tls plain");
        eq("", ImportPolicy.obfsLookTranslation("none"), "obfs none");

        // hop 端口段识别, 时长不误判。
        eq(true, ImportPolicy.isHopPortRange("20000-20007"), "hop range");
        eq(true, ImportPolicy.isHopPortRange(" 20000 - 20007 "),
                "hop range spaces");
        eq(false, ImportPolicy.isHopPortRange("10m"), "hop duration");
        eq(false, ImportPolicy.isHopPortRange("0"), "hop zero");
        eq(false, ImportPolicy.isHopPortRange("20007-20000"),
                "hop reversed not range");
        eq(false, ImportPolicy.isHopPortRange("99999-100000"),
                "hop out of port range");

        // ip 双栈取 v4 段; 网络/广播/服务端地址归一可用主机。
        eq("10.9.0.3", ImportPolicy.normalizeTunAddrImport(
                "10.9.0.3/24,fd09::3/64")[0], "ip dual v4 first");
        eq("10.9.0.3", ImportPolicy.normalizeTunAddrImport(
                "fd09::3/64, 10.9.0.3/24")[0], "ip dual v6 first");
        has(ImportPolicy.normalizeTunAddrImport(
                "10.9.0.3/24,fd09::3/64")[1], "双栈", "ip dual note");
        eq("10.9.0.2", ImportPolicy.normalizeTunAddrImport(
                "10.9.0.0/24")[0], "ip network addr");
        eq("10.9.0.254", ImportPolicy.normalizeTunAddrImport(
                "10.9.0.255")[0], "ip broadcast addr");
        eq("10.9.0.2", ImportPolicy.normalizeTunAddrImport(
                "10.9.0.1")[0], "ip server addr");
        eq("10.9.0.3", ImportPolicy.normalizeTunAddrImport(
                "10.9.0.3")[0], "ip normal unchanged");
        eq("", ImportPolicy.normalizeTunAddrImport("")[0], "ip empty");
        eq(null, ImportPolicy.normalizeTunAddrImport("fd09::3/64")[0],
                "ip v6 only no v4 segment");

        // x- 别名目标。
        eq("fec", ImportPolicy.xAliasTarget("x-fec"), "x-fec");
        eq("fec.min", ImportPolicy.xAliasTarget("x-fec-min"), "x-fec-min");
        eq("fec.gen", ImportPolicy.xAliasTarget("x-fec-gen"), "x-fec-gen");
        eq("keepalive", ImportPolicy.xAliasTarget("x-keepalive"),
                "x-keepalive");
        eq("", ImportPolicy.xAliasTarget("x-other"), "x-other unknown");

        // NAT64/DNS64 前缀键识别 (只认键名)。
        List<String> nat = ImportPolicy.nat64Keys(Arrays.asList(
                "look", "nat64-prefix", "x-dns64", "route.nat64",
                "dns", "nat64prefix"));
        eq("[nat64-prefix, x-dns64, route.nat64, nat64prefix]",
                nat.toString(), "nat64 keys");
        eq(true, ImportPolicy.isNat64Key("NAT64_Prefix"), "nat64 case");
        eq(false, ImportPolicy.isNat64Key("dns"), "dns not nat64");

        // effective route.ipv6 + 来源: 粘贴 > adv > App档位;
        // 粘贴空值视为未写; legacy adv 不生效。
        eq("tunnel|粘贴高级TOML", String.join("|",
                ImportPolicy.effectiveRouteIpv6(" Tunnel ", "block",
                        false, 0)), "eff paste wins");
        eq("direct|节点高级参数", String.join("|",
                ImportPolicy.effectiveRouteIpv6("", "direct",
                        false, 2)), "eff adv wins");
        eq("tunnel|节点高级参数", String.join("|",
                ImportPolicy.effectiveRouteIpv6("  ", "tunnel",
                        false, 0)), "eff paste empty fallthrough");
        eq("tunnel|App档位", String.join("|",
                ImportPolicy.effectiveRouteIpv6("", "tunnel",
                        true, 2)), "eff legacy adv ignored allow");
        eq("block|App档位", String.join("|",
                ImportPolicy.effectiveRouteIpv6("", "tunnel",
                        true, 0)), "eff legacy adv ignored auto");
        eq("block|App档位", String.join("|",
                ImportPolicy.effectiveRouteIpv6("", "", false, 1)),
                "eff prohibit block");
        eq("block|App档位", String.join("|",
                ImportPolicy.effectiveRouteIpv6("", "", false, 0)),
                "eff auto block same as prohibit");

        // 纯 IPv6 标记键 x-pure-v6 解析 + 强制 tunnel。
        eq(Boolean.TRUE, ImportPolicy.parsePureV6Param("1"),
                "purev6 param 1");
        eq(Boolean.TRUE, ImportPolicy.parsePureV6Param(" true "),
                "purev6 param true");
        eq(Boolean.FALSE, ImportPolicy.parsePureV6Param("0"),
                "purev6 param 0");
        eq(null, ImportPolicy.parsePureV6Param("yes"),
                "purev6 param bad");
        eq(null, ImportPolicy.parsePureV6Param(null),
                "purev6 param absent");
        eq("tunnel|纯IPv6标记强制", String.join("|",
                ImportPolicy.effectiveRouteIpv6("block", "direct",
                        false, 0, true)), "eff purev6 forces tunnel");
        eq("block|App档位", String.join("|",
                ImportPolicy.effectiveRouteIpv6("", "",
                        false, 0, false)), "eff unmarked unchanged");
        has(ImportPolicy.pureV6MarkedWarning(), "纯IPv4站打不开",
                "purev6 marked warns v4 site");

        // 服务端地址族 + 纯 v6 组合警告 (提示层, 不改档位)。
        eq("IPv6", ImportPolicy.serverFamily("2001:db8::1"), "family v6");
        eq("IPv4", ImportPolicy.serverFamily("203.0.113.7"), "family v4");
        eq("域名(地址族未知)", ImportPolicy.serverFamily("example.com"),
                "family host");
        has(ImportPolicy.pureV6Warning("IPv6", "block"), "NAT64",
                "purev6 block warns nat64");
        has(ImportPolicy.pureV6Warning("IPv6", "block"), "逼回IPv4",
                "purev6 block warns force v4");
        has(ImportPolicy.pureV6Warning("IPv6", "tunnel"), "IPv4目的地",
                "purev6 tunnel warns v4 dest");
        has(ImportPolicy.pureV6Warning("IPv6", "direct"), "直连",
                "purev6 direct warns");
        // 未标记提示必须给出打标记的出路, 不只说不可达。
        has(ImportPolicy.pureV6Warning("IPv6", "block"), "纯IPv6标记",
                "purev6 block prompts mark");
        has(ImportPolicy.pureV6Warning("IPv6", "tunnel"), "x-pure-v6=1",
                "purev6 tunnel prompts mark");
        has(ImportPolicy.pureV6MarkedWarning(), "不假通",
                "purev6 marked explicit fail");
        eq("", ImportPolicy.pureV6Warning("IPv4", "block"),
                "v4 server no purev6 warn");
        eq("", ImportPolicy.pureV6Warning("域名(地址族未知)", "block"),
                "host server no purev6 claim");

        // 覆盖 diff: 键名级, 清掉/改变/新增, 不带值。
        Map<String, String> oldM = new LinkedHashMap<>();
        oldM.put("fec", "开");
        oldM.put("adv.route.ipv6", "direct");
        oldM.put("adv.dns", "secret-resolver");
        oldM.put("tunAddr", "10.9.0.9");
        oldM.put("advToml.streams.http3", "true");
        Map<String, String> newM = new LinkedHashMap<>();
        newM.put("fec", "关");
        newM.put("tunAddr", "10.9.0.2");
        newM.put("adv.paths", "4");
        List<String> diff = ImportPolicy.diffKeys(oldM, newM);
        String joined = String.join("\n", diff);
        has(joined, "改变: fec, tunAddr", "diff changed keys");
        has(joined, "清掉: adv.dns, adv.route.ipv6, advToml.streams.http3",
                "diff cleared keys");
        has(joined, "新增: adv.paths", "diff added keys");
        if (joined.contains("secret-resolver") || joined.contains("10.9.0.9"))
            throw new AssertionError("diff leaks values: " + joined);
        System.out.println("PASS diff no values");
        eq("[]", ImportPolicy.diffKeys(oldM, oldM).toString(),
                "diff identical empty");

        System.out.println("ALL PASS");
    }
}
