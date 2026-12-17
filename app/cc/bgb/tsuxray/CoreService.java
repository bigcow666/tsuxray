package cc.bgb.tsuxray;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;

import java.io.BufferedReader;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.io.File;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;

public class CoreService extends Service {
    public static final String ACTION_START = "cc.bgb.tsuxray.START";
    public static final String ACTION_STOP = "cc.bgb.tsuxray.STOP";
    public static final String ACTION_RESTART = "cc.bgb.tsuxray.RESTART";
    private static final String CHANNEL = "core";
    private static final int NOTIF_ID = 1;

    public static volatile boolean running = false;
    // 隧道实际传输: ""=未建立/连接中, "udp", "tcp"(显式), "tcp-fallback"(auto 回退)。
    // 由核心日志行判定 (yamabiko socksmode.go):
    //   transport=auto -> UDP established
    //   transport=auto -> UDP timed out, using TCP
    // 显式 udp/tcp 无专用日志, listening 出现即已建立, 按配置 transport 定。
    public static volatile String tunnelTransport = "";
    private volatile String configuredTransport = "auto";

    private Process process;
    private Process xrayProcess;
    private Thread reader;
    private PowerManager.WakeLock wakeLock;
    private boolean tunEnabled;
    private int socksPort = 1080;
    private String bypass = "";
    private int appMode = 0;
    private boolean tunStarted;
    private volatile boolean stopRequested;
    private volatile boolean listeningSeen;
    private boolean noYamabiko;
    private volatile boolean xrayReady;
    // 每次停止/重启递增; 旧进程的读线程靠它识别自己已过期, 不误杀新进程。
    private volatile int generation = 0;
    private boolean serviceRestarting = false;
    private boolean serviceRestartAgain = false;
    private volatile int stopEpoch = 0;
    // 异常退出自动重启: 退避封顶 60 秒, 连续失败 8 次停下等手动启动,
    // 避免配置错误时无限高速重启刷日志。
    private static final long[] RESTART_BACKOFF_MS = {2000, 5000, 10000, 30000, 60000};
    private static final int MAX_AUTO_RESTARTS = 8;
    private int coreFailures = 0;
    private int xrayFailures = 0;
    private volatile long coreStartedAt = 0;
    private volatile long xrayStartedAt = 0;
    // stopXray 递增; 主动停 Xray 时其读线程靠它识别, 不误触发自动重启。
    private volatile int xrayEpoch = 0;

