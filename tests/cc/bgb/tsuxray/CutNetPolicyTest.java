package cc.bgb.tsuxray;

/** Plain-main unit test. Run: java cc.bgb.tsuxray.CutNetPolicyTest */
public final class CutNetPolicyTest {
    private static void eq(Object want, Object got, String what) {
        if (want == null ? got != null : !want.equals(got))
            throw new AssertionError(what + ": want " + want
                    + " got " + got);
        System.out.println("PASS " + what + "=" + got);
    }

    public static void main(String[] args) {
        // 默认关: 无字段无 adv 无粘贴, renew 关 knock 默认开惰性。
        eq(false, CutNetPolicy.effectiveRenew(false, false, "", "",
                false), "default renew off");
        eq(true, CutNetPolicy.effectiveKnock(false, false, "", "",
                false), "default knock official on inert");
        eq(false, CutNetPolicy.switchInitial(false, false, "", "",
                false), "default switch off");
        eq("", CutNetPolicy.configLines(false, false, false, false),
                "legacy no switch lines");

        // 开关开: 两键同 true; 关: 两键同 false。
        eq("renew-flows = true\nknock = true\n",
                CutNetPolicy.configLines(true, true, false, false),
                "switch on lines");
        eq("renew-flows = false\nknock = false\n",
                CutNetPolicy.configLines(true, false, false, false),
                "switch off lines");

        // 开关覆盖 adv 表单 (adv 两键被 advLines 跳过, 生效按开关)。
        eq(true, CutNetPolicy.effectiveRenew(true, true, "",
                "false", false), "switch on beats adv renew false");
        eq(false, CutNetPolicy.effectiveKnock(true, false, "",
                "true", false), "switch off beats adv knock true");

        // 粘贴逐键优先于开关, 且生成行跳过粘贴已写键防重复。
        eq(false, CutNetPolicy.effectiveRenew(true, true, "false",
                "", false), "paste renew beats switch");
        eq(true, CutNetPolicy.effectiveKnock(true, false, "true",
                "", false), "paste knock beats switch");
        eq("knock = true\n",
                CutNetPolicy.configLines(true, true, true, false),
                "paste renew written, switch knock only");
        eq("",
                CutNetPolicy.configLines(true, true, true, true),
                "paste both written, no switch lines");

        // 存量无字段: adv renew=true 原样生效, 开关初始显示开,
        // 没拨动保存不写字段 (行为零变化)。
        eq(true, CutNetPolicy.effectiveRenew(false, false, "",
                "true", false), "legacy adv renew kept");
        eq(true, CutNetPolicy.switchInitial(false, false, "",
                "true", false), "legacy switch shows on");
        eq(false, CutNetPolicy.shouldWriteField(false, false, false),
                "legacy untouched no field");
        eq(true, CutNetPolicy.shouldWriteField(false, true, false),
                "touched writes field");
        eq(true, CutNetPolicy.shouldWriteField(true, false, false),
                "existing field kept");
        eq(true, CutNetPolicy.shouldWriteField(false, false, true),
                "new node writes field");

        // legacy TOML-only: adv 不生效, 粘贴才算。
        eq(false, CutNetPolicy.effectiveRenew(false, false, "",
                "true", true), "legacy toml-only adv ignored");
        eq(true, CutNetPolicy.effectiveRenew(false, false, "true",
                "", true), "legacy toml-only paste counts");

        // 坏值不认不猜: 按下一层/默认。
        eq(null, CutNetPolicy.parseBool("yes"), "bad bool null");
        eq(false, CutNetPolicy.effectiveRenew(false, false, "yes",
                "", false), "bad paste falls to default");
    }
}
