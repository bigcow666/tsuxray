package cc.bgb.tsuxray;

import android.app.ActivityManager;
import android.app.ApplicationExitInfo;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.SharedPreferences;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;
import android.os.SystemClock;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

// 核心管理: 双模式 + 双栈并行预启动切换。
// 模式判定: tsubasa 节点恒为集成模式 (gomobile 核心在 :tun 子进程
// TUN 直喂, 不启 Xray/hev/yamabiko 子进程, TUN 开关不影响); 普通
// 节点 = 现有 Xray+hev 栈 (TUN 关时 Xray 纯 SOCKS)。
// 集成模式只有一个 VPN 接口、核心绑在 TUN fd 上, 无法并行预启动,
// 切入/集成间切换走顺序切换 (停旧 TUN -> 起集成 -> 失败回滚旧栈/
// 旧配置); 从集成切出到普通节点仍可并行预启动新栈核心。
// TUN/hev 在独立子进程 (:tun), 切换时只杀该子进程清 hev native 状态,
// 主 App 不重启。新栈 (yamabiko+Xray) 用备用端口/备用配置文件先并行
// 启动握手就绪, 旧栈继续承载; 就绪后杀 TUN 子进程 -> 新子进程重建
// TUN 指向新 Xray 入站 -> 杀旧核心。预启动失败保留旧栈不断流。
public class CoreService extends Service {
    public static final String ACTION_START = "cc.bgb.tsuxray.START";
    public static final String ACTION_STOP = "cc.bgb.tsuxray.STOP";
    public static final String ACTION_RESTART = "cc.bgb.tsuxray.RESTART";
    private static final String CHANNEL = "core";
    private static final int NOTIF_ID = 1;

    public static volatile boolean running = false;
    // 断开进行中 (后台线程停 TUN/核心): 主页开关据此忽略排队
    // 点击, 防主线程解堵后迟到点击把刚断开的连接又打开。
    public static volatile boolean stopping = false;
    private volatile Intent pendingStartAfterStop;
    // 隧道实际传输 (核心回报): ""/udp/faketcp 等。
    public static volatile String tunnelTransport = "";
    // 切换状态供 MainActivity 收尾提示, 不靠固定延时猜。
    public static volatile boolean switchInProgress = false;
    // 智能 DNS 解析失败已自动关闭, 待 MainActivity 弹窗提示并同步
    // 开关 UI (后台时先关开关+重启连接, 回前台再提示)。
    public static volatile boolean smartDnsAutoOffPending = false;
    // 未忽略电池优化: 连接时检测置位, MainActivity 提示
    // (7 天节流一次; Doze 下 WakeLock 被系统忽略, 白名单
    // 才豁免)。
    public static volatile boolean batteryPromptPending = false;
    public static volatile boolean switchSuccess = false;
    public static volatile long switchDoneAt = 0;
    // 切换代次: 每次发 RESTART intent 前由 MainActivity 取新代次,
    // 收尾只认本代次的完成标记, 连改两次设置不串判定 (旧完成
    // 时间戳/失败状态不再被下一次轮询读到误报)。
    private static final java.util.concurrent.atomic.AtomicLong
            switchGenSeq = new java.util.concurrent.atomic.AtomicLong(0);
    public static volatile long switchDoneGen = 0;
    public static volatile String switchFailReason = "";
    // 收尾复核用镜像: TUN 实际 started / 当前活动栈所属切换代次。
    public static volatile boolean tunStartedMirror = false;
    public static volatile long activeSwitchGen = 0;
    private volatile long currentSwitchGen = 0;

    public static long beginSwitchRequest() {
        long gen = switchGenSeq.incrementAndGet();
        switchSuccess = false;
        switchFailReason = "";
        return gen;
    }

    private void markSwitchDone(boolean success, String reason) {
        switchSuccess = success;
        switchFailReason = reason == null ? "" : reason;
        switchDoneAt = System.currentTimeMillis();
        // doneGen 最后写: 轮询看到本代次完成时 success/reason 已落定。
        switchDoneGen = currentSwitchGen;
    }

    // 一套核心栈: yamabiko (可无) + Xray + 各自端口/配置文件。
    private static final class Stack {
        int gen;
        int set;                 // 0/1, 配置文件组切换
        int userPort;            // 用户配置的 SOCKS 端口 (转发器绑定)
        int coreSocksPort;       // yamabiko socks-listen (备用端口)
        int xrayPort;            // Xray 主入站 (hev 指向, 随机内部口;
                                 // 普通 TUN 关初次启动 = 用户 SOCKS 口)
        int v6Port;              // Xray IPv6 改写第二入站 (随机内部口)
        int controlPort;         // yamabiko control
        String configFile;       // config.toml / config-next.toml
        String xrayFile;         // xray.json / xray-next.json
        boolean noYamabiko;
        boolean tunEnabled;
        boolean integrated;      // tsubasa + TUN: gomobile 集成核心
        volatile boolean integratedRestartScheduled;
        String bypass = "";
        int appMode = 0;
        String tunAddr = "10.9.0.2";
        boolean ipv6Tunnel = false;
        String ipv6Effective = "block";
        volatile Process process;
        volatile Process xrayProcess;
        volatile boolean listening;
        volatile boolean xrayReady;
        volatile boolean ready;
        volatile boolean failed;
        volatile boolean intentionalStop;
        volatile boolean downloadedCore;
        volatile boolean fallbackTried;
        // 下载版 gojni 启动失败回退内置: 只对本栈会话生效, prefs
        // 选中值保留不变 (下次手动重启/切换新栈仍先试下载版)。
        volatile boolean gojniFallbackTried;
        volatile boolean gojniForceBuiltin;
        volatile String transport = "";
        volatile String configuredTransport = "udp";
        // 重启上限稳定清零的计时一律醒时 (SystemClock.uptimeMillis,
        // 不含深睡; elapsedRealtime 含休眠不能用), 墙钟跳变/长休眠
        // 不再冒充稳定运行。coreStartUptime = 本次拉起时刻 (启动
        // 超时判死用); *StableSinceUptime = 数据面成功时刻 (集成
        // started 事件/隧道 established/栈 ready/Xray 探活成功),
        // 0 = 本次还没成功过, 不清零失败计数。
        volatile long coreStartUptime = 0;
        volatile long coreStableSinceUptime = 0;
        volatile long xrayStableSinceUptime = 0;
        int coreFailures = 0;
        int xrayFailures = 0;
        volatile CountDownLatch readyLatch = new CountDownLatch(1);
    }

    private volatile Stack active;
    private volatile Stack next;
    private volatile Process forwarder;
    private volatile int forwarderTarget = 0;
    private PowerManager.WakeLock wakeLock;
    // WakeLock 持有/释放全走这把锁: 设置开关运行中切换 (prefs 监听)、
    // 启动/切换/重启的 ensure、断开的释放互斥, 防停止后迟到的
    // ensure 把窗口锁又持有上没人释放。
    private final Object wakeLockMutex = new Object();
    // 60 秒窗口式上次触发时刻 (elapsedRealtime, 只在 wakeLockMutex
    // 内读写): 自动重启 5 分钟内只开一次窗口, 防重启风暴反复续期
    // 把窗口式拖成常驻。手动连接/切节点重置为 0 立即开窗。
    private long wakeLockWindowLastAt = 0;
    private boolean wakeLockWindowSkipLogged = false;
    // 强引用防被回收: SharedPreferences 对监听器只持弱引用。
    private SharedPreferences.OnSharedPreferenceChangeListener
            wakeLockPrefsListener;
    private volatile boolean stopRequested;
    private volatile int stopEpoch = 0;
    private int nextGen = 0;
    private volatile Intent pendingRestart;
    private volatile boolean switchThreadRunning = false;

    // TUN 子进程状态 (广播回主进程, 静态变量跨进程不共享)。
    private volatile int tunPid = 0;
    private volatile long tunToken = 0;
    private volatile String tunState = "";   // starting/started/stopped/failed

    private void setTunState(String state) {
        tunState = state;
        tunStartedMirror = "started".equals(state);
        wakeMonitors();
    }
    private volatile long tunStartUptime = 0; // 醒时, 见 Stack 计时注释
    private volatile boolean tunIntentionalKill = false;
    // 本次 TUN 启动因集成核心已加载旧版上报 failed (gojni-mismatch):
    // 切换线程据此杀进程以新核心重试一次, 而不是直接回滚旧栈。
    private volatile boolean tunFailedGojniMismatch = false;
    // 本次 TUN 启动因下载版 gojni 运行失败上报 failed
    // (gojni-run-failed): 回退内置重试一次, 不走普通退避。
    private volatile boolean tunFailedGojniRunFailed = false;
    private volatile boolean tunStartTimedOut = false;
    private volatile long lastGojniMismatchRebuildAt = 0;
    // stream 僵死终极保底整重启的最近一次时刻 (跨 TUN 子进程重建
    // 保留, 与核心侧冷却双保险防网络真断时循环重建)。
    private volatile long lastZombieRestartAt = 0;
    // 无网挂起 (2026-12-22 TG 断联复盘): 物理网络真消失/未验证
    // 时核心失败注定, 计入 8 次放弃上限会把自愈烧完, 网络回来
    // 也不会自己连。无网失败不计数、挂起等主进程网络回调,
    // 已验证网络恢复立即重建; 僵死整重启同样先查物理网络,
    // 无网不拆 TUN 空转, 挂起待恢复后执行。
    private volatile boolean noNetworkSuspended = false;
    private volatile boolean zombieDeferredNoNetwork = false;
    private volatile long lastSuspendRetryAt = 0;
    private ConnectivityManager.NetworkCallback mainNetCallback = null;
    // 内存看门狗: 每分钟查 PSS, 判定只盯 :tun 子进程 (核心
    // Go 泄漏 GC 清不掉, 只能重启子进程释放), 主进程只打日志
    // 不参与判定 (界面/图标缓存涨不该误杀核心)。子进程实测
    // PSS 约 101-131MB (真独占约 31MB), 阈值 300MB 连续 3 次
    // 才杀 TUN 子进程重建, 10 分钟冷却防循环重建, 只在真泄漏/
    // 爆内存前触发, 不误杀大流量瞬时占用。
    private volatile long lastMemRestartAt = 0;
    private int memOverChecks = 0;
    private volatile boolean memWatchdogRunning = false;
    private volatile long tunLastHeartbeat = 0;
    private int tunDeadChecks = 0;
    private int tunRebuildCount = 0;
    private long tunLastRebuildAt = 0;
    private BroadcastReceiver tunReceiver;
    private volatile boolean monitorRunning = false;
    // 降频等待可唤醒: 状态翻转 (starting/started/挂起/恢复/期望
    // 运行变化) 立即叫醒 monitor/mem-watchdog 重算档位, 降频
    // 只省空闲唤醒, 不拖恢复/判活时延。
    private final Object monitorWake = new Object();
    private void wakeMonitors() {
        synchronized (monitorWake) { monitorWake.notifyAll(); }
    }
    private void monitorWait(long ms) {
        synchronized (monitorWake) {
            try { monitorWake.wait(ms); } catch (Exception ignored) {}
        }
    }

    private static final long[] RESTART_BACKOFF_MS = {2000, 5000, 10000, 30000, 60000};

    // 心跳三档联动: 省电 10s/判活5s/窗口25s, 均衡 5s/3s/13s, 快速 2s/2s/8s。
    private int heartbeatMode() {
        try {
            int m = getSharedPreferences("cfg", MODE_PRIVATE)
                    .getInt("heartbeatMode", 0);
            return Math.min(2, Math.max(0, m));
        } catch (Exception e) { return 0; }
    }
    private long heartbeatMs() {
        return new long[]{10000, 5000, 2000}[heartbeatMode()];
    }
    private long monitorMs() {
        return new long[]{5000, 3000, 2000}[heartbeatMode()];
    }
    private long heartbeatFreshMs() {
        return new long[]{25000, 13000, 8000}[heartbeatMode()];
    }
    private static final int MAX_AUTO_RESTARTS = 8;

    @Override
    public IBinder onBind(Intent intent) { return null; }