    @Override
    public IBinder onBind(Intent intent) { return null; }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent != null && ACTION_STOP.equals(intent.getAction())) {
            stopEpoch++;
            stopRequested = true;
            setDesiredRunning(false);
            stopCore();
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
            return START_NOT_STICKY;
        }
        boolean restart = intent != null
                && ACTION_RESTART.equals(intent.getAction());
        if (intent != null && intent.getAction() != null) {
            tunEnabled = intent.getBooleanExtra("tun", false);
            socksPort = intent.getIntExtra("port", 1080);
            String b = intent.getStringExtra("bypass");
            bypass = b == null ? "" : b;
            appMode = intent.getIntExtra("appMode", 0);
            noYamabiko = intent.getBooleanExtra("noYamabiko", false);
            persistRuntimeParams();
            if (!restart) {
                // 手动启动清失败计数; 配置重启保留, 避免改配置绕过退避上限。
                coreFailures = 0;
                xrayFailures = 0;
            }
        } else {
            // START_STICKY 被系统杀后以 null intent 重启: 按持久化参数恢复,
            // 含 TUN。期望状态已清(手动停止过)则不拉起。
            if (!loadRuntimeParams()) {
                startForegroundWithNotification();
                stopForeground(STOP_FOREGROUND_REMOVE);
                stopSelf();
                return START_NOT_STICKY;
            }
            LogBus.add("服务被系统重启, 按上次参数恢复 (TUN=" + tunEnabled + ")");
        }
        startForegroundWithNotification();
        if (restart) {
            // 服务内停旧起新: 前台服务和 VPN 授权都不动, 不重复弹窗。
            // 放后台线程, 等进程退出不卡主线程; 重复请求合并。
            synchronized (this) {
                if (serviceRestarting) {
                    serviceRestartAgain = true;
                    return START_STICKY;
                }
                serviceRestarting = true;
            }
            Thread t = new Thread(() -> {
                try {
                    do {
                        synchronized (CoreService.this) {
                            serviceRestartAgain = false;
                        }
                        LogBus.add("重启核心应用新配置…");
                        int epoch = stopEpoch;
                        stopCore();
                        if (epoch != stopEpoch) break; // 用户手动停止优先
                        stopRequested = false;
                        if (noYamabiko) startXrayOnly();
                        else startCore();
                    } while (serviceRestartAgain && !stopRequested);
                } finally {
                    synchronized (CoreService.this) {
                        serviceRestarting = false;
                    }
                }
            }, "core-restart");
            t.setDaemon(true);
            t.start();
        } else if (!running) {
            stopRequested = false;
            if (noYamabiko) startXrayOnly();
            else startCore();
        }
        return START_STICKY;
    }

    private void persistRuntimeParams() {
        getSharedPreferences("cfg", MODE_PRIVATE).edit()
                .putBoolean("runtimeDesired", true)
                .putBoolean("runtimeTun", tunEnabled)
                .putInt("runtimePort", socksPort)
                .putString("runtimeBypass", bypass)
                .putInt("runtimeAppMode", appMode)
                .putBoolean("runtimeNoYamabiko", noYamabiko)
                .apply();
    }

    private void setDesiredRunning(boolean desired) {
        getSharedPreferences("cfg", MODE_PRIVATE).edit()
                .putBoolean("runtimeDesired", desired)
                .apply();
    }

    private boolean loadRuntimeParams() {
        SharedPreferences prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        if (!prefs.getBoolean("runtimeDesired", false)) return false;
        tunEnabled = prefs.getBoolean("runtimeTun", true);
        socksPort = prefs.getInt("runtimePort", 1080);
        bypass = prefs.getString("runtimeBypass", "");
        appMode = prefs.getInt("runtimeAppMode", 0);
        noYamabiko = prefs.getBoolean("runtimeNoYamabiko", false);
        return true;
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
        if (!wakeLock.isHeld()) wakeLock.acquire();
    }

    private long backoffMs(int failures) {
        int idx = Math.min(Math.max(failures - 1, 0),
                RESTART_BACKOFF_MS.length - 1);
        return RESTART_BACKOFF_MS[idx];
    }

    private void giveUpAutoRestart(String what) {
        LogBus.add(what + "连续失败 " + MAX_AUTO_RESTARTS
                + " 次, 停止自动重启, 请检查节点/配置后手动启动");
        setDesiredRunning(false);
        stopRequested = true;
        stopCore();
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
    }

    // 隧道核心异常退出后整栈重启。epoch/generation 任一变化
    // (手动停止/配置重启) 都取消这次自动重启。
    private void scheduleCoreRestart(int gen, int epoch) {
        if (coreStartedAt > 0
                && System.currentTimeMillis() - coreStartedAt > 60000) coreFailures = 0;
        coreStartedAt = 0;
        coreFailures++;
        if (coreFailures > MAX_AUTO_RESTARTS) {
            giveUpAutoRestart("隧道核心");
            return;
        }
        long delay = backoffMs(coreFailures);
        LogBus.add("隧道核心异常退出, " + (delay / 1000)
                + " 秒后自动重启 (第 " + coreFailures + " 次)");
        running = true; // 退避期间仍算运行中, 手动停止可取消
        ensureWakeLock();
        Thread t = new Thread(() -> {
            try { Thread.sleep(delay); } catch (Exception ignored) {}
            synchronized (CoreService.this) {
                if (stopRequested || epoch != stopEpoch || gen != generation
                        || !desiredRunning()) return;
                startCore();
            }
        }, "core-auto-restart");
        t.setDaemon(true);
        t.start();
    }

    // Xray 异常退出后只重启 Xray 并重建 TUN, 隧道核心不动;
    // 非隧道节点则整栈就是 Xray, 同样走这里。
    private void scheduleXrayRestart(int gen, int epoch) {
        if (xrayStartedAt > 0
                && System.currentTimeMillis() - xrayStartedAt > 60000) xrayFailures = 0;
        xrayStartedAt = 0;
        xrayFailures++;
        if (xrayFailures > MAX_AUTO_RESTARTS) {
            giveUpAutoRestart("Xray 核心");
            return;
        }
        long delay = backoffMs(xrayFailures);
        LogBus.add("Xray 异常退出, " + (delay / 1000)
                + " 秒后自动重启 (第 " + xrayFailures + " 次)");
        running = true;
        ensureWakeLock();
        stopTunService(); // 先拆 TUN, 避免流量进黑洞
        Thread t = new Thread(() -> {
            try { Thread.sleep(delay); } catch (Exception ignored) {}
            synchronized (CoreService.this) {
                if (stopRequested || epoch != stopEpoch || gen != generation
                        || !desiredRunning()) return;
            }
            int xrayPort = startXray();
            synchronized (CoreService.this) {
                if (stopRequested || epoch != stopEpoch || gen != generation
                        || !desiredRunning()) {
                    stopXray();
                    return;
                }
                if (xrayPort <= 0) {
                    scheduleXrayRestart(gen, epoch);
                    return;
                }
                if (tunEnabled) {
                    tunStarted = true;
                    Intent ti = new Intent(CoreService.this, TunService.class);
                    ti.setAction(TunService.ACTION_START);
                    ti.putExtra("port", xrayPort);
                    ti.putExtra("bypass", bypass);
                    ti.putExtra("appMode", appMode);
                    startService(ti);
                } else {
                    LogBus.add("SOCKS 代理已就绪 127.0.0.1:" + xrayPort);
                }
            }
        }, "xray-auto-restart");
        t.setDaemon(true);
        t.start();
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

    // 非隧道节点: 不起 yamabiko, Xray 出站直接用节点协议。
    private synchronized void startXrayOnly() {
        tunnelTransport = "";
        running = true;
        ensureWakeLock();
        final int gen = generation;
        final int epoch = stopEpoch;
        Thread t = new Thread(() -> {
            int xrayPort = startXray();
            if (gen != generation) return; // 已被新一轮重启取代
            if (xrayPort <= 0) {
                LogBus.add("Xray 规则核心启动失败");
                scheduleXrayRestart(gen, epoch);
                return;
            }
            if (tunEnabled && !stopRequested) {
                tunStarted = true;
                Intent ti = new Intent(CoreService.this, TunService.class);
                ti.setAction(TunService.ACTION_START);
                ti.putExtra("port", xrayPort);
                ti.putExtra("bypass", bypass);
                ti.putExtra("appMode", appMode);
                startService(ti);
            } else {
                LogBus.add("SOCKS 代理已就绪 127.0.0.1:" + xrayPort);
            }
        }, "xray-only");
        t.setDaemon(true);
        t.start();
    }

    private synchronized void startCore() {
        String sel = getSharedPreferences("cfg", MODE_PRIVATE)
                .getString("yamabikoSelected", "builtin");
        File downloaded = new File(getFilesDir(), "cores/yamabiko-" + sel);
        boolean useDownloaded = !"builtin".equals(sel) && downloaded.exists()
                && downloaded.length() > 1024 * 1024;
        if (!"builtin".equals(sel) && !useDownloaded) {
            LogBus.add("选中的隧道核心 " + sel + " 不存在, 用内置核心");
        }
        startCoreAttempt(useDownloaded ? downloaded : null);
    }

    private synchronized void startCoreAttempt(File downloaded) {
        try {
            ensureWakeLock();

            listeningSeen = false;
            tunStarted = false;
            tunnelTransport = "";
            File cfg = new File(getFilesDir(), "config.toml");
            configuredTransport = readConfiguredTransport(cfg);
            String[] cmd;
            if (downloaded != null) {
                // filesDir binaries cannot exec directly (W^X); run via the
                // system linker, same trick MaterialXray uses rootless.
                LogBus.add("启动隧道核心 (下载/导入版 " + downloaded.getName()
                        + ", linker64)");
                cmd = new String[]{"/system/bin/linker64",
                        downloaded.getAbsolutePath(), cfg.getAbsolutePath()};
            } else {
                String bin = getApplicationInfo().nativeLibraryDir
                        + "/libyamabiko.so";
                LogBus.add("启动隧道核心 (内置): " + bin);
                cmd = new String[]{bin, cfg.getAbsolutePath()};
            }
            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.redirectErrorStream(true);
            pb.directory(getFilesDir());
            process = pb.start();
            coreStartedAt = System.currentTimeMillis();
            running = true;

            final Process p = process;
            final boolean wasDownloaded = downloaded != null;
            final int gen = generation;
            if (wasDownloaded) {
                Thread watchdog = new Thread(() -> {
                    try { Thread.sleep(10000); } catch (Exception ignored) {}
                    if (gen == generation && process == p && p.isAlive()
                            && !listeningSeen && !stopRequested) {
                        LogBus.add("下载/导入版隧道核心 10 秒未 listening,"
                                + " 杀掉回退内置");
                        p.destroy();
                    }
                }, "core-watchdog");
                watchdog.setDaemon(true);
                watchdog.start();
            }
            reader = new Thread(() -> {
                try (BufferedReader br = new BufferedReader(
                        new InputStreamReader(p.getInputStream(),
                                StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = br.readLine()) != null) {
                        LogBus.add(line);
                        if (gen != generation) continue;
                        if (line.contains("transport=auto -> UDP established")) {
                            tunnelTransport = "udp";
                        } else if (line.contains(
                                "transport=auto -> UDP timed out, using TCP")) {
                            tunnelTransport = "tcp-fallback";
                        }
                        if (line.contains("listening")) {
                            listeningSeen = true;
                            if (tunnelTransport.isEmpty()
                                    && ("udp".equals(configuredTransport)
                                    || "tcp".equals(configuredTransport))) {
                                tunnelTransport = configuredTransport;
                            }
                        }
                        if (!tunStarted && line.contains("listening")) {
                            tunStarted = true;
                            int xrayPort = startXray();
                            if (xrayPort <= 0) {
                                // Xray 起不来不建 TUN 直连, 退避重试 Xray,
                                // 避免无规则直连或黑洞。
                                LogBus.add("Xray 启动失败, 隧道保持, 重试 Xray");
                                scheduleXrayRestart(gen, stopEpoch);
                            } else if (tunEnabled) {
                                Intent ti = new Intent(CoreService.this,
                                        TunService.class);
                                ti.setAction(TunService.ACTION_START);
                                ti.putExtra("port", xrayPort);
                                ti.putExtra("bypass", bypass);
                                ti.putExtra("appMode", appMode);
                                startService(ti);
                            }
                        }
                    }
                } catch (Exception ignored) {
                }
                int code = -1;
                try { code = p.waitFor(); } catch (Exception ignored) {}
                LogBus.add("隧道核心已退出, code=" + code);
                synchronized (CoreService.this) {
                    if (gen != generation || process != p) {
                        return; // 旧进程退出, 新一轮已接管, 不做清理
                    }
                    process = null;
                    tunnelTransport = "";
                    stopTunService();
                    stopXray();
                    if (stopRequested || !desiredRunning()) {
                        running = false;
                        stopForeground(STOP_FOREGROUND_REMOVE);
                        stopSelf();
                        return;
                    }
                    if (wasDownloaded && !listeningSeen) {
                        LogBus.add("下载/导入版隧道核心启动失败, 回退内置核心");
                        startCoreAttempt(null);
                        return;
                    }
                    scheduleCoreRestart(gen, stopEpoch);
                }
            }, "core-reader");
            reader.setDaemon(true);
            reader.start();
        } catch (Exception e) {
            LogBus.add("启动失败: " + e);
            if (downloaded != null && !stopRequested) {
                LogBus.add("下载/导入版隧道核心拉起失败, 回退内置核心");
                startCoreAttempt(null);
                return;
            }
            if (!stopRequested && desiredRunning()) {
                scheduleCoreRestart(generation, stopEpoch);
                return;
            }
            running = false;
            stopForeground(STOP_FOREGROUND_REMOVE);
            stopSelf();
        }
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

    private int startXray() {
        try {
            extractAsset("geosite.dat");
            extractAsset("geoip.dat");
        } catch (Exception e) {
            LogBus.add("geodata 释放失败: " + e);
        }
        int xrayPort = getSharedPreferences("cfg", MODE_PRIVATE).getInt("xrayPort", 1081);
        File cfg = new File(getFilesDir(), "xray.json");
        String sel = getSharedPreferences("cfg", MODE_PRIVATE)
                .getString("xraySelected", "builtin");
        File downloaded = new File(getFilesDir(), "cores/xray-" + sel);
        if (!"builtin".equals(sel) && downloaded.exists()
                && downloaded.length() > 1024 * 1024) {
            LogBus.add("启动规则核心 Xray " + sel
                    + " (下载/导入版, linker64), 入站端口 " + xrayPort);
            // filesDir binaries cannot exec directly (W^X); run via the system linker,
            // the same trick MaterialXray uses in rootless mode.
            int port = tryStartXray(new String[]{"/system/bin/linker64",
                    downloaded.getAbsolutePath(), "run", "-c", cfg.getAbsolutePath()}, xrayPort);
            if (port > 0) return port;
            LogBus.add("下载/导入版 Xray 启动失败, 回退内置核心");
            stopXray();
        }
        try {
            String bin = getApplicationInfo().nativeLibraryDir + "/libxray.so";
            LogBus.add("启动规则核心 Xray (内置), 入站端口 " + xrayPort);
            int port = tryStartXray(new String[]{bin, "run", "-c", cfg.getAbsolutePath()}, xrayPort);
            if (port > 0) return port;
            LogBus.add("Xray 启动超时");
            return -1;
        } catch (Exception e) {
            LogBus.add("Xray 启动失败: " + e);
            return -1;
        }
    }

    private int tryStartXray(String[] cmd, int xrayPort) {
        try {
            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.redirectErrorStream(true);
            pb.directory(getFilesDir());
            pb.environment().put("XRAY_LOCATION_ASSET", getFilesDir().getAbsolutePath());
            xrayProcess = pb.start();
            xrayReady = false;
            final Process xp = xrayProcess;
            final int xgen = generation;
            final int xepoch = xrayEpoch;
            final int epoch = stopEpoch;
            Thread xr = new Thread(() -> {
                try (BufferedReader br = new BufferedReader(
                        new InputStreamReader(xp.getInputStream(), StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = br.readLine()) != null) LogBus.add("[xray] " + line);
                } catch (Exception ignored) {}
                LogBus.add("Xray 规则核心已退出");
                synchronized (CoreService.this) {
                    // 主动停(stopXray 递增 xrayEpoch)/配置重启/手动停止
                    // 都不触发; 只有就绪后异常退出才自动重启。
                    // 启动期失败由调用方 scheduleXrayRestart 处理, 不重复。
                    if (xrayReady && xrayProcess == xp && xepoch == xrayEpoch
                            && xgen == generation && running && !stopRequested
                            && desiredRunning()) {
                        xrayProcess = null;
                        xrayReady = false;
                        scheduleXrayRestart(xgen, epoch);
                    }
                }
            }, "xray-reader");
            xr.setDaemon(true);
            xr.start();
            for (int i = 0; i < 50; i++) {
                if (!xp.isAlive()) {
                    LogBus.add("Xray 进程提前退出");
                    return -1;
                }
                try (Socket sock = new Socket()) {
                    sock.connect(new InetSocketAddress("127.0.0.1", xrayPort), 200);
                    xrayReady = true;
                    xrayStartedAt = System.currentTimeMillis();
                    LogBus.add("Xray 规则核心就绪");
                    return xrayPort;
                } catch (Exception e) {
                    Thread.sleep(100);
                }
            }
            return -1;
        } catch (Exception e) {
            LogBus.add("Xray 拉起失败: " + e);
            return -1;
        }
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

    private void stopXray() {
        xrayEpoch++;
        xrayReady = false;
        if (xrayProcess != null) {
            xrayProcess.destroy();
            try {
                if (!xrayProcess.waitFor(2, java.util.concurrent.TimeUnit.SECONDS)) {
                    xrayProcess.destroyForcibly();
                }
            } catch (Exception ignored) {}
            xrayProcess = null;
        }
    }

    private void stopTunService() {
        tunStarted = false;
        try {
            Intent ti = new Intent(this, TunService.class);
            ti.setAction(TunService.ACTION_STOP);
            startService(ti);
        } catch (Exception ignored) {}
    }

    private synchronized void stopCore() {
        tunnelTransport = "";
        stopRequested = true;
        generation++;
        xrayReady = false;
        stopTunService();
        stopXray();
        if (process != null) {
            LogBus.add("停止核心");
            process.destroy();
            try {
                if (!process.waitFor(3, java.util.concurrent.TimeUnit.SECONDS)) {
                    process.destroyForcibly();
                }
            } catch (Exception ignored) {}
            process = null;
        }
        running = false;
        if (wakeLock != null && wakeLock.isHeld()) wakeLock.release();
        wakeLock = null;
    }

    @Override
    public void onDestroy() {
        stopCore();
        super.onDestroy();
    }
}
