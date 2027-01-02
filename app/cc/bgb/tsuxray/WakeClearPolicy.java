package cc.bgb.tsuxray;

/**
 * 熄屏唤醒旧流清理口径 (3913, li 同意): 隧道重启/切节点时核心
 * 按流代次清上一代全部旧流 (核心内完成, 不经这里); 熄屏唤醒
 * 只清长闲置流、不全断。Java 侧只负责在真熄屏后的唤醒时通知
 * 核心一次: 熄屏不足 60 秒的瞥一眼不触发 (免频繁扫流表),
 * 触发后由核心按闲置 >= 300 秒判定清哪些流, 活跃流不动。
 * 事件驱动, 无轮询、无常驻定时、无 WakeLock; 主屏/分身各在
 * 自己的 :tun 进程收自己的广播、清自己的流, 身份分离。
 * 与「切连接网络」开关 (renew/knock) 完全独立, 互不影响。
 */
final class WakeClearPolicy {
    private WakeClearPolicy() {}

    /** 熄屏至少这么久, 唤醒才通知核心清长闲置流。 */
    static final long MIN_SCREEN_OFF_MS = 60_000L;

    /** 核心判定长闲置的门槛 (秒): 闲置达到此值才清。 */
    static final long IDLE_SECONDS = 300L;

    /**
     * 本次唤醒是否通知核心。screenOffElapsedMs 为熄屏时刻
     * (elapsedRealtime), 0 表示没记到熄屏 (进程在熄屏期间
     * 被重建等), 不触发——核心重启本身已按代次清旧流。
     */
    static boolean shouldClear(long screenOffElapsedMs,
                               long nowElapsedMs) {
        if (screenOffElapsedMs <= 0) return false;
        return nowElapsedMs - screenOffElapsedMs >= MIN_SCREEN_OFF_MS;
    }
}
