package cc.bgb.tsuxray;

import java.util.Arrays;
import java.util.List;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.CacheClearPolicyTest */
public final class CacheClearPolicyTest {
    private static void eq(boolean got, boolean want, String name) {
        if (got != want) throw new AssertionError(name + ": " + got);
        System.out.println("PASS " + name);
    }
    public static void main(String[] args) {
        List<String> stale = Arrays.asList(CacheClearPolicy.staleFiles());
        // Persisted recovery (runtimeDesired + loadPersistedStack)
        // points at these; cache clear must not delete them.
        for (String keep : new String[]{"config.toml", "config-next.toml",
                "xray.json", "xray-next.json", "forwarder.json", "hev.yml",
                "servers", "sites", "smart-domains.txt"}) {
            eq(stale.contains(keep), false, "keeps-" + keep);
        }
        eq(stale.contains("tun.pid"), true, "clears-tun-pid");
        // Runtime recovery prefs survive; unrelated keys untouched
        // either way (policy only ever names runtime keys).
        eq(CacheClearPolicy.keepPrefKey("runtimeDesired"), true,
                "keep-runtimeDesired");
        eq(CacheClearPolicy.keepPrefKey("runtimeConfigFile"), true,
                "keep-runtimeConfigFile");
        eq(CacheClearPolicy.keepPrefKey("runtimeXrayFile"), true,
                "keep-runtimeXrayFile");
        eq(CacheClearPolicy.keepPrefKey("runtimePort"), true,
                "keep-runtimePort");
        // Log line must tell the truth: servers/sites retained and
        // recovered, cache dir clearing in background, not done.
        String line = CacheClearPolicy.logLine(1);
        eq(line.contains("servers/sites"), true, "log-names-servers-sites");
        eq(line.contains("保留"), true, "log-says-retained");
        eq(line.contains("后台"), true, "log-cache-background");
        eq(line.contains("已自动清旧缓存"), false, "log-no-false-cleared");
        System.out.println("ALL PASS");
    }
}