    @Override
    public void onCreate() {
        super.onCreate();
        // 服务先于界面被拉起 (开机/被杀后 sticky 恢复) 时也要恢复
        // 落盘日志并记上次退出原因, 不能等用户打开 App。
        LogBus.init(this);
        logExitReasons(this, "服务启动");
        tunReceiver = new TunEventReceiver(this);
        IntentFilter filter = new IntentFilter(TunService.ACTION_EVENT);
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(tunReceiver, filter, Context.RECEIVER_NOT_EXPORTED);
        } else {
            // API<33 无 RECEIVER_NOT_EXPORTED: 用签名权限挡
            // 外部 App 伪造 TUN_EVENT 广播 (:tun 同签名自动
            // 持有, 外部 App 拿不到)。
            registerReceiver(tunReceiver, filter,
                    getPackageName() + ".permission.TUN_EVENT", null);
        }
        // 常驻 WakeLock 开关运行中切换立即生效不用重连: 主进程内
        // prefs 变更同步回调到这里 (开关在 MainActivity 同进程写)。
        // 备份恢复改了该键同样立即生效, 不必等断开重连。
        wakeLockPrefsListener = (prefs, key) -> {
            if (key == null || "residentWakeLock".equals(key)) {
                applyResidentWakeLockSetting();
            }
        };
        getSharedPreferences("cfg", MODE_PRIVATE)
                .registerOnSharedPreferenceChangeListener(
                        wakeLockPrefsListener);
        startTunMonitor();
        startMemWatchdog();
        registerMainNetworkCallback();
    }

    // 主进程物理网络判读: 非 VPN + INTERNET + 已验证才算有网
    // (与 TunService 绑定评分同口径, 未验证 WiFi 是死路)。
    // 查不到 ConnectivityManager 时放行旧行为, 不误挂起。
    private boolean hasValidatedPhysicalNetwork() {
        return hasPhysicalNetwork(true);
    }

    private boolean hasPhysicalInternetNetwork() {
        return hasPhysicalNetwork(false);
    }

    private boolean hasPhysicalNetwork(boolean requireValidated) {
        try {
            ConnectivityManager cm = (ConnectivityManager)
                    getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return true;
            for (Network net : cm.getAllNetworks()) {
                NetworkCapabilities caps = cm.getNetworkCapabilities(net);
                if (isPhysicalCaps(caps, requireValidated)) return true;
            }
            return false;
        } catch (Exception e) {
            return true;
        }
    }

    private static boolean isPhysicalCaps(NetworkCapabilities caps,
                                          boolean requireValidated) {
        if (caps == null) return false;
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
            return false;
        }
        if (!caps.hasCapability(
                NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
            return false;
        }
        return !requireValidated || caps.hasCapability(
                NetworkCapabilities.NET_CAPABILITY_VALIDATED);
    }

    // 进入无网挂起: 不计数、不退避空转, 等网络回调/监视轮询
    // 发现已验证网络后立即重建。只在状态翻转时打日志/改通知。
    private void suspendForNoNetwork(String what) {
        if (!noNetworkSuspended) {
            // 重试计时从挂起时刻起算, 不让监视轮询立刻空转重建。
            lastSuspendRetryAt = System.currentTimeMillis();
            LogBus.add(what + ": 无已验证物理网络, 挂起自愈不计失败"
                    + "次数, 网络恢复后自动重连");
            updateNotificationText("TsuXray 等待网络",
                    "物理网络未恢复, 恢复后自动重连");
        }
        noNetworkSuspended = true;
        running = true;
        wakeMonitors();
    }

    // 主进程网络恢复回调: 以前恢复全靠退避计时撞运气 (最长
    // 等 80 秒, 放弃后永不恢复)。回调只在挂起/僵死待执行时
    // 动作, caps 高频更新只读传入 caps 不扫描, 不添发热负担。
    private void registerMainNetworkCallback() {
        if (mainNetCallback != null) return;
        try {
            ConnectivityManager cm = (ConnectivityManager)
                    getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return;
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
                            if (!noNetworkSuspended
                                    && !zombieDeferredNoNetwork) return;
                            // 新物理网络出现本身就是恢复信号:
                            // 已验证立即重建, 未验证也给一次
                            // 尝试 (验证服务被挡时隧道可能已通,
                            // 失败会重新挂起且不计数), 30 秒
                            // 节流防网络抖动反复拆 TUN。
                            boolean validated = false;
                            try {
                                ConnectivityManager cm =
                                        (ConnectivityManager)
                                        getSystemService(Context
                                                .CONNECTIVITY_SERVICE);
                                validated = cm != null && isPhysicalCaps(
                                        cm.getNetworkCapabilities(network),
                                        true);
                            } catch (Exception ignored) {}
                            if (!validated && System.currentTimeMillis()
                                    - lastSuspendRetryAt < 30_000) return;
                            onNetworkRecovered("新物理网络出现");
                        }
                        @Override
                        public void onCapabilitiesChanged(
                                Network network,
                                NetworkCapabilities caps) {
                            if (!noNetworkSuspended
                                    && !zombieDeferredNoNetwork) return;
                            if (isPhysicalCaps(caps, true)) {
                                onNetworkRecovered("物理网络已验证");
                            }
                        }
                    };
            cm.registerNetworkCallback(req, cb);
            mainNetCallback = cb;
        } catch (Exception e) {
            LogBus.add("主进程网络回调注册失败 (" + e
                    + "), 无网恢复靠监视轮询");
        }
    }

    // 网络恢复: 清挂起与失败计数 (失败是无网造成的, 不是节点
    // 问题), 僵死待执行的先执行僵死整重启, 核心已死/未就绪
    // 的立即重建, 已自愈的只清状态不打扰。
    private void onNetworkRecovered(String why) {
        boolean zombie = zombieDeferredNoNetwork;
        if (!noNetworkSuspended && !zombie) return;
        noNetworkSuspended = false;
        zombieDeferredNoNetwork = false;
        lastSuspendRetryAt = System.currentTimeMillis();
        wakeMonitors();
        Stack a = active;
        if (a == null || stopRequested || switchInProgress
                || !desiredRunning()) return;
        a.coreFailures = 0;
        LogBus.add("物理网络恢复 (" + why + "), 立即重建连接");
        if (zombie) {
            // 恢复信号已到 (含未验证尝试): 强制执行, 不再
            // 被无网检查挡回去空转挂起。
            onStreamZombieRestart(true);
            return;
        }
        if (a.integrated) {
            if (!a.ready || !"started".equals(tunState)) {
                rebuildTunNow(a, "网络恢复重建");
            }
        } else if (!a.ready) {
            startStack(a, false);
        }
    }

    // 查系统记录的进程退出原因 (API 30+, 低版本跳过): :tun 子进程
    // 被 OOM/LMK 杀、原生崩溃时自己没机会打日志, 原因只有系统有。
    // 主进程与 :tun 各取最近一条, 只打没打过的新记录 (时间戳存
    // prefs 去重, 冷启动不重复刷旧账)。判死时记录可能还没落到
    // 系统, 下次启动/判死会补上。
    public static void logExitReasons(Context ctx, String why) {
        if (Build.VERSION.SDK_INT < 30 || ctx == null) return;
        try {
            ActivityManager am = (ActivityManager)
                    ctx.getSystemService(Context.ACTIVITY_SERVICE);
            if (am == null) return;
            String pkg = ctx.getPackageName();
            java.util.List<ApplicationExitInfo> list =
                    am.getHistoricalProcessExitReasons(pkg, 0, 10);
            if (list == null) return;
            SharedPreferences prefs =
                    ctx.getSharedPreferences("cfg", MODE_PRIVATE);
            java.util.Set<String> done = new java.util.HashSet<>();
            for (ApplicationExitInfo info : list) {
                String proc = info.getProcessName();
                if (proc == null || done.contains(proc)) continue;
                boolean tun = proc.equals(pkg + ":tun");
                if (!tun && !proc.equals(pkg)) continue;
                done.add(proc);
                String key = "exitSeen" + (tun ? "Tun" : "Main");
                long ts = info.getTimestamp();
                if (ts <= prefs.getLong(key, 0)) continue;
                prefs.edit().putLong(key, ts).apply();
                String when = new java.text.SimpleDateFormat(
                        "MM-dd HH:mm:ss", java.util.Locale.US)
                        .format(new java.util.Date(ts));
                String desc = info.getDescription();
                LogBus.add("进程退出记录 (" + why + ") " + (tun ? ":tun子进程" : "主进程")
                        + " pid=" + info.getPid()
                        + " 原因=" + exitReasonText(info.getReason())
                        + "(" + info.getReason() + ")"
                        + " status=" + info.getStatus()
                        + " 时间=" + when
                        + (info.getPss() > 0
                                ? " pss=" + (info.getPss() / 1024) + "MB" : "")
                        + (desc != null && !desc.isEmpty()
                                ? " 描述=" + desc : ""));
            }
        } catch (Exception ignored) {}
    }

    private static String exitReasonText(int reason) {
        switch (reason) {
            case ApplicationExitInfo.REASON_EXIT_SELF: return "正常退出";
            case ApplicationExitInfo.REASON_SIGNALED: return "被信号杀";
            case ApplicationExitInfo.REASON_LOW_MEMORY: return "低内存被杀(OOM/LMK)";
            case ApplicationExitInfo.REASON_CRASH: return "崩溃";
            case ApplicationExitInfo.REASON_CRASH_NATIVE: return "原生崩溃";
            case ApplicationExitInfo.REASON_ANR: return "ANR";
            case ApplicationExitInfo.REASON_INITIALIZATION_FAILURE: return "初始化失败";
            case ApplicationExitInfo.REASON_PERMISSION_CHANGE: return "权限变更";
            case ApplicationExitInfo.REASON_EXCESSIVE_RESOURCE_USAGE: return "资源用量过高被杀";
            case ApplicationExitInfo.REASON_USER_REQUESTED: return "用户请求停止";
            case ApplicationExitInfo.REASON_USER_STOPPED: return "用户强行停止";
            case ApplicationExitInfo.REASON_DEPENDENCY_DIED: return "依赖进程死亡";
            case ApplicationExitInfo.REASON_OTHER: return "其他";
            default: return "未知";
        }
    }

    private static final class TunEventReceiver extends BroadcastReceiver {
        private final java.lang.ref.WeakReference<CoreService> ref;

        TunEventReceiver(CoreService service) {
            ref = new java.lang.ref.WeakReference<>(service);
        }

        @Override
        public void onReceive(Context context, Intent intent) {
            CoreService service = ref.get();
            if (service != null) service.onTunEvent(intent);
        }
    }

    private void onTunEvent(Intent intent) {
        String kind = intent.getStringExtra("kind");
        String line = intent.getStringExtra("line");
        int pid = intent.getIntExtra("pid", 0);
        long token = intent.getLongExtra("token", 0);
        // token 守卫覆盖全部 kind (含 log/heartbeat): 旧会话
        // 迟到或伪造广播不许续心跳/改 pid/喂日志解析
        // (zombie/smart-dns 判定), 否则旧会话能把新会话
        // 判活判死都带偏。tunToken=0 (尚无会话) 时一律丢弃
        // (3855): startTun 先写 tunToken 再拉子进程, 合法事件
        // 不可能在 token 未写时到达; 原放行让伪造/迟到广播
        // 在无会话时也能改 pid/心跳/状态。
        if (tunToken == 0 || token != tunToken) return;
        if (pid > 0) tunPid = pid;
        if (pid > 0) tunLastHeartbeat = System.currentTimeMillis();
        if ("heartbeat".equals(kind)) {
            // 只更新心跳时间, 不打日志。
        } else if ("log".equals(kind)) {
            if (line != null && !line.isEmpty()) {
                // 3853: 核心日志一批一广播, 行以 \n 连接;
                // 逐行拆回 LogBus 并逐行解析, 内容/顺序与
                // 逐行广播一致 (单行日志拆分无变化)。
                for (String l : line.split("\n")) {
                    if (l.isEmpty()) continue;
                    LogBus.add(l);
                    onTunLogLine(l);
                }
            }
        } else if ("transport-udp".equals(kind)
                || "smart-dns-failed".equals(kind)
                || "stream-zombie-restart".equals(kind)) {
            // 结构化状态事件直达: 复用日志解析同一判定入口
            // (detail 带原日志行); 随后 logbatch 日志行再解析
            // 一次作兜底, 各判定本身幂等/有冷却。
            if (line != null && !line.isEmpty()) onTunLogLine(line);
        } else if ("starting".equals(kind)) {
            if (token == tunToken) setTunState("starting");
        } else if ("started".equals(kind)) {
            if (token == tunToken) {
                setTunState("started");
                tunStartUptime = SystemClock.uptimeMillis();
                onTunStarted();
            }
        } else if ("stopped".equals(kind)) {
            // 旧会话迟到的 stopped 不许打掉新会话状态。
            if (token == tunToken) setTunState("stopped");
        } else if ("revoked".equals(kind)) {
            if (token == tunToken) onVpnRevoked();
        } else if ("failed".equals(kind)) {
            if (token == tunToken) {
                if (line != null && line.contains("via-guard")
                        && !switchInProgress) {
                    // via 配置守卫拒绝 (自启/恢复旧配置): 确定性
                    // 配置错误, 退避重启只会死循环。停掉期望
                    // 状态, 等用户打开 App 改 UDP 再手动连。
                    LogBus.add("via 守卫拦截启动, 已停止自动恢复: "
                            + line);
                    stopEpoch++;
                    stopRequested = true;
                    noNetworkSuspended = false;
                    pendingRestart = null;
                    setDesiredRunning(false);
                    tunnelTransport = "";
                    Stack a = active;
                    if (a != null) {
                        a.ready = false;
                        a.listening = false;
                        a.transport = "";
                    }
                    setTunState("failed");
                    stopAllAsync(false);
                    updateNotificationText("TsuXray 未连接",
                            "中转配置不对, 请打开 App 改 UDP 后连接");
                    return;
                }
                boolean mismatch = line != null
                        && line.contains("gojni-mismatch");
                boolean runFailed = line != null
                        && line.contains("gojni-run-failed");
                if (mismatch) tunFailedGojniMismatch = true;
                if (runFailed) tunFailedGojniRunFailed = true;
                setTunState("failed");
                onTunFailed(mismatch, runFailed);
            }
        }
    }

    // 传输标签按核心回报: "tunnel up" 是会话真建立, 安卓只
    // 走 UDP, 建立后才报 UDP, 不靠配置值装。
    private void onTunLogLine(String line) {
        Stack target = (switchInProgress && next != null && next.integrated)
                ? next : active;
        if (target == null || !target.integrated) return;
        if (line.contains("smart-dns-failed")) {
            onSmartDnsFailed();
            return;
        }
        if (line.contains("stream-zombie-restart")) {
            onStreamZombieRestart();
            return;
        }
        if (line.contains("tunnel up")) {
            if (target.coreStableSinceUptime == 0) {
                target.coreStableSinceUptime =
                        SystemClock.uptimeMillis();
            }
            target.transport = "udp";
            if (target == active) tunnelTransport = "udp";
        }
    }

    // 智能 DNS 解析失败 (核心日志 smart-dns-failed: 国内解析连续
    // 无应答): 自动关开关并提示, 不等用户自己发现连不上再关。
    // prefs 先关 (下次写配置不再带智能表), 当前配置文件里智能表
    // 行直接摘掉后杀 TUN 重建, 连接立即恢复普通分流; 旧连接由
    // 核心孤儿 RST 逼应用重连, 不用重启其它 App。提示走通知 +
    // MainActivity 回前台弹窗同步开关。
    private void onSmartDnsFailed() {
        SharedPreferences prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        if (!prefs.getBoolean("smartDns", false)) return;
        prefs.edit().putBoolean("smartDns", false).apply();
        smartDnsAutoOffPending = true;
        LogBus.add("智能 DNS 解析失败, 已自动关闭智能 DNS 并重启连接 "
                + "(设置→规则与分应用可手动再打开)");
        updateNotificationText("智能 DNS 已自动关闭",
                "解析失败, 已关智能 DNS 并重启连接");
        Stack a = active;
        Stack n = next;
        if (a != null) stripSmartFromConfig(a.configFile);
        if (n != null && n != a) stripSmartFromConfig(n.configFile);
        if (a != null && a.integrated && running && !switchInProgress
                && !stopRequested && desiredRunning()) {
            rebuildTunNow(a, "智能 DNS 解析失败, 关闭后重启连接");
        }
    }


    private void startMemWatchdog() {
        if (memWatchdogRunning) return;
        memWatchdogRunning = true;
        Thread t = new Thread(() -> {
            while (memWatchdogRunning) {
                // 后台降耗: 未连接/非期望运行时 5 分钟一醒 (check
                // 本就直接返回), 连接中仍 60 秒查 PSS 不打折。
                boolean activeMem = running && desiredRunning()
                        && active != null && active.integrated;
                monitorWait(MonitorPolicy.memSleepMs(activeMem));
                if (!memWatchdogRunning) break; // destroy 后不许再查/重建
                try { checkMemoryOnce(); } catch (Exception ignored) {}
            }
        }, "mem-watchdog");
        t.setDaemon(true);
        t.start();
    }

    private void checkMemoryOnce() {
        Stack a = active;
        if (a == null || !a.integrated || !running || switchInProgress
                || stopRequested || !desiredRunning()) {
            memOverChecks = 0;
            return;
        }
        int tp = tunPid;
        if (tp <= 0) { memOverChecks = 0; return; }
        ActivityManager am = (ActivityManager)
                getSystemService(Context.ACTIVITY_SERVICE);
        if (am == null) return;
        android.os.Debug.MemoryInfo[] infos =
                am.getProcessMemoryInfo(new int[]{
                        android.os.Process.myPid(), tp});
        if (infos == null || infos.length < 2) return;
        int mainKb = infos[0].getTotalPss();
        int tunKb = infos[1].getTotalPss();
        int tunMb = tunKb / 1024;
        if (tunMb > 200) {
            LogBus.add("内存看门狗: TUN子进程 " + tunMb
                    + "MB (判定阈值 300MB, 只看子进程), 主进程 "
                    + mainKb / 1024 + "MB (仅记录不判定)");
        }
        if (tunMb < 300) { memOverChecks = 0; return; }
        memOverChecks++;
        LogBus.add("内存看门狗: TUN子进程超 300MB 第 "
                + memOverChecks + "/3 次");
        if (memOverChecks < 3) return;
        long now = System.currentTimeMillis();
        if (now - lastMemRestartAt < 600_000) {
            LogBus.add("内存看门狗冷却中, 跳过本次重建");
            memOverChecks = 0;
            return;
        }
        lastMemRestartAt = now;
        memOverChecks = 0;
        LogBus.add("内存看门狗: 连续超限, 杀 TUN 子进程重建核心释放内存");
        rebuildTunNow(a, "内存超限重建核心");
    }

    // stream 数据面僵死终极保底 (核心日志 stream-zombie-restart:
    // 长休眠直换 token 后探活仍失败, 或看门狗连续触发下行仍为0):
    // 走现成杀 TUN 子进程重建快路径整重启, 等同手动重启代理那一下,
    // 旧连接由新核心孤儿 RST 逼应用重连。2 分钟冷却 (核心侧也有
    // 一层), 网络/服务端真不可达时不循环重建, 冷却后下次探活/
    // 看门狗再请求。切换中/已停/非期望运行一律不复活。
    private void onStreamZombieRestart() {
        onStreamZombieRestart(false);
    }

    private void onStreamZombieRestart(boolean forceNoNetwork) {
        Stack a = active;
        if (a == null || !a.integrated || !running || switchInProgress
                || stopRequested || !desiredRunning()) return;
        if (!forceNoNetwork && !hasValidatedPhysicalNetwork()) {
            // 无网整重启注定失败, 纯耗电拆 TUN: 挂起待网络
            // 回调恢复后执行, 不占整重启冷却。
            zombieDeferredNoNetwork = true;
            suspendForNoNetwork("stream 僵死整重启");
            return;
        }
        long now = System.currentTimeMillis();
        if (now - lastZombieRestartAt < 120_000) {
            LogBus.add("stream 僵死整重启冷却中, 跳过本次重建 ("
                    + "距上次 " + (now - lastZombieRestartAt) / 1000 + "s)");
            return;
        }
        lastZombieRestartAt = now;
        LogBus.add("stream 数据面僵死自愈: 杀 TUN 子进程整重启重建 "
                + "(终极保底, 旧连接将由孤儿 RST 逼应用重连)");
        rebuildTunNow(a, "stream 僵死整重启自愈");
    }

    // 从集成配置文件摘掉智能表路径行 (direct-domains/smart-domains),
    // 其余原样: CoreService 不重写整份配置 (那是 MainActivity 的活),
    // 只摘这一行让重建的核心不加载智能表。
    private void stripSmartFromConfig(String configFile) {
        if (configFile == null) return;
        try {
            File f = new File(getFilesDir(), configFile);
            if (!f.isFile()) return;
            String text = new String(java.nio.file.Files.readAllBytes(
                    f.toPath()), StandardCharsets.UTF_8);
            StringBuilder out = new StringBuilder();
            boolean changed = false;
            for (String line : text.split("\n", -1)) {
                String t = line.trim();
                if (t.startsWith("direct-domains =")
                        || t.startsWith("smart-domains =")) {
                    changed = true;
                    continue;
                }
                out.append(line).append("\n");
            }
            if (changed) {
                try (FileOutputStream o = new FileOutputStream(f)) {
                    o.write(out.toString().getBytes(StandardCharsets.UTF_8));
                }
                LogBus.add("已从 " + configFile + " 摘掉智能 DNS 表路径");
            }
        } catch (Exception e) {
            LogBus.add("摘智能 DNS 配置行失败 (" + configFile + "): " + e);
        }
    }

    private void onTunStarted() {
        Stack target = (switchInProgress && next != null && next.integrated)
                ? next : active;
        if (target == null || !target.integrated) return;
        target.ready = true;
        target.listening = true;
        if (target.coreStableSinceUptime == 0) {
            target.coreStableSinceUptime = SystemClock.uptimeMillis();
        }
        target.readyLatch.countDown();
        // 不拿配置值冒充实测传输: 标签等核心 tunnel up /
        // transport 回报 (onTunLogLine) 再定。
        if (target == active) {
            tunnelTransport = target.transport;
            updateNotification(target);
        }
    }

    // 集成 TUN 启动失败/核心异常退出 (非切换期间): 退避后杀子进程
    // 清 gomobile native 状态再重建。切换期间由切换线程处理
    // (gojni 不一致先杀进程以新核心重试一次, 其余回滚旧栈)。
    private void onTunFailed(boolean gojniMismatch, boolean gojniRunFailed) {
        Stack a = active;
        if (a == null || !a.integrated || switchInProgress
                || stopRequested || !desiredRunning()) return;
        // 核心异常退出: 系统退出记录可能已生成 (崩溃/被杀), 查一次。
        // mismatch/下载版回退是主动杀进程重建, 不查免得记假账。
        if (!gojniMismatch && !gojniRunFailed) {
            logExitReasons(this, "集成核心异常退出");
        }
        a.ready = false;
        a.listening = false;
        a.transport = "";
        tunnelTransport = "";
        // 核心已死: 通知立即改非运行文案, 不留 stale 的运行中。
        updateNotificationText("TsuXray 核心异常",
                "集成核心已退出, 自动重启中");
        if (gojniMismatch) {
            // 已加载旧集成核心的残留进程: 立即杀进程重建加载选中版,
            // 不算核心失败、不吃退避; 60 秒内第二次仍不一致说明杀
            // 进程没生效, 改走正常退避重启防死循环。
            long now = System.currentTimeMillis();
            if (now - lastGojniMismatchRebuildAt > 60000
                    && !a.integratedRestartScheduled) {
                lastGojniMismatchRebuildAt = now;
                LogBus.add("TUN 子进程已加载旧集成核心, 杀进程重建加载选中版");
                rebuildTunNow(a, "集成核心版本不一致, 重建加载选中版");
                return;
            }
            LogBus.add("集成核心版本不一致重建后仍不一致, 改走退避重启");
        }
        if (gojniRunFailed && armGojniBuiltinFallback(a)) {
            // 下载版 gojni 已加载进 :tun 进程换不掉, 必须杀进程后
            // 以内置版重试一次; prefs 选中值保留不变 (见 arm 日志)。
            rebuildTunNow(a, "下载版集成核心启动失败, 回退内置重试");
            return;
        }
        scheduleIntegratedRestart(a);
    }

    // 立即杀 TUN 子进程重建 (mismatch/下载版回退共用, 不吃退避)。
    // 拉起前复查手动停止/epoch/期望状态, 停止后绝不复活 TUN。
    // synchronized 与 scheduleIntegratedRestart 共用同一把锁,
    // integratedRestartScheduled 的检查+置位原子, 防双重重建。
    private synchronized void rebuildTunNow(Stack a, String why) {
        if (a.integratedRestartScheduled) return;
        a.integratedRestartScheduled = true;
        updateNotificationText("TsuXray 重启中", why);
        int epoch = stopEpoch;
        Thread t = new Thread(() -> {
            try {
                synchronized (CoreService.this) {
                    if (stopRequested || epoch != stopEpoch || a != active
                            || !desiredRunning() || switchInProgress) return;
                }
                killTunProcess();
                synchronized (CoreService.this) {
                    if (stopRequested || epoch != stopEpoch || a != active
                            || !desiredRunning() || switchInProgress) return;
                }
                a.ready = false;
                a.listening = false;
                a.transport = "";
                tunnelTransport = "";
                a.coreStartUptime = SystemClock.uptimeMillis();
                startTun(a);
            } finally {
                // 标志保持到拉起完成, 期间新的失败回调不重复排重建。
                a.integratedRestartScheduled = false;
            }
        }, "tun-rebuild-now");
        t.setDaemon(true);
        t.start();
    }

    // 下载版 gojni 启动失败回退内置的武装判定: 选中为下载版且本栈
    // 还没回退过才武装。只改本栈会话标记, 不动 prefs gojniSelected
    // (用户选中保留, 下次手动重启/切换新栈仍先试下载版, 再失败
    // 再回退); 武装后本栈后续退避重启也走内置, 不反复撞坏版。
    private boolean armGojniBuiltinFallback(Stack s) {
        if (s == null || !s.integrated || s.gojniFallbackTried) return false;
        String sel = getSharedPreferences("cfg", MODE_PRIVATE)
                .getString("gojniSelected", "builtin");
        if (sel == null || sel.isEmpty() || "builtin".equals(sel)) {
            return false;
        }
        s.gojniFallbackTried = true;
        s.gojniForceBuiltin = true;
        LogBus.add("下载版集成核心 " + sel + " 启动失败, 本次会话回退"
                + "内置核心重试一次 (prefs 选中值保留 " + sel
                + " 不变, 下次手动重启仍先试下载版)");
        return true;
    }

    // VPN 权限被系统撤销 (用户在系统设置里断开/别的 VPN 抢占):
    // 状态改非运行、期望状态清掉防自动重启抢 VPN、通知改未连接,
    // 主页靠 running=false 显示未连接。服务保持前台只为留通知,
    // 用户在 App 里点连接走 ACTION_START 重新拉起。
    private void onVpnRevoked() {
        LogBus.add("VPN 权限被撤销, 停止核心, 状态改为未连接");
        stopEpoch++;
        stopRequested = true;
        noNetworkSuspended = false;
        zombieDeferredNoNetwork = false;
        pendingRestart = null;
        setDesiredRunning(false);
        tunnelTransport = "";
        Stack a = active;
        if (a != null) {
            a.ready = false;
            a.listening = false;
            a.transport = "";
        }
        stopAllAsync(false);
        setTunState("stopped");
        updateNotificationText("TsuXray 未连接",
                "VPN 权限已被撤销, 请重新连接");
    }

    // TUN 子进程异常死亡 (系统杀/崩溃) 时重建; 主动切换杀不触发。
    // 判活双保险: 心跳广播 (间隔按设置三档) + ActivityManager 同 uid 进程
    // 列表, 任一证明活着就不重建。不能用 /proc/<pid> 判活: 安卓
    // SELinux/hidepid 下主进程看不到子进程 /proc, 恒误判死亡。
    // 判死需心跳超时且进程列表无此 pid, 并连续两次确认。
    // 重建退避: 间隔 5/15/30/60 秒封顶, 稳定运行 2 分钟后清零。
    private void startTunMonitor() {
        if (monitorRunning) return;
        monitorRunning = true;
        Thread t = new Thread(() -> {
            while (monitorRunning) {
                // 后台降耗: 无会话/未期望运行/未就绪且非挂起非
                // 启动中时 30 秒一醒 (原默认 5 秒), 判活/挂起
                // 恢复/启动超时路径仍按 monitorMs() 不打折。
                Stack pre = active;
                monitorWait(MonitorPolicy.tunSleepMs(noNetworkSuspended,
                        pre != null, desiredRunning(), stopRequested,
                        switchInProgress, pre != null && pre.ready,
                        "starting".equals(tunState), monitorMs()));
                if (!monitorRunning) break; // destroy 后不许再判活/重建
                Stack a = active;
                // 无网挂起的兜底恢复: 回调漏报时轮询发现已验证
                // 网络立即重建; 长时间只有未验证网络时每 5 分钟
                // 给一次尝试 (验证被挡但隧道可通的网络不至
                // 永久挂起, 失败重新挂起不计数)。只在挂起态
                // 扫描, 正常运行零开销。
                if (noNetworkSuspended && a != null && !stopRequested
                        && !switchInProgress && desiredRunning()) {
                    if (hasValidatedPhysicalNetwork()) {
                        onNetworkRecovered("监视轮询");
                    } else if ((System.currentTimeMillis()
                                    - lastSuspendRetryAt > 300_000
                            && hasPhysicalInternetNetwork())
                            || System.currentTimeMillis()
                                    - lastSuspendRetryAt > 3_600_000) {
                        // 未验证网络 5 分钟尝试一次, 1 小时兜底:
                        // caps 判读再怪 (无 INTERNET 标记等) 也
                        // 不永久挂起; 无网期间不拆 TUN 空转。
                        lastSuspendRetryAt = System.currentTimeMillis();
                        noNetworkSuspended = false;
                        LogBus.add("物理网络未验证已久, 尝试重建一次"
                                + " (失败重新挂起不计数)");
                        a.coreFailures = 0;
                        if (zombieDeferredNoNetwork) {
                            zombieDeferredNoNetwork = false;
                            onStreamZombieRestart(true);
                        } else if (a.integrated) {
                            rebuildTunNow(a, "未验证网络尝试重建");
                        } else if (!a.ready) {
                            startStack(a, false);
                        }
                    }
                    continue;
                }
                // 集成核心启动期间子进程死亡: 还没 started/ready,
                // 下面的重建判活够不着。starting 超 30 秒且心跳已
                // 过期判启动失败, 走集成退避重启, 不卡死在 starting。
                if (a != null && a.integrated && !stopRequested
                        && !switchInProgress && !tunIntentionalKill
                        && desiredRunning()
                        && "starting".equals(tunState)
                        && a.coreStartUptime > 0
                        && SystemClock.uptimeMillis() - a.coreStartUptime > 30000
                        && System.currentTimeMillis() - tunLastHeartbeat
                                >= heartbeatFreshMs()) {
                    LogBus.add("集成核心启动超时且 TUN 子进程无心跳, 自动重启");
                    logExitReasons(this, "TUN启动超时判死");
                    setTunState("failed");
                    a.ready = false;
                    // 下载版启动挂死也算启动失败: 退避重启改走内置。
                    armGojniBuiltinFallback(a);
                    scheduleIntegratedRestart(a);
                    continue;
                }
                if (a == null || !a.tunEnabled || !a.ready || stopRequested
                        || switchInProgress || tunIntentionalKill
                        || !desiredRunning()) {
                    tunDeadChecks = 0;
                    continue;
                }
                int pid = tunPid;
                long now = System.currentTimeMillis();
                if (pid <= 0 || !"started".equals(tunState)
                        || SystemClock.uptimeMillis() - tunStartUptime <= 5000) {
                    tunDeadChecks = 0;
                    continue;
                }
                boolean heartbeatFresh = now - tunLastHeartbeat < heartbeatFreshMs();
                if (heartbeatFresh || pidAlive(pid)) {
                    tunDeadChecks = 0;
                    if (SystemClock.uptimeMillis() - tunStartUptime > 120000) tunRebuildCount = 0;
                    continue;
                }
                tunDeadChecks++;
                if (tunDeadChecks < 2) continue;
                tunDeadChecks = 0;
                int epoch = stopEpoch;
                long[] gaps = {5000, 15000, 30000, 60000};
                long gap = gaps[Math.min(tunRebuildCount, gaps.length - 1)];
                long wait = tunLastRebuildAt + gap - now;
                if (wait > 0) {
                    LogBus.add("TUN 子进程疑似异常退出 (pid=" + pid
                            + "), 重建退避等待 " + (wait / 1000) + " 秒");
                    try { Thread.sleep(wait); } catch (Exception ignored) {}
                    // 等待期间心跳恢复/状态变化/手动停止就放弃这次重建。
                    if (stopRequested || epoch != stopEpoch || a != active
                            || !desiredRunning() || switchInProgress
                            || tunIntentionalKill
                            || System.currentTimeMillis() - tunLastHeartbeat < heartbeatFreshMs()
                            || pidAlive(pid)) continue;
                }
                if (!hasValidatedPhysicalNetwork()) {
                    // 无网重建 TUN 注定握手失败: 挂起等恢复,
                    // 不计重建次数不拆 TUN 空转。
                    suspendForNoNetwork("TUN 子进程重建");
                    continue;
                }
                tunRebuildCount++;
                tunLastRebuildAt = System.currentTimeMillis();
                LogBus.add("TUN 子进程异常退出 (pid=" + pid
                        + ", 心跳超时且进程列表无此 pid), 重建 TUN (第 "
                        + tunRebuildCount + " 次)");
                logExitReasons(this, "TUN子进程判死");
                tunPid = 0;
                setTunState("");
                // 拉起 TUN 前最后复查, 手动停止后不复活。
                if (stopRequested || epoch != stopEpoch || a != active
                        || !desiredRunning() || switchInProgress) continue;
                startTun(a);
            }
        }, "tun-monitor");
        t.setDaemon(true);
        t.start();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent != null && ACTION_STOP.equals(intent.getAction())) {
            stopEpoch++;
            stopRequested = true;
            noNetworkSuspended = false;
            zombieDeferredNoNetwork = false;
            pendingRestart = null;
            pendingStartAfterStop = null;
            setDesiredRunning(false);
            // 停 TUN 要等子进程退出+VPN 拆除 (双开时数秒),
            // 绝不在主线程同步等: 2027-01-02 真机手动断开
            // 主线程堵约 9 秒 ANR。后台停, 主页靠 stopping
            // 忽略期间的排队点击。
            running = false;
            stopAllAsync(true);
            return START_NOT_STICKY;
        }
        if (stopping) {
            // 断开未完又来启动/重启: 只留最新一份, 停完再发,
            // 不与停 TUN 的拆除竞态建新 TUN。
            pendingStartAfterStop = intent;
            stopRequested = false;
            return START_STICKY;
        }
        boolean restart = intent != null
                && ACTION_RESTART.equals(intent.getAction());
        // 通知文案按模式: 切换中先保持旧栈文案, 切换成功再更新;
        // 初次启动/恢复按目标栈 (intent 规格或持久化活动栈)。
        if (active != null && (restart || running)) {
            startForegroundWithNotification(notificationText(active));
        } else if (intent != null && intent.hasExtra("specSet")) {
            startForegroundWithNotification(
                    notificationText(stackFromIntent(intent)));
        } else {
            Stack persisted = loadPersistedStack();
            startForegroundWithNotification(persisted != null
                    ? notificationText(persisted) : "SOCKS 代理核心");
        }
        if (restart && active != null && running) {
            // 并行预启动切换; 切换中又来请求只保留最新一份排队。
            synchronized (this) {
                if (switchThreadRunning) {
                    pendingRestart = intent;
                    return START_STICKY;
                }
                switchThreadRunning = true;
            }
            stopRequested = false;
            noNetworkSuspended = false;
            zombieDeferredNoNetwork = false;
            switchInProgress = true;
            Thread t = new Thread(() -> switchLoop(intent), "core-switch");
            t.setDaemon(true);
            t.start();
            return START_STICKY;
        }
        if (running && active != null) return START_STICKY;
        Stack spec;
        // 撤销/停止后同实例重新连接: 先清停止标记, 否则
        // persistActive 的停止守卫会误拦本次期望状态落盘。
        stopRequested = false;
        if (intent != null && intent.hasExtra("specSet")) {
            spec = stackFromIntent(intent);
            persistActive(spec);
        } else {
            // 开机自启/被系统杀后 null intent: 按持久化活动栈恢复。
            spec = loadPersistedStack();
            if (spec == null) {
                stopForeground(STOP_FOREGROUND_REMOVE);
                stopSelf();
                return START_NOT_STICKY;
            }
            LogBus.add("服务恢复, 按上次活动栈启动 (gen=" + spec.gen
                    + ", TUN=" + spec.tunEnabled + ")");
        }
        stopRequested = false;
        noNetworkSuspended = false;
        zombieDeferredNoNetwork = false;
        active = spec;
        running = true;
        checkBatteryWhitelistOnce();
        // 手动连接 (带 specSet) 重置窗口间隔; 开机/系统恢复走自动间隔。
        ensureWakeLock(intent != null && intent.hasExtra("specSet"));
        startStack(spec, false);
        return START_STICKY;
    }

    private Stack stackFromIntent(Intent intent) {
        Stack s = new Stack();
        s.set = intent.getIntExtra("specSet", 0);
        s.userPort = intent.getIntExtra("port", 1080);
        s.coreSocksPort = intent.getIntExtra("coreSocksPort", s.userPort);
        s.xrayPort = intent.getIntExtra("xrayPort", -1);
        s.v6Port = intent.getIntExtra("v6Port", -1);
        s.controlPort = intent.getIntExtra("controlPort", -1);
        s.configFile = intent.getStringExtra("configFile");
        if (s.configFile == null) s.configFile = "config.toml";
        s.xrayFile = intent.getStringExtra("xrayFile");
        if (s.xrayFile == null) s.xrayFile = "xray.json";
        s.noYamabiko = intent.getBooleanExtra("noYamabiko", false);
        s.tunEnabled = intent.getBooleanExtra("tun", false);
        // 模式判定唯一口径: tsubasa 节点 (有 yamabiko) 恒集成 TUN。
        s.integrated = !s.noYamabiko;
        if (s.integrated) s.tunEnabled = true;
        String b = intent.getStringExtra("bypass");
        s.bypass = b == null ? "" : b;
        s.appMode = intent.getIntExtra("appMode", 0);
        String ta = intent.getStringExtra("tunAddr");
        s.tunAddr = ta == null || ta.isEmpty() ? "10.9.0.2" : ta;
        s.ipv6Tunnel = intent.getBooleanExtra("ipv6Tunnel", false);
        String ie = intent.getStringExtra("ipv6Effective");
        s.ipv6Effective = ie == null || ie.isEmpty()
                ? (s.ipv6Tunnel ? "tunnel" : "block") : ie;
        return s;
    }

    private void persistActive(Stack s) {
        // 手动停止/撤销后切换线程迟到的 persist 不能恢复期望运行,
        // 否则开机/恢复路径会把已停的连接又拉起来。
        if (stopRequested) {
            LogBus.add("已停止, 跳过 persistActive 不恢复期望运行状态");
            return;
        }
        getSharedPreferences("cfg", MODE_PRIVATE).edit()
                .putBoolean("runtimeDesired", true)
                .putBoolean("runtimeTun", s.tunEnabled)
                .putInt("runtimePort", s.userPort)
                .putString("runtimeBypass", s.bypass)
                .putInt("runtimeAppMode", s.appMode)
                .putString("runtimeTunAddr", s.tunAddr)
                .putBoolean("runtimeIpv6Tunnel", s.ipv6Tunnel)
                .putString("runtimeIpv6Effective", s.ipv6Effective)
                .putBoolean("runtimeNoYamabiko", s.noYamabiko)
                .putBoolean("runtimeIntegrated", s.integrated)
                .putInt("activePortSet", s.set)
                .putInt("runtimeCoreSocksPort", s.coreSocksPort)
                .putInt("runtimeXrayPort", s.xrayPort)
                .putInt("runtimeV6Port", s.v6Port)
                .putInt("runtimeControlPort", s.controlPort)
                .putString("runtimeConfigFile", s.configFile)
                .putString("runtimeXrayFile", s.xrayFile)
                .apply();
    }

    private Stack loadPersistedStack() {
        SharedPreferences prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        if (!prefs.getBoolean("runtimeDesired", false)) return null;
        Stack s = new Stack();
        s.set = prefs.getInt("activePortSet", 0);
        s.userPort = prefs.getInt("runtimePort", 1080);
        s.coreSocksPort = prefs.getInt("runtimeCoreSocksPort", s.userPort);
        s.xrayPort = prefs.getInt("runtimeXrayPort", -1);
        s.v6Port = prefs.getInt("runtimeV6Port", -1);
        s.controlPort = prefs.getInt("runtimeControlPort", -1);
        s.configFile = prefs.getString("runtimeConfigFile", "config.toml");
        s.xrayFile = prefs.getString("runtimeXrayFile", "xray.json");
        s.noYamabiko = prefs.getBoolean("runtimeNoYamabiko", false);
        s.tunEnabled = prefs.getBoolean("runtimeTun", true);
        s.integrated = !s.noYamabiko;
        if (s.integrated) s.tunEnabled = true;
        s.bypass = prefs.getString("runtimeBypass", "");
        s.appMode = prefs.getInt("runtimeAppMode", 0);
        String rta = prefs.getString("runtimeTunAddr", "10.9.0.2");
        s.tunAddr = rta == null || rta.isEmpty() ? "10.9.0.2" : rta;
        s.ipv6Tunnel = prefs.getBoolean("runtimeIpv6Tunnel", false);
        s.ipv6Effective = prefs.getString("runtimeIpv6Effective",
                s.ipv6Tunnel ? "tunnel" : "block");
        return s;
    }

    private void setDesiredRunning(boolean desired) {
        getSharedPreferences("cfg", MODE_PRIVATE).edit()
                .putBoolean("runtimeDesired", desired)
                .apply();
        wakeMonitors();
    }

    private boolean desiredRunning() {
        return getSharedPreferences("cfg", MODE_PRIVATE)
                .getBoolean("runtimeDesired", false);
    }

    private boolean residentWakeLockEnabled() {
        try {
            return getSharedPreferences("cfg", MODE_PRIVATE)
                    .getBoolean("residentWakeLock", false);
        } catch (Exception e) { return false; }
    }

    // 连接全生命周期入口 (启动/切节点/核心重启/拉 TUN 前都调):
    // 主进程只做 git 正式版 60 秒窗口式, 只保启动/切换窗口,
    // 自动触发 5 分钟内只开一次 (防核心反复重启续期拖成常驻),
    // 手动连接/切节点 (manualReset) 重置间隔立即开窗。常驻
    // WakeLock 不再在主进程持有: 设置开关开时改在 :tun 进程
    // 持 (集成核心与 hev 都在 :tun, 主进程锁保不住核心进程),
    // 开关值经 startTun intent / ACTION_WAKELOCK 传 :tun。
    // 断开/停止在 stopAll 释放窗口锁, 进程被杀系统回收。
    // 连接时检测电池优化白名单: 未忽略提示, 7 天节流
    // 一次 (持久化上次提示时刻, 故意开后台限制测试时不每次
    // 连接都弹), 不自动改设置。MainActivity 消费
    // batteryPromptPending。已忽略时清节流记录, 日后被撤销
    // 能立即再提示; 时钟回拨不让节流卡死。
    private void checkBatteryWhitelistOnce() {
        try {
            PowerManager pm = getSystemService(PowerManager.class);
            if (pm == null) return;
            SharedPreferences prefs =
                    getSharedPreferences("cfg", MODE_PRIVATE);
            if (pm.isIgnoringBatteryOptimizations(getPackageName())) {
                if (prefs.contains("battery_prompt_last_ms")) {
                    prefs.edit().remove("battery_prompt_last_ms")
                            .apply();
                }
                return;
            }
            long now = System.currentTimeMillis();
            long last = prefs.getLong("battery_prompt_last_ms", 0);
            if (last > 0 && now >= last
                    && now - last < 7L * 24 * 60 * 60 * 1000) {
                return;
            }
            prefs.edit().putLong("battery_prompt_last_ms", now)
                    .apply();
            batteryPromptPending = true;
            LogBus.add("提示: 未忽略电池优化, 熄屏 Doze 可能冻结"
                    + "隧道 (设置里可忽略电池优化, 7 天内不再提示)");
        } catch (Exception ignored) {}
    }

    private void ensureWakeLock() { ensureWakeLock(false); }

    private void ensureWakeLock(boolean manualReset) {
        synchronized (wakeLockMutex) {
            // 已停止后迟到的 ensure (重启线程竞态) 不许再持有。
            // stopAll 的释放也在同一把锁内, 且各停止路径都先置
            // stopRequested 再 stopAll。
            if (stopRequested) return;
            if (wakeLock == null) {
                PowerManager pm = getSystemService(PowerManager.class);
                wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,
                        "cc.bgb.tsuxray:core");
                wakeLock.setReferenceCounted(false);
            }
            if (manualReset) wakeLockWindowLastAt = 0;
            long now = SystemClock.elapsedRealtime();
            if (wakeLockWindowLastAt != 0
                    && now - wakeLockWindowLastAt < 300_000) {
                if (!wakeLockWindowSkipLogged) {
                    wakeLockWindowSkipLogged = true;
                    LogBus.add("WakeLock 窗口 5 分钟内已触发, "
                            + "跳过续期 (防重启风暴拖成常驻)");
                }
                return;
            }
            // 只保启动/切换窗口 60 秒, 不常驻耗电。窗口式
            // acquire(60s) 若已有旧定时释放回调, 先 release
            // 清掉再开新窗, 免旧回调提前释放新窗。
            if (wakeLock.isHeld()) wakeLock.release();
            wakeLock.acquire(60_000);
            wakeLockWindowLastAt = now;
            wakeLockWindowSkipLogged = false;
        }
    }

    // 设置里切换常驻 WakeLock 开关 (prefs 监听回调): 已连接
    // 发 ACTION_WAKELOCK 给 :tun 即时持/放, 不用重连; 未连接
    // 只存设置, 下次 startTun 经 intent 传新值。关时主进程
    // 开 60 秒窗口保过渡, 之后照正式版熄屏睡亮屏自愈。
    private void applyResidentWakeLockSetting() {
        boolean enabled = residentWakeLockEnabled();
        synchronized (wakeLockMutex) {
            if (!running || stopRequested || active == null) return;
        }
        try {
            Intent ti = new Intent(this, TunService.class);
            ti.setAction(TunService.ACTION_WAKELOCK);
            ti.putExtra("residentWakeLock", enabled);
            startService(ti);
            LogBus.add("常驻 WakeLock 开关已通知 :tun: "
                    + (enabled ? "开 (在 :tun 持锁)" : "关 (释放, 照正式版自愈)"));
        } catch (Exception e) {
            LogBus.add("常驻 WakeLock 通知 :tun 失败: " + e);
        }
        if (!enabled) ensureWakeLock(true);
    }

    private void releaseWakeLock() {
        synchronized (wakeLockMutex) {
            if (wakeLock != null && wakeLock.isHeld()) wakeLock.release();
            wakeLock = null;
            wakeLockWindowLastAt = 0;
            wakeLockWindowSkipLogged = false;
        }
    }

    private long backoffMs(int failures) {
        int idx = Math.min(Math.max(failures - 1, 0),
                RESTART_BACKOFF_MS.length - 1);
        return RESTART_BACKOFF_MS[idx];
    }

    // ---------- 切换: 并行预启动 -> 杀 TUN 子进程 -> 重建 -> 杀旧栈 ----------

    private void switchLoop(Intent first) {
        Intent current = first;
        try {
            while (current != null && !stopRequested) {
                doSwitch(current);
                synchronized (this) {
                    current = pendingRestart;
                    pendingRestart = null;
                }
            }
        } finally {
            synchronized (this) {
                switchThreadRunning = false;
            }
            switchInProgress = false;
            // 切换收尾期间活动集成核心死亡会被 onTunFailed 因
            // switchInProgress 吞掉: 收尾复查 tunState, 失败就补
            // 安排退避重启 (已安排时 schedule 内部守卫防重复)。
            Stack a = active;
            if (!stopRequested && desiredRunning() && a != null
                    && a.integrated && "failed".equals(tunState)) {
                LogBus.add("切换收尾发现集成核心已失败, 安排自动重启");
                scheduleIntegratedRestart(a);
            }
        }
    }

    private void doSwitch(Intent intent) {
        currentSwitchGen = intent.getLongExtra("switchGen", 0);
        Stack old = active;
        if (old == null) {
            markSwitchDone(false, "无活动栈");
            return;
        }
        Stack ns = stackFromIntent(intent);
        // 端口冲突只看真绑定的端口: 集成栈只绑 control (顺序切换,
        // 旧 TUN 先停, 不冲突); 普通栈只绑 Xray 入站; tsubasa 纯
        // SOCKS 绑 socks/xray/control 三个。占位端口不算冲突。
        boolean portConflict = !ns.integrated && (
                (!ns.noYamabiko && !old.integrated
                        && ns.coreSocksPort == old.coreSocksPort)
                || (!old.integrated && ns.xrayPort == old.xrayPort)
                || (!old.integrated && ns.v6Port > 0
                        && (ns.v6Port == old.v6Port
                                || ns.v6Port == old.xrayPort
                                || ns.xrayPort == old.v6Port))
                || (!ns.noYamabiko && ns.controlPort == old.controlPort));
        if (portConflict) {
            LogBus.add("新栈端口与旧栈冲突, 取消切换保留旧栈");
            markSwitchDone(false, "端口冲突, 已取消切换");
            return;
        }
        ns.gen = ++nextGen;
        if (ns.integrated) {
            doSwitchToIntegrated(old, ns);
            return;
        }
        int epoch = stopEpoch;
        switchInProgress = true;
        switchSuccess = false;
        switchFailReason = "";
        ensureWakeLock(true);
        long t0 = System.currentTimeMillis();
        LogBus.add("新栈并行预启动 (gen=" + ns.gen + ", 旧栈 gen=" + old.gen
                + " 继续承载, 新核心端口 socks=" + ns.coreSocksPort
                + " xray=" + ns.xrayPort + " v6=" + ns.v6Port
                + " control=" + ns.controlPort + ")");
        next = ns;
        startStack(ns, true);
        boolean ready = false;
        try {
            // auto 回退 TCP 最长等 8 秒握手, 加 Argon2/Xray 启动留 20 秒。
            ready = ns.readyLatch.await(20, TimeUnit.SECONDS) && ns.ready;
        } catch (Exception ignored) {}
        if (stopRequested || epoch != stopEpoch) {
            killStack(ns, "切换被手动停止取消");
            if (next == ns) next = null;
            markSwitchDone(false, "手动停止取消");
            return;
        }
        if (!ready && !ns.failed && !stopRequested
                && epoch == stopEpoch) {
            // 容错复核: ready 信号迟到时再等 3 秒, 实际就绪不误杀。
            try {
                ready = ns.readyLatch.await(3, TimeUnit.SECONDS)
                        && ns.ready;
            } catch (Exception ignored) {}
            if (ready) LogBus.add("复核(预启动): 新栈实际已就绪, 继续切换");
        }
        if (!ready) {
            LogBus.add("新栈预启动失败 (gen=" + ns.gen + "), 保留旧栈不断流");
            killStack(ns, "新栈预启动失败");
            if (next == ns) next = null;
            // 旧栈在预启动期间异常死亡时, 失败后补恢复旧栈。
            // 旧集成栈 process/xrayProcess 恒为 null (核心在 :tun
            // 子进程), 必须先按 tunState 判: started 说明健康不动,
            // 绝不能落到 yamabiko/Xray 分支误杀健康集成核心。
            if (old.integrated && !stopRequested && epoch == stopEpoch
                    && !"started".equals(tunState)) {
                LogBus.add("旧集成 TUN 已不在运行, 重建旧集成核心");
                killTunProcess();
                if (!stopRequested && epoch == stopEpoch) startTun(old);
            } else if (!old.integrated && !old.noYamabiko
                    && old.process == null && !stopRequested) {
                LogBus.add("旧栈隧道核心已退出, 退避重启旧栈");
                scheduleCoreRestart(old);
            } else if (!old.integrated && old.xrayProcess == null
                    && !stopRequested) {
                LogBus.add("旧栈 Xray 已退出, 退避重启旧栈 Xray");
                scheduleXrayRestart(old);
            }
            markSwitchDone(false, ns.failed
                    ? "新栈预启动失败(failed), 已保留旧栈"
                    : "新栈预启动超时, 已保留旧栈");
            return;
        }
        LogBus.add("新栈预启动就绪 (gen=" + ns.gen + ", 耗时 "
                + (System.currentTimeMillis() - t0) + "ms), 开始切换 TUN");
        long switchStart = System.currentTimeMillis();
        // 杀 TUN 子进程清 hev native 状态 (等同全退出那一下, 但只杀子进程)。
        if (old.tunEnabled || tunPid > 0) {
            killTunProcess();
        }
        // persist/拉 TUN 前复查手动停止: 停止后不切 active、
        // 不恢复期望状态、不再拉起 TUN。
        if (stopRequested || epoch != stopEpoch) {
            killStack(ns, "切换被手动停止取消");
            killStack(old, "切换被手动停止取消");
            if (next == ns) next = null;
            markSwitchDone(false, "手动停止取消");
            return;
        }
        synchronized (this) {
            active = ns;
            activeSwitchGen = currentSwitchGen;
            next = null;
            tunnelTransport = ns.transport;
        }
        persistActive(ns);
        boolean tunOk = true;
        if (ns.tunEnabled) {
            tunOk = startTunAndWait(ns, 3000);
            if (stopRequested || epoch != stopEpoch) {
                killTunProcess();
                killStack(ns, "切换被手动停止取消");
                killStack(old, "切换被手动停止取消");
                synchronized (this) {
                    if (active == ns) active = null;
                }
                markSwitchDone(false, "手动停止取消");
                return;
            }
            if (!tunOk && recheckTunUp(ns, "TUN 重建")) tunOk = true;
            if (!tunOk) {
                // 重建失败且旧栈还在: 回滚 TUN 到旧栈, 杀新栈。
                LogBus.add("TUN 重建失败, 回滚到旧栈 (gen=" + old.gen + ")");
                killTunProcess();
                if (stopRequested || epoch != stopEpoch) {
                    killStack(ns, "切换被手动停止取消");
                    killStack(old, "切换被手动停止取消");
                    markSwitchDone(false, "手动停止取消");
                    return;
                }
                synchronized (this) {
                    active = old;
                    activeSwitchGen = 0;
                    tunnelTransport = old.transport;
                }
                persistActive(old);
                if (old.tunEnabled
                        && !startTunAndWait(old, old.integrated ? 25000 : 3000)) {
                    // 回滚 TUN 也失败不能吞: 旧集成走退避重启自愈,
                    // 旧普通 TUN 明确告警 (monitor 靠 ready 判活,
                    // failed 态够不着, 不能假报已回滚)。
                    if (old.integrated) {
                        LogBus.add("警告: 回滚旧集成核心也失败, 将自动重试");
                        old.ready = false;
                        scheduleIntegratedRestart(old);
                    } else {
                        LogBus.add("警告: 回滚旧 TUN 失败, 看日志");
                    }
                }
                killStack(ns, "TUN 重建失败回滚");
                markSwitchDone(false, tunStartTimedOut
                        ? "TUN 重建超时, 已回滚旧栈"
                        : "TUN 重建失败(failed), 已回滚旧栈");
                return;
            }
            LogBus.add("TUN 已重建指向新 Xray 入站 " + ns.xrayPort
                    + ", 切换断流约 "
                    + (System.currentTimeMillis() - switchStart) + "ms");
        } else {
            LogBus.add("新栈已切换 (gen=" + ns.gen + ", TUN 关), 耗时 "
                    + (System.currentTimeMillis() - switchStart) + "ms");
        }
        if (stopRequested || epoch != stopEpoch) {
            killTunProcess();
            killStack(ns, "切换被手动停止取消");
            killStack(old, "切换被手动停止取消");
            synchronized (this) {
                if (active == ns) active = null;
            }
            markSwitchDone(false, "手动停止取消");
            return;
        }
        // 杀旧核心 + 旧转发器, 再起新转发器占用户 SOCKS 端口。
        killStack(old, "旧栈");
        stopForwarder();
        startForwarderIfNeeded(ns);
        updateNotification(ns);
        markSwitchDone(true, "");
        LogBus.add("切换完成 (gen=" + ns.gen + ", 总耗时 "
                + (System.currentTimeMillis() - t0) + "ms)");
    }

    // 切入集成模式 (含集成->集成): 单 VPN 接口 + 核心绑 TUN fd,
    // 无法并行预启动, 顺序切换。旧栈核心/旧集成配置保留到新集成
    // 核心确认 started 才杀/弃, 失败回滚: 旧集成按旧配置重起,
    // 旧 TUN 栈重建 hev TUN 指向旧 Xray, 旧纯 SOCKS 核心未动。
    private void doSwitchToIntegrated(Stack old, Stack ns) {
        int epoch = stopEpoch;
        switchInProgress = true;
        switchSuccess = false;
        switchFailReason = "";
        ensureWakeLock(true);
        long t0 = System.currentTimeMillis();
        LogBus.add("切换到集成模式 (gen=" + ns.gen + ", 旧栈 gen=" + old.gen
                + (old.integrated ? " 集成" : old.tunEnabled ? " TUN" : " 纯 SOCKS")
                + "): 顺序切换, 停旧 TUN 后起集成核心, control="
                + ns.controlPort);
        next = ns;
        ns.ready = false;
        ns.failed = false;
        ns.listening = false;
        ns.intentionalStop = false;
        ns.transport = "";
        ns.configuredTransport = readConfiguredTransport(
                new File(getFilesDir(), ns.configFile));
        ns.coreStartUptime = SystemClock.uptimeMillis();
        if (old.tunEnabled || tunPid > 0) {
            killTunProcess();
        }
        if (stopRequested || epoch != stopEpoch) {
            if (next == ns) next = null;
            markSwitchDone(false, "手动停止取消");
            return;
        }
        // 集成核心启动含 Argon2 + auto UDP 超时回退, 等 25 秒。
        ensureControlPortFree(ns);
        boolean ok = startTunAndWait(ns, 25000);
        if (!ok && tunFailedGojniMismatch
                && !stopRequested && epoch == stopEpoch) {
            // 残留 :tun 进程已加载旧集成核心: 杀进程后以选中版
            // 重试新栈一次, 不直接回滚 (回滚也会杀进程, 但会误报
            // 新栈失败且用旧配置)。
            LogBus.add("TUN 子进程已加载旧集成核心, 杀进程后以选中版重试新栈");
            killTunProcess();
            ok = startTunAndWait(ns, 25000);
        }
        if (!ok && (tunFailedGojniRunFailed || tunStartTimedOut)
                && !stopRequested && epoch == stopEpoch
                && armGojniBuiltinFallback(ns)) {
            // 下载版 gojni 运行失败/启动超时: 杀 :tun 进程后以
            // 内置版重试新栈一次 (prefs 选中保留, 见 arm 日志),
            // 还失败才回滚旧栈。
            killTunProcess();
            if (!stopRequested && epoch == stopEpoch) {
                ok = startTunAndWait(ns, 25000);
            }
        }
        if (stopRequested || epoch != stopEpoch) {
            killTunProcess();
            if (next == ns) next = null;
            markSwitchDone(false, "手动停止取消");
            return;
        }
        if (!ok && recheckTunUp(ns, "集成切换")) ok = true;
        if (!ok) {
            LogBus.add("集成核心启动失败 (gen=" + ns.gen + "), 回滚旧栈 (gen="
                    + old.gen + ")");
            killTunProcess();
            if (next == ns) next = null;
            if (stopRequested || epoch != stopEpoch) {
                killStack(ns, "切换被手动停止取消");
                killStack(old, "切换被手动停止取消");
                markSwitchDone(false, "手动停止取消");
                return;
            }
            synchronized (this) {
                active = old;
                activeSwitchGen = 0;
                tunnelTransport = old.transport;
            }
            persistActive(old);
            if (old.integrated) {
                old.ready = false;
                if (!startTunAndWait(old, 25000)) {
                    LogBus.add("警告: 回滚旧集成核心也失败, 将自动重试");
                    old.ready = false;
                    if (tunFailedGojniRunFailed || tunStartTimedOut) {
                        armGojniBuiltinFallback(old);
                    }
                    scheduleIntegratedRestart(old);
                }
            } else if (old.tunEnabled) {
                if (!startTunAndWait(old, 3000)) {
                    LogBus.add("警告: 回滚旧 TUN 失败, 看日志");
                }
            }
            killStack(ns, "集成切换失败回滚");
            markSwitchDone(false, tunStartTimedOut
                    ? "集成核心启动超时, 已回滚旧栈"
                    : "集成核心启动失败(failed), 已回滚旧栈");
            return;
        }
        if (stopRequested || epoch != stopEpoch) {
            killTunProcess();
            killStack(old, "切换被手动停止取消");
            if (next == ns) next = null;
            markSwitchDone(false, "手动停止取消");
            return;
        }
        synchronized (this) {
            active = ns;
            activeSwitchGen = currentSwitchGen;
            next = null;
            tunnelTransport = ns.transport;
        }
        persistActive(ns);
        killStack(old, "旧栈");
        stopForwarder();
        // 集成模式无 SOCKS 监听 (配置无 socks-listen), 不起转发器。
        updateNotification(ns);
        markSwitchDone(true, "");
        LogBus.add("切换完成 (gen=" + ns.gen + " 集成模式, 总耗时 "
                + (System.currentTimeMillis() - t0) + "ms)");
    }

    // ---------- 栈启停 ----------

    private void startStack(Stack s, boolean prestart) {
        s.coreStableSinceUptime = 0;
        s.xrayStableSinceUptime = 0;
        s.ready = false;
        s.failed = false;
        s.listening = false;
        s.xrayReady = false;
        s.intentionalStop = false;
        s.readyLatch = new CountDownLatch(1);
        ensureWakeLock();
        if (s.integrated) {
            // 集成模式独立路径: 不启 Xray/yamabiko 子进程, 直接起
            // TunService 集成模式, ready 由 started 事件确认。
            // 集成栈永不并行预启动 (单 VPN 接口), prestart 到这里
            // 说明调用方走错路, 标记失败保旧栈。
            s.transport = "";
            if (s == active) tunnelTransport = "";
            s.configuredTransport = readConfiguredTransport(
                    new File(getFilesDir(), s.configFile));
            s.coreStartUptime = SystemClock.uptimeMillis();
            if (prestart) {
                LogBus.add("集成栈不能并行预启动, 取消 (gen=" + s.gen + ")");
                onStackFailed(s, true, "集成栈不能预启动");
                return;
            }
            LogBus.add("启动集成核心 (gen=" + s.gen
                    + ", gomobile TUN 直喂, 配置 " + s.configFile
                    + ", control=127.0.0.1:" + s.controlPort + ")");
            running = true;
            ensureControlPortFree(s);
            startTun(s);
            return;
        }
        if (s.noYamabiko) {
            Thread t = new Thread(() -> {
                int port = startXray(s);
                if (s.intentionalStop) return;
                if (port <= 0) {
                    onStackFailed(s, prestart, "Xray 启动失败");
                } else {
                    onStackReady(s, prestart);
                }
            }, "xray-only-" + s.gen);
            t.setDaemon(true);
            t.start();
            return;
        }
        LogBus.add("隧道核心只用内置，忽略已下载核心文件");
        startYamabiko(s, prestart, null);
    }

    private void startYamabiko(Stack s, boolean prestart, File downloaded) {
        try {
            s.downloadedCore = downloaded != null;
            s.transport = "";
            if (s == active) tunnelTransport = "";
            File cfg = new File(getFilesDir(), s.configFile);
            s.configuredTransport = readConfiguredTransport(cfg);
            String[] cmd;
            if (downloaded != null) {
                LogBus.add("启动隧道核心 (gen=" + s.gen + ", 下载/导入版 "
                        + downloaded.getName() + ", linker64)");
                cmd = new String[]{"/system/bin/linker64",
                        downloaded.getAbsolutePath(), cfg.getAbsolutePath()};
            } else {
                String bin = getApplicationInfo().nativeLibraryDir
                        + "/libyamabiko.so";
                LogBus.add("启动隧道核心 (gen=" + s.gen + ", 内置): " + bin);
                cmd = new String[]{bin, cfg.getAbsolutePath()};
            }
            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.redirectErrorStream(true);
            pb.directory(getFilesDir());
            Process p = pb.start();
            s.process = p;
            s.coreStartUptime = SystemClock.uptimeMillis();
            running = true;
            if (downloaded != null) {
                Thread watchdog = new Thread(() -> {
                    try { Thread.sleep(10000); } catch (Exception ignored) {}
                    if (s.process == p && p.isAlive() && !s.listening
                            && !s.intentionalStop) {
                        LogBus.add("下载/导入版隧道核心 10 秒未 listening,"
                                + " 杀掉回退内置 (gen=" + s.gen + ")");
                        p.destroy();
                    }
                }, "core-watchdog-" + s.gen);
                watchdog.setDaemon(true);
                watchdog.start();
            }
            Thread reader = new Thread(() -> {
                try (BufferedReader br = new BufferedReader(
                        new InputStreamReader(p.getInputStream(),
                                StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = br.readLine()) != null) {
                        LogBus.add(line);
                        if (line.contains("tunnel up")) {
                            if (s.coreStableSinceUptime == 0) {
                                s.coreStableSinceUptime =
                                        SystemClock.uptimeMillis();
                            }
                            s.transport = "udp";
                            if (s == active)
                                tunnelTransport = "udp";
                            LogBus.add("隧道已建立 (gen=" + s.gen + "): "
                                    + line.trim());
                        }
                        if (line.contains("listening") && !s.listening) {
                            s.listening = true;
                            // 传输标签等 tunnel up 实测, 不用配置装。
                            if (!s.intentionalStop) {
                                int xrayPort = startXray(s);
                                if (s.intentionalStop) {
                                    // 已被切换取消/手动停止, 不再推进
                                } else if (xrayPort <= 0) {
                                    onStackFailed(s, prestart,
                                            "Xray 启动失败");
                                } else {
                                    onStackReady(s, prestart);
                                }
                            }
                        }
                    }
                } catch (Exception ignored) {}
                int code = -1;
                try { code = p.waitFor(); } catch (Exception ignored) {}
                LogBus.add("隧道核心已退出 (gen=" + s.gen + "), code=" + code);
                onYamabikoExit(s, p, prestart);
            }, "core-reader-" + s.gen);
            reader.setDaemon(true);
            reader.start();
        } catch (Exception e) {
            LogBus.add("隧道核心拉起失败 (gen=" + s.gen + "): " + e);
            if (downloaded != null && !s.fallbackTried && !s.intentionalStop) {
                s.fallbackTried = true;
                LogBus.add("回退内置隧道核心 (gen=" + s.gen + ")");
                startYamabiko(s, prestart, null);
                return;
            }
            onStackFailed(s, prestart, "隧道核心拉起失败");
        }
    }

    private void onStackReady(Stack s, boolean prestart) {
        s.ready = true;
        if (!s.noYamabiko && s.coreStableSinceUptime == 0) {
            s.coreStableSinceUptime = SystemClock.uptimeMillis();
        }
        s.readyLatch.countDown();
        if (prestart) return; // 切换线程接管 TUN 重建
        if (s != active || stopRequested) return;
        if (s.tunEnabled) {
            startTun(s);
        } else {
            LogBus.add("SOCKS 代理已就绪 127.0.0.1:" + s.userPort);
        }
        startForwarderIfNeeded(s);
    }

    private void onStackFailed(Stack s, boolean prestart, String why) {
        s.failed = true;
        s.readyLatch.countDown();
        if (prestart || s.intentionalStop) return;
        if (s != active) return;
        if (s.integrated) {
            scheduleIntegratedRestart(s);
            return;
        }
        // 活动栈启动失败: Xray 问题只重试 Xray, 隧道问题整栈退避。
        if (s.listening || s.noYamabiko) {
            scheduleXrayRestart(s);
        } else {
            scheduleCoreRestart(s);
        }
    }

    private void onYamabikoExit(Stack s, Process p, boolean prestart) {
        synchronized (this) {
            if (s.process != p) return;
            s.process = null;
            if (s.intentionalStop) return;
            if (s == next) {
                // 预启动栈核心死了: 标记失败, 切换线程保留旧栈。
                if (s.downloadedCore && !s.listening && !s.fallbackTried) {
                    s.fallbackTried = true;
                    LogBus.add("新栈下载版核心启动失败, 回退内置 (gen="
                            + s.gen + ")");
                    startYamabiko(s, true, null);
                    return;
                }
                s.failed = true;
                s.readyLatch.countDown();
                return;
            }
            if (s != active) return;
            s.transport = "";
            tunnelTransport = "";
            s.ready = false;
            s.listening = false;
            if (stopRequested || !desiredRunning()) {
                running = false;
                return;
            }
            if (s.downloadedCore && !s.listening && !s.fallbackTried) {
                s.fallbackTried = true;
                LogBus.add("下载/导入版隧道核心启动失败, 回退内置核心");
                startYamabiko(s, false, null);
                return;
            }
            if (switchInProgress) {
                // 切换预启动中: 先不拆 TUN, 切换成功自然替换,
                // 失败由切换线程补恢复旧栈。
                LogBus.add("旧栈隧道核心在切换预启动期间退出");
                return;
            }
            // 活动隧道核心异常退出: 拆 TUN 防黑洞, 整栈退避重启。
            if (s.tunEnabled) killTunProcessAsync();
            stopXray(s);
            stopForwarder();
            scheduleCoreRestart(s);
        }
    }

    // 集成核心保活: 失败/异常退出后退避, 杀 TUN 子进程清 gomobile
    // native 状态再按同一配置重建 (心跳判活与子进程死亡重建在
    // tun-monitor, 核心自身死亡由 TunService tunRunning 监视上报)。
    private synchronized void scheduleIntegratedRestart(Stack s) {
        // 手动停止/撤销后迟到的失败回调不能再排重启复活连接。
        if (stopRequested || !desiredRunning()) return;
        if (s.integratedRestartScheduled) return;
        if (!hasValidatedPhysicalNetwork()) {
            suspendForNoNetwork("集成核心异常");
            return;
        }
        if (s.coreStableSinceUptime > 0
                && SystemClock.uptimeMillis() - s.coreStableSinceUptime > 60000) {
            s.coreFailures = 0;
        }
        s.coreStableSinceUptime = 0;
        s.coreFailures++;
        if (s.coreFailures > MAX_AUTO_RESTARTS) {
            giveUpAutoRestart("集成核心");
            return;
        }
        long delay = backoffMs(s.coreFailures);
        LogBus.add("集成核心异常, " + (delay / 1000)
                + " 秒后自动重启 (第 " + s.coreFailures + " 次)");
        // 退避期间通知改重启中文案, 不留 stale 的运行中。
        updateNotificationText("TsuXray 自动重启中",
                "集成核心异常, " + (delay / 1000) + " 秒后自动重启");
        running = true;
        ensureWakeLock();
        s.integratedRestartScheduled = true;
        int epoch = stopEpoch;
        Thread t = new Thread(() -> {
            try {
                try { Thread.sleep(delay); } catch (Exception ignored) {}
                synchronized (CoreService.this) {
                    if (stopRequested || epoch != stopEpoch || s != active
                            || !desiredRunning() || switchInProgress) return;
                }
                if (!hasValidatedPhysicalNetwork()) {
                    // 退避期间网络消失: 本次失败不计数, 挂起
                    // 等恢复回调立即重建。
                    s.coreFailures = Math.max(0, s.coreFailures - 1);
                    suspendForNoNetwork("集成核心自动重启");
                    return;
                }
                killTunProcess();
                // 杀进程期间手动停止: 拉起 TUN 前再复查一次。
                synchronized (CoreService.this) {
                    if (stopRequested || epoch != stopEpoch || s != active
                            || !desiredRunning() || switchInProgress) return;
                }
                s.ready = false;
                s.listening = false;
                s.transport = "";
                tunnelTransport = "";
                s.coreStartUptime = SystemClock.uptimeMillis();
                startTun(s);
            } finally {
                s.integratedRestartScheduled = false;
            }
        }, "integrated-auto-restart");
        t.setDaemon(true);
        t.start();
    }

    private void scheduleCoreRestart(Stack s) {
        if (stopRequested || !desiredRunning()) return;
        if (s.integrated) {
            scheduleIntegratedRestart(s);
            return;
        }
        if (!hasValidatedPhysicalNetwork()) {
            suspendForNoNetwork("隧道核心异常");
            return;
        }
        if (s.coreStableSinceUptime > 0
                && SystemClock.uptimeMillis() - s.coreStableSinceUptime > 60000) {
            s.coreFailures = 0;
        }
        s.coreStableSinceUptime = 0;
        s.coreStartUptime = 0;
        s.coreFailures++;
        if (s.coreFailures > MAX_AUTO_RESTARTS) {
            giveUpAutoRestart("隧道核心");
            return;
        }
        long delay = backoffMs(s.coreFailures);
        LogBus.add("隧道核心异常退出, " + (delay / 1000)
                + " 秒后自动重启 (第 " + s.coreFailures + " 次)");
        running = true;
        ensureWakeLock();
        int epoch = stopEpoch;
        Thread t = new Thread(() -> {
            try { Thread.sleep(delay); } catch (Exception ignored) {}
            synchronized (CoreService.this) {
                if (stopRequested || epoch != stopEpoch || s != active
                        || !desiredRunning() || switchInProgress) return;
            }
            if (stopRequested || epoch != stopEpoch || s != active
                    || !desiredRunning() || switchInProgress) return;
            if (!hasValidatedPhysicalNetwork()) {
                s.coreFailures = Math.max(0, s.coreFailures - 1);
                suspendForNoNetwork("隧道核心自动重启");
                return;
            }
            s.fallbackTried = false;
            startStack(s, false);
        }, "core-auto-restart");
        t.setDaemon(true);
        t.start();
    }

    private void scheduleXrayRestart(Stack s) {
        if (stopRequested || !desiredRunning()) return;
        if (s.integrated) return; // 集成模式无 Xray, 保活走集成重启
        if (s.xrayStableSinceUptime > 0
                && SystemClock.uptimeMillis() - s.xrayStableSinceUptime > 60000) {
            s.xrayFailures = 0;
        }
        s.xrayStableSinceUptime = 0;
        s.xrayFailures++;
        if (s.xrayFailures > MAX_AUTO_RESTARTS) {
            giveUpAutoRestart("Xray 核心");
            return;
        }
        long delay = backoffMs(s.xrayFailures);
        LogBus.add("Xray 异常退出, " + (delay / 1000)
                + " 秒后自动重启 (第 " + s.xrayFailures + " 次)");
        running = true;
        ensureWakeLock();
        if (s.tunEnabled) killTunProcessAsync(); // 拆 TUN 避免黑洞
        int epoch = stopEpoch;
        Thread t = new Thread(() -> {
            try { Thread.sleep(delay); } catch (Exception ignored) {}
            synchronized (CoreService.this) {
                if (stopRequested || epoch != stopEpoch || s != active
                        || !desiredRunning() || switchInProgress) return;
            }
            int port = startXray(s);
            if (port <= 0) {
                if (s == active && !stopRequested) scheduleXrayRestart(s);
                return;
            }
            if (stopRequested || epoch != stopEpoch || s != active
                    || !desiredRunning() || switchInProgress) return;
            s.ready = true;
            if (s.tunEnabled) startTun(s);
            startForwarderIfNeeded(s);
        }, "xray-auto-restart");
        t.setDaemon(true);
        t.start();
    }

    private void giveUpAutoRestart(String what) {
        LogBus.add(what + "连续失败 " + MAX_AUTO_RESTARTS
                + " 次, 停止自动重启, 请检查节点/配置后手动启动");
        setDesiredRunning(false);
        stopRequested = true;
        stopEpoch++;
        stopAllAsync(true);
    }

    private static String readConfiguredTransport(File cfg) {
        try {
            String text = new String(java.nio.file.Files.readAllBytes(
                    cfg.toPath()), StandardCharsets.UTF_8);
            // 核心口径解码 (大小写/转义/裸值都认), 只认顶层键。
            String v = ViaGuard.topValue(text, "transport");
            if (v != null && !v.trim().isEmpty())
                return ViaGuard.normalizeTransport(v);
        } catch (Exception ignored) {}
        return "udp";
    }

    // ---------- Xray ----------

    private int startXray(Stack s) {
        ensureWakeLock();
        ensureXrayPortsFree(s);
        try {
            ensureGeodata();
        } catch (Exception e) {
            LogBus.add("geodata 释放失败: " + e);
        }
        File cfg = new File(getFilesDir(), s.xrayFile);
        String sel = getSharedPreferences("cfg", MODE_PRIVATE)
                .getString("xraySelected", "builtin");
        File downloaded = new File(getFilesDir(), "cores/xray-" + sel);
        if (!"builtin".equals(sel) && downloaded.exists()
                && downloaded.length() > 1024 * 1024) {
            LogBus.add("启动规则核心 Xray " + sel + " (gen=" + s.gen
                    + ", 下载/导入版, linker64), 入站端口 " + s.xrayPort
                    + ", IPv6 改写端口 " + s.v6Port);
            int port = tryStartXray(s, new String[]{"/system/bin/linker64",
                    downloaded.getAbsolutePath(), "run", "-c",
                    cfg.getAbsolutePath()});
            if (port > 0) return port;
            LogBus.add("下载/导入版 Xray 启动失败, 回退内置核心");
            stopXray(s);
        }
        try {
            String bin = getApplicationInfo().nativeLibraryDir + "/libxray.so";
            LogBus.add("启动规则核心 Xray (gen=" + s.gen
                    + ", 内置), 入站端口 " + s.xrayPort
                    + ", IPv6 改写端口 " + s.v6Port);
            int port = tryStartXray(s,
                    new String[]{bin, "run", "-c", cfg.getAbsolutePath()});
            if (port > 0) return port;
            LogBus.add("Xray 启动超时 (gen=" + s.gen + ")");
            return -1;
        } catch (Exception e) {
            LogBus.add("Xray 启动失败 (gen=" + s.gen + "): " + e);
            return -1;
        }
    }

    private int tryStartXray(Stack s, String[] cmd) {
        Process started = null;
        try {
            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.redirectErrorStream(true);
            pb.directory(getFilesDir());
            pb.environment().put("XRAY_LOCATION_ASSET",
                    getFilesDir().getAbsolutePath());
            Process xp = pb.start();
            started = xp;
            s.xrayProcess = xp;
            s.xrayReady = false;
            Thread xr = new Thread(() -> {
                try (BufferedReader br = new BufferedReader(
                        new InputStreamReader(xp.getInputStream(),
                                StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = br.readLine()) != null) {
                        LogBus.add("[xray] " + line);
                    }
                } catch (Exception ignored) {}
                LogBus.add("Xray 规则核心已退出 (gen=" + s.gen + ")");
                synchronized (CoreService.this) {
                    if (s.xrayProcess != xp) return;
                    boolean wasReady = s.xrayReady;
                    s.xrayProcess = null;
                    s.xrayReady = false;
                    if (s.intentionalStop || !wasReady) return;
                    if (s == next) {
                        s.failed = true;
                        s.readyLatch.countDown();
                        return;
                    }
                    if (s == active && running && !stopRequested
                            && desiredRunning() && !switchInProgress) {
                        s.ready = false;
                        scheduleXrayRestart(s);
                    }
                }
            }, "xray-reader-" + s.gen);
            xr.setDaemon(true);
            xr.start();
            for (int i = 0; i < 50; i++) {
                if (s.intentionalStop) {
                    stopXray(s, xp); // 只停自己拉的进程, 不误杀新栈
                    return -1;
                }
                if (!xp.isAlive()) {
                    LogBus.add("Xray 进程提前退出 (gen=" + s.gen + ")");
                    return -1;
                }
                try (Socket sock = new Socket()) {
                    sock.connect(new InetSocketAddress("127.0.0.1",
                            s.xrayPort), 200);
                    s.xrayReady = true;
                    s.xrayStableSinceUptime = SystemClock.uptimeMillis();
                    LogBus.add("Xray 规则核心就绪 (gen=" + s.gen + ")");
                    return s.xrayPort;
                } catch (Exception e) {
                    Thread.sleep(100);
                }
            }
            // 启动超时: 进程还活着占着入站端口, 不杀就是孤儿
            // (下次启动撞端口/旧配置继续服务)。destroy 并确认。
            LogBus.add("Xray 启动超时, 杀掉未就绪进程 (gen=" + s.gen + ")");
            stopXray(s, xp);
            return -1;
        } catch (Exception e) {
            // 拉起后异常 (读线程/等待中断等) 不留孤儿占端口 (3855)。
            if (started != null) stopXray(s, started);
            LogBus.add("Xray 拉起失败 (gen=" + s.gen + "): " + e);
            return -1;
        }
    }

    private void stopXray(Stack s) {
        stopXray(s, s.xrayProcess);
    }

    // 只停捕获的进程 (3855): s.xrayProcess 可能已被新一轮
    // tryStart 换成新进程, 旧路径的 stop 不许误杀它; 清字段
    // 也只清自己那个。
    private void stopXray(Stack s, Process xp) {
        if (s.xrayProcess == xp) s.xrayReady = false;
        if (xp != null) {
            if (s.xrayProcess == xp) s.xrayProcess = null;
            xp.destroy();
            try {
                if (!xp.waitFor(2, TimeUnit.SECONDS)) {
                    xp.destroyForcibly();
                    xp.waitFor(2, TimeUnit.SECONDS);
                }
            } catch (Exception ignored) {}
            LogBus.add(xp.isAlive()
                    ? "警告: Xray 进程仍未退出 (gen=" + s.gen + ")"
                    : "Xray 已退出确认 (gen=" + s.gen + ")");
        }
    }

    // 杀一整套栈的核心进程 (主动杀, 不误触发保活重启)。
    private void killStack(Stack s, String why) {
        s.intentionalStop = true;
        s.readyLatch.countDown();
        s.ready = false;
        stopXray(s);
        Process p = s.process;
        if (p != null) {
            s.process = null;
            p.destroy();
            try {
                if (!p.waitFor(3, TimeUnit.SECONDS)) {
                    p.destroyForcibly();
                    p.waitFor(2, TimeUnit.SECONDS);
                }
            } catch (Exception ignored) {}
            LogBus.add(p.isAlive()
                    ? "警告: 隧道核心仍未退出 (gen=" + s.gen + ")"
                    : why + "隧道核心已退出确认 (gen=" + s.gen + ")");
        }
    }

    // ---------- 用户 SOCKS 端口转发器 ----------
    // 切换后 yamabiko 在备用端口, 用户配置端口由一个小 Xray 转发器
    // 占住转到备用端口, 外部 SOCKS/测速/下载端口不变。
    // 初始栈 yamabiko 直接占用户端口时不需要转发器。

    private void startForwarderIfNeeded(Stack s) {
        if (s.integrated) return; // 无 SOCKS 监听, 无转发目标
        int target = s.noYamabiko
                ? (s.tunEnabled ? 0 : s.xrayPort)
                : s.coreSocksPort;
        if (target <= 0 || target == s.userPort) return;
        if (forwarder != null && forwarder.isAlive()
                && forwarderTarget == target) return;
        stopForwarder();
        // 等用户端口释放 (旧 yamabiko/旧转发器刚杀)。
        long deadline = System.currentTimeMillis() + 3000;
        boolean free = false;
        while (System.currentTimeMillis() < deadline) {
            try (java.net.ServerSocket ss = new java.net.ServerSocket()) {
                ss.setReuseAddress(true);
                ss.bind(new InetSocketAddress("127.0.0.1", s.userPort));
                free = true;
                break;
            } catch (Exception e) {
                try { Thread.sleep(100); } catch (Exception ignored) {}
            }
        }
        if (!free) {
            LogBus.add("警告: 用户 SOCKS 端口 " + s.userPort
                    + " 未释放, 转发器未启动 (TUN 流量不受影响)");
            return;
        }
        try {
            String cfg = "{\"log\":{\"loglevel\":\"warning\"},"
                    + "\"inbounds\":[{\"tag\":\"fwd-in\",\"listen\":\"127.0.0.1\","
                    + "\"port\":" + s.userPort + ",\"protocol\":\"socks\","
                    + "\"settings\":{\"auth\":\"noauth\",\"udp\":true}}],"
                    + "\"outbounds\":[{\"tag\":\"fwd-out\",\"protocol\":\"socks\","
                    + "\"settings\":{\"address\":\"127.0.0.1\","
                    + "\"port\":" + target + "}}]}";
            File f = new File(getFilesDir(), "forwarder.json");
            try (FileOutputStream out = new FileOutputStream(f)) {
                out.write(cfg.getBytes(StandardCharsets.UTF_8));
            }
            String bin = getApplicationInfo().nativeLibraryDir + "/libxray.so";
            ProcessBuilder pb = new ProcessBuilder(bin, "run", "-c",
                    f.getAbsolutePath());
            pb.redirectErrorStream(true);
            pb.directory(getFilesDir());
            Process fp = pb.start();
            forwarder = fp;
            forwarderTarget = target;
            Thread r = new Thread(() -> {
                try (BufferedReader br = new BufferedReader(
                        new InputStreamReader(fp.getInputStream(),
                                StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = br.readLine()) != null) {
                        LogBus.add("[fwd] " + line);
                    }
                } catch (Exception ignored) {}
                if (forwarder == fp) {
                    forwarder = null;
                    forwarderTarget = 0;
                    LogBus.add("SOCKS 转发器已退出 (用户端口 " + s.userPort
                            + " -> " + target + ")");
                }
            }, "forwarder-reader");
            r.setDaemon(true);
            r.start();
            LogBus.add("SOCKS 转发器已启动: 127.0.0.1:" + s.userPort
                    + " -> 127.0.0.1:" + target);
        } catch (Exception e) {
            LogBus.add("SOCKS 转发器启动失败: " + e
                    + " (TUN 流量不受影响)");
        }
    }

    private void stopForwarder() {
        Process fp = forwarder;
        forwarder = null;
        forwarderTarget = 0;
        if (fp != null) {
            fp.destroy();
            try {
                if (!fp.waitFor(2, TimeUnit.SECONDS)) {
                    fp.destroyForcibly();
                    fp.waitFor(1, TimeUnit.SECONDS);
                }
            } catch (Exception ignored) {}
        }
    }

    // ---------- TUN 子进程 ----------

    // 集成配置 android.smart-domains 指向此文件 (智能 DNS 开时):
    // 同步确保 GeositeCn 已从 geosite.dat 生成 (开机自启不经
    // MainActivity 也能起; 已新鲜时只 stat)。生成失败仍无文件时
    // 建空文件兜底, 核心至少能起 (智能 DNS 无表, 看日志)。
    private void ensureSmartDomainsFile() {
        if (!getSharedPreferences("cfg", MODE_PRIVATE)
                .getBoolean("smartDns", false)) {
            return;
        }
        try {
            File f = GeositeCn.ensure(this);
            if (!f.exists()) {
                try (FileOutputStream out = new FileOutputStream(f)) {
                    // 空文件兜底
                }
                LogBus.add("警告: smart-domains.txt 生成失败, 用空文件兜底");
            }
        } catch (Exception e) {
            LogBus.add("smart-domains.txt 确保失败: " + e);
        }
    }

    // Xray 内部端口启动前复查 (同 control 口径): MainActivity 选
    // 端口到 Xray 绑定之间有竞态, 开机/进程恢复的落盘端口也可能
    // 已被分身另一实例占用。内部口 (TUN 时的 Xray 入站、IPv6 改写
    // 口、切换备用入站) 被占/无效就随机重选空闲回环端口, 同步改
    // xray 配置文件对应 port 并 (活动栈) 落盘 runtime*。Xray 入站
    // 即用户 SOCKS 口时 (普通 TUN 关初次启动) 是对外口, 不挪。
    // 旧版落盘无 runtimeV6Port 时先从配置文件解析现行 v6 口。
    private void ensureXrayPortsFree(Stack s) {
        if (s.integrated) return;
        if (s.xrayProcess != null && s.xrayProcess.isAlive()) return;
        File f = new File(getFilesDir(), s.xrayFile);
        String text = null;
        try {
            if (f.isFile()) {
                text = new String(java.nio.file.Files.readAllBytes(
                        f.toPath()), StandardCharsets.UTF_8);
            }
        } catch (Exception ignored) {}
        boolean hasV6 = text != null && text.contains("\"v6-in\"");
        if (s.v6Port <= 0 && hasV6) {
            s.v6Port = parseCfgPort(text, "v6-in");
        }
        boolean xrayInternal = s.tunEnabled || s.xrayPort != s.userPort;
        boolean xrayBad = xrayInternal && (s.xrayPort <= 0
                || !ControlPort.isFree(s.xrayPort));
        boolean v6Bad = hasV6 && (s.v6Port <= 0
                || s.v6Port == s.userPort || s.v6Port == s.xrayPort
                || !ControlPort.isFree(s.v6Port));
        if (!xrayBad && !v6Bad) return;
        java.util.Set<Integer> used = new java.util.HashSet<>();
        used.add(s.userPort);
        used.add(s.coreSocksPort);
        used.add(s.controlPort);
        if (!xrayBad) used.add(s.xrayPort);
        if (!v6Bad) used.add(s.v6Port);
        for (Stack o : new Stack[]{active, next}) {
            if (o != null && o != s) {
                used.add(o.coreSocksPort);
                used.add(o.xrayPort);
                used.add(o.v6Port);
                used.add(o.controlPort);
            }
        }
        if (forwarderTarget > 0) used.add(forwarderTarget);
        int newXray = xrayBad ? ControlPort.pickFree(used) : s.xrayPort;
        used.add(newXray);
        int newV6 = v6Bad ? ControlPort.pickFree(used) : s.v6Port;
        // 先改配置文件, 改成功才提交新端口, 防栈内端口与配置不一致
        // (hev/健康检查按栈内端口走, Xray 按配置文件绑)。
        if (text != null) {
            String out = text;
            if (xrayBad) {
                out = out.replaceAll(
                        "(\"tag\":\"socks-in\",\"listen\":\"127\\.0\\.0\\.1\",\"port\":)\\d+",
                        "$1" + newXray);
            }
            if (v6Bad) {
                out = out.replaceAll(
                        "(\"tag\":\"v6-in\",\"listen\":\"127\\.0\\.0\\.1\",\"port\":)\\d+",
                        "$1" + newV6);
                out = out.replaceAll(
                        "(\"tag\":\"v6loop\",\"protocol\":\"socks\",\"settings\":\\{\"address\":\"127\\.0\\.0\\.1\",\"port\":)\\d+",
                        "$1" + newV6);
            }
            boolean ok = (!xrayBad || parseCfgPort(out, "socks-in") == newXray)
                    && (!v6Bad || (parseCfgPort(out, "v6-in") == newV6
                            && parseCfgPort(out, "v6loop") == newV6));
            if (!ok) {
                LogBus.add("警告: Xray 内部端口重选后改配置未命中, 保留原端口 xray="
                        + s.xrayPort + " v6=" + s.v6Port);
                return;
            }
            try (FileOutputStream o = new FileOutputStream(f)) {
                o.write(out.getBytes(StandardCharsets.UTF_8));
            } catch (Exception e) {
                LogBus.add("改 Xray 端口配置失败: " + e + ", 保留原端口");
                return;
            }
        } else if (xrayBad || v6Bad) {
            // 无配置文件 Xray 本就起不来, 不提交无配置对应的新端口。
            return;
        }
        if (xrayBad) {
            LogBus.add("Xray 入站端口 " + s.xrayPort
                    + " 被占用/无效, 已重选空闲端口 " + newXray
                    + " (分身多实例防撞)");
            s.xrayPort = newXray;
        }
        if (v6Bad) {
            LogBus.add("IPv6 改写端口 " + s.v6Port
                    + " 被占用/无效, 已重选空闲端口 " + newV6
                    + " (分身多实例防撞)");
            s.v6Port = newV6;
        }
        if (s == active && !stopRequested) {
            getSharedPreferences("cfg", MODE_PRIVATE).edit()
                    .putInt("runtimeXrayPort", s.xrayPort)
                    .putInt("runtimeV6Port", s.v6Port).apply();
        }
    }

    private static int parseCfgPort(String text, String tag) {
        try {
            java.util.regex.Matcher m = java.util.regex.Pattern.compile(
                    "\"tag\":\"" + tag + "\"[^}]*?\"port\":(\\d+)")
                    .matcher(text);
            if (m.find()) return Integer.parseInt(m.group(1));
        } catch (Exception ignored) {}
        return -1;
    }

    // control 端口启动前复查: MainActivity 选端口到核心绑定之间
    // 有竞态, 开机恢复的持久化端口也可能已被分身另一实例占用。
    // 被占就随机重选空闲回环端口, 改配置文件 control 行并落盘
    // runtimeControlPort (主页轮询/update-socks 全按它走)。
    // token 不变。只在集成栈拉起前调用 (旧 TUN 已停/未起)。
    private void ensureControlPortFree(Stack s) {
        if (!s.integrated) return;
        if (s.controlPort > 0 && ControlPort.isFree(s.controlPort)) return;
        java.util.Set<Integer> used = new java.util.HashSet<>();
        used.add(s.userPort);
        used.add(s.coreSocksPort);
        used.add(s.xrayPort);
        used.add(s.v6Port);
        if (active != null && active != s) used.add(active.controlPort);
        int old = s.controlPort;
        s.controlPort = ControlPort.pickFree(used);
        try {
            File f = new File(getFilesDir(), s.configFile);
            if (f.isFile()) {
                String text = new String(java.nio.file.Files.readAllBytes(
                        f.toPath()), StandardCharsets.UTF_8);
                String out = text.replaceAll(
                        "(?m)^control = \"127\\.0\\.0\\.1:\\d+\"$",
                        "control = \"127.0.0.1:" + s.controlPort + "\"");
                if (!out.equals(text)) {
                    try (FileOutputStream o = new FileOutputStream(f)) {
                        o.write(out.getBytes(StandardCharsets.UTF_8));
                    }
                }
            }
        } catch (Exception e) {
            LogBus.add("改 control 端口配置失败: " + e);
        }
        getSharedPreferences("cfg", MODE_PRIVATE).edit()
                .putInt("runtimeControlPort", s.controlPort).apply();
        LogBus.add("control 端口 " + old + " 被占用/无效, 已重选空闲端口 "
                + s.controlPort + " (分身多实例防撞)");
    }

    private void startTun(Stack s) {
        // 所有拉 TUN 路径 (切换/退避/monitor/mismatch/回退) 的
        // 中央守卫: 手动停止/撤销后一律不拉起, 置 failed 让
        // startTunAndWait 立即返回而不是等满超时。
        if (stopRequested) {
            LogBus.add("已手动停止, 不拉起 TUN (gen=" + s.gen + ")");
            setTunState("failed");
            return;
        }
        // 每次拉 TUN 前续 WakeLock 启动窗口 (退避/monitor/
        // mismatch 路径此前不续, 熄屏时可能被冻住起不来)。
        ensureWakeLock();
        long token = System.nanoTime();
        tunToken = token;
        tunFailedGojniMismatch = false;
        tunFailedGojniRunFailed = false;
        tunStartTimedOut = false;
        setTunState("starting");
        tunLastHeartbeat = System.currentTimeMillis();
        tunIntentionalKill = false;
        if (s.integrated) {
            ensureSmartDomainsFile();
            s.coreStartUptime = SystemClock.uptimeMillis();
            s.coreStableSinceUptime = 0;
        }
        Intent ti = new Intent(this, TunService.class);
        ti.setAction(TunService.ACTION_START);
        ti.putExtra("mode", s.integrated ? "integrated" : "hev");
        ti.putExtra("configFile", s.configFile);
        ti.putExtra("port", s.xrayPort);
        ti.putExtra("bypass", s.bypass);
        ti.putExtra("appMode", s.appMode);
        ti.putExtra("tunAddr", s.tunAddr);
        ti.putExtra("ipv6Tunnel", s.ipv6Tunnel);
        ti.putExtra("ipv6Effective", s.ipv6Effective);
        LogBus.add("CoreService 拉 TUN: appMode=" + s.appMode
                + ", 名单 " + (s.bypass == null || s.bypass.isEmpty()
                        ? 0 : s.bypass.split(",").length) + " 个");
        ti.putExtra("residentWakeLock", residentWakeLockEnabled());
        ti.putExtra("token", token);
        ti.putExtra("heartbeatMs", heartbeatMs());
        // TUN 集成核心选中值/hash 经 intent 传 :tun 子进程:
        // SharedPreferences 跨进程缓存不可靠, 子进程读 prefs 可能拿到旧值。
        if (s.integrated) LogBus.add("隧道核心使用内置核心 (只用内置，忽略已下载核心文件)");
        ti.putExtra("gojniSelected", "builtin");
        ti.putExtra("gojniHash", "");
        try {
            startService(ti);
        } catch (Exception e) {
            LogBus.add("TUN 子进程拉起失败: " + e);
            setTunState("failed");
        }
    }

    // 容错复核: 判定失败先复核新栈实际状态再决定回滚。started
    // 广播迟到/丢失时 tunState 还停在 starting, 但核心 control
    // 已可达 + 心跳新鲜 = 实际起来了, 按成功处理不回滚不误报。
    // failed 是明确失败信号, 不复核翻案。
    private boolean recheckTunUp(Stack ns, String where) {
        if ("started".equals(tunState)) {
            LogBus.add("复核(" + where + "): TUN 实际已 started, 按成功处理");
            return true;
        }
        if ("failed".equals(tunState) || stopRequested) return false;
        long deadline = System.currentTimeMillis() + 5000;
        boolean controlUp = false;
        while (System.currentTimeMillis() < deadline) {
            if ("started".equals(tunState)) {
                LogBus.add("复核(" + where + "): 等到 TUN started, 按成功处理");
                return true;
            }
            if ("failed".equals(tunState) || stopRequested) return false;
            if (ns.integrated && ns.controlPort > 0 && !controlUp) {
                try (Socket sock = new Socket()) {
                    sock.connect(new InetSocketAddress(
                            "127.0.0.1", ns.controlPort), 800);
                    controlUp = true;
                } catch (Exception ignored) {}
            }
            try { Thread.sleep(100); } catch (Exception ignored) {}
        }
        boolean heartbeatFresh = System.currentTimeMillis()
                - tunLastHeartbeat < 15000;
        if (controlUp && heartbeatFresh
                && !"failed".equals(tunState)) {
            LogBus.add("复核(" + where + "): control 可达且心跳新鲜, "
                    + "started 广播未到但核心实际已起, 按成功处理");
            setTunState("started");
            tunStartUptime = SystemClock.uptimeMillis();
            onTunStarted();
            return true;
        }
        LogBus.add("复核(" + where + "): 新栈确实未起 (tunState="
                + tunState + ", control=" + (controlUp ? "可达" : "不可达")
                + "), 按失败处理");
        return false;
    }

    private boolean startTunAndWait(Stack s, long timeoutMs) {
        startTun(s);
        long deadline = System.currentTimeMillis() + timeoutMs;
        while (System.currentTimeMillis() < deadline) {
            if ("started".equals(tunState)) return true;
            if ("failed".equals(tunState)) return false;
            // 手动停止/撤销期间不等满超时, 立即交回切换线程收尾。
            if (stopRequested) return false;
            try { Thread.sleep(20); } catch (Exception ignored) {}
        }
        tunStartTimedOut = true;
        LogBus.add("警告: 等 TUN 重建确认超时 " + timeoutMs + "ms");
        return "started".equals(tunState);
    }

    private int readTunPidFile() {
        try {
            File f = new File(getFilesDir(), "tun.pid");
            String text = new String(java.nio.file.Files.readAllBytes(
                    f.toPath()), StandardCharsets.UTF_8).trim();
            return Integer.parseInt(text);
        } catch (Exception e) {
            return 0;
        }
    }

    // ActivityManager 只返回同 uid 进程, :tun 子进程同 uid 可见;
    // /proc 在 SELinux/hidepid 下看不到子进程, 不能拿来判活/校验。
    private String processNameOf(int pid) {
        try {
            ActivityManager am = (ActivityManager)
                    getSystemService(Context.ACTIVITY_SERVICE);
            if (am == null) return null;
            java.util.List<ActivityManager.RunningAppProcessInfo> list =
                    am.getRunningAppProcesses();
            if (list == null) return null;
            for (ActivityManager.RunningAppProcessInfo p : list) {
                if (p.pid == pid) return p.processName;
            }
        } catch (Exception ignored) {}
        return null;
    }

    private boolean pidAlive(int pid) {
        if (pid <= 0) return false;
        if (processNameOf(pid) != null) return true;
        // 进程列表偶发拿不到时, 新鲜心跳也证明活着。
        return pid == tunPid
                && System.currentTimeMillis() - tunLastHeartbeat < heartbeatFreshMs();
    }

    private boolean pidIsTun(int pid) {
        String name = processNameOf(pid);
        if (name != null) return name.endsWith(":tun");
        // pid 来自子进程广播且心跳新鲜, 就是 TUN 子进程本人。
        if (pid > 0 && pid == tunPid
                && System.currentTimeMillis() - tunLastHeartbeat < heartbeatFreshMs()) {
            return true;
        }
        try {
            String cmd = new String(java.nio.file.Files.readAllBytes(
                    new File("/proc/" + pid + "/cmdline").toPath()),
                    StandardCharsets.UTF_8);
            return cmd.contains(":tun");
        } catch (Exception e) {
            return false;
        }
    }

    // 旧 TUN 拆除顺序 (3904/3905, 对齐 v2rayNG 切节点):
    // 先发停止意图让 :tun 优雅停核心->关旧 fd->stopSelf,
    // 等进程退出; 超时才杀进程兜底; 再等本 uid 旧 VPN
    // 网络被 netd 拆除, 才返回建新 TUN (establish)。
    // 旧快照含分身 VPN: 分身那层永远不消失, 每次等满
    // 1 秒就带病建新 TUN, 切节点必连接中。只等本 uid。
    static boolean isOwnVpnOwner(int ownerUid, int myUid, int sdk) {
        if (sdk < 29 || ownerUid <= 0) return true;
        return ownerUid == myUid;
    }

    // 旧 VPN 拆除判定: ownerUid 真机恒 -1 (读不到归属),
    // 快照含分身那层且永不消失, 等快照全空必等满 5 秒
    // (2027-01-02 双开切换/断开实测)。本层拆除后快照
    // 至少少一层; 单开时少到空。只认变少, 不等全空。
    static boolean vpnDismantled(int before, int now) {
        return before > 0 && now < before;
    }

    private java.util.Set<Network> vpnNetworks() {
        java.util.Set<Network> out = new java.util.HashSet<>();
        try {
            ConnectivityManager cm = (ConnectivityManager)
                    getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return out;
            for (Network n : cm.getAllNetworks()) {
                NetworkCapabilities caps = cm.getNetworkCapabilities(n);
                if (caps == null || !caps.hasTransport(
                        NetworkCapabilities.TRANSPORT_VPN))
                    continue;
                int owner = Build.VERSION.SDK_INT >= 29
                        ? caps.getOwnerUid() : -1;
                if (isOwnVpnOwner(owner, android.os.Process.myUid(),
                        Build.VERSION.SDK_INT))
                    out.add(n);
            }
        } catch (Exception ignored) {}
        return out;
    }

    private boolean waitTunProcessExit(int pid, long timeoutMs) {
        long deadline = System.currentTimeMillis() + timeoutMs;
        while (processNameOf(pid) != null
                && System.currentTimeMillis() < deadline) {
            try { Thread.sleep(50); } catch (Exception ignored) {}
        }
        return processNameOf(pid) == null;
    }

    private synchronized void killTunProcess() {
        tunIntentionalKill = true;
        java.util.Set<Network> vpnBefore = vpnNetworks();
        int pid = tunPid > 0 ? tunPid : readTunPidFile();
        long t0 = System.currentTimeMillis();
        boolean tunWasAlive = pid > 0 && pidAlive(pid) && pidIsTun(pid);
        if (tunWasAlive) {
            // 优雅停在先: stopTun 先停核心再关 fd, 顺序对了
            // netd 才干净拆除。等 stopped 确认 (核心停+fd 关,
            // 真机约 0.4 秒), 不等进程退出: stopSelf 后
            // :tun 进程被系统缓存不退出, 等退出每次切节点
            // 必吃满 3 秒 (2027-01-02 实测 3-8.5 秒, 切无
            // 开关节点也卡连接中)。确认后立即杀进程清
            // native; 3 秒无确认才按旧路杀进程兜底。
            LogBus.add("停旧 TUN: 发停止意图等核心停+fd 关闭 (pid="
                    + pid + ")");
            sendTunStop();
            long stopDeadline = System.currentTimeMillis() + 3000;
            while (!"stopped".equals(tunState)
                    && System.currentTimeMillis() < stopDeadline) {
                try { Thread.sleep(25); } catch (Exception ignored) {}
            }
            if (!"stopped".equals(tunState)) {
                LogBus.add("警告: TUN 子进程 " + pid
                        + " 优雅停 3 秒未确认停止, 杀进程兜底");
            }
            android.os.Process.killProcess(pid);
            if (!waitTunProcessExit(pid, 2000)) {
                LogBus.add("警告: TUN 子进程 " + pid
                        + " 杀后 2 秒仍在, 继续等 VPN 拆除");
            }
            if (processNameOf(pid) == null) {
                LogBus.add("旧 TUN 子进程已退出确认 (pid=" + pid
                        + ", 耗时 "
                        + (System.currentTimeMillis() - t0) + "ms)");
            }
        } else {
            sendTunStop();
        }
        // 等本层旧 VPN 网络拆除再返回建新 TUN: fd 关闭后
        // netd 侧 uid 路由规则未拆完就 establish 会 EPERM
        // 拒写/旧路由截流。ownerUid 真机恒 -1, 快照含分身
        // 层: 等快照变少一层即本层已拆 (vpnDismantled),
        // 不等全空。子进程本就没活着时本层早已不在, 不等。
        // 轮询最多 5 秒, 超时警告继续 (不无限挂死)。
        if (tunWasAlive && !vpnBefore.isEmpty()) {
            long w0 = System.currentTimeMillis();
            long deadline = w0 + 5000;
            int leftSize = vpnBefore.size();
            while (System.currentTimeMillis() < deadline) {
                java.util.Set<Network> now = vpnNetworks();
                now.retainAll(vpnBefore);
                leftSize = now.size();
                if (vpnDismantled(vpnBefore.size(), leftSize)) break;
                try { Thread.sleep(50); } catch (Exception ignored) {}
            }
            LogBus.add(vpnDismantled(vpnBefore.size(), leftSize)
                    ? "旧 VPN 网络已拆除 (等了 "
                            + (System.currentTimeMillis() - w0) + "ms)"
                    : "警告: 旧 VPN 网络 5 秒未拆除, 继续建新 TUN");
        }
        tunPid = 0;
        setTunState("stopped");
    }

    private void killTunProcessAsync() {
        Thread t = new Thread(this::killTunProcess, "tun-kill");
        t.setDaemon(true);
        t.start();
    }

    private void sendTunStop() {
        try {
            Intent ti = new Intent(this, TunService.class);
            ti.setAction(TunService.ACTION_STOP);
            startService(ti);
        } catch (Exception ignored) {}
    }

    // ---------- 全部停止 / geodata ----------

    private void stopAll() {
        tunnelTransport = "";
        Stack n = next;
        next = null;
        if (n != null) killStack(n, "新栈");
        killTunProcess();
        Stack a = active;
        active = null;
        if (a != null) killStack(a, "活动栈");
        stopForwarder();
        running = false;
        switchInProgress = false;
        releaseWakeLock();
    }

    // 后台停全部: stopAll 内等子进程退出+VPN 拆除数秒,
    // 调用方多在主线程 (断开点击/广播回调), 同步跑必 ANR。
    // stopping 期间主页忽略开关点击, 新启动 intent 排队
    // 停完再发。重复调用只跑一轮。
    private void stopAllAsync(boolean stopSelfAfter) {
        synchronized (this) {
            if (stopping) return;
            stopping = true;
        }
        Thread t = new Thread(() -> {
            try {
                stopAll();
                if (stopSelfAfter) {
                    stopForeground(STOP_FOREGROUND_REMOVE);
                    stopSelf();
                }
            } finally {
                Intent queued;
                synchronized (this) {
                    stopping = false;
                    queued = pendingStartAfterStop;
                    pendingStartAfterStop = null;
                }
                if (queued != null && !stopRequested) {
                    try { startService(queued); }
                    catch (Exception ignored) {}
                }
            }
        }, "core-stop");
        t.setDaemon(true);
        t.start();
    }

    // geodata 共约 10MB, 不要每次启动/重启 Xray 都重写。
    private void ensureGeodata() throws Exception {
        SharedPreferences prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        int versionCode = -1;
        try {
            versionCode = getPackageManager()
                    .getPackageInfo(getPackageName(), 0).versionCode;
        } catch (Exception ignored) {}
        boolean versionChanged = versionCode != -1
                && prefs.getInt("geodataVersionCode", -1) != versionCode;
        boolean manualUpdated = prefs.getLong("geodataUpdatedAt", 0) > 0;
        String[] names = {"geosite.dat", "geoip.dat"};
        long[] sizes = new long[names.length];
        for (int i = 0; i < names.length; i++) {
            File out = new File(getFilesDir(), names[i]);
            long assetLen = -1;
            try (android.content.res.AssetFileDescriptor fd =
                         getAssets().openFd(names[i])) {
                assetLen = fd.getLength();
            } catch (Exception ignored) {
                assetLen = prefs.getLong("geodataSize_" + names[i], -1);
            }
            boolean need = !out.exists()
                    || (!manualUpdated && (versionChanged
                            || assetLen < 0 || out.length() != assetLen));
            if (need) extractAsset(names[i]);
            sizes[i] = out.length();
        }
        SharedPreferences.Editor e = prefs.edit();
        if (versionCode != -1) e.putInt("geodataVersionCode", versionCode);
        for (int i = 0; i < names.length; i++) {
            e.putLong("geodataSize_" + names[i], sizes[i]);
        }
        e.apply();
    }

    private void extractAsset(String name) throws Exception {
        File out = new File(getFilesDir(), name);
        try (InputStream in = getAssets().open(name);
             FileOutputStream fos = new FileOutputStream(out)) {
            byte[] buf = new byte[65536];
            int n;
            while ((n = in.read(buf)) > 0) fos.write(buf, 0, n);
        }
    }

    @Override
    public void onDestroy() {
        monitorRunning = false;
        memWatchdogRunning = false;
        wakeMonitors(); // 两条监视线程立即醒来见停标记自退, 不睡满档位

        if (wakeLockPrefsListener != null) {
            try {
                getSharedPreferences("cfg", MODE_PRIVATE)
                        .unregisterOnSharedPreferenceChangeListener(
                                wakeLockPrefsListener);
            } catch (Exception ignored) {}
            wakeLockPrefsListener = null;
        }
        if (tunReceiver != null) {
            try { unregisterReceiver(tunReceiver); } catch (Exception ignored) {}
            tunReceiver = null;
        }
        if (mainNetCallback != null) {
            try {
                ConnectivityManager cm = (ConnectivityManager)
                        getSystemService(Context.CONNECTIVITY_SERVICE);
                if (cm != null) cm.unregisterNetworkCallback(mainNetCallback);
            } catch (Exception ignored) {}
            mainNetCallback = null;
        }
        if (!stopRequested) {
            // 服务被系统回收: 核心进程随服务停, 期望状态保留供恢复。
            // 先置停止标记, 防迟到的 ensure 在释放后又常驻持有。
            stopRequested = true;
            stopAll();
        } else {
            releaseWakeLock();
        }
        super.onDestroy();
    }

    private static String notificationText(Stack s) {
        if (s != null && s.integrated) return "TUN 网关 · tsubasa 集成核心";
        if (s != null && s.tunEnabled) return "TUN · Xray 核心";
        return "SOCKS 代理核心";
    }

    private void updateNotification(Stack s) {
        updateNotificationText("TsuXray 运行中", notificationText(s));
    }

    // 非运行态通知 (核心死亡/退避重启/撤销): 标题与正文一起改,
    // 不留 stale 的运行中文案。
    private void updateNotificationText(String title, String text) {
        try {
            NotificationManager nm =
                    getSystemService(NotificationManager.class);
            if (nm != null) nm.notify(NOTIF_ID,
                    buildNotification(title, text));
        } catch (Exception ignored) {}
    }

    private Notification buildNotification(String text) {
        return buildNotification("TsuXray 运行中", text);
    }

    private Notification buildNotification(String title, String text) {
        NotificationManager nm = getSystemService(NotificationManager.class);
        if (nm.getNotificationChannel(CHANNEL) == null) {
            nm.createNotificationChannel(new NotificationChannel(
                    CHANNEL, "TsuXray", NotificationManager.IMPORTANCE_LOW));
        }
        Intent open = new Intent(this, MainActivity.class);
        PendingIntent pi = PendingIntent.getActivity(this, 0, open,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        return new Notification.Builder(this, CHANNEL)
                .setContentTitle(title)
                .setContentText(text)
                .setSmallIcon(android.R.drawable.stat_sys_upload_done)
                .setContentIntent(pi)
                .setOngoing(true)
                .build();
    }

    private void startForegroundWithNotification(String text) {
        Notification n = buildNotification(text);
        if (Build.VERSION.SDK_INT >= 29) {
            startForeground(NOTIF_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
        } else {
            startForeground(NOTIF_ID, n);
        }
    }
}
