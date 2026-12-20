package cc.bgb.tsuxray;

import java.net.InetAddress;
import java.net.ServerSocket;
import java.security.SecureRandom;
import java.util.Set;

// control 端口选择: 不再写死 9301。分身空间/多实例共享同一
// 网络命名空间, 写死端口第二实例必撞。每次启动核心前随机选
// 一个当前空闲的回环端口 (探测绑定确认空闲后释放, 核心随即
// 绑定; 极小竞态由 CoreService 启动前复查兜底重选)。
final class ControlPort {
    private static final SecureRandom RNG = new SecureRandom();
    // 高位随机段, 避开常用服务与用户 SOCKS 端口常见区。
    static final int RANGE_LO = 20000;
    static final int RANGE_HI = 60000;

    private ControlPort() {}

    static boolean isFree(int port) {
        if (port < 1 || port > 65535) return false;
        try (ServerSocket ss = new ServerSocket()) {
            ss.setReuseAddress(false);
            ss.bind(new java.net.InetSocketAddress(
                    InetAddress.getByName("127.0.0.1"), port));
            return true;
        } catch (Exception e) {
            return false;
        }
    }

    // 随机选空闲端口, 避开 used (用户端口/活动栈端口等)。
    // 探测绑定逐个确认; 多轮失败后退回系统分配 (bind 0)。
    static int pickFree(Set<Integer> used) {
        for (int i = 0; i < 64; i++) {
            int p = RANGE_LO + RNG.nextInt(RANGE_HI - RANGE_LO);
            if (used != null && used.contains(p)) continue;
            if (isFree(p)) return p;
        }
        try (ServerSocket ss = new ServerSocket()) {
            ss.bind(new java.net.InetSocketAddress(
                    InetAddress.getByName("127.0.0.1"), 0));
            int p = ss.getLocalPort();
            if (p > 0 && (used == null || !used.contains(p))) return p;
        } catch (Exception ignored) {}
        // 兜底: 线性扫高位段。
        for (int p = RANGE_LO; p < RANGE_HI; p++) {
            if (used != null && used.contains(p)) continue;
            if (isFree(p)) return p;
        }
        // 全段被占的极端兜底也不写死固定口 (分身必撞): 随机返一个,
        // 绑定失败由调用方启动失败/复查路径处理。
        return RANGE_LO + RNG.nextInt(RANGE_HI - RANGE_LO);
    }
}
