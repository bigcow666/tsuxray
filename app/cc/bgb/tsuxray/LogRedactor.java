package cc.bgb.tsuxray;

import java.util.HashSet;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Log de-identification, pure and unit-testable. Applied in
 * LogBus on append (memory + file + UI) and again on export,
 * so pre-existing unredacted log files are covered too.
 * Redacts node name/address, look site, conn destination
 * domain/IP, per-app package names, password/token/uuid.
 * Keeps ports, modes, counts, versions, file names, param
 * names and loopback/tunnel-internal addresses so the log
 * stays diagnosable. Signing material is never logged.
 */
final class LogRedactor {
    private LogRedactor() {}

    private static final Pattern URL_USERINFO = Pattern.compile(
            "([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@\\s]+@");
    private static final Pattern BEARER = Pattern.compile(
            "(?i)\\bBearer\\s+\\S+");
    private static final Pattern JWT = Pattern.compile(
            "\\beyJ[A-Za-z0-9_-]+\\.[A-Za-z0-9_-]+\\.[A-Za-z0-9_-]+\\b");
    private static final Pattern JSON_SENSITIVE = Pattern.compile(
            "(?i)(\"(?:password|passwd|pwd|token|secret|uuid|psk"
                    + "|via-password|authorization|server|host|site|sni"
                    + "|remark|address|endpoint)\"\\s*:\\s*\")[^\"]*(\")");
    private static final Pattern KV_SENSITIVE = Pattern.compile(
            "(?i)\\b(password|passwd|pwd|token|secret|uuid|psk"
                    + "|via-password|authorization|auth|key)"
                    + "\\s*[:=]\\s*(?:\"[^\"]*\"|'[^']*'|[^\\s,;\\)\\]]+)");
    private static final Pattern KV_IDENTITY = Pattern.compile(
            "(?i)\\b(server|host|site|sni|domain|addr|address|endpoint"
                    + "|remark|node|name|apps|bypass|packages)"
                    + "\\s*[:=]\\s*(?:\"[^\"]*\"|'[^']*'"
                    + "|[^\\s,;\\)\\]]+(?:,[^\\s,;\\)\\]]+)*)");
    private static final Pattern KV_LOOK = Pattern.compile(
            "(?i)\\blook\\s*=\\s*([^\\s,;\\)\\]&]+)");
    private static final Pattern NODE_QUOTED = Pattern.compile(
            "\\bnode\\s+\"[^\"]*\"");
    private static final Pattern ADDRESS_QUOTED = Pattern.compile(
            "\\baddress\\s+\"[^\"]*\"");
    private static final Pattern SKIP_NODE = Pattern.compile(
            "(导出跳过节点\\s+)\\S+");
    private static final Pattern EMAIL = Pattern.compile(
            "[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}");
    private static final Pattern HOSTPORT_CTX = Pattern.compile(
            "(\\bvia\\s+|on the way to\\s+|->\\s*)"
                    + "([A-Za-z0-9][A-Za-z0-9.-]*)(:\\d{2,5})\\b");
    private static final Pattern IPV6_CANDIDATE = Pattern.compile(
            "\\[?[0-9a-fA-F:]*:[0-9a-fA-F:]+\\]?");
    private static final Pattern IPV4 = Pattern.compile(
            "\\b\\d{1,3}(?:\\.\\d{1,3}){3}\\b");
    private static final Pattern DOMAIN = Pattern.compile(
            "\\b[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?"
                    + "(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?)+\\b");

    private static final Set<String> FILE_EXT = new HashSet<>();
    private static final Set<String> PARAM_NS = new HashSet<>();
    private static final Set<String> LOOK_MODES = new HashSet<>();
    static {
        for (String e : new String[]{"txt", "log", "toml", "json", "yml",
                "yaml", "dat", "java", "go", "sh", "apk", "zip", "md",
                "sock", "pid", "png", "jpg", "jpeg", "gif", "mp4", "conf",
                "cfg", "properties", "xml", "html", "gz", "tar", "aar",
                "jar", "class", "kt", "py"}) FILE_EXT.add(e);
        for (String e : new String[]{"dns", "apps", "names", "gateway",
                "route", "android", "cc", "tun", "smart", "hello",
                "look", "streams"}) PARAM_NS.add(e);
        for (String e : new String[]{"quic", "tls", "obfs", "off", "auto",
                "none", "true", "false"}) LOOK_MODES.add(e);
    }

