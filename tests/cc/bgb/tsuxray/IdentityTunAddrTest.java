package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.IdentityTunAddrTest */
public final class IdentityTunAddrTest {
    private static void eq(String want, String got, String what) {
        if (!want.equals(got))
            throw new AssertionError(what + ": want " + want + " got " + got);
        System.out.println("PASS " + what + "=" + got);
    }
    public static void main(String[] args) {
        // 身份定址: 包名 x userId, 与启动顺序无关。
        eq("10.9.0.2", TunService.identityTunAddr(
                "10.9.0.2", "cc.bgb.tsuxray", 10322), "formal-main");
        eq("10.9.0.3", TunService.identityTunAddr(
                "10.9.0.2", "cc.bgb.tsuxray", 1010322), "formal-clone-u10");
        eq("10.9.0.3", TunService.identityTunAddr(
                "10.9.0.2", "cc.bgb.tsuxray", 99910322), "formal-clone-u999");
        eq("10.9.0.4", TunService.identityTunAddr(
                "10.9.0.2", "cc.bgb.tsuxray.coexist", 10322), "coexist-main");
        eq("10.9.0.5", TunService.identityTunAddr(
                "10.9.0.2", "cc.bgb.tsuxray.coexist", 1010322), "coexist-clone");
        // 自定义基址起算偏移, 两份填同值也能分开。
        eq("10.9.0.10", TunService.identityTunAddr(
                "10.9.0.10", "cc.bgb.tsuxray", 10322), "custom-main");
        eq("10.9.0.11", TunService.identityTunAddr(
                "10.9.0.10", "cc.bgb.tsuxray", 1010322), "custom-clone");
        // 绑网回以前判定: 只有扫到另一层 VPN 的后启者绑,
        // 先启者/单开不钉网跟随系统默认 (大纲保留口径)。
        if (TunService.shouldBindPhysical(true, false))
            throw new AssertionError("integrated first starter must not bind");
        System.out.println("PASS integrated-first-nobind=true");
        if (TunService.shouldBindPhysical(true, true))
            throw new AssertionError("integrated later starter must not bind");
        System.out.println("PASS integrated-later-nobind=true");
        if (TunService.shouldBindPhysical(false, false))
            throw new AssertionError("hev first starter keeps old behaviour");
        System.out.println("PASS hev-first-readonly=true");
        if (TunService.shouldBindPhysical(false, true))
            throw new AssertionError("hev later starter must not bind");
        System.out.println("PASS hev-later-nobind=true");
        // 旧 TUN 拆除只等本 uid 的 VPN: 分身 VPN 在场不误等,
        // 本 uid 残留必须等拆除才建新 TUN。API<29 读不到
        // owner 时保守按本侧处理 (等满上限, 不带病建新)。
        if (!CoreService.isOwnVpnOwner(10322, 10322, 34))
            throw new AssertionError("own vpn must be waited");
        System.out.println("PASS own-vpn-wait=true");
        if (CoreService.isOwnVpnOwner(1010322, 10322, 34))
            throw new AssertionError("clone vpn must not be waited");
        System.out.println("PASS clone-vpn-nowait=true");
        if (!CoreService.isOwnVpnOwner(-1, 10322, 28))
            throw new AssertionError("pre-29 unknown owner waits");
        System.out.println("PASS pre29-owner-wait=true");
        // ownerUid 真机恒 -1, 快照含分身层: 本层拆除认
        // 快照变少一层, 不等全空 (双开等满 5 秒事故)。
        if (!CoreService.vpnDismantled(2, 1))
            throw new AssertionError("dual-open own layer gone");
        System.out.println("PASS vpn-dual-dismantled=true");
        if (!CoreService.vpnDismantled(1, 0))
            throw new AssertionError("single layer gone");
        System.out.println("PASS vpn-single-dismantled=true");
        if (CoreService.vpnDismantled(2, 2))
            throw new AssertionError("nothing dismantled yet");
        System.out.println("PASS vpn-not-yet=true");
        if (CoreService.vpnDismantled(0, 0))
            throw new AssertionError("empty snapshot is not a dismantle");
        System.out.println("PASS vpn-empty-not-dismantle=true");
    }
}
