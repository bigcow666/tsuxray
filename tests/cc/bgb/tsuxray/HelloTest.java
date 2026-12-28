package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.HelloTest */
public final class HelloTest {
    private static void eq(boolean want, boolean got, String what) {
        if (want != got)
            throw new AssertionError(what + ": want " + want
                    + " got " + got);
        System.out.println("PASS " + what + "=" + got);
    }
    public static void main(String[] args) throws Exception {
        // 链接 hello 解析: browser 开 (大小写/空格归一),
        // 缺省/空/其余值同官方静默当关, 不拒绝导入。
        eq(true, ViaGuard.parseHello("browser"), "hello browser");
        eq(true, ViaGuard.parseHello(" Browser "), "hello Browser");
        eq(false, ViaGuard.parseHello(""), "hello empty");
        eq(false, ViaGuard.parseHello(null), "hello null");
        for (String bad : new String[]{"1", "true", "chrome", "none"}) {
            eq(false, ViaGuard.parseHello(bad), "hello silent-off " + bad);
        }
        // 生效口径: 只配 look (quic/tls) 生效; 关/obfs 存着
        // 不生效; hello 关恒不生效。
        eq(true, ViaGuard.helloEffective(true, "quic"), "eff quic");
        eq(true, ViaGuard.helloEffective(true, "tls"), "eff tls");
        eq(false, ViaGuard.helloEffective(true, ""), "eff no-look");
        eq(false, ViaGuard.helloEffective(true, "none"), "eff none");
        eq(false, ViaGuard.helloEffective(true, null), "eff null");
        eq(false, ViaGuard.helloEffective(false, "quic"), "eff off");
        // nodes= 形态判定: also 非空或生效 hello 才切;
        // 存量无 hello/also 节点保持 exits 形态不变。
        eq(false, ViaGuard.nodesFormNeeded("", false, "quic"),
                "nodes legacy");
        eq(false, ViaGuard.nodesFormNeeded("", true, ""),
                "nodes hello-dormant");
        eq(true, ViaGuard.nodesFormNeeded("", true, "quic"),
                "nodes hello");
        eq(true, ViaGuard.nodesFormNeeded("1.2.3.4", false, ""),
                "nodes also");
        eq(true, ViaGuard.nodesFormNeeded("1.2.3.4", true, "quic"),
                "nodes also+hello");
        // 新建/导入默认: 没写 hello 只 look=quic 开;
        // tls/无 look/obfs(none) 关; 显式写了按链接。
        eq(true, ViaGuard.helloDefault(null, "quic"), "def quic");
        eq(true, ViaGuard.helloDefault("", " QUIC "), "def quic case");
        eq(false, ViaGuard.helloDefault(null, "tls"), "def tls");
        eq(false, ViaGuard.helloDefault(null, ""), "def no-look");
        eq(false, ViaGuard.helloDefault(null, "none"), "def obfs");
        eq(false, ViaGuard.helloDefault(null, null), "def null-look");
        eq(true, ViaGuard.helloDefault("browser", "tls"), "def explicit on");
        eq(false, ViaGuard.helloDefault("none", "quic"), "def explicit off");
        System.out.println("ALL PASS");
    }
}