    static String redact(String s) {
        if (s == null || s.isEmpty()) return s;
        String out = s;
        out = URL_USERINFO.matcher(out).replaceAll("$1<redacted>@");
        out = BEARER.matcher(out).replaceAll("Bearer <redacted>");
        out = JWT.matcher(out).replaceAll("<token>");
        out = JSON_SENSITIVE.matcher(out).replaceAll("$1<redacted>$2");
        out = KV_SENSITIVE.matcher(out).replaceAll("$1=<redacted>");
        out = KV_IDENTITY.matcher(out).replaceAll("$1=<redacted>");
        out = redactLook(out);
        out = NODE_QUOTED.matcher(out).replaceAll("node \"<redacted>\"");
        out = ADDRESS_QUOTED.matcher(out)
                .replaceAll("address \"<redacted>\"");
        out = SKIP_NODE.matcher(out).replaceAll("$1<redacted>");
        out = EMAIL.matcher(out).replaceAll("<redacted>");
        out = redactHostPortCtx(out);
        out = redactIpv6(out);
        out = redactIpv4(out);
        out = redactDomains(out);
        return out;
    }

    // look=<mode> is a mechanism word, look=<site> is identity.
    private static String redactLook(String s) {
        Matcher m = KV_LOOK.matcher(s);
        StringBuffer sb = new StringBuffer();
        while (m.find()) {
            String v = m.group(1);
            String rep = LOOK_MODES.contains(v.toLowerCase(java.util.Locale.US))
                    ? m.group() : "look=<redacted>";
            m.appendReplacement(sb, Matcher.quoteReplacement(rep));
        }
        m.appendTail(sb);
        return sb.toString();
    }

    // Single-label host:port after via / on the way to / ->.
    // FQDN/IP hosts are handled by the domain/IP passes; this
    // catches bare hostnames. Loopback/tunnel-internal kept.
    private static String redactHostPortCtx(String s) {
        Matcher m = HOSTPORT_CTX.matcher(s);
        StringBuffer sb = new StringBuffer();
        while (m.find()) {
            String host = m.group(2);
            String rep = isInternalAddr(host) ? m.group()
                    : m.group(1) + "<redacted>" + m.group(3);
            m.appendReplacement(sb, Matcher.quoteReplacement(rep));
        }
        m.appendTail(sb);
        return sb.toString();
    }

    private static boolean isInternalAddr(String host) {
        return host.equals("127.0.0.1") || host.equals("localhost")
                || host.startsWith("10.9.0.") || host.equals("172.19.0.1");
    }

    private static String redactIpv6(String s) {
        Matcher m = IPV6_CANDIDATE.matcher(s);
        StringBuffer sb = new StringBuffer();
        while (m.find()) {
            String tok = m.group();
            String core = tok.replace("[", "").replace("]", "");
            int colons = 0;
            for (int i = 0; i < core.length(); i++) {
                if (core.charAt(i) == ':') colons++;
            }
            boolean hasHex = core.matches(".*[0-9a-fA-F].*");
            // >=3 colons: v6 literal (times have 2, host:port 1).
            String rep = colons >= 3 && hasHex
                    ? (tok.startsWith("[") ? "[<ip>]" : "<ip>") : tok;
            m.appendReplacement(sb, Matcher.quoteReplacement(rep));
        }
        m.appendTail(sb);
        return sb.toString();
    }

    private static String redactIpv4(String s) {
        Matcher m = IPV4.matcher(s);
        StringBuffer sb = new StringBuffer();
        while (m.find()) {
            String ip = m.group();
            String[] parts = ip.split("\\.");
            boolean valid = true;
            for (String p : parts) {
                if (Integer.parseInt(p) > 255) valid = false;
            }
            String before = s.substring(Math.max(0, m.start() - 10),
                    m.start()).toLowerCase(java.util.Locale.US);
            boolean version = parts[0].equals("0")
                    || before.endsWith("版本") || before.endsWith("版本 ")
                    || before.endsWith(" v") || before.endsWith("version ")
                    || before.endsWith("version");
            String rep = !valid || version || isInternalAddr(ip)
                    ? ip : "<ip>";
            m.appendReplacement(sb, Matcher.quoteReplacement(rep));
        }
        m.appendTail(sb);
        return sb.toString();
    }

    private static String redactDomains(String s) {
        Matcher m = DOMAIN.matcher(s);
        StringBuffer sb = new StringBuffer();
        while (m.find()) {
            String d = m.group();
            String[] labels = d.split("\\.");
            String last = labels[labels.length - 1]
                    .toLowerCase(java.util.Locale.US);
            String first = labels[0].toLowerCase(java.util.Locale.US);
            boolean keep = !last.matches("[a-z][a-z0-9]{1,23}")
                    || FILE_EXT.contains(last)
                    || (labels.length == 2 && PARAM_NS.contains(first))
                    || d.equals("cc.bgb.tsuxray");
            m.appendReplacement(sb,
                    Matcher.quoteReplacement(keep ? d : "<domain>"));
        }
        m.appendTail(sb);
        return sb.toString();
    }
}
