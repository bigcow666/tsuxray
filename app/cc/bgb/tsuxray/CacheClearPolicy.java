package cc.bgb.tsuxray;

/**
 * Manual-start cache-clear policy, pure and unit-testable.
 * Truth rules (3871 audit): the persisted recovery stack
 * (runtimeDesired + loadPersistedStack) points at
 * config.toml/config-next.toml and xray.json/xray-next.json,
 * and clear runs before validation, so deleting configs or
 * runtime* prefs breaks recovery if the start then fails or
 * the process dies. Configs are atomically rewritten before
 * every start anyway; deleting them gains nothing. Hello/
 * site learning (servers/sites beside the config) and
 * smart-domains.txt are retained by design and recovered by
 * the new core, so the log must say retained, not cleared.
 * Only genuinely stale runtime residue is deleted here;
 * cacheDir is cleared in the background and reported when
 * it actually finishes.
 */
final class CacheClearPolicy {
    private CacheClearPolicy() {}

    static String[] staleFiles() {
        return new String[]{"tun.pid"};
    }

    /** Recovery-critical pref keys cache clear must keep. */
    static boolean keepPrefKey(String key) {
        return key != null && (key.startsWith("runtime")
                || key.equals("activePortSet"));
    }

    static String logLine(int staleCleared) {
        return "手动开启: cache 目录后台清理中, 旧配置与 runtime"
                + " 恢复状态保留 (启动时原子重写配置, 校验失败/被杀"
                + "仍可恢复), hello/site 学习 servers/sites 保留"
                + "由新核心恢复, smart-domains 保留; 智能 DNS"
                + " 学习表/旧连接随新核心清空, 节点/规则/设置保留"
                + (staleCleared > 0
                        ? " (清陈旧文件 " + staleCleared + " 项)" : "");
    }
}
