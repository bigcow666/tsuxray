package cc.bgb.tsuxray;

// One QUIC switch, mapped to the official streams.http3 key only:
// reject on  -> http3=false (official VN only: core answers
//               >=1200-byte QUIC Initials, no ICMP graft)
// reject off -> http3=true  (QUIC tunnels, no VN)
// Default off (allow, li 2026-12-29): no field / new node /
// link without reject_quic all allow QUIC. Explicit saved
// field/link value wins
// over the default. No second parameter. Paste streams.http3
// wins over the node field, same paste-priority rule as the
// other switches.
final class QuicSwitch {
    private QuicSwitch() {}

    // pasteHttp3: adv TOML streams.http3 if written, else null.
    // field: node rejectQuic if present, else null (default allow).
    static boolean reject(Boolean pasteHttp3, Boolean field) {
        if (pasteHttp3 != null) return !pasteHttp3;
        return field != null && field;
    }

    // Link reject_quic value, null when the parameter is absent:
    // absent defaults to allow; only explicit 1/true reject,
    // explicit 0/false (exported when the switch is off) allow.
    static boolean rejectFromLink(String value) {
        if (value == null) return false;
        return "1".equals(value) || "true".equalsIgnoreCase(value);
    }

    static boolean http3(boolean reject) {
        return !reject;
    }
}
