package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.LogRedactorTest */
public final class LogRedactorTest {
    private static void has(String in, String needle, String name) {
        String out = LogRedactor.redact(in);
        if (out == null || !out.contains(needle)) throw new AssertionError(
                name + ": want contains <" + needle + "> got <" + out + ">");
        System.out.println("PASS " + name);
    }
    private static void lacks(String in, String needle, String name) {
        String out = LogRedactor.redact(in);
        if (out != null && out.contains(needle)) throw new AssertionError(
                name + ": must not contain <" + needle + "> got <" + out + ">");
        System.out.println("PASS " + name);
    }
    public static void main(String[] args) {
        // Node name + address (core androidtun format).
        String node = "yamabiko: node \"my-node-name\" via node.example.net:8443"
                + " (transport=udp obfs=false)";
        lacks(node, "my-node-name", "node-name-redacted");
        lacks(node, "example.net", "node-addr-redacted");
        has(node, "transport=udp", "node-transport-kept");
        has(node, ":8443", "node-port-kept");
        lacks("node \"n1\" address \"203.0.113.7:443\": dial timeout",
                "203.0.113.7", "node-ip-redacted");
        // Conn destination domain / IP, port kept.
        lacks("[conn] 建立 tcp:video.example.com:443", "example.com",
                "conn-domain-redacted");
        has("[conn] 建立 tcp:video.example.com:443", ":443",
                "conn-port-kept");
        lacks("accepted tcp:198.51.100.23:53", "198.51.100.23",
                "accepted-ip-redacted");
        lacks("[conn] 拒绝 IPv6 2001:db8:1:2::5 原因=IPv6拦截",
                "2001:db8", "ipv6-redacted");
        lacks("dialing TCP to [2001:db8::9]:443", "2001:db8",
                "ipv6-bracket-redacted");
        // Look site (single label and FQDN) + server in one line.
        lacks("nothing arrives behind a hello that asks for www.example.org,"
                + " on the way to 203.0.113.9:443", "example.org",
                "look-site-redacted");
        lacks("look site=google server=203.0.113.9", "google",
                "site-kv-redacted");
        has("look=quic hello=browser", "look=quic", "look-mode-kept");
        // App list package names (TunService format).
        lacks("TUN 白名单: org.telegram.messenger", "telegram",
                "app-pkg-redacted");
        lacks("TUN 绕过: com.example.chat", "com.example",
                "bypass-pkg-redacted");
        has("TUN 白名单个数: 3 个应用进 TUN", "3 个应用",
                "app-count-kept");
        // Password / token in kv, JSON, URL, Bearer, share link.
        lacks("password=hunter2secret server=x", "hunter2secret",
                "password-kv-redacted");
        lacks("{\"password\": \"hunter2secret\", \"port\": 443}",
                "hunter2secret", "password-json-redacted");
        lacks("token: abcdef0123456789", "abcdef0123456789",
                "token-kv-redacted");
        lacks("Authorization: Bearer abcdef0123456789", "abcdef0123456789",
                "bearer-redacted");
        lacks("tsubasa://node.example.net:8443?password=hunter2secret&look=quic",
                "hunter2secret", "link-password-redacted");
        lacks("tsubasa://node.example.net:8443?password=hunter2secret&look=quic",
                "example.net", "link-host-redacted");
        lacks("https://user:hunter2secret@dav.example.net/backup.json",
                "hunter2secret", "url-userinfo-redacted");
        lacks("uuid=123e4567-e89b-12d3-a456-426614174000",
                "123e4567", "uuid-redacted");
        // Digit-ending package names must not leak (3874).
        lacks("TUN 白名单: com.example.app2", "app2",
                "digit-pkg-redacted");
        lacks("TUN 绕过: org.example.chat123", "chat123",
                "digit-pkg3-redacted");
        has("streams.http3=false", "streams.http3",
                "streams-param-kept");
        // Diagnostics that must survive: versions, files, params, loopback.
        has("版本 0.2.0.6 核心 313.71", "0.2.0.6", "version-kept");
        has("smart-domains.txt 生成失败 config.toml", "smart-domains.txt",
                "filename-kept");
        has("dns.enabled=false apps.smart-dns=true", "dns.enabled",
                "param-name-kept");
        has("SOCKS 127.0.0.1:1080", "127.0.0.1", "loopback-kept");
        has("13:37:57 [mono=123456] tunnel up", "13:37:57",
                "timestamp-kept");
        // Null / empty pass through.
        if (LogRedactor.redact(null) != null) throw new AssertionError("null");
        if (!"".equals(LogRedactor.redact(""))) throw new AssertionError("empty");
        System.out.println("ALL PASS");
    }
}
