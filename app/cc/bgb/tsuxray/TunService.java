package cc.bgb.tsuxray;

import android.content.Intent;
import android.os.Process;
import android.net.VpnService;
import android.os.ParcelFileDescriptor;

import java.io.File;
import java.io.FileOutputStream;
import java.nio.charset.StandardCharsets;

import hev.htproxy.TProxyService;

public class TunService extends VpnService {
    public static final String ACTION_START = "cc.bgb.tsuxray.TUN_START";
    public static final String ACTION_STOP = "cc.bgb.tsuxray.TUN_STOP";
    // TUN/hev 跑在独立子进程 (:tun): LogBus 静态变量跨进程不共享,
    // 日志与启停确认一律广播回主进程 CoreService, 不能假报。
    public static final String ACTION_EVENT = "cc.bgb.tsuxray.TUN_EVENT";
    public static volatile boolean running = false;
    private static volatile TunService instance;

    private volatile ParcelFileDescriptor tunFd;
    private volatile long token = 0;

    private void event(String kind, String line) {
        try {
            Intent i = new Intent(ACTION_EVENT);
            i.setPackage(getPackageName());
            i.putExtra("kind", kind);
            i.putExtra("line", line == null ? "" : line);
            i.putExtra("pid", Process.myPid());
            i.putExtra("token", token);
            sendBroadcast(i);
        } catch (Exception ignored) {}
    }

    private void log(String line) { event("log", line); }

    // 心跳: 主进程靠它判活。安卓 SELinux/hidepid 下主进程看不到
    // 子进程 /proc, 用 /proc 判活会恒误判死亡、循环重建 TUN。
    private static volatile boolean heartbeatRunning = false;

    private void startHeartbeat() {
        if (heartbeatRunning) return;
        heartbeatRunning = true;
        Thread t = new Thread(() -> {
            while (heartbeatRunning) {
                event("heartbeat", "");
                try { Thread.sleep(2000); } catch (Exception ignored) {}
            }
        }, "tun-heartbeat");
        t.setDaemon(true);
        t.start();
    }

    // 旧 hev/TUN 是否真停干净: running=false 且 fd 已关闭。
    // hev TProxyStartService 幂等, 已运行时再调用无效果, 所以
    // 重启必须等这里为 true 才能起新栈, 否则新参数被吞。
    public static boolean isFullyStopped() {
        TunService s = instance;
        return !running && (s == null || s.tunFd == null);
    }

