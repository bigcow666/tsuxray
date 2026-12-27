package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.QuicSwitchTest */
public final class QuicSwitchTest {
    private static void eq(boolean got, boolean want, String name) {
        if (got != want) throw new AssertionError(name + ": " + got);
        System.out.println("PASS " + name);
    }
    public static void main(String[] args) {
        // Default reject: no paste, no field (stock/new node).
        eq(QuicSwitch.reject(null, null), true, "default-reject");
        eq(QuicSwitch.reject(null, true), true, "field-on");
        eq(QuicSwitch.reject(null, false), false, "field-off-allows");
        eq(QuicSwitch.reject(false, false), true, "paste-http3-false-wins");
        eq(QuicSwitch.reject(true, true), false, "paste-http3-true-wins");
        eq(QuicSwitch.reject(true, null), false, "paste-http3-true-over-default");
        eq(QuicSwitch.reject(false, null), true, "paste-http3-false-over-default");
        eq(QuicSwitch.http3(true), false, "reject-maps-http3-false");
        eq(QuicSwitch.http3(false), true, "allow-maps-http3-true");
        // Link import: absent reject_quic defaults to reject.
        eq(QuicSwitch.rejectFromLink(null), true, "link-absent-default-reject");
        eq(QuicSwitch.rejectFromLink("1"), true, "link-1-reject");
        eq(QuicSwitch.rejectFromLink("true"), true, "link-true-reject");
        eq(QuicSwitch.rejectFromLink("TRUE"), true, "link-TRUE-reject");
        // Export writes explicit 0 when off, so re-import restores off.
        eq(QuicSwitch.rejectFromLink("0"), false, "link-0-allows-restore");
        eq(QuicSwitch.rejectFromLink("false"), false, "link-false-allows");
        eq(QuicSwitch.rejectFromLink(""), false, "link-empty-not-reject");
        eq(QuicSwitch.rejectFromLink("xyz"), false, "link-garbage-not-reject");
        System.out.println("ALL PASS");
    }
}
