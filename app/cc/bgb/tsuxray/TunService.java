package cc.bgb.tsuxray;

import android.content.Context;
import android.content.Intent;
import android.os.Build;
import android.os.Process;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.net.VpnService;
import android.os.ParcelFileDescriptor;

import java.io.BufferedInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.security.MessageDigest;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;

import hev.htproxy.TProxyService;
import mobile.Mobile;
import mobile.Protector;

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
    // 当前会话模式: false=hev->Xray (普通节点), true=gomobile 集成核心
    // TUN 直喂 (tsubasa 节点 + TUN 开, 不启 Xray/hev/yamabiko 子进程)。
    private volatile boolean integratedMode = false;
    // 集成核心已确认启动 (Mobile.startTun 返回成功) 后才监视 tunRunning,
    // 启动期间/主动停止期间的 false 不误报核心死亡。
    private volatile boolean integratedStarted = false;
    private volatile boolean integratedStopping = false;
    private volatile boolean logPollerRunning = false;
    private volatile long integratedGen = 0;
    // 本进程已加载的集成核心选中名: null=尚未触碰 Mobile (gojni 未加载),
    // "builtin"=内置, 其余=下载/导入版 tag。native 库加载后换不掉,
    // 与当前选中不一致时只能上报 failed 让 CoreService 杀 :tun 重建。
    private static volatile String loadedGojniName = null;
    // CoreService 经 intent 传来的选中值/hash: SharedPreferences 跨进程
    // 缓存不可靠 (:tun 残留进程可能读到旧 gojniSelected), intent 为准,
    // 缺失时才回退读 prefs。
    private volatile String intentGojniSelected = null;
    private volatile String intentGojniHash = null;

    // token 必须由会话 final 捕获传入, 不读实例字段: 旧会话线程
    // 迟到的 started/failed/stopped 广播带旧 token, 主进程按 token
    // 守卫丢弃, 不会误杀/误报新会话。
    private void event(String kind, String line, long sessionToken) {
        try {
            Intent i = new Intent(ACTION_EVENT);
            i.setPackage(getPackageName());
            i.putExtra("kind", kind);
            i.putExtra("line", line == null ? "" : line);
            i.putExtra("pid", Process.myPid());
            i.putExtra("token", sessionToken);
            sendBroadcast(i);
        } catch (Exception ignored) {}
    }

    private void log(String line, long sessionToken) {
        event("log", line, sessionToken);
    }

    // ---------- 分身双 VPN 共存: :tun 进程绑物理网络 ----------
    // 主系统与分身同时开 TsuXray 时, 分身底层网络变成主系统
    // VPN, 分身 socket 的 protect 只能绕分身自己的 TUN, 绕不过
    // 主系统那层, UDP 发包被系统拒 (operation not permitted,
    // 上行丢包 65%); 关主系统只开分身正常。解法: 启动核心前
    // 把 :tun 进程 bindProcessToNetwork 到物理网络 (非 VPN),
    // 核心新建 socket 直接走物理网, 绕开两个 VPN; builder 同
    // 时 setUnderlyingNetworks 声明底层是物理网, 不让系统把
    // 主系统 VPN 当本 VPN 的底层。找不到物理网络时不绑、保持
    // 原 protect 路径, 日志明示。网络切换靠回调重绑: 已建
    // socket 不受影响 (绑进程只作用于新建 socket), 核心重连/
    // hop 新建的 socket 走新物理网, 不比现状差。
    private volatile Network boundPhysicalNetwork = null;
    private volatile ConnectivityManager.NetworkCallback physicalCallback = null;
    private volatile long physicalBoundAtMs = 0;
    // caps 回调触发重扫的节流时刻: 非绑蜂窝变好也要有机会接管
    // (守卫盲区), 但 caps 高频更新不能每次全量扫描 (发热)。
    private volatile long lastCapsRescanMs = 0;
    private volatile long protectFailCount = 0;
    private volatile long lastProtectFailLogMs = 0;

    private ConnectivityManager connectivityManager() {
        try {
            return (ConnectivityManager)
                    getSystemService(Context.CONNECTIVITY_SERVICE);
        } catch (Exception e) {
            return null;
        }
    }

    // 物理网络挑选与测速 underlyingNetwork 同口径 (归档 67):
    // 非 VPN + INTERNET + 已验证, WiFi/有线优先于蜂窝。已验证
    // 是硬门槛不是权重: 只有未验证 WiFi 时宁可不绑走 protect,
    // 也不把核心绑到无网 WiFi 的死路上 (2026-12-22 断联复盘);
    // 验证恢复后回调重扫自动绑上。
    private Network bestPhysicalNetwork(ConnectivityManager cm) {
        if (cm == null) return null;
        try {
            Network best = null;
            int bestScore = -1;
            for (Network net : cm.getAllNetworks()) {
                NetworkCapabilities caps = cm.getNetworkCapabilities(net);
                if (caps == null) continue;
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
                    continue;
                }
                if (!caps.hasCapability(
                        NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
                    continue;
                }
                if (!caps.hasCapability(
                        NetworkCapabilities.NET_CAPABILITY_VALIDATED)) {
                    continue;
                }
                int score = 10;
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                        || caps.hasTransport(
                                NetworkCapabilities.TRANSPORT_ETHERNET)) {
                    score += 4;
                } else if (caps.hasTransport(
                        NetworkCapabilities.TRANSPORT_CELLULAR)) {
                    score += 2;
                }
                if (score > bestScore) {
                    bestScore = score;
                    best = net;
                }
            }
            return best;
        } catch (Exception e) {
            return null;
        }
    }

    private String describeNetwork(ConnectivityManager cm, Network net) {
        if (net == null) return "无";
        String kind = "其他";
        boolean validated = false;
        try {
            NetworkCapabilities caps = cm.getNetworkCapabilities(net);
            if (caps != null) {
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) {
                    kind = "WiFi";
                } else if (caps.hasTransport(
                        NetworkCapabilities.TRANSPORT_ETHERNET)) {
                    kind = "有线";
                } else if (caps.hasTransport(
                        NetworkCapabilities.TRANSPORT_CELLULAR)) {
                    kind = "蜂窝";
                } else if (caps.hasTransport(
                        NetworkCapabilities.TRANSPORT_VPN)) {
                    kind = "VPN";
                }
                validated = caps.hasCapability(
                        NetworkCapabilities.NET_CAPABILITY_VALIDATED);
            }
        } catch (Exception ignored) {}
        return kind + " " + net + (validated ? " 已验证" : " 未验证");
    }

    // 绑/重绑物理网络。initial=true 是启动时首次绑定 (找不到也
    // 打日志); 回调触发时只在绑定对象变化时打, 防刷屏。日志带
    // 距上次绑定的秒数, 能看出 EPERM 是否只出现在启动/切换窗
    // 口 (用户换节点重连即恢复, 瞬时问题与持续问题要分清)。
    private synchronized void bindPhysicalNetwork(long sessionToken,
                                                  boolean initial) {
        ConnectivityManager cm = connectivityManager();
        Network best = bestPhysicalNetwork(cm);
        if (best != null && best.equals(boundPhysicalNetwork)) {
            // 补绑断言: 系统可能已清掉进程绑定/underlying 声明
            // (网络抖动/系统回收), best 没变不等于绑定还在。
            // 这里只由 onAvailable/onLost/节流重扫到达, caps
            // 高频路径在守卫处已早退, 不会高频 binder IPC。
            try { cm.bindProcessToNetwork(best); }
            catch (Exception ignored) {}
            try { setUnderlyingNetworks(new Network[]{best}); }
            catch (Exception ignored) {}
            return;
        }
        long now = System.currentTimeMillis();
        long sinceBindSec = physicalBoundAtMs == 0 ? -1
                : (now - physicalBoundAtMs) / 1000;
        if (best == null) {
            if (boundPhysicalNetwork != null) {
                try { cm.bindProcessToNetwork(null); }
                catch (Exception ignored) {}
                // underlying 声明一并清掉: 不清系统仍把已消失
                // 的 WiFi 当本 VPN 底层, 恢复判读全错位。
                try { setUnderlyingNetworks(null); }
                catch (Exception ignored) {}
                log("物理网络绑定: 原绑定的 "
                        + describeNetwork(cm, boundPhysicalNetwork)
                        + " 已消失且无其他物理网络, 解除绑定回退"
                        + " protect 路径 (距上次绑定 " + sinceBindSec
                        + " 秒)", sessionToken);
                boundPhysicalNetwork = null;
                physicalBoundAtMs = now;
            } else if (initial) {
                log("物理网络绑定: 找不到物理网络 (只有 VPN 可见?),"
                        + " 不绑, 保持 protect 路径", sessionToken);
            }
            return;
        }
        boolean ok = false;
        try { ok = cm.bindProcessToNetwork(best); }
        catch (Exception ignored) {}
        if (ok) {
            boundPhysicalNetwork = best;
            physicalBoundAtMs = now;
            // 底层网络声明同步更新, 系统不再拿别的 VPN 当底层。
            try { setUnderlyingNetworks(new Network[]{best}); }
            catch (Exception ignored) {}
            log("物理网络绑定: :tun 进程已绑 "
                    + describeNetwork(cm, best)
                    + (initial ? " (启动绑定)"
                            : " (网络切换重绑, 距上次绑定 "
                                    + sinceBindSec + " 秒)"),
                    sessionToken);
        } else {
            log("物理网络绑定: 绑 " + describeNetwork(cm, best)
                    + " 失败, 保持 protect 路径", sessionToken);
        }
    }

    private void registerPhysicalCallback(final long sessionToken) {
        if (physicalCallback != null) return;
        ConnectivityManager cm = connectivityManager();
        if (cm == null) return;
        try {
            NetworkRequest req = new NetworkRequest.Builder()
                    .addCapability(
                            NetworkCapabilities.NET_CAPABILITY_INTERNET)
                    .addCapability(
                            NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                    .build();
            ConnectivityManager.NetworkCallback cb =
                    new ConnectivityManager.NetworkCallback() {
                        @Override
                        public void onAvailable(Network network) {
                            bindPhysicalNetwork(token, false);
                        }
                        @Override
                        public void onLost(Network network) {
                            bindPhysicalNetwork(token, false);
                        }
                        @Override
                        public void onCapabilitiesChanged(
                                Network network,
                                NetworkCapabilities caps) {
                            // caps 变化含带宽估计等高频更新, 每次
                            // 全量扫描 (getAllNetworks + 逐个
                            // getNetworkCapabilities binder IPC)
                            // 是纯浪费且静默无日志。用回调自带的
                            // caps 先判, 不扫:
                            // - 已绑网络仍 INTERNET+已验证: 最优
                            //   不变, return (变差丢验证时落到
                            //   下面重扫; 消失有 onLost)。
                            // - 非绑网络已验证 WiFi/有线: 可能抢
                            //   过当前绑定, 重扫。
                            // - 非绑蜂窝/其他已验证: 评分一般抢
                            //   不过已验证 WiFi, 但绑定网络实际
                            //   变差/评分口径变化时不能永远盲区,
                            //   30 秒节流重扫一次 (caps 高频更新
                            //   不全量扫, 发热守卫不破)。
                            // - 未绑任何网络: 只有已验证才重扫,
                            //   未验证 caps 更新不扫 (新网络出现
                            //   有 onAvailable)。
                            Network bound = boundPhysicalNetwork;
                            boolean validated = caps != null
                                    && caps.hasCapability(
                                        NetworkCapabilities
                                            .NET_CAPABILITY_VALIDATED);
                            if (bound != null
                                    && network.equals(bound)) {
                                if (validated && caps.hasCapability(
                                        NetworkCapabilities
                                            .NET_CAPABILITY_INTERNET)) {
                                    return;
                                }
                            } else if (!validated) {
                                return;
                            } else if (bound != null
                                    && !caps.hasTransport(
                                            NetworkCapabilities
                                                .TRANSPORT_WIFI)
                                    && !caps.hasTransport(
                                            NetworkCapabilities
                                                .TRANSPORT_ETHERNET)) {
                                long now = System.currentTimeMillis();
                                if (now - lastCapsRescanMs < 30000) {
                                    return;
                                }
                                lastCapsRescanMs = now;
                            }
                            bindPhysicalNetwork(token, false);
                        }
                    };
            cm.registerNetworkCallback(req, cb);
            physicalCallback = cb;
        } catch (Exception e) {
            log("物理网络绑定: 注册网络回调失败 (" + e
                    + "), 网络切换时不会自动重绑", sessionToken);
        }
    }

    private synchronized void unbindPhysicalNetwork() {
        ConnectivityManager cm = connectivityManager();
        if (cm != null && physicalCallback != null) {
            try { cm.unregisterNetworkCallback(physicalCallback); }
            catch (Exception ignored) {}
        }
        physicalCallback = null;
        if (cm != null && boundPhysicalNetwork != null) {
            try { cm.bindProcessToNetwork(null); }
            catch (Exception ignored) {}
        }
        try { setUnderlyingNetworks(null); }
        catch (Exception ignored) {}
        boundPhysicalNetwork = null;
        physicalBoundAtMs = 0;
    }

    // protect 包装: 失败限频打日志并计数, 带距绑定秒数区分
    // 启动/切换窗口的瞬时失败与持续失败。返回值原样给核心,
    // 核心据此决定 socket 用不用, 行为不变。
    private boolean protectWithLog(int fd, long sessionToken) {
        boolean ok = protect(fd);
        if (!ok) {
            long count = ++protectFailCount;
            long now = System.currentTimeMillis();
            if (count == 1 || now - lastProtectFailLogMs > 60000) {
                lastProtectFailLogMs = now;
                long sinceBindSec = physicalBoundAtMs == 0 ? -1
                        : (now - physicalBoundAtMs) / 1000;
                log("protect 失败: 累计 " + count + " 次, 当前绑定 "
                        + (boundPhysicalNetwork == null ? "无"
                                : boundPhysicalNetwork.toString())
                        + ", 距上次绑定 " + sinceBindSec + " 秒",
                        sessionToken);
            }
        }
        return ok;
    }

    // 心跳: 主进程靠它判活。安卓 SELinux/hidepid 下主进程看不到
    // 子进程 /proc, 用 /proc 判活会恒误判死亡、循环重建 TUN。
    private static volatile boolean heartbeatRunning = false;
    private static volatile long heartbeatMs = 10000;

    private void startHeartbeat(long sessionToken) {
        if (heartbeatRunning) return;
        heartbeatRunning = true;
        Thread t = new Thread(() -> {
            while (heartbeatRunning) {
                event("heartbeat", "", sessionToken);
                try { Thread.sleep(heartbeatMs); } catch (Exception ignored) {}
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
            stopTun(token);
            stopSelf();
            return START_NOT_STICKY;
        }
        token = intent != null ? intent.getLongExtra("token", 0) : 0;
        final long sessionToken = token;
        // 先上报 pid: 主进程切换时靠它杀子进程清 hev native 状态。
        long hb = intent != null ? intent.getLongExtra("heartbeatMs", 10000) : 10000;
        if (hb == 2000 || hb == 5000 || hb == 10000) heartbeatMs = hb;
        event("starting", "", sessionToken);
        startHeartbeat(sessionToken);
        try {
            File pf = new File(getFilesDir(), "tun.pid");
            try (FileOutputStream out = new FileOutputStream(pf)) {
                out.write(String.valueOf(Process.myPid())
                        .getBytes(StandardCharsets.UTF_8));
            }
        } catch (Exception ignored) {}
        // hev 指向的 Xray 入站是随机内部口, 必须由 CoreService 传入;
        // 缺失时明确失败, 不回退固定口指向错误实例。
        int port = intent != null ? intent.getIntExtra("port", -1) : -1;
        String bypass = intent != null ? intent.getStringExtra("bypass") : "";
        int appMode = intent != null ? intent.getIntExtra("appMode", 0) : 0;
        String tunAddr = intent != null
                ? intent.getStringExtra("tunAddr") : null;
        if (tunAddr == null || tunAddr.isEmpty()) tunAddr = "10.9.0.2";
        boolean ipv6Tunnel = intent != null
                && intent.getBooleanExtra("ipv6Tunnel", false);
        log("TunService 收到: appMode=" + appMode + ", 名单 "
                + (bypass == null || bypass.isEmpty()
                        ? 0 : bypass.split(",").length) + " 个",
                sessionToken);
        boolean integrated = intent != null
                && "integrated".equals(intent.getStringExtra("mode"));
        intentGojniSelected = intent != null
                ? intent.getStringExtra("gojniSelected") : null;
        intentGojniHash = intent != null
                ? intent.getStringExtra("gojniHash") : null;
        String configFile = intent != null
                ? intent.getStringExtra("configFile") : null;
        // 旧实例残留时先强制停干净再按新参数启动, 不许因
        // running=true 忽略新启动 (hev 幂等, 旧会话会一直残留)。
        if (running || tunFd != null) {
            log("TUN 旧实例残留, 先强制停止再按新参数启动", sessionToken);
            stopTun(sessionToken);
        }
        if (integrated) {
            startTunIntegrated(configFile == null ? "config.toml" : configFile,
                    bypass == null ? "" : bypass, appMode,
                    tunAddr, ipv6Tunnel, sessionToken);
        } else if (port <= 0) {
            log("TUN 启动失败: 未收到 Xray 入站端口", sessionToken);
            event("failed", "", sessionToken);
            stopSelf();
        } else {
            startTun(port, bypass == null ? "" : bypass, appMode, sessionToken);
        }
        // NOT_STICKY: 子进程被主进程主动杀掉清 hev 状态时, 系统不能
        // 以 null intent 自动拉起旧 TUN 与新 TUN 抢 VPN 接口。
        // 异常死亡由主进程 CoreService 监控 pid 后重建。
        return START_NOT_STICKY;
    }

    // 两模式共用 VPN 接口参数 (地址/公网路由/DNS/分应用同现有),
    // 只有 MTU 不同: hev 1500, 集成核心 1380 与配置 tun-mtu=1380
    // 对齐 (隧道封装开销后不分片, 核心 netstack 按 1380 建栈)。
    private ParcelFileDescriptor establishTun(int mtu, String bypass,
                                          int appMode, boolean integrated,
                                          String tunAddr,
                                          boolean ipv6Tunnel,
                                          long sessionToken)
            throws Exception {
        Builder builder = new Builder();
        builder.setSession("TsuXray");
        builder.setMtu(mtu);
        // 声明底层是物理网络: 分身双 VPN 时不声明, 系统会把
        // 主系统 VPN 当本 VPN 的底层, 核心发包被那层拒
        // (EPERM)。找不到物理网络就不声明, 保持系统默认。
        {
            ConnectivityManager cm = connectivityManager();
            Network physical = bestPhysicalNetwork(cm);
            if (physical != null) {
                try {
                    builder.setUnderlyingNetworks(
                            new Network[]{physical});
                    log("VPN 底层网络: " + describeNetwork(cm, physical),
                            sessionToken);
                } catch (Exception ignored) {}
            } else {
                log("VPN 底层网络: 找不到物理网络, 保持系统默认",
                        sessionToken);
            }
        }
        // 对齐 v2rayNG: VPN 网络标 unmetered。不标时系统按底层网络
        // 计费状态上报, TG 等按计费/移动网络分类禁自动下载/自动播
        // 小视频 (手动点播正常, 表现为不慢但不自动播)。
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false);
        }
        // 集成模式 TUN 地址必须在隧道子网内 (10.9.0.2/24, 与配置
        // tun-addr 及服务端网关 10.9.0.1/24 对齐): 以包形态进隧道
        // 的流量 (国外 UDP53 DNS 等) 源地址就是 TUN 地址, 服务端
        // 网关只 NAT 隧道子网, 子网外源地址 (旧 172.19.0.1) 出得去
        // 回不来, 表现为只有走 stream 的 TG 能连、DNS 全死。hev
        // 路径包不进隧道, 保持 172.19.0.1 与 hev.yml 对齐。
        if (integrated) {
            // 节点隧道地址 (默认 10.9.0.2, 互通各设备不同),
            // 与配置 tun-addr 一致。
            builder.addAddress(tunAddr, 24);
        } else {
            builder.addAddress("172.19.0.1", 30);
        }
        // IPv6 允许档 (300.04 走隧道): 地址 fd09::<末段> 与配置
        // tun-addr 双地址一致, ::/0 路由进 TUN 走隧道; 其余
        // 档保持 fd00::2/128 只收不漏 (核心 block)。
        if (integrated && ipv6Tunnel) {
            int last = 2;
            try {
                last = Integer.parseInt(
                        tunAddr.substring(tunAddr.lastIndexOf('.') + 1));
            } catch (Exception ignored) {}
            builder.addAddress("fd09::" + Integer.toHexString(last), 64);
            log("TUN IPv6 允许档: " + tunAddr + " + fd09::"
                    + Integer.toHexString(last) + "/64, ::/0 走隧道",
                    sessionToken);
        } else {
            builder.addAddress("fd00::2", 128);
        }
        for (String route : PUBLIC_ROUTES) {
            int slash = route.indexOf('/');
            builder.addRoute(route.substring(0, slash),
                    Integer.parseInt(route.substring(slash + 1)));
        }
        builder.addRoute("::", 0);
        // 集成模式 DNS 必须直连国内解析器: 1.1.1.1 走隧道会把
        // miui/xiaomi 等国内域名解析成海外 CDN IP, 核心嗅探学到
        // 的也是海外地址, 安装器云查走隧道超时/被拒 (旧 Xray 路径
        // 有 geosite:cn 分流 DNS 到 223 DoH 故正常)。223.5.5.5 在
        // china-direct 段内走直连引擎, 明文 UDP53 嗅探可学习
        // 国内地址。Xray 路径保持 1.1.1.1 由 Xray 内部分流。
        builder.addDnsServer(integrated ? "223.5.5.5" : "1.1.1.1");
        if (appMode == 1) {
            // Whitelist: only listed apps enter TUN; own app excluded by omission.
            int added = 0;
            for (String pkg : bypass.split("[,，\\s]+")) {
                pkg = pkg.trim();
                if (pkg.isEmpty() || pkg.equals(getPackageName())) continue;
                try {
                    builder.addAllowedApplication(pkg);
                    added++;
                    log("TUN 白名单: " + pkg, sessionToken);
                } catch (Exception e) {
                    log("TUN 白名单包名无效: " + pkg, sessionToken);
                }
            }
            log("TUN 白名单个数: " + added + " 个应用进 TUN", sessionToken);
            if (added == 0) log("警告: 白名单为空, 没有应用走 TUN", sessionToken);
        } else {
            builder.addDisallowedApplication(getPackageName());
            if (appMode == 2) {
                int bypassed = 0;
                for (String pkg : bypass.split("[,，\\s]+")) {
                    pkg = pkg.trim();
                    if (pkg.isEmpty() || pkg.equals(getPackageName())) continue;
                    try {
                        builder.addDisallowedApplication(pkg);
                        bypassed++;
                        log("TUN 绕过: " + pkg, sessionToken);
                    } catch (Exception e) {
                        log("TUN 绕过包名无效: " + pkg, sessionToken);
                    }
                }
                log("TUN 绕过个数: " + bypassed + " 个应用不进 TUN", sessionToken);
            } else {
                log("TUN 全部应用模式: 除本应用外全部进 TUN", sessionToken);
            }
        }
        return builder.establish();
    }

    private synchronized void startTun(int port, String bypass, int appMode,
                                       long sessionToken) {
        integratedMode = false;
        try {
            tunFd = establishTun(1500, bypass, appMode, false, "10.9.0.2", false,
                    sessionToken);
            if (tunFd == null) {
                log("TUN 建立失败: establish 返回 null", sessionToken);
                event("failed", "", sessionToken);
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
            // hev 只连本机 127.0.0.1 的 Xray 入站, 绑物理网络
            // 不影响回环; 普通节点真正的出站 socket 在 Xray
            // 子进程, 不在本进程绑定覆盖内 (分身双开普通节点
            // 仍可能 EPERM, 本次只修集成核心路径)。
            registerPhysicalCallback(sessionToken);
            bindPhysicalNetwork(sessionToken, true);
            boolean ok = TProxyService.TProxyStartService(f.getAbsolutePath(), tunFd.getFd());
            running = ok;
            log(ok ? "TUN 已启动, 规则分流生效 (局域网直连), 子进程 pid="
                    + Process.myPid() + ", hev 指向 127.0.0.1:" + port
                    : "TUN 启动失败: hev 返回 false", sessionToken);
            event(ok ? "started" : "failed", "", sessionToken);
            if (!ok) {
                stopTun(sessionToken);
                stopSelf();
            }
        } catch (Throwable e) {
            log("TUN 启动失败: " + e, sessionToken);
            event("failed", "", sessionToken);
            running = false;
            if (tunFd != null) {
                try { tunFd.close(); } catch (Exception ignored) {}
                tunFd = null;
            }
            stopSelf();
        }
    }

    // ---------- TUN 集成核心预加载 (下载版 .so 替换内置) ----------
    // 必须在首次触碰 Mobile 之前: go.Seq 静态初始化会
    // System.loadLibrary("gojni") 加载内置库, 先 System.load(下载版
    // 绝对路径) 抢先加载, 期望 linker 按同名库去重不再加载内置
    // (无 SONAME, 真机以 /proc/<pid>/maps 路径验收)。
    // 返回 false = 本进程已加载与当前选中不一致, 已上报 failed,
    // 调用方直接放弃本次启动等 CoreService 杀进程重建。
    private boolean preloadGojni(long sessionToken) {
        // 隧道核心只用内置: 不读 intent/prefs 选中值, 不 System.load
        // 已下载 .so; 本进程若已加载下载版 (旧版残留), 上报 mismatch
        // 让 CoreService 杀 :tun 以内置重建。
        String loaded = loadedGojniName;
        if (loaded != null && !"builtin".equals(loaded)) {
            log("集成核心本进程已加载下载版 " + loaded
                    + "，只用内置，上报 failed 让 CoreService 杀 :tun 重建",
                    sessionToken);
            event("failed", "gojni-mismatch", sessionToken);
            stopSelf();
            return false;
        }
        loadedGojniName = "builtin";
        intentGojniSelected = "builtin";
        intentGojniHash = "";
        log("集成核心使用内置版 (只用内置，忽略已下载核心文件)", sessionToken);
        return true;
    }

    private String hashNote(String sel) {
        if ("builtin".equals(sel)) return "";
        String recorded = intentGojniHash != null ? intentGojniHash
                : getSharedPreferences("cfg", MODE_PRIVATE)
                        .getString("gojniHash-" + sel, "");
        return recorded == null || recorded.isEmpty() ? ""
                : " sha256=" + hashPrefix(recorded);
    }

    private static String hashPrefix(String hash) {
        return hash == null || hash.isEmpty() ? "(无)"
                : hash.substring(0, Math.min(12, hash.length())) + "…";
    }

    private static String sha256Hex(File f) throws Exception {
        MessageDigest md = MessageDigest.getInstance("SHA-256");
        try (InputStream in = new BufferedInputStream(new FileInputStream(f))) {
            byte[] buf = new byte[65536];
            int n;
            while ((n = in.read(buf)) > 0) md.update(buf, 0, n);
        }
        StringBuilder sb = new StringBuilder();
        for (byte b : md.digest()) sb.append(String.format("%02x", b));
        return sb.toString();
    }

    // ---------- 集成模式: gomobile 核心 TUN 直喂 ----------
    // establish fd 后 Mobile.startTun(configToml, fd, protector),
    // 不启 Xray/hev/yamabiko 子进程。startTun 可能阻塞等隧道握手
    // (auto 回退最长约 8 秒 + Argon2), 放工作线程, 主线程不卡,
    // 心跳线程照常广播供 CoreService 判活。
    private void startTunIntegrated(String configFile, String bypass,
            int appMode, String tunAddr, boolean ipv6Tunnel,
            long sessionToken) {
        integratedMode = true;
        integratedStarted = false;
        integratedStopping = false;
        final long gen = ++integratedGen;
        Thread t = new Thread(() -> {
            try {
                // 首次触碰 Mobile 之前预加载选中集成核心;
                // 不一致已上报 failed, 不建 TUN 等杀进程重建。
                if (!preloadGojni(sessionToken)) return;
                File cfgFile = new File(getFilesDir(), configFile);
                String config = new String(Files.readAllBytes(cfgFile.toPath()),
                        StandardCharsets.UTF_8);
                tunFd = establishTun(1380, bypass, appMode, true, tunAddr,
                        ipv6Tunnel, sessionToken);
                if (tunFd == null) {
                    log("TUN 建立失败: establish 返回 null (集成模式)", sessionToken);
                    event("failed", "", sessionToken);
                    stopSelf();
                    return;
                }
                // 丢弃上一会话残留日志, 免得旧 transport 行误报本会话。
                try { Mobile.logs(); } catch (Throwable ignored) {}
                startLogPoller(gen, sessionToken);
                log("集成核心启动中 (gomobile TUN 直喂, MTU 1380, 配置 "
                        + configFile + ", 子进程 pid=" + Process.myPid() + ")",
                        sessionToken);
                // Go 堆软上限按设置档位(默认不限制): 设限时接近
                // 上限会提前 GC, 防泄漏/缓冲无限涨到被系统杀;
                // 须在 startTun 前调, 核心据此缩小 streams 发送
                // 缓冲 (limit/32)。看门狗 600MB PSS 连续超限杀
                // 子进程重建是第二道防线。
                android.content.SharedPreferences cfgPrefs =
                        getSharedPreferences("cfg", MODE_PRIVATE);
                int memMode = cfgPrefs.getInt("memLimitMode", 0);
                if (!cfgPrefs.getBoolean(
                        "memLimitDefaultFreeMigrated", false)) {
                    // 默认改为不限制; 旧迁移残留的 128 无法与
                    // 手动选择区分, 新标记首次出现时统一清零。
                    // 开机自启先于设置页时也须在此完成, 避免
                    // 本次连接仍按残留上限启动。
                    memMode = 0;
                    cfgPrefs.edit()
                            .putBoolean("memLimitNo64Migrated", true)
                            .putBoolean("memLimitDefaultFreeMigrated", true)
                            .putInt("memLimitMode", memMode).apply();
                }
                long memMb = new long[]{0, 128, 256}[
                        Math.min(2, Math.max(0, memMode))];
                try { Mobile.setMemoryLimit(memMb); } catch (Throwable ignored) {}
                log("核心内存上限: " + (memMb == 0 ? "不限制" : memMb + "MB"),
                        sessionToken);
                // 核心建 socket 前先把本进程绑物理网络 (分身双
                // VPN 共存, 见 bindPhysicalNetwork 注释); protect
                // 保留作第二道, 失败计数打日志。
                registerPhysicalCallback(sessionToken);
                bindPhysicalNetwork(sessionToken, true);
                Mobile.startTun(config, tunFd.getFd(), new Protector() {
                    @Override
                    public boolean protect(long fd) {
                        // 隧道 socket 必须绕过 VPN 接口, 否则自环。
                        return protectWithLog((int) fd, sessionToken);
                    }
                });
                if (gen != integratedGen || integratedStopping) {
                    // 启动期间已被停止/新会话取代: 停掉刚起的核心。
                    try { Mobile.stopTun(); } catch (Throwable ignored) {}
                    return;
                }
                integratedStarted = true;
                running = true;
                log("TUN 已启动, tsubasa 集成核心直喂 (局域网直连), 子进程 pid="
                        + Process.myPid(), sessionToken);
                event("started", "", sessionToken);
            } catch (Throwable e) {
                // UnsatisfiedLinkError 等 Error 也要上报 failed,
                // 不能卡到 CoreService 25 秒超时。
                if (gen != integratedGen || integratedStopping) return;
                log("集成核心启动失败: " + e, sessionToken);
                drainMobileLogs(sessionToken);
                running = false;
                integratedStarted = false;
                logPollerRunning = false;
                if (tunFd != null) {
                    try { tunFd.close(); } catch (Exception ignored) {}
                    tunFd = null;
                }
                // 已加载下载版 gojni 时本进程换不回内置 (native 库
                // 卸载不掉): 带标记上报, CoreService 杀 :tun 进程
                // 后以强制内置重试一次; 内置版失败走普通退避。
                boolean downloadedLoaded = loadedGojniName != null
                        && !"builtin".equals(loadedGojniName);
                if (downloadedLoaded) {
                    log("下载版集成核心 " + loadedGojniName
                            + " 运行失败, 上报 CoreService 回退内置",
                            sessionToken);
                }
                event("failed", downloadedLoaded ? "gojni-run-failed" : "",
                        sessionToken);
                stopSelf();
            }
        }, "integrated-core-start");
        t.setDaemon(true);
        t.start();
    }

    private void drainMobileLogs(long sessionToken) {
        try {
            String text = Mobile.logs();
            if (text == null || text.isEmpty()) return;
            for (String line : text.split("\n")) {
                // Go 核心日志统一 [gojni] 前缀, 与 Java 侧日志分清;
                // CoreService 按 contains 解析 transport 不受影响。
                if (!line.trim().isEmpty()) log("[gojni] " + line, sessionToken);
            }
        } catch (Throwable ignored) {}
    }

    // 日志轮询: Mobile.logs() 是取走式 (drain), 逐行广播回主进程
    // (复用 ACTION_EVENT log), CoreService 从中解析 transport。
    // 同时监视核心存活: 已启动后 tunRunning 连续两次 false =
    // 核心异常退出 (进程/心跳还在, 靠心跳判不出来), 上报 failed
    // 让 CoreService 杀子进程重建, 不留黑洞 TUN。
    private void startLogPoller(long gen, long sessionToken) {
        if (logPollerRunning) return;
        logPollerRunning = true;
        Thread t = new Thread(() -> {
            int deadChecks = 0;
            while (logPollerRunning && gen == integratedGen) {
                drainMobileLogs(sessionToken);
                if (integratedStarted && !integratedStopping) {
                    boolean alive;
                    try {
                        alive = Mobile.tunRunning();
                    } catch (Throwable e) {
                        // 链接错误等 Error 是真死亡, 按 dead 走 failed 重建;
                        // 普通查询异常不误判。
                        alive = e instanceof Exception;
                        if (!alive) log("集成核心 tunRunning 查询失败: " + e, sessionToken);
                    }
                    if (alive) {
                        deadChecks = 0;
                    } else if (++deadChecks >= 2) {
                        // 死亡判定后再 final drain 一次, 把核心临死前
                        // 最后几行日志捞回来再上报重建。
                        drainMobileLogs(sessionToken);
                        // panic/运行错误的原因在 lastError (Go 侧
                        // recover 后写入), 一并上报别只报"已退出"。
                        try {
                            String le = Mobile.lastError();
                            if (le != null && !le.isEmpty()) {
                                log("集成核心退出原因 lastError=" + le, sessionToken);
                            }
                        } catch (Throwable ignored) {}
                        log("集成核心异常退出 (tunRunning=false), 上报重建", sessionToken);
                        integratedStarted = false;
                        running = false;
                        logPollerRunning = false;
                        if (tunFd != null) {
                            try { tunFd.close(); } catch (Exception ignored) {}
                            tunFd = null;
                        }
                        event("failed", "", sessionToken);
                        stopSelf();
                        return;
                    }
                }
                try { Thread.sleep(500); } catch (Exception ignored) {}
            }
        }, "integrated-log-poller");
        t.setDaemon(true);
        t.start();
    }

    private synchronized void stopTun(long sessionToken) {
        boolean wasActive = running || tunFd != null || integratedStarted;
        if (integratedMode) {
            integratedStopping = true;
            integratedGen++;
            integratedStarted = false;
            if (wasActive) {
                // 先停核心再关 fd: 核心还在读 fd 时关 fd 会让它报错退出。
                try { Mobile.stopTun(); } catch (Throwable ignored) {}
                drainMobileLogs(sessionToken);
            }
            logPollerRunning = false;
        } else if (running) {
            // TProxyStopService 阻塞等 hev 工作线程结束才返回。
            try { TProxyService.TProxyStopService(); } catch (Throwable ignored) {}
        }
        running = false;
        if (tunFd != null) {
            try { tunFd.close(); } catch (Exception ignored) {}
            tunFd = null;
        }
        // 解除物理网络绑定与回调: 停 TUN 后本进程 socket 回到
        // 系统默认路由, 残留绑定会把下次启动前的流量钉在旧网。
        unbindPhysicalNetwork();
        if (wasActive) {
            log(integratedMode
                    ? "TUN 已停止确认 (集成核心已停, fd 已关闭)"
                    : "TUN 已停止确认 (hev 已停, fd 已关闭)", sessionToken);
            event("stopped", "", sessionToken);
        }
        integratedMode = false;
    }

    @Override
    public void onRevoke() {
        // 先上报撤销: CoreService 据此改非运行状态/通知并清期望
        // 状态防自动重启抢 VPN; 只停 TUN 不上报会让主页/通知
        // 一直显示已连接 (stale)。
        log("VPN 权限被系统撤销 (onRevoke)", token);
        event("revoked", "", token);
        heartbeatRunning = false;
        stopTun(token);
        super.onRevoke();
    }

    @Override
    public void onDestroy() {
        heartbeatRunning = false;
        stopTun(token);
        if (instance == this) instance = null;
        super.onDestroy();
    }
}
