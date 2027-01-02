package cc.bgb.tsuxray;

/**
 * 「切连接网络」合并开关口径 (3910, li 2027-01-02 同意加):
 * 节点字段 cutNet 默认关, 打开同时 renew-flows=true+knock=true,
 * 关同时 false。优先级写死防打架:
 * 1) 高级 TOML 粘贴显式写的 renew-flows/knock 逐键优先
 *    (沿用全 App 粘贴优先, 导入整份官方配置不被开关冲掉);
 * 2) 节点开关 cutNet (字段存在时) 覆盖高级参数表单 adv
 *    里的 renew-flows/knock (advLines 跳过这两键);
 * 3) 无 cutNet 字段的存量节点完全按旧口径 (粘贴>adv>默认:
 *    renew 默认关、knock 官方默认开但 renew 关时惰性),
 *    开关初始态按生效 renew 显示, 没拨动保存不写字段,
 *    存量行为零变化、不误开不误关。
 */
final class CutNetPolicy {
    private CutNetPolicy() {}

    /** 只认 true/false/1/0, 其余返回 null (不认不猜)。 */
    static Boolean parseBool(String v) {
        if (v == null) return null;
        String s = v.trim().toLowerCase(java.util.Locale.ROOT);
        if ("true".equals(s) || "1".equals(s)) return Boolean.TRUE;
        if ("false".equals(s) || "0".equals(s)) return Boolean.FALSE;
        return null;
    }

    private static boolean boolOr(String v, boolean dflt) {
        Boolean b = parseBool(v);
        return b == null ? dflt : b;
    }

    /** 生效 renew: 粘贴 > 开关字段 > adv 表单 > 默认关。 */
    static boolean effectiveRenew(boolean fieldPresent, boolean field,
                                  String pasteRenew, String advRenew,
                                  boolean legacyTomlOnly) {
        Boolean p = parseBool(pasteRenew);
        if (p != null) return p;
        if (fieldPresent) return field;
        if (legacyTomlOnly) return false;
        return boolOr(advRenew, false);
    }

    /** 生效 knock: 粘贴 > 开关字段 > adv 表单 > 官方默认开。 */
    static boolean effectiveKnock(boolean fieldPresent, boolean field,
                                  String pasteKnock, String advKnock,
                                  boolean legacyTomlOnly) {
        Boolean p = parseBool(pasteKnock);
        if (p != null) return p;
        if (fieldPresent) return field;
        if (legacyTomlOnly) return true;
        return boolOr(advKnock, true);
    }

    /** 编辑页开关初始态: 有字段按字段, 无字段按生效 renew
     *  (renew 是命门, knock 默认开; renew 开即整套在跑)。 */
    static boolean switchInitial(boolean fieldPresent, boolean field,
                                 String pasteRenew, String advRenew,
                                 boolean legacyTomlOnly) {
        if (fieldPresent) return field;
        return effectiveRenew(false, false, pasteRenew, advRenew,
                legacyTomlOnly);
    }

    /** 保存是否写 cutNet 字段: 新节点/已有字段/用户拨动过才写;
     *  存量没拨动不写, 旧 adv/粘贴口径原样保留。 */
    static boolean shouldWriteField(boolean oldPresent, boolean touched,
                                    boolean isNew) {
        return isNew || oldPresent || touched;
    }

    /** 生成配置的开关行: 无字段不写 (旧口径); 有字段写两键,
     *  粘贴已写的那键跳过防重复键 (粘贴逐键优先)。 */
    static String configLines(boolean fieldPresent, boolean field,
                              boolean pasteHasRenew,
                              boolean pasteHasKnock) {
        if (!fieldPresent) return "";
        StringBuilder sb = new StringBuilder();
        if (!pasteHasRenew)
            sb.append("renew-flows = ").append(field).append('\n');
        if (!pasteHasKnock)
            sb.append("knock = ").append(field).append('\n');
        return sb.toString();
    }
}