    // Public IPv4 space only: LAN/private/loopback/link-local/multicast/reserved
    // ranges are excluded so local traffic stays direct.
    private static final String[] PUBLIC_ROUTES = {
            "1.0.0.0/8", "2.0.0.0/7", "4.0.0.0/6", "8.0.0.0/7", "11.0.0.0/8",
            "12.0.0.0/6", "16.0.0.0/4", "32.0.0.0/3", "64.0.0.0/3", "96.0.0.0/6",
            "100.0.0.0/10", "100.128.0.0/9", "101.0.0.0/8", "102.0.0.0/7",
            "104.0.0.0/5", "112.0.0.0/5", "120.0.0.0/6", "124.0.0.0/7",
            "126.0.0.0/8", "128.0.0.0/3", "160.0.0.0/5", "168.0.0.0/8",
            "169.0.0.0/9", "169.128.0.0/10", "169.192.0.0/11", "169.224.0.0/12",
            "169.240.0.0/13", "169.248.0.0/14", "169.252.0.0/15", "169.255.0.0/16",
            "170.0.0.0/7", "172.0.0.0/12", "172.32.0.0/11", "172.64.0.0/10",
            "172.128.0.0/9", "173.0.0.0/8", "174.0.0.0/7", "176.0.0.0/4",
            "192.0.1.0/24", "192.0.3.0/24", "192.0.4.0/22", "192.0.8.0/21",
            "192.0.16.0/20", "192.0.32.0/19", "192.0.64.0/18", "192.0.128.0/17",
            "192.1.0.0/16", "192.2.0.0/15", "192.4.0.0/14", "192.8.0.0/13",
            "192.16.0.0/12", "192.32.0.0/11", "192.64.0.0/10", "192.128.0.0/11",
            "192.160.0.0/13", "192.169.0.0/16", "192.170.0.0/15", "192.172.0.0/14",
            "192.176.0.0/12", "192.192.0.0/10", "193.0.0.0/8", "194.0.0.0/7",
            "196.0.0.0/7", "198.0.0.0/12", "198.16.0.0/15", "198.20.0.0/14",
            "198.24.0.0/13", "198.32.0.0/12", "198.48.0.0/15", "198.50.0.0/16",
            "198.51.0.0/18", "198.51.64.0/19", "198.51.96.0/22", "198.51.101.0/24",
            "198.51.102.0/23", "198.51.104.0/21", "198.51.112.0/20",
            "198.51.128.0/17", "198.52.0.0/14", "198.56.0.0/13", "198.64.0.0/10",
            "198.128.0.0/9", "199.0.0.0/8", "200.0.0.0/7", "202.0.0.0/8",
            "203.0.0.0/18", "203.0.64.0/19", "203.0.96.0/20", "203.0.112.0/24",
            "203.0.114.0/23", "203.0.116.0/22", "203.0.120.0/21", "203.0.128.0/17",
            "203.1.0.0/16", "203.2.0.0/15", "203.4.0.0/14", "203.8.0.0/13",
            "203.16.0.0/12", "203.32.0.0/11", "203.64.0.0/10", "203.128.0.0/9",
            "204.0.0.0/6", "208.0.0.0/4"
    };

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        instance = this;
        if (intent != null && ACTION_STOP.equals(intent.getAction())) {
            heartbeatRunning = false;
            stopTun();
            stopSelf();
            return START_NOT_STICKY;
        }
        token = intent != null ? intent.getLongExtra("token", 0) : 0;
        // 先上报 pid: 主进程切换时靠它杀子进程清 hev native 状态。
        event("starting", "");
        startHeartbeat();
        try {
            File pf = new File(getFilesDir(), "tun.pid");
            try (FileOutputStream out = new FileOutputStream(pf)) {
                out.write(String.valueOf(Process.myPid())
                        .getBytes(StandardCharsets.UTF_8));
            }
        } catch (Exception ignored) {}
        int port = intent != null ? intent.getIntExtra("port", 1080) : 1080;
        String bypass = intent != null ? intent.getStringExtra("bypass") : "";
        int appMode = intent != null ? intent.getIntExtra("appMode", 0) : 0;
        // 旧实例残留时先强制停干净再按新参数启动, 不许因
        // running=true 忽略新启动 (hev 幂等, 旧会话会一直残留)。
        if (running || tunFd != null) {
            log("TUN 旧实例残留, 先强制停止再按新参数启动");
            stopTun();
        }
        startTun(port, bypass == null ? "" : bypass, appMode);
        // NOT_STICKY: 子进程被主进程主动杀掉清 hev 状态时, 系统不能
        // 以 null intent 自动拉起旧 TUN 与新 TUN 抢 VPN 接口。
        // 异常死亡由主进程 CoreService 监控 pid 后重建。
        return START_NOT_STICKY;
    }

    private synchronized void startTun(int port, String bypass, int appMode) {
        try {
            Builder builder = new Builder();
            builder.setSession("TsuXray");
            builder.setMtu(1500);
            builder.addAddress("172.19.0.1", 30);
            builder.addAddress("fd00::2", 128);
            for (String route : PUBLIC_ROUTES) {
                int slash = route.indexOf('/');
                builder.addRoute(route.substring(0, slash),
                        Integer.parseInt(route.substring(slash + 1)));
            }
            builder.addRoute("::", 0);
            builder.addDnsServer("1.1.1.1");
            if (appMode == 1) {
                // Whitelist: only listed apps enter TUN; own app excluded by omission.
                int added = 0;
                for (String pkg : bypass.split("[,，\\s]+")) {
                    pkg = pkg.trim();
                    if (pkg.isEmpty() || pkg.equals(getPackageName())) continue;
                    try {
                        builder.addAllowedApplication(pkg);
                        added++;
                        log("TUN 白名单: " + pkg);
                    } catch (Exception e) {
                        log("TUN 白名单包名无效: " + pkg);
                    }
                }
                if (added == 0) log("警告: 白名单为空, 没有应用走 TUN");
            } else {
                builder.addDisallowedApplication(getPackageName());
                if (appMode == 2) {
                    for (String pkg : bypass.split("[,，\\s]+")) {
                        pkg = pkg.trim();
                        if (pkg.isEmpty() || pkg.equals(getPackageName())) continue;
                        try {
                            builder.addDisallowedApplication(pkg);
                            log("TUN 绕过: " + pkg);
                        } catch (Exception e) {
                            log("TUN 绕过包名无效: " + pkg);
                        }
                    }
                }
            }
            tunFd = builder.establish();
            if (tunFd == null) {
                log("TUN 建立失败: establish 返回 null");
                event("failed", "");
                stopSelf();
                return;
            }
            String cfg = "tunnel:\n"
                    + "  mtu: 1500\n"
                    + "  ipv4: 172.19.0.1\n"
                    + "  ipv6: 'fd00::2'\n"
                    + "  icmp: 'reply'\n"
                    + "socks5:\n"
                    + "  port: " + port + "\n"
                    + "  address: 127.0.0.1\n"
                    + "  udp: 'udp'\n"
                    + "misc:\n"
                    + "  log-level: warn\n";
            File f = new File(getFilesDir(), "hev.yml");
            try (FileOutputStream out = new FileOutputStream(f)) {
                out.write(cfg.getBytes(StandardCharsets.UTF_8));
            }
            boolean ok = TProxyService.TProxyStartService(f.getAbsolutePath(), tunFd.getFd());
            running = ok;
            log(ok ? "TUN 已启动, 规则分流生效 (局域网直连), 子进程 pid="
                    + Process.myPid() + ", hev 指向 127.0.0.1:" + port
                    : "TUN 启动失败: hev 返回 false");
            event(ok ? "started" : "failed", "");
            if (!ok) {
                stopTun();
                stopSelf();
            }
        } catch (Exception e) {
            log("TUN 启动失败: " + e);
            event("failed", "");
            running = false;
            if (tunFd != null) {
                try { tunFd.close(); } catch (Exception ignored) {}
                tunFd = null;
            }
            stopSelf();
        }
    }

    private synchronized void stopTun() {
        boolean wasActive = running || tunFd != null;
        if (running) {
            // TProxyStopService 阻塞等 hev 工作线程结束才返回。
            try { TProxyService.TProxyStopService(); } catch (Exception ignored) {}
        }
        running = false;
        if (tunFd != null) {
            try { tunFd.close(); } catch (Exception ignored) {}
            tunFd = null;
        }
        if (wasActive) {
            log("TUN 已停止确认 (hev 已停, fd 已关闭)");
            event("stopped", "");
        }
    }

    @Override
    public void onRevoke() {
        stopTun();
        super.onRevoke();
    }

    @Override
    public void onDestroy() {
        heartbeatRunning = false;
        stopTun();
        if (instance == this) instance = null;
        super.onDestroy();
    }
}
