package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.LookTransportTest */
public final class LookTransportTest {
    private static void ok(String look, String transport) throws Exception {
        ViaGuard.validateLookTransport(look, transport);
        System.out.println("PASS ok " + look + "/" + transport);
    }
    private static void bad(String look, String transport) {
        try {
            ViaGuard.validateLookTransport(look, transport);
        } catch (Exception e) {
            System.out.println("PASS bad " + look + "/" + transport
                    + ": " + e.getMessage());
            return;
        }
        throw new AssertionError("should reject " + look + "/" + transport);
    }
    public static void main(String[] args) throws Exception {
        ok("quic", "udp"); ok("quic", "faketcp-auto");
        ok("tls", "faketcp"); ok("", "udp"); ok("none", "faketcp");
        bad("tls", "udp"); bad("tls", "faketcp-auto");
        bad("quic", "faketcp"); bad("bogus", "udp");
        // Diagnostics missing key must not show fake 0.
        String d = Diagnostics.statsDiff(
                "{\"tend_wakes\":5}", "{\"tend_wakes\":8}");
        if (!d.contains("tend_wakes=3") || !d.contains("explore_looks=--"))
            throw new AssertionError("statsDiff fake0: " + d);
        System.out.println("PASS statsDiff-no-fake0");
        // 313.33 look-name 黑名单只提醒不拦截 (li 定):
        // 命中给提醒文案不抛错 (www/裸域/大小写/尾点),
        // 未命中 null; guardConfig 命中也只 warning 不 error。
        for (String n : new String[]{"www.google.com", "google.com",
                "WWW.YouTube.COM.", "www.facebook.com"}) {
            String w = ViaGuard.lookNameWarning(n);
            if (w == null || !w.contains("不换也能开"))
                throw new AssertionError("should warn look-name " + n);
            System.out.println("PASS warnname " + n);
        }
        if (ViaGuard.lookNameWarning("www.fastly.com") != null
                || ViaGuard.lookNameWarning("developer.mozilla.org") != null
                || ViaGuard.lookNameWarning("") != null
                || ViaGuard.lookNameWarning(null) != null)
            throw new AssertionError("lookname false warning");
        ViaGuard.GuardResult g = ViaGuard.guardConfig(
                "look = \"quic\"\nlook-name = \"www.google.com\"\n");
        if (g.error != null || g.warning == null)
            throw new AssertionError("guard should warn not block: "
                    + g.error);
        System.out.println("PASS lookname-warn-only");
        // 313.33 look auto-pick: empty look-name allowed with
        // look=quic/tls (core picks from 16, blocked name switches
        // name+port, server Linux+313.33); explicit name preserved;
        // hello default still on for empty name + look=quic.
        ViaGuard.GuardResult ge = ViaGuard.guardConfig(
                "look = \"quic\"\n");
        if (ge.error != null)
            throw new AssertionError("empty look-name blocked: " + ge.error);
        System.out.println("PASS lookname-empty-autopick");
        if (!ViaGuard.helloDefault(null, "quic"))
            throw new AssertionError("hello default off empty-name quic");
        System.out.println("PASS hello-default-empty-name-quic");

        // 313.33 [obfs] prefix=tls 剥除, none 保留, 段外不动。
        String cfg = "look = \"quic\"\n[obfs]\nenabled = true\n"
                + "prefix = \"tls\"\n[streams]\ntcp = true\n";
        String stripped = ViaGuard.stripObfsPrefixTls(cfg);
        if (stripped.contains("prefix"))
            throw new AssertionError("prefix tls not stripped");
        String keep = ViaGuard.stripObfsPrefixTls(
                "[obfs]\nprefix = \"none\"\n");
        if (!keep.contains("none"))
            throw new AssertionError("prefix none dropped");
        System.out.println("PASS strip-prefix-tls");
        System.out.println("ALL PASS");
    }
}
