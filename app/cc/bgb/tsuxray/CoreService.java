package cc.bgb.tsuxray;

import android.app.ActivityManager;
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
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;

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

// 核心管理: 双栈并行预启动切换。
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
    // 隧道实际传输 (只反映当前活动栈): ""/"udp"/"tcp"/"tcp-fallback"。
    public static volatile String tunnelTransport = "";
    // 切换状态供 MainActivity 收尾提示, 不靠固定延时猜。
    public static volatile boolean switchInProgress = false;
    public static volatile boolean switchSuccess = false;
    public static volatile long switchDoneAt = 0;

    // 一套核心栈: yamabiko (可无) + Xray + 各自端口/配置文件。
    private static final class Stack {
        int gen;
        int set;                 // 0/1, 配置文件组切换
        int userPort;            // 用户配置的 SOCKS 端口 (转发器绑定)
        int coreSocksPort;       // yamabiko socks-listen (备用端口)
        int xrayPort;            // Xray 主入站 (hev 指向)
        int controlPort;         // yamabiko control
        String configFile;       // config.toml / config-next.toml
        String xrayFile;         // xray.json / xray-next.json
        boolean noYamabiko;
        boolean tunEnabled;
        String bypass = "";
        int appMode = 0;
        volatile Process process;
        volatile Process xrayProcess;
        volatile boolean listening;
        volatile boolean xrayReady;
        volatile boolean ready;
        volatile boolean failed;
        volatile boolean intentionalStop;
        volatile boolean downloadedCore;
        volatile boolean fallbackTried;
        volatile String transport = "";
        volatile String configuredTransport = "auto";
        volatile long coreStartedAt = 0;
        volatile long xrayStartedAt = 0;
        int coreFailures = 0;
        int xrayFailures = 0;
        volatile CountDownLatch readyLatch = new CountDownLatch(1);
    }

    private volatile Stack active;
    private volatile Stack next;
    private volatile Process forwarder;
    private volatile int forwarderTarget = 0;
    private PowerManager.WakeLock wakeLock;
    private volatile boolean stopRequested;
    private volatile int stopEpoch = 0;
    private int nextGen = 0;
    private volatile Intent pendingRestart;
    private volatile boolean switchThreadRunning = false;

    // TUN 子进程状态 (广播回主进程, 静态变量跨进程不共享)。
    private volatile int tunPid = 0;
    private volatile long tunToken = 0;
    private volatile String tunState = "";   // starting/started/stopped/failed
    private volatile long tunStartedAt = 0;
    private volatile boolean tunIntentionalKill = false;
    private volatile long tunLastHeartbeat = 0;
    private int tunDeadChecks = 0;
    private int tunRebuildCount = 0;
    private long tunLastRebuildAt = 0;
    private BroadcastReceiver tunReceiver;
    private volatile boolean monitorRunning = false;

    private static final long[] RESTART_BACKOFF_MS = {2000, 5000, 10000, 30000, 60000};
    private static final int MAX_AUTO_RESTARTS = 8;

    @Override
    public IBinder onBind(Intent intent) { return null; }

    @Override
    public void onCreate() {
        super.onCreate();
        tunReceiver = new TunEventReceiver(this);
        IntentFilter filter = new IntentFilter(TunService.ACTION_EVENT);
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(tunReceiver, filter, Context.RECEIVER_NOT_EXPORTED);
        } else {
            registerReceiver(tunReceiver, filter);
        }
        startTunMonitor();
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
        if (pid > 0) tunPid = pid;
        // 任何来自子进程的广播都算心跳 (含每 2 秒的 heartbeat)。
        if (pid > 0) tunLastHeartbeat = System.currentTimeMillis();
        if ("heartbeat".equals(kind)) {
            // 只更新心跳时间, 不打日志。
        } else if ("log".equals(kind)) {
            if (line != null && !line.isEmpty()) LogBus.add(line);
        } else if ("starting".equals(kind)) {
            if (token == tunToken) tunState = "starting";
        } else if ("started".equals(kind)) {
            if (token == tunToken) {
                tunState = "started";
                tunStartedAt = System.currentTimeMillis();
            }
        } else if ("stopped".equals(kind)) {
            tunState = "stopped";
        } else if ("failed".equals(kind)) {
            if (token == tunToken) tunState = "failed";
        }
    }

    // TUN 子进程异常死亡 (系统杀/崩溃) 时重建; 主动切换杀不触发。
    // 判活双保险: 心跳广播 (2 秒一次) + ActivityManager 同 uid 进程
    // 列表, 任一证明活着就不重建。不能用 /proc/<pid> 判活: 安卓
    // SELinux/hidepid 下主进程看不到子进程 /proc, 恒误判死亡。
    // 判死需心跳超时且进程列表无此 pid, 并连续两次确认。
    // 重建退避: 间隔 5/15/30/60 秒封顶, 稳定运行 2 分钟后清零。
    private void startTunMonitor() {
        if (monitorRunning) return;
        monitorRunning = true;
        Thread t = new Thread(() -> {
            while (monitorRunning) {
                try { Thread.sleep(2000); } catch (Exception ignored) {}
                Stack a = active;
                if (a == null || !a.tunEnabled || !a.ready || stopRequested
                        || switchInProgress || tunIntentionalKill
                        || !desiredRunning()) {
                    tunDeadChecks = 0;
                    continue;
                }
                int pid = tunPid;
                long now = System.currentTimeMillis();
                if (pid <= 0 || !"started".equals(tunState)
                        || now - tunStartedAt <= 5000) {
                    tunDeadChecks = 0;
                    continue;
                }
                boolean heartbeatFresh = now - tunLastHeartbeat < 8000;
                if (heartbeatFresh || pidAlive(pid)) {
                    tunDeadChecks = 0;
                    if (now - tunStartedAt > 120000) tunRebuildCount = 0;
                    continue;
                }
                tunDeadChecks++;
                if (tunDeadChecks < 2) continue;
                tunDeadChecks = 0;
                long[] gaps = {5000, 15000, 30000, 60000};
                long gap = gaps[Math.min(tunRebuildCount, gaps.length - 1)];
                long wait = tunLastRebuildAt + gap - now;
                if (wait > 0) {
                    LogBus.add("TUN 子进程疑似异常退出 (pid=" + pid
                            + "), 重建退避等待 " + (wait / 1000) + " 秒");
                    try { Thread.sleep(wait); } catch (Exception ignored) {}
                    // 等待期间心跳恢复/状态变化就放弃这次重建。
                    if (stopRequested || switchInProgress || tunIntentionalKill
                            || System.currentTimeMillis() - tunLastHeartbeat < 8000
                            || pidAlive(pid)) continue;
                }
                tunRebuildCount++;
                tunLastRebuildAt = System.currentTimeMillis();
                LogBus.add("TUN 子进程异常退出 (pid=" + pid
                        + ", 心跳超时且进程列表无此 pid), 重建 TUN (第 "
                        + tunRebuildCount + " 次)");
                tunPid = 0;
                tunState = "";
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
            pendingRestart = null;
            setDesiredRunning(false);
            stopAll();
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
            return START_NOT_STICKY;
        }
        boolean restart = intent != null
                && ACTION_RESTART.equals(intent.getAction());
        startForegroundWithNotification();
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
            switchInProgress = true;
            Thread t = new Thread(() -> switchLoop(intent), "core-switch");
            t.setDaemon(true);
            t.start();
            return START_STICKY;
        }
        if (running && active != null) return START_STICKY;
        Stack spec;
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
        active = spec;
        running = true;
        ensureWakeLock();
        startStack(spec, false);
        return START_STICKY;
    }

    private Stack stackFromIntent(Intent intent) {
        Stack s = new Stack();
        s.set = intent.getIntExtra("specSet", 0);
        s.userPort = intent.getIntExtra("port", 1080);
        s.coreSocksPort = intent.getIntExtra("coreSocksPort", s.userPort);
        s.xrayPort = intent.getIntExtra("xrayPort", 1081);
        s.controlPort = intent.getIntExtra("controlPort", 9301);
        s.configFile = intent.getStringExtra("configFile");
        if (s.configFile == null) s.configFile = "config.toml";
        s.xrayFile = intent.getStringExtra("xrayFile");
        if (s.xrayFile == null) s.xrayFile = "xray.json";
        s.noYamabiko = intent.getBooleanExtra("noYamabiko", false);
        s.tunEnabled = intent.getBooleanExtra("tun", false);
        String b = intent.getStringExtra("bypass");
        s.bypass = b == null ? "" : b;
        s.appMode = intent.getIntExtra("appMode", 0);
        return s;
    }

    private void persistActive(Stack s) {
        getSharedPreferences("cfg", MODE_PRIVATE).edit()
                .putBoolean("runtimeDesired", true)
                .putBoolean("runtimeTun", s.tunEnabled)
                .putInt("runtimePort", s.userPort)
                .putString("runtimeBypass", s.bypass)
                .putInt("runtimeAppMode", s.appMode)
                .putBoolean("runtimeNoYamabiko", s.noYamabiko)
                .putInt("activePortSet", s.set)
                .putInt("runtimeCoreSocksPort", s.coreSocksPort)
                .putInt("runtimeXrayPort", s.xrayPort)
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
        s.xrayPort = prefs.getInt("runtimeXrayPort", 1081);
        s.controlPort = prefs.getInt("runtimeControlPort", 9301);
        s.configFile = prefs.getString("runtimeConfigFile", "config.toml");
        s.xrayFile = prefs.getString("runtimeXrayFile", "xray.json");
        s.noYamabiko = prefs.getBoolean("runtimeNoYamabiko", false);
        s.tunEnabled = prefs.getBoolean("runtimeTun", true);
        s.bypass = prefs.getString("runtimeBypass", "");
        s.appMode = prefs.getInt("runtimeAppMode", 0);
        return s;
    }

    private void setDesiredRunning(boolean desired) {
        getSharedPreferences("cfg", MODE_PRIVATE).edit()
                .putBoolean("runtimeDesired", desired)
                .apply();
    }

    private boolean desiredRunning() {
        return getSharedPreferences("cfg", MODE_PRIVATE)
                .getBoolean("runtimeDesired", false);
    }

    private void ensureWakeLock() {
        if (wakeLock == null) {
            PowerManager pm = getSystemService(PowerManager.class);
            wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,
                    "tsuxray:core");
            wakeLock.setReferenceCounted(false);
        }
        // 只保启动/切换窗口 60 秒, 不常驻耗电。
        wakeLock.acquire(60_000);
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
        }
    }

    private void doSwitch(Intent intent) {
        Stack old = active;
        if (old == null) return;
        Stack ns = stackFromIntent(intent);
        if (ns.coreSocksPort == old.coreSocksPort
                || ns.xrayPort == old.xrayPort
                || ns.controlPort == old.controlPort) {
            LogBus.add("新栈端口与旧栈冲突, 取消切换保留旧栈");
            switchSuccess = false;
            switchDoneAt = System.currentTimeMillis();
            return;
        }
        ns.gen = ++nextGen;
        int epoch = stopEpoch;
        switchInProgress = true;
        switchSuccess = false;
        ensureWakeLock();
        long t0 = System.currentTimeMillis();
        LogBus.add("新栈并行预启动 (gen=" + ns.gen + ", 旧栈 gen=" + old.gen
                + " 继续承载, 新核心端口 socks=" + ns.coreSocksPort
                + " xray=" + ns.xrayPort + " control=" + ns.controlPort + ")");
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
            switchDoneAt = System.currentTimeMillis();
            return;
        }
        if (!ready) {
            LogBus.add("新栈预启动失败 (gen=" + ns.gen + "), 保留旧栈不断流");
            killStack(ns, "新栈预启动失败");
            if (next == ns) next = null;
            // 旧栈在预启动期间异常死亡时, 失败后补恢复旧栈。
            if (!old.noYamabiko && old.process == null && !stopRequested) {
                LogBus.add("旧栈隧道核心已退出, 退避重启旧栈");
                scheduleCoreRestart(old);
            } else if (old.xrayProcess == null && !stopRequested) {
                LogBus.add("旧栈 Xray 已退出, 退避重启旧栈 Xray");
                scheduleXrayRestart(old);
            }
            switchSuccess = false;
            switchDoneAt = System.currentTimeMillis();
            return;
        }
        LogBus.add("新栈预启动就绪 (gen=" + ns.gen + ", 耗时 "
                + (System.currentTimeMillis() - t0) + "ms), 开始切换 TUN");
        long switchStart = System.currentTimeMillis();
        // 杀 TUN 子进程清 hev native 状态 (等同全退出那一下, 但只杀子进程)。
        if (old.tunEnabled || tunPid > 0) {
            killTunProcess();
        }
        synchronized (this) {
            active = ns;
            next = null;
            tunnelTransport = ns.transport;
        }
        persistActive(ns);
        boolean tunOk = true;
        if (ns.tunEnabled) {
            tunOk = startTunAndWait(ns, 3000);
            if (!tunOk) {
                // 重建失败且旧栈还在: 回滚 TUN 到旧栈, 杀新栈。
                LogBus.add("TUN 重建失败, 回滚到旧栈 (gen=" + old.gen + ")");
                killTunProcess();
                synchronized (this) {
                    active = old;
                    tunnelTransport = old.transport;
                }
                persistActive(old);
                if (old.tunEnabled) startTunAndWait(old, 3000);
                killStack(ns, "TUN 重建失败回滚");
                switchSuccess = false;
                switchDoneAt = System.currentTimeMillis();
                return;
            }
            LogBus.add("TUN 已重建指向新 Xray 入站 " + ns.xrayPort
                    + ", 切换断流约 "
                    + (System.currentTimeMillis() - switchStart) + "ms");
        } else {
            LogBus.add("新栈已切换 (gen=" + ns.gen + ", TUN 关), 耗时 "
                    + (System.currentTimeMillis() - switchStart) + "ms");
        }
        // 杀旧核心 + 旧转发器, 再起新转发器占用户 SOCKS 端口。
        killStack(old, "旧栈");
        stopForwarder();
        startForwarderIfNeeded(ns);
        switchSuccess = true;
        switchDoneAt = System.currentTimeMillis();
        LogBus.add("切换完成 (gen=" + ns.gen + ", 总耗时 "
                + (System.currentTimeMillis() - t0) + "ms)");
    }

    // ---------- 栈启停 ----------

    private void startStack(Stack s, boolean prestart) {
        s.ready = false;
        s.failed = false;
        s.listening = false;
        s.xrayReady = false;
        s.intentionalStop = false;
        s.readyLatch = new CountDownLatch(1);
        ensureWakeLock();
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
        String sel = getSharedPreferences("cfg", MODE_PRIVATE)
                .getString("yamabikoSelected", "builtin");
        File downloaded = new File(getFilesDir(), "cores/yamabiko-" + sel);
        boolean useDownloaded = !"builtin".equals(sel) && downloaded.exists()
                && downloaded.length() > 1024 * 1024;
        if (!"builtin".equals(sel) && !useDownloaded) {
            LogBus.add("选中的隧道核心 " + sel + " 不存在, 用内置核心");
        }
        startYamabiko(s, prestart, useDownloaded ? downloaded : null);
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
            s.coreStartedAt = System.currentTimeMillis();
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
                        if (line.contains("transport=auto -> UDP established")) {
                            s.transport = "udp";
                            if (s == active) tunnelTransport = "udp";
                            LogBus.add("隧道已建立 (gen=" + s.gen + "): "
                                    + line.trim());
                        } else if (line.contains(
                                "transport=auto -> UDP timed out, using TCP")) {
                            s.transport = "tcp-fallback";
                            if (s == active) tunnelTransport = "tcp-fallback";
                            LogBus.add("隧道 TCP 回退 (gen=" + s.gen + "): "
                                    + line.trim());
                        }
                        if (line.contains("listening") && !s.listening) {
                            s.listening = true;
                            if (s.transport.isEmpty()
                                    && ("udp".equals(s.configuredTransport)
                                    || "tcp".equals(s.configuredTransport))) {
                                s.transport = s.configuredTransport;
                                if (s == active) {
                                    tunnelTransport = s.transport;
                                }
                            }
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

    private void scheduleCoreRestart(Stack s) {
        if (s.coreStartedAt > 0
                && System.currentTimeMillis() - s.coreStartedAt > 60000) {
            s.coreFailures = 0;
        }
        s.coreStartedAt = 0;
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
            s.fallbackTried = false;
            startStack(s, false);
        }, "core-auto-restart");
        t.setDaemon(true);
        t.start();
    }

    private void scheduleXrayRestart(Stack s) {
        if (s.xrayStartedAt > 0
                && System.currentTimeMillis() - s.xrayStartedAt > 60000) {
            s.xrayFailures = 0;
        }
        s.xrayStartedAt = 0;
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
        stopAll();
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
    }

    private static String readConfiguredTransport(File cfg) {
        try {
            String text = new String(java.nio.file.Files.readAllBytes(
                    cfg.toPath()), StandardCharsets.UTF_8);
            java.util.regex.Matcher m = java.util.regex.Pattern.compile(
                    "(?m)^\\s*transport\\s*=\\s*\"([^\"]+)\"").matcher(text);
            if (m.find()) return m.group(1).trim().toLowerCase();
        } catch (Exception ignored) {}
        return "auto";
    }

    // ---------- Xray ----------

    private int startXray(Stack s) {
        ensureWakeLock();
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
                    + ", 下载/导入版, linker64), 入站端口 " + s.xrayPort);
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
                    + ", 内置), 入站端口 " + s.xrayPort);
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
        try {
            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.redirectErrorStream(true);
            pb.directory(getFilesDir());
            pb.environment().put("XRAY_LOCATION_ASSET",
                    getFilesDir().getAbsolutePath());
            Process xp = pb.start();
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
                if (s.intentionalStop) return -1;
                if (!xp.isAlive()) {
                    LogBus.add("Xray 进程提前退出 (gen=" + s.gen + ")");
                    return -1;
                }
                try (Socket sock = new Socket()) {
                    sock.connect(new InetSocketAddress("127.0.0.1",
                            s.xrayPort), 200);
                    s.xrayReady = true;
                    s.xrayStartedAt = System.currentTimeMillis();
                    LogBus.add("Xray 规则核心就绪 (gen=" + s.gen + ")");
                    return s.xrayPort;
                } catch (Exception e) {
                    Thread.sleep(100);
                }
            }
            return -1;
        } catch (Exception e) {
            LogBus.add("Xray 拉起失败 (gen=" + s.gen + "): " + e);
            return -1;
        }
    }

    private void stopXray(Stack s) {
        s.xrayReady = false;
        Process xp = s.xrayProcess;
        if (xp != null) {
            s.xrayProcess = null;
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
                    + "\"settings\":{\"servers\":[{\"address\":\"127.0.0.1\","
                    + "\"port\":" + target + "}]}}]}";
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

    private void startTun(Stack s) {
        long token = System.nanoTime();
        tunToken = token;
        tunState = "starting";
        tunLastHeartbeat = System.currentTimeMillis();
        tunIntentionalKill = false;
        Intent ti = new Intent(this, TunService.class);
        ti.setAction(TunService.ACTION_START);
        ti.putExtra("port", s.xrayPort);
        ti.putExtra("bypass", s.bypass);
        ti.putExtra("appMode", s.appMode);
        ti.putExtra("token", token);
        try {
            startService(ti);
        } catch (Exception e) {
            LogBus.add("TUN 子进程拉起失败: " + e);
            tunState = "failed";
        }
    }

    private boolean startTunAndWait(Stack s, long timeoutMs) {
        startTun(s);
        long deadline = System.currentTimeMillis() + timeoutMs;
        while (System.currentTimeMillis() < deadline) {
            if ("started".equals(tunState)) return true;
            if ("failed".equals(tunState)) return false;
            try { Thread.sleep(20); } catch (Exception ignored) {}
        }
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
                && System.currentTimeMillis() - tunLastHeartbeat < 8000;
    }

    private boolean pidIsTun(int pid) {
        String name = processNameOf(pid);
        if (name != null) return name.endsWith(":tun");
        // pid 来自子进程广播且心跳新鲜, 就是 TUN 子进程本人。
        if (pid > 0 && pid == tunPid
                && System.currentTimeMillis() - tunLastHeartbeat < 8000) {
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

    // 杀 TUN 子进程清 hev native 状态, 等进程真没了再返回。
    private void killTunProcess() {
        tunIntentionalKill = true;
        int pid = tunPid > 0 ? tunPid : readTunPidFile();
        long t0 = System.currentTimeMillis();
        if (pid > 0 && pidAlive(pid) && pidIsTun(pid)) {
            LogBus.add("杀 TUN 子进程清 hev 状态 (pid=" + pid + ")");
            android.os.Process.killProcess(pid);
            // 等退出只查进程列表: 心跳时间戳刚杀完仍新鲜, 不能用。
            long deadline = System.currentTimeMillis() + 2000;
            while (processNameOf(pid) != null
                    && System.currentTimeMillis() < deadline) {
                try { Thread.sleep(50); } catch (Exception ignored) {}
            }
            if (processNameOf(pid) != null) {
                LogBus.add("警告: TUN 子进程 " + pid + " 2 秒未退出, 发停止意图");
                sendTunStop();
            } else {
                LogBus.add("TUN 子进程已杀确认 (pid=" + pid + ", 耗时 "
                        + (System.currentTimeMillis() - t0) + "ms)");
            }
        } else {
            sendTunStop();
        }
        tunPid = 0;
        tunState = "stopped";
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
        if (wakeLock != null && wakeLock.isHeld()) wakeLock.release();
        wakeLock = null;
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
        if (tunReceiver != null) {
            try { unregisterReceiver(tunReceiver); } catch (Exception ignored) {}
            tunReceiver = null;
        }
        if (!stopRequested) {
            // 服务被系统回收: 核心进程随服务停, 期望状态保留供恢复。
            stopAll();
        }
        super.onDestroy();
    }

    private void startForegroundWithNotification() {
        NotificationManager nm = getSystemService(NotificationManager.class);
        if (nm.getNotificationChannel(CHANNEL) == null) {
            nm.createNotificationChannel(new NotificationChannel(
                    CHANNEL, "TsuXray", NotificationManager.IMPORTANCE_LOW));
        }
        Intent open = new Intent(this, MainActivity.class);
        PendingIntent pi = PendingIntent.getActivity(this, 0, open,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        Notification n = new Notification.Builder(this, CHANNEL)
                .setContentTitle("TsuXray 运行中")
                .setContentText("SOCKS 代理核心")
                .setSmallIcon(android.R.drawable.stat_sys_upload_done)
                .setContentIntent(pi)
                .setOngoing(true)
                .build();
        if (Build.VERSION.SDK_INT >= 29) {
            startForeground(NOTIF_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
        } else {
            startForeground(NOTIF_ID, n);
        }
    }
}
