package cc.bgb.tsuxray;

// One QUIC switch, mapped to the official streams.http3 key only:
// reject on  -> http3=false (core ICMP-refuses tunnel UDP/443, VN backstop)
// reject off -> http3=true  (QUIC tunnels, no VN, no ICMP)
// Default on (reject): no field / new node / link without
// reject_quic all reject QUIC. Explicit field/link value wins
// over the default. No second parameter. Paste streams.http3
// wins over the node field, same paste-priority rule as the
// other switches.
final class QuicSwitch {
    private QuicSwitch() {}

    // pasteHttp3: adv TOML streams.http3 if written, else null.
    // field: node rejectQuic if present, else null (default reject).
    static boolean reject(Boolean pasteHttp3, Boolean field) {
        if (pasteHttp3 != null) return !pasteHttp3;
        return field == null || field;
    }

    // Link reject_quic value, null when the parameter is absent:
    // absent defaults to reject; only explicit 1/true also reject,
    // explicit 0/false (exported when the switch is off) allow.
    static boolean rejectFromLink(String value) {
        if (value == null) return true;
        return "1".equals(value) || "true".equalsIgnoreCase(value);
    }

    static boolean http3(boolean reject) {
        return !reject;
    }
}
