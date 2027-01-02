package cc.bgb.tsuxray;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.Dialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.res.Configuration;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.content.res.ColorStateList;
import android.view.Window;
import android.view.WindowManager;
import android.net.ConnectivityManager;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.TrafficStats;
import android.net.Uri;
import android.net.VpnService;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.os.Process;
import android.provider.OpenableColumns;
import android.provider.Settings;
import android.util.Base64;
import android.util.LruCache;
import android.text.Editable;
import android.text.InputType;
import android.text.TextUtils;
import android.text.TextWatcher;
import android.view.Gravity;
import android.view.HapticFeedbackConstants;
import android.view.MotionEvent;
import android.view.inputmethod.InputMethodManager;
import android.view.View;
import android.window.OnBackInvokedCallback;
import android.window.OnBackInvokedDispatcher;
import android.view.ViewGroup;
import android.view.ViewParent;
import android.view.WindowInsets;
import android.widget.AdapterView;
import android.widget.ArrayAdapter;
import android.widget.BaseAdapter;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ListView;
import android.widget.PopupWindow;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.Switch;
import android.widget.TextView;
import android.widget.Toast;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.BufferedReader;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URLDecoder;
import java.net.Proxy;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.Locale;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.zip.ZipEntry;
import java.util.zip.ZipInputStream;

public class MainActivity extends Activity {
    // 主题颜色变量, onCreate 时按日间/夜间模式赋值, 切换后 recreate 重绘。
    private static int BG, CARD, FIELD, TXT, SUB, ACCENT, GREEN;
    private static int TABBG, GOOD, BTNBG, SELROW, LOGTXT, LABEL2, HINT, BTNTXT2, SWITCHOFF, IDLEBTN;
    private static int OUTLINE, DANGER, WARN, CHIPBG;
    private static boolean darkTheme = true;
    private static final String[] THEME_MODES = {"跟随系统", "浅色", "深色"};

    private void applyThemeColors() {
        int mode = prefs.getInt("themeMode", 0);
        boolean sysDark = (getResources().getConfiguration().uiMode
                & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
        darkTheme = mode == 2 || (mode == 0 && sysDark);
        if (darkTheme) {
            BG = Color.rgb(24, 31, 28); CARD = Color.rgb(35, 44, 40);
            FIELD = Color.rgb(46, 57, 52); TXT = Color.rgb(248, 250, 246);
            SUB = Color.rgb(198, 210, 202); ACCENT = Color.rgb(140, 220, 190);
            GREEN = Color.rgb(70, 190, 120); TABBG = Color.rgb(29, 38, 34);
            GOOD = Color.rgb(140, 235, 175); BTNBG = Color.rgb(38, 110, 84);
            SELROW = Color.rgb(42, 66, 54); LOGTXT = Color.rgb(195, 240, 205);
            LABEL2 = Color.rgb(220, 230, 222); HINT = Color.rgb(190, 202, 194);
            BTNTXT2 = Color.rgb(225, 235, 228); SWITCHOFF = Color.rgb(130, 145, 138);
            IDLEBTN = Color.rgb(125, 140, 132);
            OUTLINE = Color.rgb(78, 94, 86); DANGER = Color.rgb(255, 165, 155);
            WARN = Color.rgb(255, 224, 150); CHIPBG = Color.rgb(48, 66, 58);
        } else {
            BG = Color.rgb(246, 241, 230); CARD = Color.rgb(255, 252, 244);
            FIELD = Color.rgb(238, 231, 216); TXT = Color.rgb(38, 36, 30);
            SUB = Color.rgb(92, 88, 76); ACCENT = Color.rgb(0, 105, 90);
            GREEN = Color.rgb(34, 140, 76); TABBG = Color.rgb(252, 248, 238);
            GOOD = Color.rgb(18, 120, 64); BTNBG = Color.rgb(0, 105, 90);
            SELROW = Color.rgb(224, 240, 222); LOGTXT = Color.rgb(30, 90, 50);
            LABEL2 = Color.rgb(66, 62, 52); HINT = Color.rgb(110, 104, 90);
            BTNTXT2 = Color.rgb(52, 58, 50); SWITCHOFF = Color.rgb(165, 158, 142);
            IDLEBTN = Color.rgb(125, 120, 106);
            OUTLINE = Color.rgb(220, 212, 194); DANGER = Color.rgb(186, 26, 26);
            WARN = Color.rgb(146, 96, 0); CHIPBG = Color.rgb(228, 238, 226);
        }
        // Material You: Android 12+ 跟随壁纸动态取色 (accent1)。
        if (Build.VERSION.SDK_INT >= 31) {
            try {
                int dyn = getColor(darkTheme
                        ? android.R.color.system_accent1_200
                        : android.R.color.system_accent1_600);
                ACCENT = dyn;
                BTNBG = getColor(darkTheme
                        ? android.R.color.system_accent1_300
                        : android.R.color.system_accent1_600);
                CHIPBG = Color.argb(darkTheme ? 52 : 36,
                        Color.red(dyn), Color.green(dyn), Color.blue(dyn));
                SELROW = CHIPBG;
            } catch (Exception ignored) {}
        }
    }

    private int dialogTheme() {
        return darkTheme ? android.R.style.Theme_Material_Dialog_Alert
                : android.R.style.Theme_Material_Light_Dialog_Alert;
    }
    private static final String[] RULE_MODES = {"国内直连", "全局代理", "全局直连"};
    // IPv6 三档: 集成模式自动(0)与禁止(1)同为
    // route.ipv6=block 逼回 IPv4, 无差别; 两者区别只在
    // 普通节点全局直连时 (禁止仍拒字面 IPv6, 自动放行直连)。
    // 2 允许: 集成 route.ipv6=tunnel 走隧道 (服务端须带
    // 隧道 IPv6), 普通节点真允许走代理。direct 不在三档内,
    // 只能节点高级参数 route.ipv6=direct 写 (日志显示来源)。
    // 旧 2 允许直连 (direct) 与旧 3 隧道都迁到新 2 允许。
    private static final String[] IPV6_MODES =
            {"自动 (集成=block逼回IPv4)", "禁止 (集成=block逼回IPv4)",
                    "允许 (IPv6 走代理/隧道)"};

    static int migrateIpv6Mode(int v) {
        return v == 1 ? 1 : (v == 2 || v == 3) ? 2 : 0;
    }

    private int ipv6ModePref() {
        int v = prefs.getInt("ipv6Mode", 0);
        int m = migrateIpv6Mode(v);
        if (m != v) prefs.edit().putInt("ipv6Mode", m).apply();
        return m;
    }
    private static final String[] APP_MODES = {"全部应用", "白名单只代理选中", "绕过选中"};
    private static final String[] LOG_LEVELS = {"info", "warning", "error"};
    // 心跳三档: 0 省电 10 秒 (默认) 1 均衡 5 秒 2 快速 2 秒。
    private static final String[] HEARTBEAT_MODES =
            {"省电 10 秒 (默认)", "均衡 5 秒", "快速 2 秒"};
    // 核心内存上限三档: 0 不限制 (默认) 1 128MB (低内存设备) 2 256MB (宽松)。
    // 64MB 档已删 (太小), 旧值迁移见 migrateMemLimitModes。
    private static final String[] MEM_LIMIT_MODES =
            {"不限制 (默认)", "128MB (低内存设备)", "256MB (宽松)"};
    // 官版传输 udp/faketcp/faketcp-auto; tcp/auto 已删通道
    // 迁移 udp (见 androidTransport)。节点伪装单选 (互斥):
    // 0 关闭 1 QUIC look 2 obfs 混淆 3 TLS look。look 与 obfs
    // 官方不共用; look×transport 联动见 validateLookTransport:
    // quic 配 udp/faketcp-auto, tls 只配 faketcp。
    private static final String[] DISGUISE_LABELS =
            {"关闭", "Chrome QUIC", "obfs 混淆", "TLS"};
    // 官版传输: udp / faketcp / faketcp-auto (fake-TCP 需 root)。
    private static final String[] TRANSPORT_VALUES =
            {"udp", "faketcp", "faketcp-auto"};
    private static final String[] TRANSPORT_LABELS =
            {"UDP", "fake-TCP (需 root)", "fake-TCP 自动 (需 root)"};
    // 结构化节点表单的下拉选项 (值与 params 里存的一致)。
    private static final String[] NET_TYPES =
            {"tcp", "ws", "grpc", "httpupgrade", "xhttp", "kcp"};
    private static final String[] NET_LABELS =
            {"tcp (RAW)", "ws (WebSocket)", "grpc", "httpupgrade", "xhttp", "kcp (mKCP)"};
    private static final String[] SEC_TYPES = {"none", "tls", "reality"};
    private static final String[] SEC_LABELS = {"none (无)", "tls", "reality"};
    private static final String[] SS_METHODS = {
            "aes-256-gcm", "aes-128-gcm", "chacha20-poly1305",
            "xchacha20-poly1305", "2022-blake3-aes-128-gcm",
            "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305",
            "none", "plain"};
    private static final String[] FP_VALUES = {"", "chrome", "firefox",
            "safari", "ios", "android", "edge", "360", "qq", "random",
            "randomized"};
    private static final String[] FLOW_VALUES = {"", "xtls-rprx-vision",
            "xtls-rprx-vision-udp443"};
    private static final String[] SCY_VALUES = {"", "auto", "aes-128-gcm",
            "chacha20-poly1305", "none", "zero"};
    private static final String[] PKT_VALUES = {"", "xudp", "packetaddr",
            "none"};
    // 表单接管的 params 键 (规范名); 其余键进高级参数文本框原样保留。
    private static final String[] KNOWN_PARAM_KEYS = {
            "type", "security", "sni", "path", "host", "flow", "pbk", "sid",
            "fp", "alpn", "method", "mode", "extra", "serviceName",
            "authority", "headerType", "seed", "spx", "encryption",
            "packetEncoding", "aid", "scy", "ech", "pcs", "vcn"};
    // 导入链接里的别名键 -> 规范键, 保存时统一成规范名。
    private static final String[][] PARAM_ALIASES = {
            {"network", "type"}, {"serverName", "sni"}, {"peer", "sni"},
            {"fingerprint", "fp"}, {"publicKey", "pbk"},
            {"shortId", "sid"}, {"spiderX", "spx"},
            {"echConfigList", "ech"}, {"pinnedPeerCertSha256", "pcs"},
            {"verifyPeerCertByName", "vcn"}, {"alterId", "aid"},
            {"cipher", "scy"}};

    // Core versions baked in at build time.
    private static final String VER_TSUBASA = "tsubasa (" + Diagnostics.CORE_VERSION + ")";
    private static final String VER_XRAY_BUILTIN = "v26.12.22";
    private static final String VER_HEV = "hev-socks5-tunnel 2.21.0";
    // 直连 DNS 默认走阿里 DoH: IP 形式免引导解析, 路由规则指定 direct 出口。
    private static final String DEFAULT_DNS_DIRECT = "https://223.5.5.5/dns-query";
    // GitHub 家族外国黑名单 (与 Go 核心 foreignSuffixes 同口径):
    // 更新版 geosite:cn 带 github.com, 国内直连模式下 geosite:cn
    // 直连规则/DNS 会把 GitHub 拖直连。Xray 侧在 geosite:cn 前
    // 显式代理 + 代理 DNS 优先; 手动规则仍优先于它。
    private static final String[] GITHUB_SUFFIXES = {
            "github.com", "githubusercontent.com", "githubassets.com",
            "github.io", "github.dev", "github.blog"};

    private static String githubDomainJson() {
        StringBuilder sb = new StringBuilder();
        for (String s : GITHUB_SUFFIXES) {
            if (sb.length() > 0) sb.append(',');
            sb.append(JSONObject.quote("domain:" + s));
        }
        return sb.toString();
    }

    private SharedPreferences prefs;
    private volatile String lastNegotiationLog = "";
    private JSONArray nodes = new JSONArray();
    private int nodeSel = 0;

    private final View[] pages = new View[8];
    // home, nodes, log, settings, apps, xray cores, yamabiko cores, backup
    private FrameLayout pageContainer; // 只挂当前页, 隐藏页摘下不常驻
    private final Button[] tabBtns = new Button[4];
    private volatile int curTab = 0;
    private boolean backCallbackActive = false; // API 33+ 预测性返回回调已注册

    // home
    private TextView homeState, homeNode, homeNodeType, homeRule, homeTransport;
    private TextView speedView, lossView, recoveredView, rttView, rttLabel, homeDelayNote, homeLossNote;
    private TextView lossLabel, recoveredLabel;
    private LinearLayout pathsCard, pathsRows;
    private TextView pathsActiveLabel;
    private String lastPathsSig = null;
    private JSONArray cachedPathsArr = null;
    private volatile String cachedPathsSig = "";
    private Button toggleButton;
    private LinearLayout toggleBar;
    // nodes
    private LinearLayout nodeList;
    private boolean testingAll;
    // 节点长按拖动排序状态 (无上下按钮): 长按起拖, 松手落盘。
    private boolean nodeDragging;
    private int nodeDragFrom = -1;
    private int nodeDragTo = -1;
    private float nodeDragStartRawY;
    private float nodeDragLastRawY;
    private View nodeDragRow;
    private ScrollView nodeDragScroll;
    // log
    private TextView logView;
    private ScrollView logScroll;
    // settings
    private EditText dnsDirectInput, dnsProxyInput, portInput, fecTargetInput, manualRulesInput;
    private Button manualRulesSaveBtn;
    private TextView xrayEntrySub, yamaEntrySub;
    private LinearLayout xrayCoreList, yamaCoreList;
    private TextView xrayCoreStatus, yamaCoreStatus;
    private EditText xrayCustomUrl, yamaCustomUrl, gojniCustomUrl;
    private final List<String[]> xrayReleases = new ArrayList<>(); // tag, assetUrl, digest
    // TUN 集成核心 (.so) 与 SOCKS 核心分开存: 同一 release 两个资产独立选版。
    // 核心列表拉取防重入/防旧结果覆盖: 代次递增, 迟到线程结果作废。
    private Switch tunSwitch;
    private Switch smartDnsSwitch;
    private Switch bootSwitch;
    private Switch wakeLockSwitch;
    private Spinner ruleSpinner, appSpinner, logSpinner, ipv6Spinner, heartbeatSpinner, memSpinner;
    private TextView appEntrySummary, versionView, updateView, geodataView;
    private Button geodataBtn;
    private EditText webdavUrlInput, webdavUserInput, webdavPassInput;
    private TextView backupStatus;
    private volatile boolean backupBusy = false;
    private boolean geodataUpdating = false;
    // apps page
    private ListView appListView;
    private EditText appSearch;
    private Switch appEnableSwitch, appBypassSwitch;
    private boolean appModeSyncing;
    private final List<AppItem> allApps = new ArrayList<>();
    private final List<AppItem> shownApps = new ArrayList<>();
    // 分应用图标: 懒加载 + 小图 + LruCache (最近 64 个)。
    // 以前 loadAppsAsync 对全部已装应用 (含系统应用几百个)
    // 全尺寸预加载图标常驻 AppItem, 主进程 Native 堆涨到
    // 122MB; 显示只有 40dp, 现在滚动到哪加载哪, 合成一张
    // 显示尺寸小图进缓存, 常驻最多 64 张约几 MB。
    private static final LruCache<String, Bitmap> appIconCache =
            new LruCache<>(64);
    private static final Set<String> appIconLoading =
            Collections.synchronizedSet(new HashSet<>());
    private static final ExecutorService appIconPool =
            Executors.newFixedThreadPool(2);
    private final Set<String> checkedPkgs = new HashSet<>();
    // 白名单清到 0 挂起: 旧 TUN 继续跑, 等自动选中/勾回非空
    // 一轮切换; 5 秒仍为 0 才停 TUN 提示。避免 0->非空两轮
    // 杀-重建竞态 EPERM (名单 0 时 Android 语义是全应用进 VPN,
    // 自己 uid 规则翻转叠加旧规则未拆完)。
    private final Runnable emptyWhitelistHold = () -> {
        if (!CoreService.running) return;
        if (prefs.getInt("appMode", 0) != 1 || !checkedPkgs.isEmpty())
            return;
        LogBus.add("白名单为空已挂起 5 秒仍无选中应用, 停止 TUN");
        toast("白名单为空, 没有选中应用, 已停止");
        cancelAutoRestart();
        Intent i = new Intent(this, CoreService.class);
        i.setAction(CoreService.ACTION_STOP);
        startService(i);
        toggleButton.postDelayed(this::refreshHome, 500);
    };
    private AppAdapter appAdapter;

    private final Handler statusHandler = new Handler(Looper.getMainLooper());
    // control 轮询复用单线程, 不再每 3 秒 new Thread (线程创建/
    // 销毁与栈分配)。单线程也天然串行, 慢请求不堆积。
    private final java.util.concurrent.ExecutorService statusPool =
            java.util.concurrent.Executors.newSingleThreadExecutor(r -> {
                Thread t = new Thread(r, "status-poll");
                t.setDaemon(true);
                return t;
            });
    private long lastRx = -1, lastTx = -1, lastTime = 0;
    // 3812 速度口径: 隧道节点用官版 bytes_up/down 差分。
    private long lastTunUp = -1, lastTunDown = -1, lastTunTime = 0;
    // 第一秒速度: 缓存最近真值, tick 不许用 null 抹空; 首个
    // bytes 样本只做基线时靠 stats 未出数 700ms 快查算差分,
    // 第一秒内出真实速度, 不等 5 秒 tick/control 门控。
    private volatile String cachedSpeed = "↑--\n↓--";
    private volatile long cachedSpeedAt = 0;
    private volatile boolean speedWarmupScheduled = false;
    private volatile long speedWarmupLastAt = 0;
    // 隧道延迟只靠 control stats (tsubasa 恒集成 TUN 无 SOCKS
    // 监听, 不做 SOCKS 探针兜底)。
    private volatile boolean controlRttValid = false;
    // control 轮询: 稳态 5 秒; 主页 官方 stats 未出
    // 时 700ms 快查 (HomePollPolicy, 每段快查窗上限 15 秒防
    // 耗电), 出数回 5 秒, 中间显示缓存。
    private long lastControlPollAt = 0;
    private volatile boolean homeStatsShown = false;
    private volatile long fastEpisodeStartAt = 0;
    // control 在途去重: 第一秒补查/tick/连接补查叠加时只发
    // 一条, 其余只回填缓存并记 pending, 完成后再补一条。
    // 原无去重时单线程池串行排队, 每条最长 1.2 秒超时,
    // 新鲜值被旧请求堵住, 主页数字长时间空白/--。
    private volatile boolean controlInFlight = false;
    private volatile boolean controlPollPending = false;
    private volatile long cachedStatsAt = 0;
    // 主页丢包缓存时刻: 最近一次有效窗口数时刻。空闲保留
    // 显示不 --, 切节点/停止 resetStatsDisplay 清零。
    private volatile long cachedLossAt = 0;
    private volatile String cachedLoss = "--";
    private volatile String cachedRecovered = "--";
    private volatile long homeTrafficAt = 0;
    private volatile String cachedLossNote = "";
    private volatile String cachedRtt = "--";
    // 统计代次: 切节点/重启/停止时递增, 旧轮询线程结果作废,
    // 防旧会话统计覆盖新会话显示。
    private volatile int statsEpoch = 0;
    private int lastStatsPort = -1;
    private long lastSwitchDoneAt = 0;
    private long lastSwitchGen = 0;
    // 3867 official-only: per-path loss (out) and
    // loss_in (in) exactly as control provides them;
    // absent until measured (official Track). No
    // No graft counters: official fields only.
    private static double upLossOf(JSONObject pa) {
        return pa.has("loss") && !pa.isNull("loss")
                ? pa.optDouble("loss", Double.NaN) : Double.NaN;
    }
    private static double downLossOf(JSONObject pa) {
        return pa.has("loss_in") && !pa.isNull("loss_in")
                ? pa.optDouble("loss_in", Double.NaN) : Double.NaN;
    }
    static String pathLossText(JSONObject pa) {
        return LossFormulas.pathLossText(
                pa.has("loss") && !pa.isNull("loss"), upLossOf(pa),
                pa.has("loss_in") && !pa.isNull("loss_in"),
                downLossOf(pa));
    }
    private String lastStatusDiagKey = "";
    private long lastStatusDiagAt = 0;
    private long lastStatusDiagAnyAt = 0;
    // 配置变更自动重启: 多次改动合并成一次, 重启中再改则排队补一次。
    private boolean suppressAutoRestart = false;
    private boolean restartInProgress = false;
    private boolean restartQueued = false;
    // 配置签名去重 (latest-wins): 已生效/进行中/待执行/排队各一份。
    // 切换期间连点同一节点或点回正在切换的配置, 不再排第二轮
    // 同配置重启; 点到不同配置只保留最新一份, 完成后再补一轮。
    private String appliedConfigSig = "";
    private String inProgressConfigSig = "";
    private String pendingConfigSig = "";
    private String queuedConfigSig = "";
    private boolean pendingForceRestart = false;
    private String lastScheduleLogSig = "";
    private boolean pendingVpnRestart = false;
    // 待启动栈规格: 切换时新栈用备用端口/备用配置文件并行预启动,
    // 旧栈配置不被覆盖, 预启动失败可保留旧连接。
    private int specSet = 0;
    // 内部端口每次启动随机选空闲回环端口 (ControlPort 探测绑定),
    // 不写死: 分身空间/多实例共享网络命名空间, 固定口第二实例必撞。
    // 只有用户 SOCKS 口可填不变; 普通节点 TUN 关初次启动 Xray 直接
    // 占用户口 (对外 SOCKS), 其余内部口 (Xray 入站/v6 改写/control/
    // 切换备用) 全随机。
    private int specCoreSocksPort = 0;
    private int specXrayPort = 0;
    private int specV6Port = 0;
    private int specControlPort = 0;
    private boolean activityResumed = false;
    private final Runnable autoRestartRunnable = this::doAutoRestart;
    private final Runnable tickRunnable = this::tickLoop;
    // pending 补查: 在途请求完成后再查一份新鲜值; 执行时复核
    // 主页/前台, 后台或非主页直接丢弃不发请求。
    private final Runnable controlPendingPoll = () -> {
        if (curTab != 0 || !activityResumed) return;
        lastControlPollAt = 0; // 补查绕过间隔门控
        pollStatus();
    };

    private static class AppItem {
        String name, pkg;
        boolean system;
        // name 是否已取到真 label; 系统应用默认不取时为 false,
        // name 暂为包名, 开显示系统应用时再补取。
        boolean nameLoaded;
        long updateTime;
    }

    // 老用户直连 DNS 旧默认 223.5.5.5 一次性迁移到 DoH 新默认;
    // 标记置位后不再动, 用户之后手动改回 223.5.5.5 也不会被改走。
    // 填了其他值的不动。须在建设置页输入框前执行, 设置页能看到新值。
    private void migrateDnsDirectDefault() {
        if (prefs.getBoolean("dnsDirectDohMigrated", false)) return;
        SharedPreferences.Editor e = prefs.edit()
                .putBoolean("dnsDirectDohMigrated", true);
        if ("223.5.5.5".equals(prefs.getString("dnsDirect", null))) {
            e.putString("dnsDirect", DEFAULT_DNS_DIRECT);
        }
        e.apply();
    }

    // Xray 连接失败原因 (failed to dial 等) 只在 info 级日志里有,
    // 旧默认 warning 下普通节点断联看不到原因。一次性把旧默认
    // warning 迁到 info (逐连接噪声由 LogBus 聚合限流, 不刷屏);
    // 标记置位后不再动, 用户之后手动改回 warning 也不会被改走。
    private void migrateLogLevelDefault() {
        if (prefs.getBoolean("logLevelInfoMigrated", false)) return;
        SharedPreferences.Editor e = prefs.edit()
                .putBoolean("logLevelInfoMigrated", true);
        if (prefs.getInt("logLevel", 0) == 1) {
            e.putInt("logLevel", 0);
            LogBus.add("Xray 日志级别已改为 info (看连接失败原因, 逐连接噪声自动聚合; 设置里可改回)");
        }
        e.apply();
    }

    // 智能 DNS 默认改关: 老用户 prefs 里已存 true (旧默认开),
    // 一次性关掉; 标记置位后不再动, 用户之后手动打开不会被关走。
    private void migrateSmartDnsDefaultOff() {
        if (prefs.getBoolean("smartDnsOffMigrated", false)) return;
        prefs.edit().putBoolean("smartDnsOffMigrated", true)
                .putBoolean("smartDns", false).apply();
        LogBus.add("智能 DNS 已默认关闭 (设置→规则与分应用可手动打开)");
    }

    // 核心内存上限默认改为不限制。旧迁移曾把无存量值或
    // 旧默认写成 128MB, 且无法区分存量 128 是手动选择还是
    // 旧默认残留; 新标记首次出现时统一重置为 0(不限制)。
    // 标记置位后不再动, 之后手动选 128/256 会正常保留。
    // TunService 开机自启先于本页时那边也做同一迁移,
    // 两边谁先跑谁落盘。
    private void migrateMemLimitModes() {
        if (prefs.getBoolean("memLimitDefaultFreeMigrated", false)) return;
        prefs.edit()
                .putBoolean("memLimitNo64Migrated", true)
                .putBoolean("memLimitDefaultFreeMigrated", true)
                .putInt("memLimitMode", 0).apply();
        LogBus.add("核心内存上限已重置为不限制 "
                + "(旧默认残留清理, 设置里可重新选)");
    }

    // FEC target 不自动迁移: 存量值 (含用户手动设的 0.0005)
    // 原样保留, 不改用户设定参数; 无存量时默认 0.001。

    // 界面整体缩放系数: 设计宽 400dp 基准, 按实际屏宽等比
    // (边框圆角/描边/按钮/导航/字号一起缩放), 钳 0.88~1.12
    // 防极端屏宽压扁或撑爆; 系统字体缩放 fontScale 仍叠加生效。
    private static float uiScale = 1f;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        android.util.DisplayMetrics dm = getResources().getDisplayMetrics();
        float widthDp = dm.widthPixels / dm.density;
        uiScale = Math.max(0.88f, Math.min(1.12f, widthDp / 400f));
        prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        // 日志落盘恢复 (进程被杀后重开能看到断联前日志) + 上次进程
        // 退出原因 (OOM/被系统杀/崩溃)。须在建日志页前, 恢复的行
        // 才能进 rebuildLogView。
        LogBus.init(this);
        LogBus.add("[版本] TsuXray 0.2.1.0 (" + Diagnostics.INTERNAL_BUILD
                + " · 核心 " + Diagnostics.CORE_VERSION + ")");
        CoreService.logExitReasons(this, "App 启动");
        migrateLogLevelDefault();
        // geodata 基准时间: 首装/老用户升级首次运行记为当前,
        // 不立即下载 (内置还新), 15 天后才自动更新。
        if (prefs.getLong("geodataBaseAt", 0) == 0) {
            prefs.edit().putLong("geodataBaseAt",
                    System.currentTimeMillis()).apply();
        }
        migrateDnsDirectDefault();
        migrateSmartDnsDefaultOff();
        migrateMemLimitModes();
        applyThemeColors();
        migrateLegacyCore();
        // 下载核心能力门控 (更新 App 后旧选择自动失效也靠这里):
        // 选中的下载核心不具备新能力就切回内置并提示, 旧入口文件删除。
        enforceGojniCapability("App 启动", true);
        loadNodes();
        loadChecked();

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(BG);
        // 界面自适应: 系统栏 insets 垫进根布局, 手势条/三键导航/
        // 刘海机型底部导航不被系统栏压住裁切; 非全面屏 insets 为 0
        // 不影响原布局。不锁密度, 字体缩放走系统 sp。
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            int l, t, r, b;
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets bars = insets.getInsets(
                        WindowInsets.Type.systemBars()
                                | WindowInsets.Type.displayCutout());
                l = bars.left; t = bars.top; r = bars.right; b = bars.bottom;
            } else {
                l = insets.getSystemWindowInsetLeft();
                t = insets.getSystemWindowInsetTop();
                r = insets.getSystemWindowInsetRight();
                b = insets.getSystemWindowInsetBottom();
            }
            v.setPadding(l, t, r, b);
            return insets;
        });

        FrameLayout container = new FrameLayout(this);
        pageContainer = container;
        container.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        pages[0] = buildHomePage();
        pages[1] = buildNodesPage();
        pages[2] = buildLogPage();
        pages[3] = buildSettingsPage();
        pages[4] = buildAppsPage();
        pages[5] = buildXrayCorePage();
        pages[6] = buildYamabikoCorePage();
        pages[7] = buildBackupPage();
        // 隐藏页不挂载: gfxinfo 实测 8 页全挂 230 views/410kB render nodes,
        // 单帧中位 8ms。只挂初始页, showTab 换挂, 控件引用/状态/滚动位置保留。
        container.addView(pages[savedInstanceState == null ? 0
                : Math.max(0, Math.min(pages.length - 1,
                        savedInstanceState.getInt("tab", 0)))]);
        root.addView(container);

        // 启动/停止大按钮固定在主页底部, 选项卡上方, 只在主页显示
        toggleBar = new LinearLayout(this);
        toggleBar.setOrientation(LinearLayout.VERTICAL);
        toggleBar.setBackgroundColor(BG);
        toggleBar.setPadding(dp(20), dp(4), dp(20), dp(10));
        toggleButton = new Button(this);
        toggleButton.setTextSize(17 * uiScale);
        toggleButton.setTypeface(Typeface.DEFAULT_BOLD);
        toggleButton.setTextColor(Color.WHITE);
        toggleButton.setMinHeight(dp(50));
        toggleButton.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        // 无 elevation 阴影: 每帧阴影合成是单帧 8ms/GPU6-7ms 成本之一, 颜色边框不变
        toggleButton.setLetterSpacing(0.08f);
        toggleButton.setOnClickListener(v -> toggle());
        toggleBar.addView(toggleButton);
        root.addView(toggleBar);

        LinearLayout tabBar = new LinearLayout(this);
        tabBar.setOrientation(LinearLayout.HORIZONTAL);
        tabBar.setBackgroundColor(TABBG);
        tabBar.setPadding(dp(12), dp(4), dp(12), dp(6));
        // 无 elevation 阴影: 每帧阴影合成是单帧 8ms/GPU6-7ms 成本之一, 颜色边框不变
        String[] tabs = {"⌂\n主页", "⬢\n节点", "☰\n日志", "⚙\n设置"};
        for (int i = 0; i < 4; i++) {
            Button b = new Button(this);
            b.setText(tabs[i]);
            b.setTextSize(12 * uiScale);
            b.setLineSpacing(0, 1.15f);
            b.setAllCaps(false);
            b.setBackgroundColor(Color.TRANSPARENT);
            // 高度随字体缩放长, 不锁死 dp(52) 裁掉第二行
            b.setMinHeight(dp(52));
            b.setPadding(dp(2), dp(4), dp(2), dp(4));
            LinearLayout.LayoutParams tlp = new LinearLayout.LayoutParams(
                    0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
            tlp.leftMargin = dp(4); tlp.rightMargin = dp(4);
            b.setLayoutParams(tlp);
            final int idx = i;
            b.setOnClickListener(v -> showTab(idx));
            tabBtns[i] = b;
            tabBar.addView(b);
        }
        root.addView(tabBar);
        setContentView(root);
        showTab(savedInstanceState == null ? 0 : savedInstanceState.getInt("tab", 0));
        if (Build.VERSION.SDK_INT >= 33) registerBackCallback();
        refreshHome();
        rebuildNodeList();
        rebuildLogView();
        // 后台不做 UI append (日志在 LogBus 里, 回前台 onResume 重建);
        // 不再每条 refreshHome, 主页靠 1 秒 tick 刷新。
        LogBus.setListener(line -> {
            // 日志页不可见时连 UI 线程都不投递 (旧版每行 post 一个
            // runnable 到主线程再判 tab)。日志在 LogBus 里照常存,
            // 回日志页 showTab 时 rebuildLogView 全量补上, 不丢行。
            if (!activityResumed || curTab != 2) return;
            queueLogLine(line);
        });

        if (Build.VERSION.SDK_INT >= 33
                && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
                != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, 1);
        }
        maybeAutoCheckAppUpdate();
        // 智能 DNS: 首次启动后台生成 smart-domains.txt (geosite:cn),
        // 已有且不旧于 geosite.dat 时不重复生成。
        GeositeCn.ensureAsync(this);
        maybeAutoUpdateGeodata();
    }

    @Override
    protected void onSaveInstanceState(Bundle out) {
        super.onSaveInstanceState(out);
        out.putInt("tab", curTab);
    }

    // 系统返回: 子页 (4 分应用/5 Xray 核心/6 隧道核心/7 备份) 回设置,
    // 主标签页回主页, 主页不拦截走系统默认。弹窗由其自身窗口先处理。
    private boolean handleBack() {
        if (curTab >= 4) {
            showTab(3);
            return true;
        }
        if (curTab != 0) {
            showTab(0);
            return true;
        }
        return false;
    }

    @Override
    public void onBackPressed() {
        // API 33+ 已注册预测性返回回调时系统走回调, 这里不再处理防重复触发
        if (backCallbackActive) return;
        if (!handleBack()) super.onBackPressed();
    }

    @android.annotation.TargetApi(33)
    private void registerBackCallback() {
        try {
            OnBackInvokedCallback cb = () -> {
                if (!handleBack()) moveTaskToBack(true);
            };
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    OnBackInvokedDispatcher.PRIORITY_DEFAULT, cb);
            backCallbackActive = true;
        } catch (Exception ignored) {
            backCallbackActive = false; // 注册失败退回 onBackPressed
        }
    }

    // ---------- pages ----------

    private ScrollView scrollPage(LinearLayout inner) {
        inner.setOrientation(LinearLayout.VERTICAL);
        inner.setPadding(dp(20), dp(20), dp(20), dp(20));
        ScrollView sv = new ScrollView(this);
        // 不设背景 (根布局已有 BG, 重复全屏背景是 overdraw);
        // 关滚动条/边缘发光: 淡出动画是突发帧来源, 滚动功能不变。
        sv.setVerticalScrollBarEnabled(false);
        sv.setHorizontalScrollBarEnabled(false);
        sv.setOverScrollMode(View.OVER_SCROLL_NEVER);
        sv.addView(inner);
        sv.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        return sv;
    }

    private View buildHomePage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);
        page.setPadding(dp(16), dp(10), dp(16), dp(6));
        page.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        LinearLayout headRow = new LinearLayout(this);
        headRow.setOrientation(LinearLayout.HORIZONTAL);
        headRow.setGravity(Gravity.CENTER_VERTICAL);
        headRow.setPadding(dp(4), 0, dp(4), dp(8));
        TextView title = text("TsuXray", 22, TXT, true);
        title.setLetterSpacing(-0.01f);
        title.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        headRow.addView(title);
        TextView sub = text("抗丢包隧道 · 智能分流", 11, SUB, false);
        headRow.addView(sub);
        page.addView(headRow);
        TextView coreNote = text("核心 " + Diagnostics.CORE_VERSION + "，服务端请同步升级到 " + Diagnostics.CORE_VERSION + "（313.43 及以前服务端有密码者可使其停机；旧服务端可连但速度/新功能需两端同升）", 12, ACCENT, true);
        coreNote.setPadding(dp(4), 0, dp(4), dp(10));
        coreNote.setLineSpacing(0, 1.15f);
        page.addView(coreNote);

        LinearLayout stateCard = new LinearLayout(this);
        stateCard.setOrientation(LinearLayout.VERTICAL);
        stateCard.setBackground(rounded(CARD, dp(20)));
        // 无 elevation 阴影: 每帧阴影合成是单帧 8ms/GPU6-7ms 成本之一, 颜色边框不变
        stateCard.setPadding(dp(16), dp(12), dp(16), dp(12));
        LinearLayout.LayoutParams sclp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        sclp.bottomMargin = dp(8);
        stateCard.setLayoutParams(sclp);
        page.addView(stateCard);
        homeState = text("未连接", 22, SUB, true);
        stateCard.addView(homeState);
        homeNode = text("", 15, TXT, true);
        homeNode.setPadding(0, dp(4), 0, 0);
        stateCard.addView(homeNode);
        homeNodeType = text("", 12, ACCENT, true);
        homeNodeType.setBackground(rounded(CHIPBG, dp(999)));
        homeNodeType.setPadding(dp(10), dp(3), dp(10), dp(3));
        LinearLayout.LayoutParams chipLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        chipLp.topMargin = dp(6);
        homeNodeType.setLayoutParams(chipLp);
        stateCard.addView(homeNodeType);
        LinearLayout ruleRow = new LinearLayout(this);
        ruleRow.setOrientation(LinearLayout.HORIZONTAL);
        ruleRow.setGravity(Gravity.CENTER_VERTICAL);
        ruleRow.setPadding(dp(2), dp(6), 0, 0);
        homeRule = text("", 12, SUB, false);
        homeRule.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        ruleRow.addView(homeRule);
        homeTransport = text("", 12, GOOD, true);
        ruleRow.addView(homeTransport);
        stateCard.addView(ruleRow);
        Button switchBtn = new Button(this);
        switchBtn.setText("切换节点");
        switchBtn.setTextSize(14 * uiScale);
        switchBtn.setTextColor(TXT);
        switchBtn.setBackground(rippleBg(FIELD, dp(16)));
        switchBtn.setTextColor(ACCENT);
        switchBtn.setTypeface(Typeface.DEFAULT_BOLD);
        switchBtn.setMinHeight(dp(40));
        switchBtn.setPadding(dp(12), dp(6), dp(12), dp(6));
        LinearLayout.LayoutParams swlp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        swlp.topMargin = dp(8);
        switchBtn.setLayoutParams(swlp);
        switchBtn.setOnClickListener(v -> showNodePicker());
        stateCard.addView(switchBtn);
        // 10秒监控默认隐藏: 连点首页标题5次显示; 只存实例状态
        // 不落盘, 下次打开 App 依旧隐藏。
        final Button monitorBtn = new Button(this);
        monitorBtn.setText("10秒监控 · " + Diagnostics.INTERNAL_BUILD);
        monitorBtn.setTextSize(14 * uiScale);
        monitorBtn.setBackground(rippleBg(FIELD, dp(16)));
        monitorBtn.setTextColor(ACCENT);
        monitorBtn.setTypeface(Typeface.DEFAULT_BOLD);
        monitorBtn.setMinHeight(dp(40));
        monitorBtn.setPadding(dp(12), dp(6), dp(12), dp(6));
        LinearLayout.LayoutParams monlp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        monlp.topMargin = dp(8);
        monitorBtn.setLayoutParams(monlp);
        monitorBtn.setOnClickListener(v -> runMonitor(monitorBtn));
        monitorBtn.setVisibility(View.GONE);
        stateCard.addView(monitorBtn);
        final int[] titleTaps = {0};
        final long[] lastTitleTap = {0};
        title.setOnClickListener(v -> {
            long now = android.os.SystemClock.uptimeMillis();
            if (now - lastTitleTap[0] > 2000) titleTaps[0] = 0;
            lastTitleTap[0] = now;
            if (++titleTaps[0] >= 5) {
                titleTaps[0] = 0;
                monitorBtn.setVisibility(View.VISIBLE);
            }
        });
        stateCard.setOnClickListener(v -> showNodePicker());

        LinearLayout stats = new LinearLayout(this);
        stats.setOrientation(LinearLayout.HORIZONTAL);
        speedView = statCell(stats, "速度 MB/s", "↑--\n↓--", null);
        // 速度上下两行: 关单行/截断, 最多两行, 其余格不动。
        speedView.setSingleLine(false);
        speedView.setMaxLines(2);
        speedView.setEllipsize(null);
        speedView.setTextSize(10 * uiScale); // 两行初始字号同 setSpeedText 首档, 首刷前也不裁 ↓
        // 3867 official Line figures: 入站丢包
        // (loss_pct) and 已修复 (recovered / delivered).
        TextView[] lossLabelOut = new TextView[1];
        lossView = statCell(stats, "入站丢包", "--", lossLabelOut);
        lossLabel = lossLabelOut[0];
        TextView[] recoveredLabelOut = new TextView[1];
        recoveredView = statCell(stats, "已修复", "--", recoveredLabelOut);
        // One line "recovered/delivered", same 14sp as the
        // other stat cells; setRecoveredText shrinks only
        // for long counts so it never wraps or crops.
        recoveredView.setSingleLine(true);
        recoveredView.setMaxLines(1);
        recoveredView.setEllipsize(null);
        recoveredLabel = recoveredLabelOut[0];
        TextView[] rttLabelOut = new TextView[1];
        rttView = statCell(stats, "延迟", "--", rttLabelOut);
        rttLabel = rttLabelOut[0];
        LinearLayout.LayoutParams stlp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        stlp.bottomMargin = dp(4);
        stats.setLayoutParams(stlp);
        page.addView(stats);

        homeLossNote = text("", 11, SUB, false);
        homeLossNote.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        homeLossNote.setSingleLine(true);
        homeLossNote.setEllipsize(android.text.TextUtils.TruncateAt.END);
        // 不用 AutoSize 字号 (正式版禁用, 面板线已关闭):
        // 固定字号, 窄屏靠单行省略号不撑框。
        homeLossNote.setGravity(Gravity.CENTER);
        homeLossNote.setPadding(dp(4), 0, dp(4), dp(6));
        homeLossNote.setVisibility(View.GONE);
        page.addView(homeLossNote);

        // 多路径轨道卡: control paths 数组驱动, 无 paths 时整卡隐藏。
        pathsCard = new LinearLayout(this);
        pathsCard.setOrientation(LinearLayout.VERTICAL);
        pathsCard.setBackground(rounded(CARD, dp(24)));
        // 无 elevation 阴影: 每帧阴影合成是单帧 8ms/GPU6-7ms 成本之一, 颜色边框不变
        pathsCard.setPadding(dp(14), dp(10), dp(14), dp(10));
        LinearLayout.LayoutParams pclp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        pclp.leftMargin = dp(4);
        pclp.rightMargin = dp(4);
        pclp.bottomMargin = dp(6);
        pathsCard.setLayoutParams(pclp);
        LinearLayout pathsHead = new LinearLayout(this);
        pathsHead.setOrientation(LinearLayout.HORIZONTAL);
        pathsHead.setGravity(Gravity.CENTER_VERTICAL);
        TextView pathsTitle = text("多路径", 13, TXT, true);
        pathsTitle.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        pathsHead.addView(pathsTitle);
        pathsActiveLabel = text("", 11, SUB, false);
        pathsHead.addView(pathsActiveLabel);
        pathsCard.addView(pathsHead);
        TextView pathsNote = text("每轨丢包 ↑出 ↓入 % (官方 loss / loss_in)", 10, SUB, false);
        pathsNote.setPadding(0, dp(1), 0, dp(2));
        pathsCard.addView(pathsNote);
        pathsRows = new LinearLayout(this);
        pathsRows.setOrientation(LinearLayout.VERTICAL);
        pathsCard.addView(pathsRows);
        pathsCard.setVisibility(View.GONE);
        page.addView(pathsCard);

        homeDelayNote = text("", 11, SUB, false);
        homeDelayNote.setSingleLine(true);
        homeDelayNote.setEllipsize(android.text.TextUtils.TruncateAt.END);
        homeDelayNote.setPadding(dp(4), 0, dp(4), 0);
        page.addView(homeDelayNote);
        // 主页可滚动: 大字体/小屏/多路径卡展开时内容滚动不裁切,
        // 断开按钮仍固定在 toggleBar。fillViewport 让内容不足一屏
        // 时仍铺满, 原一屏观感不变。
        ScrollView homeScroll = new ScrollView(this);
        homeScroll.setVerticalScrollBarEnabled(false);
        homeScroll.setHorizontalScrollBarEnabled(false);
        homeScroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
        homeScroll.setFillViewport(true);
        homeScroll.addView(page);
        homeScroll.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT));
        return homeScroll;
    }

    private volatile boolean monitoring = false;

    private void runMonitor(Button btn) {
        if (monitoring) return;
        monitoring = true;
        btn.setEnabled(false);
        btn.setText("监控中10秒... · " + Diagnostics.INTERNAL_BUILD);
        LogBus.add("[监控] 内部版本" + Diagnostics.INTERNAL_BUILD
                + " 开始: App主进程 + :tun核心进程 同采10秒");
        try {
            Intent i = new Intent(TunService.ACTION_MONITOR);
            i.setClass(this, TunService.class);
            startService(i);
        } catch (Exception e) {
            LogBus.add("[监控] :tun监控启动失败: " + e);
        }
        Thread t = new Thread(() -> {
            java.util.Map<String, long[]> traffic0 = Diagnostics.tunTraffic();
            for (String line : Diagnostics.sampleProcess(
                    "App主进程面板", Process.myPid(), 10)) {
                LogBus.add(line);
            }
            java.util.Map<String, long[]> traffic1 = Diagnostics.tunTraffic();
            String bestName = "";
            long bestRx = -1, bestRxP = 0, bestTx = 0, bestTxP = 0;
            for (java.util.Map.Entry<String, long[]> e : traffic1.entrySet()) {
                long[] before = traffic0.getOrDefault(e.getKey(), new long[4]);
                long rx = e.getValue()[0] - before[0];
                if (rx > bestRx) {
                    bestName = e.getKey(); bestRx = rx;
                    bestRxP = e.getValue()[1] - before[1];
                    bestTx = e.getValue()[2] - before[2];
                    bestTxP = e.getValue()[3] - before[3];
                }
            }
            if (bestName.isEmpty()) {
                LogBus.add("[监控] tun流量: /proc/net/dev未暴露tun接口");
            } else {
                LogBus.add("[监控] tun流量 " + bestName + " 下行 "
                        + Diagnostics.mib(bestRx) + "/" + bestRxP + "包 上行 "
                        + Diagnostics.mib(bestTx) + "/" + bestTxP + "包");
            }
            LogBus.add("[监控] 对比: 空闲目标1-3%单核; 下载对比2130约29.6Mbps/49.2%/0.139");
            runOnUiThread(() -> {
                monitoring = false;
                btn.setEnabled(true);
                btn.setText("10秒监控 · " + Diagnostics.INTERNAL_BUILD);
            });
        }, "tsu-ui-monitor");
        t.setDaemon(true);
        t.start();
    }

    // 主页四格统一排版: 等宽 (weight 1) 等高, 同圆角同底色
    // 同间距, 数值在上等宽字体居中, 标签小字在下同字号
    // (速度描述放下方, 四格统一标签在下才对齐)。
    // 高度是 3150 以前的矮长方形 (圆角 20, 不加大边框):
    // 上下内边距 4dp + 数值区 30dp + 标签, 总高与改前相同
    // (内边距让出 2dp 给数值区), 速度 ↑↓ 两行完整显示
    // 不裁切: 10sp + 行距 0.9 倍, 两行约 22dp, 系统字体
    // 放大与 uiScale 叠加也留有余量 (改前 11.5sp 两行贴满
    // 28dp, ↓ 行被裁)。
    private TextView statCell(LinearLayout parent, String label, String value,
                              TextView[] labelOut) {
        LinearLayout cell = new LinearLayout(this);
        cell.setOrientation(LinearLayout.VERTICAL);
        cell.setGravity(Gravity.CENTER_HORIZONTAL);
        cell.setBackground(rounded(CARD, dp(20)));
        // statCell 无阴影 (见 stateCard 注)
        cell.setPadding(dp(4), dp(4), dp(4), dp(4));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.MATCH_PARENT, 1f);
        lp.leftMargin = dp(4);
        lp.rightMargin = dp(4);
        cell.setLayoutParams(lp);
        TextView l = text(label, 10, SUB, false);
        l.setSingleLine(true);
        l.setGravity(Gravity.CENTER);
        l.setLetterSpacing(0.04f);
        l.setIncludeFontPadding(false);
        LinearLayout.LayoutParams llp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        llp.topMargin = dp(1);
        l.setLayoutParams(llp);
        TextView v = text(value, 14, GOOD, true);
        // 固定满宽: 每秒速度/延迟文字变化只重绘本格, 不再因
        // WRAP_CONTENT 宽度变化触发整页 measure/relayout。
        // 数值区四格同高固定 30dp: 速度 ↑↓ 两行 (10sp, 行距
        // 0.9) 与单行数值 (14sp) 都在同一高度内垂直居中,
        // 总高与基线对齐, 位数变化不撑框不跳动。
        LinearLayout.LayoutParams vlp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(30));
        v.setLayoutParams(vlp);
        v.setGravity(Gravity.CENTER);
        v.setTypeface(Typeface.MONOSPACE);
        v.setSingleLine(true);
        v.setLineSpacing(0f, 0.9f);
        v.setIncludeFontPadding(false);
        // 不用 AutoSize (每秒文本变化重测字号+可能整页 relayout);
        // 速度格超长数字由 setSpeedText 按长度分档字号防截断。
        cell.addView(v);
        cell.addView(l);
        if (labelOut != null) labelOut[0] = l;
        parent.addView(cell);
        return v;
    }


    private View buildNodesPage() {
        LinearLayout page = new LinearLayout(this);
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        head.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        TextView t = text("节点", 26, TXT, true);
        t.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        head.addView(t);
        Button menuBtn = new Button(this);
        menuBtn.setText("⋮");
        menuBtn.setTextSize(24 * uiScale);
        menuBtn.setTextColor(TXT);
        menuBtn.setBackground(rippleBg(FIELD, dp(16)));
        menuBtn.setLayoutParams(new LinearLayout.LayoutParams(dp(48), dp(48)));
        menuBtn.setOnClickListener(v -> showThemedMenu(v,
                new String[]{"粘贴导入", "剪贴板导入", "订阅导入",
                        "手动添加", "测全部延迟", "导出全部节点"}, -1, pick -> {
                    switch (pick) {
                        case 0: importLinkDialog(); break;
                        case 1: importFromClipboard(); break;
                        case 2: subscriptionDialog(); break;
                        case 3: editNodeDialog(-1); break;
                        case 4: testAllDelays(); break;
                        case 5: exportAllNodes(); break;
                    }
                }));
        head.addView(menuBtn);
        head.setPadding(0, 0, 0, dp(12));
        page.addView(head);

        nodeList = new LinearLayout(this);
        nodeList.setOrientation(LinearLayout.VERTICAL);
        page.addView(nodeList);

        TextView note = text("点选节点 · 点延迟测速 · 长按拖动排序 · ⋮ 更多操作",
                12, SUB, false);
        note.setPadding(dp(4), dp(2), dp(4), dp(12));
        page.addView(note);
        return scrollPage(page);
    }

    private View buildLogPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);
        page.setPadding(dp(16), dp(16), dp(16), dp(16));
        page.setBackgroundColor(BG);
        // 标题与三按钮同一行, 按钮用紧凑小尺寸 (用户看过
        // 原版大胶囊截图后定: 用小的, 靠右方便右手)。
        // 防误点清空: 清空与复制之间略拉开间距, 清空文字
        // 弱化一档 (SUB), 不加确认弹窗。
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        head.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        TextView t = text("日志", 26, TXT, true);
        t.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        head.addView(t);
        Button copy = smallButton("全部复制");
        copy.setOnClickListener(v -> {
            StringBuilder sb = new StringBuilder();
            for (String line : LogBus.snapshot()) sb.append(line).append('\n');
            String all = sb.length() > 0 ? sb.toString()
                    : logView.getText().toString();
            if (all.trim().isEmpty()) {
                toast("日志为空");
                return;
            }
            ClipboardManager cm = (ClipboardManager)
                    getSystemService(Context.CLIPBOARD_SERVICE);
            cm.setPrimaryClip(ClipData.newPlainText("tsubasa-log", all));
            toast("已复制全部日志");
        });
        Button export = smallButton("导出");
        export.setOnClickListener(v -> exportLog(v));
        Button clear = smallButton("清空");
        clear.setOnClickListener(v -> {
            LogBus.clear();
            logView.setText("");
        });
        // 按钮顺序: 清空最左, 然后全部复制、导出。紧凑尺寸:
        // 等高 40dp、字号 13 随 uiScale、左右内边距 14dp、
        // 系统默认最小宽高清零, 基线与标题居中对齐。
        // 间距: 清空与复制 10dp (略大防误点, 用户嫌 20dp
        // 太大拉小), 复制与导出 6dp, 接近均匀。
        clear.setTextColor(SUB);
        Button[] btns = {clear, copy, export};
        int[] gaps = {0, 10, 6};
        for (int i = 0; i < btns.length; i++) {
            Button b = btns[i];
            b.setTextSize(13 * uiScale);
            b.setMinWidth(0);
            b.setMinimumWidth(0);
            b.setMinHeight(0);
            b.setMinimumHeight(0);
            b.setIncludeFontPadding(false);
            b.setGravity(Gravity.CENTER);
            b.setPadding(dp(14), 0, dp(14), 0);
            LinearLayout.LayoutParams blp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT, dp(40));
            blp.leftMargin = dp(gaps[i]);
            b.setLayoutParams(blp);
            head.addView(b);
        }
        head.setPadding(0, 0, 0, dp(10));
        page.addView(head);
        logView = new TextView(this);
        logView.setTextSize(11 * uiScale);
        logView.setTypeface(Typeface.MONOSPACE);
        logView.setTextColor(LOGTXT);
        logView.setTextIsSelectable(true);
        logScroll = new ScrollView(this);
        logScroll.setBackground(rounded(CARD, dp(24)));
        logScroll.setVerticalScrollBarEnabled(false);
        logScroll.setHorizontalScrollBarEnabled(false);
        logScroll.setOverScrollMode(View.OVER_SCROLL_NEVER);
        logScroll.setPadding(dp(12), dp(10), dp(12), dp(10));
        logScroll.addView(logView);
        logScroll.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        page.addView(logScroll);
        page.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        return page;
    }

    // 日志导出两种方式: 保存到文件 (用户选位置, 分身里分享
    // 不到时用这个) 或系统分享发送。内容一致, 都是完整日志
    // (落盘文件优先, 见 LogBus.exportText) 带版本头。
    private void exportLog(View anchor) {
        // 与节点页 ⋮ 菜单同一造型: 圆角卡片 + 主题色,
        // 不用系统样式选择框。
        // 弹窗收窄 (168dp 刚好容纳五字); 两项文字左对齐
        // 彼此对齐, 文字块整体在弹窗内居中 (不是每行各自
        // 文字居中), 用户 23:06 定。
        showThemedMenu(anchor, new String[]{"保存到文件", "分享发送"},
                -1, 168, true, pick -> {
                    if (pick == 0) saveLogLocal();
                    else shareLog();
                });
    }

    private void saveLogLocal() {
        Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT);
        i.setType("text/plain");
        i.addCategory(Intent.CATEGORY_OPENABLE);
        i.putExtra(Intent.EXTRA_TITLE, "tsuxray-log-"
                + new SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US)
                        .format(new Date()) + ".txt");
        try {
            startActivityForResult(i, 22);
        } catch (Exception e) {
            toast("打不开文件选择器: " + e.getMessage());
        }
    }

    private void writeLogLocal(Uri uri) {
        new Thread(() -> {
            try {
                String text = LogBus.exportText();
                if (text.trim().isEmpty()) {
                    runOnUiThread(() -> toast("日志为空"));
                    return;
                }
                String stamp = new SimpleDateFormat(
                        "yyyyMMdd-HHmmss", Locale.US).format(new Date());
                String header = "TsuXray 日志导出 " + stamp
                        + " 版本 " + currentVersionName() + "\n";
                try (OutputStream os = getContentResolver()
                        .openOutputStream(uri, "wt")) {
                    if (os == null) throw new Exception("无法打开目标文件");
                    os.write(header.getBytes(StandardCharsets.UTF_8));
                    os.write(text.getBytes(StandardCharsets.UTF_8));
                }
                runOnUiThread(() -> toast("日志已保存"));
            } catch (Exception e) {
                runOnUiThread(() -> toast("保存失败: " + e.getMessage()));
            }
        }, "log-save").start();
    }

    // 分享发送: 写 cacheDir/log-exports/ 带时间文件, 经系统
    // 分享发送。旧导出文件只留最新一份, 防缓存堆积。
    private void shareLog() {
        new Thread(() -> {
            try {
                String text = LogBus.exportText();
                if (text.trim().isEmpty()) {
                    runOnUiThread(() -> toast("日志为空"));
                    return;
                }
                String stamp = new SimpleDateFormat(
                        "yyyyMMdd-HHmmss", Locale.US).format(new Date());
                String name = "tsuxray-log-" + stamp + ".txt";
                File dir = new File(getCacheDir(),
                        LogExportProvider.EXPORT_DIR);
                if (!dir.exists() && !dir.mkdirs()) {
                    throw new Exception("无法创建导出目录");
                }
                File[] olds = dir.listFiles();
                if (olds != null) {
                    for (File old : olds) {
                        if (!old.getName().equals(name)) old.delete();
                    }
                }
                File f = new File(dir, name);
                String header = "TsuXray 日志导出 " + stamp
                        + " 版本 " + currentVersionName() + "\n";
                try (FileOutputStream out = new FileOutputStream(f)) {
                    out.write(header.getBytes(StandardCharsets.UTF_8));
                    out.write(text.getBytes(StandardCharsets.UTF_8));
                }
                Uri uri = Uri.parse("content://"
                        + LogExportProvider.AUTHORITY + "/" + name);
                Intent send = new Intent(Intent.ACTION_SEND);
                send.setType("text/plain");
                send.putExtra(Intent.EXTRA_STREAM, uri);
                send.putExtra(Intent.EXTRA_SUBJECT, name);
                send.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
                runOnUiThread(() -> {
                    try {
                        startActivity(Intent.createChooser(
                                send, "导出日志"));
                    } catch (Exception e) {
                        toast("打不开分享: " + e.getMessage());
                    }
                });
            } catch (Exception e) {
                runOnUiThread(() -> toast("导出失败: " + e.getMessage()));
            }
        }, "log-export").start();
    }

    private View buildSettingsPage() {
        LinearLayout page = new LinearLayout(this);
        page.addView(text("设置", 26, TXT, true));
        LinearLayout spacer = new LinearLayout(this);
        spacer.setLayoutParams(new LinearLayout.LayoutParams(1, dp(12)));
        page.addView(spacer);

        LinearLayout themeCard = card(page, "外观");
        themeCard.addView(label("日间/夜间模式"));
        Spinner themeSpinner = spinner(THEME_MODES, prefs.getInt("themeMode", 0));
        themeCard.addView(themeSpinner);
        themeSpinner.setOnItemSelectedListener(new ThemeSpinnerListener(this));

        LinearLayout dnsCard = card(page, "DNS");
        dnsCard.addView(label("直连 DNS (DoH 地址或 IP)"));
        dnsDirectInput = input(prefs.getString("dnsDirect", DEFAULT_DNS_DIRECT),
                DEFAULT_DNS_DIRECT);
        dnsCard.addView(dnsDirectInput);
        dnsCard.addView(label("代理 DNS (DoH 地址或 IP)"));
        dnsProxyInput = input(prefs.getString("dnsProxy", "https://1.1.1.1/dns-query"),
                "https://1.1.1.1/dns-query");
        dnsCard.addView(dnsProxyInput);
        TextView dnsNote = text("注意: 上面两个 DNS 只对普通节点 "
                + "(Xray) 生效; tsubasa 集成模式不生效 (集成核心 "
                + "DNS 由核心 steering 与下发解析器决定), "
                + "改这里不会重启集成核心。",
                12, SUB, false);
        dnsNote.setPadding(0, dp(4), 0, 0);
        dnsCard.addView(dnsNote);

        LinearLayout ruleCard = card(page, "规则与分应用");
        TextView priorityNote = text("分流优先级 (从高到低, 高的命中就不看低的):\n"
                + "① 手动规则 (下面输入的 direct/proxy/block, 双核心生效)\n"
                + "② 规则模式三档 (国内直连 / 全局代理 / 全局直连)\n"
                + "③ 智能判断 (智能 DNS, 只在国内直连档兜底分类)\n"
                + "三者不叠加: 手动规则写了就按手动走, 没写的才看三档, "
                + "三档国内直连时没分清的才靠智能判断。全局代理/全局直连下智能判断不参与, "
                + "但手动规则照样优先 (如全局代理下 direct 规则仍直连)。",
                12, SUB, false);
        priorityNote.setPadding(0, dp(2), 0, dp(6));
        ruleCard.addView(priorityNote);
        tunSwitch = switchRow(ruleCard, "TUN 全局模式 (只影响 Xray 普通节点, tsubasa 节点始终 TUN 网关)",
                prefs.getBoolean("tun", true));
        ruleCard.addView(label("规则模式 (优先级 ②, 三档选一)"));
        ruleSpinner = spinner(RULE_MODES, prefs.getInt("ruleMode", 0));
        ruleCard.addView(ruleSpinner);
        ruleCard.addView(label("IPv6"));
        ipv6Spinner = spinner(IPV6_MODES, ipv6ModePref());
        ruleCard.addView(ipv6Spinner);
        TextView ipv6Note = text("集成模式自动与禁止同为 "
                + "route.ipv6=block; 区别只在普通节点全局直连时 "
                + "(禁止仍拒字面 IPv6, 自动放行物理直连)。"
                + "direct 不在三档内, 只能在节点高级参数写 "
                + "route.ipv6=direct, 启动日志会显示实际生效值与来源。"
                + "全局直连+集成时 IPv6 走物理直连, block 拦截不成立。"
                + "纯 IPv6 服务端 (无 IPv4 出口) 逼回 IPv4 后, "
                + "IPv4 目的地经服务端可能不可达, 需服务端 "
                + "NAT64/DNS64 或允许档走隧道 IPv6; 不自动改档位, "
                + "可在节点编辑标记纯 IPv6 (标记后强制 tunnel, "
                + "纯 IPv4 站仍打不开)。",
                12, SUB, false);
        ipv6Note.setPadding(0, dp(4), 0, dp(4));
        ruleCard.addView(ipv6Note);
        smartDnsSwitch = switchRow(ruleCard,
                "智能判断 / 智能 DNS (默认关, 连接失败请关闭此项; 优先级 ③ 最低, 只在国内直连档兜底: 国内域名国内解析、未知域名隧道探针分类)",
                prefs.getBoolean("smartDns", false));
        ruleCard.addView(label("手动分流规则 (优先级 ① 最高, 每行一条, 双核心生效)"));
        manualRulesInput = input(prefs.getString("manualRules", ""),
                "direct example.com\nproxy google.com\nblock ads.example.com\ndirect 203.0.113.0/24");
        manualRulesInput.setSingleLine(false);
        manualRulesInput.setMinLines(3);
        manualRulesInput.setGravity(Gravity.TOP | Gravity.START);
        manualRulesInput.setTextSize(13 * uiScale);
        ruleCard.addView(manualRulesInput);
        // 规则只点保存按钮才落盘生效: 不自动保存, 粘贴/编辑中途
        // 失焦不触发保存/重启弹窗打断复制粘贴。
        manualRulesSaveBtn = smallButton("保存规则");
        manualRulesSaveBtn.setOnClickListener(v -> saveManualRules());
        ruleCard.addView(manualRulesSaveBtn);
        manualRulesInput.addTextChangedListener(new TextWatcher() {
            @Override public void beforeTextChanged(CharSequence s, int a, int b, int c) {}
            @Override public void onTextChanged(CharSequence s, int a, int b, int c) {}
            @Override public void afterTextChanged(Editable s) {
                refreshManualRulesSaveBtn();
            }
        });
        refreshManualRulesSaveBtn();
        TextView manualNote = text("改完点「保存规则」才生效, 未保存不自动存。"
                + "格式: direct/proxy/block + 域名(含子域)或 IP/CIDR, "
                + "也认直连/代理/拦截与官方 suffix,域名,direct / cidr,网段,block 写法; "
                + "# 开头是注释。域名规则靠 DNS 学习地址, DoH/DoT 解析的域名只能按 IP 规则命中。",
                12, SUB, false);
        manualNote.setPadding(0, dp(2), 0, 0);
        ruleCard.addView(manualNote);
        Button appEntry = new Button(this);
        appEntry.setTextColor(TXT);
        appEntry.setBackground(rounded(FIELD, dp(16)));
        appEntry.setGravity(Gravity.START | Gravity.CENTER_VERTICAL);
        appEntry.setPadding(dp(14), dp(12), dp(14), dp(12));
        LinearLayout.LayoutParams aelp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        aelp.topMargin = dp(12);
        appEntry.setLayoutParams(aelp);
        appEntrySummary = new TextView(this); // text set in refreshAppEntry via button
        appEntry.setOnClickListener(v -> {
            saveSettings();
            showAppsPage();
        });
        ruleCard.addView(appEntry);
        appEntry.setTag("appEntry");
        this.appEntryBtn = appEntry;

        LinearLayout coreCard = card(page, "核心");
        coreCard.addView(label("SOCKS 端口"));
        portInput = input(prefs.getString("port", "1080"), "1080");
        portInput.setInputType(InputType.TYPE_CLASS_NUMBER);
        coreCard.addView(portInput);
        coreCard.addView(label("Xray 日志级别"));
        logSpinner = spinner(LOG_LEVELS, prefs.getInt("logLevel", 0));
        coreCard.addView(logSpinner);
        coreCard.addView(label("心跳间隔 (TUN 判活, 省电档待机唤醒少)"));
        heartbeatSpinner = spinner(HEARTBEAT_MODES,
                prefs.getInt("heartbeatMode", 0));
        coreCard.addView(heartbeatSpinner);
        coreCard.addView(label("核心内存上限 (防爆内存, 低内存设备可选 128MB; 改后自动重连生效)"));
        memSpinner = spinner(MEM_LIMIT_MODES,
                prefs.getInt("memLimitMode", 0));
        coreCard.addView(memSpinner);
        coreCard.addView(label("FEC 残余丢包目标 · 全局默认 (默认 0.001 均衡, "
                + "0.0005 强力, 0.0001 极致; 越小补越多、越费流量; "
                + "节点里可单独覆盖; 只对 312 及以前服务端, "
                + "313 服务端新 FEC 不吃此参数)"));
        fecTargetInput = input(prefs.getString("fecTarget", "0.001"), "0.001");
        fecTargetInput.setInputType(InputType.TYPE_CLASS_NUMBER
                | InputType.TYPE_NUMBER_FLAG_DECIMAL);
        coreCard.addView(fecTargetInput);
        Button battery = smallButton("忽略电池优化");
        battery.setOnClickListener(v -> requestIgnoreBattery());
        coreCard.addView(battery);
        wakeLockSwitch = switchRow(coreCard,
                "常驻 WakeLock (:tun 熄屏保活防冻结, 费电; 默认关)",
                prefs.getBoolean("residentWakeLock", false));
        bootSwitch = switchRow(coreCard, "开机自启 (默认关, 需上次运行中关机)",
                prefs.getBoolean("bootStart", false));
        TextView bootNote = text("开机自启还需在系统里给 TsuXray 开自启动/后台无限制;"
                + "VPN 未授权时无法后台拉起。", 12, SUB, false);
        bootNote.setPadding(0, dp(4), 0, 0);
        coreCard.addView(bootNote);

        LinearLayout verCard = card(page, "核心管理");
        versionView = text("", 13, TXT, false);
        versionView.setTypeface(Typeface.MONOSPACE);
        verCard.addView(versionView);
        yamaEntrySub = coreEntryRow(verCard, "隧道核心", v ->
                toast("隧道核心只用内置，随 App 更新"));
        xrayEntrySub = coreEntryRow(verCard, "Xray 核心", v -> {
            saveSettingsQuiet();
            rebuildXrayCoreList();
            showTab(5);
        });
        geodataView = text("", 13, SUB, false);
        geodataView.setPadding(0, dp(6), 0, dp(6));
        verCard.addView(geodataView);
        geodataBtn = smallButton("更新 geodata");
        geodataBtn.setOnClickListener(v -> updateGeodata(false));
        verCard.addView(geodataBtn);
        refreshGeodataStatus();
        updateView = text("", 13, SUB, false);
        updateView.setPadding(0, dp(6), 0, dp(6));
        verCard.addView(updateView);
        updateView.setText("App 当前版 " + currentVersionName()
                + ", 点检查更新看最新版");
        Button checkBtn = smallButton("检查更新 (App + Xray)");
        checkBtn.setOnClickListener(v -> checkUpdates());
        verCard.addView(checkBtn);
        TextView note = text("隧道核心只用内置，随 App 更新，不再下载 GitHub 核心；"
                + "已下载的隧道核心文件会被忽略。hev 是 JNI 库不能热替换。",
                12, SUB, false);
        note.setPadding(0, dp(8), 0, 0);
        verCard.addView(note);
        TextView ghNote = text("本 App 项目地址:", 12, SUB, false);
        ghNote.setPadding(0, dp(8), 0, 0);
        verCard.addView(ghNote);
        Button ghBtn = smallButton("https://github.com/bigcow666/tsuxray");
        ghBtn.setOnClickListener(v -> {
            try {
                startActivity(new Intent(Intent.ACTION_VIEW,
                        android.net.Uri.parse(
                                "https://github.com/bigcow666/tsuxray")));
            } catch (Exception e) {
                toast("打不开浏览器");
            }
        });
        verCard.addView(ghBtn);

        // 备份放二级页防误触: 设置页只留入口行, 导出/恢复/WebDAV
        // 全在子页 (tab 7), 恢复覆盖配置不会在设置页滚动时误点。
        LinearLayout backupEntryCard = card(page, "备份与恢复");
        TextView backupEntrySub = coreEntryRow(backupEntryCard, "备份与恢复", v -> {
            saveSettingsQuiet();
            showTab(7);
        });
        backupEntrySub.setText("本地文件 / WebDAV 导出与恢复");
        refreshVersions();
        refreshAppEntry();
        attachSettingsListeners();
        return scrollPage(page);
    }

    private Button appEntryBtn;

    // 备份二级页 (tab 7): 从设置页入口进, 返回回设置。
    private View buildBackupPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);
        page.setPadding(dp(16), dp(16), dp(16), dp(16));
        page.setBackgroundColor(BG);
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        Button back = smallButton("‹ 返回");
        back.setOnClickListener(v -> showTab(3));
        head.addView(back);
        TextView t = text("备份与恢复", 20, TXT, true);
        t.setPadding(dp(10), 0, 0, 0);
        head.addView(t);
        head.setPadding(0, 0, 0, dp(10));
        page.addView(head);
        LinearLayout inner = new LinearLayout(this);
        inner.setOrientation(LinearLayout.VERTICAL);
        LinearLayout backupCard = card(inner, "备份与恢复");
        TextView backupNote = text("备份含全部节点、订阅、规则与设置 (不含已下载核心/geodata), "
                + "文件里有节点密码, 别外发。恢复会覆盖当前配置。",
                12, SUB, false);
        backupCard.addView(backupNote);
        LinearLayout localRow = new LinearLayout(this);
        localRow.setOrientation(LinearLayout.HORIZONTAL);
        Button exportBtn = smallButton("导出到本地文件");
        exportBtn.setOnClickListener(v -> exportBackupLocal());
        localRow.addView(exportBtn);
        Button importBtn = smallButton("从本地文件恢复");
        importBtn.setOnClickListener(v -> importBackupLocal());
        localRow.addView(importBtn);
        backupCard.addView(localRow);
        backupCard.addView(label("WebDAV 地址 (目录或 .json 文件地址)"));
        webdavUrlInput = input(prefs.getString("webdavUrl", ""),
                "https://example.com/dav/tsuxray/");
        backupCard.addView(webdavUrlInput);
        backupCard.addView(label("WebDAV 用户名"));
        webdavUserInput = input(prefs.getString("webdavUser", ""), "用户名");
        backupCard.addView(webdavUserInput);
        backupCard.addView(label("WebDAV 密码"));
        webdavPassInput = input(prefs.getString("webdavPass", ""), "密码");
        webdavPassInput.setInputType(InputType.TYPE_CLASS_TEXT
                | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        backupCard.addView(webdavPassInput);
        LinearLayout davRow = new LinearLayout(this);
        davRow.setOrientation(LinearLayout.HORIZONTAL);
        Button davUpBtn = smallButton("上传备份到 WebDAV");
        davUpBtn.setOnClickListener(v -> webdavBackup(true));
        davRow.addView(davUpBtn);
        Button davDownBtn = smallButton("从 WebDAV 恢复");
        davDownBtn.setOnClickListener(v -> webdavBackup(false));
        davRow.addView(davDownBtn);
        backupCard.addView(davRow);
        backupStatus = text("", 12, SUB, false);
        backupStatus.setPadding(0, dp(4), 0, 0);
        backupCard.addView(backupStatus);
        ScrollView sv = new ScrollView(this);
        sv.addView(inner);
        sv.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        page.addView(sv);
        page.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT));
        return page;
    }

    private View buildAppsPage() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);
        page.setPadding(dp(16), dp(16), dp(16), dp(16));
        page.setBackgroundColor(BG);
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        Button back = smallButton("‹ 返回");
        back.setOnClickListener(v -> showTab(3));
        head.addView(back);
        TextView t = text("分应用代理", 20, TXT, true);
        t.setPadding(dp(10), 0, 0, 0);
        head.addView(t, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        Button more = new Button(this);
        more.setText("⋮");
        more.setTextSize(24 * uiScale);
        more.setTextColor(TXT);
        more.setAllCaps(false);
        more.setBackground(rippleBg(FIELD, dp(16)));
        more.setLayoutParams(new LinearLayout.LayoutParams(dp(48), dp(48)));
        more.setOnClickListener(v -> showThemedMenu(v,
                new String[]{"自动选中需代理应用", "反选", "清理",
                        "从剪贴板导入", "导出至剪贴板",
                        "显示系统应用" + (prefs.getBoolean(
                                "showSystemApps", false) ? "  \u2713" : "")},
                -1, pick -> {
                    if (pick == 0) autoSelectForeignApps();
                    else if (pick == 1) invertCheckedApps();
                    else if (pick == 2) clearCheckedApps();
                    else if (pick == 3) importCheckedFromClipboard();
                    else if (pick == 4) exportCheckedToClipboard();
                    else {
                        boolean show = !prefs.getBoolean(
                                "showSystemApps", false);
                        prefs.edit().putBoolean("showSystemApps", show)
                                .apply();
                        if (show) ensureSystemLabelsAsync();
                        filterApps();
                        toast(show ? "已显示系统应用" : "已隐藏系统应用");
                    }
                }));
        head.addView(more);
        head.setPadding(0, 0, 0, dp(10));
        page.addView(head);

        // 双开关代替模式下拉 (同 v2rayNG): 关开启=全部应用(0),
        // 开开启+关绕过=白名单只代理选中(1), 开开启+开绕过=绕过选中(2)。
        LinearLayout modeRow = new LinearLayout(this);
        modeRow.setOrientation(LinearLayout.HORIZONTAL);
        modeRow.setGravity(Gravity.CENTER_VERTICAL);
        modeRow.setBackground(rounded(CARD, dp(20)));
        modeRow.setElevation(dp(2));
        modeRow.setPadding(dp(18), dp(6), dp(18), dp(6));
        LinearLayout.LayoutParams modeLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        modeLp.bottomMargin = dp(10);
        modeRow.setLayoutParams(modeLp);
        appEnableSwitch = modeSwitch("开启分应用");
        appBypassSwitch = modeSwitch("绕过模式");
        // 两开关左右对称: 等宽各占一半, 中间细分隔线, 内边距镜像。
        appEnableSwitch.setPadding(0, dp(8), dp(14), dp(8));
        appBypassSwitch.setPadding(dp(14), dp(8), 0, dp(8));
        modeRow.addView(appEnableSwitch, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        View modeDiv = new View(this);
        modeDiv.setBackgroundColor(FIELD);
        modeDiv.setLayoutParams(new LinearLayout.LayoutParams(dp(1), dp(28)));
        modeRow.addView(modeDiv);
        modeRow.addView(appBypassSwitch, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        page.addView(modeRow);
        syncAppModeSwitches();
        appSearch = input("", "搜索应用名或包名");
        page.addView(appSearch);
        appSearch.addTextChangedListener(new SearchWatcher(this));
        appListView = new ListView(this);
        appListView.setDivider(null);
        appAdapter = new AppAdapter(this);
        appListView.setAdapter(appAdapter);
        appListView.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        page.addView(appListView);
        page.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        return page;
    }


    // 全 App 开关统一配色, 按主题反色, 不跟动态色走:
    // 浅色背景: 中等深色钮 (不太深) + 浅一档轨道;
    // 深色背景: 浅色钮 (不黑不纯白) + 深一档轨道。
    // darkTheme 由 applyThemeColors 按 themeMode/系统夜间赋值,
    // 切换主题 recreate 后开关按新主题重绘。
    private void styleSwitchColors(Switch sw) {
        int onTrack = darkTheme ? Color.rgb(25, 115, 88)
                : Color.rgb(110, 185, 155);
        int onThumb = darkTheme ? Color.rgb(170, 235, 205)
                : Color.rgb(0, 120, 90);
        int offTrack = darkTheme ? Color.rgb(82, 96, 89)
                : Color.rgb(190, 180, 160);
        int offThumb = darkTheme ? Color.rgb(185, 198, 190)
                : Color.rgb(110, 102, 86);
        int disTrack = darkTheme ? Color.rgb(52, 62, 57)
                : Color.rgb(216, 208, 192);
        int disThumb = darkTheme ? Color.rgb(120, 132, 124)
                : Color.rgb(150, 142, 126);
        int[][] states = {
                {android.R.attr.state_checked, android.R.attr.state_enabled},
                {android.R.attr.state_enabled},
                {android.R.attr.state_checked},
                {}};
        sw.setTrackTintList(new android.content.res.ColorStateList(
                states, new int[]{onTrack, offTrack, disTrack, disTrack}));
        sw.setThumbTintList(new android.content.res.ColorStateList(
                states, new int[]{onThumb, offThumb,
                        disThumb, disThumb}));
    }

    private Switch modeSwitch(String label) {
        Switch sw = new Switch(this);
        sw.setText(label);
        sw.setTextSize(15 * uiScale);
        sw.setTextColor(TXT);
        sw.setMinHeight(dp(48));
        sw.setGravity(Gravity.CENTER_VERTICAL);
        styleSwitchColors(sw);
        sw.setPadding(0, dp(8), dp(8), dp(8));
        sw.setOnCheckedChangeListener((b, checked) -> {
            if (appModeSyncing) return;
            int mode = appModeFromSwitches();
            if (mode != prefs.getInt("appMode", 0)) {
                prefs.edit().putInt("appMode", mode).apply();
                refreshAppEntry();
                scheduleAutoRestart("分应用模式变更");
            }
            syncAppModeSwitches();
        });
        return sw;
    }

    private int appModeFromSwitches() {
        if (appEnableSwitch == null || !appEnableSwitch.isChecked()) return 0;
        return appBypassSwitch != null && appBypassSwitch.isChecked() ? 2 : 1;
    }

    private void syncAppModeSwitches() {
        if (appEnableSwitch == null) return;
        int mode = prefs.getInt("appMode", 0);
        appModeSyncing = true;
        appEnableSwitch.setChecked(mode != 0);
        // 关开启时绕过开关保留原勾选只禁用变灰, 再开开启恢复。
        if (mode != 0) appBypassSwitch.setChecked(mode == 2);
        appBypassSwitch.setEnabled(mode != 0);
        appBypassSwitch.setAlpha(mode != 0 ? 1f : 0.4f);
        appModeSyncing = false;
    }

    private void showAppsPage() {
        showTab(4);
        syncAppModeSwitches();
        if (allApps.isEmpty()) loadAppsAsync();
        else filterApps();
    }

    // 应用名缓存落盘: 以前 loadAppsAsync 对全部已装应用
    // (含系统约 604 个) 逐个 getApplicationLabel, 加载各家
    // Resources, 进分应用页 Native 堆 12MB 跳 66MB、Assets
    // 33 涨 604。包名清单本身不加载资源 (自动选中只用包名
    // 不受影响); label 走缓存: 包名+更新时间+locale 全对
    // 才命中, 新装/更新改名/换语言才重取单个; 系统应用
    // 默认不取, 开显示系统应用才补取 (同样走缓存)。
    private File appLabelCacheFile() {
        return new File(getFilesDir(), "app-labels.tsv");
    }

    private String appLabelLocaleTag() {
        return getResources().getConfiguration().getLocales()
                .toLanguageTags();
    }

    // 读缓存: 首行 locale, 其后每行 包名\t更新时间\t名字。
    // locale 不符整份作废 (换语言名字要重取)。
    private Map<String, String[]> readAppLabelCache() {
        Map<String, String[]> map = new HashMap<>();
        File f = appLabelCacheFile();
        if (!f.isFile()) return map;
        try (BufferedReader r = new BufferedReader(new InputStreamReader(
                new FileInputStream(f), StandardCharsets.UTF_8))) {
            String head = r.readLine();
            if (head == null || !head.equals(appLabelLocaleTag()))
                return map;
            String line;
            while ((line = r.readLine()) != null) {
                String[] parts = line.split("\t", 3);
                if (parts.length == 3) map.put(parts[0],
                        new String[]{parts[1], parts[2]});
            }
        } catch (Exception ignored) {
            map.clear();
        }
        return map;
    }

    // 写缓存: 只写已取到名字的应用, 已卸载包名自然清掉。
    private void writeAppLabelCache(List<AppItem> list) {
        File f = appLabelCacheFile();
        File tmp = new File(getFilesDir(), "app-labels.tsv.tmp");
        try (FileOutputStream out = new FileOutputStream(tmp)) {
            StringBuilder sb = new StringBuilder();
            sb.append(appLabelLocaleTag()).append('\n');
            for (AppItem it : list) {
                if (!it.nameLoaded) continue;
                sb.append(it.pkg).append('\t').append(it.updateTime)
                        .append('\t')
                        .append(it.name.replace('\t', ' ')
                                .replace('\n', ' ').replace('\r', ' '))
                        .append('\n');
            }
            out.write(sb.toString().getBytes(StandardCharsets.UTF_8));
        } catch (Exception ignored) {
            return;
        }
        if (!tmp.renameTo(f)) tmp.delete();
    }

    // 给单个应用定名字: 缓存命中 (更新时间一致) 直接用;
    // 系统应用且未开显示时不取, name 暂为包名待补;
    // 其余 getApplicationLabel 取真名。返回缓存是否变化。
    private boolean resolveAppLabel(PackageManager pm, ApplicationInfo ai,
            AppItem it, Map<String, String[]> cache, boolean showSystem) {
        String[] hit = cache.get(it.pkg);
        if (hit != null && hit[0].equals(String.valueOf(it.updateTime))) {
            it.name = hit[1];
            it.nameLoaded = true;
            return false;
        }
        if (it.system && !showSystem) {
            it.name = it.pkg;
            it.nameLoaded = false;
            return hit != null;
        }
        CharSequence label = pm.getApplicationLabel(ai);
        it.name = label == null ? it.pkg : label.toString();
        it.nameLoaded = true;
        return true;
    }

    private void loadAppsAsync() {
        toast("加载应用列表…");
        new Thread(() -> {
            PackageManager pm = getPackageManager();
            boolean showSystem = prefs.getBoolean("showSystemApps", false);
            Map<String, String[]> cache = readAppLabelCache();
            List<PackageInfo> infos = pm.getInstalledPackages(0);
            List<AppItem> list = new ArrayList<>();
            boolean cacheChanged = false;
            for (PackageInfo pi : infos) {
                ApplicationInfo ai = pi.applicationInfo;
                if (ai == null || ai.packageName.equals(getPackageName()))
                    continue;
                AppItem it = new AppItem();
                it.pkg = ai.packageName;
                it.updateTime = pi.lastUpdateTime;
                // 纯系统应用默认隐藏; 更新过的系统应用 (Chrome 等)
                // 按普通应用显示。
                it.system = (ai.flags & ApplicationInfo.FLAG_SYSTEM) != 0
                        && (ai.flags
                            & ApplicationInfo.FLAG_UPDATED_SYSTEM_APP) == 0;
                if (resolveAppLabel(pm, ai, it, cache, showSystem))
                    cacheChanged = true;
                list.add(it);
            }
            // 缓存里有已卸载包名也要清: 条数对不上就重写。
            if (cacheChanged || cache.size() != countLoadedLabels(list))
                writeAppLabelCache(list);
            Collections.sort(list, (a, b) -> a.name.compareToIgnoreCase(b.name));
            runOnUiThread(() -> {
                allApps.clear();
                allApps.addAll(list);
                filterApps();
            });
        }, "load-apps").start();
    }

    private int countLoadedLabels(List<AppItem> list) {
        int n = 0;
        for (AppItem it : list) if (it.nameLoaded) n++;
        return n;
    }

    // 开显示系统应用时补取未取名字的系统应用 (走缓存),
    // 取完重排+刷新; 搜索此时才能按系统应用名字搜到,
    // 未补取前只能按包名搜 (系统应用默认隐藏不影响)。
    private void ensureSystemLabelsAsync() {
        boolean any = false;
        for (AppItem it : allApps)
            if (it.system && !it.nameLoaded) { any = true; break; }
        if (!any) return;
        new Thread(() -> {
            PackageManager pm = getPackageManager();
            Map<String, String[]> cache = readAppLabelCache();
            boolean changed = false;
            for (AppItem it : allApps) {
                if (!it.system || it.nameLoaded) continue;
                try {
                    ApplicationInfo ai = pm.getApplicationInfo(it.pkg, 0);
                    if (resolveAppLabel(pm, ai, it, cache, true))
                        changed = true;
                } catch (Exception ignored) {
                    it.name = it.pkg;
                    it.nameLoaded = true;
                }
            }
            if (changed) writeAppLabelCache(allApps);
            Collections.sort(allApps,
                    (a, b) -> a.name.compareToIgnoreCase(b.name));
            runOnUiThread(this::filterApps);
        }, "load-system-labels").start();
    }

    private void filterApps() {
        String q = appSearch.getText().toString().trim().toLowerCase();
        shownApps.clear();
        boolean showSystem = prefs.getBoolean("showSystemApps", false);
        for (AppItem it : allApps) {
            if (it.system && !showSystem) continue;
            if (q.isEmpty() || it.name.toLowerCase().contains(q)
                    || it.pkg.toLowerCase().contains(q)) shownApps.add(it);
        }
        appAdapter.notifyDataSetChanged();
    }

    // 图标懒加载: 缓存命中直接设; 未命中先清空 (防复用串图),
    // 后台加载合成小图进缓存, 回来先核对 ImageView 当前包名
    // 再设置, 滚动复用后旧结果直接丢弃。
    private void bindAppIcon(ImageView icon, String pkg) {
        icon.setTag(pkg);
        Bitmap cached = appIconCache.get(pkg);
        if (cached != null) {
            icon.setImageBitmap(cached);
            return;
        }
        icon.setImageDrawable(null);
        if (!appIconLoading.add(pkg)) return;
        int px = Math.max(96, Math.min(192, dp(40)));
        PackageManager pm = getApplicationContext().getPackageManager();
        appIconPool.execute(() -> {
            Bitmap bmp = null;
            try {
                Drawable d = pm.getApplicationIcon(pkg);
                bmp = Bitmap.createBitmap(px, px, Bitmap.Config.ARGB_8888);
                Canvas canvas = new Canvas(bmp);
                d.setBounds(0, 0, px, px);
                d.draw(canvas);
            } catch (Exception ignored) {
                bmp = null;
            }
            appIconLoading.remove(pkg);
            if (bmp == null) return;
            appIconCache.put(pkg, bmp);
            Bitmap result = bmp;
            runOnUiThread(() -> {
                if (pkg.equals(icon.getTag())) icon.setImageBitmap(result);
                // 原行已被复用给别的包时, 可能有新行在等这张图,
                // 刷新列表让可见行走缓存命中补上, 防空白不补。
                else if (appAdapter != null) appAdapter.notifyDataSetChanged();
            });
        });
    }

    // 自动选中需代理应用: 三份名单合并 (用户 2026-12-20 定):
    // 2dust androidpackagenamelist proxy.txt (413 条) +
    // hiddify/Android-GFW-Apps proxy_cn (383 条) + 下面补充
    // 名单 141 条, 去重合并后 468 条 (国内/系统排除后
    // 实际可勾约 451 条)。两份在线名单各有内置快照
    // (assets/proxy_package_name 与 _hiddify) 与独立缓存,
    // 点时先用缓存/快照立刻勾不等待, 后台分别下载最新版
    // 原子替换缓存, 下次用新名单; 一份失败不影响另一份。
    // 两份在线名单都缺 Claude/GitHub/Grok/Perplexity
    // (hiddify 仓库 issue 里有提交未合并), 靠补充名单补齐。
    private static final String PROXY_PKG_LIST_URL =
            "https://raw.githubusercontent.com/2dust/"
            + "androidpackagenamelist/master/proxy.txt";
    private static final String PROXY_PKG_LIST_HIDDIFY_URL =
            "https://raw.githubusercontent.com/hiddify/"
            + "Android-GFW-Apps/main/proxy_cn";

    // Google 系按 v2rayNG 逻辑强制勾 (com.google 开头), 但排除
    // 系统辅助/系统组件 (开关控制/webview/providers 等不走代理);
    // Play 商店 com.android.vending 在官方名单里。Gmail/Google/
    // YouTube/Play 服务/翻译/身份验证器不受排除影响。
    private static final String[] AUTO_SELECT_EXCLUDE_PREFIXES = {
        "com.google.android.accessibility.",
        "com.google.android.marvin.talkback",
        "com.google.android.webview",
        "com.android.webview",
        "com.google.android.providers.",
        "com.android.providers.",
        "com.google.android.ext.services",
        "com.google.android.packageinstaller",
        "com.google.android.documentsui",
        "com.google.android.captiveportallogin",
        "com.google.android.modulemetadata",
        "com.google.android.partnersetup",
        "com.google.android.printservice",
        "com.google.android.feedback",
        "com.google.android.onetimeinitializer",
        "com.google.android.setupwizard",
        "com.google.android.overlay",
        "com.google.android.networkstack",
        "com.google.android.permissioncontroller",
        "com.google.android.tts",
        "com.google.android.apps.restore",
        "com.google.android.ext.shared",
        "com.google.android.cellbroadcastreceiver.overlay.",
        "com.google.android.cellbroadcastservice.overlay.",
        "com.google.android.wifi.resources.overlay.",
        "com.google.android.configupdater",
        "com.google.android.gms.location.history",
        "com.google.android.gsf",
        "com.android.se",
    };


    // 官方 413 名单太旧不全 (GitHub/Claude/Bybit/Snapchat 等
    // 都没有, 用户 2026-12-20 实测大部分国外应用没勾):
    // 补充名单叠加, 自动选中时与官方名单一起勾。精确包名
    // 匹配 (非子串, 防误勾); 抖音 com.ss.android.ugc.aweme
    // 不在名单不勾, TikTok 两包名都勾。
    private static final String[] AUTO_SELECT_EXTRA_PKGS = {
        // AI
        "com.anthropic.claude", "ai.perplexity.app", "ai.perplexity.app.android", "ai.x.grok",
        "com.google.android.apps.bard", "com.meta.ai",
        "ai.character.app", "com.openai.chatgpt",
        "com.microsoft.copilot", "com.poe.android",
        "com.deepseek.chat", "ai.mistral.chat",
        "com.huggingface.android", "ai.nousresearch.hermes",
        "com.replika.app", "ai.cici.app", "com.ciciai.app",
        "com.grammarly.android.keyboard", "com.deepl.mobiletranslator",
        // 开发/工具
        "com.github.android", "com.gitlab.android",
        "com.termux", "org.fdroid.fdroid", "com.aurora.store",
        "com.tailscale.ipn", "com.zerotier.one",
        "org.torproject.torbrowser", "org.torproject.android",
        "com.v2ray.ang", "io.nekohasekai.sagernet",
        "com.github.kr328.clash", "com.github.metacubex.clash.meta",
        "me.hd.wauxv", "com.topjohnwu.magisk",
        // 社交/通讯
        "com.snapchat.android", "org.thoughtcrime.securesms",
        "com.viber.voip", "com.kakao.talk", "com.skype.raider",
        "com.microsoft.teams", "com.zhiliaoapp.musically",
        "com.ss.android.ugc.trill", "com.instagram.barcelona",
        "com.twitter.android", "com.discord", "com.slack",
        "us.zoom.videomeetings", "com.google.android.apps.meetings",
        "org.telegram.messenger", "org.thunderdog.challegram",
        "com.whatsapp", "com.facebook.katana", "com.facebook.orca",
        "com.instagram.android", "com.reddit.frontpage",
        "com.pinterest", "com.linkedin.android", "jp.naver.line.android",
        "com.tumblr", "com.quora.android", "tv.twitch.android.app",
        // 交易所/金融
        "com.bybit.app", "com.okinc.okex.gp", "com.binance.dev",
        "com.coinbase.android", "com.kraken.trade",
        "com.huobi.pro", "com.gateio.gateio", "com.kucoin.exchange",
        "com.bitget.exchange", "com.mexc.exchange",
        "com.paypal.android.p2pmobile", "com.wise.android",
        "com.revolut.revolut", "com.tradingview.tradingviewapp",
        "com.robinhood.android", "com.etoro.openbook",
        // 媒体/购物/出行
        "com.netflix.mediaclient", "com.spotify.music",
        "com.amazon.mshop.android.shopping", "com.ebay.mobile",
        "com.airbnb.android", "com.booking", "com.ubercab",
        "com.ubercab.eats", "com.lyft.android",
        "com.google.android.youtube", "com.vimeo.android.videoapp",
        "com.hulu.plus", "com.disney.disneyplus",
        "com.hbo.hbonow", "com.wbd.stream",
        "com.apple.android.music", "com.amazon.avod.thirdpartyclient",
        "com.crunchyroll.crunchyroid", "org.wikipedia",
        "com.nytimes.android", "com.bbc.mobile.news.ww",
        "com.cnn.mobile.android.phone", "com.guardian",
        "com.duolingo", "org.coursera.android", "com.udemy.android",
        // 浏览器/生产力/云
        "com.android.chrome", "com.brave.browser",
        "org.mozilla.firefox", "com.opera.browser",
        "com.microsoft.emmx", "com.duckduckgo.mobile.android",
        "com.vivaldi.browser", "com.kiwibrowser.browser",
        "com.dropbox.android", "com.google.android.apps.docs",
        "com.microsoft.office.outlook", "com.microsoft.skydrive",
        "com.notion.id", "md.obsidian", "com.todoist",
        "com.evernote", "ch.protonmail.android",
        "me.proton.android.drive", "com.protonvpn.android",
        "com.lastpass.lpandroid", "com.onepassword.android",
        "com.authy.authy", "com.google.android.apps.authenticator2",
        "com.microsoft.bing", "com.google.android.gm",
        "com.google.android.apps.maps", "com.google.android.apps.photos",
        "com.android.vending", "com.google.android.gms",
        "com.google.android.googlequicksearchbox",
        "com.google.android.apps.cloudconsole",
        "com.google.android.apps.translate",
        "com.fongmi.android.tv", "org.zwanoo.android.speedtest",
        "com.server.auditor.ssh.client",
        "com.facebook.aura", "ai.manus.agents", "tech.butterfly.app",
        // 用户第一串名单补齐 (2026-12-20)
        "com.giffgaffmobile.controller", "by.green.tuber",
        "com.kastfinance.app", "com.mojang.minecraftpe",
        "com.pikcloud.pikpak", "com.redotpay",
        "com.talkatone.android",
        // 核查补漏: 常见国外应用
        "com.cloudflare.onedotonedotonedotone",
        "com.nordvpn.android", "com.expressvpn.vpn",
        "com.surfshark.vpnclient.android", "net.mullvad.mullvadvpn",
        "com.windscribe.vpn", "com.whatsapp.w4b",
        "com.facebook.lite", "com.roblox.client",
        "com.valvesoftware.android.steam.community",
        "com.supercell.clashofclans", "com.supercell.brawlstars",
        "com.nianticlabs.pokemongo", "com.tencent.ig",
        "com.mihoyo.genshinimpact", "com.soundcloud.android",
        "com.shazam.android", "com.deezer.android.app",
        "com.canva.editor", "com.lemon.lvoverseas",
        "com.alibaba.aliexpresshd", "com.zzkko",
        "com.einnovation.temu", "com.grabtaxi.passenger",
        "com.agoda.mobile.consumer", "com.expedia.bookings",
        "io.metamask", "com.wallet.crypto.trustapp", "app.phantom",
        "com.squareup.cash", "com.venmo",
    };
    private static final java.util.Set<String> AUTO_SELECT_EXTRA_SET =
            new java.util.HashSet<>(java.util.Arrays.asList(
                    AUTO_SELECT_EXTRA_PKGS));

    private boolean autoSelectShouldProxy(String pkg, String proxyList) {
        for (String pre : AUTO_SELECT_EXCLUDE_PREFIXES)
            if (pkg.startsWith(pre)) return false;
        // 补充名单精确匹配优先于国内前缀排除 (PUBG 国际服
        // com.tencent.ig 是腾讯包名但需代理)。
        if (AUTO_SELECT_EXTRA_SET.contains(pkg)) return true;
        // 国内/系统应用永不勾 (主名单含 android/settings 等)。
        if (pkg.equals("android")
                || pkg.startsWith("com.android.settings")
                || pkg.startsWith("com.tencent.")
                || pkg.startsWith("com.miui.")
                || pkg.startsWith("com.xiaomi.")
                || pkg.startsWith("com.huawei.")
                || pkg.startsWith("com.heytap.")
                || pkg.startsWith("com.oplus.")
                || pkg.equals("com.ss.android.ugc.aweme"))
            return false;
        if (pkg.startsWith("com.google")) return true;
        // 与 v2rayNG 一致: 全文子串匹配, 非整行精确匹配。
        return proxyList.contains(pkg);
    }

    // 名单校验: 长度够且含 Play 商店包名才算像官方名单,
    // 读缓存与下载落盘共用, 防错误页/半截文件覆盖好名单。
    private static boolean validProxyList(String text) {
        return text != null && text.length() >= 1000
                && text.contains("com.android.vending");
    }

    // 读一份在线名单: 缓存校验合格用缓存, 否则内置快照。
    // 返回 {内容, 来源说明}, 都读不到返回 null。
    private String[] loadProxyList(String cacheName,
            String assetName, String label) {
        File cache = new File(getFilesDir(), cacheName);
        try {
            if (cache.exists() && cache.length() > 0) {
                String cached = new String(readAllBytes(cache),
                        StandardCharsets.UTF_8);
                if (validProxyList(cached))
                    return new String[]{cached, label + "缓存"};
                LogBus.add(label + "缓存校验不合格, 回退内置快照");
            }
        } catch (Exception ignored) {
        }
        try (InputStream in = getAssets().open(assetName)) {
            return new String[]{new String(readAllBytes(in),
                    StandardCharsets.UTF_8), label + "内置快照"};
        } catch (Exception e) {
            LogBus.add(label + "内置快照读取失败: " + errText(e));
            return null;
        }
    }

    // 后台更新一份名单缓存: 下载校验后写同目录临时文件
    // flush+sync 再 renameTo 原子替换, 失败旧缓存不动。
    private void updateProxyListCache(int socksPort, String url,
            String cacheName, String label) {
        try {
            File tmp = new File(getCacheDir(),
                    cacheName + ".download");
            String via = downloadViaRoutes(url, tmp, null,
                    socksPort);
            String text = new String(readAllBytes(tmp),
                    StandardCharsets.UTF_8);
            if (!validProxyList(text))
                throw new Exception("名单内容异常");
            File tmpCache = new File(getFilesDir(),
                    cacheName + ".tmp");
            try (FileOutputStream out =
                    new FileOutputStream(tmpCache)) {
                out.write(text.getBytes(StandardCharsets.UTF_8));
                out.flush();
                out.getFD().sync();
            }
            File cache = new File(getFilesDir(), cacheName);
            if (!tmpCache.renameTo(cache)) {
                tmpCache.delete();
                throw new Exception("名单缓存替换失败");
            }
            LogBus.add(label + "已后台更新缓存(" + via
                    + "), 下次自动选中用新名单");
        } catch (Exception e) {
            LogBus.add(label + "后台更新失败, 继续用缓存/内置: "
                    + errText(e));
        }
    }

    private void autoSelectForeignApps() {
        if (allApps.isEmpty()) {
            toast("应用列表加载中, 稍后再点");
            loadAppsAsync();
            return;
        }
        // 两份在线名单各读缓存/内置快照合并立刻勾, 不等
        // 下载; 后台分别拉最新版更新各自缓存, 下次用新名单。
        String[] listA = loadProxyList("proxy_package_name.txt",
                "proxy_package_name", "2dust名单");
        String[] listB = loadProxyList(
                "proxy_package_name_hiddify.txt",
                "proxy_package_name_hiddify", "hiddify名单");
        if (listA == null && listB == null) {
            toast("名单读取失败");
            return;
        }
        String content = (listA == null ? "" : listA[0]) + "\n"
                + (listB == null ? "" : listB[0]);
        String source = (listA == null ? "" : listA[1])
                + (listA != null && listB != null ? "+" : "")
                + (listB == null ? "" : listB[1]);
        // 合并去重条数 (两份在线名单行 + 补充名单)。
        java.util.Set<String> merged = new java.util.HashSet<>();
        for (String line : content.split("\n")) {
            String t = line.trim().toLowerCase(Locale.ROOT);
            if (!t.isEmpty()) merged.add(t);
        }
        merged.addAll(AUTO_SELECT_EXTRA_SET);
        int mergedCount = merged.size();
        // 绕过模式语义与 v2rayNG 一致: 勾不需要代理的;
        // 常规/未开启勾需代理的。
        int mode = prefs.getInt("appMode", 0);
        boolean bypass = mode == 2;
        checkedPkgs.clear();
        int extraHit = 0;
        for (AppItem it : allApps) {
            String pkg = it.pkg.toLowerCase(Locale.ROOT);
            boolean shouldProxy = autoSelectShouldProxy(pkg, content);
            if (shouldProxy && AUTO_SELECT_EXTRA_SET.contains(pkg))
                extraHit++;
            if (bypass ? !shouldProxy : shouldProxy)
                checkedPkgs.add(it.pkg);
        }
        saveChecked();
        // 名单没变时 saveChecked 不重启, 但运行中 TUN 可能还是
        // 旧名单/旧模式建的 (AI 没代理排查): 自动选中后强制
        // 重建一次, 确保勾选真进 TUN 白名单/绕过名单。
        if (CoreService.running)
            scheduleAutoRestart("自动选中分应用");
        appAdapter.notifyDataSetChanged();
        LogBus.add("自动选中需代理应用: 名单来源=" + source
                + "+补充名单" + AUTO_SELECT_EXTRA_PKGS.length + "条"
                + ", 三份合并去重=" + mergedCount + "条"
                + " (补充命中已装 " + extraHit + " 个)"
                + ", 模式=" + APP_MODES[mode]
                + ", 勾选=" + checkedPkgs.size() + " 个"
                + (bypass ? " (不需要代理)" : " (需代理)")
                + ", ChatGPT=" + checkedPkgs.contains(
                        "com.openai.chatgpt")
                + ", Claude=" + checkedPkgs.contains(
                        "com.anthropic.claude")
                + ", GitHub=" + checkedPkgs.contains(
                        "com.github.android"));
        toast("已自动选中 "
                + checkedPkgs.size()
                + (bypass ? " 个不需要代理应用" : " 个需代理应用")
                + ", 可再手动改");
        new Thread(() -> {
            try (UpdateSession sess = acquireUpdateSocks()) {
                updateProxyListCache(sess.port, PROXY_PKG_LIST_URL,
                        "proxy_package_name.txt", "2dust名单");
                updateProxyListCache(sess.port,
                        PROXY_PKG_LIST_HIDDIFY_URL,
                        "proxy_package_name_hiddify.txt",
                        "hiddify名单");
            } catch (Exception e) {
                LogBus.add("包名名单后台更新失败, 继续用缓存/内置: "
                        + errText(e));
            }
        }, "proxy-list-update").start();
    }

    private static byte[] readAllBytes(File f) throws Exception {
        try (InputStream in = new FileInputStream(f)) {
            return readAllBytes(in);
        }
    }

    private static byte[] readAllBytes(InputStream in) throws Exception {
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[16384];
        int n;
        while ((n = in.read(buf)) > 0) bos.write(buf, 0, n);
        return bos.toByteArray();
    }

    private void invertCheckedApps() {
        if (allApps.isEmpty()) {
            toast("应用列表加载中, 稍后再点");
            loadAppsAsync();
            return;
        }
        Set<String> next = new HashSet<>();
        for (AppItem it : allApps)
            if (!checkedPkgs.contains(it.pkg)) next.add(it.pkg);
        checkedPkgs.clear();
        checkedPkgs.addAll(next);
        saveChecked();
        appAdapter.notifyDataSetChanged();
        toast("已反选, 现在选中 " + checkedPkgs.size() + " 个");
    }

    private void clearCheckedApps() {
        checkedPkgs.clear();
        saveChecked();
        appAdapter.notifyDataSetChanged();
        toast("已清理勾选");
    }

    // 剪贴板导入勾选名单: 包名一行一个, 兼容逗号/空格分隔;
    // 只认已装应用, 导入替换当前勾选。
    private void importCheckedFromClipboard() {
        if (allApps.isEmpty()) {
            toast("应用列表加载中, 稍后再点");
            loadAppsAsync();
            return;
        }
        ClipboardManager cm = (ClipboardManager)
                getSystemService(Context.CLIPBOARD_SERVICE);
        CharSequence cs = cm != null && cm.hasPrimaryClip()
                ? cm.getPrimaryClip().getItemAt(0).coerceToText(this) : null;
        if (cs == null || cs.toString().trim().isEmpty()) {
            toast("剪贴板是空的");
            return;
        }
        Set<String> installed = new HashSet<>();
        for (AppItem it : allApps) installed.add(it.pkg);
        Set<String> next = new HashSet<>();
        for (String p : cs.toString().split("[,\\s]+")) {
            p = p.trim();
            if (installed.contains(p)) next.add(p);
        }
        if (next.isEmpty()) {
            toast("剪贴板里没有已装应用的包名");
            return;
        }
        checkedPkgs.clear();
        checkedPkgs.addAll(next);
        saveChecked();
        appAdapter.notifyDataSetChanged();
        toast("已导入 " + checkedPkgs.size() + " 个勾选应用");
    }

    private void exportCheckedToClipboard() {
        if (checkedPkgs.isEmpty()) {
            toast("还没有勾选应用");
            return;
        }
        StringBuilder sb = new StringBuilder();
        for (AppItem it : allApps) {
            if (checkedPkgs.contains(it.pkg)) {
                if (sb.length() > 0) sb.append('\n');
                sb.append(it.pkg);
            }
        }
        // 名单里有已卸载残留时也一并导出, 不丢。
        for (String p : checkedPkgs) {
            boolean seen = false;
            for (AppItem it : allApps) if (it.pkg.equals(p)) { seen = true; break; }
            if (!seen) {
                if (sb.length() > 0) sb.append('\n');
                sb.append(p);
            }
        }
        ClipboardManager cm = (ClipboardManager)
                getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm != null) cm.setPrimaryClip(
                ClipData.newPlainText("分应用勾选名单", sb.toString()));
        toast("已导出 " + checkedPkgs.size() + " 个包名到剪贴板");
    }

    // d8 对非静态匿名类会 NPE, 监听器用静态类持 Activity 引用。
    // 节点表单监听器: 类型/传输/安全变化时刷新字段显隐。
    private static class NodeFormListener
            implements AdapterView.OnItemSelectedListener {
        private final MainActivity act;
        private final Spinner typeSpinner, netSpinner, secSpinner;
        private final View tunnelForm, proxyForm;
        private final Map<String, View> rows;
        NodeFormListener(MainActivity act, Spinner typeSpinner,
                         Spinner netSpinner, Spinner secSpinner,
                         View tunnelForm, View proxyForm,
                         Map<String, View> rows) {
            this.act = act;
            this.typeSpinner = typeSpinner;
            this.netSpinner = netSpinner;
            this.secSpinner = secSpinner;
            this.tunnelForm = tunnelForm;
            this.proxyForm = proxyForm;
            this.rows = rows;
        }
        @Override public void onItemSelected(AdapterView<?> parent, View view,
                                             int pos, long id) {
            act.updateNodeFormVisibility(typeSpinner, netSpinner, secSpinner,
                    tunnelForm, proxyForm, rows);
        }
        @Override public void onNothingSelected(AdapterView<?> parent) {}
    }

    private void updateNodeFormVisibility(Spinner typeSpinner,
                                          Spinner netSpinner,
                                          Spinner secSpinner,
                                          View tunnelForm, View proxyForm,
                                          Map<String, View> rows) {
        String type = NODE_TYPES[typeSpinner.getSelectedItemPosition()];
        String net = NET_TYPES[netSpinner.getSelectedItemPosition()];
        String sec = SEC_TYPES[secSpinner.getSelectedItemPosition()];
        tunnelForm.setVisibility("tsubasa".equals(type)
                ? View.VISIBLE : View.GONE);
        proxyForm.setVisibility("tsubasa".equals(type)
                ? View.GONE : View.VISIBLE);
        // 全屏编辑页里表单包在分组卡片中, 整卡同步显隐。
        if (tunnelForm.getParent() instanceof View)
            ((View) tunnelForm.getParent()).setVisibility(tunnelForm.getVisibility());
        if (proxyForm.getParent() instanceof View)
            ((View) proxyForm.getParent()).setVisibility(proxyForm.getVisibility());
        for (Map.Entry<String, View> e : rows.entrySet()) {
            e.getValue().setVisibility(
                    fieldVisible(type, net, sec, e.getKey())
                            ? View.VISIBLE : View.GONE);
        }
    }

    // 结构化字段按类型/传输/安全显隐; 高级参数除隧道外都显示。
    private static boolean fieldVisible(String type, String net, String sec,
                                        String key) {
        if ("advanced".equals(key)) return !"tsubasa".equals(type);
        if ("ss".equals(type)) return "method".equals(key);
        if ("socks".equals(type) || "tsubasa".equals(type)) return false;
        boolean tls = "tls".equals(sec);
        boolean reality = "reality".equals(sec);
        switch (key) {
            case "net": case "sec": return true;
            case "sni": case "fp": return tls || reality;
            case "alpn": case "ech": case "pcs": case "vcn": return tls;
            case "pbk": case "sid": case "spx": return reality;
            case "flow": case "encryption": case "packetEncoding":
                return "vless".equals(type);
            case "aid": case "scy": return "vmess".equals(type);
            case "path":
                return "ws".equals(net) || "httpupgrade".equals(net)
                        || "xhttp".equals(net) || "tcp".equals(net);
            case "host":
                return "ws".equals(net) || "httpupgrade".equals(net)
                        || "xhttp".equals(net) || "tcp".equals(net);
            case "serviceName": case "authority": return "grpc".equals(net);
            case "mode": return "xhttp".equals(net) || "grpc".equals(net);
            case "extra": return "xhttp".equals(net);
            case "headerType":
                return "tcp".equals(net) || "kcp".equals(net);
            case "seed": return "kcp".equals(net);
            default: return false;
        }
    }

    private static class ThemeSpinnerListener
            implements AdapterView.OnItemSelectedListener {
        private final MainActivity act;
        ThemeSpinnerListener(MainActivity act) { this.act = act; }
        @Override public void onItemSelected(AdapterView<?> p, View v,
                                             int pos, long id) {
            if (pos != act.prefs.getInt("themeMode", 0)) {
                act.prefs.edit().putInt("themeMode", pos).apply();
                act.recreate();
            }
        }
        @Override public void onNothingSelected(AdapterView<?> p) {}
    }

    private static class SettingsSpinnerListener
            implements AdapterView.OnItemSelectedListener {
        private final MainActivity act;
        SettingsSpinnerListener(MainActivity act) { this.act = act; }
        @Override public void onItemSelected(AdapterView<?> p, View v,
                                             int pos, long id) {
            act.saveSettings();
        }
        @Override public void onNothingSelected(AdapterView<?> p) {}
    }

    private static class SearchWatcher implements TextWatcher {
        private final MainActivity act;
        SearchWatcher(MainActivity act) { this.act = act; }
        public void beforeTextChanged(CharSequence s, int a, int b, int c) {}
        public void onTextChanged(CharSequence s, int a, int b, int c) { act.filterApps(); }
        public void afterTextChanged(Editable s) {}
    }

    private static class AppAdapter extends BaseAdapter {
        private final MainActivity act;
        AppAdapter(MainActivity act) { this.act = act; }
        public int getCount() { return act.shownApps.size(); }
        public Object getItem(int i) { return act.shownApps.get(i); }
        public long getItemId(int i) { return i; }
        public View getView(int i, View convert, ViewGroup parent) {
            LinearLayout row;
            ImageView icon;
            TextView name, pkg;
            CheckBox cb;
            if (convert == null) {
                row = new LinearLayout(act);
                row.setOrientation(LinearLayout.HORIZONTAL);
                row.setGravity(Gravity.CENTER_VERTICAL);
                row.setPadding(act.dp(8), act.dp(8), act.dp(8), act.dp(8));
                icon = new ImageView(act);
                icon.setLayoutParams(new LinearLayout.LayoutParams(act.dp(40), act.dp(40)));
                row.addView(icon);
                LinearLayout texts = new LinearLayout(act);
                texts.setOrientation(LinearLayout.VERTICAL);
                texts.setPadding(act.dp(12), 0, 0, 0);
                texts.setLayoutParams(new LinearLayout.LayoutParams(0,
                        ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
                name = act.text("", 15, TXT, false);
                pkg = act.text("", 11, SUB, false);
                texts.addView(name);
                texts.addView(pkg);
                row.addView(texts);
                cb = new CheckBox(act);
                cb.setButtonTintList(
                        android.content.res.ColorStateList.valueOf(ACCENT));
                row.addView(cb);
                row.setTag(new Object[]{icon, name, pkg, cb});
            } else {
                row = (LinearLayout) convert;
                Object[] h = (Object[]) row.getTag();
                icon = (ImageView) h[0]; name = (TextView) h[1];
                pkg = (TextView) h[2]; cb = (CheckBox) h[3];
            }
            AppItem it = act.shownApps.get(i);
            act.bindAppIcon(icon, it.pkg);
            name.setText(it.name);
            pkg.setText(it.pkg);
            cb.setOnCheckedChangeListener(null);
            cb.setChecked(act.checkedPkgs.contains(it.pkg));
            cb.setOnCheckedChangeListener((b, checked) -> {
                if (checked) act.checkedPkgs.add(it.pkg);
                else act.checkedPkgs.remove(it.pkg);
                act.saveChecked();
            });
            row.setOnClickListener(v -> cb.setChecked(!cb.isChecked()));
            return row;
        }
    }

    private void loadChecked() {
        checkedPkgs.clear();
        String s = prefs.getString("bypass", "");
        if (s != null) for (String p : s.split(",")) {
            p = p.trim();
            if (!p.isEmpty()) checkedPkgs.add(p);
        }
    }

    private void saveChecked() {
        Set<String> old = new HashSet<>();
        String s = prefs.getString("bypass", "");
        if (s != null) for (String p : s.split(",")) {
            p = p.trim();
            if (!p.isEmpty()) old.add(p);
        }
        boolean changed = !old.equals(checkedPkgs);
        prefs.edit().putString("bypass", String.join(",", checkedPkgs)).apply();
        refreshAppEntry();
        if (changed) scheduleAutoRestart("分应用名单变更");
    }

    private void refreshAppEntry() {
        if (appEntryBtn == null || settingsEditing()) return;
        int mode = prefs.getInt("appMode", 0);
        appEntryBtn.setText("分应用代理: " + APP_MODES[mode]
                + (mode == 0 ? "" : " (" + checkedPkgs.size() + " 个)") + "  ›");
    }

    // ---------- nodes ----------

    private void loadNodes() {
        String rawNodes = prefs.getString("nodes", "");
        try {
            if (rawNodes != null && !rawNodes.isEmpty()) {
                nodes = new JSONArray(rawNodes);
            }
        } catch (Exception e) {
            // 损坏不静默清空: 原始数据先备份再置空, 日志明说
            // (只报长度不报内容)。之后 saveNodes 覆盖 nodes
            // 也不动备份, 可人工找回。
            nodes = new JSONArray();
            prefs.edit()
                    .putString("nodesCorruptBackup", rawNodes)
                    .putLong("nodesCorruptBackupAt",
                            System.currentTimeMillis())
                    .apply();
            LogBus.add("节点数据损坏无法解析, 原始数据已备份"
                    + " (nodesCorruptBackup, " + rawNodes.length()
                    + " 字符), 节点列表暂为空, 请重新导入节点");
        }
        if (nodes.length() == 0) {
            String server = prefs.getString("server", "");
            String password = prefs.getString("password", "");
            if (server != null && !server.isEmpty()) {
                try {
                    JSONObject n = new JSONObject();
                    n.put("remark", hostOf(server));
                    n.put("server", server);
                    n.put("password", password == null ? "" : password);
                    nodes.put(n);
                    saveNodes();
                } catch (Exception ignored) {}
            }
        }
        nodeSel = prefs.getInt("nodeSel", 0);
        if (nodeSel < 0 || nodeSel >= nodes.length()) nodeSel = 0;
        // 旧测速 socket 未绑物理网络, VPN 在时会被本地 TUN
        // netstack 本地接走报 5ms 假延迟。旧值不可信, 一次性
        // 清掉显示 --, 重测走直连真实值; 标记置位后不再清。
        if (!prefs.getBoolean("delayRealMigrated", false)) {
            boolean cleared = false;
            for (int i = 0; i < nodes.length(); i++) {
                JSONObject n = nodes.optJSONObject(i);
                if (n != null && n.has("delayMs")) {
                    n.remove("delayMs");
                    n.remove("delayAt");
                    cleared = true;
                }
            }
            prefs.edit().putBoolean("delayRealMigrated", true).apply();
            if (cleared) {
                saveNodes();
                LogBus.add("旧延迟值可能被本地 TUN 接走报假数, 已清掉, 点延迟重测为直连真实值");
            }
        }
    }

    private void saveNodes() {
        prefs.edit().putString("nodes", nodes.toString())
                .putInt("nodeSel", nodeSel).apply();
    }

    private JSONObject selNode() {
        if (nodes.length() == 0) return null;
        return nodes.optJSONObject(Math.min(nodeSel, nodes.length() - 1));
    }

    private void rebuildNodeList() {
        if (nodeList == null) return;
        nodeList.removeAllViews();
        if (nodes.length() == 0) {
            LinearLayout empty = new LinearLayout(this);
            empty.setOrientation(LinearLayout.VERTICAL);
            empty.setGravity(Gravity.CENTER);
            empty.setBackground(rounded(CARD, dp(24)));
            empty.setElevation(dp(2));
            empty.setPadding(dp(24), dp(36), dp(24), dp(36));
            TextView icon = text("⬢", 36, SUB, false);
            icon.setGravity(Gravity.CENTER);
            empty.addView(icon);
            TextView t1 = text("暂无节点", 17, TXT, true);
            t1.setGravity(Gravity.CENTER);
            t1.setPadding(0, dp(10), 0, dp(4));
            empty.addView(t1);
            TextView t2 = text("点右上角菜单导入或添加", 13, SUB, false);
            t2.setGravity(Gravity.CENTER);
            empty.addView(t2);
            nodeList.addView(empty);
            return;
        }
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n == null) continue;
            final int idx = i;
            boolean selected = i == nodeSel;
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setBackground(selected
                    ? roundedStroke(SELROW, dp(20), ACCENT, dp(2))
                    : rounded(CARD, dp(20)));
            row.setElevation(selected ? dp(4) : dp(2));
            row.setPadding(dp(14), dp(14), dp(4), dp(14));
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.bottomMargin = dp(10);
            row.setLayoutParams(lp);

            // 选中指示圆点
            TextView dot = text(selected ? "●" : "○", 13,
                    selected ? ACCENT : SUB, false);
            dot.setPadding(0, 0, dp(10), 0);
            row.addView(dot);

            LinearLayout texts = new LinearLayout(this);
            texts.setOrientation(LinearLayout.VERTICAL);
            texts.setLayoutParams(new LinearLayout.LayoutParams(0,
                    ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            LinearLayout titleRow = new LinearLayout(this);
            titleRow.setOrientation(LinearLayout.HORIZONTAL);
            titleRow.setGravity(Gravity.CENTER_VERTICAL);
            TextView name = text(n.optString("remark", "节点"), 16, TXT, true);
            name.setSingleLine(true);
            name.setEllipsize(TextUtils.TruncateAt.END);
            LinearLayout.LayoutParams nameLp = new LinearLayout.LayoutParams(
                    0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
            nameLp.rightMargin = dp(8);
            name.setLayoutParams(nameLp);
            titleRow.addView(name);
            titleRow.addView(badge(nodeTypeLabel(nodeType(n)), ACCENT, CHIPBG));
            if (selected) titleRow.addView(badge("使用中", GOOD,
                    alphaOf(GOOD, darkTheme ? 46 : 34)));
            texts.addView(titleRow);
            String summary = nodeSummary(n);
            // 摘要去掉类型前缀 (徽标已显示), 只留传输与地址。
            String typeLabel = nodeTypeLabel(nodeType(n));
            if (summary.startsWith(typeLabel + " · "))
                summary = summary.substring(typeLabel.length() + 3);
            if ("tsubasa".equals(nodeType(n))) {
                summary += "\nFEC " + (nodeFec(n) ? "开" : "关")
                        + " · 握手伪装 " + disguiseDisplay(n)
                        + " · Copa " + (nodeCc(n) ? "开" : "关")
                        + " · " + nodeTransport(n)
                        + advSummaryBits(n);
            }
            for (String line : summary.split("\n")) {
                TextView sub = text(line, 13, SUB, false);
                sub.setSingleLine(true);
                sub.setEllipsize(TextUtils.TruncateAt.END);
                sub.setPadding(0, dp(3), 0, 0);
                texts.addView(sub);
            }
            row.addView(texts);

            // 延迟胶囊 (点按单测), 颜色分级底色。
            int dc = delayColor(n);
            TextView delay = text(delayText(n, true), 12, dc, true);
            delay.setTypeface(Typeface.MONOSPACE);
            delay.setGravity(Gravity.CENTER);
            delay.setBackground(rippleBg(alphaOf(dc, darkTheme ? 40 : 30), dp(999)));
            delay.setPadding(dp(8), dp(5), dp(8), dp(5));
            delay.setSingleLine(true);
            delay.setOnClickListener(v -> testOneDelay(idx));
            row.addView(delay);

            // 更多操作 (编辑/复制/测速/删除), 删除隐藏防误触。
            Button more = new Button(this);
            more.setText("⋮");
            more.setTextSize(20 * uiScale);
            more.setTextColor(SUB);
            more.setAllCaps(false);
            more.setBackground(rippleBg(Color.TRANSPARENT, dp(999)));
            more.setLayoutParams(new LinearLayout.LayoutParams(dp(34), dp(48)));
            more.setOnClickListener(v -> showNodeMenu(v, idx, n));
            row.addView(more);

            // 长按拖动排序 (更多操作走右侧 ⋮): 长按起拖,
            // 拖动中邻行让位预览, 松手才改顺序并落盘。
            row.setOnTouchListener((v, ev) -> {
                nodeDragLastRawY = ev.getRawY();
                if (!nodeDragging || nodeDragRow != v) return false;
                switch (ev.getActionMasked()) {
                    case MotionEvent.ACTION_MOVE:
                        moveNodeDrag(ev.getRawY());
                        return true;
                    case MotionEvent.ACTION_UP:
                    case MotionEvent.ACTION_CANCEL:
                        endNodeDrag(ev.getActionMasked()
                                == MotionEvent.ACTION_UP);
                        return true;
                    default:
                        return true;
                }
            });
            row.setOnLongClickListener(v -> {
                startNodeDrag(v, idx);
                return true;
            });
            row.setOnClickListener(v -> {
                boolean changed = nodeSel != idx;
                nodeSel = idx;
                saveNodes();
                rebuildNodeList();
                refreshHome();
                toast("已选中 " + n.optString("remark", ""));
                if (changed) scheduleAutoRestart("切换节点");
            });
            nodeList.addView(row);
        }
    }

    // ---------- 节点长按拖动排序 ----------
    // 数据顺序就是 nodes 数组顺序, saveNodes 落盘, 重启保留。
    // 拖动中只做视觉让位, 松手一次性重排数组并落盘;
    // 选中节点跟随同一节点, 不因排序误切/重连。
    private void startNodeDrag(View row, int idx) {
        if (nodes.length() < 2) return;
        nodeDragging = true;
        nodeDragFrom = idx;
        nodeDragTo = idx;
        nodeDragRow = row;
        nodeDragStartRawY = nodeDragLastRawY;
        nodeDragScroll = null;
        ViewParent p = row.getParent();
        while (p instanceof View) {
            if (p instanceof ScrollView) {
                nodeDragScroll = (ScrollView) p;
                break;
            }
            p = ((View) p).getParent();
        }
        if (row.getParent() != null)
            row.getParent().requestDisallowInterceptTouchEvent(true);
        row.setElevation(dp(12));
        row.setAlpha(0.96f);
        row.setScaleX(1.02f);
        row.setScaleY(1.02f);
        row.bringToFront();
        row.performHapticFeedback(HapticFeedbackConstants.LONG_PRESS);
    }

    private void moveNodeDrag(float rawY) {
        if (nodeDragRow == null || nodeList == null) return;
        // 拖到滚动区上下边缘时自动滚动, 同步修正拖动原点,
        // 让被拖行始终跟手指。
        if (nodeDragScroll != null) {
            int[] loc = new int[2];
            nodeDragScroll.getLocationOnScreen(loc);
            int top = loc[1];
            int bottom = top + nodeDragScroll.getHeight();
            int edge = dp(72);
            int step = dp(14);
            if (rawY < top + edge && nodeDragScroll.getScrollY() > 0) {
                nodeDragScroll.scrollBy(0, -step);
                nodeDragStartRawY += step;
            } else if (rawY > bottom - edge) {
                int before = nodeDragScroll.getScrollY();
                nodeDragScroll.scrollBy(0, step);
                nodeDragStartRawY -= nodeDragScroll.getScrollY() - before;
            }
        }
        float dy = rawY - nodeDragStartRawY;
        nodeDragRow.setTranslationY(dy);
        float center = nodeDragRow.getTop() + dy
                + nodeDragRow.getHeight() / 2f;
        int target = 0;
        for (int i = 0; i < nodeList.getChildCount(); i++) {
            if (i == nodeDragFrom) continue;
            View child = nodeList.getChildAt(i);
            float childCenter = child.getTop() + child.getHeight() / 2f;
            if (childCenter < center) target++;
        }
        nodeDragTo = Math.max(0,
                Math.min(target, nodeList.getChildCount() - 1));
        int slot = nodeDragRow.getHeight() + dp(10);
        for (int i = 0; i < nodeList.getChildCount(); i++) {
            if (i == nodeDragFrom) continue;
            View child = nodeList.getChildAt(i);
            float shift = 0;
            if (nodeDragFrom < nodeDragTo
                    && i > nodeDragFrom && i <= nodeDragTo) shift = -slot;
            else if (nodeDragTo < nodeDragFrom
                    && i >= nodeDragTo && i < nodeDragFrom) shift = slot;
            child.setTranslationY(shift);
        }
    }

    private void endNodeDrag(boolean commit) {
        int from = nodeDragFrom;
        int to = nodeDragTo;
        nodeDragging = false;
        nodeDragRow = null;
        nodeDragScroll = null;
        nodeDragFrom = -1;
        nodeDragTo = -1;
        if (nodeList != null) {
            for (int i = 0; i < nodeList.getChildCount(); i++) {
                View child = nodeList.getChildAt(i);
                child.setTranslationY(0);
                child.setAlpha(1f);
                child.setScaleX(1f);
                child.setScaleY(1f);
            }
        }
        if (!commit || from < 0 || to < 0 || from == to
                || from >= nodes.length() || to >= nodes.length()) {
            rebuildNodeList();
            return;
        }
        JSONObject moved = nodes.optJSONObject(from);
        if (moved == null) {
            rebuildNodeList();
            return;
        }
        JSONArray reordered = new JSONArray();
        for (int i = 0; i < nodes.length(); i++) {
            if (i == from) continue;
            JSONObject item = nodes.optJSONObject(i);
            if (item != null) reordered.put(item);
        }
        // 插入到目标位 (to 是最终下标)。
        JSONArray result = new JSONArray();
        for (int i = 0; i < reordered.length(); i++) {
            if (i == to) result.put(moved);
            result.put(reordered.optJSONObject(i));
        }
        if (to >= reordered.length()) result.put(moved);
        nodes = result;
        // 选中跟随同一节点。
        if (nodeSel == from) nodeSel = to;
        else if (from < nodeSel && nodeSel <= to) nodeSel--;
        else if (to <= nodeSel && nodeSel < from) nodeSel++;
        saveNodes();
        rebuildNodeList();
        refreshHome();
    }


    private void showThemedMenu(View anchor, String[] labels, int dangerIndex,
                                java.util.function.IntConsumer onPick) {
        showThemedMenu(anchor, labels, dangerIndex, 210, false, onPick);
    }

    // widthDp/blockCenter 只给日志导出弹窗用 (改窄+文字块
    // 整体居中), 节点页/分应用页菜单走上面的默认 210dp
    // 靠左, 不受影响。
    private void showThemedMenu(View anchor, String[] labels, int dangerIndex,
                                int widthDp, boolean blockCenter,
                                java.util.function.IntConsumer onPick) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setBackground(roundedStroke(CARD, dp(18), OUTLINE, dp(1)));
        box.setPadding(dp(6), dp(6), dp(6), dp(6));
        box.setElevation(dp(8));
        // 阴影跟随圆角轮廓, 容器裁剪圆角, 防四角露出直角阴影/底色。
        box.setOutlineProvider(new android.view.ViewOutlineProvider() {
            @Override public void getOutline(View v, android.graphics.Outline o) {
                o.setRoundRect(0, 0, v.getWidth(), v.getHeight(), dp(18));
            }
        });
        box.setClipToOutline(true);
        // 透明边距给阴影留空间, 免得被弹窗边界裁成直角。
        android.widget.FrameLayout wrap = new android.widget.FrameLayout(this);
        wrap.setPadding(dp(14), dp(10), dp(14), dp(16));
        wrap.setClipChildren(false);
        wrap.setClipToPadding(false);
        wrap.addView(box);
        PopupWindow pop = new PopupWindow(wrap, dp(widthDp) + dp(28),
                ViewGroup.LayoutParams.WRAP_CONTENT, true);
        pop.setElevation(0);
        pop.setBackgroundDrawable(new android.graphics.drawable.ColorDrawable(
                Color.TRANSPARENT));
        pop.setOutsideTouchable(true);
        // 文字块整体居中: 两项左对齐彼此对齐, 按最长一行
        // 实测宽度算左内边距, 把文字块推到弹窗中间 (含
        // 系统字体缩放, 不写死, 缩放下不裁切)。168dp 弹窗、
        // 15sp 五字约 75dp 时左内边距约 40dp。
        int itemLeftPad = dp(16);
        if (blockCenter) {
            android.graphics.Paint paint = new android.graphics.Paint();
            paint.setTextSize(15 * uiScale
                    * getResources().getDisplayMetrics().scaledDensity);
            float maxTextPx = 0;
            for (String label : labels) {
                maxTextPx = Math.max(maxTextPx, paint.measureText(label));
            }
            int innerPx = dp(widthDp) - dp(12);
            itemLeftPad = Math.max(dp(16),
                    (int) ((innerPx - maxTextPx) / 2));
        }
        for (int i = 0; i < labels.length; i++) {
            final int idx = i;
            TextView item = text(labels[i], 15,
                    i == dangerIndex ? DANGER : TXT, false);
            item.setPadding(itemLeftPad, dp(13), dp(16), dp(13));
            item.setGravity(Gravity.LEFT | Gravity.CENTER_VERTICAL);
            item.setBackground(rippleBg(Color.TRANSPARENT, dp(12)));
            item.setOnClickListener(v -> { pop.dismiss(); onPick.accept(idx); });
            box.addView(item);
        }
        // 窄弹窗: 右缘对齐锚点右缘, 不超出屏幕右缘;
        // 默认菜单保持原偏移。
        int xoff = blockCenter
                ? anchor.getWidth() - (dp(widthDp) + dp(28)) + dp(14)
                : -dp(174);
        pop.showAsDropDown(anchor, xoff, -dp(6));
    }

    private void showNodeMenu(View anchor, int idx, JSONObject n) {
        showThemedMenu(anchor,
                new String[]{"编辑", "复制链接", "测延迟", "删除"}, 3, pick -> {
                    switch (pick) {
                        case 0: editNodeDialog(idx); break;
                        case 1: copyNodeLink(n); break;
                        case 2: testOneDelay(idx); break;
                        case 3: confirmDeleteNode(idx, n); break;
                    }
                });
    }

    private void confirmDeleteNode(int idx, JSONObject n) {
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("删除节点")
                .setMessage("确定删除「" + n.optString("remark", "节点")
                        + "」? 此操作不可恢复。")
                .setPositiveButton("删除", (d, w) -> {
                    boolean wasSelected = idx == nodeSel;
                    nodes.remove(idx);
                    if (idx < nodeSel) nodeSel--;
                    if (nodeSel >= nodes.length())
                        nodeSel = Math.max(0, nodes.length() - 1);
                    saveNodes();
                    rebuildNodeList();
                    refreshHome();
                    if (wasSelected && CoreService.running) {
                        if (nodes.length() == 0) {
                            cancelAutoRestart();
                            Intent stop = new Intent(this, CoreService.class);
                            stop.setAction(CoreService.ACTION_STOP);
                            startService(stop);
                            toast("当前节点已删除, 已停止连接");
                        } else {
                            scheduleAutoRestart("当前节点已删除");
                        }
                    }
                })
                .setNegativeButton("取消", null)
                .show();
    }

    // ---------- 节点延迟 (直连 TCP 连接计时绕 TUN, 结果存节点 JSON 随 prefs 持久化) ----------

    private static String delayText(JSONObject n, boolean withTcpMark) {
        if (n == null || !n.has("delayMs")) return "-- ms";
        long ms = n.optLong("delayMs", -1);
        if (ms < 0) return "超时";
        String s = ms + " ms";
        if (withTcpMark && "tsubasa".equals(nodeType(n))) s += " TCP";
        return s;
    }

    private static int delayColor(JSONObject n) {
        if (n == null || !n.has("delayMs")) return SUB;
        long ms = n.optLong("delayMs", -1);
        if (ms < 0) return darkTheme ? Color.rgb(230, 120, 110) : Color.rgb(190, 50, 40);
        if (ms < 150) return GOOD;
        if (ms < 400) return darkTheme ? Color.rgb(240, 210, 120) : Color.rgb(170, 120, 0);
        return darkTheme ? Color.rgb(240, 160, 110) : Color.rgb(200, 100, 20);
    }

    // 底层物理网络 (非 VPN): 本包 TUN 已排除自身包名, 但正式版/
    // 分身等别的 VPN 在时本包流量照样进那个 TUN, 核心 netstack
    // 本地接 TCP 握手, connect 几 ms 就成功, 报的是假延迟
    // (阿什本节点实测 5ms, 真 RTT 约 240ms)。测速 socket 必须
    // 绑物理网络绕开一切 VPN, SYN-ACK 真从服务器回来才算数。
    // 返回 null 且 vpnPresent[0]=true 表示只有 VPN 网络可见,
    // 此时宁可报超时也不报本地假数。
    private Network underlyingNetwork(boolean[] vpnPresent) {
        vpnPresent[0] = false;
        try {
            ConnectivityManager cm = (ConnectivityManager)
                    getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return null;
            Network best = null;
            int bestScore = -1;
            for (Network net : cm.getAllNetworks()) {
                NetworkCapabilities caps = cm.getNetworkCapabilities(net);
                if (caps == null) continue;
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
                    vpnPresent[0] = true;
                    continue;
                }
                if (!caps.hasCapability(
                        NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
                    continue;
                }
                // 隧道实际走的底层多为 WiFi/有线, 优先于蜂窝,
                // 免得双网时测的是另一条路的延迟; 已验证优先。
                int score = 0;
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                        || caps.hasTransport(
                                NetworkCapabilities.TRANSPORT_ETHERNET)) {
                    score += 4;
                } else if (caps.hasTransport(
                        NetworkCapabilities.TRANSPORT_CELLULAR)) {
                    score += 2;
                }
                if (caps.hasCapability(
                        NetworkCapabilities.NET_CAPABILITY_VALIDATED)) {
                    score += 1;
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

    private static volatile long lastDelayNoPhysicalLogMs = 0;

    // TCP 连接计时 (含 DNS 解析, DNS 也走物理网络)。隧道节点
    // UDP 无响应, 同样测 TCP 连通 (服务端 tcp-listen 回 SYN-ACK)。
    private long tcpDelayMs(JSONObject n) {
        Socket sock = null;
        try {
            String[] hp = splitHostPort(n.optString("server", ""));
            int port = Integer.parseInt(hp[1]);
            boolean[] vpnPresent = new boolean[1];
            Network physical = underlyingNetwork(vpnPresent);
            if (physical == null && vpnPresent[0]) {
                long now = System.currentTimeMillis();
                if (now - lastDelayNoPhysicalLogMs > 60000) {
                    lastDelayNoPhysicalLogMs = now;
                    LogBus.add("延迟测速: 找不到底层物理网络, VPN 在时"
                            + "测出的是本地假数, 本次按超时处理");
                }
                return -1;
            }
            long t0 = System.nanoTime();
            InetAddress addr;
            if (physical != null) {
                // getSocketFactory 的 socket 已绑该网络, 不进 TUN;
                // 域名也用该网络解析, 不走 VPN 的 DNS。
                sock = physical.getSocketFactory().createSocket();
                InetAddress[] addrs = physical.getAllByName(hp[0]);
                if (addrs == null || addrs.length == 0) return -1;
                addr = addrs[0];
            } else {
                // 无 VPN 也无物理网络信息 (模拟器等): 普通 socket。
                sock = new Socket();
                addr = InetAddress.getByName(hp[0]);
            }
            sock.connect(new InetSocketAddress(addr, port), 3000);
            long ms = (System.nanoTime() - t0) / 1000000L;
            return Math.max(1, ms);
        } catch (Exception e) {
            return -1;
        } finally {
            if (sock != null) {
                try { sock.close(); } catch (Exception ignored) {}
            }
        }
    }

    private void testOneDelay(int idx) {
        JSONObject n = nodes.optJSONObject(idx);
        if (n == null) return;
        toast("测速中: " + n.optString("remark", ""));
        new Thread(() -> {
            long ms = tcpDelayMs(n);
            synchronized (nodes) {
                try {
                    n.put("delayMs", ms);
                    n.put("delayAt", System.currentTimeMillis());
                } catch (Exception ignored) {}
            }
            runOnUiThread(() -> {
                saveNodes();
                rebuildNodeList();
                refreshHome();
                toast(n.optString("remark", "") + " 延迟: "
                        + delayText(n, true));
            });
        }, "delay-one").start();
    }

    private void testAllDelays() {
        if (nodes.length() == 0) {
            toast("暂无节点");
            return;
        }
        if (testingAll) { toast("测速中…"); return; }
        testingAll = true;
        toast("测全部延迟中 (直连 TCP, 绕 TUN)…");
        List<JSONObject> snapshot = new ArrayList<>();
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n != null) snapshot.add(n);
        }
        ExecutorService pool = Executors.newFixedThreadPool(
                Math.min(10, Math.max(1, snapshot.size())));
        AtomicInteger done = new AtomicInteger();
        for (JSONObject n : snapshot) {
            pool.execute(() -> {
                long ms = tcpDelayMs(n);
                synchronized (nodes) {
                    try {
                        n.put("delayMs", ms);
                        n.put("delayAt", System.currentTimeMillis());
                    } catch (Exception ignored) {}
                }
                if (done.incrementAndGet() == snapshot.size()) {
                    pool.shutdown();
                    runOnUiThread(() -> {
                        saveNodes();
                        rebuildNodeList();
                        refreshHome();
                        testingAll = false;
                        toast("延迟测完, 结果在每个节点右侧");
                    });
                }
            });
        }
    }

    // 节点编辑页统一行式风格: 分组标题+卡片, 行内标签左值右,
    // 行高/字号/间距全页一致。只节点编辑页用, 首页不动。
    private LinearLayout editCard(LinearLayout parent, String heading) {
        TextView h = text(heading, 14, SUB, true);
        h.setPadding(dp(4), dp(14), 0, dp(8));
        parent.addView(h);
        LinearLayout c = new LinearLayout(this);
        c.setOrientation(LinearLayout.VERTICAL);
        c.setBackground(rounded(CARD, dp(20)));
        c.setElevation(dp(2));
        c.setPadding(0, dp(6), 0, dp(6));
        c.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        parent.addView(c);
        return c;
    }

    private void editDivider(LinearLayout parent) {
        View d = new View(this);
        d.setTag("editDivider");
        d.setBackgroundColor(alphaOf(OUTLINE, 90));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(1));
        lp.leftMargin = dp(16);
        lp.rightMargin = dp(16); // 横线左右与卡片内容边距对齐, 两边各留 16dp
        d.setLayoutParams(lp);
        parent.addView(d);
    }

    private LinearLayout editRow(LinearLayout parent, String labelText,
            View control) {
        // 外层竖排包行+分隔线, 整行显隐时分隔线一起走。
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.VERTICAL);
        LinearLayout inner = new LinearLayout(this);
        inner.setOrientation(LinearLayout.HORIZONTAL);
        inner.setGravity(Gravity.CENTER_VERTICAL);
        inner.setMinimumHeight(dp(56));
        inner.setPadding(dp(16), dp(4), dp(16), dp(4)); // 右边缘统一 16dp
        TextView lb = text(labelText, 15, TXT, false);
        lb.setLayoutParams(new LinearLayout.LayoutParams(dp(118),
                ViewGroup.LayoutParams.WRAP_CONTENT));
        inner.addView(lb);
        control.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        inner.addView(control);
        row.addView(inner);
        editDivider(row);
        parent.addView(row);
        return row;
    }

    private void styleEditInput(EditText e) {
        e.setBackgroundColor(Color.TRANSPARENT);
        e.setGravity(Gravity.END | Gravity.CENTER_VERTICAL);
        e.setTextSize(15 * uiScale);
        e.setPadding(dp(8), dp(10), 0, dp(10)); // 值右边缘与开关/下拉同一线
        e.setMinHeight(dp(48));
    }

    private void styleEditSpinner(Spinner sp) {
        sp.setBackgroundColor(Color.TRANSPARENT);
        sp.setGravity(Gravity.END | Gravity.CENTER_VERTICAL);
        sp.setPadding(dp(8), dp(6), 0, dp(6));
        sp.setMinimumHeight(dp(48));
        // Spinner.setGravity 不管子 TextView: 值文本在 adapter 里
        // 右对齐并带 ›, 右边缘与输入框/开关同一线 (16dp)。
        if (sp.getAdapter() instanceof DarkSpinnerAdapter)
            ((DarkSpinnerAdapter) sp.getAdapter()).rightValue = true;
    }

    private void styleEditSwitch(Switch sw) {
        sw.setTextSize(15 * uiScale);
        sw.setMinHeight(dp(56));
        // 开关轨道自带内缩, 右 padding 减到 10dp 后轨道右边缘
        // 才与输入框/下拉值的 16dp 右边缘同一线。
        sw.setSwitchPadding(0);
        sw.setPadding(dp(16), dp(6), dp(10), dp(6));
    }

    private TextView editNote(LinearLayout parent, String s) {
        // 描述紧贴对应项正下方, 横线在描述下面分隔下一项:
        // 前面刚加的分隔线先让位, 描述插到它上面。
        TextView n = text(s, 12, SUB, false);
        n.setPadding(dp(16), 0, dp(16), dp(8));
        int last = parent.getChildCount() - 1;
        if (last >= 0 && "editDivider".equals(
                parent.getChildAt(last).getTag()))
            parent.addView(n, last);
        else
            parent.addView(n);
        return n;
    }

    private void editNodeDialog(int idx) {
        JSONObject old = idx >= 0 ? nodes.optJSONObject(idx) : null;
        String oldType = old == null ? "tsubasa" : nodeType(old);
        JSONObject oldParams = old == null ? new JSONObject()
                : nodeParams(old);
        JSONObject fields;
        String advancedText;
        try {
            fields = structuredFields(oldParams, oldType);
            advancedText = paramsToText(remainingParams(oldParams));
        } catch (Exception e) {
            fields = new JSONObject();
            advancedText = paramsToText(oldParams);
        }
        LinearLayout form = new LinearLayout(this);
        form.setOrientation(LinearLayout.VERTICAL);
        form.setPadding(dp(16), dp(8), dp(16), dp(24));
        form.setBackgroundColor(BG);
        int typeIdx = Math.max(0, indexOf(NODE_TYPES, oldType));
        Spinner typeSpinner = spinner(NODE_TYPE_LABELS, typeIdx);
        EditText remark = input(old == null ? "" : old.optString("remark", ""), "如 新加坡");
        // 地址/端口分开填: 地址框不带端口, IPv6 不带括号;
        // 存量节点 server 拆开回填, 保存拼回原格式 (v6 加括号)。
        String initHost = "", initPort = "";
        if (old != null) {
            // 回填只拆分不校验: 存量地址哪怕 IPv6 少一段也要拆开
            // 显示 (地址框纯 v6、端口框数字), 合法性保存时再拦。
            String[] hp0 = splitHostPortLenient(
                    old.optString("server", ""));
            initHost = hp0[0]; initPort = hp0[1];
        }
        EditText server = input(initHost, "IP、域名或 IPv6");
        EditText serverPort = input(initPort, "端口");
        serverPort.setInputType(InputType.TYPE_CLASS_NUMBER);
        EditText password = input(old == null ? "" : old.optString("password", ""), "密码 / UUID");

        // 隧道节点表单: FEC/传输/伪装。
        LinearLayout tunnelForm = new LinearLayout(this);
        tunnelForm.setOrientation(LinearLayout.VERTICAL);
        boolean initFec = old != null ? nodeFec(old) : true;
        Switch nodeFecSwitch = switchRow(tunnelForm, "FEC 纠错", initFec);
        styleEditSwitch(nodeFecSwitch);
        editDivider(tunnelForm);
        // 节点级 FEC target: 空=用全局默认 (设置里, 默认 0.001),
        // 填值只覆盖本节点 (烂线路填 0.0005 强力)。
        EditText nodeFecTargetEdit = input(old == null ? ""
                : nodeFecTarget(old), "空=全局默认 " + fecTargetText());
        nodeFecTargetEdit.setInputType(InputType.TYPE_CLASS_NUMBER
                | InputType.TYPE_NUMBER_FLAG_DECIMAL);
        styleEditInput(nodeFecTargetEdit);
        editRow(tunnelForm, "FEC 残余丢包目标", nodeFecTargetEdit);
        editNote(tunnelForm, "空=用全局默认 " + fecTargetText()
                + " (官方默认 0.001); 填值只对本节点生效, "
                + "如烂线路 0.0005 强力、"
                + "0.0001 极致 (越小补越多、越费流量); "
                + "只对 312 及以前服务端, 313 服务端不吃此参数。");
        // 伪装单选互斥: 关闭/QUIC/obfs/TLS 四选一 (新建默认
        // Chrome QUIC)。look-name 选 QUIC/TLS 时露; 保存时
        // validateLookTransport 拦 look×transport 不配组合。
        Spinner nodeTransportSpinner = spinner(TRANSPORT_LABELS,
                nodeTransportIndex(old));
        styleEditSpinner(nodeTransportSpinner);
        editRow(tunnelForm, "传输", nodeTransportSpinner);
        editNote(tunnelForm, "fake-TCP 需 root, 非 root 安卓用不了; "
                + "服务端须同步开启。");
        Spinner nodeDisguiseSpinner = spinner(DISGUISE_LABELS,
                nodeDisguise(old));
        styleEditSpinner(nodeDisguiseSpinner);
        editRow(tunnelForm, "握手伪装", nodeDisguiseSpinner);
        EditText nodeLookNameEdit = input(old == null ? ""
                : nodeLookName(old), "可空，空=核心自动选站（313.33+ 服务端）");
        styleEditInput(nodeLookNameEdit);
        LinearLayout disguiseNameBox = editRow(tunnelForm,
                "伪装域名", nodeLookNameEdit);
        // 描述紧贴伪装域名下方, 横线挪到描述下面: 先摘掉行内
        // 分隔线, 描述后再补一条。
        disguiseNameBox.removeViewAt(
                disguiseNameBox.getChildCount() - 1);
        editNote(tunnelForm, "不能同开; QUIC 配 UDP/fake-TCP自动, TLS 只配 fake-TCP; 须服务端同步开启。");
        editDivider(tunnelForm);
        // 浏览器握手 hello=browser (313 官方链接参数): 开=
        // 服务端按浏览器原样收 look 握手 (双钥匙), 省一遍
        // 探测握手。新建节点 look=QUIC 默认开 (旧服务端
        // 照旧探测), TLS/关/obfs 默认关 (TLS 旧服务端握手
        // 可能失败); 存量节点按已存值, 不动。只配
        // QUIC/TLS 伪装生效, 关/obfs 时存着不生效。
        final boolean[] helloTouched = {false};
        final boolean[] helloSyncing = {false};
        Switch nodeHelloSwitch = switchRow(tunnelForm,
                "浏览器握手 hello", old != null ? nodeHello(old)
                        : nodeDisguiseSpinner
                                .getSelectedItemPosition() == 1);
        styleEditSwitch(nodeHelloSwitch);
        if (old == null) {
            nodeHelloSwitch.setOnCheckedChangeListener((v, on) -> {
                if (!helloSyncing[0]) helloTouched[0] = true;
            });
        }
        editDivider(tunnelForm);
        editNote(tunnelForm, "新建 QUIC 伪装默认开, TLS/关/obfs "
                + "默认关; 只对 313 服务端, 须配 QUIC/TLS "
                + "伪装才生效 (hello=browser)。");
        Runnable syncDisguiseName = () -> {
            int d = nodeDisguiseSpinner.getSelectedItemPosition();
            disguiseNameBox.setVisibility(d == 1 || d == 3
                    ? View.VISIBLE : View.GONE);
        };
        syncDisguiseName.run();
        // 伪装下拉只同步伪装域名显隐; 联动校验在保存时统一拦。
        Switch nodeCcSwitch = switchRow(tunnelForm,
                "Copa 拥塞控制", old != null && nodeCc(old));
        styleEditSwitch(nodeCcSwitch);
        editDivider(tunnelForm);
        editNote(tunnelForm, "实验功能, 服务端须同步开启。");
        Switch nodeStreamsSwitch = switchRow(tunnelForm,
                "Streams", old == null || nodeStreams(old));
        styleEditSwitch(nodeStreamsSwitch);
        editDivider(tunnelForm);
        editNote(tunnelForm, "TCP 走 streams 不进 FEC, 服务端须对应开启。");
        Switch nodeStreamsUdpSwitch = switchRow(tunnelForm,
                "UDP datagram", old != null && nodeStreamsUdp(old));
        styleEditSwitch(nodeStreamsUdpSwitch);
        editDivider(tunnelForm);
        // 拨动即落盘: 不等保存按钮, 关编辑界面不丢; 是当前节点且
        // 运行中则自动重连生效。新建节点 (idx<0) 无处落盘, 仍随
        // 保存按钮一起存。
        if (idx >= 0) {
            nodeStreamsUdpSwitch.setOnCheckedChangeListener((v, on) -> {
                try {
                    JSONObject cur = nodes.optJSONObject(idx);
                    if (cur == null) return;
                    cur.put("streamsUdp", on);
                    saveNodes();
                    toast("UDP datagram " + (on ? "开" : "关")
                            + (idx == nodeSel && CoreService.running
                                    ? ", 自动重连生效" : ", 已保存"));
                    if (idx == nodeSel)
                        scheduleAutoRestart("编辑当前节点 UDP datagram");
                } catch (Exception e) {
                    toast("保存失败: " + e.getMessage());
                }
            });
        }
        editNote(tunnelForm, "默认关; 开后 UDP 只发一次不进 FEC。");
        // 纯 IPv6 服务端标记: 服务端只有 IPv6、无 IPv4 出口
        // 时开; 强制 route.ipv6=tunnel, 纯 IPv4 站打不开。
        Switch nodePureV6Switch = switchRow(tunnelForm,
                "纯 IPv6 服务端 (无 IPv4 出口)", nodePureV6(old));
        styleEditSwitch(nodePureV6Switch);
        editDivider(tunnelForm);
        editNote(tunnelForm, "开后强制 IPv6 走隧道 (覆盖自动/禁止档), "
                + "网页走 IPv6, 纯 IPv4 站打不开, 须套 WARP/"
                + "中转双栈出口/NAT64。双栈服务端不要开。");
        // 切连接网络合并开关 (3910): 默认关, 打开同时
        // renew-flows+knock。存量无字段按生效 renew 显示,
        // 没拨动保存不写字段, 旧口径零变化 (CutNetPolicy)。
        final boolean[] cutNetTouched = {false};
        Switch nodeCutNetSwitch = switchRow(tunnelForm,
                "切连接网络", old != null && CutNetPolicy.switchInitial(
                        old.has("cutNet"), old.optBoolean("cutNet", false),
                        advTomlMode(old) ? advTomlTopValue(
                                old.optString("advToml", ""),
                                "renew-flows") : "",
                        advVal(old, "renew-flows"),
                        advLegacyTomlOnly(old)));
        styleEditSwitch(nodeCutNetSwitch);
        nodeCutNetSwitch.setOnCheckedChangeListener(
                (v, on) -> cutNetTouched[0] = true);
        editDivider(tunnelForm);
        editNote(tunnelForm, "默认关。连接被掐断的网络才开, "
                + "会更费电; 须 look 伪装节点 + 服务端 314.75。"
                + "普通网络开只添换连接 churn, 不要开。");
        nodeDisguiseSpinner.setOnItemSelectedListener(
                new AdapterView.OnItemSelectedListener() {
                    @Override public void onItemSelected(
                            AdapterView<?> parent, View view, int pos,
                            long id) {
                        // pos: 0 关闭 1 QUIC 2 obfs 3 TLS。同步域名
                        // 显隐; 新建节点且用户没手动拨过 hello 时,
                        // hello 跟随伪装 (QUIC 开, 其余关)。
                        syncDisguiseName.run();
                        if (old == null && !helloTouched[0]) {
                            helloSyncing[0] = true;
                            nodeHelloSwitch.setChecked(pos == 1);
                            helloSyncing[0] = false;
                        }
                    }
                    @Override public void onNothingSelected(
                            AdapterView<?> parent) {}
                });
        // paths 放节点里直接调 (不放设置, 也不埋折叠的常用参数):
        // 每节点单独存 adv.paths, 空/未设=App 默认 4 (官方 1 实测
        // 慢, 只有一条承载)。TOML 粘贴里写了 paths 时以粘贴为准
        // (粘贴优先), 这里显示实际生效值。
        String initPaths = "";
        if (old != null && advTomlMode(old))
            initPaths = advTomlTopValue(old.optString("advToml", ""),
                    "paths");
        if (initPaths.isEmpty() && old != null
                && !advLegacyTomlOnly(old))
            initPaths = advVal(old, "paths");
        int initPathsNum = 4;
        try {
            initPathsNum = Math.min(8, Math.max(1,
                    Integer.parseInt(initPaths.trim())));
        } catch (Exception ignored) {}
        // 多路径 +/- 步进 1–8 (默认 4): 左边人话显示几路, 右边 -/+。
        final int[] pathsVal = {initPathsNum};
        LinearLayout pathsRow = new LinearLayout(this);
        pathsRow.setOrientation(LinearLayout.HORIZONTAL);
        pathsRow.setGravity(Gravity.CENTER_VERTICAL);
        pathsRow.setMinimumHeight(dp(56));
        pathsRow.setPadding(dp(16), dp(4), dp(16), dp(4));
        TextView pathsLabel = text("", 15, TXT, false);
        pathsLabel.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        pathsRow.addView(pathsLabel);
        Button pathsMinus = new Button(this);
        pathsMinus.setText("−");
        Button pathsPlus = new Button(this);
        pathsPlus.setText("+");
        for (Button b : new Button[]{pathsMinus, pathsPlus}) {
            // -/+ 行内小按钮等大 40dp, 不再撑满行高。
            b.setTextSize(18 * uiScale);
            b.setTextColor(TXT);
            b.setAllCaps(false);
            b.setBackground(rippleBg(FIELD, dp(10)));
            LinearLayout.LayoutParams blp = new LinearLayout.LayoutParams(
                    dp(40), dp(40));
            blp.leftMargin = dp(8);
            b.setLayoutParams(blp);
            pathsRow.addView(b);
        }
        Runnable syncPaths = () -> {
            pathsLabel.setText("多路径并发：" + pathsVal[0] + " 路");
            pathsMinus.setEnabled(pathsVal[0] > 1);
            pathsPlus.setEnabled(pathsVal[0] < 8);
            pathsMinus.setAlpha(pathsVal[0] > 1 ? 1f : 0.35f);
            pathsPlus.setAlpha(pathsVal[0] < 8 ? 1f : 0.35f);
        };
        syncPaths.run();
        pathsMinus.setOnClickListener(v -> {
            if (pathsVal[0] > 1) pathsVal[0]--;
            syncPaths.run();
        });
        pathsPlus.setOnClickListener(v -> {
            if (pathsVal[0] < 8) pathsVal[0]++;
            syncPaths.run();
        });
        tunnelForm.addView(pathsRow);
        editDivider(tunnelForm);
        editNote(tunnelForm, "1–8 路, 默认 4 路。");
        // 隧道地址自定义: 空=10.9.0.2 不变; 客户端互通时各设备
        // 填不同 (如 10.9.0.3), IPv6 地址随之 fd09::3。旧服务端
        // (rc2.5/rc3) 填非默认地址也能连 (网关 NAT 整个 /24)。
        EditText nodeTunAddrEdit = input(old == null ? ""
                : old.optString("tunAddr", ""), "空=10.9.0.2");
        styleEditInput(nodeTunAddrEdit);
        editRow(tunnelForm, "隧道地址", nodeTunAddrEdit);
        editNote(tunnelForm,
                "空=10.9.0.2; 互通时各设备填不同, 如 10.9.0.3。");
        // 中转可选项: 空=直连; 填链密码=官方加密链, 服务器
        // 地址填中转机, 连接密钥仍是出口服务器的。
        // 回填生效链密码 (含旧 TOML via-password), 保真不 trim。
        EditText nodeViaEdit = input(old == null ? ""
                : effectiveVia(old), "空=直连");
        styleEditInput(nodeViaEdit);
        editRow(tunnelForm, "中转链密码", nodeViaEdit);
        editNote(tunnelForm, "空=直连; 填链密码=官方加密链, "
                + "服务器地址填中转机。链密码整条链同一个: 中转机、"
                + "落地机、App 都填同一个; 连接密钥是落地机的。"
                + "伪装须与中转/落地一致 (中转机、落地机、App "
                + "同一种伪装与域名); 中转 MTU 自动"
                + " (默认 1343, 改了 mtu 跟着变)。");
        // also 多地址 (官版): 同服务器其它 IP, 路径也试; 空=不用。
        EditText nodeAlsoEdit = input(old == null ? ""
                : nodeAlso(old), "空=不用, 如 1.2.3.4,[::1]:443");
        styleEditInput(nodeAlsoEdit);
        editRow(tunnelForm, "also 多地址", nodeAlsoEdit);
        editNote(tunnelForm, "同一服务器的其它 IP/IP:端口逗号分隔 "
                + "(只认 IP 不认域名, 官版 also=); "
                + "不能与中转同用。");

        // 常用参数 + 高级 TOML 粘贴: 高级表单堆已删, 常用只留
        // max-rate/hop (paths/伪装在上面隧道参数区下拉调);
        // 其余官方参数粘贴 TOML
        // 片段, 新参数不用等 App 升级界面 (核心认识即可)。
        // 旧节点 advMode=toml 是旧版 TOML-only 语义, 其 adv 为过期
        // 表单值不带入; 新保存写 advMode=both (常用与 TOML 都生效)。
        final boolean legacyTomlOnly = old != null
                && "toml".equals(old.optString("advMode", "form"))
                && !old.optString("advToml", "").trim().isEmpty();
        // 常用参数默认展开直接显示, 不折叠隐藏。
        LinearLayout advBox = new LinearLayout(this);
        advBox.setOrientation(LinearLayout.VERTICAL);
        tunnelForm.addView(advBox);
        Map<String, EditText> advFields = new HashMap<>();
        for (String[] prm : ADV_PARAMS) {
            // paths/look/look-name 已提到节点隧道参数区, 这里不重复露。
            if (!isCommonAdvKey(prm[0]) || "paths".equals(prm[0])
                    || "look".equals(prm[0])
                    || "look-name".equals(prm[0]))
                continue;
            EditText e = input(old == null || legacyTomlOnly
                    ? "" : advVal(old, prm[0]),
                    "max-rate".equals(prm[0]) ? "空=不限, 如 30M"
                            : "空=关, 如 10m");
            styleEditInput(e);
            advFields.put(prm[0], e);
            editRow(advBox, "max-rate".equals(prm[0])
                    ? "上行限速" : "端口跳跃时间", e);
        }
        // 高级 TOML 不挤在编辑页小框: 单独入口进全屏编辑页。
        // holder 存当前粘贴内容, 节点保存时走现有粘贴优先逻辑。
        final String[] advTomlHolder = {old == null ? ""
                : old.optString("advToml", "")};
        Button tomlEntry = new Button(this);
        tomlEntry.setTextSize(15 * uiScale);
        tomlEntry.setTextColor(SUB);
        tomlEntry.setAllCaps(false);
        tomlEntry.setGravity(Gravity.END | Gravity.CENTER_VERTICAL);
        tomlEntry.setPadding(dp(8), 0, 0, 0);
        tomlEntry.setBackground(rippleBg(Color.TRANSPARENT, dp(12)));
        tomlEntry.setMinHeight(dp(48));
        Runnable syncTomlEntry = () -> {
            String t = advTomlHolder[0].trim();
            tomlEntry.setText(t.isEmpty()
                    ? "无内容，点开看当前配置 ›"
                    : "有内容 · "
                            + t.split("\\n").length
                            + " 行，可清空恢复 ›");
        };
        syncTomlEntry.run();
        tomlEntry.setOnClickListener(v -> {
            String initial = advTomlHolder[0].trim();
            if (initial.isEmpty()) {
                // 无粘贴: 预填当前生效配置生成的 TOML (身份行不写)。
                try {
                    int rm = Math.min(2, Math.max(0,
                            prefs.getInt("ruleMode", 0)));
                    // 预填跟当前表单走: 传输/伪装跟单选。
                    int dNow = nodeDisguiseSpinner
                            .getSelectedItemPosition();
                    initial = old == null
                            ? "# 当前默认配置, 改完保存以这里为准\n"
                                    + "transport = \"" + TRANSPORT_VALUES[nodeTransportSpinner.getSelectedItemPosition()] + "\"\n"
                                    + "paths = 4\n"
                                    + (dNow == 1 ? "look = \"quic\"\n"
                                            : dNow == 3
                                                    ? "look = \"tls\"\n" : "")
                                    + (dNow == 1 || dNow == 3
                                            ? "# look-name = \"\"  # 伪装域名可空，空=核心自动选站\n"
                                            : "")
                                    + "\n[fec]\nenabled = true\n\n[obfs]\n"
                                    + "enabled = " + (dNow == 2)
                                    + "\n"
                            : "# 当前生效配置 (密码/服务器等身份字段已省略, 保存时自动忽略)\n"
                                    + buildConfigToml(old,
                                            old.optString("server", ""),
                                            "", 0, 0, true,
                                            new String[]{"split", "global",
                                                    "direct"}[rm], true);
                } catch (Exception e) {
                    initial = "";
                }
            }
            showTomlEditor(initial, advTomlHolder, syncTomlEntry);
        });
        editRow(advBox, "高级 TOML", tomlEntry);

        // 普通节点结构化表单: 导入 params 回填, 按类型/传输/安全显隐。
        LinearLayout proxyForm = new LinearLayout(this);
        proxyForm.setOrientation(LinearLayout.VERTICAL);
        Map<String, View> rows = new HashMap<>();
        Spinner netSpinner = spinner(NET_LABELS, Math.max(0,
                indexOf(NET_TYPES, fields.optString("type", "tcp"))));
        Spinner secSpinner = spinner(SEC_LABELS, Math.max(0,
                indexOf(SEC_TYPES, fields.optString("security", "none"))));
        rows.put("net", fieldRow(proxyForm, "传输方式", netSpinner));
        rows.put("sec", fieldRow(proxyForm, "安全", secSpinner));
        EditText sni = input(fields.optString("sni", ""), "SNI / serverName, 空=用服务器域名");
        rows.put("sni", fieldRow(proxyForm, "SNI", sni));
        EditText path = input(fields.optString("path", ""), "/path");
        rows.put("path", fieldRow(proxyForm, "路径 path", path));
        EditText host = input(fields.optString("host", ""), "Host 头 / xhttp host");
        rows.put("host", fieldRow(proxyForm, "Host", host));
        Spinner flowSpinner = valueSpinner(FLOW_VALUES,
                fields.optString("flow", ""));
        rows.put("flow", fieldRow(proxyForm, "Flow", flowSpinner));
        EditText pbk = input(fields.optString("pbk", ""), "Reality publicKey");
        rows.put("pbk", fieldRow(proxyForm, "Reality 公钥 pbk", pbk));
        EditText sid = input(fields.optString("sid", ""), "Reality shortId");
        rows.put("sid", fieldRow(proxyForm, "Reality shortId sid", sid));
        EditText spx = input(fields.optString("spx", ""), "spiderX, 如 /");
        rows.put("spx", fieldRow(proxyForm, "spiderX spx", spx));
        Spinner fpSpinner = valueSpinner(FP_VALUES,
                fields.optString("fp", ""));
        rows.put("fp", fieldRow(proxyForm, "uTLS 指纹 fp", fpSpinner));
        EditText alpn = input(fields.optString("alpn", ""), "h2,http/1.1");
        rows.put("alpn", fieldRow(proxyForm, "ALPN", alpn));
        Spinner methodSpinner = valueSpinner(SS_METHODS,
                fields.optString("method", "aes-256-gcm"));
        rows.put("method", fieldRow(proxyForm, "加密方式 method",
                methodSpinner));
        EditText mode = input(fields.optString("mode", ""),
                "xhttp: auto/stream-one/stream-up/packet-up; grpc: multi");
        rows.put("mode", fieldRow(proxyForm, "模式 mode", mode));
        EditText extra = input(fields.optString("extra", ""),
                "xhttp extra JSON, 如 {\"xmux\":{...}}");
        extra.setSingleLine(false);
        rows.put("extra", fieldRow(proxyForm, "xhttp extra (JSON)", extra));
        EditText serviceName = input(fields.optString("serviceName", ""),
                "gRPC serviceName");
        rows.put("serviceName", fieldRow(proxyForm,
                "gRPC serviceName", serviceName));
        EditText authority = input(fields.optString("authority", ""),
                "gRPC authority");
        rows.put("authority", fieldRow(proxyForm,
                "gRPC authority", authority));
        EditText headerType = input(fields.optString("headerType", ""),
                "tcp: none/http; kcp: none/srtp/utp/wechat-video");
        rows.put("headerType", fieldRow(proxyForm,
                "伪装头 headerType", headerType));
        EditText seed = input(fields.optString("seed", ""), "mKCP seed");
        rows.put("seed", fieldRow(proxyForm, "mKCP seed", seed));
        EditText encryption = input(fields.optString("encryption", ""),
                "none 或 VLESS encryption 串");
        rows.put("encryption", fieldRow(proxyForm,
                "VLESS encryption", encryption));
        Spinner pktSpinner = valueSpinner(PKT_VALUES,
                fields.optString("packetEncoding", ""));
        rows.put("packetEncoding", fieldRow(proxyForm,
                "packetEncoding", pktSpinner));
        EditText aid = input(fields.optString("aid", ""), "alterId, 一般 0");
        rows.put("aid", fieldRow(proxyForm, "VMess alterId (aid)", aid));
        Spinner scySpinner = valueSpinner(SCY_VALUES,
                fields.optString("scy", ""));
        rows.put("scy", fieldRow(proxyForm, "VMess 加密 scy", scySpinner));
        EditText ech = input(fields.optString("ech", ""), "ECH config list");
        rows.put("ech", fieldRow(proxyForm, "ECH (echConfigList)", ech));
        EditText pcs = input(fields.optString("pcs", ""),
                "证书 SHA256 (hex/base64)");
        rows.put("pcs", fieldRow(proxyForm,
                "pcs (pinnedPeerCertSha256)", pcs));
        EditText vcn = input(fields.optString("vcn", ""),
                "verifyPeerCertByName");
        rows.put("vcn", fieldRow(proxyForm, "vcn (证书校验名)", vcn));
        EditText advanced = input(advancedText,
                "表单外参数, 如 insecure=1&foo=bar");
        advanced.setSingleLine(false);
        rows.put("advanced", fieldRow(proxyForm, "高级参数", advanced));

        NodeFormListener formListener = new NodeFormListener(this,
                typeSpinner, netSpinner, secSpinner, tunnelForm, proxyForm,
                rows);
        typeSpinner.setOnItemSelectedListener(formListener);
        netSpinner.setOnItemSelectedListener(formListener);
        secSpinner.setOnItemSelectedListener(formListener);
        updateNodeFormVisibility(typeSpinner, netSpinner, secSpinner,
                tunnelForm, proxyForm, rows);

        LinearLayout basicCard = editCard(form, "基本配置");
        styleEditSpinner(typeSpinner);
        editRow(basicCard, "协议", typeSpinner);
        styleEditInput(remark);
        editRow(basicCard, "节点名称", remark);
        styleEditInput(server);
        editRow(basicCard, "服务器地址", server);
        styleEditInput(serverPort);
        editRow(basicCard, "服务器端口", serverPort);
        styleEditInput(password);
        editRow(basicCard, "连接密钥", password);
        LinearLayout tunnelCard = editCard(form, "高级网络选项");
        tunnelCard.addView(tunnelForm);
        LinearLayout proxyCard = editCard(form, "传输与安全");
        proxyCard.addView(proxyForm);
        // 隧道/普通表单整卡显隐与内层一致 (监听器切 tunnelForm/proxyForm,
        // 这里用观察者同步卡片可见性)。
        View tunnelHead = form.getChildAt(form.indexOfChild(tunnelCard) - 1);
        View proxyHead = form.getChildAt(form.indexOfChild(proxyCard) - 1);
        tunnelForm.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, orr, ob) -> {
            tunnelCard.setVisibility(tunnelForm.getVisibility());
            tunnelHead.setVisibility(tunnelForm.getVisibility());
        });
        proxyForm.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, orr, ob) -> {
            proxyCard.setVisibility(proxyForm.getVisibility());
            proxyHead.setVisibility(proxyForm.getVisibility());
        });
        tunnelCard.setVisibility(tunnelForm.getVisibility());
        tunnelHead.setVisibility(tunnelForm.getVisibility());
        proxyCard.setVisibility(proxyForm.getVisibility());
        proxyHead.setVisibility(proxyForm.getVisibility());

        // 全屏编辑页: 顶栏返回/标题/保存, 表单滚动。
        Dialog dlg = new Dialog(this);
        dlg.requestWindowFeature(Window.FEATURE_NO_TITLE);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(BG);
        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setPadding(dp(8), dp(10), dp(16), dp(6));
        // 顶栏不透明 + 高于滚动区卡片的 elevation: 滚动时卡片
        // (自带 elevation 阴影) 不钻到标题栏下、不与标题重叠。
        topBar.setBackgroundColor(BG);
        topBar.setElevation(dp(6));
        // 旧风格顶栏: 返回箭头+标题左对齐+保存胶囊; 按钮统一高
        // 48dp (与 paths -/+ 同高), 保存字 16sp 同 paths。
        Button backBtn = new Button(this);
        backBtn.setText("←");
        backBtn.setTextSize(22 * uiScale);
        backBtn.setTextColor(TXT);
        backBtn.setAllCaps(false);
        backBtn.setBackground(rippleBg(Color.TRANSPARENT, dp(999)));
        backBtn.setMinWidth(dp(48)); backBtn.setMinHeight(dp(48));
        backBtn.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        backBtn.setOnClickListener(v -> dlg.dismiss());
        topBar.addView(backBtn);
        TextView editTitle = text(idx >= 0 ? "编辑节点" : "添加节点", 20, TXT, true);
        editTitle.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        topBar.addView(editTitle);
        Button saveBtn = new Button(this);
        saveBtn.setText("保存");
        saveBtn.setTextSize(16 * uiScale);
        saveBtn.setTextColor(Color.WHITE);
        saveBtn.setTypeface(Typeface.DEFAULT_BOLD);
        saveBtn.setAllCaps(false);
        saveBtn.setBackground(rippleBg(BTNBG, dp(999)));
        saveBtn.setElevation(dp(3));
        saveBtn.setMinWidth(dp(84)); saveBtn.setMinHeight(dp(48));
        saveBtn.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        topBar.addView(saveBtn);
        root.addView(topBar);
        // 顶栏下分隔线, 与滚动内容分界清楚。
        View topDivider = new View(this);
        topDivider.setBackgroundColor(alphaOf(OUTLINE, 90));
        topDivider.setElevation(dp(6));
        root.addView(topDivider, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(1)));
        ScrollView sv = new ScrollView(this);
        sv.setBackgroundColor(BG);
        sv.setClipToPadding(true);
        sv.setClipChildren(true);
        sv.addView(form);
        root.addView(sv, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        dlg.setContentView(root);
        Window dw = dlg.getWindow();
        if (dw != null) {
            dw.setBackgroundDrawable(new android.graphics.drawable.ColorDrawable(BG));
            dw.setLayout(WindowManager.LayoutParams.MATCH_PARENT,
                    WindowManager.LayoutParams.MATCH_PARENT);
            dw.setWindowAnimations(android.R.style.Animation_Translucent);
        }
        saveBtn.setOnClickListener(v -> {
                    String hostIn = server.getText().toString().trim();
                    String portIn = serverPort.getText().toString().trim();
                    // 地址框粘了 [v6]:端口 且端口框空: 自动拆开。
                    if (portIn.isEmpty() && hostIn.startsWith("[")) {
                        String[] hpIn = splitHostPortLenient(hostIn);
                        if (!hpIn[1].isEmpty()) {
                            hostIn = hpIn[0]; portIn = hpIn[1];
                        }
                    }
                    if (hostIn.startsWith("[") && hostIn.endsWith("]"))
                        hostIn = hostIn.substring(1,
                                hostIn.length() - 1).trim();
                    String srv = hostPortText(hostIn, portIn);
                    String type = NODE_TYPES[typeSpinner.getSelectedItemPosition()];
                    try {
                        if (hostIn.isEmpty())
                            throw new Exception("服务器地址为空");
                        int portNum;
                        try {
                            portNum = Integer.parseInt(portIn);
                        } catch (Exception e2) {
                            throw new Exception("服务器端口不对: "
                                    + portIn);
                        }
                        if (portNum < 1 || portNum > 65535)
                            throw new Exception("服务器端口须 1-65535");
                        srv = hostPortText(hostIn,
                                String.valueOf(portNum));
                        splitHostPort(srv);
                        JSONObject n = new JSONObject();
                        String r = remark.getText().toString().trim();
                        n.put("type", type);
                        n.put("remark", r.isEmpty() ? hostIn : r);
                        n.put("server", srv);
                        n.put("password", password.getText().toString());
                        if ("tsubasa".equals(type)) {
                            // 隧道 params 原样保留, 中转链密码以
                            // 编辑框为准 (空=直连, 删键; 保真不
                            // trim, 首尾空格是密码本身)。
                            JSONObject tp2 = new JSONObject(
                                    oldParams.toString());
                            tp2.remove("via-password");
                            String viaIn = nodeViaEdit.getText()
                                    .toString();
                            if (viaIn.isEmpty()) tp2.remove("via");
                            else tp2.put("via", viaIn);
                            n.put("params", tp2);
                        } else {
                            String net = NET_TYPES[
                                    netSpinner.getSelectedItemPosition()];
                            String sec = SEC_TYPES[
                                    secSpinner.getSelectedItemPosition()];
                            JSONObject visible = new JSONObject();
                            if (fieldVisible(type, net, sec, "net")) {
                                visible.put("type", net);
                                visible.put("security", sec);
                            }
                            Map<String, EditText> textFields =
                                    new HashMap<>();
                            textFields.put("sni", sni);
                            textFields.put("path", path);
                            textFields.put("host", host);
                            textFields.put("pbk", pbk);
                            textFields.put("sid", sid);
                            textFields.put("spx", spx);
                            textFields.put("alpn", alpn);
                            textFields.put("mode", mode);
                            textFields.put("extra", extra);
                            textFields.put("serviceName", serviceName);
                            textFields.put("authority", authority);
                            textFields.put("headerType", headerType);
                            textFields.put("seed", seed);
                            textFields.put("encryption", encryption);
                            textFields.put("aid", aid);
                            textFields.put("ech", ech);
                            textFields.put("pcs", pcs);
                            textFields.put("vcn", vcn);
                            for (Map.Entry<String, EditText> e
                                    : textFields.entrySet()) {
                                if (fieldVisible(type, net, sec, e.getKey())) {
                                    visible.put(e.getKey(), e.getValue()
                                            .getText().toString().trim());
                                }
                            }
                            Map<String, Spinner> spinnerFields =
                                    new HashMap<>();
                            spinnerFields.put("flow", flowSpinner);
                            spinnerFields.put("fp", fpSpinner);
                            spinnerFields.put("method", methodSpinner);
                            spinnerFields.put("packetEncoding", pktSpinner);
                            spinnerFields.put("scy", scySpinner);
                            for (Map.Entry<String, Spinner> e
                                    : spinnerFields.entrySet()) {
                                if (fieldVisible(type, net, sec, e.getKey())) {
                                    visible.put(e.getKey(),
                                            spinnerValue(e.getValue()));
                                }
                            }
                            JSONObject advancedParams = parseQuery(
                                    advanced.getText().toString().trim());
                            JSONObject assembled = assembleParams(
                                    oldParams, advancedParams, visible);
                            // 非 tsubasa 节点残留链密码清掉, 不存
                            // 不导出 (切类型带过来的也清)。
                            assembled.remove("via");
                            assembled.remove("via-password");
                            assembled.remove("also");
                            assembled.remove("hello");
                            n.put("params", assembled);
                        }
                        n.put("fec", nodeFecSwitch.isChecked());
                        // 伪装单选: 只有选 obfs 才 obfs 开, 其余恒关。
                        int disguise = nodeDisguiseSpinner
                                .getSelectedItemPosition();
                        n.put("obfs", disguise == 2);
                        n.put("cc", nodeCcSwitch.isChecked());
                        n.put("streams", nodeStreamsSwitch.isChecked());
                        n.put("streamsUdp", nodeStreamsUdpSwitch.isChecked());
                        n.put("transport", TRANSPORT_VALUES[
                                nodeTransportSpinner
                                        .getSelectedItemPosition()]);
                        String alsoVal = nodeAlsoEdit.getText()
                                .toString().trim();
                        if ("tsubasa".equals(type))
                            validateAlso(alsoVal, TRANSPORT_VALUES[
                                    nodeTransportSpinner
                                            .getSelectedItemPosition()],
                                    !nodeViaEdit.getText().toString()
                                            .isEmpty());
                        // also 只对 tsubasa 节点落盘, 非隧道节点
                        // 恒空不残留 (同 hello 口径)。
                        n.put("also", "tsubasa".equals(type)
                                ? alsoVal : "");
                        // hello 只存 tsubasa 节点字段 (布尔);
                        // 非 tsubasa 恒关不残留。look 关/obfs
                        // 时也存, 切回伪装自动生效 (保存后
                        // toast 明说当前不生效, 不静默)。
                        n.put("hello", "tsubasa".equals(type)
                                && nodeHelloSwitch.isChecked());
                        n.put("pureV6", "tsubasa".equals(type)
                                && nodePureV6Switch.isChecked());
                        // 切连接网络开关落盘: 新节点/已有字段/
                        // 拨动过才写; 存量没拨动不写字段,
                        // 旧 adv/粘贴口径原样保留不误开不误关。
                        if ("tsubasa".equals(type)
                                && CutNetPolicy.shouldWriteField(
                                        old != null && old.has("cutNet"),
                                        cutNetTouched[0], old == null))
                            n.put("cutNet",
                                    nodeCutNetSwitch.isChecked());
                        JSONObject cleanParams = n.optJSONObject("params");
                        if (cleanParams != null) {
                            cleanParams.remove("also");
                            cleanParams.remove("hello");
                            n.put("params", cleanParams);
                        }
                        String tunAddr = nodeTunAddrEdit.getText()
                                .toString().trim();
                        if (!tunAddr.isEmpty())
                            parseTunAddr(tunAddr); // 坏值保存时就报
                        n.put("tunAddr", tunAddr);
                        String nodeFecTarget = nodeFecTargetEdit.getText()
                                .toString().trim();
                        if (!nodeFecTarget.isEmpty()) {
                            if (!validFecTarget(nodeFecTarget))
                                throw new Exception("FEC 残余丢包目标须 "
                                        + "0 到 0.1 之间 (不含 0), 如 "
                                        + "0.001/0.0005, 当前 "
                                        + nodeFecTarget);
                            nodeFecTarget = normalizeFecTarget(
                                    nodeFecTarget);
                        }
                        n.put("fecTarget", nodeFecTarget);
                        JSONObject adv = new JSONObject();
                        // 界面已删的高级键保留旧值不丢; 旧 TOML-only
                        // 节点的过期表单 adv 不带入 (以 TOML 为准)。
                        if (old != null && !legacyTomlOnly) {
                            JSONObject oldAdv = nodeAdv(old);
                            Iterator<String> ak = oldAdv.keys();
                            while (ak.hasNext()) {
                                String k = ak.next();
                                // 旧 adv 死键迁移忽略不带入:
                                // tcp-sni/tcp-insecure/cc.compete/
                                // failover/diag/sni/transport。
                                if (isDeadAdvKey(k)) continue;
                                adv.put(k, oldAdv.optString(k, ""));
                            }
                        }
                        for (Map.Entry<String, EditText> e
                                : advFields.entrySet()) {
                            String av = e.getValue().getText()
                                    .toString().trim();
                            if (av.isEmpty()) adv.remove(e.getKey());
                            else adv.put(e.getKey(), av);
                        }
                        // 伪装单选落盘: QUIC 写 look+look-name,
                        // 关闭/obfs 清 look (look-name 保留 typed 值,
                        // 切回 QUIC 不用重填, 核心无 look 时忽略)。
                        // TOML 粘贴写了 look 时生成配置仍粘贴优先
                        // (粘贴 look=tls 保留, 联动校验统一拦不配组合)。
                        if ("tsubasa".equals(type)) {
                            if (disguise == 1 || disguise == 3) {
                                adv.put("look", disguise == 3
                                        ? "tls" : "quic");
                                String ln = ImportPolicy.normalizeSni(
                                        nodeLookNameEdit.getText()
                                                .toString());
                                if (ln.isEmpty())
                                    adv.remove("look-name");
                                else adv.put("look-name", ln);
                            } else {
                                adv.remove("look");
                                String ln = ImportPolicy.normalizeSni(
                                        nodeLookNameEdit.getText()
                                                .toString());
                                if (!ln.isEmpty())
                                    adv.put("look-name", ln);
                            }
                        }
                        // 节点 paths 下拉 (隧道参数区): 每节点单独存。
                        // TOML 粘贴写了 paths 时生成配置仍粘贴优先。
                        if ("tsubasa".equals(type)) {
                            adv.put("paths",
                                    String.valueOf(pathsVal[0]));
                        }
                        // 整份官方配置也可粘: 身份键自动去掉, 粘贴
                        // 优先覆盖常用/开关/默认, 同键最后一遍为准。
                        String advTomlText = normalizeAdvToml(
                                advTomlHolder[0].trim(),
                                !adv.optString("look", "").trim().isEmpty()
                                        && !"none".equals(adv.optString(
                                                "look", "").trim()));
                        String advWarn = advTomlText.isEmpty() ? ""
                                : validateAdvToml(advTomlText, adv);
                        {
                            java.util.List<String> notes9 =
                                    advTomlNormalizeNotes(
                                            advTomlHolder[0].trim());
                            if (!notes9.isEmpty())
                                advWarn = (advWarn.isEmpty() ? ""
                                        : advWarn + "; ")
                                        + String.join("; ", notes9);
                        }
                        // TOML via-password 迁移生效: 整份官方
                        // 配置粘贴的链密码进 params.via (编辑框
                        // 为空时采用, 不静默不开), TOML 里剥掉
                        // 只留一份防导出带旧密码。编辑框与新粘贴
                        // 不一致明说拦截; 旧节点 TOML 未改动时以
                        // 编辑框为准 (回填的就是它)。
                        {
                            String tomlVia = advTomlTopValueRaw(
                                    advTomlText, "via-password");
                            adv.remove("via-password");
                            if (tomlVia != null
                                    && !tomlVia.isEmpty()) {
                                advTomlText = ViaGuard.stripTopKey(
                                        advTomlText, "via-password")
                                        .trim();
                                if ("tsubasa".equals(type)) {
                                    JSONObject pp = n.optJSONObject(
                                            "params");
                                    String boxVia = pp == null ? ""
                                            : pp.optString("via", "");
                                    String oldTomlVia = old == null
                                            ? null
                                            : advTomlTopValueRaw(old
                                                    .optString(
                                                            "advToml",
                                                            ""),
                                                    "via-password");
                                    if (boxVia.isEmpty()) {
                                        pp.put("via", tomlVia);
                                        toast("高级 TOML 的 "
                                                + "via-password 已生效"
                                                + "为中转链密码");
                                    } else if (!boxVia.equals(tomlVia)
                                            && !tomlVia.equals(
                                                    oldTomlVia)) {
                                        throw new Exception(
                                                "中转链密码不一致: "
                                                + "编辑框与高级 TOML "
                                                + "via-password 不是"
                                                + "同一个, 请只留一个");
                                    }
                                }
                            }
                        }
                        // 常用/保留值先校验类型, 坏值保存时就报。
                        advFormToToml(adv);
                        n.put("adv", adv);
                        n.put("advMode", advTomlText.isEmpty()
                                ? "form" : "both");
                        n.put("advToml", advTomlText);
                        // via/look 联动统一校验 (保存)。
                        validateViaTransport(n);
                        // look 与 obfs 不共用 (官方): look 开自动关 obfs。
                        // 粘贴优先: 先认粘贴里的 look/look-name。
                        // look=tls 保留不迁移, 联动校验已在上方统一拦。
                        String look = advTomlTopValue(advTomlText, "look")
                                .toLowerCase(Locale.ROOT);
                        if (look.isEmpty())
                            look = adv.optString("look", "").trim()
                                    .toLowerCase(Locale.ROOT);
                        String lookWarn = null;
                        if (!look.isEmpty() && !"none".equals(look)) {
                            String lookName = advTomlTopValue(
                                    advTomlText, "look-name");
                            if (lookName.isEmpty()) lookName =
                                    adv.optString("look-name", "").trim();
                            // 313.33: look-name 可空, 空=核心从29个
                            // 站点自动选, 被拦自动换名+端口
                            // (服务端须 Linux+313.33); 填了照旧。
                            if (!"quic".equals(look)
                                    && !"tls".equals(look))
                                throw new Exception("look 只支持 "
                                        + "quic/tls, 当前 " + look);
                            // 黑名单只提醒不拦截 (li 定)。
                            lookWarn = ViaGuard.lookNameWarning(lookName);
                            n.put("obfs", false);
                        }
                        if (old != null && srv.equals(old.optString("server", ""))
                                && old.has("delayMs")) {
                            n.put("delayMs", old.optLong("delayMs", -1));
                            n.put("delayAt", old.optLong("delayAt", 0));
                        }
                        if (!"tsubasa".equals(type)) {
                            proxyOutboundJson(n, 1080); // 校验参数
                        } else if (n.optString("password").isEmpty()) {
                            throw new Exception("隧道节点密码为空");
                        }
                        boolean affectsCurrent = idx < 0 || idx == nodeSel;
                        if (idx >= 0) nodes.put(idx, n);
                        else { nodes.put(n); nodeSel = nodes.length() - 1; }
                        saveNodes();
                        rebuildNodeList();
                        refreshHome();
                        if (affectsCurrent) scheduleAutoRestart(
                                idx >= 0 ? "编辑当前节点" : "新增并选中节点");
                        dlg.dismiss();
                        if (!advWarn.isEmpty())
                            toast("高级 TOML: " + advWarn);
                        else if (lookWarn != null) toast(lookWarn);
                        else if (n.optBoolean("hello", false)
                                && !ViaGuard.helloEffective(true, look))
                            toast("浏览器握手 hello 已保存, "
                                    + "当前未开 QUIC/TLS 伪装, "
                                    + "暂不生效");
                    } catch (Exception e) { toast("保存失败: " + e.getMessage()); }
                });
        dlg.show();
    }

    private static String hostOf(String server) {
        int c = server.lastIndexOf(':');
        return c > 0 ? server.substring(0, c) : server;
    }

    // ---------- tabs / home ----------

    private void showTab(int idx) {
        boolean changed = curTab != idx;
        if (changed && (curTab == 3 || curTab == 7) && idx != curTab) {
            // 离开设置页先失焦关键盘 (触发失焦保存/补重启),
            // 未保存的手动规则文本留在输入框里不丢。
            View f = getCurrentFocus();
            if (f instanceof EditText) {
                f.clearFocus();
                InputMethodManager imm = (InputMethodManager)
                        getSystemService(Context.INPUT_METHOD_SERVICE);
                if (imm != null) {
                    imm.hideSoftInputFromWindow(f.getWindowToken(), 0);
                }
            }
        }
        curTab = idx;
        if (toggleBar != null) {
            toggleBar.setVisibility(idx == 0 ? View.VISIBLE : View.GONE);
        }
        saveSettingsQuiet();
        // 只挂当前页, 其余摘下: 隐藏页不进 view hierarchy,
        // 不参与 traversal/合成。切页无 220ms 动画 (120Hz 下
        // 一次切页约 26 帧突发, gfxinfo 成串帧来源之一)。
        if (pageContainer != null && idx < pages.length) {
            View pg = pages[idx];
            if (pg.getParent() != pageContainer) {
                pageContainer.removeAllViews();
                pg.setVisibility(View.VISIBLE);
                pg.setAlpha(1f);
                pg.setTranslationY(0f);
                pageContainer.addView(pg);
            }
        }
        for (int i = 0; i < 4; i++) {
            tabBtns[i].setTextColor(i == idx ? ACCENT : SUB);
            tabBtns[i].setBackground(i == idx
                    ? rounded(CHIPBG, dp(999)) : null);
            tabBtns[i].setTypeface(i == idx
                    ? Typeface.DEFAULT_BOLD : Typeface.DEFAULT);
        }
        if (idx == 0) {
            // 回主页第一秒立即查 + 开新快查窗, 未出数 700ms 续查。
            lastControlPollAt = 0;
            fastEpisodeStartAt = System.currentTimeMillis();
            refreshHome(); paintHomeStatsCache(); pollStatus();
            scheduleNextTick();
        } else {
            // 非主页停 tick/补查, 不在后台页空转轮询。
            statusHandler.removeCallbacks(tickRunnable);
            statusHandler.removeCallbacks(controlPendingPoll);
        }
        if (idx == 1) rebuildNodeList();
        if (idx == 2) rebuildLogView();
        if (idx == 3) {
            // 编辑期间暂停的设置页小字刷新, 进页时补上。
            refreshAppEntry();
            refreshVersions();
            refreshGeodataStatus();
        }
    }

    // 面板省电: 值没变不 setText/setTextColor/setVisibility。
    // TextView.setText 即使同值也触发 requestLayout+整窗 relayout,
    // 每秒 tick 无条件刷十余个控件是前台 10.6% 单核的主因之一。
    private static void setTextIfChanged(TextView v, String t) {
        if (v == null) return;
        CharSequence cur = v.getText();
        if (cur == null ? t != null : !cur.toString().equals(t)) v.setText(t);
    }
    // 速度格: 上下两行 (↑上行/↓下行, 单位 MB/s 在标签),
    // 按最长行长度分档字号防截断 (替代 AutoSize), 档位不变
    // 不调 setTextSize; 量化后同档字符串不变, setTextIfChanged
    // 不重绘, 面板不回升常驻刷新。
    private int lastSpeedTier = -1;
    private void setSpeedText(String t) {
        if (speedView == null) return;
        if (t == null || t.trim().isEmpty()) t = "\u2191--\n\u2193--";
        int len = 0;
        if (t != null) {
            // 两行补齐等宽 (空格补在箭头后): 等宽字体下箭头与
            // 小数点上下对齐, 数字变化不左右跳。
            String[] lines = t.split("\n", -1);
            for (String line : lines) len = Math.max(len, line.length());
            if (lines.length == 2 && lines[0].length() != lines[1].length()) {
                StringBuilder sb = new StringBuilder();
                for (int i = 0; i < 2; i++) {
                    if (i > 0) sb.append('\n');
                    String line = lines[i];
                    sb.append(line.charAt(0));
                    for (int k = line.length(); k < len; k++) sb.append(' ');
                    sb.append(line.substring(1));
                }
                t = sb.toString();
            }
        }
        // 速度两行 10sp + 行距 0.9 排进 30dp 数值区 (原长方形
        // 总高不变), ↓ 行完整不裁; 超长才再降档防横向截断。
        int tier = len <= 6 ? 0 : len <= 7 ? 1 : len <= 8 ? 2 : 3;
        if (tier != lastSpeedTier) {
            lastSpeedTier = tier;
            float sp = tier == 0 ? 10f : tier == 1 ? 9.5f : tier == 2 ? 8.5f : 8f;
            speedView.setTextSize(sp * uiScale);
        }
        setTextIfChanged(speedView, t);
    }
    // 已修复格: 单行 recovered/delivered, 短数同其余格
    // 14sp; 长计数按长度降档防截断 (替代 AutoSize),
    // 档位不变不调 setTextSize, 不触发整页 relayout。
    private int lastRecoveredTier = -1;
    private void setRecoveredText(String t) {
        if (recoveredView == null) return;
        if (t == null || t.trim().isEmpty()) t = "--";
        int len = t.length();
        int tier = len <= 7 ? 0 : len <= 9 ? 1 : len <= 11 ? 2
                : len <= 13 ? 3 : len <= 15 ? 4 : 5;
        if (tier != lastRecoveredTier) {
            lastRecoveredTier = tier;
            float sp = tier == 0 ? 14f : tier == 1 ? 12f
                    : tier == 2 ? 10.5f : tier == 3 ? 9f
                    : tier == 4 ? 8f : 7f;
            recoveredView.setTextSize(sp * uiScale);
        }
        setTextIfChanged(recoveredView, t);
    }
    // 字节差分 -> MB/s 量化文本: 0 显示 0.00, 非零但不足
    // 0.01 显示 <0.01 不假 0; >=100 整数, >=10 一位小数,
    // 其余两位小数。同档文本不变即不重绘。
    private static String formatSpeedMBps(long deltaBytes, long dtMs) {
        if (deltaBytes <= 0 || dtMs <= 0) return "0.00";
        double mbps = deltaBytes * 1000.0 / dtMs / 1048576.0;
        if (mbps < 0.005) return "<0.01";
        if (mbps >= 100) return String.format(Locale.US, "%.0f", mbps);
        if (mbps >= 10) return String.format(Locale.US, "%.1f", mbps);
        return String.format(Locale.US, "%.2f", mbps);
    }
    private static void setColorIfChanged(TextView v, int c) {
        if (v != null && v.getCurrentTextColor() != c) v.setTextColor(c);
    }
    private static void setVisIfChanged(View v, int vis) {
        if (v != null && v.getVisibility() != vis) v.setVisibility(vis);
    }
    private String lastToggleKey = null;

    // 多路径轨道渲染: pathsJson 为 control paths 数组原文, 空/无数据整卡隐藏。
    // 只在 UI 线程调用; 内容没变不重建行, 避免每秒 tick 抖动。
    // 显示签名: id/死活/活跃/rtt/上丢包(0.1% 量化)/
    // 条宽占比(2% 量化)。计数 sent/received 本身不显示,
    // 只影响条宽, 量化后签名不变就不重绘。
    private String pathsSignature(JSONArray arr) {
        if (arr == null || arr.length() == 0) return "";
        long maxTotal = 1;
        for (int i = 0; i < arr.length(); i++) {
            JSONObject pa = arr.optJSONObject(i);
            if (pa == null) continue;
            long total = Math.max(0, pa.optLong("sent", 0))
                    + Math.max(0, pa.optLong("received", 0));
            if (total > maxTotal) maxTotal = total;
        }
        StringBuilder sb = new StringBuilder(arr.length() * 24);
        for (int i = 0; i < arr.length(); i++) {
            JSONObject pa = arr.optJSONObject(i);
            if (pa == null) { sb.append("x;"); continue; }
            long total = Math.max(0, pa.optLong("sent", 0))
                    + Math.max(0, pa.optLong("received", 0));
            float frac = total <= 0 ? 0f
                    : Math.max(0.04f, (float) total / maxTotal);
            sb.append(pa.optInt("id", i)).append(',')
              .append(pa.optBoolean("dead", false) ? 1 : 0)
              .append(pa.optBoolean("active", false) ? 1 : 0).append(',')
              .append(Math.round(pa.optDouble("rtt_ms", 0) / 10)).append(',')
              .append(pa.optBoolean("active_in", false) ? 1 : 0).append(',')
              .append(Double.isNaN(upLossOf(pa)) ? -1 : Math.round(upLossOf(pa) * 1000)).append(',')
              .append(Double.isNaN(downLossOf(pa)) ? -1 : Math.round(downLossOf(pa) * 1000)).append(',')
              .append(Math.round(frac * 20)).append(';'); // 条宽5%档 (正式版)
        }
        return sb.toString();
    }

    // paths 数组直传渲染, 不再 paths.toString() 序列化后
    // renderPaths 再 new JSONArray 解析一遍; 签名只含显示
    // 相关字段的量化值, 签名不变直接返回 (每秒 tick 零成本)。
    private void renderPaths(JSONArray arr, String sig) {
        if (pathsCard == null || curTab != 0) return;
        String s2 = sig == null ? "" : sig;
        // 签名同但卡片被隐藏/行被清时必须重渲, 否则轨道空白。
        boolean consistent = arr == null || arr.length() == 0
                ? pathsCard.getVisibility() == View.GONE
                : pathsCard.getVisibility() == View.VISIBLE
                        && pathsRows.getChildCount() == arr.length();
        if (s2.equals(lastPathsSig) && consistent) return;
        lastPathsSig = s2;
        if (arr == null || arr.length() == 0) {
            setVisIfChanged(pathsCard, View.GONE);
            if (pathsRows.getChildCount() > 0) pathsRows.removeAllViews();
            return;
        }
        long maxTotal = 1;
        for (int i = 0; i < arr.length(); i++) {
            JSONObject pa = arr.optJSONObject(i);
            if (pa == null) continue;
            long total = Math.max(0, pa.optLong("sent", 0))
                    + Math.max(0, pa.optLong("received", 0));
            if (total > maxTotal) maxTotal = total;
        }
        int activeCount = 0;
        // 行复用: 轨道数不变时只更新文字/条宽, 不每 3 秒
        // removeAllViews 重建整表 (每行 7 个 View+drawable)。
        boolean reuse = pathsRows.getChildCount() == arr.length();
        if (!reuse) pathsRows.removeAllViews();
        for (int i = 0; i < arr.length(); i++) {
            JSONObject pa = arr.optJSONObject(i);
            if (pa == null) continue;
            boolean dead = pa.optBoolean("dead", false);
            boolean activeOut = pa.optBoolean("active", false) && !dead;
            boolean activeIn = pa.optBoolean("active_in", false) && !dead;
            boolean active = activeOut || activeIn;
            if (active) activeCount++;
            int id = pa.optInt("id", i);
            if (reuse) {
                LinearLayout row = (LinearLayout) pathsRows.getChildAt(i);
                setTextIfChanged((TextView) row.getChildAt(0), "轨道 " + (id + 1));
                TextView status = (TextView) row.getChildAt(1);
                setTextIfChanged(status, "● " + (dead ? "已死"
                        : active ? "活跃" : "未用"));
                setColorIfChanged(status, dead ? Color.rgb(220, 90, 90)
                        : active ? GOOD : SUB);
                long total = Math.max(0, pa.optLong("sent", 0))
                        + Math.max(0, pa.optLong("received", 0));
                float frac = total <= 0 ? 0f
                        : Math.max(0.04f, (float) total / maxTotal);
                frac = Math.round(frac * 20) / 20f; // 量化 5% 步进 (正式版)
                FrameLayout bar = (FrameLayout) row.getChildAt(2);
                View fill = bar.getChildAt(0);
                // scaleX 是变换不是布局: 条宽变化只重绘, 不再
                // 改 weight 触发整行/整页 relayout。
                if (Math.abs(fill.getScaleX() - frac) > 0.001f) {
                    fill.setScaleX(frac);
                }
                if (!Boolean.valueOf(active).equals(fill.getTag())) {
                    fill.setTag(active);
                    fill.setBackground(rounded(active ? GOOD : SUB, dp(3)));
                }
                double rttMs = pa.optDouble("rtt_ms", 0);
                setTextIfChanged((TextView) row.getChildAt(3),
                        rttMs >= 10 && rttMs <= 5000 ? Math.round(rttMs) + " ms" : "-- ms");
                // Official track loss / loss_in; absent
                // until measured renders official dash.
                setTextIfChanged((TextView) row.getChildAt(4),
                        pathLossText(pa));
                continue;
            }
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setPadding(0, dp(3), 0, dp(3));
            TextView name = text("轨道 " + (id + 1), 12, TXT, false);
            name.setSingleLine(true);
            name.setLayoutParams(new LinearLayout.LayoutParams(dp(44),
                    ViewGroup.LayoutParams.WRAP_CONTENT));
            row.addView(name);
            int statusColor = dead ? Color.rgb(220, 90, 90)
                    : active ? GOOD : SUB;
            TextView status = text("● " + (dead ? "已死"
                    : active ? "活跃" : "未用"), 11, statusColor, false);
            status.setSingleLine(true);
            status.setLayoutParams(new LinearLayout.LayoutParams(dp(50),
                    ViewGroup.LayoutParams.WRAP_CONTENT));
            row.addView(status);
            // 条形: 本轨收发包总量相对最忙轨道的占比。
            long total = Math.max(0, pa.optLong("sent", 0))
                    + Math.max(0, pa.optLong("received", 0));
            float frac = total <= 0 ? 0f
                    : Math.max(0.04f, (float) total / maxTotal);
            FrameLayout bar = new FrameLayout(this);
            bar.setBackground(rounded(FIELD, dp(3)));
            LinearLayout.LayoutParams barLp = new LinearLayout.LayoutParams(0,
                    dp(5), 1f);
            barLp.leftMargin = dp(6);
            barLp.rightMargin = dp(10);
            bar.setLayoutParams(barLp);
            View fill = new View(this);
            fill.setTag(active);
            fill.setBackground(rounded(active ? GOOD : SUB, dp(3)));
            fill.setLayoutParams(new FrameLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT));
            fill.setPivotX(0f);
            fill.setScaleX(Math.round(frac * 20) / 20f);
            bar.addView(fill);
            row.addView(bar);
            double rttMs = pa.optDouble("rtt_ms", 0);
            TextView rtt = text(rttMs >= 10 && rttMs <= 5000 ? Math.round(rttMs) + " ms" : "-- ms",
                    11, TXT, false);
            rtt.setSingleLine(true);
            rtt.setTypeface(Typeface.MONOSPACE);
            rtt.setGravity(Gravity.END);
            rtt.setLayoutParams(new LinearLayout.LayoutParams(dp(54),
                    ViewGroup.LayoutParams.WRAP_CONTENT));
            row.addView(rtt);
            TextView loss = text(pathLossText(pa), 11, SUB, false);
            loss.setSingleLine(true);
            loss.setEllipsize(null);
            loss.setTypeface(Typeface.MONOSPACE);
            loss.setGravity(Gravity.END);
            loss.setLayoutParams(new LinearLayout.LayoutParams(dp(128),
                    ViewGroup.LayoutParams.WRAP_CONTENT));
            row.addView(loss);
            pathsRows.addView(row);
        }
        setTextIfChanged(pathsActiveLabel, activeCount + "/" + arr.length() + " 条活跃");
        setVisIfChanged(pathsCard, View.VISIBLE);
    }

    // Official labels: 入站丢包 / 已修复.
    private boolean lossLabelsSized = false;
    private void updateLossLabels() {
        setTextIfChanged(lossLabel, "入站丢包");
        setTextIfChanged(recoveredLabel, "已修复");
        if (!lossLabelsSized) {
            lossLabelsSized = true;
            if (lossLabel != null) lossLabel.setTextSize(9 * uiScale);
            if (recoveredLabel != null) recoveredLabel.setTextSize(9 * uiScale);
        }
    }

    private String lastHomeKey = null;

    private void refreshHome() { refreshHome(true); }

    // force=false 是每秒 tick 路径: 主页静态部分 (状态/节点/
    // 规则/传输/按钮) 只在相关状态变化时才刷, 稳态 tick 直接
    // 返回, 不再每秒拼 nodeSummary/读 prefs/逐控件比对。
    // 速度/丢包/延迟/paths 是动态数, 由 pollStatus 单独刷,
    // 不受此缓存影响, 数据新鲜度不变。用户动作/onResume/
    // showTab 走 force=true 全刷。
    private void refreshHome(boolean force) {
        // 主页不可见时不刷控件: 每秒 tick 的 setText 会触发整窗
        // relayout, 打断设置页输入。回主页 showTab 时刷新。
        if (homeState == null || curTab != 0) return;
        boolean running = CoreService.running;
        boolean mismatch = running && LogBus.versionMismatch;
        JSONObject n0 = selNode();
        if (!force) {
            String key = running + "/" + mismatch + "/" + nodeSel + "/"
                    + (n0 == null ? "-" : n0.optString("remark", "") + "|"
                            + n0.optString("server", "") + "|"
                            + nodeType(n0) + "|" + n0.optLong("delayMs", -2))
                    + "/" + prefs.getInt("ruleMode", 0)
                    + "/" + prefs.getBoolean("tun", true)
                    + "/" + CoreService.tunnelTransport
                    + "/" + darkTheme
                    + "/" + restartInProgress;
            if (key.equals(lastHomeKey)) return;
            lastHomeKey = key;
        } else {
            lastHomeKey = null;
        }
        updateLossLabels();
        setTextIfChanged(homeState, mismatch ? "● 版本不符"
                : running ? "● 已连接" : "○ 未连接");
        setColorIfChanged(homeState, mismatch ? DANGER : running ? GOOD : SUB);
        JSONObject n = selNode();
        setTextIfChanged(homeNode, n == null ? "暂无节点, 去节点页添加/导入"
                : n.optString("remark", "节点"));
        if (homeNodeType != null) {
            setTextIfChanged(homeNodeType, n == null ? "" : nodeSummary(n));
            setVisIfChanged(homeNodeType, n == null ? View.GONE : View.VISIBLE);
        }
        int mode = prefs.getInt("ruleMode", 0);
        boolean tunnel = n != null && "tsubasa".equals(nodeType(n));
        // tsubasa 恒集成 TUN (TUN 开关只影响普通节点), 关开关
        // 也不显示纯 SOCKS; 普通节点才按开关分 TUN/纯 SOCKS。
        setTextIfChanged(homeRule, RULE_MODES[Math.min(mode, 2)]
                + (tunnel ? " · TUN 集成核心"
                        : prefs.getBoolean("tun", true)
                                ? " · TUN 全局" : " · 纯 SOCKS"));
        refreshTransportLabel(tunnel, running);
        if (rttLabel != null) {
            setTextIfChanged(rttLabel, tunnel && running
                    ? "延迟" : "延迟");
        }
        if (homeDelayNote != null) {
            setTextIfChanged(homeDelayNote, tunnel
                    ? "延迟为隧道往返实测 · 未连接时显示手动测速值"
                    : "延迟为手动测速值 · 丢包统计仅隧道节点");
        }
        if (!running || !tunnel) {
            // 未连接或普通节点: 主页延迟显示手动测速值, 不等自动实测
            if (rttView != null) {
                setTextIfChanged(rttView, n == null ? "--" : delayText(n, false));
            }
            setTextIfChanged(lossView, "--");
            setRecoveredText("--");
            setTextIfChanged(homeLossNote, "");
            cachedPathsArr = null; cachedPathsSig = "";
            renderPaths(null, "");
        }
        String toggleKey = running + "/" + darkTheme;
        if (toggleButton != null && !toggleKey.equals(lastToggleKey)) {
            lastToggleKey = toggleKey;
            toggleButton.setText(running ? "断开" : "连接");
            // 已连接保持绿色; 未连接淡灰区分, 深色文字保证可读。
            // 背景 drawable 每秒新建会触发整窗 relayout, 只在状态变时换。
            toggleButton.setBackground(rippleBg(running ? GREEN
                    : (darkTheme ? Color.rgb(74, 82, 78)
                            : Color.rgb(214, 216, 210)), dp(999)));
            toggleButton.setTextColor(running ? Color.WHITE
                    : (darkTheme ? Color.rgb(232, 236, 232)
                            : Color.rgb(82, 88, 84)));
        }
    }

    private void refreshTransportLabel(boolean tunnel, boolean running) {
        if (homeTransport == null) return;
        if (!tunnel || !running) {
            setVisIfChanged(homeTransport, View.GONE);
            return;
        }
        setVisIfChanged(homeTransport, View.VISIBLE);
        if (LogBus.versionMismatch) {
            setTextIfChanged(homeTransport, LogBus.versionMismatchShort);
            setColorIfChanged(homeTransport, DANGER);
            return;
        }
        // 标签按核心回报 (tunnel up), 不靠节点配置值装。
        setColorIfChanged(homeTransport, GOOD);
        setTextIfChanged(homeTransport,
                "udp".equals(CoreService.tunnelTransport)
                        ? "隧道 UDP" : "隧道连接中…");
    }

    private void showNodePicker() {
        if (nodes.length() == 0) {
            toast("暂无节点, 先添加/导入");
            showTab(1);
            return;
        }
        Dialog dlg = new Dialog(this);
        dlg.requestWindowFeature(Window.FEATURE_NO_TITLE);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackground(rounded(BG, dp(28)));
        root.setPadding(dp(20), dp(18), dp(20), dp(14));
        TextView title = text("切换节点", 19, TXT, true);
        title.setPadding(dp(2), 0, 0, dp(12));
        root.addView(title);
        ScrollView sv = new ScrollView(this);
        LinearLayout list = new LinearLayout(this);
        list.setOrientation(LinearLayout.VERTICAL);
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n == null) continue;
            final int idx = i;
            boolean selected = i == nodeSel;
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setBackground(selected
                    ? roundedStroke(SELROW, dp(18), ACCENT, dp(2))
                    : rippleBg(CARD, dp(18)));
            row.setElevation(dp(2));
            row.setPadding(dp(16), dp(13), dp(14), dp(13));
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.bottomMargin = dp(9);
            row.setLayoutParams(lp);
            LinearLayout texts = new LinearLayout(this);
            texts.setOrientation(LinearLayout.VERTICAL);
            texts.setLayoutParams(new LinearLayout.LayoutParams(0,
                    ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            LinearLayout titleRow = new LinearLayout(this);
            titleRow.setOrientation(LinearLayout.HORIZONTAL);
            titleRow.setGravity(Gravity.CENTER_VERTICAL);
            TextView name = text(n.optString("remark", "节点"), 16, TXT, true);
            name.setSingleLine(true);
            name.setEllipsize(TextUtils.TruncateAt.END);
            LinearLayout.LayoutParams nameLp = new LinearLayout.LayoutParams(
                    0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
            nameLp.rightMargin = dp(8);
            name.setLayoutParams(nameLp);
            titleRow.addView(name);
            titleRow.addView(badge(nodeTypeLabel(nodeType(n)), ACCENT, CHIPBG));
            texts.addView(titleRow);
            TextView sub = text(n.optString("server", ""), 13, SUB, false);
            sub.setPadding(0, dp(3), 0, 0);
            texts.addView(sub);
            row.addView(texts);
            int dc = delayColor(n);
            TextView delay = text(delayText(n, false), 12, dc, true);
            delay.setTypeface(Typeface.MONOSPACE);
            delay.setBackground(rounded(alphaOf(dc, darkTheme ? 40 : 30), dp(999)));
            delay.setPadding(dp(8), dp(5), dp(8), dp(5));
            delay.setSingleLine(true);
            row.addView(delay);
            if (selected) {
                TextView check = text("✓", 18, ACCENT, true);
                check.setPadding(dp(10), 0, 0, 0);
                row.addView(check);
            }
            row.setOnClickListener(v -> {
                boolean changed = nodeSel != idx;
                nodeSel = idx;
                saveNodes();
                rebuildNodeList();
                refreshHome();
                toast("已选中 " + n.optString("remark", "")
                        + " (" + nodeTypeLabel(nodeType(n)) + ")");
                dlg.dismiss();
                if (changed) scheduleAutoRestart("切换节点");
            });
            list.addView(row);
        }
        sv.addView(list);
        root.addView(sv, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        Button toNodes = new Button(this);
        toNodes.setText("管理节点");
        toNodes.setTextColor(ACCENT);
        toNodes.setTypeface(Typeface.DEFAULT_BOLD);
        toNodes.setAllCaps(false);
        toNodes.setBackground(rippleBg(FIELD, dp(999)));
        toNodes.setMinHeight(dp(50));
        LinearLayout.LayoutParams btnLp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        btnLp.topMargin = dp(6);
        toNodes.setLayoutParams(btnLp);
        toNodes.setOnClickListener(v -> { dlg.dismiss(); showTab(1); });
        root.addView(toNodes);
        dlg.setContentView(root);
        Window w = dlg.getWindow();
        if (w != null) {
            w.setBackgroundDrawable(new android.graphics.drawable.ColorDrawable(
                    Color.TRANSPARENT));
            WindowManager.LayoutParams wl = w.getAttributes();
            wl.width = WindowManager.LayoutParams.MATCH_PARENT;
            wl.height = (int) (getResources().getDisplayMetrics().heightPixels * 0.78f);
            wl.gravity = Gravity.BOTTOM;
            w.setAttributes(wl);
            w.setWindowAnimations(android.R.style.Animation_InputMethod);
        }
        dlg.show();
    }

    @Override
    protected void onResume() {
        super.onResume();
        checkSmartDnsAutoOff();
        activityResumed = true;
        rebuildLogView();
        lastControlPollAt = 0; // 回前台第一秒查新鲜值
        fastEpisodeStartAt = System.currentTimeMillis();
        refreshHome();
        paintHomeStatsCache(); // 第一帧先回填缓存/--, 不空白等异步
        // 第一秒立即统一取数; stats 未出数 700ms 快查, 出数 5 秒。
        pollStatus();
        scheduleNextTick();
        if (restartQueued && CoreService.running && !restartInProgress) {
            restartQueued = false;
            scheduleAutoRestart("回到前台补重启");
        }
    }

    @Override
    protected void onPause() {
        activityResumed = false;
        saveSettingsQuiet();
        // 后台停 tick/补查快查, 回前台 onResume 立即补查。
        statusHandler.removeCallbacks(tickRunnable);
        statusHandler.removeCallbacks(controlPendingPoll);
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        LogBus.setListener(null);
        super.onDestroy();
    }

    // 智能 DNS 解析失败被 CoreService 自动关闭后: 同步开关 UI 并
    // 弹窗提示。prefs 已关、连接已由 CoreService 重启, 这里只同步
    // 界面, setChecked 触发的 saveSettings 因 prefs 已是关不会再
    // 触发第二次重启。
    private void checkSmartDnsAutoOff() {
        if (!CoreService.smartDnsAutoOffPending) return;
        CoreService.smartDnsAutoOffPending = false;
        if (smartDnsSwitch != null && smartDnsSwitch.isChecked()) {
            smartDnsSwitch.setChecked(false);
        }
        toast("智能 DNS 解析失败, 已自动关闭并重启连接");
        LogBus.add("提示: 智能 DNS 解析失败已自动关闭, 开关已同步为关");
    }

    private void tickLoop() {
        checkSmartDnsAutoOff();
        if (CoreService.batteryPromptPending) {
            CoreService.batteryPromptPending = false;
            toast("未忽略电池优化, 熄屏可能断连 (设置里可忽略)");
        }
        // 非主页/后台不跑 pollStatus 且不续排 tick (onPause/
        // showTab 已摘, 这里兜底), 回主页/前台立即补查。
        if (curTab != 0 || !activityResumed) return;
        pollStatus();
        scheduleNextTick();
    }

    // 隧道会话活动 (已连接或切换中) 才有 dl 数可等; 未连接/
    // 普通节点 dl 恒 --, 不许快查空转。
    private boolean tunnelSessionActive() {
        JSONObject sel = selNode();
        return sel != null && "tsubasa".equals(nodeType(sel))
                && (CoreService.running || restartInProgress
                        || CoreService.switchInProgress);
    }

    private int heartbeatMode() {
        return HomePollPolicy.clampMode(
                prefs.getInt("heartbeatMode", 0));
    }

    private long nextTickDelayMs(long now) {
        return HomePollPolicy.intervalMs(curTab == 0, activityResumed,
                tunnelSessionActive(), homeStatsShown,
                fastEpisodeStartAt, now,
                now - homeTrafficAt < 15000, heartbeatMode());
    }

    // 只在主页前台排 tick; 非主页/后台摘掉不排。
    private void scheduleTick(long delayMs) {
        statusHandler.removeCallbacks(tickRunnable);
        if (curTab != 0 || !activityResumed) return;
        statusHandler.postDelayed(tickRunnable, delayMs);
    }

    private void scheduleNextTick() {
        scheduleTick(nextTickDelayMs(System.currentTimeMillis()));
    }

    private void scheduleSpeedWarmup(boolean forceControl) {
        // 3855 修忙循环: 原 post 立即执行, pollStatus 在
        // lastTunUp<0 时又 schedule, 标志在 runnable 开头清掉,
        // 于是 UI 线程自旋补查 (已证第一浪费)。现只排一次、
        // 按 700ms 快查节奏 postDelayed、快查窗 15 秒封顶
        // (HomePollPolicy.warmupDelayMs); 首个差分 dt>=700ms
        // 不尖峰。封顶后靠稳态 tick, 不空转。
        if (speedWarmupScheduled) return;
        if (curTab != 0 || !activityResumed) return;
        long now = System.currentTimeMillis();
        if (fastEpisodeStartAt <= 0) fastEpisodeStartAt = now;
        long delay = HomePollPolicy.warmupDelayMs(
                fastEpisodeStartAt, now, speedWarmupLastAt);
        if (delay < 0) return;
        speedWarmupScheduled = true;
        statusHandler.postDelayed(() -> {
            speedWarmupScheduled = false;
            speedWarmupLastAt = System.currentTimeMillis();
            if (curTab != 0 || !activityResumed) return;
            if (forceControl) lastControlPollAt = 0;
            pollStatus();
        }, delay);
    }

    // 主页数字同步回填缓存: 回前台/回主页/门控等待/control
    // 在途时第一帧就显示上次真值或正式版 -- 占位, 永不空白。
    private void paintHomeStatsCache() {
        if (curTab != 0) return;
        long now = System.currentTimeMillis();
        long freshMs = HomePollPolicy.cacheFreshMs(heartbeatMode());
        setSpeedText(now - cachedSpeedAt <= freshMs
                ? cachedSpeed : "\u2191--\n\u2193--");
        // Last official figures only, short-lived cache
        // between polls; stale cache is honest --.
        boolean lossFresh = cachedLossAt > 0
                && now - cachedLossAt <= freshMs;
        setTextIfChanged(lossView,
                lossFresh ? statText(cachedLoss) : "--");
        setRecoveredText(
                lossFresh ? statText(cachedRecovered) : "--");
        setTextIfChanged(homeLossNote, "");
        setTextIfChanged(rttView, statText(cachedRtt));
        renderPaths(cachedPathsArr, cachedPathsSig);
    }
    private static String statText(String t) {
        return t == null || t.trim().isEmpty() ? "--" : t;
    }

    private void pollStatus() {
        long now = System.currentTimeMillis();
        // 不在主页时速度/control 都没人看: 不读 TrafficStats、
        // 不发 control 请求。回主页当秒 tick 立即补查 (lastRx
        // 清零防速度尖峰, lastControlPollAt 已过期立即轮询),
        // 显示新鲜度不打折。切换代次检测在下面照常跑。
        boolean home = curTab == 0;
        JSONObject sel0 = selNode();
        boolean tunnel0 = sel0 != null && "tsubasa".equals(nodeType(sel0));
        String speed = null;
        if (home && tunnel0 && CoreService.running) {
            // 隧道速度只认官版 bytes 差分 (control 回调更新),
            // 不用 App UID 流量冒充; 首个差分前显缓存 (-- 或
            // 上一真值), 不留空。首样本基线后快查下一份算差分。
            speed = now - cachedSpeedAt <= 10000
                    ? cachedSpeed : "↑--\n↓--"; // 旧真值过期不挂
            lastRx = -1; lastTx = -1;
            // 还没拿到首个 bytes 基线 (control 未起/首查失败):
            // 靠 stats 未出数 700ms 快查续查, 不等 5 秒 tick。
            if (lastTunUp < 0) scheduleSpeedWarmup(true);
        } else if (home) {
            int uid = Process.myUid();
            long rx = TrafficStats.getUidRxBytes(uid);
            long tx = TrafficStats.getUidTxBytes(uid);
            String up = "--", down = "--";
            boolean hadBase = lastRx >= 0;
            long dtMs = now - lastTime;
            if (hadBase && rx >= lastRx && tx >= lastTx
                    && HomePollPolicy.speedDtOk(dtMs)) {
                down = formatSpeedMBps(rx - lastRx, dtMs);
                up = formatSpeedMBps(tx - lastTx, dtMs);
            }
            // dt 太小不算速度也不换基线 (3855): 差分攒到
            // >=250ms 再算, 首速不尖峰。倒退/首样本才换基线。
            if (!hadBase || rx < lastRx || tx < lastTx
                    || dtMs >= HomePollPolicy.SPEED_MIN_DT_MS) {
                lastRx = rx; lastTx = tx; lastTime = now;
            } else if (now - cachedSpeedAt <= 10000) {
                speed = cachedSpeed;
            }
            if (speed == null) {
                speed = "↑" + up + "\n↓" + down;
                cachedSpeed = speed; cachedSpeedAt = now;
            }
            if (!hadBase) scheduleSpeedWarmup(false);
        } else {
            lastRx = -1; lastTx = -1;
        }
        JSONObject sel = selNode();
        boolean tunnel = sel != null && "tsubasa".equals(nodeType(sel));
        // 每秒刷新主页状态行: VPN 撤销/核心异常后 running 变
        // false, 主页及时改未连接不留 stale 的已连接。
        // 静态缓存键含 running, 状态一变当秒就刷, 不留 stale。
        refreshHome(false);
        if (!CoreService.running || !tunnel) {
            // 普通节点没有隧道控制面: 延迟显示手动测速值, 丢包无数据
            controlRttValid = false;
            lastControlPollAt = 0;
            homeStatsShown = false;
            cachedLoss = "--"; cachedLossAt = 0;
            cachedRecovered = "--";
            cachedLossNote = "";
            cachedPathsArr = null; cachedPathsSig = "";
            renderPaths(null, "");
            cachedRtt = "--";
            if (curTab == 0) {
                setSpeedText(speed);
                setTextIfChanged(lossView, "--");
                setRecoveredText("--");
                setTextIfChanged(homeLossNote, cachedLossNote);
                setTextIfChanged(rttView, sel == null ? "--" : delayText(sel, false));
                setTextIfChanged(rttLabel, "延迟");
            }
            return;
        }
        if (curTab == 0) {
            setTextIfChanged(rttLabel, "延迟");
            setSpeedText(speed);
        }
        // 切换完成时刻或 control 端口变化 = 新会话: 先清旧统计再轮询。
        int curPort = prefs.getInt("runtimeControlPort", -1);
        if (CoreService.switchDoneAt != lastSwitchDoneAt
                || (lastStatsPort != -1 && curPort != lastStatsPort)) {
            lastSwitchDoneAt = CoreService.switchDoneAt;
            resetStatsDisplay();
        }
        lastStatsPort = curPort;
        if (restartInProgress || CoreService.switchInProgress) {
            // 切换中旧 control 已死/新 control 未起: 显示 --,
            // 不轮询旧会话。
            if (curTab == 0) {
                setTextIfChanged(lossView, "--");
                setRecoveredText("--");
                setTextIfChanged(homeLossNote, cachedLossNote);
                setTextIfChanged(rttView, cachedRtt);
            }
            renderPaths(null, "");
            return;
        }
        // tsubasa 恒集成 TUN 无 SOCKS 监听, 延迟只靠 control,
        // TUN 开关关也不启动 SOCKS 延迟探针。
        // control 稳态 1 秒一份统一取数攒样本; dl 三数满
        // 10 秒窗才出新数 (3845), 未满显最近/开始 0%。
        if (!home) return; // 非主页不轮询 control, 回主页立即补
        long controlEveryMs = HomePollPolicy.intervalMs(true,
                activityResumed, tunnelSessionActive(), homeStatsShown,
                fastEpisodeStartAt, now,
                now - homeTrafficAt < 15000, heartbeatMode());
        if (now - lastControlPollAt < controlEveryMs) {
            paintHomeStatsCache();
            return;
        }
        if (controlInFlight) {
            // 已有请求在途: 不重复入队堵单线程池, 先回填缓存,
            // 完成后按 pending 立即补查新鲜值。
            controlPollPending = true;
            paintHomeStatsCache();
            return;
        }
        controlInFlight = true;
        lastControlPollAt = now;
        final int epoch = statsEpoch;
        statusPool.execute(() -> {
            String loss = "--", recoveredText = "--", rtt = "--";
            boolean statsShownNow = false;
            boolean statsFresh = false;
            String diagOfficial = "stats absent";
            JSONArray pathsArr = null;
            String pathsSig = "";
            try {
                int controlPort = prefs.getInt("runtimeControlPort", -1);
                HttpURLConnection c = controlConn(controlPort, "/status");
                c.setConnectTimeout(600);
                c.setReadTimeout(600);
                int httpCode = c.getResponseCode();
                if (httpCode != 200) {
                    throw new IllegalStateException("HTTP " + httpCode);
                }
                StringBuilder sb = new StringBuilder();
                try (BufferedReader br = new BufferedReader(
                        new InputStreamReader(c.getInputStream(), StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = br.readLine()) != null) sb.append(line);
                } finally {
                    c.disconnect();
                }
                JSONObject root = new JSONObject(sb.toString());
                JSONObject neg = root.optJSONObject("streams");
                if (neg != null) {
                    boolean avail = neg.optBoolean("available", false);
                    boolean dg = neg.optBoolean("datagrams", false);
                    boolean peerOld = neg.optBoolean("peer_old", false);
                    JSONObject selN = selNode();
                    boolean wantTcp = selN == null || nodeStreams(selN);
                    boolean wantUdp = selN != null && nodeStreamsUdp(selN);
                    String line = "协商结果: streams="
                            + (avail ? "已协商"
                                    : peerOld ? "旧版服务端 rc2~rc2.5, 已退包模式"
                                            : "未协商(服务端未开或未握手)")
                            + " datagram=" + (dg ? "已协商" : "未协商")
                            + "; 生效: TCP 走"
                            + (wantTcp && avail ? " streams" : " 包(FEC)")
                            + ", UDP 走"
                            + (wantUdp && dg ? " datagram" : " 包(FEC)");
                    org.json.JSONArray sp = root.optJSONArray("server_ports");
                    if (sp != null && sp.length() > 0) {
                        StringBuilder pb = new StringBuilder("; 服务端端口 ");
                        for (int i = 0; i < sp.length(); i++) {
                            if (i > 0) pb.append(",");
                            pb.append(sp.optInt(i));
                        }
                        pb.append(" 共").append(sp.length()).append("个");
                        line += pb.toString();
                    } else {
                        line += "; 服务端端口 未报(单端口或未握手)";
                    }
                    if (!line.equals(lastNegotiationLog)) {
                        lastNegotiationLog = line;
                        LogBus.add(line);
                    }
                }
                JSONObject stats = root.optJSONObject("stats");
                statsFresh = stats != null;
                if (stats == null && statusDiagDue("stats-missing")) {
                    statusDiag("stats-missing",
                            "延迟诊断: control /status 无 stats, 原始响应="
                                    + truncate(sb.toString(), 500));
                }
                long delivered = 0, recoveredCount = 0;
                boolean hasLossPct = false, hasDelivered = false;
                boolean hasRecovered = false;
                double lossPct = Double.NaN;
                if (stats != null) {
                    // 3867 official fields only, raw.
                    hasLossPct = stats.has("loss_pct")
                            && !stats.isNull("loss_pct");
                    if (hasLossPct)
                        lossPct = stats.optDouble("loss_pct", Double.NaN);
                    hasDelivered = stats.has("delivered")
                            && !stats.isNull("delivered");
                    hasRecovered = stats.has("recovered")
                            && !stats.isNull("recovered");
                    delivered = stats.optLong("delivered", 0);
                    recoveredCount = stats.optLong("recovered", 0);
                    // <10ms 是冻结假样本 (含 rtt_ms=0): 丢弃, 退 min;
                    // >5s 陈旧样本丢弃。延迟真实 ms 不量化。
                    // 3812 速度口径对齐官版 bytes_up/down 差分。
                    if (stats.has("bytes_up") && stats.has("bytes_down")) {
                        long bu = Math.max(0, stats.optLong("bytes_up", 0));
                        long bd = Math.max(0, stats.optLong("bytes_down", 0));
                        long tNow = System.currentTimeMillis();
                        boolean hadTunBase = lastTunUp >= 0;
                        boolean rollback = hadTunBase
                                && (bu < lastTunUp || bd < lastTunDown);
                        long dt = tNow - lastTunTime;
                        if (hadTunBase && !rollback
                                && (bu > lastTunUp || bd > lastTunDown))
                            homeTrafficAt = tNow;
                        if (hadTunBase && !rollback
                                && HomePollPolicy.speedDtOk(dt)
                                && epoch == statsEpoch) {
                            final String sp = "↑" + formatSpeedMBps(bu - lastTunUp, dt)
                                    + "\n↓" + formatSpeedMBps(bd - lastTunDown, dt);
                            cachedSpeed = sp; cachedSpeedAt = tNow;
                            runOnUiThread(() -> { if (curTab == 0) setSpeedText(sp); });
                        } else if (rollback || dt > 15000) {
                            // 计数倒退/间隔过长: 旧速度作废显 --,
                            // 本轮只做新基线, 下一份取数出真值。
                            cachedSpeed = "↑--\n↓--"; cachedSpeedAt = 0;
                            hadTunBase = false;
                            runOnUiThread(() -> { if (curTab == 0) setSpeedText(cachedSpeed); });
                        }
                        // dt<250ms 保留旧基线攒差分 (3855 首速
                        // 不尖峰); 倒退/过长/首样本才换基线。
                        if (!hadTunBase || rollback || dt > 15000
                                || dt >= HomePollPolicy.SPEED_MIN_DT_MS) {
                            lastTunUp = bu; lastTunDown = bd;
                            lastTunTime = tNow;
                        }
                        // 首样本只有基线: 下一份取数 (stats 未出数
                        // 时 700ms 快查) 算速度差分。
                        if (!hadTunBase && epoch == statsEpoch) {
                            runOnUiThread(() -> scheduleSpeedWarmup(true));
                        }
                    }
                    if (!stats.has("bytes_up") || !stats.has("bytes_down")) {
                        cachedSpeed = "↑--\n↓--"; cachedSpeedAt = 0;
                        lastTunUp = -1; lastTunDown = -1;
                    }
                    double r = stats.optDouble("rtt_ms", 0);
                    if (r < 10 || r > 5000) r = stats.optDouble("min_rtt_ms", 0);
                    if (r >= 10 && r <= 5000) {
                        rtt = Math.round(r) + " ms";
                    }
                }
                JSONArray paths = root.optJSONArray("paths");
                if (paths != null && paths.length() > 0) {
                    long bestRtt = -1;
                    for (int i = 0; i < paths.length(); i++) {
                        JSONObject pa = paths.optJSONObject(i);
                        if (pa == null || pa.optBoolean("dead", false)) continue;
                        if (!pa.optBoolean("active", false)) continue;
                        if (pa.has("received") && pa.optLong("received", 0) == 0) continue;
                        long r = Math.round(pa.optDouble("rtt_ms", -1));
                        if (r >= 10 && r <= 5000 && (bestRtt < 0 || r < bestRtt)) bestRtt = r;
                    }
                    if (bestRtt >= 10) rtt = bestRtt + " ms";
                }
                if (stats != null) {
                    loss = LossFormulas.lostInboundText(
                            hasLossPct, lossPct);
                    recoveredText = LossFormulas.repairedText(
                            hasRecovered, recoveredCount,
                            hasDelivered, delivered);
                    statsShownNow = HomePollPolicy.statsShown(
                            hasLossPct, hasRecovered, hasDelivered);
                    StringBuilder dg = new StringBuilder();
                    dg.append("loss_pct=")
                      .append(hasLossPct ? String.valueOf(lossPct) : "absent")
                      .append(" delivered=")
                      .append(hasDelivered ? String.valueOf(delivered) : "absent")
                      .append(" recovered=")
                      .append(hasRecovered ? String.valueOf(recoveredCount) : "absent")
                      .append(" panel入站丢包=").append(loss)
                      .append(" panel已修复=")
                      .append(recoveredText.replace("\n", " "));
                    if (paths != null) {
                        for (int i = 0; i < paths.length(); i++) {
                            JSONObject pa = paths.optJSONObject(i);
                            if (pa == null) continue;
                            dg.append(" path").append(pa.optInt("id", i))
                              .append(" loss=")
                              .append(pa.has("loss") && !pa.isNull("loss")
                                      ? String.valueOf(upLossOf(pa)) : "absent")
                              .append(" loss_in=")
                              .append(pa.has("loss_in") && !pa.isNull("loss_in")
                                      ? String.valueOf(downLossOf(pa)) : "absent")
                              .append(" panel=").append(pathLossText(pa));
                        }
                    }
                    diagOfficial = dg.toString();
                }
                if (paths != null && paths.length() > 0) {
                    pathsArr = paths; pathsSig = pathsSignature(paths);
                }
                controlRttValid = !"--".equals(rtt);
                if (stats != null && statusDiagDue(controlRttValid ? "stats-ok" : "stats-zero")) {
                    statusDiag(controlRttValid ? "stats-ok" : "stats-zero",
                            "延迟诊断: 官方丢包 " + diagOfficial
                                    + ", 解析延迟=" + rtt
                                    + (controlRttValid ? ""
                                            : " (集成模式无 SOCKS 探针, 延迟等 control)"));
                }
            } catch (Exception e) {
                controlRttValid = false;
                // Control error: official figures absent
                // this round, honest --, no retained account.
                if (epoch == statsEpoch
                        && System.currentTimeMillis() - cachedStatsAt > 10000) {
                    cachedSpeed = "\u2191--\n\u2193--"; cachedSpeedAt = 0;
                    rtt = "--"; pathsArr = null; pathsSig = "";
                    runOnUiThread(() -> { if (curTab == 0) setSpeedText(cachedSpeed); });
                } else if (epoch == statsEpoch) {
                    rtt = cachedRtt; pathsArr = cachedPathsArr;
                    pathsSig = cachedPathsSig;
                }
                loss = "--"; recoveredText = "--";
                if (statusDiagDue("control-error:" + e.getClass().getSimpleName()))
                statusDiag("control-error:" + e.getClass().getSimpleName(),
                        "延迟诊断: control /status 请求失败: "
                                + e.getClass().getSimpleName()
                                + (e.getMessage() == null ? "" : ": " + e.getMessage())
                                + " (集成模式无 SOCKS 探针, 延迟等 control)");
            }
            controlInFlight = false;
            if (epoch != statsEpoch) {
                controlPollPending = false; // 旧代次不补查, 新会话自有快查窗
                return; // 切换已发生, 旧结果作废
            }
            homeStatsShown = statsShownNow;
            // Cache timestamp only from a real stats round.
            if (statsFresh
                    && (!"--".equals(rtt) || !"--".equals(loss)
                        || pathsArr != null))
                cachedStatsAt = System.currentTimeMillis();
            final String lossF = loss;
            final String recoveredF = recoveredText;
            final String lossNoteF = "";
            final String rttF = rtt;
            // 3809 App优化: 显示值全没变不投递 UI 线程,
            // 稳态空闲零重绘 (缓存照常更新)。
            boolean uiChanged = !lossF.equals(cachedLoss)
                    || !recoveredF.equals(cachedRecovered)
                    || !lossNoteF.equals(cachedLossNote)
                    || !pathsSig.equals(cachedPathsSig)
                    || !rtt.equals(cachedRtt);
            cachedLoss = lossF;
            if (statsShownNow) cachedLossAt = System.currentTimeMillis();
            cachedRecovered = recoveredF;
            cachedLossNote = lossNoteF;
            cachedPathsArr = pathsArr;
            cachedPathsSig = pathsSig;
            cachedRtt = rtt;
            // 不再 uiChanged 跳过回填: 缓存与控件可能不一致
            // (切页摘挂/refreshHome 写 --/重置), 值同缓存时
            // 跳过会让主页一直空白。setTextIfChanged 本身
            // 已防同值重绘, 每轮回填成本可忽略。
            final JSONArray pathsArrF = pathsArr;
            final String pathsSigF = pathsSig;
            final boolean pending = controlPollPending;
            controlPollPending = false;
            runOnUiThread(() -> {
                if (curTab != 0) return;
                updateLossLabels();
                setSpeedText(System.currentTimeMillis() - cachedSpeedAt
                        <= HomePollPolicy.cacheFreshMs(heartbeatMode())
                        ? cachedSpeed : "\u2191--\n\u2193--");
                setTextIfChanged(lossView, statText(lossF));
                setRecoveredText(statText(recoveredF));
                setTextIfChanged(homeLossNote, lossNoteF);
                renderPaths(pathsArrF, pathsSigF);
                setTextIfChanged(rttView, statText(rttF));
            });
            // pending 完成补查一份新鲜值 (执行时复核主页/前台);
            // 已出数则把快查 tick 换回 1 秒稳态。
            if (pending) {
                statusHandler.removeCallbacks(controlPendingPoll);
                statusHandler.post(controlPendingPoll);
            } else if (statsShownNow) {
                scheduleNextTick();
            }
        });
    }

    // 切节点/重启/停止: 统计全清零显示 --, 旧轮询结果作废。
    // 缓存的旧丢包/补回会一直显示到下次轮询, 须一并清掉。
    private void resetStatsDisplay() {
        statsEpoch++;
        homeStatsShown = false;
        fastEpisodeStartAt = System.currentTimeMillis();
        cachedLoss = "--";
        cachedRecovered = "--";
        cachedLossNote = "";
        cachedPathsArr = null; cachedPathsSig = "";
        cachedRtt = "--"; cachedStatsAt = 0; cachedLossAt = 0;
        lastTunUp = -1; lastTunDown = -1; lastTunTime = 0;
        lastRx = -1; lastTx = -1;
        speedWarmupLastAt = 0;
        cachedSpeed = "↑--\n↓--"; cachedSpeedAt = 0;
        setSpeedText(cachedSpeed);
        lastControlPollAt = 0;
        if (lossView != null) setTextIfChanged(lossView, "--");
        if (recoveredView != null) setRecoveredText("--");
        setTextIfChanged(homeLossNote, cachedLossNote);
        renderPaths(null, "");
    }

    // 延迟诊断限流: 同类最多每 60 秒一条; 类别变化 (ok/zero/error
    // 来回跳) 也受全局 30 秒下限, 否则状态抖动时每 3 秒一条,
    // 500 行日志几分钟就被诊断冲掉, 断联原因找不回来。
    private boolean statusDiagDue(String key) {
        long now = System.currentTimeMillis();
        synchronized (this) {
            if (now - lastStatusDiagAnyAt < 30000) return false;
            return !(key.equals(lastStatusDiagKey) && now - lastStatusDiagAt < 60000);
        }
    }

    private void statusDiag(String key, String message) {
        long now = System.currentTimeMillis();
        synchronized (this) {
            if (now - lastStatusDiagAnyAt < 30000) return;
            if (key.equals(lastStatusDiagKey) && now - lastStatusDiagAt < 60000) {
                return;
            }
            lastStatusDiagKey = key;
            lastStatusDiagAt = now;
            lastStatusDiagAnyAt = now;
        }
        LogBus.add(message);
    }

    private static String truncate(String s, int max) {
        if (s == null) return "";
        return s.length() <= max ? s : s.substring(0, max) + "...";
    }

    private int socksPortPref() {
        try {
            int p = Integer.parseInt(prefs.getString("port", "1080").trim());
            return p > 0 && p < 65536 ? p : 1080;
        } catch (Exception e) {
            return 1080;
        }
    }

    // ---------- settings / toggle ----------

    // 当前活动栈是否集成模式 (以 CoreService 落盘的 runtime
    // 规格为准, 不是界面选中节点: 切换未完成时活动栈才是真模式)。
    private boolean runningIntegrated() {
        return CoreService.running
                && prefs.getBoolean("runtimeIntegrated", false);
    }

    // FEC target: 用户可改数值, 默认 0.001 (均衡/官方默认); 0.0005 强力,
    // 0.0001 极致。非法/越界回退默认, 规范化去尾零。
    private String fecTargetText() {
        return normalizeFecTarget(prefs.getString("fecTarget", "0.001"));
    }

    private static String normalizeFecTarget(String s) {
        try {
            java.math.BigDecimal v = new java.math.BigDecimal(
                    s == null ? "" : s.trim());
            if (v.signum() <= 0
                    || v.compareTo(new java.math.BigDecimal("0.1")) > 0) {
                return "0.001";
            }
            return v.stripTrailingZeros().toPlainString();
        } catch (Exception e) {
            return "0.001";
        }
    }

    // 节点级 FEC target 覆盖: 节点字段 fecTarget 空=用全局默认
    // (设置 fecTarget, 默认 0.001); 填值=该节点单独值 (烂线路
    // 0.0005 强力, 干净线路 0.001)。存量节点无此字段=全局, 不迁移。
    // 高级 TOML/adv 里写了 fec.target 仍粘贴优先 (最高), 其次节点
    // 字段, 最后全局。校验范围同全局: (0, 0.1]。
    private static boolean validFecTarget(String v) {
        try {
            java.math.BigDecimal d = new java.math.BigDecimal(
                    v == null ? "" : v.trim());
            return d.signum() > 0
                    && d.compareTo(new java.math.BigDecimal("0.1")) <= 0;
        } catch (Exception e) {
            return false;
        }
    }

    private static String nodeFecTarget(JSONObject n) {
        return n == null ? "" : n.optString("fecTarget", "").trim();
    }

    // 生效 FEC target + 来源 (日志/配置共用, 防显示与实际不一致)。
    // 返回 [值, 来源]: 高级TOML/节点覆盖/全局默认。
    private String[] effectiveFecTarget(JSONObject node) {
        String toml = advTomlSectionValue(node, "fec.target");
        if (!toml.isEmpty())
            return new String[]{normalizeFecTarget(toml), "高级TOML"};
        if (!advLegacyTomlOnly(node)) {
            String adv = advVal(node, "fec.target");
            if (!adv.isEmpty())
                return new String[]{normalizeFecTarget(adv), "高级参数"};
        }
        String own = nodeFecTarget(node);
        if (!own.isEmpty())
            return new String[]{normalizeFecTarget(own), "节点覆盖"};
        return new String[]{fecTargetText(), "全局默认"};
    }

    private String settingsSignature() {
        if (runningIntegrated()) {
            // 集成核心只吃规则模式/IPv6/心跳/分应用; DNS、SOCKS
            // 端口、TUN 开关、Xray 日志改了不触发无关重启
            // (下次切普通节点/手动重启时自然生效)。
            return "integrated|"
                    + prefs.getInt("ruleMode", 0) + "|"
                    + ipv6ModePref() + "|"
                    + prefs.getInt("heartbeatMode", 0) + "|"
                    + prefs.getInt("memLimitMode", 0) + "|"
                    + fecTargetText() + "|"
                    + prefs.getBoolean("smartDns", false) + "|"
                    + prefs.getString("manualRules", "") + "|"
                    + prefs.getInt("appMode", 0);
        }
        return prefs.getString("dnsDirect", DEFAULT_DNS_DIRECT) + "|"
                + prefs.getString("dnsProxy", "https://1.1.1.1/dns-query") + "|"
                + prefs.getString("port", "1080") + "|"
                + prefs.getBoolean("tun", true) + "|"
                + prefs.getInt("ruleMode", 0) + "|"
                + ipv6ModePref() + "|"
                + prefs.getInt("logLevel", 0) + "|"
                + prefs.getInt("heartbeatMode", 0) + "|"
                + prefs.getInt("memLimitMode", 0) + "|"
                + prefs.getString("manualRules", "") + "|"
                + prefs.getInt("appMode", 0);
    }

    // 全配置签名: 选中节点内容 (测速 delay 字段不算配置) +
    // 设置签名 + 分应用名单。网络回调/状态写回不进签名,
    // 不会误触发切换重启。
    private String configSignature() {
        JSONObject n = selNode();
        String nodeSig = "";
        if (n != null) {
            try {
                JSONObject c = new JSONObject(n.toString());
                c.remove("delayMs");
                c.remove("delayAt");
                nodeSig = c.toString();
            } catch (Exception e) {
                nodeSig = n.toString();
            }
        }
        return nodeSel + "|" + nodeSig + "|" + settingsSignature()
                + "|" + prefs.getString("bypass", "");
    }

    private void attachSettingsListeners() {
        AdapterView.OnItemSelectedListener spinnerListener =
                new SettingsSpinnerListener(this);
        ruleSpinner.setOnItemSelectedListener(spinnerListener);
        if (ipv6Spinner != null) {
            ipv6Spinner.setOnItemSelectedListener(spinnerListener);
        }
        logSpinner.setOnItemSelectedListener(spinnerListener);
        if (heartbeatSpinner != null) {
            heartbeatSpinner.setOnItemSelectedListener(spinnerListener);
        }
        if (memSpinner != null) {
            memSpinner.setOnItemSelectedListener(spinnerListener);
        }
        for (Switch sw : new Switch[]{tunSwitch, smartDnsSwitch}) {
            sw.setOnCheckedChangeListener((b, checked) -> saveSettings());
        }
        if (bootSwitch != null) {
            // 只存开关, 不触发核心自动重启。
            bootSwitch.setOnCheckedChangeListener((b, checked) ->
                    prefs.edit().putBoolean("bootStart", checked).apply());
        }
        if (wakeLockSwitch != null) {
            // 只存开关, 不触发核心自动重启: CoreService 监听该
            // prefs 键, 已连接时通知 :tun 立即持/放不用重连,
            // 未连接下次连接经 intent 传 :tun 生效。
            wakeLockSwitch.setOnCheckedChangeListener((b, checked) -> {
                prefs.edit().putBoolean("residentWakeLock", checked)
                        .apply();
                LogBus.add("常驻 WakeLock 开关: " + (checked ? "开" : "关")
                        + (CoreService.running
                                ? " (已连接, 立即生效)"
                                : " (未连接, 下次连接生效)"));
            });
        }
        // DNS/端口在输入框失焦时保存并自动重启, 避免逐字输入反复重启。
        View.OnFocusChangeListener focusListener = (v, hasFocus) -> {
            if (!hasFocus) {
                saveSettings();
                flushPendingSettingsRestart();
            }
        };
        dnsDirectInput.setOnFocusChangeListener(focusListener);
        dnsProxyInput.setOnFocusChangeListener(focusListener);
        portInput.setOnFocusChangeListener(focusListener);
        if (fecTargetInput != null) {
            fecTargetInput.setOnFocusChangeListener(focusListener);
        }
        // 手动规则不挂失焦自动保存: 只点「保存规则」才存,
        // 免得复制粘贴中途失焦触发保存/重启弹窗。失焦只补
        // 编辑期间被推迟的其它设置自动重启。
        if (manualRulesInput != null) {
            manualRulesInput.setOnFocusChangeListener((v, hasFocus) -> {
                if (!hasFocus) flushPendingSettingsRestart();
            });
        }
    }

    private void refreshManualRulesSaveBtn() {
        if (manualRulesSaveBtn == null || manualRulesInput == null) return;
        boolean dirty = !manualRulesInput.getText().toString().trim()
                .equals(prefs.getString("manualRules", "").trim());
        manualRulesSaveBtn.setText(dirty ? "保存规则 (未保存)" : "保存规则");
    }

    private void saveManualRules() {
        if (manualRulesInput == null) return;
        String text = manualRulesInput.getText().toString().trim();
        java.util.List<ManualRule> rules;
        try {
            rules = parseManualRules(text);
        } catch (Exception e) {
            toast("手动分流规则不对: " + e.getMessage());
            LogBus.add("手动分流规则不对: " + e.getMessage());
            return;
        }
        String before = settingsSignature();
        boolean changed = !text.equals(
                prefs.getString("manualRules", "").trim());
        prefs.edit().putString("manualRules", text).apply();
        refreshManualRulesSaveBtn();
        // 保存后关输入法并失焦, 免得键盘挡着看保存结果/重启状态。
        manualRulesInput.clearFocus();
        InputMethodManager imm = (InputMethodManager)
                getSystemService(Context.INPUT_METHOD_SERVICE);
        if (imm != null) {
            imm.hideSoftInputFromWindow(manualRulesInput.getWindowToken(), 0);
        }
        if (!changed) {
            toast("规则未改动");
            return;
        }
        restartQueued = false;
        LogBus.add("手动分流规则已保存 " + rules.size() + " 条");
        toast("规则已保存 " + rules.size() + " 条");
        if (!before.equals(settingsSignature())) {
            scheduleAutoRestart("手动分流规则");
        }
    }

    // 设置页有输入框聚焦 (打字/粘贴中): 定时刷新、日志 append、
    // 其它控件 setText 都会触发整窗 relayout, 滚动位置/粘贴菜单
    // 被打断。编辑期间一律暂停这类 UI 刷新, 失焦/切页再补。
    private boolean settingsEditing() {
        if (curTab != 3 && curTab != 7) return false;
        View f = getCurrentFocus();
        return f instanceof EditText;
    }

    private void flushPendingSettingsRestart() {
        if (restartQueued && !settingsEditing() && CoreService.running
                && !restartInProgress) {
            restartQueued = false;
            scheduleAutoRestart("设置变更");
        }
    }

    private void saveSettings() {
        // 坏值保存时就拦 (3848): 以前 fecTarget 非法静默回退
        // 0.001、SOCKS 端口非法静默回退 1080, 用户以为改了。
        if (fecTargetInput != null) {
            String fv = fecTargetInput.getText().toString().trim();
            if (!fv.isEmpty() && !validFecTarget(fv)) {
                toast("FEC 残余丢包目标须 0 到 0.1 之间 (不含 0), "
                        + "当前 " + fv + ", 未保存");
                fecTargetInput.setText(fecTargetText());
                return;
            }
        }
        if (portInput != null) {
            String pv = portInput.getText().toString().trim();
            int pn = -1;
            try { pn = Integer.parseInt(pv); } catch (Exception e) {}
            if (pn < 1 || pn > 65535) {
                toast("SOCKS 端口须 1-65535, 当前 " + pv + ", 未保存");
                portInput.setText(String.valueOf(socksPortPref()));
                return;
            }
        }
        if (dnsDirectInput == null) return;
        // spinner 在 relayout 时也会回调 onItemSelected, 无变化
        // 直接返回: 不整表写 prefs、不刷控件、不触发重启,
        // 免得几秒一次的假保存打断输入。
        if (dnsDirectInput.getText().toString().trim()
                    .equals(prefs.getString("dnsDirect", DEFAULT_DNS_DIRECT))
                && dnsProxyInput.getText().toString().trim()
                    .equals(prefs.getString("dnsProxy",
                            "https://1.1.1.1/dns-query"))
                && portInput.getText().toString().trim()
                    .equals(prefs.getString("port", "1080"))
                && tunSwitch.isChecked() == prefs.getBoolean("tun", true)
                && ruleSpinner.getSelectedItemPosition()
                    == prefs.getInt("ruleMode", 0)
                && (ipv6Spinner == null
                    || ipv6Spinner.getSelectedItemPosition()
                        == ipv6ModePref())
                && (logSpinner == null
                    || logSpinner.getSelectedItemPosition()
                        == prefs.getInt("logLevel", 0))
                && (heartbeatSpinner == null
                    || heartbeatSpinner.getSelectedItemPosition()
                        == prefs.getInt("heartbeatMode", 0))
                && (memSpinner == null
                    || memSpinner.getSelectedItemPosition()
                        == prefs.getInt("memLimitMode", 0))
                && (appEnableSwitch == null
                    || appModeFromSwitches()
                        == prefs.getInt("appMode", 0))
                && (smartDnsSwitch == null
                    || smartDnsSwitch.isChecked()
                        == prefs.getBoolean("smartDns", false))
                && (fecTargetInput == null
                    || normalizeFecTarget(
                            fecTargetInput.getText().toString())
                        .equals(fecTargetText()))) {
            return;
        }
        String before = settingsSignature();
        prefs.edit()
                .putString("dnsDirect", dnsDirectInput.getText().toString().trim())
                .putString("dnsProxy", dnsProxyInput.getText().toString().trim())
                .putString("port", portInput.getText().toString().trim())
                .putBoolean("tun", tunSwitch.isChecked())
                .putInt("ruleMode", ruleSpinner.getSelectedItemPosition())
                .putInt("ipv6Mode", ipv6Spinner == null
                        ? ipv6ModePref()
                        : ipv6Spinner.getSelectedItemPosition())
                .putInt("logLevel", logSpinner == null
                        ? prefs.getInt("logLevel", 0)
                        : logSpinner.getSelectedItemPosition())
                .putInt("heartbeatMode", heartbeatSpinner == null
                        ? prefs.getInt("heartbeatMode", 0)
                        : heartbeatSpinner.getSelectedItemPosition())
                .putInt("memLimitMode", memSpinner == null
                        ? prefs.getInt("memLimitMode", 0)
                        : memSpinner.getSelectedItemPosition())
                // appMode 只由分应用双开关监听器落盘, saveSettings
                // 不覆写 (开关未同步/页面重建时曾把白名单模式冲成 0)。
                .putInt("appMode", prefs.getInt("appMode", 0))
                .putBoolean("smartDns", smartDnsSwitch == null
                        ? prefs.getBoolean("smartDns", false)
                        : smartDnsSwitch.isChecked())
                // 手动规则不随其它设置自动保存, 只点保存按钮落盘,
                // 免得编辑/粘贴中途被开关/失焦触发的保存带走。
                .putString("manualRules", prefs.getString("manualRules", ""))
                .putString("fecTarget", fecTargetInput == null
                        ? fecTargetText()
                        : normalizeFecTarget(
                                fecTargetInput.getText().toString()))
                .apply();
        if (fecTargetInput != null && !settingsEditing()
                && !fecTargetText().equals(
                        fecTargetInput.getText().toString().trim())) {
            fecTargetInput.setText(fecTargetText());
        }
        refreshAppEntry();
        refreshHome();
        if (!before.equals(settingsSignature())) {
            scheduleAutoRestart("设置变更");
        }
    }

    private void saveSettingsQuiet() {
        try { saveSettings(); } catch (Exception ignored) {}
    }

    // 运行中改配置自动重启生效; 未运行只保存。短时间多次改动合并成一次。
    private void scheduleAutoRestart(String reason) {
        if (suppressAutoRestart || !CoreService.running) return;
        boolean appListReason = reason.contains("分应用")
                || reason.contains("自动选中");
        if (appListReason && prefs.getInt("appMode", 0) == 1
                && checkedPkgs.isEmpty()) {
            statusHandler.removeCallbacks(autoRestartRunnable);
            statusHandler.removeCallbacks(emptyWhitelistHold);
            LogBus.add("白名单为空: 挂起不重启, 旧 TUN 继续跑"
                    + " (自动选中/勾回后一轮切换, 5 秒仍为空则停)");
            statusHandler.postDelayed(emptyWhitelistHold, 5000);
            return;
        }
        if (appListReason)
            statusHandler.removeCallbacks(emptyWhitelistHold);
        boolean force = reason.contains("手动切换")
                || reason.contains("geodata");
        String sig = configSignature();
        if (!force) {
            if (restartInProgress && sig.equals(inProgressConfigSig)) {
                // 点回正在切换的配置: 取消先前排队的不同配置,
                // 本轮完成即是最新目标, 不再补一轮同配置重启。
                restartQueued = false;
                queuedConfigSig = "";
                return;
            }
            if (!restartInProgress && sig.equals(appliedConfigSig)) {
                // 已是生效配置 (含防抖期间点回来): 取消待执行。
                statusHandler.removeCallbacks(autoRestartRunnable);
                pendingConfigSig = "";
                pendingForceRestart = false;
                return;
            }
            if (!restartInProgress && sig.equals(pendingConfigSig)) {
                return; // 同配置已在防抖待执行, 不重复排/刷日志
            }
        }
        if (settingsEditing() && reason.contains("设置")) {
            // 编辑中不重启打断输入, 失焦/切页时补上。
            restartQueued = true;
            queuedConfigSig = sig;
            return;
        }
        resetStatsDisplay(); // 重启/切节点后统计不串旧会话
        if (force || !sig.equals(lastScheduleLogSig)) {
            LogBus.add("配置变更 (" + reason + "), 将自动重启生效");
            lastScheduleLogSig = sig;
        }
        if (restartInProgress) {
            // 只保留最新一份排队, 覆盖先前排队配置。
            restartQueued = true;
            queuedConfigSig = sig;
            return;
        }
        // 防抖合并 latest-wins: 每次新改动重置计时, 连点节点
        // 300ms 内只触发最后一次切换; 设置连改 800ms 合并;
        // 手动切换 UDP 立即执行。
        statusHandler.removeCallbacks(autoRestartRunnable);
        pendingConfigSig = sig;
        pendingForceRestart = force;
        long delay = reason.contains("手动切换") ? 0
                : reason.contains("节点") ? 300 : 800;
        statusHandler.postDelayed(autoRestartRunnable, delay);
    }

    private void cancelAutoRestart() {
        statusHandler.removeCallbacks(emptyWhitelistHold);
        statusHandler.removeCallbacks(autoRestartRunnable);
        restartInProgress = false;
        restartQueued = false;
        pendingVpnRestart = false;
        appliedConfigSig = "";
        inProgressConfigSig = "";
        pendingConfigSig = "";
        queuedConfigSig = "";
        pendingForceRestart = false;
        lastScheduleLogSig = "";
    }

    private void doAutoRestart() {
        if (!CoreService.running || restartInProgress) return;
        if (!activityResumed) {
            // 后台启动前台服务受限, 回到前台再重启。
            restartQueued = true;
            queuedConfigSig = configSignature();
            pendingConfigSig = "";
            return;
        }
        // 执行时刻取最新配置签名 (防抖期间的连点已合并到此)。
        inProgressConfigSig = configSignature();
        if (!pendingForceRestart
                && inProgressConfigSig.equals(appliedConfigSig)) {
            pendingConfigSig = "";
            return; // 点回已生效配置, 不重启
        }
        pendingConfigSig = "";
        pendingForceRestart = false;
        restartInProgress = true;
        if (!prepareAndStart(true)) {
            // 配置校验失败时旧连接保持运行; VPN 待授权时等回调再收尾。
            if (!pendingVpnRestart) {
                restartInProgress = false;
                restartQueued = false;
            }
        }
    }

    private void finishAutoRestart() {
        // 等 CoreService 本代次切换真完成 (预启动含 auto 回退最长
        // 约 20 秒), 不靠固定延时/旧时间戳猜成功; 预启动失败旧
        // 连接保留要明说并带原因。连改两次设置时旧代次轮询直接
        // 作废, 只认最新代次结果, 不串判定误报。
        final long gen = lastSwitchGen;
        long startedAt = System.currentTimeMillis();
        Runnable[] poll = new Runnable[1];
        poll[0] = () -> {
            if (gen > 0 && CoreService.switchDoneGen > gen) {
                // 已被更新的切换取代: 本轮询作废, 不提示不收尾,
                // restartInProgress 交新代次轮询清。
                return;
            }
            boolean done = gen > 0 && CoreService.switchDoneGen == gen;
            // 集成顺序切换启动最长约 25 秒, mismatch/下载版回退
            // 重试再约 25 秒, 失败回滚再约 25 秒: 至少等 95 秒,
            // 且切换还在进行就继续等 (180 秒硬顶防标志卡死)。
            long waited = System.currentTimeMillis() - startedAt;
            if (!done && CoreService.running
                    && (waited < 95000
                            || (CoreService.switchInProgress
                                    && waited < 180000))) {
                statusHandler.postDelayed(poll[0], 400);
                return;
            }
            restartInProgress = false;
            if (done && CoreService.switchSuccess) {
                appliedConfigSig = inProgressConfigSig;
                toast("配置已更新, 已切换生效");
                LogBus.add("配置已更新, 已切换生效");
            } else if (done && CoreService.running) {
                String reason = CoreService.switchFailReason;
                if (reason == null || reason.isEmpty()) reason = "启动失败";
                toast("新栈启动失败: " + reason);
                LogBus.add("新栈启动失败: " + reason);
            } else if (!done && CoreService.running
                    && CoreService.activeSwitchGen == gen
                    && CoreService.tunStartedMirror) {
                // 容错复核: 完成标记未到但新栈实际已活动且 TUN
                // started, 按成功处理不误报。
                toast("配置已更新, 已切换生效");
                LogBus.add("复核(收尾): 新栈实际已起 (活动代次="
                        + gen + ", TUN started), 按成功处理");
            } else if (!done && CoreService.running) {
                toast("新栈启动超时, 已保留旧连接");
                LogBus.add("新栈启动超时, 已保留旧连接 (等切换完成超时 "
                        + waited + "ms)");
            } else {
                String reason = CoreService.switchFailReason;
                toast(reason == null || reason.isEmpty()
                        ? "自动重启失败, 看日志"
                        : "自动重启失败: " + reason);
            }
            refreshHome();
            if (restartQueued) {
                restartQueued = false;
                String q = queuedConfigSig;
                queuedConfigSig = "";
                if (q.equals(appliedConfigSig)
                        || configSignature().equals(appliedConfigSig)) {
                    LogBus.add("重启期间的配置变更与已生效配置相同,"
                            + " 已合并, 不再重复重启");
                } else {
                    scheduleAutoRestart("重启期间又有配置变更");
                }
            }
        };
        statusHandler.postDelayed(poll[0], 400);
    }

    private void toggle() {
        if (CoreService.stopping) {
            // 断开后台进行中: 忽略点击 (含主线程曾被堵时
            // 排队的迟到点击), 防刚断开又被打开。
            toast("正在断开…");
            return;
        }
        if (CoreService.running) {
            cancelAutoRestart();
            resetStatsDisplay();
            Intent i = new Intent(this, CoreService.class);
            i.setAction(CoreService.ACTION_STOP);
            startService(i);
            toggleButton.postDelayed(this::refreshHome, 500);
            return;
        }
        clearRuntimeCaches();
        prepareAndStart(false);
    }

    // 手动开启连接前清缓存 (CacheClearPolicy 口径): 只删
    // cache 目录 (后台, 完成时报实际数) 与陈旧 tun.pid。
    // 旧配置/runtime* 恢复状态不删: 本函数在校验前跑, 恢复栈
    // (runtimeDesired+loadPersistedStack) 还指着 config/xray
    // 文件, 删了则启动失败/被杀后恢复指向不存在的文件;
    // 配置启动时原子重写, 删旧无收益。hello/site 学习
    // servers/sites 与 smart-domains.txt 保留由新核心恢复,
    // 日志如实说保留不说已清。智能 DNS 学习表与旧连接在核心
    // 进程内存, 新核心启动即空。自动重启不走这里。
    private void clearRuntimeCaches() {
        int cleared = 0;
        try {
            final java.io.File cacheDir = getCacheDir();
            new Thread(() -> {
                int n = deleteRecursive(cacheDir);
                LogBus.add("cache 目录清理完成: 实际删除 " + n + " 项");
            }, "clear-cache").start();
            for (String name : CacheClearPolicy.staleFiles()) {
                File f = new File(getFilesDir(), name);
                if (f.isFile() && f.delete()) cleared++;
            }
        } catch (Exception ignored) {}
        LogBus.add(CacheClearPolicy.logLine(cleared));
    }

    private int deleteRecursive(File f) {
        if (f == null || !f.exists()) return 0;
        int n = 0;
        if (f.isDirectory()) {
            File[] kids = f.listFiles();
            if (kids != null) {
                for (File k : kids) n += deleteRecursive(k);
            }
        }
        if (f.delete()) n++;
        return n;
    }

    // 启动与自动重启共用: 校验、写配置、VPN 授权检查、拉起/重启服务。
    // VPN 已授权时 VpnService.prepare 返回 null, 不重复弹窗。
    private boolean prepareAndStart(boolean restart) {
        suppressAutoRestart = true;
        try { saveSettings(); } finally { suppressAutoRestart = false; }
        JSONObject n = selNode();
        if (n == null) {
            toast("先去节点页新增节点");
            if (!restart) showTab(1);
            return false;
        }
        String server = n.optString("server", "").trim();
        String password = n.optString("password", "");
        String type = nodeType(n);
        try {
            splitHostPort(server);
            proxyOutboundJson(n, 1080);
        } catch (Exception e) {
            toast("节点配置不对: " + e.getMessage());
            return false;
        }
        if ("tsubasa".equals(type) && password.isEmpty()) {
            toast("节点密码为空");
            return false;
        }
        // 启动前统一校验: 存量 via+非 udp 节点 (旧版保存/导入
        // 进来的) 不许启动, 先改 UDP 再连, 不等核心拒启。
        try {
            validateViaTransport(n);
        } catch (Exception e) {
            toast(e.getMessage());
            LogBus.add("启动拦截: " + e.getMessage());
            return false;
        }
        try {
            parseManualRules(prefs.getString("manualRules", ""));
        } catch (Exception e) {
            toast("手动分流规则不对: " + e.getMessage());
            LogBus.add("手动分流规则不对: " + e.getMessage());
            return false;
        }
        int portNum;
        try {
            portNum = Integer.parseInt(portInput.getText().toString().trim());
            if (portNum < 1 || portNum > 65535) throw new NumberFormatException();
        } catch (Exception e) {
            toast("SOCKS 端口不对");
            return false;
        }
        // 连接前门控: prefs 里残留的过旧下载核心在写配置前切回
        // 内置, 本次连接直接用内置, 不先撞一次旧核心再回退。
        enforceGojniCapability("连接前", true);
        // keep legacy keys in sync for any fallback paths
        prefs.edit().putString("server", server).putString("password", password).apply();
        // 栈规格: 初次启动用组 0; 运行中切换用另一组配置文件 +
        // 备用端口并行预启动, 旧栈端口/配置不动, 失败保留旧连接,
        // 切换后用户端口由转发器占住。内部端口 (core socks/Xray
        // 入站/v6 改写/control) 全走 ControlPort 随机选当前空闲
        // 回环端口 (探测绑定确认, 分身多实例防撞), 避开用户 SOCKS
        // 口、活动栈端口与本栈已选端口; 不再固定 1081/1083, 也不再
        // +100/+200 推算备用口。唯一例外: 普通节点 TUN 关初次启动
        // Xray 入站即对外用户 SOCKS 口本身, 保持用户填的值不变。
        boolean tsubasaNode = "tsubasa".equals(type);
        boolean switching = restart && CoreService.running;
        specSet = switching ? 1 - prefs.getInt("activePortSet", 0) : 0;
        java.util.Set<Integer> used = new java.util.HashSet<>();
        used.add(portNum);
        if (switching) {
            used.add(prefs.getInt("runtimeCoreSocksPort", -1));
            used.add(prefs.getInt("runtimeXrayPort", -1));
            used.add(prefs.getInt("runtimeV6Port", -1));
            used.add(prefs.getInt("runtimeControlPort", -1));
        }
        specCoreSocksPort = ControlPort.pickFree(used);
        used.add(specCoreSocksPort);
        boolean xrayIsUserPort = !tsubasaNode && !tunSwitch.isChecked()
                && !switching;
        specXrayPort = xrayIsUserPort ? portNum
                : ControlPort.pickFree(used);
        used.add(specXrayPort);
        specV6Port = ControlPort.pickFree(used);
        used.add(specV6Port);
        specControlPort = ControlPort.pickFree(used);
        // 双模式判定: tsubasa 恒集成核心 TUN 直喂 (TUN 开关只
        // 影响普通节点); 普通节点 = Xray+hev (TUN 关纯 SOCKS)。
        boolean integrated = tsubasaNode;
        try {
            if (tsubasaNode) {
                writeConfig(n, server, password, specCoreSocksPort,
                        specControlPort,
                        specSet == 0 ? "config.toml" : "config-next.toml",
                        integrated);
            }
            if (!integrated) {
                writeXrayConfig(specCoreSocksPort, n, specXrayPort,
                        specV6Port,
                        specSet == 0 ? "xray.json" : "xray-next.json");
            }
        } catch (Exception e) {
            toast("写配置失败: " + e);
            return false;
        }
        if (restart) {
            LogBus.add("自动重启核心, 应用新配置…");
        } else {
            // 不清日志: 上次断联的记录 (含落盘恢复的) 要留着看原因,
            // 只加分隔行。显式清空在日志页按钮。
            LogBus.add("—— 新连接 ——");
        }
        if (integrated) {
            int ruleMode = Math.min(2, Math.max(0,
                    prefs.getInt("ruleMode", 0)));
            LogBus.add("集成模式: tsubasa 集成核心 TUN 直喂 (不启动 "
                    + "Xray/hev/yamabiko 子进程), 规则="
                    + RULE_MODES[ruleMode] + " (android.mode="
                    + new String[]{"split", "global", "direct"}[ruleMode]
                    + "), control=127.0.0.1:" + specControlPort
                    + ", MTU " + (viaOn(n) ? viaTunMtu(n) : ViaGuard.TUN_MTU)
                    + ", 更新走临时 SOCKS");
            int ipv6Mode = ipv6ModePref();
            try {
                LogBus.add("手动分流规则 " + parseManualRules(
                        prefs.getString("manualRules", "")).size()
                        + " 条 (优先于模式), 智能 DNS "
                        + (prefs.getBoolean("smartDns", false) ? "开" : "关"));
            } catch (Exception ignored) {}
            // 日志真值: 打实际生效 route.ipv6 + 来源 (节点
            // adv/粘贴覆盖优先于 App 档位), 不只按档位打印。
            String[] eff6 = effectiveRouteIpv6WithSource(n);
            String family6 = ImportPolicy.serverFamily(hostOf(server));
            LogBus.add("IPv6: 集成配置 route.ipv6=" + eff6[0]
                    + " (来源: " + eff6[1]
                    + ", App档位=" + IPV6_MODES[ipv6Mode]
                    + ", 服务端地址族=" + family6
                    + ", 纯IPv6标记=" + (nodePureV6(n) ? "开" : "关")
                    + ")"
                    + ("direct".equals(eff6[0])
                            ? " direct 仅高级参数可写, IPv6 走物理直连"
                            : ""));
            if (ruleMode == 2)
                LogBus.add("IPv6 警告: 全局直连 (android.mode=direct) "
                        + "下 IPv6 走物理直连引擎, route.ipv6="
                        + eff6[0] + " 的拦截/隧道不成立");
            if (nodePureV6(n)) {
                LogBus.add("IPv6 警告: "
                        + ImportPolicy.pureV6MarkedWarning());
            } else {
                String pureWarn = ImportPolicy.pureV6Warning(
                        family6, eff6[0]);
                if (!pureWarn.isEmpty())
                    LogBus.add("IPv6 警告: " + pureWarn
                            + " (服务端无IPv4出口请在节点编辑"
                            + "标记纯IPv6)");
            }
        } else {
            int ruleMode = Math.min(2, Math.max(0,
                    prefs.getInt("ruleMode", 0)));
            String family6 = ImportPolicy.serverFamily(hostOf(server));
            LogBus.add(ipv6LogLine(ipv6ModePref(), ruleMode)
                    + ", 服务端地址族=" + family6);
            String pureWarn = ImportPolicy.pureV6Warning(family6,
                    ipv6ModePref() == 2 ? "tunnel" : "block");
            if (!pureWarn.isEmpty())
                LogBus.add("IPv6 警告: " + pureWarn);
            LogBus.add("普通节点内部端口随机: Xray 入站 " + specXrayPort
                    + ", IPv6 改写 " + specV6Port
                    + " (用户 SOCKS " + portNum + " 不变)");
        }
        if ("tsubasa".equals(type)) {
            // 粘贴优先: 日志 paths 显示实际生效值。
            String logPaths = advTomlMode(n) ? advTomlTopValue(
                    n.optString("advToml", ""), "paths") : "";
            if (logPaths.isEmpty() && !advLegacyTomlOnly(n))
                logPaths = advVal(n, "paths");
            LogBus.add("隧道多路径 paths="
                    + (logPaths.isEmpty() ? "4(App默认)" : logPaths)
                    + " (transport=" + effectiveTransport(n)
                    + ", control paths 数组长度可核对)"
                    + advSummaryBits(n));
            LogBus.add(renewPortsSummary(n));
            if (viaOn(n))
                LogBus.add("中转: 官方加密链, 服务器地址是第一台"
                        + "中转机, MTU " + viaTunMtu(n)
                        + " (跟 mtu 走, 默认 1343)");
            LogBus.add(nodeCc(n)
                    ? "Copa 拥塞控制 cc 开 (实验功能, 服务端须同步 -cc)"
                    : "Copa 拥塞控制 cc 关");
            LogBus.add("Streams 开关 (配置意图, 协商结果看 control): TCP="
                    + (nodeStreams(n) ? "开" : "关")
                    + " UDP(datagram)=" + (nodeStreamsUdp(n) ? "开" : "关")
                    + "; 服务端未开/旧版 rc2~rc2.5 时自动退包模式不断连");
            LogBus.add(quicLogLine(n));
            String logLook = nodeLook(n);
            String[] effFec = effectiveFecTarget(n);
            LogBus.add("FEC target=" + effFec[0] + " (" + effFec[1]
                    + ", 残余丢包预算)"
                    + (!logLook.isEmpty() && !"none".equals(logLook)
                            ? ", look=" + logLook + " 伪装"
                                    + (nodeLookName(n).trim().isEmpty()
                                            ? "·自动选站 (空名, 核心挑站)"
                                            : "·指定域名")
                                    + " (obfs 关, 不共用)"
                            : nodeObfs(n)
                                    ? ", obfs 开 (313 默认伪装, 不写 prefix)"
                                    : ", obfs 关")
                    + (nodeHello(n)
                            ? ViaGuard.helloEffective(true, logLook)
                                    ? ", hello=browser 浏览器握手"
                                            + " (只对 313 服务端)"
                                    : ", hello=browser 已存未生效"
                                            + " (未开 QUIC/TLS 伪装)"
                            : ""));
        }
        if (integrated || tunSwitch.isChecked()) {
            Intent vpn = VpnService.prepare(this);
            if (vpn != null) {
                pendingVpnRestart = restart;
                startActivityForResult(vpn, 2);
                return false;
            }
        }
        startCoreService(portNum, restart);
        if (!restart) appliedConfigSig = configSignature();
        if (restart) finishAutoRestart();
        return true;
    }

    private void startCoreService(int portNum, boolean restart) {
        Intent i = new Intent(this, CoreService.class);
        i.setAction(restart ? CoreService.ACTION_RESTART : CoreService.ACTION_START);
        JSONObject sel = selNode();
        boolean tsu = sel != null && "tsubasa".equals(nodeType(sel));
        i.putExtra("tun", tsu || tunSwitch.isChecked());
        i.putExtra("port", portNum);
        i.putExtra("noYamabiko",
                sel != null && !"tsubasa".equals(nodeType(sel)));
i.putExtra("integrated", tsu);
        String bypassList = prefs.getString("bypass", "");
        int appModeVal = prefs.getInt("appMode", 0);
        i.putExtra("bypass", bypassList);
        i.putExtra("appMode", appModeVal);
        i.putExtra("tunAddr", tsu ? nodeTunAddr(sel) : "10.9.0.2");
        i.putExtra("ipv6Tunnel", tsu
                && "tunnel".equals(effectiveRouteIpv6(sel)));
        i.putExtra("ipv6Effective", tsu
                ? effectiveRouteIpv6(sel) : "block");
        LogBus.add("分应用传参: appMode=" + appModeVal
                + " (" + APP_MODES[Math.max(0, Math.min(2, appModeVal))]
                + "), 名单 " + (bypassList == null || bypassList.isEmpty()
                        ? 0 : bypassList.split(",").length) + " 个");
        i.putExtra("specSet", specSet);
        i.putExtra("coreSocksPort", specCoreSocksPort);
        i.putExtra("xrayPort", specXrayPort);
        i.putExtra("v6Port", specV6Port);
        i.putExtra("controlPort", specControlPort);
        i.putExtra("configFile",
                specSet == 0 ? "config.toml" : "config-next.toml");
        i.putExtra("xrayFile",
                specSet == 0 ? "xray.json" : "xray-next.json");
        if (restart) {
            // 发 intent 前取新代次并清旧成功状态, 收尾只认本代次。
            lastSwitchGen = CoreService.beginSwitchRequest();
            i.putExtra("switchGen", lastSwitchGen);
        }
        if (Build.VERSION.SDK_INT >= 26) startForegroundService(i);
        else startService(i);
        lastControlPollAt = 0;
        controlRttValid = false;
        homeStatsShown = false;
        fastEpisodeStartAt = System.currentTimeMillis();
        refreshHome();
        toggleButton.postDelayed(this::refreshHome, 300);
        // 连接后首查 700ms (正式版口径), 之后 stats 未出数 tick
        // 700ms 快查续上 (上限 15 秒), 出数回 5 秒; 非主页/
        // 后台不排, 回主页/前台立即补查。
        scheduleTick(HomePollPolicy.FAST_MS);
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if ((requestCode == 10 || requestCode == 11 || requestCode == 12)
                && resultCode == RESULT_OK && data != null
                && data.getData() != null) {
            if (requestCode == 10) importCore(data.getData(), "xray");
            else toast("隧道核心只用内置，不再导入");
            return;
        }
        if ((requestCode == 20 || requestCode == 21)
                && resultCode == RESULT_OK && data != null
                && data.getData() != null) {
            if (requestCode == 20) writeBackupLocal(data.getData());
            else readBackupLocal(data.getData());
            return;
        }
        if (requestCode == 22 && resultCode == RESULT_OK
                && data != null && data.getData() != null) {
            writeLogLocal(data.getData());
            return;
        }
        if (requestCode == 2) {
            boolean restart = pendingVpnRestart;
            pendingVpnRestart = false;
            if (resultCode == RESULT_OK) {
                int portNum = 1080;
                try { portNum = Integer.parseInt(portInput.getText().toString().trim()); }
                catch (Exception ignored) {}
                startCoreService(portNum, restart);
                if (restart) finishAutoRestart();
            } else {
                restartInProgress = false;
                restartQueued = false;
                toast("VPN 权限被拒绝, TUN 模式无法启动");
            }
        }
    }


    // ---------- 手动分流规则 ----------
    // 每行一条: direct/proxy/block + 域名(含子域)或 IP/CIDR, 也认
    // 直连/代理/拦截、值在前、官方 suffix,域名,direct 与
    // cidr,网段,block 写法。双核心同时写入: 集成核心写
    // [android] rules 官方格式, Xray 写 routing rules, 手动优先于
    // 规则模式与智能 DNS。
    static final class ManualRule {
        final String action; // direct | proxy | block
        final boolean isIp;
        final boolean v6;
        final String value;  // 域名后缀, 或 IP/CIDR (单 IP 已补 /32 /128)
        ManualRule(String action, boolean isIp, boolean v6, String value) {
            this.action = action; this.isIp = isIp;
            this.v6 = v6; this.value = value;
        }
        String goLine() {
            return (isIp ? "cidr," : "suffix,") + value + "," + action;
        }
    }

    private static String manualAction(String t) {
        switch (t.toLowerCase(java.util.Locale.ROOT)) {
            case "direct": case "直连": return "direct";
            case "proxy": case "代理": return "proxy";
            case "block": case "reject": case "拦截": case "拒绝": return "block";
            default: return null;
        }
    }

    static java.util.List<ManualRule> parseManualRules(String text) throws Exception {
        java.util.List<ManualRule> out = new java.util.ArrayList<>();
        java.util.Set<String> seen = new java.util.HashSet<>();
        if (text == null) return out;
        String[] lines = text.split("\n");
        for (int i = 0; i < lines.length; i++) {
            String line = lines[i].trim();
            if (line.isEmpty() || line.startsWith("#")) continue;
            String action = null, value = null;
            if (line.contains(",")) {
                String[] parts = line.split(",", -1);
                if (parts.length == 3) {
                    String kind = parts[0].trim().toLowerCase(java.util.Locale.ROOT);
                    if (!kind.equals("suffix") && !kind.equals("domain")
                            && !kind.equals("domain-suffix") && !kind.equals("cidr")
                            && !kind.equals("ip") && !kind.equals("ip-cidr")
                            && !kind.equals("keyword")) {
                        throw new Exception("第 " + (i + 1) + " 行类型不对: " + line);
                    }
                    if (kind.equals("keyword")) {
                        throw new Exception("第 " + (i + 1) + " 行 keyword 双核心口径不一致, 请改域名后缀");
                    }
                    value = parts[1].trim();
                    action = manualAction(parts[2].trim());
                } else if (parts.length == 2) {
                    action = manualAction(parts[0].trim());
                    value = parts[1].trim();
                    if (action == null) {
                        action = manualAction(parts[1].trim());
                        value = parts[0].trim();
                    }
                }
            } else {
                String[] parts = line.split("\\s+");
                if (parts.length == 2) {
                    action = manualAction(parts[0]);
                    value = parts[1];
                    if (action == null) {
                        action = manualAction(parts[1]);
                        value = parts[0];
                    }
                }
            }
            if (action == null || value == null || value.isEmpty()) {
                throw new Exception("第 " + (i + 1) + " 行格式不对: " + line
                        + " (应为 direct/proxy/block + 域名或 IP/CIDR)");
            }
            ManualRule rule = manualRule(action, value, i + 1);
            if (seen.add(rule.goLine())) out.add(rule);
        }
        return out;
    }

    private static ManualRule manualRule(String action, String value, int lineNo)
            throws Exception {
        String v = value.trim().toLowerCase(java.util.Locale.ROOT);
        if (v.startsWith("*.")) v = v.substring(2);
        if (v.startsWith("+.")) v = v.substring(2);
        while (v.startsWith(".")) v = v.substring(1);
        while (v.endsWith(".")) v = v.substring(0, v.length() - 1);
        boolean looksIp = v.contains(":") || v.matches("[0-9.]+(/[0-9]+)?");
        if (looksIp) {
            String addr = v;
            int bits = -1;
            int slash = v.indexOf('/');
            if (slash >= 0) {
                addr = v.substring(0, slash);
                try {
                    bits = Integer.parseInt(v.substring(slash + 1));
                } catch (Exception e) {
                    throw new Exception("第 " + lineNo + " 行 CIDR 不对: " + value);
                }
            }
            boolean v6 = addr.contains(":");
            if (!v6) {
                // InetAddress 会把 999.1.1.1 当主机名解析, IPv4 先逐段验。
                String[] octets = addr.split("\\.", -1);
                boolean ok4 = octets.length == 4;
                for (String o : octets) {
                    try {
                        int n = Integer.parseInt(o);
                        if (o.isEmpty() || n < 0 || n > 255) ok4 = false;
                    } catch (Exception e) { ok4 = false; }
                }
                if (!ok4) {
                    throw new Exception("第 " + lineNo + " 行 IP 不对: " + value);
                }
            }
            try {
                java.net.InetAddress ia = java.net.InetAddress.getByName(addr);
                if (v6 != (ia instanceof java.net.Inet6Address)) {
                    throw new Exception("bad ip");
                }
                addr = ia.getHostAddress().toLowerCase(java.util.Locale.ROOT);
            } catch (Exception e) {
                throw new Exception("第 " + lineNo + " 行 IP 不对: " + value);
            }
            int max = v6 ? 128 : 32;
            if (bits < 0) bits = max;
            if (bits > max) {
                throw new Exception("第 " + lineNo + " 行 CIDR 位数不对: " + value);
            }
            return new ManualRule(action, true, v6, addr + "/" + bits);
        }
        if (!v.matches("[a-z0-9_\u0080-\uffff-]+(\\.[a-z0-9_\u0080-\uffff-]+)*")
                || v.length() > 253) {
            throw new Exception("第 " + lineNo + " 行域名不对: " + value);
        }
        return new ManualRule(action, false, false, v);
    }

    private java.util.List<ManualRule> manualRules() {
        try {
            return parseManualRules(prefs.getString("manualRules", ""));
        } catch (Exception e) {
            return new java.util.ArrayList<>();
        }
    }

    // control 鉴权 token: SecureRandom 16 字节 = 32 hex, 存 prefs
    // runtimeControlToken (runtime* 前缀, 备份不带、恢复不覆盖)。
    // 已有合法 token 一律复用不轮换: 切换世代时新旧栈共用同一
    // token, 轮询旧 control 不会因 prefs 先换新而 401; BootReceiver/
    // sticky 恢复直接复用落盘 config.toml, token 必须与 prefs 里
    // 的一致, 每次准备规格轮换会让恢复路径的旧配置对不上。
    // 只在缺失/损坏时生成并 commit 落盘 (apply 异步落盘, 进程被杀
    // 可能丢, 恢复时 config 里有 token 而 prefs 没有就恒 401)。
    private String ensureControlToken() {
        String t = prefs.getString("runtimeControlToken", "");
        if (t != null && t.matches("[0-9a-f]{32}")) return t;
        byte[] b = new byte[16];
        new SecureRandom().nextBytes(b);
        StringBuilder sb = new StringBuilder(32);
        for (byte x : b) sb.append(String.format("%02x", x));
        t = sb.toString();
        prefs.edit().putString("runtimeControlToken", t).commit();
        return t;
    }

    // 所有 control 请求唯一入口 (全仓只有 /status 与
    // /update-socks/start|stop 三处, 无 /quit /logs 调用方):
    // 带 Authorization: Bearer <token>。只读已有 token 不生成:
    // 恢复路径核心用的是落盘旧配置, 现生成新 token 也对不上;
    // 无 token 时不带头 (旧核心/旧配置无鉴权, 照常通)。
    private HttpURLConnection controlConn(int controlPort, String path)
            throws Exception {
        HttpURLConnection c = (HttpURLConnection) new URL(
                "http://127.0.0.1:" + controlPort + path).openConnection();
        String t = prefs.getString("runtimeControlToken", "");
        if (t != null && t.matches("[0-9a-f]{32}")) {
            c.setRequestProperty("Authorization", "Bearer " + t);
        }
        return c;
    }

    // writeConfig 的 control-token 行: 内置与具备新能力的下载
    // 核心都写 (认识该键并校验 Bearer); 过旧下载核心已被门控
    // 切走, 这里再兜底不写, 防不认识的键起不来, 日志明说。
    private String controlTokenLine() {
        // 隧道核心只用内置，恒认识 control-token。
        return "control-token = \"" + ensureControlToken() + "\"\n";
    }

    // yamabiko/集成核心共用配置。集成模式 (tsubasa 恒集成): 去掉
    // socks-listen (TUN fd 直喂, 无 SOCKS 监听), control 每次启动
    // 随机空闲回环端口 (分身多实例防撞, 主页按 runtimeControlPort
    // 轮询), 加 android.mode 规则映射、手动规则与智能 DNS 表路径,
    // tun-mtu=1380 与 TunService establish MTU 对齐。其余节点
    // 参数 (paths=4/fec/obfs/cc/transport) 两模式一致。
    // 高级 TOML 全屏编辑页 (旧风格: 返回箭头+标题+保存胶囊)。
    // 保存写回 holder 并刷新入口行; 取消不改。说明只留顶部两行。
    private void showTomlEditor(String initial, String[] holder,
            Runnable onSaved) {
        Dialog dlg = new Dialog(this);
        dlg.requestWindowFeature(Window.FEATURE_NO_TITLE);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(BG);
        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.CENTER_VERTICAL);
        topBar.setPadding(dp(8), dp(10), dp(16), dp(6));
        topBar.setBackgroundColor(BG);
        topBar.setElevation(dp(6));
        Button backBtn = new Button(this);
        backBtn.setText("←");
        backBtn.setTextSize(22 * uiScale);
        backBtn.setTextColor(TXT);
        backBtn.setAllCaps(false);
        backBtn.setBackground(rippleBg(Color.TRANSPARENT, dp(999)));
        backBtn.setMinWidth(dp(48)); backBtn.setMinHeight(dp(48));
        backBtn.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        backBtn.setOnClickListener(v -> dlg.dismiss());
        topBar.addView(backBtn);
        TextView title = text("高级 TOML", 20, TXT, true);
        title.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        topBar.addView(title);
        Button saveBtn = new Button(this);
        saveBtn.setText("保存");
        saveBtn.setTextSize(16 * uiScale);
        saveBtn.setTextColor(Color.WHITE);
        saveBtn.setTypeface(Typeface.DEFAULT_BOLD);
        saveBtn.setAllCaps(false);
        saveBtn.setBackground(rippleBg(BTNBG, dp(999)));
        saveBtn.setElevation(dp(3));
        saveBtn.setMinWidth(dp(84)); saveBtn.setMinHeight(dp(48));
        saveBtn.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        // 没改动隐藏保存: 只看当前配置不会误保存覆盖菜单选择。
        saveBtn.setVisibility(View.GONE);
        topBar.addView(saveBtn);
        root.addView(topBar);
        TextView note = text("粘贴优先: 保存后以这里为准, 覆盖节点表单填的。"
                + "想恢复菜单选择, 点下方清空。", 12, SUB, false);
        note.setPadding(dp(20), 0, dp(20), dp(6));
        root.addView(note);
        EditText edit = input(initial, "# 只写要改的, 例:\nmtu = 1400");
        edit.setSingleLine(false);
        edit.setGravity(Gravity.TOP);
        edit.setTypeface(Typeface.MONOSPACE);
        edit.setTextSize(13 * uiScale);
        edit.setBackground(rounded(CARD, dp(20)));
        edit.setPadding(dp(16), dp(14), dp(16), dp(14));
        edit.setVerticalScrollBarEnabled(true);
        LinearLayout.LayoutParams elp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f);
        elp.leftMargin = dp(16);
        elp.rightMargin = dp(16);
        elp.bottomMargin = dp(10);
        edit.setLayoutParams(elp);
        root.addView(edit);
        // 改了内容才显示保存, 改回去与初始相同再隐藏。
        edit.addTextChangedListener(new TextWatcher() {
            @Override public void beforeTextChanged(CharSequence s,
                    int start, int count, int after) {}
            @Override public void onTextChanged(CharSequence s,
                    int start, int before, int count) {
                saveBtn.setVisibility(s.toString().equals(initial)
                        ? View.GONE : View.VISIBLE);
            }
            @Override public void afterTextChanged(
                    android.text.Editable s) {}
        });
        // 清空恢复菜单: 与保存按钮同高 48dp 同字号, 全宽旧风格。
        Button clearBtn = new Button(this);
        clearBtn.setText("清空，恢复菜单选择");
        clearBtn.setTextSize(16 * uiScale);
        clearBtn.setTextColor(TXT);
        clearBtn.setAllCaps(false);
        clearBtn.setBackground(rippleBg(CARD, dp(12)));
        clearBtn.setMinHeight(dp(48));
        LinearLayout.LayoutParams clp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        clp.leftMargin = dp(16);
        clp.rightMargin = dp(16);
        clp.bottomMargin = dp(16);
        clearBtn.setLayoutParams(clp);
        root.addView(clearBtn);
        dlg.setContentView(root);
        Window dw = dlg.getWindow();
        if (dw != null) {
            dw.setBackgroundDrawable(
                    new android.graphics.drawable.ColorDrawable(BG));
            dw.setLayout(WindowManager.LayoutParams.MATCH_PARENT,
                    WindowManager.LayoutParams.MATCH_PARENT);
            dw.setWindowAnimations(android.R.style.Animation_Translucent);
        }
        saveBtn.setOnClickListener(v -> new AlertDialog.Builder(
                this, dialogTheme())
                .setTitle("保存高级 TOML")
                .setMessage("保存后以 TOML 为准, 覆盖菜单/表单选择。"
                        + "想恢复菜单选择, 可在 TOML 页清空。")
                .setPositiveButton("保存", (d, w) -> {
                    holder[0] = edit.getText().toString();
                    if (onSaved != null) onSaved.run();
                    toast("高级 TOML 已保存, 节点保存后生效");
                    dlg.dismiss();
                })
                .setNegativeButton("取消", null)
                .show());
        clearBtn.setOnClickListener(v -> new AlertDialog.Builder(
                this, dialogTheme())
                .setTitle("清空，恢复菜单选择")
                .setMessage("清空高级 TOML 后, 保存节点即恢复"
                        + "菜单/表单选择生效。")
                .setPositiveButton("清空", (d, w) -> {
                    edit.setText("");
                    holder[0] = "";
                    if (onSaved != null) onSaved.run();
                    toast("已清空, 保存节点后恢复菜单选择");
                    dlg.dismiss();
                })
                .setNegativeButton("取消", null)
                .show());
        dlg.show();
    }

    // 生成配置 TOML 全文。forDisplay=true 时不写身份行
    // (exits/password/control/control-token/socks/tun-addr/[android]),
    // 供高级 TOML 全屏编辑器预填当前生效配置, 不露密码/token。
    private String buildConfigToml(JSONObject node, String server,
            String password, int port, int controlPort,
            boolean integrated, String androidMode, boolean forDisplay)
            throws Exception {
        // 生效链密码保真 (含 TOML via-password 迁移生效)。
        String viaPw = effectiveVia(node);
        boolean viaOn = !viaPw.isEmpty();
        String topLines = advLines(node, "");
        String pasteTop = advTomlTop(node);
        // 死参数 (312 核心读而不不用: tcp-sni/tcp-insecure/
        // cc.compete/failover/diag) 一律不写 TOML: 粘贴/表单
        // 残留全剥, 旧存量节点不重新保存也不再写出。
        String effLook = nodeLook(node).trim().toLowerCase(Locale.ROOT);
        boolean lookOn = !effLook.isEmpty() && !"none".equals(effLook);
        for (String dead : new String[]{"tcp-sni", "tcp-insecure",
                "failover", "diag", "sni", "transport"}) {
            topLines = stripTopKeyLine(topLines, dead);
            pasteTop = stripTopKeyLine(pasteTop, dead);
        }
        // tun-mtu 钳死与 TunService establish 对齐 (直连官方 1380,
        // via 按 mtu; 防 netstack 与 TUN 接口 MTU 不一致
        // 分片/黑洞); 表单/粘贴写了也剥掉统一写。
        if (integrated) {
            topLines = stripTopKeyLine(topLines, "tun-mtu");
            pasteTop = stripTopKeyLine(pasteTop, "tun-mtu");
        }
        // 链密码只写一遍 (生效值, 见 via-password 行): 粘贴/
        // 表单里的旧行剥掉防重复键与旧密码残留。
        topLines = ViaGuard.stripTopKey(topLines, "via-password");
        pasteTop = ViaGuard.stripTopKey(pasteTop, "via-password");
        // also 非空/生效 hello 改写 nodes= (官版核心 only
        // 入口: 核心无顶层 hello 键, 只认链接 hello=browser
        // -> TwoKeys); via+also 已在保存/导入/
        // validateViaTransport 拦, 这里兜底。hello+via 不
        // 拦 (官方链接可同带): URI 带 via= 生效, 下方
        // via-password 行保留只供 TunService 守卫认 via
        // 定 tun-mtu, 核心 nodes 形态忽略它 (main.go)。
        String also = nodeAlso(node);
        if (!also.isEmpty()) validateAlso(also, effectiveTransport(node), viaOn);
        boolean nodesForm = ViaGuard.nodesFormNeeded(also,
                nodeHello(node), effLook);
        String identityLine = forDisplay ? ""
                : nodesForm
                        ? "nodes = [\"" + tomlEscape(
                                nodesUri(node, server, password))
                                + "\"]\n"
                        : "exits = [\"exit=" + tomlEscape(server)
                                + "\"]\n"
                                + "password = \"" + tomlEscape(password)
                                + "\"\n";
        return identityLine
                + (integrated ? "" : "socks-listen = \"127.0.0.1:" + port + "\"\n")
                + "tun-addr = \"" + nodeTunAddr(node) + "/24"
                + (integrated && "tunnel".equals(effectiveRouteIpv6(node))
                        ? "," + nodeTunAddr6(node) + "/64" : "")
                + "\"\n"
                + (integrated ? "tun-mtu = "
                        + (viaOn ? viaTunMtu(node) : ViaGuard.TUN_MTU)
                        + "\n" : "")
                + (viaOn && !forDisplay ? "via-password = \""
                        + tomlEscape(viaPw) + "\"\n" : "")
                // transport 只写一遍生效值 (粘贴优先)。
                + "transport = \"" + effectiveTransport(node) + "\"\n"
                // 多路径默认 4 (节点 1-8, 核心允许 1..16)。
                + (advVal(node, "paths").isEmpty()
                        && !advTomlHasKey(node, "paths")
                        ? "paths = 4\n" : "")
                + topLines
                + CutNetPolicy.configLines(node.has("cutNet"),
                        node.optBoolean("cutNet", false),
                        advTomlHasKey(node, "renew-flows"),
                        advTomlHasKey(node, "knock"))
                + (forDisplay ? "" : "control = \"127.0.0.1:" + controlPort + "\"\n"
                + controlTokenLine())
                + pasteTop
                // fec target: 残余丢包预算 0.001 (只对 312 及
                // 以前服务端; 313 服务端新 FEC 不吃此参数)。
                // obfs prefix 313 起不写默认: 写 tls 每 UDP 包
                // 17 03 03 头可识别, 不写只在 TCP 头下像 TLS。
                // 开关键粘贴优先: 粘贴里写了 enabled/tcp/udp 就用粘贴的
                // (advTomlSections 拼入), 开关行不重复写防重复键。
                + "\n[fec]\n"
                + (advTomlHasKey(node, "fec.enabled") ? ""
                        : "enabled = " + nodeFec(node) + "\n")
                + (advVal(node, "fec.target").isEmpty()
                        && !advTomlHasKey(node, "fec.target")
                        ? "target = " + effectiveFecTarget(node)[0]
                                + "\n" : "")
                + advLines(node, "fec")
                + "\n[obfs]\n"
                + (advTomlHasKey(node, "obfs.enabled") ? ""
                        : "enabled = " + nodeObfs(node) + "\n")
                + advLines(node, "obfs")
                // Copa: 核心只读 cc.enabled; cc.compete 已废弃不写。
                + "\n[cc]\n"
                + (advTomlHasKey(node, "cc.enabled") ? ""
                        : "enabled = " + nodeCc(node) + "\n")
                + advLines(node, "cc")
                + "\n[streams]\n"
                + (advTomlHasKey(node, "streams.tcp") ? ""
                        : "tcp = " + nodeStreams(node) + "\n")
                + (advTomlHasKey(node, "streams.udp") ? ""
                        : "udp = " + nodeStreamsUdp(node) + "\n")
                // QUIC 官方 VN: 默认写 http3=false; 粘贴写了
                // http3 以粘贴为准不重复写 (粘贴 true=放行)。
                + (advTomlHasKey(node, "streams.http3") ? ""
                        : "http3 = false\n")
                + advLines(node, "streams")
                // IPv6 档位映射: 允许=tunnel, 自动/禁止同为
                // block。pref 行条件与 effective 共用判定:
                // 来源是 App 档位才写 pref 行 (legacy adv 不
                // 生效、粘贴空值视为未写都走这里), 来源是
                // 粘贴/adv 时由那两处写出, 不重复不打架。
                + (integrated
                        ? "\n[route]\n"
                                + (("App档位".equals(
                                        effectiveRouteIpv6WithSource(
                                                node)[1])
                                        || nodePureV6(node))
                                        ? "ipv6 = \""
                                                + effectiveRouteIpv6(node)
                                                + "\"\n"
                                        : "")
                                + advLines(node, "route")
                        : advExtraSections(node).isEmpty()
                                && advLines(node, "route").isEmpty() ? ""
                                : "\n[route]\n" + advLines(node, "route"))
                + advExtraSections(node)
                + advTomlSections(node)
                // conf 解析器不支持顶层点号键 (validName 无 '.'), 必须
                // 写 [android] 段; 放最后避免后续根键被吞进该段。
                + (integrated && !forDisplay
                        ? androidSection(androidMode, node) : "");
    }

    private void writeConfig(JSONObject node, String server, String password,
                             int port, int controlPort, String file,
                             boolean integrated)
            throws Exception {
        validateViaTransport(node);
        enforceGojniCapability("写配置前", false);
        int ruleMode = Math.min(2, Math.max(0, prefs.getInt("ruleMode", 0)));
        String androidMode = new String[]{"split", "global", "direct"}[ruleMode];
        String cfg = buildConfigToml(node, server, password, port,
                controlPort, integrated, androidMode, false);
        writeFile(file, cfg);
    }


    // [android] 段: mode + 手动规则 (官方格式) + 智能 DNS 表路径
    // (智能关时不写, 核心不加载)。
    private String androidSection(String androidMode, JSONObject node) {
        StringBuilder sb = new StringBuilder();
        sb.append("\n[android]\nmode = \"").append(androidMode).append("\"\n");
        // 环端口按空间两分段 (只看 userId 主/分身, 与包名无关):
        // 主屏/分身共用一个 NAT 身份, 不分段时两边 renew 换流
        // 踩对方刚用过的端口, 对方连接中。正式与共存共用同两段,
        // 四身份全开仍可互踩 (li 选休息周期长, 接受此代价)。
        int ringSegment = android.os.Process.myUid() / 100000 != 0 ? 1 : 0;
        sb.append("ring-segment = ").append(ringSegment).append("\n");
        if (nodePureV6(node)) {
            // 纯 IPv6 服务端: 核心据此保留 AAAA、隧道 DNS 问
            // v6 解析器、强制 IPv6 进隧道 (3886)。
            sb.append("pure-v6 = true\n");
        }
        java.util.List<ManualRule> rules = manualRules();
        if (!rules.isEmpty()) {
            sb.append("rules = [");
            for (int i = 0; i < rules.size(); i++) {
                if (i > 0) sb.append(", ");
                sb.append("\"").append(tomlEscape(rules.get(i).goLine())).append("\"");
            }
            sb.append("]\n");
        }
        if (prefs.getBoolean("smartDns", false)) {
            sb.append("direct-domains = \"") // 旧键名兼容下载版旧核心 (它认识但忽略, 智能不生效也能起)
                    .append(tomlEscape(new File(getFilesDir(),
                            GeositeCn.OUTPUT_NAME).getAbsolutePath()))
                    .append("\"\n");
        }
        return sb.toString();
    }

    private String dnsServerJson(String addr, String domains, String expect, String tag) {
        return dnsServerJson(addr, domains, expect, tag, true);
    }

    private String dnsServerJson(String addr, String domains, String expect, String tag,
                                 boolean skipFallback) {
        StringBuilder sb = new StringBuilder();
        sb.append("{\"address\":").append(JSONObject.quote(addr));
        // 带 scheme 的地址 (https://、https+local://、tcp://、quic+local:// 等)
        // 端口写在地址里, 不加 port; 纯 IP 才补 53。
        if (!addr.contains("://")) {
            sb.append(",\"port\":53");
        }
        if (domains != null) sb.append(",\"domains\":[").append(domains).append("]");
        if (expect != null) sb.append(",\"expectIPs\":[").append(expect).append("]");
        // 单服务器 1.5 秒超时: 高丢包隧道下 DoH 等满默认约 4 秒会拖死
        // v4 改写建连 (真机 youtube/googlevideo 解析大量 deadline exceeded)。
        sb.append(",\"timeoutMs\":1500,\"skipFallback\":").append(skipFallback)
                .append(",\"tag\":").append(JSONObject.quote(tag)).append("}");
        return sb.toString();
    }

    // Xray 路由规则拼装。顺序: DNS 劫持 -> 私有直连 (局域网 IPv6 不拒)
    // -> 规则模式 (国内直连/全局直连) -> [v4 改写: 域名 catch-all ->
    // v4rewrite, IPv6 字面 -> block] -> 默认 proxy (IPv4 字面)。
    static String buildRules(int mode, int ipv6Mode, boolean tsubasa,
                             java.util.List<ManualRule> manual) {
        String blockV6 = ",{\"type\":\"field\",\"ip\":[\"::/0\"],"
                + "\"outboundTag\":\"block\"}";
        StringBuilder rules = new StringBuilder();
        // 底层 v4 改写 (本地 Xray 26.11.9 实测): 主入站 routeOnly:true,
        // 路由同时看嗅探域名与原始 IP; 只有 IPv6 来源+域名的连接经
        // v6loop 回第二入站 (routeOnly:false 目标改域名) 再 v4rewrite
        // 本地解析 IPv4 经 dialerProxy 交 proxy。IPv4 来源连接不解析、
        // 直达 proxy (最初行为), 避免所有国外域名都等 DoH 解析拖慢建连。
        // 允许档真允许: 不改写、不 block IPv6, 字面 v6 与
        // AAAA 域名按规则走 proxy (国内分流仍 direct)。
        boolean rewrite = mode != 2 && ipv6Mode != 2;
        boolean v6loop = rewrite || (ipv6Mode == 1 && mode == 2);
        rules.append("{\"type\":\"field\",\"inboundTag\":[\"dns-direct\"],\"outboundTag\":\"direct\"},");
        rules.append("{\"type\":\"field\",\"inboundTag\":[\"dns-proxy\"],\"outboundTag\":\"proxy\"},");
        rules.append("{\"type\":\"field\",\"protocol\":[\"dns\"],\"outboundTag\":\"dns-out\"}");
        // 手动规则优先于模式/智能 (DNS 自身流量除外, 上面已放行):
        // 按用户顺序逐条写, 先写的先命中。代理域名在 IPv6 改写
        // 场景走 v4rewrite 本地解析 IPv4 再交 proxy, 与 catch-all
        // 同口径; 代理 IPv6 字面在改写/禁止场景拦截逼回 IPv4。
        if (manual != null) {
            for (ManualRule r : manual) {
                String tag = r.action;
                if ("proxy".equals(tag) && !r.isIp
                        && (rewrite || ipv6Mode == 1)) {
                    tag = "v4rewrite";
                } else if ("proxy".equals(tag) && r.isIp && r.v6
                        && (rewrite || ipv6Mode == 1)) {
                    tag = "block";
                }
                rules.append(",{\"type\":\"field\",")
                        .append(r.isIp ? "\"ip\":[" : "\"domain\":[")
                        .append(JSONObject.quote(r.isIp ? r.value : "domain:" + r.value))
                        .append("],\"outboundTag\":\"").append(tag).append("\"}");
            }
        }
        if (v6loop) {
            rules.append(",{\"type\":\"field\",\"inboundTag\":[\"v6-in\"],"
                    + "\"domain\":[\"regexp:.*\"],\"outboundTag\":\""
                    + (mode == 2 ? "direct" : "v4rewrite") + "\"},");
            rules.append("{\"type\":\"field\",\"inboundTag\":[\"v6-in\"],"
                    + "\"ip\":[\"::/0\"],\"outboundTag\":\"block\"}");
        }
        rules.append(",{\"type\":\"field\",\"ip\":[\"geoip:private\"],\"outboundTag\":\"direct\"}");
        if (mode == 0) {
            // GitHub 黑名单先于 geosite:cn (更新版 cn 表带 github):
            // 手动规则已在上面, 手动 direct github 仍优先。
            rules.append(",{\"type\":\"field\",\"domain\":[")
                    .append(githubDomainJson())
                    .append("],\"outboundTag\":\"")
                    .append(rewrite || ipv6Mode == 1 ? "v4rewrite" : "proxy")
                    .append("\"}");
            rules.append(",{\"type\":\"field\",\"domain\":[\"geosite:cn\"],\"outboundTag\":\"direct\"}");
            rules.append(",{\"type\":\"field\",\"ip\":[\"geoip:cn\"],\"outboundTag\":\"direct\"}");
        }
        if (v6loop) {
            rules.append(",{\"type\":\"field\",\"domain\":[\"regexp:.*\"],"
                    + "\"ip\":[\"::/0\"],\"outboundTag\":\"v6loop\"}");
            rules.append(blockV6);
        }
        if (mode == 2) {
            rules.append(",{\"type\":\"field\",\"network\":\"tcp,udp\",\"outboundTag\":\"direct\"}");
        }
        return rules.toString();
    }

    // 普通节点 IPv6 日志行: 与 buildRules 实际规则一致,
    // 全局直连组合单独明说 (自动放行直连/禁止仍拒绝)。
    static String ipv6LogLine(int ipv6Mode, int ruleMode) {
        ipv6Mode = migrateIpv6Mode(ipv6Mode);
        if (ipv6Mode == 2)
            return "IPv6: 允许, 普通节点 IPv6 走代理 (纯 v6 站可连)";
        if (ruleMode == 2 && ipv6Mode == 1)
            return "IPv6: 禁止+全局直连, 字面 IPv6 仍拒绝逼回 IPv4";
        if (ruleMode == 2)
            return "IPv6: 自动+全局直连, IPv6 走物理直连不逼回 IPv4 "
                    + "(要全部逼回请改禁止档)";
        if (ipv6Mode == 1)
            return "IPv6: 禁止, 域名底层改写 IPv4, 字面 IPv6 拒绝";
        return "IPv6: 自动, 域名底层改写 IPv4, 字面 IPv6 拒绝 "
                + "(与禁止同为逼回 IPv4, 区别只在全局直连时)";
    }

    private void writeXrayConfig(int socksPort, JSONObject node,
                                 int xrayPort, int v6Port,
                                 String file) throws Exception {
        boolean tsubasa = "tsubasa".equals(nodeType(node));
        int mode = ruleSpinner.getSelectedItemPosition();
        String dnsDirect = dnsDirectInput.getText().toString().trim();
        if (dnsDirect.isEmpty()) dnsDirect = DEFAULT_DNS_DIRECT;
        String dnsProxy = dnsProxyInput.getText().toString().trim();
        if (dnsProxy.isEmpty()) dnsProxy = "https://1.1.1.1/dns-query";
        int ipv6Mode = ipv6Spinner == null ? ipv6ModePref()
                : ipv6Spinner.getSelectedItemPosition();
        String rules = buildRules(mode, ipv6Mode, tsubasa, manualRules());
        // 允许档真允许: 不改写、不 block IPv6, 字面 v6 与
        // AAAA 域名按规则走 proxy (国内分流仍 direct)。
        boolean rewrite = mode != 2 && ipv6Mode != 2;
        boolean v6loop = rewrite || (ipv6Mode == 1 && mode == 2);
        // 主入站 routeOnly:true 同时看域名与原始 IP, 只把 IPv6 来源送
        // 第二入站改写; 路由 IPIfNonMatch 不预解析域名 (IPOnDemand 会
        // 让每个域名连接先等 DNS, 是测速退化来源之一)。
        // v6Port 由 prepareAndStart 随机选空闲回环端口传入 (避开
        // 用户口/control/活动栈), 不再 xrayPort+2 推算固定口。
        String logLevel = LOG_LEVELS[Math.min(2, Math.max(0,
                logSpinner == null ? prefs.getInt("logLevel", 0)
                        : logSpinner.getSelectedItemPosition()))];
        // 代理 DNS 双服务器并行: 用户值 + 8.8.8.8 (用户值已是它则不重复);
        // serveStale 过期先用旧结果后台刷新; disableFallbackIfMatch 保住
        // 国内/国外分流, 未分类域名走 skipFallback:false 的回退条目。
        String dnsProxy2 = "https://8.8.8.8/dns-query";
        // 手动域名 DNS 优先: direct 域名问直连 DNS, proxy/block
        // 域名问代理 DNS; 其余 geosite 智能分拣兜底 (Xray 侧智能
        // DNS 本就有, 这里只加手动优先)。
        StringBuilder manualDirectDomains = new StringBuilder();
        StringBuilder manualProxyDomains = new StringBuilder();
        for (ManualRule r : manualRules()) {
            if (r.isIp) continue;
            StringBuilder dst = "direct".equals(r.action)
                    ? manualDirectDomains : manualProxyDomains;
            dst.append(",").append(JSONObject.quote("domain:" + r.value));
        }
        // GitHub 黑名单 DNS 优先走代理, 排在 geosite:cn 直连 DNS
        // 前 (更新版 cn 表带 github, 否则先命中直连 DNS); 用户手动
        // direct 覆盖 github 时不抢。expectIPs 不设: 镜像答案也收,
        // 路由层已保证走代理。
        boolean manualDirectGithub = false;
        for (ManualRule r : manualRules()) {
            if (r.isIp || !"direct".equals(r.action)) continue;
            for (String s : GITHUB_SUFFIXES) {
                if (s.equals(r.value) || s.endsWith("." + r.value)) {
                    manualDirectGithub = true;
                }
            }
        }
        StringBuilder dnsServers = new StringBuilder();
        if (!manualDirectGithub) {
            dnsServers.append(dnsServerJson(dnsProxy,
                    githubDomainJson(), null, "dns-proxy")).append(',');
        }
        dnsServers.append(dnsServerJson(dnsDirect,
                "\"geosite:cn\"" + manualDirectDomains, "\"geoip:cn\"", "dns-direct"));
        dnsServers.append(",").append(dnsServerJson(dnsProxy,
                "\"geosite:geolocation-!cn\"" + manualProxyDomains,
                "\"geoip:!cn\"", "dns-proxy"));
        if (!dnsProxy.equals(dnsProxy2)) {
            dnsServers.append(",").append(dnsServerJson(dnsProxy2,
                    "\"geosite:geolocation-!cn\"" + manualProxyDomains,
                    "\"geoip:!cn\"", "dns-proxy"));
        }
        dnsServers.append(",").append(dnsServerJson(dnsProxy, null, null, "dns-proxy", false));
        if (!dnsProxy.equals(dnsProxy2)) {
            dnsServers.append(",").append(dnsServerJson(dnsProxy2, null, null, "dns-proxy", false));
        }
        String cfg = "{\"log\":{\"loglevel\":\"" + logLevel + "\"},"
                + "\"dns\":{\"queryStrategy\":\"" + (ipv6Mode == 2 ? "UseIP" : "UseIPv4") + "\",\"serveStale\":true,"
                + "\"serveExpiredTTL\":3600,\"enableParallelQuery\":true,"
                + "\"disableFallbackIfMatch\":true,\"servers\":["
                + dnsServers + "]},"
                + "\"inbounds\":[{\"tag\":\"socks-in\",\"listen\":\"127.0.0.1\",\"port\":" + xrayPort + ",\"protocol\":\"socks\","
                + "\"settings\":{\"auth\":\"noauth\",\"udp\":true},"
                + "\"sniffing\":{\"enabled\":true,\"destOverride\":[\"http\",\"tls\",\"quic\"],\"routeOnly\":true}}"
                + (v6loop
                        ? ",{\"tag\":\"v6-in\",\"listen\":\"127.0.0.1\",\"port\":" + v6Port
                                + ",\"protocol\":\"socks\",\"settings\":{\"auth\":\"noauth\",\"udp\":true},"
                                + "\"sniffing\":{\"enabled\":true,\"destOverride\":[\"http\",\"tls\",\"quic\"],\"routeOnly\":false}}"
                        : "")
                + "],"
                + "\"outbounds\":["
                + proxyOutboundJson(node, socksPort) + ","
                + "{\"tag\":\"direct\",\"protocol\":\"freedom\",\"streamSettings\":{\"sockopt\":{\"domainStrategy\":\"" + (ipv6Mode == 2 ? "UseIP" : "UseIPv4") + "\"}}},"
                + "{\"tag\":\"dns-out\",\"protocol\":\"dns\"},"
                // block 不能用 blackhole: 它接住连接吞数据挂等超时, App 不回退
                // IPv4 (真机 YouTube 连不上反复重试 IPv6)。freedom firewall
                // 无条件 block + delay:0 立即关闭逼回退; 进 block 出站的目标
                // 本就该拒 (IPv6 拦截), 无条件全拦也不会误放行域名目标直连。
                // 内置 26.12.22 只写 firewall; 下载的旧/未知核心双写:
                // 26.11.9 不认 firewall 只认 finalRules, 只写 firewall
                // 旧核心 block 会静默变直连; 新核心双写只多一行弃用警告。
                + "{\"tag\":\"block\",\"protocol\":\"freedom\",\"settings\":"
                + "{\"firewall\":[{\"action\":\"block\",\"delay\":0}]"
                + ("builtin".equals(xraySelected()) ? ""
                        : ",\"finalRules\":[{\"action\":\"block\",\"delay\":0}]")
                + "}},"
                // v4rewrite: freedom 本地按 UseIPv4 解析域名 (走已配置 DNS,
                // 国外 DoH 经 proxy), 解析出的 IPv4 经 dialerProxy 交 proxy
                // 出站拨号。本地实测假 SOCKS 上游收到 IPv4 IP 而非域名/IPv6。
                + "{\"tag\":\"v4rewrite\",\"protocol\":\"freedom\",\"streamSettings\":"
                + "{\"sockopt\":{\"domainStrategy\":\"UseIPv4\",\"dialerProxy\":\"proxy\"}}}"
                + (v6loop
                        ? ",{\"tag\":\"v6loop\",\"protocol\":\"socks\",\"settings\":"
                                + "{\"address\":\"127.0.0.1\",\"port\":" + v6Port + "}}"
                        : "")
                + "],"
                + "\"routing\":{\"domainStrategy\":\"IPIfNonMatch\",\"rules\":[" + rules + "]}}";
        writeFile(file, cfg);
    }

    // 原子写: 临时文件+fsync+rename, 不原地截断。配置含节点
    // 密码且恢复栈可能还指着旧文件, 写一半被杀/失败须留旧版。
    private void writeFile(String name, String content) throws Exception {
        AtomicFile.write(new File(getFilesDir(), name), content);
    }


    // TOML 双引号串转义 (核心 Go Unquote 口径): 反斜杠/引号/
    // 控制字符都转义, 密码含首尾空格/换行也保真不写坏行。
    private static String tomlEscape(String s) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            switch (c) {
                case '\\': sb.append("\\\\"); break;
                case '"': sb.append("\\\""); break;
                case '\n': sb.append("\\n"); break;
                case '\r': sb.append("\\r"); break;
                case '\t': sb.append("\\t"); break;
                default:
                    if (c < 0x20 || c == 0x7F)
                        sb.append(String.format(Locale.US,
                                "\\u%04x", (int) c));
                    else sb.append(c);
            }
        }
        return sb.toString();
    }

    // ---------- node protocols ----------

    private static final String[] NODE_TYPES =
            {"tsubasa", "vless", "vmess", "trojan", "ss", "socks"};
    private static final String[] NODE_TYPE_LABELS =
            {"tsubasa 隧道", "VLESS", "VMess", "Trojan", "Shadowsocks", "SOCKS"};

    private static String nodeType(JSONObject n) {
        String t = n == null ? "tsubasa" : n.optString("type", "tsubasa");
        return t == null || t.isEmpty() ? "tsubasa" : t;
    }

    private static String nodeTypeLabel(String type) {
        for (int i = 0; i < NODE_TYPES.length; i++) {
            if (NODE_TYPES[i].equals(type)) return NODE_TYPE_LABELS[i];
        }
        return type;
    }

    private static JSONObject nodeParams(JSONObject n) {
        JSONObject p = n == null ? null : n.optJSONObject("params");
        return p == null ? new JSONObject() : p;
    }

    // 段头行 -> 段名 (认 [fec] 与 [fec] # 尾注释, 官方示例写法);
    // 不是段头返回 null。列表值行 dns = [...] 不算段头。
    private static String tomlSectionName(String line) {
        if (!line.startsWith("[")) return null;
        int close = line.indexOf(']');
        if (close < 0) return null;
        String rest = line.substring(close + 1).trim();
        if (!rest.isEmpty() && !rest.startsWith("#")) return null;
        String name = line.substring(1, close).trim();
        return name.isEmpty() || name.contains("=") ? null : name;
    }

    // 粘贴里的布尔键 (fec.enabled 等) 优先于节点开关; 没写返回 null。
    private static Boolean advTomlBool(JSONObject n, String fullKey) {
        if (!advTomlMode(n)) return null;
        String section = "";
        Boolean out = null;
        for (String raw : normalizeAdvToml(
                n.optString("advToml", ""), false).split("\n")) {
            String line = raw.trim();
            if (line.isEmpty() || line.startsWith("#")) continue;
            String secName = tomlSectionName(line);
            if (secName != null) { section = secName; continue; }
            int eq = line.indexOf('=');
            if (eq < 0) continue;
            String full = section.isEmpty()
                    ? line.substring(0, eq).trim()
                    : section + "." + line.substring(0, eq).trim();
            if (!full.equals(fullKey)) continue;
            String v = line.substring(eq + 1).trim();
            int hash = v.indexOf(" #");
            if (hash >= 0) v = v.substring(0, hash).trim();
            if (v.equals("true")) out = Boolean.TRUE;
            else if (v.equals("false")) out = Boolean.FALSE;
        }
        return out;
    }

    // 隧道参数每节点独立; 旧节点无字段默认 FEC/混淆开、auto。
    // 粘贴优先: 粘贴写了开关键以粘贴为准 (显示/日志/链接同口径)。
    private static boolean nodeFec(JSONObject n) {
        Boolean b = advTomlBool(n, "fec.enabled");
        if (b != null) return b;
        return n == null || n.optBoolean("fec", true);
    }

    // look 与 obfs 不共用: look 开时 obfs 有效值恒关 (显示/配置/链接
    // 都按有效值, 不出现两边都开)。
    private static boolean nodeObfs(JSONObject n) {
        if (n == null) return false;
        String look = nodeLook(n);
        if (!look.isEmpty() && !"none".equals(look)) return false;
        Boolean b = advTomlBool(n, "obfs.enabled");
        if (b != null) return b;
        return n.optBoolean("obfs", true);
    }

    // 节点 look 值: 粘贴优先, 其次常用参数; 旧 TOML-only
    // 节点只认 TOML (其 adv 为过期表单值)。
    private static String nodeLook(JSONObject n) {
        if (n == null) return "";
        String v = advTomlMode(n)
                ? advTomlTopValue(n.optString("advToml", ""), "look") : "";
        if (v.isEmpty() && !advLegacyTomlOnly(n))
            v = advVal(n, "look");
        return v; // look=tls 官版档, 保留不迁移
    }

    // 节点 look-name 值: 同 nodeLook 口径 (粘贴优先, 旧 TOML-only
    // 只认 TOML)。
    private static String nodeLookName(JSONObject n) {
        if (n == null) return "";
        String v = advTomlMode(n)
                ? advTomlTopValue(n.optString("advToml", ""),
                        "look-name") : "";
        if (!v.isEmpty()) return v;
        if (!advLegacyTomlOnly(n)) return advVal(n, "look-name");
        return "";
    }

    // 伪装单选下标: 0 关闭 1 QUIC 2 obfs 3 TLS (互斥)。
    // 按实际生效值判 (粘贴优先): look 开优先于 obfs; 无 look
    // 看 obfs 有效值; 新建 (null) 默认 Chrome QUIC。
    private static int nodeDisguise(JSONObject n) {
        if (n == null) return 1;
        String look = nodeLook(n).trim().toLowerCase(Locale.ROOT);
        if ("quic".equals(look)) return 1;
        if ("tls".equals(look)) return 3;
        if (!look.isEmpty() && !"none".equals(look)) return 1;
        return nodeObfs(n) ? 2 : 0;
    }

    // 节点列表伪装标识: look 开时区分自动选站 (空名) 与指定
    // 域名, 不显示空白/未知, 更不误标 obfs。
    private static String disguiseDisplay(JSONObject n) {
        int d = nodeDisguise(n);
        String label = DISGUISE_LABELS[d];
        if (d == 1 || d == 3)
            label += nodeLookName(n).trim().isEmpty()
                    ? "·自动选站" : "·指定域名";
        return label;
    }

    // Copa 拥塞控制 (cc): 官方实验功能默认关, 要服务端同步 -cc 两端都开。
    private static boolean nodeCc(JSONObject n) {
        Boolean b = advTomlBool(n, "cc.enabled");
        if (b != null) return b;
        return n != null && n.optBoolean("cc", false);
    }

    // Streams: 开=TCP 走 streams 绕 FEC (默认, 同官方); 关=datagrams
    // 包模式 TCP 包进 FEC。旧节点无字段默认开。
    private static boolean nodeStreams(JSONObject n) {
        Boolean b = advTomlBool(n, "streams.tcp");
        if (b != null) return b;
        return n == null || n.optBoolean("streams", true);
    }

    // UDP datagram: 默认关 (同官方), UDP 留包模式进 FEC/HARQ;
    // 开才写 streams.udp=true 走 datagram 只发一次。旧节点无字段默认关。
    private static boolean nodeStreamsUdp(JSONObject n) {
        Boolean b = advTomlBool(n, "streams.udp");
        if (b != null) return b;
        return n != null && n.optBoolean("streamsUdp", false);
    }

    // 启动日志: QUIC 官方 VN 拒绝 (默认 http3=false);
    // 粘贴 streams.http3=true 是唯一放行 (官方)。
    private static String quicLogLine(JSONObject n) {
        Boolean paste = advTomlBool(n, "streams.http3");
        return paste != null && paste
                ? "QUIC 模式=放行 (streams.http3=true, 粘贴)"
                : "QUIC 模式=官方VN拒绝 (http3=false)";
    }

    // ---- 常用参数 + 高级 TOML 粘贴 (空=官方/App 默认不写) ----
    // ADV_PARAMS 是配置生成/校验的官方键表 {键, 标签, 类型 s/b/i/f/l},
    // 键与核心 knownKeys 一致; 界面只露常用 5 项 (isCommonAdvKey),
    // 其余官方参数粘贴 TOML (几行或整份官方配置); 粘贴优先覆盖
    // 常用/开关/默认, 身份键自动去掉以节点表单为准。
    // 参数表自动生成: scripts/gen-adv-params.py 从核心 knownKeys 生成
    // AdvParams.java (标签在 scripts/labels.json), 核心加键重跑脚本即可。
    private static final String[][] ADV_PARAMS = AdvParams.TABLE;

    private static JSONObject nodeAdv(JSONObject n) {
        JSONObject a = n == null ? null : n.optJSONObject("adv");
        return a == null ? new JSONObject() : a;
    }

    private static String advVal(JSONObject n, String key) {
        return nodeAdv(n).optString(key, "").trim();
    }

    // 界面保留的常用参数; 其余官方参数走 TOML 粘贴。ADV_PARAMS 全表
    // 仍是配置生成/校验的键表, 旧节点已存键照常生效不丢。
    private static boolean isCommonAdvKey(String key) {
        switch (key) {
            case "paths":
            case "max-rate":
            case "hop":
            case "look":
            case "look-name":
                return true;
            default:
                return false;
        }
    }

    // 旧版 advMode=toml: TOML-only, adv 不生效。新版保存写 both:
    // 常用参数与 TOML 都生效。form: 只有常用/保留键。
    private static boolean advLegacyTomlOnly(JSONObject n) {
        return n != null && "toml".equals(n.optString("advMode", "form"))
                && !n.optString("advToml", "").trim().isEmpty();
    }

    // advToml 非空即生效, 不看 advMode: UI 保存只产出
    // form+空 / both+非空, form+非空只来自导入/备份/旧数据;
    // 若按 form 忽略, 编辑保存写 both 时 TOML 突然激活被拦
    // (或传输突变)。统一生效后守卫在导入/恢复/启动就判。
    private static boolean advTomlMode(JSONObject n) {
        return n != null
                && !n.optString("advToml", "").trim().isEmpty();
    }

    // 一行里 [ ] 净增减 (忽略引号内与 # 注释后), 判多行列表续行。
    private static int tomlBracketDelta(String line) {
        int d = 0;
        boolean inStr = false;
        for (int i = 0; i < line.length(); i++) {
            char c = line.charAt(i);
            if (c == '"' && (i == 0 || line.charAt(i - 1) != '\\'))
                inStr = !inStr;
            else if (!inStr && c == '#') break;
            else if (!inStr && c == '[') d++;
            else if (!inStr && c == ']') d--;
        }
        return d;
    }

    // 身份/App 管理键: 整份官方配置粘贴时自动去掉, 以节点表单为准。
    private static boolean isAdvIdentityKey(String section, String key) {
        if (!section.isEmpty()) return false;
        switch (key) {
            case "password":
            case "exits":
            case "nodes":
            case "active":
            case "control":
            case "control-token":
            case "socks-listen":
            case "server":
            case "tun-addr":
            case "tun":
            case "mode": // knownKeys 有, 但 adapter/proxy 由 App 定
                return true;
            default:
                // 死键 (transport 除外: 粘贴 transport 是真键)
                // 整份粘贴时去掉, 迁移忽略不拒。
                return DEAD_ADV_KEYS.contains(key)
                        && !"transport".equals(key);
        }
    }

    // 死键唯一名单 (3854 去重: isDeadAdvKey/身份键/校验提醒
    // 共用这一份, 不再各写一份漂移)。旧 adv 死键 (导入/存量
    // 迁移忽略不拒, 不写出): 核心 knownKeys 里
    // tcp-sni/tcp-insecure/cc.compete 是读而不用 (yamabiko
    // main.go 实锤), failover/diag 已删, sni 是旧 TCP 通道
    // 残留, transport 由节点表单单写不存 adv (但粘贴里的
    // transport 是真键, 不是身份键, 见 isAdvIdentityKey)。
    // streams.http3 不是死键: 粘贴 true 是唯一放行, 缺省
    // 写 false 走官方 VN; adv 存量值不写出 (advLines 跳过,
    // 防重复键)。
    private static final java.util.Set<String> DEAD_ADV_KEYS =
            new HashSet<>(java.util.Arrays.asList(
                    "tcp-sni", "tcp-insecure", "cc.compete",
                    "failover", "diag", "sni", "transport"));

    private static boolean isDeadAdvKey(String k) {
        return DEAD_ADV_KEYS.contains(k);
    }

    // 桌面参数 (3848 审计): 官方键, 桌面 yamabiko 生效, 安卓
    // TUN 不跑 (核心 androidtun 明说忽略 route.rules/apps/
    // names/gateway)。存量/粘贴保留不删用户数据, 但生成配置
    // 不再写出, 保存时明说不生效, 不让用户以为改了有用。
    // route.domestic/route.direct/route.china-direct 安卓分流
    // 真生效, 不在此列。
    private static boolean isDesktopAdvKey(String k) {
        // dns/names.probe/apps.smart-dns 安卓真生效 (3849 更正):
        // 喂核心 throughResolvers, 决定解析器地址绕开国内直连
        // 段, 不剥离不警告。其余桌面键照旧。
        if ("dns".equals(k) || "names.probe".equals(k)
                || "apps.smart-dns".equals(k)) return false;
        return "route.rules".equals(k) || "route.split".equals(k)
                || "route.refresh".equals(k)
                || k.startsWith("apps.") || k.startsWith("names.")
                || "socks.allow".equals(k) || "socks.no-key".equals(k)
                || k.startsWith("gateway.");
    }

    private static boolean isAdvAppSection(String section) {
        return section.equals("android")
                || section.equals("subscription")
                || section.equals("socks-keys")
                || section.equals("lanes");
    }

    // 粘贴归一化: 身份键与 App 段自动去掉 (整份官方配置可直接粘),
    // 同键写多遍只留最后一遍, 其余原样保留 (含注释/多行列表)。
    // forceObfsOff: look 开时把粘贴里 obfs.enabled 改 false (不共用);
    // 粘贴自身带 look 时也自动如此。保存/导入/生成配置都走这里,
    // 旧存量整份配置不重新保存也能生效。
    private static String normalizeAdvToml(String toml,
                                           boolean forceObfsOff) {
        if (toml == null || toml.trim().isEmpty()) return "";
        String look = "";
        {
            String sec = "";
            int depth = 0;
            for (String raw : toml.split("\n", -1)) {
                String line = raw.trim();
                if (depth > 0) { depth += tomlBracketDelta(line); continue; }
                if (line.isEmpty() || line.startsWith("#")) continue;
                String secName = tomlSectionName(line);
                if (secName != null) { sec = secName; continue; }
                int eq = line.indexOf('=');
                if (eq < 0) continue;
                depth = Math.max(0, tomlBracketDelta(
                        line.substring(eq + 1)));
                if (sec.isEmpty()
                        && line.substring(0, eq).trim().equals("look")) {
                    String v = ViaGuard.decodeValue(
                            line.substring(eq + 1));
                    look = v == null ? ""
                            : v.trim().toLowerCase(Locale.ROOT);
                }
            }
        }
        boolean obfsOff = forceObfsOff
                || (!look.isEmpty() && !"none".equals(look));
        // 先切条目: 段头/注释/空行各一条, 键值含多行列表续行一条。
        List<String> entries = new ArrayList<>();
        List<String> entryKeys = new ArrayList<>();
        String section = "";
        StringBuilder cur = null;
        String curKey = null;
        int depth = 0;
        for (String raw : toml.split("\n", -1)) {
            String line = raw.trim();
            if (cur != null) {
                cur.append(raw).append('\n');
                depth += tomlBracketDelta(line);
                if (depth <= 0) {
                    if (!"\0drop".equals(curKey)) {
                        entries.add(cur.toString());
                        entryKeys.add(curKey);
                    }
                    cur = null;
                    curKey = null;
                    depth = 0;
                }
                continue;
            }
            if (line.isEmpty() || line.startsWith("#")) {
                entries.add(raw + "\n");
                entryKeys.add(null);
                continue;
            }
            String secName = tomlSectionName(line);
            if (secName != null) {
                section = secName;
                if (!isAdvAppSection(section)) {
                    entries.add(raw + "\n");
                    entryKeys.add(null);
                }
                continue;
            }
            int eq = line.indexOf('=');
            if (eq < 0) {
                // 格式坏行原样留, validateAdvToml 保存时报错指出。
                entries.add(raw + "\n");
                entryKeys.add(null);
                continue;
            }
            String key = line.substring(0, eq).trim();
            if (isAdvAppSection(section)
                    || isAdvIdentityKey(section, key)) {
                // 身份键整条去掉 (含多行列表续行)。
                depth = Math.max(0, tomlBracketDelta(
                        line.substring(eq + 1)));
                if (depth > 0) {
                    cur = new StringBuilder();
                    curKey = "\0drop";
                }
                continue;
            }
            String full = section.isEmpty() ? key : section + "." + key;
            if ("cc.compete".equals(full)) continue; // 死参数不写出
            // 归一剥离 (导入时已明说, 这里保证生成配置真值):
            // route.ipv6="" 视为未写 (不与 effective/pref 行
            // 打架致核心校验失败); look-name="auto" 不是
            // 主机名, 剥掉=自动选站; hop 端口段核心不认时长
            // 外形态, 剥掉; NAT64/DNS64 前缀键 App/核心不认,
            // 剥掉不装生效 (服务端 NAT64 须服务端配置)。
            {
                String dv0 = ViaGuard.decodeValue(
                        line.substring(eq + 1));
                String v0 = dv0 == null ? "" : dv0.trim();
                boolean drop = ImportPolicy.isNat64Key(full)
                        || ("route.ipv6".equals(full) && v0.isEmpty())
                        || ("look-name".equals(full)
                                && "auto".equalsIgnoreCase(v0))
                        || ("hop".equals(full)
                                && ImportPolicy.isHopPortRange(v0));
                if (drop) {
                    depth = Math.max(0, tomlBracketDelta(
                            line.substring(eq + 1)));
                    if (depth > 0) {
                        cur = new StringBuilder();
                        curKey = "\0drop";
                    }
                    continue;
                }
            }
            // streams.http3 粘贴保留: 粘贴 true=放行, 否则官方 VN。
            // 粘贴的 obfs.prefix=tls 同样删 (313.33 迁移)。
            if ("obfs.prefix".equals(full)) {
                String dv = ViaGuard.decodeValue(
                        line.substring(eq + 1));
                if (dv != null && "tls".equalsIgnoreCase(dv.trim()))
                    continue;
            }
            String text = raw + "\n";
            if (obfsOff && full.equals("obfs.enabled"))
                text = "enabled = false\n";
            // paths 粘贴值钳 1-8 (裸整数才改写; 引号/坏值
            // 原样留给校验报错)。
            if (full.equals("paths")) {
                String pv = line.substring(eq + 1).trim();
                int hash = pv.indexOf('#');
                if (hash >= 0) pv = pv.substring(0, hash).trim();
                if (pv.matches("-?\\d+"))
                    text = "paths = " + clampPathsValue(pv) + "\n";
            }
            // transport/look 行归一: transport 旧 tcp/auto 迁移
            // udp, look 原样小写 canonical (tls 保留不迁移)。
            if (full.equals("transport") || full.equals("look")) {
                String dv = ViaGuard.decodeValue(
                        line.substring(eq + 1));
                if (dv != null) {
                    String low = dv.trim().toLowerCase(Locale.ROOT);
                    String conv = full.equals("transport")
                            ? androidTransport(low) : low;
                    text = full + " = \"" + tomlEscape(conv) + "\"\n";
                }
            }
            depth = Math.max(0, tomlBracketDelta(
                    line.substring(eq + 1)));
            if (depth > 0) {
                cur = new StringBuilder(text);
                curKey = full;
            } else {
                entries.add(text);
                entryKeys.add(full);
            }
        }
        if (cur != null && !"\0drop".equals(curKey)) {
            entries.add(cur.toString());
            entryKeys.add(curKey);
        }
        // 同键只留最后一遍。
        Set<String> seen = new HashSet<>();
        StringBuilder sb = new StringBuilder();
        List<String> keep = new ArrayList<>();
        for (int i = entries.size() - 1; i >= 0; i--) {
            String k = entryKeys.get(i);
            if (k != null && !seen.add(k)) continue;
            keep.add(entries.get(i));
        }
        for (int i = keep.size() - 1; i >= 0; i--) sb.append(keep.get(i));
        return sb.toString().trim();
    }

    // TOML 粘贴里某全键 (顶层键或 section.key) 是否已写 (归一化后)。
    private static boolean advTomlHasKey(JSONObject n, String fullKey) {
        if (!advTomlMode(n)) return false;
        String section = "";
        int depth = 0;
        for (String raw : normalizeAdvToml(
                n.optString("advToml", ""), false).split("\n")) {
            String line = raw.trim();
            if (depth > 0) { depth += tomlBracketDelta(line); continue; }
            if (line.isEmpty() || line.startsWith("#")) continue;
            String secName = tomlSectionName(line);
            if (secName != null) { section = secName; continue; }
            int eq = line.indexOf('=');
            if (eq < 0) continue;
            depth = Math.max(0, tomlBracketDelta(
                    line.substring(eq + 1)));
            String key = line.substring(0, eq).trim();
            String full = section.isEmpty() ? key : section + "." + key;
            if (full.equals(fullKey)) return true;
        }
        return false;
    }

    // TOML 粘贴段内键的值 (fullKey 如 route.ipv6), 无则空串;
    // 同键最后一遍为准 (粘贴优先口径)。值按核心口径解码
    // (Go 转义/裸值/尾注释), 否则 "AUTO"/"\u0061uto" 这类
    // 核心认得的写法 App 判不出, via 守卫被绕过。
    private static String advTomlSectionValue(JSONObject n,
            String fullKey) {
        if (!advTomlMode(n)) return "";
        String section = "";
        String out = "";
        int depth = 0;
        for (String raw : normalizeAdvToml(
                n.optString("advToml", ""), false).split("\n")) {
            String line = raw.trim();
            if (depth > 0) { depth += tomlBracketDelta(line); continue; }
            if (line.isEmpty() || line.startsWith("#")) continue;
            String secName = tomlSectionName(line);
            if (secName != null) { section = secName; continue; }
            int eq = line.indexOf('=');
            if (eq < 0) continue;
            depth = Math.max(0, tomlBracketDelta(
                    line.substring(eq + 1)));
            String key = line.substring(0, eq).trim();
            String full = section.isEmpty() ? key : section + "." + key;
            if (!full.equals(fullKey)) continue;
            String v = ViaGuard.decodeValue(line.substring(eq + 1));
            out = v == null ? "" : v.trim();
        }
        return out;
    }

    // TOML 粘贴顶层键的值 (解码后 trim), 无则空串;
    // 同键最后一遍为准。只认首个段头前的顶层区 (段内同名
    // 是 section.key, 不是顶层键)。
    private static String advTomlTopValue(String toml, String key) {
        String v = advTomlTopValueRaw(toml, key);
        return v == null ? "" : v.trim();
    }

    // 同上但保真不 trim (via-password 首尾空格是密码本身),
    // 无此键返回 null (与空串值区分)。
    private static String advTomlTopValueRaw(String toml, String key) {
        if (toml == null) return null;
        String out = null;
        int depth = 0;
        for (String raw : normalizeAdvToml(toml, false).split("\n")) {
            String line = raw.trim();
            if (depth > 0) { depth += tomlBracketDelta(line); continue; }
            if (tomlSectionName(line) != null) break;
            if (line.isEmpty() || line.startsWith("#")) continue;
            int eq = line.indexOf('=');
            if (eq < 0) continue;
            depth = Math.max(0, tomlBracketDelta(
                    line.substring(eq + 1)));
            if (!line.substring(0, eq).trim().equals(key)) continue;
            String v = ViaGuard.decodeValue(line.substring(eq + 1));
            out = v == null ? "" : v;
        }
        return out;
    }

    // paths 钳 1-8 (节点步进同口径): 高级 TOML 粘贴与
    // adv 存量值都过这里, 核心 1..16 不直通。非整数原样
    // 返回, 由校验/核心报错, 不静默改义。
    private static String clampPathsValue(String v) {
        try {
            long n = Long.parseLong(v.trim());
            return String.valueOf(Math.max(1, Math.min(8, n)));
        } catch (Exception e) {
            return v;
        }
    }

    // 表单值 -> TOML 值文本; 非法抛错给保存/启动提示, 不写坏配置。
    private static String advTomlValue(String type, String v) throws Exception {
        v = v.trim();
        switch (type) {
            case "b":
                if (!v.equals("true") && !v.equals("false"))
                    throw new Exception("须填 true/false: " + v);
                return v;
            case "i":
                return String.valueOf(Long.parseLong(v));
            case "f":
                return String.valueOf(Double.parseDouble(v));
            case "l":
            case "r": {
                if (v.startsWith("[")) return v;
                StringBuilder sb = new StringBuilder("[");
                boolean first = true;
                for (String it : v.split("r".equals(type) ? ";" : ",")) {
                    it = it.trim();
                    if (it.isEmpty()) continue;
                    if (!first) sb.append(", ");
                    first = false;
                    sb.append('"').append(tomlEscape(it)).append('"');
                }
                return sb.append(']').toString();
            }
            default:
                return '"' + tomlEscape(v) + '"';
        }
    }

    // 某段的高级行 (section 为空=顶层); 旧 TOML-only 表单不生效。
    // 粘贴优先: 粘贴里写了的键表单行跳过, 不重复不报错。
    private static String advLines(JSONObject node, String section)
            throws Exception {
        if (advLegacyTomlOnly(node)) return "";
        StringBuilder sb = new StringBuilder();
        for (String[] prm : ADV_PARAMS) {
            String key = prm[0];
            int dot = key.indexOf('.');
            String sec = dot < 0 ? "" : key.substring(0, dot);
            if (!sec.equals(section)) continue;
            if (isDeadAdvKey(key)) continue;
            if (isDesktopAdvKey(key)) continue; // 安卓不生效不写出
            // streams.http3 只由默认 false/粘贴写, adv 存量
            // 值不写出防同段重复键与双参数冲突。
            if ("streams.http3".equals(key)) continue;
            // 存量 obfs.prefix=tls 不写出 (313.33 官方要求删:
            // 每 UDP 包可识别); prefix=none 是用户显式选择保留。
            if ("obfs.prefix".equals(key)
                    && "tls".equalsIgnoreCase(advVal(node, key).trim()))
                continue;
            if (advTomlHasKey(node, key)) continue;
            String v = advVal(node, key);
            if (v.isEmpty()) continue;
            // hop 端口段存量值不写配置 (核心 hop 只认时长)。
            if ("hop".equals(key) && ImportPolicy.isHopPortRange(v))
                continue;
            // 纯 IPv6 标记强制 tunnel: adv route.ipv6 不写出,
            // 只写 pref 行 tunnel, 不重复不打架。
            if ("route.ipv6".equals(key) && nodePureV6(node))
                continue;
            // 切连接网络开关字段存在时覆盖 adv 表单两键
            // (开关行统一写, 粘贴仍逐键优先)。
            if (("renew-flows".equals(key) || "knock".equals(key))
                    && node.has("cutNet"))
                continue;
            if ("paths".equals(key)) v = clampPathsValue(v);
            // look=tls 保留不迁移 (官版档, 只配 faketcp,
            // 联动校验统一拦); transport 由节点表单单写。
            if ("transport".equals(key)) continue;
            String name = dot < 0 ? key : key.substring(dot + 1);
            sb.append(name).append(" = ")
                    .append(advTomlValue(prm[2], v)).append('\n');
        }
        return sb.toString();
    }

    // 表单没有的段 (names/apps/gateway/socks) 整段生成。
    private static String advExtraSections(JSONObject node) throws Exception {
        StringBuilder sb = new StringBuilder();
        for (String sec : new String[]{"names", "apps", "gateway", "socks"}) {
            String lines = advLines(node, sec);
            if (!lines.isEmpty())
                sb.append('\n').append('[').append(sec).append("]\n").append(lines);
        }
        return sb.toString();
    }

    // 表单 -> TOML 片段文本 (TOML 编辑模式预填, 与表单等价)。
    private static String advFormToToml(JSONObject adv) throws Exception {
        JSONObject fake = new JSONObject();
        fake.put("adv", adv);
        StringBuilder sb = new StringBuilder(
                "# 高级 TOML 粘贴: 只写要改的几行, 或整份粘贴官方 yamabiko.toml 都行。\n"
                        + "# 身份键(password/exits/control/tun-addr 等)自动去掉以节点表单为准, 其余全生效。\n"
                        + "# 粘贴优先覆盖常用参数/开关/App 默认, 重复不报错, 同键最后一遍为准。\n"
                        + "# route.rules/route.split/names.*/apps.*/gateway.*/socks.* 安卓不生效(桌面参数)。\n");
        sb.append(advLines(fake, ""));
        for (String sec : new String[]{"fec", "obfs", "cc", "streams", "route",
                "names", "apps", "gateway", "socks"}) {
            String lines = advLines(fake, sec);
            if (!lines.isEmpty())
                sb.append('\n').append('[').append(sec).append("]\n").append(lines);
        }
        return sb.toString();
    }

    // TOML 粘贴校验: 身份键/App 段已由 normalizeAdvToml 自动去掉,
    // 与常用/开关重复不报错 (粘贴优先), 同键多遍最后一遍为准。
    // 这里只拦格式坏行与明显坏值 (开关键非 true/false、transport
    // 非官方值), 保存/导入时就报, 不等核心启动才失败。
    // adv 参数保留兼容旧调用, 不再参与冲突判断。
    // 高级 TOML 归一剥离项明说清单 (normalizeAdvToml 会剥):
    // NAT64/DNS64 键、hop 端口段、look-name=auto、
    // route.ipv6 空值。只打键名不打值 (脱敏)。
    private static java.util.List<String> advTomlNormalizeNotes(
            String toml) {
        java.util.List<String> notes = new ArrayList<>();
        if (toml == null) return notes;
        String sec = "";
        for (String raw : toml.split("\n")) {
            String line = raw.trim();
            String sn = tomlSectionName(line);
            if (sn != null) { sec = sn; continue; }
            int eq = line.indexOf('=');
            if (eq <= 0) continue;
            String k = line.substring(0, eq).trim();
            String full = sec.isEmpty() ? k : sec + "." + k;
            String v = ViaGuard.decodeValue(line.substring(eq + 1));
            String vv = v == null ? "" : v.trim();
            if (ImportPolicy.isNat64Key(full))
                notes.add("NAT64/DNS64 前缀键 " + full
                        + " App 不认已忽略");
            else if ("hop".equals(full)
                    && ImportPolicy.isHopPortRange(vv))
                notes.add("hop 端口段已忽略 (只认时长)");
            else if ("look-name".equals(full)
                    && "auto".equalsIgnoreCase(vv))
                notes.add("look-name=auto 已按自动选站");
            else if ("route.ipv6".equals(full) && vv.isEmpty())
                notes.add("route.ipv6 空值视为未写, 按 adv/App档位生效");
        }
        return notes;
    }

    private static String validateAdvToml(String toml) throws Exception {
        return validateAdvToml(toml, null);
    }

    // 核心 knownKeys 镜像 (yamabiko main.go): 未知键保存时就拦,
    // 不等核心启动才拒。socks-keys.<设备>/lanes.<车道> 前缀放行
    // (整段会被剥离, 见下提示)。
    private static final java.util.Set<String> ADV_KNOWN_KEYS =
            new HashSet<>(java.util.Arrays.asList(
            "password", "server", "tun-addr", "tun", "tun-mtu", "mtu", "via-password",
            "window", "policy", "calibrate", "pmtu", "keepalive",
            "report", "hop", "autotune", "verbose", "metrics",
            "max-rate", "conn-window", "exits", "active", "control", "control-token",
            "nodes", "fec.enabled", "fec.gen", "fec.min", "fec.target",
            "fec.harq", "cc.enabled", "obfs.enabled",
            "obfs.prefix", "look", "look-name", "route.china-direct",
            "route.domestic", "route.direct", "route.rules",
            "route.refresh", "route.ipv6", "route.split", "dns",
            "apps.enabled", "apps.smart-dns", "apps.direct",
            "apps.smart", "apps.proxy", "transport", "let-in",
            "socks-listen", "reorder", "reorder-hold",
            "reorder-depth", "paths", "renew-flows", "server-ports",
            "subscription.url", "subscription.updated",
            "subscription.nodes", "names.enabled", "names.auto",
            "names.domestic", "names.probe", "names.subnet",
            "names.remember", "names.serve-stale", "streams.tcp",
            "streams.udp", "streams.http3", "socks.allow", "socks.no-key",
            "gateway.enabled", "gateway.lan", "android.mode",
            "android.rules", "android.smart-domains",
            "android.direct-domains"));

    // 返回给用户看的提醒 (被剥离/不生效/迁移), 空串=无提醒;
    // 坏值抛错拒绝保存。提醒同时进日志。
    private static String validateAdvToml(String toml, JSONObject adv)
            throws Exception {
        java.util.Set<String> warn = new java.util.TreeSet<>();
        // 被剥离段落/身份键给提示 (不报错, 整份官方配置可粘):
        // 扫原文, normalize 后已看不见。
        {
            java.util.Set<String> stripped = new java.util.TreeSet<>();
            String sec0 = "";
            for (String raw : toml.split("\n")) {
                String line = raw.trim();
                String sn = tomlSectionName(line);
                if (sn != null) {
                    sec0 = sn;
                    if (isAdvAppSection(sn)
                            || sn.startsWith("socks-keys.")
                            || sn.startsWith("lanes."))
                        stripped.add("[" + sn + "] 段");
                    continue;
                }
                int eq0 = line.indexOf('=');
                if (eq0 > 0 && isAdvIdentityKey(sec0,
                        line.substring(0, eq0).trim()))
                    stripped.add(line.substring(0, eq0).trim() + " 键");
            }
            if (!stripped.isEmpty()) {
                LogBus.add("高级 TOML 已自动去掉 (以节点/App 为准): "
                        + String.join(", ", stripped));
                warn.add("已去掉 " + String.join(", ", stripped)
                        + " (以节点/App 为准)");
            }
            // 旧 transport tcp/auto 静默迁移 udp 不再静默:
            // 原文扫到就提醒 (normalize 已改写, 这里看原文)。
            String sec1 = "";
            for (String raw : toml.split("\n")) {
                String line = raw.trim();
                String sn = tomlSectionName(line);
                if (sn != null) { sec1 = sn; continue; }
                int eq1 = line.indexOf('=');
                if (eq1 <= 0 || !sec1.isEmpty()) continue;
                String k1 = line.substring(0, eq1).trim();
                String dv1 = ViaGuard.decodeValue(
                        line.substring(eq1 + 1));
                if ("transport".equals(k1) && dv1 != null
                        && ("tcp".equalsIgnoreCase(dv1.trim())
                                || "auto".equalsIgnoreCase(
                                        dv1.trim())))
                    warn.add("transport=" + dv1.trim()
                            + " 是旧值, 已迁移为 udp");
                if ("tun-mtu".equals(k1))
                    warn.add("tun-mtu 由 App 按 TUN 接口统一写, "
                            + "高级 TOML 里填的不生效");
                if (isDeadAdvKey(k1))
                    warn.add(k1 + " 是已删死参数, 不生效");
            }
        }
        String section = "";
        // 核心口径 (domesticOf): china-direct 只要出现 (含
        // false) 且 domestic 非空才拒; domestic="" 出现不拒。
        // 原 adv 两边都按非空判 + TOML 两边都按出现判, 会把
        // china-direct + domestic="" 误拒 (3855)。
        // 粘贴同键覆盖 adv (advLines 跳过被粘贴写的键): adv
        // 值被粘贴 domestic="" 覆盖时不算数, 否则误拒。
        JSONObject tomlNode = new JSONObject();
        tomlNode.put("advToml", toml);
        tomlNode.put("advMode", "both");
        boolean seenChinaDirect = adv != null
                && adv.has("route.china-direct")
                && !adv.optString("route.china-direct", "")
                        .trim().isEmpty()
                && !advTomlHasKey(tomlNode, "route.china-direct");
        boolean seenDomestic = adv != null
                && !adv.optString("route.domestic", "")
                        .trim().isEmpty()
                && !advTomlHasKey(tomlNode, "route.domestic");
        for (String raw : normalizeAdvToml(toml, false).split("\n")) {
            String line = raw.trim();
            if (line.isEmpty() || line.startsWith("#")) continue;
            String secName = tomlSectionName(line);
            if (secName != null) {
                if (secName.contains(".")
                        && !secName.startsWith("socks-keys.")
                        && !secName.startsWith("lanes."))
                    throw new Exception("高级 TOML 不支持嵌套段 ["
                            + secName + "], 请写单层段");
                section = secName;
                continue;
            }
            int eq = line.indexOf('=');
            if (eq < 0)
                throw new Exception("高级 TOML 行格式不对: " + line);
            String key = line.substring(0, eq).trim();
            if (key.contains("."))
                throw new Exception("高级 TOML 不支持点号键 " + key
                        + ", 请写成段: [" + key.substring(0,
                                key.indexOf('.')) + "] 下写 "
                        + key.substring(key.indexOf('.') + 1));
            String full = section.isEmpty() ? key : section + "." + key;
            String v = line.substring(eq + 1).trim();
            int hash = v.indexOf(" #");
            if (hash >= 0) v = v.substring(0, hash).trim();
            if (!ADV_KNOWN_KEYS.contains(full)
                    && !full.startsWith("socks-keys.")
                    && !full.startsWith("lanes."))
                throw new Exception("hello".equals(full)
                        ? "高级 TOML 没有 hello 键 (核心只认链接 "
                                + "hello=browser): 请开节点表单"
                                + "「浏览器握手 hello」开关"
                        : full.startsWith("mesh.")
                        ? "高级 TOML " + full + " 是组网 (mesh) 参数: "
                                + "核心认识, 但 App 未启用组网, "
                                + "已拒绝保存 (填了也不会生效)"
                        : "高级 TOML 未知键: " + full
                                + " (核心不认, 已拒绝保存)");
            if (v.startsWith("'"))
                throw new Exception("高级 TOML " + full
                        + " 不支持单引号字符串, 请用双引号");
            if (v.startsWith("\"")
                    && (v.length() < 2 || !v.endsWith("\"")
                            || v.endsWith("\\\"")))
                throw new Exception("高级 TOML " + full
                        + " 字符串双引号未闭合: " + v);
            if (v.startsWith("{"))
                throw new Exception("高级 TOML " + full
                        + " 不支持内联表 {..}, 请展开成段写法");
            if (v.startsWith("[") && tomlBracketDelta(v) > 0)
                throw new Exception("高级 TOML " + full
                        + " 不支持多行数组, 请写在一行内");
            if (full.matches("(fec|cc|obfs)\\.enabled"
                    + "|streams\\.(tcp|udp|http3)")
                    && !v.equals("true") && !v.equals("false"))
                throw new Exception("高级 TOML " + full
                        + " 须填 true/false: " + v);
            if (full.equals("transport")) {
                // 大小写/转义/裸值核心都认, 归一后判 (normalize
                // 已改写 canonical, 这里兜未归一的原文)。
                String dv = ViaGuard.decodeValue(v);
                if (dv == null || !ViaGuard.isKnownTransport(dv))
                    throw new Exception("高级 TOML transport 不合法: "
                            + v + " (只支持 udp/faketcp/faketcp-auto, "
                            + "旧 tcp/auto 自动迁移 udp)");
            }
            if (full.equals("route.china-direct")) seenChinaDirect = true;
            if (full.equals("route.domestic")) {
                String dv0 = ViaGuard.decodeValue(v);
                if (dv0 != null && !dv0.trim().isEmpty())
                    seenDomestic = true;
            }
            if (seenChinaDirect && seenDomestic)
                throw new Exception("高级 TOML route.china-direct 与 "
                        + "route.domestic 不能同时填 (核心只认一个: "
                        + "china-direct 是 domestic 的旧写法), "
                        + "请只留一个");
            if (isDesktopAdvKey(full))
                warn.add(full + " 是桌面参数, 安卓不生效");
            if (full.equals("cc.compete"))
                warn.add("cc.compete 是已删死参数, 不生效");
            validateAdvValue(full, v);
            if (full.equals("mtu") || full.equals("tun-mtu")) {
                String dv = ViaGuard.decodeValue(v);
                try {
                    if (dv == null
                            || Integer.parseInt(dv.trim()) <= 0)
                        throw new NumberFormatException();
                } catch (Exception e) {
                    throw new Exception("高级 TOML " + full
                            + " 须正整数: " + v);
                }
            }
        }
        return String.join("; ", warn);
    }

    // 高级 TOML 单键坏值校验 (3848): 与核心 configvalidate
    // 同口径的能判的都判, 保存时就拒, 不等启动才失败。
    // 桌面参数也判 (粘贴整份官方配置时坏值照样指出)。
    // 核心 internal/countries 国家表 (3855 同步, 239 码):
    // route.domestic 只认表内码或 none, 与核心 domesticOf 一致。
    private static final java.util.Set<String> DOMESTIC_COUNTRIES =
            new HashSet<>(java.util.Arrays.asList(
                    "ad ae af ag ai al am ao aq ar as at au aw ax az ba bb bd be bf bg bh bi bj bl bm bn bo bq br bs bt bw by bz ca cd cf cg ch ci ck cl cm cn co cr cu cv cw cy cz de dj dk dm do dz ec ee eg er es et eu fi fj fk fm fo fr ga gb gd ge gf gg gh gi gl gm gn gp gq gr gt gu gw gy hk hn hr ht hu id ie il im in io iq ir is it je jm jo jp ke kg kh ki km kn kp kr kw ky kz la lb lc li lk lr ls lt lu lv ly ma mc md me mf mg mh mk ml mm mn mo mp mq mr ms mt mu mv mw mx my mz na nc ne nf ng ni nl no np nr nu nz om pa pe pf pg ph pk pl pm pr ps pt pw py qa re ro rs ru rw sa sb sc sd se sg si sk sl sm sn so sr ss st sv sx sy sz tc td tg th tj tk tl tm tn to tr tt tv tw tz ua ug us uy uz va vc ve vg vi vn vu wf ws ye yt za zm zw".split(" ")));

    private static void validateAdvValue(String full, String v)
            throws Exception {
        String dv = ViaGuard.decodeValue(v);
        String val = dv == null ? v : dv.trim();
        switch (full) {
            case "calibrate": case "pmtu": case "verbose":
            case "reorder": case "route.china-direct": case "let-in":
            case "apps.enabled": case "names.enabled":
            case "names.auto": case "names.remember":
            case "gateway.enabled": case "fec.harq":
            case "renew-flows":
                if (!val.equals("true") && !val.equals("false"))
                    throw new Exception("高级 TOML " + full
                            + " 须填 true/false: " + v);
                return;
            case "paths": case "fec.gen": case "fec.min":
            case "reorder-depth": {
                long n;
                try { n = Long.parseLong(val); }
                catch (Exception e) {
                    throw new Exception("高级 TOML " + full
                            + " 须整数: " + v);
                }
                if ("paths".equals(full) && (n < 1 || n > 8))
                    throw new Exception("高级 TOML paths 须 1-8"
                            + " (App 上限), 当前 " + n);
                if (!"paths".equals(full) && n < 0)
                    throw new Exception("高级 TOML " + full
                            + " 不能为负: " + n);
                if ("fec.gen".equals(full) && n == 0)
                    throw new Exception("高级 TOML fec.gen"
                            + " 须大于 0");
                return;
            }
            case "fec.target":
                if (!validFecTarget(val))
                    throw new Exception("高级 TOML fec.target 须 "
                            + "0 到 0.1 之间 (不含 0), 当前 " + v);
                return;
            case "window":
                if (!val.matches("auto|\\d+[KMGkmg]?"))
                    throw new Exception("高级 TOML window 不合法: "
                            + v + " (auto 或如 32M)");
                return;
            case "policy":
                if (!val.equals("auto") && !val.equals("padup")
                        && !val.equals("split"))
                    throw new Exception("高级 TOML policy 只支持 "
                            + "auto/padup/split, 当前 " + val);
                return;
            case "look":
                if (!val.isEmpty() && !val.equals("quic")
                        && !val.equals("tls") && !val.equals("none"))
                    throw new Exception("高级 TOML look 只支持 "
                            + "quic/tls/none, 当前 " + val);
                return;
            case "route.ipv6":
                if (!val.isEmpty() && !val.equals("block")
                        && !val.equals("direct")
                        && !val.equals("tunnel"))
                    throw new Exception("高级 TOML route.ipv6 "
                            + "只支持 block/direct/tunnel, 当前 "
                            + val);
                return;
            case "route.domestic":
                // 核心按国家表判 (countries.Has): 表外两字母
                // (如 zz) 保存就拒, 不等核心启动才失败 (3855)。
                // 表与核心 internal/countries 同步 (239 码)。
                if (!val.isEmpty()
                        && !val.equalsIgnoreCase("none")
                        && !DOMESTIC_COUNTRIES.contains(
                                val.toLowerCase(Locale.ROOT)))
                    throw new Exception("高级 TOML route.domestic "
                            + "须国家码如 cn/jp 或 none (核心国家表"
                            + "无此码), 当前 " + val);
                return;
            case "route.split":
                if (!val.isEmpty() && !val.equals("system")
                        && !val.equals("client"))
                    throw new Exception("高级 TOML route.split "
                            + "只支持 system/client, 当前 " + val);
                return;
            case "obfs.prefix":
                if (!val.isEmpty() && !val.equalsIgnoreCase("tls")
                        && !val.equalsIgnoreCase("none"))
                    throw new Exception("高级 TOML obfs.prefix "
                            + "只支持 tls/none, 当前 " + val);
                return;
            case "keepalive": case "report": case "hop":
            case "autotune": case "reorder-hold":
            case "route.refresh": case "names.serve-stale":
                if (!val.isEmpty() && !val.matches(
                        "\\d+(\\.\\d+)?(ms|s|m|h)"))
                    throw new Exception("高级 TOML " + full
                            + " 须时长如 15s/10m/40ms, 当前 " + val);
                return;
            case "max-rate": case "conn-window":
                if (!val.isEmpty()
                        && !val.matches("\\d+(\\.\\d+)?[KMGkmg]?"))
                    throw new Exception("高级 TOML " + full
                            + " 须如 30M/32M, 当前 " + val);
                return;
            case "metrics":
                if (!val.isEmpty() && !val.matches(
                        ".+:\\d{1,5}"))
                    throw new Exception("高级 TOML metrics 须 "
                            + "host:port, 当前 " + val);
                return;
            case "route.direct": case "gateway.lan": {
                // 列表值: 逐项须 IPv4 CIDR (同核心校验)。
                String body = v.trim();
                if (body.startsWith("[") && body.endsWith("]"))
                    body = body.substring(1, body.length() - 1);
                for (String it : body.split(",")) {
                    String c = it.trim().replace("\"", "");
                    if (c.isEmpty()) continue;
                    if (!c.matches(
                            "\\d{1,3}(\\.\\d{1,3}){3}/\\d{1,2}"))
                        throw new Exception("高级 TOML " + full
                                + " 含非法 CIDR: " + c);
                }
                return;
            }
            default:
                return;
        }
    }

    // TOML 粘贴拆两半: 首个段头前的顶层键插到配置顶层区, 段部分
    // 附在 [android] 前; 否则顶层键会被前面的段吞掉。拆前先归一化
    // (去身份键/同键留最后一遍/look 开时 obfs.enabled 改 false),
    // 旧存量整份配置不重新保存生成时也生效。顶层多行列表的续行
    // 以 [ 开头也不误判段头 (按括号深度跳过)。
    private static String[] advTomlSplit(JSONObject node) {
        String raw = node == null ? "" : node.optString("advToml", "");
        String look = advTomlTopValue(raw, "look");
        if (look.isEmpty() && !advLegacyTomlOnly(node))
            look = advVal(node, "look");
        String toml = normalizeAdvToml(raw,
                !look.isEmpty() && !"none".equals(look));
        StringBuilder top = new StringBuilder(), sec = new StringBuilder();
        boolean inSec = false;
        int depth = 0;
        String curSec = "";
        int dropDepth = -1; // >=0: 正在丢弃桌面参数的多行值
        for (String line : toml.split("\n", -1)) {
            String t = line.trim();
            if (dropDepth >= 0) {
                dropDepth += tomlBracketDelta(t);
                if (dropDepth <= 0) dropDepth = -1;
                continue;
            }
            if (depth <= 0 && tomlSectionName(t) != null) {
                curSec = tomlSectionName(t);
                inSec = true;
            }
            if (depth <= 0 && t.contains("=")
                    && !t.startsWith("#")) {
                String kk = t.substring(0, t.indexOf('=')).trim();
                String fullK = curSec.isEmpty() ? kk
                        : curSec + "." + kk;
                if (isDesktopAdvKey(fullK)) {
                    int d = tomlBracketDelta(
                            t.substring(t.indexOf('=') + 1));
                    if (d > 0) dropDepth = d;
                    continue;
                }
            }
            if (!t.startsWith("#") && (depth > 0 || t.contains("=")))
                depth = Math.max(0, depth + tomlBracketDelta(
                        t.contains("=")
                                ? t.substring(t.indexOf('=') + 1) : t));
            (inSec ? sec : top).append(line).append('\n');
        }
        return new String[]{top.toString(), sec.toString()};
    }

    private static String advTomlTop(JSONObject node) {
        return advTomlMode(node) ? advTomlSplit(node)[0] : "";
    }

    private static String advTomlSections(JSONObject node) {
        if (!advTomlMode(node)) return "";
        String sec = advTomlSplit(node)[1];
        if (nodePureV6(node)) {
            // 纯 IPv6 标记强制 tunnel: 粘贴 [route] ipv6 行
            // 剥掉, 只留 pref 行 tunnel, 不重复键打架。
            StringBuilder sb = new StringBuilder();
            String curSec = "";
            for (String line : sec.split("\n", -1)) {
                String t = line.trim();
                String sn = tomlSectionName(t);
                if (sn != null) curSec = sn;
                int eq = t.indexOf('=');
                if ("route".equals(curSec) && eq > 0
                        && "ipv6".equals(t.substring(0, eq).trim()))
                    continue;
                sb.append(line).append('\n');
            }
            sec = sb.toString();
        }
        return sec.trim().isEmpty() ? "" : "\n" + sec;
    }

    // 传输归一: tcp/auto 是 312 已删 TCP 通道迁移 udp;
    // udp/faketcp/faketcp-auto 原样 (fake-TCP 需 root)。
    // 其余原样 (含空/非法, 由校验拦)。
    private static String androidTransport(String t) {
        if (t == null) return "";
        String low = t.trim().toLowerCase(Locale.ROOT);
        if ("tcp".equals(low) || "auto".equals(low)) return "udp";
        return low;
    }

    // also= 多地址 (312 官版): 同一服务器其它 IP/IP:端口,
    // 逗号分隔, 路径也试。核心只认 nodes= URI 里的 also,
    // exits 写法无此字段, 填了 also 配置改写 nodes=。
    private static String nodeAlso(JSONObject n) {
        if (n == null || !"tsubasa".equals(nodeType(n))) return "";
        String v = n.optString("also", "").trim();
        if (!v.isEmpty()) return v;
        return nodeParams(n).optString("also", "").trim();
    }

    private static void validateAlso(String also, String transport,
            boolean via) throws Exception {
        ViaGuard.validateAlso(also, transport, via);
    }

    // 浏览器握手 hello=browser (313): 节点布尔字段, 存量
    // 无字段=关, params 残留同 also 口径兜底认。
    private static boolean nodeHello(JSONObject n) {
        if (n == null || !"tsubasa".equals(nodeType(n)))
            return false;
        if (n.has("hello")) return n.optBoolean("hello", false);
        return "browser".equals(nodeParams(n)
                .optString("hello", "").trim()
                .toLowerCase(Locale.ROOT));
    }

    // nodes= 形态的节点链接 (also/生效 hello 时用): 与
    // 官方 subscribe.go URI 同口径, 核心 ParseURI 解析。
    private static String nodesUri(JSONObject node, String server,
            String password) {
        StringBuilder q = new StringBuilder();
        String look = nodeLook(node).trim().toLowerCase(Locale.ROOT);
        if (!look.isEmpty() && !"none".equals(look)) {
            q.append("look=").append(urlEncode(look));
            String ln = nodeLookName(node).trim();
            if (!ln.isEmpty())
                q.append("&sni=").append(urlEncode(ln));
        } else if (nodeObfs(node)) {
            String prefix = advTomlMode(node) ? advTomlTopValue(
                    node.optString("advToml", ""), "obfs.prefix") : "";
            if (prefix.isEmpty() && !advLegacyTomlOnly(node))
                prefix = advVal(node, "obfs.prefix");
            if (prefix.isEmpty()) prefix = "tls";
            q.append("obfs=").append(urlEncode(
                    prefix.toLowerCase(Locale.ROOT)));
        }
        if (ViaGuard.helloEffective(nodeHello(node), look)) {
            if (q.length() > 0) q.append('&');
            q.append("hello=browser");
        }
        if (!"udp".equals(effectiveTransport(node))) {
            if (q.length() > 0) q.append('&');
            q.append("transport=").append(urlEncode(effectiveTransport(node)));
        }
        if (!effectiveVia(node).isEmpty()) {
            if (q.length() > 0) q.append('&');
            q.append("via=").append(urlEncode(effectiveVia(node)));
        }
        if (!nodeAlso(node).isEmpty()) {
            if (q.length() > 0) q.append('&');
            q.append("also=").append(urlEncode(nodeAlso(node)));
        }
        return "tsubasa://"
                + (password.isEmpty() ? ""
                        : urlEncode(password) + "@")
                + server + "?" + q;
    }

    private static String nodeTransport(JSONObject n) {
        if (n == null) return "udp";
        String t = androidTransport(n.optString("transport", "udp"));
        return t.isEmpty() ? "udp" : t;
    }
    private static int nodeTransportIndex(JSONObject n) {
        String t = nodeTransport(n);
        for (int i = 0; i < TRANSPORT_VALUES.length; i++)
            if (TRANSPORT_VALUES[i].equals(t)) return i;
        return 0;
    }

    private static String effectiveTransport(JSONObject n) {
        // 粘贴写了非法 transport 原样返回让校验报真值;
        // 已知旧值迁移 udp。
        if (advTomlMode(n)) {
            String raw = advTomlTopValue(
                    n.optString("advToml", ""), "transport");
            if (!raw.isEmpty()) return androidTransport(raw);
        }
        return nodeTransport(n);
    }

    // 生效链密码 (保真不 trim, 首尾空格是密码本身): 优先
    // params.via, 其次残留 params.via-password, 再其次高级
    // TOML 里的 via-password (整份官方配置粘贴时生效, 不再
    // 静默不开)。非 tsubasa 节点恒空 (残留 via 不生效不导出)。
    private static String effectiveVia(JSONObject n) {
        if (n == null || !"tsubasa".equals(nodeType(n))) return "";
        String v = nodeParams(n).optString("via", "");
        if (!v.isEmpty()) return v;
        v = nodeParams(n).optString("via-password", "");
        if (!v.isEmpty()) return v;
        if (advTomlMode(n)) {
            String tv = advTomlTopValueRaw(
                    n.optString("advToml", ""), "via-password");
            if (tv != null && !tv.isEmpty()) return tv;
        }
        return "";
    }

    // 多处链密码不一致 (params.via 与 TOML via-password 都
    // 非空且不同): 明说拦截, 不静默用一个丢一个。
    private static boolean viaConflict(JSONObject n) {
        if (n == null || !"tsubasa".equals(nodeType(n))) return false;
        java.util.Set<String> seen = new HashSet<>();
        String a = nodeParams(n).optString("via", "");
        if (!a.isEmpty()) seen.add(a);
        String b = nodeParams(n).optString("via-password", "");
        if (!b.isEmpty()) seen.add(b);
        if (advTomlMode(n)) {
            String tv = advTomlTopValueRaw(
                    n.optString("advToml", ""), "via-password");
            if (tv != null && !tv.isEmpty()) seen.add(tv);
        }
        return seen.size() > 1;
    }

    private static boolean viaOn(JSONObject n) {
        return !effectiveVia(n).isEmpty();
    }

    // via 时 TUN MTU: 跟自定义 mtu 走 (粘贴优先, 其次 adv
    // 表单, 缺省官方 1452 -> 1343), 同官方 CarriedSizes。
    private static int viaTunMtu(JSONObject n) {
        String mtu = advTomlMode(n) ? advTomlTopValue(
                n.optString("advToml", ""), "mtu") : "";
        if (mtu.isEmpty() && !advLegacyTomlOnly(n))
            mtu = advVal(n, "mtu");
        return ViaGuard.viaTunMtu(mtu.isEmpty() ? null : mtu);
    }

    // look×transport 联动校验 (官版规则, 纯逻辑在 ViaGuard
    // 可单测): quic 配 udp/faketcp-auto, tls 只配 faketcp。
    static void validateLookTransport(String look, String transport)
            throws Exception {
        ViaGuard.validateLookTransport(look, transport);
    }

    // via/look 统一校验: 保存/导入/启动前/导出共用一处
    // (备份恢复走 sanitize 修正)。查 also、look 联动、
    // look-name 可空自动选站、链密码一致。
    private static void validateViaTransport(JSONObject n)
            throws Exception {
        if (n != null && "tsubasa".equals(nodeType(n))) {
            String look = nodeLook(n);
            validateLookTransport(look, effectiveTransport(n));
            String l = look.trim().toLowerCase(Locale.ROOT);
            // 313.33: look-name 可空自动选站, 不再必填。
            // look-name 黑名单只提醒不拦截 (li 定): 保存时
            // toast、启动时日志提醒, 此统一校验不拦。
        }
        validateAlso(nodeAlso(n), effectiveTransport(n), viaOn(n));
        if (!viaOn(n)) return;
        if (!"udp".equals(effectiveTransport(n)))
            throw new Exception("官方加密链中转 (via) 只能配 UDP 传输, 当前 "
                    + effectiveTransport(n) + "; 请改传输为 UDP");
        if (viaConflict(n))
            throw new Exception("中转链密码不一致: 节点表单 via "
                    + "与高级 TOML via-password 不是同一个, "
                    + "请只留一个 (整条链同一个链密码)");
    }

    // 去掉顶层某键的行 (tcp 时去掉 paths 行, 改写 paths=1)。
    private static String stripTopKeyLine(String toml, String key) {
        if (toml == null || toml.isEmpty()) return toml == null ? "" : toml;
        StringBuilder sb = new StringBuilder();
        for (String line : toml.split("\n", -1)) {
            String t = line.trim();
            int eq = t.indexOf('=');
            if (eq > 0 && t.substring(0, eq).trim().equals(key)) continue;
            sb.append(line).append('\n');
        }
        return sb.toString();
    }

    private static String param(JSONObject p, String... keys) {
        for (String k : keys) {
            String v = p.optString(k, "");
            if (v != null && !v.isEmpty()) return v;
        }
        return "";
    }

    private static int indexOf(String[] arr, String v) {
        for (int i = 0; i < arr.length; i++) {
            if (arr[i].equals(v)) return i;
        }
        return -1;
    }

    private static boolean isKnownParamKey(String k) {
        if (indexOf(KNOWN_PARAM_KEYS, k) >= 0) return true;
        for (String[] a : PARAM_ALIASES) {
            if (a[0].equals(k)) return true;
        }
        return false;
    }

    // 传输归一: 与 streamSettingsJson 同口径 (raw->tcp, h2/quic->xhttp)。
    private static String normalizedNetwork(JSONObject p) {
        String net = param(p, "type", "network").toLowerCase();
        if (net.isEmpty() || "raw".equals(net)) return "tcp";
        if ("h2".equals(net) || "http".equals(net) || "quic".equals(net)
                || "splithttp".equals(net)) return "xhttp";
        return indexOf(NET_TYPES, net) >= 0 ? net : "tcp";
    }

    private static String normalizedSecurity(JSONObject p, String type) {
        String sec = param(p, "security").toLowerCase();
        if ("xtls".equals(sec)) sec = "tls";
        if (sec.isEmpty() && !param(p, "pbk", "publicKey").isEmpty()) {
            sec = "reality";
        }
        if (sec.isEmpty() && "trojan".equals(type)) sec = "tls";
        if (sec.isEmpty()) sec = "none";
        return indexOf(SEC_TYPES, sec) >= 0 ? sec : "none";
    }

    // 导入 params 回填结构化字段 (规范键 -> 值), 别名归一到规范键。
    private static JSONObject structuredFields(JSONObject p, String type)
            throws Exception {
        JSONObject f = new JSONObject();
        String rawNet = param(p, "type", "network").toLowerCase();
        f.put("type", normalizedNetwork(p));
        f.put("security", normalizedSecurity(p, type));
        f.put("sni", param(p, "sni", "serverName", "peer"));
        f.put("path", param(p, "path"));
        f.put("host", param(p, "host"));
        f.put("flow", param(p, "flow"));
        f.put("pbk", param(p, "pbk", "publicKey"));
        f.put("sid", param(p, "sid", "shortId"));
        f.put("fp", param(p, "fp", "fingerprint"));
        f.put("alpn", param(p, "alpn"));
        f.put("method", param(p, "method"));
        String mode = param(p, "mode");
        if (mode.isEmpty() && ("h2".equals(rawNet) || "http".equals(rawNet)
                || "quic".equals(rawNet))) {
            mode = "stream-one"; // 与 streamSettingsJson 的旧传输迁移一致
        }
        f.put("mode", mode);
        f.put("extra", param(p, "extra"));
        f.put("serviceName", param(p, "serviceName"));
        f.put("authority", param(p, "authority"));
        f.put("headerType", param(p, "headerType"));
        f.put("seed", param(p, "seed"));
        f.put("spx", param(p, "spx", "spiderX"));
        f.put("encryption", param(p, "encryption"));
        f.put("packetEncoding", param(p, "packetEncoding"));
        f.put("aid", param(p, "aid", "alterId"));
        f.put("scy", param(p, "scy", "cipher"));
        f.put("ech", param(p, "ech", "echConfigList"));
        f.put("pcs", param(p, "pcs", "pinnedPeerCertSha256"));
        f.put("vcn", param(p, "vcn", "verifyPeerCertByName"));
        return f;
    }

    // 高级参数: 表单不接管的剩余键, 原样保留可编辑。
    private static JSONObject remainingParams(JSONObject p) throws Exception {
        JSONObject r = new JSONObject();
        Iterator<String> keys = p.keys();
        while (keys.hasNext()) {
            String k = keys.next();
            if (!isKnownParamKey(k)) r.put(k, p.optString(k, ""));
        }
        return r;
    }

    // 保存组装: 高级参数打底, 隐藏的已知键保留原值 (切类型不丢),
    // 可见字段覆盖 (空值删键), 别名统一删掉只留规范键。
    private static JSONObject assembleParams(JSONObject original,
                                             JSONObject advanced,
                                             JSONObject visibleFields)
            throws Exception {
        JSONObject out = new JSONObject();
        Iterator<String> ak = advanced.keys();
        while (ak.hasNext()) {
            String k = ak.next();
            out.put(k, advanced.optString(k, ""));
        }
        Iterator<String> ok = original.keys();
        while (ok.hasNext()) {
            String k = ok.next();
            String canon = k;
            for (String[] a : PARAM_ALIASES) {
                if (a[0].equals(k)) canon = a[1];
            }
            if (isKnownParamKey(k) && !visibleFields.has(canon)) {
                out.put(k, original.optString(k, ""));
            }
        }
        Iterator<String> fk = visibleFields.keys();
        while (fk.hasNext()) {
            String k = fk.next();
            for (String[] a : PARAM_ALIASES) {
                if (a[1].equals(k)) out.remove(a[0]);
            }
            String v = visibleFields.optString(k, "").trim();
            if (v.isEmpty()) out.remove(k);
            else out.put(k, v);
        }
        return out;
    }

    // 节点摘要: VLESS · xhttp+reality · host:port; SS 显示加密方式。
    // 节点摘要里的高级参数实际值 (链接导入后一眼能核对是否生效)。
    // 隧道地址: 节点 tunAddr 空=10.9.0.2 (默认不变); 互通时各
    // 设备填不同 (10.9.0.3...), 只认 10.9.0.2-254 (.1 是服务端)。
    // IPv6 随之对应 fd09::<末段十六进制> (.3->fd09::3)。
    private static int parseTunAddr(String addr) throws Exception {
        String a = addr == null ? "" : addr.trim();
        if (a.isEmpty()) return 2;
        String[] parts = a.split("\\.");
        if (parts.length != 4 || !"10".equals(parts[0])
                || !"9".equals(parts[1]) || !"0".equals(parts[2]))
            throw new Exception("隧道地址须 10.9.0.2-254, 当前 " + a);
        int last;
        try { last = Integer.parseInt(parts[3]); }
        catch (Exception e) {
            throw new Exception("隧道地址须 10.9.0.2-254, 当前 " + a);
        }
        if (last < 2 || last > 254)
            throw new Exception("隧道地址须 10.9.0.2-254 (.1 是服务端), 当前 " + a);
        return last;
    }

    private static String nodeTunAddr(JSONObject n) {
        String a = n == null ? "" : n.optString("tunAddr", "").trim();
        return a.isEmpty() ? "10.9.0.2" : a;
    }

    private static String nodeTunAddr6(JSONObject n) {
        int last = 2;
        try { last = parseTunAddr(nodeTunAddr(n)); }
        catch (Exception ignored) {}
        return "fd09::" + Integer.toHexString(last);
    }

    // 实际生效 route.ipv6 + 来源: 粘贴/adv 优先, 没写按
    // App 档位 (粘贴空值视为未写, legacy adv 不生效)。
    // tun-addr 是否带 IPv6、buildConfigToml pref 行、启动
    // 日志共用这一判定, 防互相打架 (tunnel 须双地址,
    // 双地址须 tunnel)。
    private String[] effectiveRouteIpv6WithSource(JSONObject node) {
        String paste = advTomlMode(node) ? advTomlSectionValue(
                node, "route.ipv6") : "";
        return ImportPolicy.effectiveRouteIpv6(paste,
                advVal(node, "route.ipv6"),
                advLegacyTomlOnly(node), ipv6ModePref(),
                nodePureV6(node));
    }

    // 纯 IPv6 服务端标记 (节点字段 pureV6, 链接参
    // x-pure-v6=1): 只对 tsubasa 节点, 标记后 effective
    // route.ipv6 强制 tunnel。v6 字面主机不自动判定
    // (双栈机也可用 v6 节点), 须导入带参或编辑手动开。
    private static boolean nodePureV6(JSONObject n) {
        return n != null && "tsubasa".equals(nodeType(n))
                && n.optBoolean("pureV6", false);
    }

    private String effectiveRouteIpv6(JSONObject node) {
        return effectiveRouteIpv6WithSource(node)[0];
    }

    // renew-flows / server-ports 生效值 (3890 诊断): 粘贴优先,
    // 其次 adv 存量, 都没写明说默认值。renew 默认关是安卓
    // 嫁接口径 (3877 起, 核心 main.go absent=off), server-ports
    // 未设=任意服务器端口。只打印不改行为, 免靠推断判选站组
    // 是否惰性。
    // 切连接网络开关字段 (节点 cutNet, 链接参 x-cut-net=1)。
    private static boolean nodeCutNet(JSONObject n) {
        return n != null && "tsubasa".equals(nodeType(n))
                && n.optBoolean("cutNet", false);
    }

    private static String renewPortsSummary(JSONObject n) {
        String pasteRenew = advTomlMode(n) ? advTomlTopValue(
                n.optString("advToml", ""), "renew-flows") : "";
        String pasteKnock = advTomlMode(n) ? advTomlTopValue(
                n.optString("advToml", ""), "knock") : "";
        boolean legacy = advLegacyTomlOnly(n);
        boolean effRenew = CutNetPolicy.effectiveRenew(
                n.has("cutNet"), n.optBoolean("cutNet", false),
                pasteRenew, advVal(n, "renew-flows"), legacy);
        boolean effKnock = CutNetPolicy.effectiveKnock(
                n.has("cutNet"), n.optBoolean("cutNet", false),
                pasteKnock, advVal(n, "knock"), legacy);
        String renew = String.valueOf(effRenew);
        String renewSrc = !pasteRenew.isEmpty() ? "粘贴"
                : n.has("cutNet") ? "切连接网络开关"
                : !advVal(n, "renew-flows").isEmpty() && !legacy
                        ? "高级参数" : "App默认关";
        String ports = advTomlMode(n) ? advTomlTopValue(
                n.optString("advToml", ""), "server-ports") : "";
        String portsSrc = "粘贴";
        if (ports.isEmpty() && !advLegacyTomlOnly(n)) {
            ports = advVal(n, "server-ports");
            portsSrc = "高级参数";
        }
        return "选站诊断: 切连接网络="
                + (nodeCutNet(n) ? "开" : "关")
                + " renew-flows=" + renew + "(" + renewSrc + ")"
                + " knock=" + effKnock
                + (effRenew ? "" : "(renew关惰性)")
                + " server-ports="
                + (ports.isEmpty() ? "未设(任意端口)"
                        : ports + "(" + portsSrc + ")");
    }

    private static String advSummaryBits(JSONObject n) {
        StringBuilder sb = new StringBuilder();
        for (String k : new String[]{"hop", "max-rate", "paths"}) {
            // 粘贴优先: 摘要显示实际生效值。
            String v = advTomlMode(n) ? advTomlTopValue(
                    n.optString("advToml", ""), k) : "";
            if (v.isEmpty() && !advLegacyTomlOnly(n)) v = advVal(n, k);
            // hop 端口段不生效 (导入已忽略), 摘要不装生效。
            if ("hop".equals(k) && ImportPolicy.isHopPortRange(v))
                continue;
            if (!v.isEmpty()) sb.append(" · ")
                    .append("hop".equals(k) ? "端口跳跃时间" : k)
                    .append("=").append(v);
        }
        // route.ipv6 节点覆盖一眼可见; 没写明说按 App 档位。
        {
            String paste6 = advTomlMode(n)
                    ? advTomlSectionValue(n, "route.ipv6") : "";
            String adv6 = advLegacyTomlOnly(n)
                    ? "" : advVal(n, "route.ipv6");
            if (nodePureV6(n))
                sb.append(" · route.ipv6=tunnel(纯IPv6标记强制)");
            else if (!paste6.trim().isEmpty())
                sb.append(" · route.ipv6=")
                        .append(paste6.trim().toLowerCase(Locale.ROOT))
                        .append("(粘贴)");
            else if (!adv6.trim().isEmpty())
                sb.append(" · route.ipv6=")
                        .append(adv6.trim().toLowerCase(Locale.ROOT))
                        .append("(高级参数)");
            else
                sb.append(" · route.ipv6=按App档位");
        }
        if (nodePureV6(n))
            sb.append(" · 纯IPv6标记(强制tunnel)");
        if (nodeCutNet(n))
            sb.append(" · 切连接网络开(更费电)");
        else if ("IPv6".equals(ImportPolicy.serverFamily(
                hostOf(n.optString("server", "")))))
            sb.append(" · 服务端IPv6");
        String tunAddr = n.optString("tunAddr", "").trim();
        if (!tunAddr.isEmpty() && !"10.9.0.2".equals(tunAddr))
            sb.append(" · 隧道地址=").append(tunAddr);
        if (!nodeFecTarget(n).isEmpty())
            sb.append(" · FEC target=").append(nodeFecTarget(n));
        if (!n.optString("advToml", "").trim().isEmpty())
            sb.append(" · TOML");
        return sb.toString();
    }

    private static String nodeSummary(JSONObject n) {
        String type = nodeType(n);
        StringBuilder sb = new StringBuilder(nodeTypeLabel(type));
        JSONObject p = nodeParams(n);
        if ("ss".equals(type)) {
            String m = param(p, "method");
            if (!m.isEmpty()) sb.append(" · ").append(m);
        } else if (!"tsubasa".equals(type) && !"socks".equals(type)) {
            sb.append(" · ").append(normalizedNetwork(p));
            String sec = normalizedSecurity(p, type);
            if (!"none".equals(sec)) sb.append("+").append(sec);
        }
        sb.append(" · ").append(n.optString("server", ""));
        // 主页摘要也要看得出中转 (节点列表同口径, 不重复加)。
        if (viaOn(n)) sb.append(" · 官方加密链中转");
        return sb.toString();
    }

    // 只拆分不校验 (编辑回填用): [v6]:port -> {v6, port},
    // host:port -> {host, port}, 拆不出端口返回 {原串, ""}。
    private static String[] splitHostPortLenient(String server) {
        String s = server == null ? "" : server.trim();
        if (s.startsWith("[")) {
            int close = s.indexOf(']');
            if (close > 0) {
                String host = s.substring(1, close);
                String rest = s.substring(close + 1);
                if (rest.startsWith(":"))
                    return new String[]{host, rest.substring(1).trim()};
                if (rest.isEmpty()) return new String[]{host, ""};
            }
            return new String[]{s, ""};
        }
        int c = s.lastIndexOf(':');
        if (c > 0) {
            String tail = s.substring(c + 1).trim();
            // 尾段纯数字才当端口; 裸 v6 尾段含字母不当端口拆。
            if (tail.matches("[0-9]+")
                    && !s.substring(0, c).contains(":"))
                return new String[]{s.substring(0, c), tail};
            if (tail.matches("[0-9]+")
                    && s.indexOf(':') == c)
                return new String[]{s.substring(0, c), tail};
        }
        return new String[]{s, ""};
    }

    // server 字段 host:port, 支持 [IPv6]:port。返回 {host, port}。
    private static String[] splitHostPort(String server) throws Exception {
        String s = server.trim();
        String host;
        String portStr;
        if (s.startsWith("[")) {
            int close = s.indexOf(']');
            if (close < 0 || close + 1 >= s.length() || s.charAt(close + 1) != ':') {
                throw new Exception("服务器格式不对: " + server);
            }
            host = s.substring(1, close);
            portStr = s.substring(close + 2);
        } else {
            int c = s.lastIndexOf(':');
            if (c <= 0) throw new Exception("服务器要填 host:port: " + server);
            host = s.substring(0, c);
            portStr = s.substring(c + 1);
        }
        int port;
        try {
            port = Integer.parseInt(portStr.trim());
        } catch (Exception e) {
            throw new Exception("端口不对: " + portStr);
        }
        if (host.isEmpty() || port < 1 || port > 65535) {
            throw new Exception("服务器地址/端口不对: " + server);
        }
        if (host.contains(":")) {
            // 含冒号只能是 IPv6, 先验合法再存, 免得少一段存进去
            // 核心启动才报 lookup no such host。
            try {
                java.net.InetAddress ia =
                        java.net.InetAddress.getByName(host);
                if (!(ia instanceof java.net.Inet6Address))
                    throw new Exception("IPv6 地址不对: " + host);
            } catch (java.net.UnknownHostException e) {
                throw new Exception("IPv6 地址不对: " + host);
            }
        }
        return new String[]{host, String.valueOf(port)};
    }

    private static String streamSettingsJson(JSONObject p, String type,
                                             String host) throws Exception {
        String network = param(p, "type", "network").toLowerCase();
        if (network.isEmpty() || "raw".equals(network)) network = "tcp";
        // 新版 Xray 移除了 http(h2)/quic 传输, 按官方迁移路径转 xhttp stream-one
        boolean legacyH2 = "h2".equals(network) || "http".equals(network);
        boolean legacyQuic = "quic".equals(network);
        if (legacyH2 || legacyQuic) network = "xhttp";
        if ("splithttp".equals(network)) network = "xhttp";
        if (!network.matches("tcp|ws|grpc|httpupgrade|xhttp|kcp")) {
            throw new Exception("不支持的传输类型: " + network);
        }
        String security = param(p, "security").toLowerCase();
        if ("xtls".equals(security)) security = "tls"; // 旧链接写法
        if (security.isEmpty() && !param(p, "pbk").isEmpty()) security = "reality";
        if (security.isEmpty() && "trojan".equals(type)) security = "tls";
        if (security.isEmpty()) security = "none";
        if (!security.matches("none|tls|reality")) {
            throw new Exception("不支持的安全类型: " + security);
        }
        JSONObject ss = new JSONObject();
        ss.put("network", network);
        ss.put("security", security);
        String sni = param(p, "sni", "serverName", "peer");
        if ("tls".equals(security)) {
            JSONObject tls = new JSONObject();
            tls.put("serverName", sni.isEmpty() ? host : sni);
            String fp = param(p, "fp", "fingerprint");
            if (!fp.isEmpty()) tls.put("fingerprint", fp);
            String alpn = param(p, "alpn");
            if (!alpn.isEmpty()) {
                JSONArray arr = new JSONArray();
                for (String a : alpn.split(",")) {
                    if (!a.trim().isEmpty()) arr.put(a.trim());
                }
                tls.put("alpn", arr);
            }
            // 新版 Xray 移除了 allowInsecure, 写了核心直接起不来。
            // insecure/allowInsecure 参数只认不映射; 自签证书靠 pcs/vcn。
            String ech = param(p, "ech", "echConfigList");
            if (!ech.isEmpty()) tls.put("echConfigList", ech);
            String pcs = param(p, "pcs", "pinnedPeerCertSha256");
            if (!pcs.isEmpty()) {
                // 核心要 hex; 链接里可能是 base64, 转一下, 转不了就丢弃不挡启动
                if (pcs.matches("[0-9a-fA-F]{64}")) {
                    tls.put("pinnedPeerCertSha256", pcs.toLowerCase());
                } else {
                    try {
                        byte[] raw = Base64.decode(
                                pcs.replace('-', '+').replace('_', '/'),
                                Base64.DEFAULT);
                        if (raw.length == 32) {
                            StringBuilder hex = new StringBuilder();
                            for (byte b : raw) {
                                hex.append(String.format(
                                        java.util.Locale.US, "%02x", b));
                            }
                            tls.put("pinnedPeerCertSha256", hex.toString());
                        }
                    } catch (Exception ignored) {}
                }
            }
            String vcn = param(p, "vcn", "verifyPeerCertByName");
            if (!vcn.isEmpty()) tls.put("verifyPeerCertByName", vcn);
            if (legacyQuic && alpn.isEmpty()) {
                tls.put("alpn", new JSONArray().put("h3"));
            }
            ss.put("tlsSettings", tls);
        } else if ("reality".equals(security)) {
            String pbk = param(p, "pbk", "publicKey");
            if (pbk.isEmpty()) throw new Exception("Reality 缺 pbk (publicKey)");
            JSONObject reality = new JSONObject();
            reality.put("serverName", sni.isEmpty() ? host : sni);
            reality.put("publicKey", pbk);
            reality.put("shortId", param(p, "sid", "shortId"));
            String fp = param(p, "fp", "fingerprint");
            reality.put("fingerprint", fp.isEmpty() ? "chrome" : fp);
            String spx = param(p, "spx", "spiderX");
            if (!spx.isEmpty()) reality.put("spiderX", spx);
            ss.put("realitySettings", reality);
        }
        String path = param(p, "path");
        String hostHdr = param(p, "host");
        String headerType = param(p, "headerType").toLowerCase();
        if ("tcp".equals(network) && "http".equals(headerType)) {
            // vmess type=http / headerType=http: TCP HTTP 伪装头
            JSONObject request = new JSONObject();
            request.put("version", "1.1");
            request.put("method", "GET");
            JSONArray paths = new JSONArray();
            for (String pa : (path.isEmpty() ? "/" : path).split(",")) {
                if (!pa.trim().isEmpty()) paths.put(pa.trim());
            }
            request.put("path", paths);
            if (!hostHdr.isEmpty()) {
                JSONArray hosts = new JSONArray();
                for (String h : hostHdr.split(",")) {
                    if (!h.trim().isEmpty()) hosts.put(h.trim());
                }
                JSONObject headers = new JSONObject();
                headers.put("Host", hosts);
                request.put("headers", headers);
            }
            JSONObject header = new JSONObject();
            header.put("type", "http");
            header.put("request", request);
            JSONObject tcp = new JSONObject();
            tcp.put("header", header);
            ss.put("tcpSettings", tcp);
        } else if ("kcp".equals(network)) {
            JSONObject kcp = new JSONObject();
            String seed = param(p, "seed");
            if (!seed.isEmpty()) kcp.put("seed", seed);
            JSONObject header = new JSONObject();
            header.put("type", headerType.isEmpty() ? "none" : headerType);
            kcp.put("header", header);
            ss.put("kcpSettings", kcp);
        }
        if ("ws".equals(network)) {
            JSONObject ws = new JSONObject();
            ws.put("path", path.isEmpty() ? "/" : path);
            if (!hostHdr.isEmpty()) {
                JSONObject headers = new JSONObject();
                headers.put("Host", hostHdr);
                ws.put("headers", headers);
            }
            ss.put("wsSettings", ws);
        } else if ("grpc".equals(network)) {
            JSONObject grpc = new JSONObject();
            grpc.put("serviceName", param(p, "serviceName", "path"));
            if ("multi".equals(param(p, "mode"))) grpc.put("multiMode", true);
            String authority = param(p, "authority");
            if (!authority.isEmpty()) grpc.put("authority", authority);
            ss.put("grpcSettings", grpc);
        } else if ("httpupgrade".equals(network)) {
            JSONObject hu = new JSONObject();
            hu.put("path", path.isEmpty() ? "/" : path);
            if (!hostHdr.isEmpty()) hu.put("host", hostHdr);
            ss.put("httpupgradeSettings", hu);
        } else if ("xhttp".equals(network)) {
            JSONObject xh = new JSONObject();
            xh.put("path", path.isEmpty() ? "/" : path);
            if (!hostHdr.isEmpty()) xh.put("host", hostHdr);
            String mode = param(p, "mode");
            if (mode.isEmpty() && (legacyH2 || legacyQuic)) {
                mode = "stream-one";
            }
            if (!mode.isEmpty()) xh.put("mode", mode);
            String extra = param(p, "extra");
            if (!extra.isEmpty()) {
                try {
                    xh.put("extra", new JSONObject(extra));
                } catch (Exception ignored) {
                    // extra 不是合法 JSON 就丢弃, 不挡导入
                }
            }
            ss.put("xhttpSettings", xh);
        }
        // 其余未知参数 (如 encryption 已在协议层映射) 直接忽略, 不报错
        return ss.toString();
    }

    // Xray 的 proxy 出站: tsubasa 节点指向本机 yamabiko SOCKS, 其余直连协议。
    private static String proxyOutboundJson(JSONObject node, int socksPort)
            throws Exception {
        String type = nodeType(node);
        JSONObject out = new JSONObject();
        out.put("tag", "proxy");
        if ("tsubasa".equals(type)) {
            out.put("protocol", "socks");
            JSONObject settings = new JSONObject();
            settings.put("address", "127.0.0.1");
            settings.put("port", socksPort);
            out.put("settings", settings);
            return out.toString();
        }
        String[] hp = splitHostPort(node.optString("server", ""));
        String host = hp[0];
        int port = Integer.parseInt(hp[1]);
        String cred = node.optString("password", "");
        JSONObject p = nodeParams(node);
        JSONObject settings = new JSONObject();
        switch (type) {
            case "vless": {
                if (cred.isEmpty()) throw new Exception("VLESS 缺 UUID");
                settings.put("address", host);
                settings.put("port", port);
                settings.put("id", cred);
                String enc = param(p, "encryption");
                settings.put("encryption", enc.isEmpty() ? "none" : enc);
                String flow = param(p, "flow");
                if (!flow.isEmpty()) settings.put("flow", flow);
                // packetEncoding 不再写配置: 26.11.9/26.12.22 源码均无
                // 此字段 (旧嵌套写法本就被忽略), UDP 全锥 XUDP 是核心
                // 内置行为 (旧版 cone 默认开, 新版无条件), 无需等价写法。
                // 链接里的 packetEncoding 参数保留在节点 params 供导出。
                out.put("protocol", "vless");
                break;
            }
            case "vmess": {
                if (cred.isEmpty()) throw new Exception("VMess 缺 UUID");
                settings.put("address", host);
                settings.put("port", port);
                settings.put("id", cred);
                // alterId 不再写配置: 26.11.9/26.12.22 VMess 账号均无
                // alterId 字段, 只支持 AEAD; aid>0 的老服务端本就连不上,
                // 不是这次扁平化丢的。节点 params 里的 aid 保留供导出。
                String scy = param(p, "scy", "cipher");
                settings.put("security", scy.isEmpty() ? "auto" : scy);
                out.put("protocol", "vmess");
                break;
            }
            case "trojan": {
                if (cred.isEmpty()) throw new Exception("Trojan 缺密码");
                settings.put("address", host);
                settings.put("port", port);
                settings.put("password", cred);
                out.put("protocol", "trojan");
                break;
            }
            case "ss": {
                String method = param(p, "method");
                if (method.isEmpty()) throw new Exception("Shadowsocks 缺加密方式");
                if (cred.isEmpty()) throw new Exception("Shadowsocks 缺密码");
                settings.put("address", host);
                settings.put("port", port);
                settings.put("method", method);
                settings.put("password", cred);
                out.put("protocol", "shadowsocks");
                break;
            }
            case "socks": {
                settings.put("address", host);
                settings.put("port", port);
                if (!cred.isEmpty()) {
                    int c = cred.indexOf(':');
                    settings.put("user", c > 0 ? cred.substring(0, c) : cred);
                    settings.put("pass", c > 0 ? cred.substring(c + 1) : "");
                }
                out.put("protocol", "socks");
                break;
            }
            default:
                throw new Exception("不支持的节点类型: " + type);
        }
        out.put("settings", settings);
        if (!"ss".equals(type) && !"socks".equals(type)) {
            out.put("streamSettings",
                    new JSONObject(streamSettingsJson(p, type, host)));
        }
        return out.toString();
    }

    // ---------- share link parsing ----------

    private static String urlDecode(String s) {
        try {
            return URLDecoder.decode(s, "UTF-8");
        } catch (Exception e) {
            return s;
        }
    }

    // userinfo (密码/凭据) percent-only 解码: + 是密码本身,
    // 不是空格; query/备注仍走 urlDecode 表单语义。
    private static String userinfoDecode(String s) {
        return ImportPolicy.percentDecode(s);
    }

    private static String b64Decode(String s) throws Exception {
        String t = s.replaceAll("\\s", "").replace('-', '+').replace('_', '/');
        while (t.length() % 4 != 0) t += "=";
        return new String(Base64.decode(t, Base64.DEFAULT),
                StandardCharsets.UTF_8);
    }

    private static JSONObject parseQuery(String query) throws Exception {
        JSONObject p = new JSONObject();
        if (query == null || query.isEmpty()) return p;
        for (String pair : query.split("&")) {
            if (pair.isEmpty()) continue;
            int eq = pair.indexOf('=');
            // 查询键名小写归一 (Look/HELLO/Paths 都认),
            // 已知驼峰键保留规范名。
            if (eq < 0) p.put(ImportPolicy.canonicalQueryKey(
                    urlDecode(pair)), "");
            else p.put(ImportPolicy.canonicalQueryKey(
                    urlDecode(pair.substring(0, eq))),
                    urlDecode(pair.substring(eq + 1)));
        }
        return p;
    }

    private static JSONObject makeNode(String type, String remark, String host,
                                       String port, String cred,
                                       JSONObject params) throws Exception {
        JSONObject n = new JSONObject();
        n.put("type", type);
        n.put("remark", remark == null || remark.isEmpty() ? host : remark);
        n.put("server", host.contains(":") && !host.startsWith("[")
                ? "[" + host + "]:" + port : host + ":" + port);
        n.put("password", cred == null ? "" : cred);
        JSONObject pp = params == null ? new JSONObject() : params;
        if (!"tsubasa".equals(type)) {
            // 非 tsubasa 链接残留 via 不存不导出 (链密码泄露)。
            pp.remove("via");
            pp.remove("via-password");
        }
        n.put("params", pp);
        // 生成一遍出站校验参数, 解析不了当场报错
        proxyOutboundJson(n, 1080);
        return n;
    }

    private static JSONObject parseShareLink(String link) throws Exception {
        String s = link.trim();
        int schemeEnd = s.indexOf("://");
        if (schemeEnd < 0) throw new Exception("不是分享链接: " + s);
        String scheme = s.substring(0, schemeEnd).toLowerCase();
        String rest = s.substring(schemeEnd + 3);
        String remark = "";
        int hash = rest.indexOf('#');
        if (hash >= 0) {
            remark = urlDecode(rest.substring(hash + 1));
            rest = rest.substring(0, hash);
        }
        String query = "";
        int q = rest.indexOf('?');
        if (q >= 0) {
            query = rest.substring(q + 1);
            rest = rest.substring(0, q);
        }
        switch (scheme) {
            case "vmess": {
                JSONObject o;
                try {
                    o = new JSONObject(b64Decode(rest));
                } catch (Exception e) {
                    throw new Exception("VMess 链接解码失败: " + e.getMessage());
                }
                JSONObject p = new JSONObject();
                String net = o.optString("net", "tcp");
                p.put("type", net.isEmpty() ? "tcp" : net);
                String htype = o.optString("type", "");
                if (!htype.isEmpty() && !"none".equals(htype)) {
                    p.put("headerType", htype);
                }
                if (o.optBoolean("allowInsecure", false)
                        || o.optBoolean("insecure", false)
                        || "1".equals(o.optString("allowInsecure", ""))) {
                    p.put("insecure", "1");
                }
                if (!o.optString("host", "").isEmpty()) {
                    p.put("host", o.optString("host"));
                }
                if (!o.optString("path", "").isEmpty()) {
                    p.put("path", o.optString("path"));
                }
                if ("tls".equals(o.optString("tls", ""))) {
                    p.put("security", "tls");
                }
                if (!o.optString("sni", "").isEmpty()) {
                    p.put("sni", o.optString("sni"));
                }
                if (!o.optString("alpn", "").isEmpty()) {
                    p.put("alpn", o.optString("alpn"));
                }
                if (!o.optString("fp", "").isEmpty()) {
                    p.put("fp", o.optString("fp"));
                }
                p.put("aid", o.optString("aid", "0"));
                if (!o.optString("scy", "").isEmpty()) {
                    p.put("scy", o.optString("scy"));
                }
                // 未知字段原样留 params, 导出时带回 vmess JSON 不丢。
                java.util.Set<String> vmessKnown = new java.util.HashSet<>(
                        java.util.Arrays.asList("v", "ps", "add", "port", "id",
                                "aid", "scy", "net", "type", "host", "path",
                                "tls", "sni", "alpn", "fp", "allowInsecure",
                                "insecure"));
                java.util.Iterator<String> vk = o.keys();
                while (vk.hasNext()) {
                    String k = vk.next();
                    if (!vmessKnown.contains(k)) {
                        p.put(k, o.optString(k, ""));
                    }
                }
                String r = remark.isEmpty() ? o.optString("ps", "") : remark;
                return makeNode("vmess", r, o.optString("add", ""),
                        o.optString("port", ""), o.optString("id", ""), p);
            }
            case "ss": {
                JSONObject p = parseQuery(query);
                if (!param(p, "plugin").isEmpty()) {
                    throw new Exception("不支持带插件的 ss 链接");
                }
                p.remove("plugin");
                String method;
                String password;
                String hostPort;
                int at = rest.lastIndexOf('@');
                if (at >= 0) {
                    String userinfo = rest.substring(0, at);
                    hostPort = rest.substring(at + 1);
                    String decoded;
                    try {
                        decoded = b64Decode(userinfo);
                    } catch (Exception e) {
                        decoded = userinfoDecode(userinfo);
                    }
                    int c = decoded.indexOf(':');
                    if (c < 0) throw new Exception("ss 链接缺加密方式/密码");
                    method = decoded.substring(0, c);
                    password = decoded.substring(c + 1);
                } else {
                    String decoded = b64Decode(rest);
                    int at2 = decoded.lastIndexOf('@');
                    if (at2 < 0) throw new Exception("ss 链接格式不对");
                    String userinfo = decoded.substring(0, at2);
                    hostPort = decoded.substring(at2 + 1);
                    int c = userinfo.indexOf(':');
                    if (c < 0) throw new Exception("ss 链接缺加密方式/密码");
                    method = userinfo.substring(0, c);
                    password = userinfo.substring(c + 1);
                }
                String[] hp = splitHostPort(urlDecode(hostPort));
                p.put("method", method);
                return makeNode("ss", remark, hp[0], hp[1], password, p);
            }
            case "vless":
            case "trojan":
            case "socks":
            case "socks5": {
                int at = rest.lastIndexOf('@');
                String userinfo = at >= 0 ? rest.substring(0, at) : "";
                String hostPort = at >= 0 ? rest.substring(at + 1) : rest;
                String[] hp = splitHostPort(hostPort);
                JSONObject p = parseQuery(query);
                String type = "socks5".equals(scheme) ? "socks" : scheme;
                String cred = userinfoDecode(userinfo);
                if ("socks".equals(type) && !cred.isEmpty()
                        && !cred.contains(":")) {
                    // 有些 socks 链接 userinfo 是 base64(user:pass)
                    try {
                        String dec = b64Decode(cred);
                        if (dec.contains(":")) cred = dec;
                    } catch (Exception ignored) {}
                }
                return makeNode(type, remark, hp[0], hp[1], cred, p);
            }
            case "tsubasa": {
                // tsubasa://host:port?password=..&fec=1&obfs=1&transport=auto#备注
                // 本 App 链接密码在 query, 官方链接密码在 userinfo。
                // 两种格式都认: 官方 tsubasa://密码@host:port?obfs=tls
                // &transport=tcp&sni=域名&look=quic&hello=browser
                // &via=链密码#备注
                // (subscribe.go ParseURI); 咱们自定义密码在 query。
                // 有 userinfo 按官方语义: 缺 transport=udp、缺 obfs=关;
                // 自定义缺省保持旧义: transport=auto、obfs 开。
                String userinfo = "";
                int atSign = rest.lastIndexOf('@');
                boolean officialLink = atSign >= 0;
                if (officialLink) {
                    userinfo = userinfoDecode(rest.substring(0, atSign));
                    rest = rest.substring(atSign + 1);
                }
                String[] hp = splitHostPort(rest);
                try {
                    int pn = Integer.parseInt(hp[1]);
                    if (pn <= 0 || pn > 65535) throw new Exception();
                } catch (Exception e) {
                    throw new Exception("tsubasa 链接端口不对: " + hp[1]);
                }
                if (officialLink && remark.isEmpty())
                    remark = rest; // 官方无备注默认 host:port
                JSONObject p = parseQuery(query);
                // NAT64/DNS64 前缀键: App/核心不认, 明说忽略
                // 不装生效 (服务端 NAT64 须服务端配置),
                // 不整条拒绝导入。只打键名不打值 (脱敏)。
                {
                    java.util.List<String> pKeys0 = new ArrayList<>();
                    Iterator<String> pk0 = p.keys();
                    while (pk0.hasNext()) pKeys0.add(pk0.next());
                    java.util.List<String> natKeys =
                            ImportPolicy.nat64Keys(pKeys0);
                    if (!natKeys.isEmpty()) {
                        LogBus.add("导入链接含 NAT64/DNS64 前缀键 "
                                + natKeys + ": App 不认已忽略, "
                                + "纯IPv6服务端须服务端配 NAT64/DNS64");
                        for (String k : natKeys) p.remove(k);
                    }
                }
                if ("IPv6".equals(ImportPolicy.serverFamily(hp[0])))
                    LogBus.add("导入节点服务端为IPv6地址: 若服务端"
                            + "纯IPv6无IPv4出口, 自动/禁止(block逼回IPv4)"
                            + "下IPv4目的地可能不可达, 需NAT64/DNS64"
                            + "或允许档走隧道IPv6 (未自动改档位)");
                String password = officialLink ? userinfo
                        : p.optString("password", "");
                // x-fec 别名 (TsuRouter 导出): fec 显式优先,
                // 没写 fec 才认 x-fec; 坏值明说忽略。
                String fecRaw = p.has("fec")
                        ? p.optString("fec", "1") : null;
                if (p.has("x-fec")) {
                    String xf = p.optString("x-fec", "").trim();
                    if (fecRaw != null) {
                        LogBus.add("导入链接 x-fec 与 fec 同写: "
                                + "以 fec 为准, x-fec 已忽略");
                    } else if ("0".equals(xf) || "1".equals(xf)
                            || "true".equalsIgnoreCase(xf)
                            || "false".equalsIgnoreCase(xf)) {
                        fecRaw = xf;
                        LogBus.add("导入链接 x-fec 已按 fec 开关导入");
                    } else {
                        LogBus.add("导入链接 x-fec 值不认已忽略 "
                                + "(只认 0/1/true/false)");
                    }
                    p.remove("x-fec");
                }
                if (fecRaw == null) fecRaw = "1";
                boolean fec = !"0".equals(fecRaw)
                        && !"false".equalsIgnoreCase(fecRaw);
                String obfsParam = p.optString("obfs", "")
                        .trim().toLowerCase();
                boolean obfs;
                String obfsPrefix = "";
                // obfs=quic/tls-look 旧脚本写法翻译 look。
                String translatedLook =
                        ImportPolicy.obfsLookTranslation(obfsParam);
                switch (obfsParam) {
                    case "": obfs = !officialLink; break;
                    // 链接 obfs=tls 只表示 obfs 开 (官方格式不变);
                    // 不存 prefix, 313 配置不写 prefix=tls。
                    case "tls": obfs = true; break;
                    case "none": obfs = false; break;
                    case "1": case "true": obfs = true; break;
                    case "0": case "false": obfs = false; break;
                    case "quic": case "tls-look":
                        obfs = false;
                        LogBus.add("导入链接 obfs=" + obfsParam
                                + " 是旧写法, 已按 look="
                                + translatedLook + " 导入 (obfs 关)");
                        break;
                    default: throw new Exception("tsubasa 链接 obfs 只认 "
                            + "tls/none (自定义 1/0), 当前 " + obfsParam);
                }
                // cc 缺省关 (旧链接无此参数兼容)。
                boolean cc = "1".equals(p.optString("cc", "0"))
                        || "true".equalsIgnoreCase(p.optString("cc", "0"));
                boolean streams = !"0".equals(p.optString("streams", "1"))
                        && !"false".equalsIgnoreCase(p.optString("streams", "1"));
                // streams_udp 缺省关 (旧链接无此参数兼容)。
                boolean streamsUdp = "1".equals(p.optString("streams_udp", "0"))
                        || "true".equalsIgnoreCase(p.optString("streams_udp", "0"));
                // 旧链接 reject_quic 已废弃: 忽略 (下方 p.remove
                // 剥离), QUIC 恒官方 VN, 粘贴 http3=true 才放行。
                String transport = p.optString("transport", "")
                        .trim().toLowerCase();
                // x-transport 是咱们导出官方格式时保留 auto 的扩展参,
                // 官方客户端忽略未知参, 咱们导入恢复 auto。
                // 显式 transport 优先, x-transport 只在缺省时
                // 补位, 不许盖掉官方 transport (via+udp 被
                // x-transport=auto 盖成 auto 之类)。
                String xTransport = p.optString("x-transport", "")
                        .trim().toLowerCase();
                if (transport.isEmpty() && !xTransport.isEmpty())
                    transport = xTransport;
                if (transport.isEmpty()) transport = "udp";
                if (!ViaGuard.isKnownTransport(transport)) {
                    throw new Exception("tsubasa 链接 transport 不对: "
                            + transport + " (只支持 udp/faketcp/faketcp-auto, 旧传输值"
                            + "自动迁移 udp)");
                }
                if ("tcp".equals(transport) || "auto".equals(transport)) {
                    LogBus.add("导入链接 transport=" + transport
                            + ": TCP 通道已删, 已按 UDP 导入");
                    transport = "udp";
                }
                String linkAlso = p.optString("also", "").trim();
                p.remove("also");
                // hello=browser (313 官方): 存节点布尔字段。
                // 显式写了按链接; 没写时等 look 定了再默认
                // (quic 开, tls/无 look/obfs 关, 见下方 lk)。
                String rawHello = p.has("hello")
                        ? p.optString("hello", "") : null;
                p.remove("hello");
                for (String dead : new String[]{"tcp-sni",
                        "tcp-insecure", "cc.compete", "failover",
                        "diag"}) p.remove(dead);
                String tunAddr = p.optString("x-tun-addr", "").trim();
                // 官方链接隧道地址是 ip= (tun-addr 写法可带 /24);
                // x-tun-addr 是旧扩展名, 导入兼容, 导出改官方 ip=。
                // 双栈逗号取 IPv4 段不整条拒绝; 网络/广播/服务端
                // 地址归一到可用主机 (明说, 不打地址值)。
                if (tunAddr.isEmpty())
                    tunAddr = p.optString("ip", "").trim();
                {
                    String[] norm = ImportPolicy
                            .normalizeTunAddrImport(tunAddr);
                    if (norm[0] == null)
                        throw new Exception("tsubasa 链接 " + norm[1]
                                + ", 已拒绝导入");
                    if (!norm[1].isEmpty())
                        LogBus.add("导入链接 " + norm[1]);
                    tunAddr = norm[0];
                }
                if (!tunAddr.isEmpty()) parseTunAddr(tunAddr);
                p.remove("x-tun-addr");
                p.remove("ip");
                // 纯 IPv6 标记键 x-pure-v6=1: 标记后强制
                // tunnel; 坏值明说忽略不标记。
                boolean linkPureV6 = false;
                if (p.has("x-pure-v6")) {
                    Boolean pv = ImportPolicy.parsePureV6Param(
                            p.optString("x-pure-v6", ""));
                    if (pv == null) {
                        LogBus.add("导入链接 x-pure-v6 值不认已忽略 "
                                + "(只认 1/0/true/false), 未标记纯IPv6");
                    } else {
                        linkPureV6 = pv;
                        if (linkPureV6)
                            LogBus.add("导入链接 x-pure-v6=1: "
                                    + "已标记纯IPv6节点, "
                                    + "强制 route.ipv6=tunnel, "
                                    + "纯IPv4站打不开");
                    }
                    p.remove("x-pure-v6");
                }
                // 切连接网络扩展参 x-cut-net=1: 官方忽略未知参,
                // 咱们导入恢复开关字段; 坏值明说忽略不误开。
                Boolean linkCutNet = null;
                if (p.has("x-cut-net")) {
                    linkCutNet = CutNetPolicy.parseBool(
                            p.optString("x-cut-net", ""));
                    if (linkCutNet == null)
                        LogBus.add("导入链接 x-cut-net 值不认已忽略 "
                                + "(只认 1/0/true/false), 未开切连接网络");
                    else if (linkCutNet)
                        LogBus.add("导入链接 x-cut-net=1: "
                                + "已开切连接网络开关 "
                                + "(renew+knock, 更费电)");
                    p.remove("x-cut-net");
                }
                // hop 端口段/hop-ports: 核心 hop 只认时长,
                // 端口段忽略并明说, 不写进配置。
                if (p.has("hop-ports")) {
                    LogBus.add("导入链接 hop-ports 端口段已忽略 "
                            + "(核心 hop 只认时长如 10m)");
                    p.remove("hop-ports");
                }
                if (ImportPolicy.isHopPortRange(
                        p.optString("hop", ""))) {
                    LogBus.add("导入链接 hop 端口段已忽略 "
                            + "(核心 hop 只认时长如 10m)");
                    p.remove("hop");
                }
                // 节点 FEC target 覆盖: 官方链接无此参, x-fec-target
                // 扩展 (官方忽略未知参); fec-target 别名兼容导入。
                String linkFecTarget = p.optString("x-fec-target", "")
                        .trim();
                if (linkFecTarget.isEmpty())
                    linkFecTarget = p.optString("fec-target", "").trim();
                if (!linkFecTarget.isEmpty()) {
                    if (!validFecTarget(linkFecTarget))
                        throw new Exception("tsubasa 链接 x-fec-target 须 "
                                + "0 到 0.1 之间 (不含 0), 当前 "
                                + linkFecTarget);
                    linkFecTarget = normalizeFecTarget(linkFecTarget);
                }
                p.remove("x-fec-target");
                p.remove("fec-target");
                p.remove("x-transport");
                p.remove("password");
                p.remove("fec");
                p.remove("obfs");
                p.remove("cc");
                p.remove("streams");
                p.remove("streams_udp");
                p.remove("reject_quic");
                String advJson = p.optString("adv", "");
                String advMode = p.optString("adv_mode", "form");
                String advToml = p.optString("adv_toml", "");
                p.remove("transport");
                p.remove("adv");
                p.remove("adv_mode");
                p.remove("adv_toml");
                JSONObject n = makeNode("tsubasa", remark, hp[0], hp[1],
                        password, p);
                n.put("fec", fec);
                n.put("obfs", obfs);
                n.put("cc", cc);
                n.put("streams", streams);
                n.put("streamsUdp", streamsUdp);
                n.put("transport", transport);
                validateAlso(linkAlso, "udp",
                        !p.optString("via", "").isEmpty());
                n.put("also", linkAlso);
                n.put("hello", false); // lk 定了再按默认覆盖
                n.put("tunAddr", tunAddr);
                n.put("fecTarget", linkFecTarget);
                n.put("pureV6", linkPureV6);
                if (linkCutNet != null) n.put("cutNet", linkCutNet);
                JSONObject advObj = new JSONObject();
                if (!advJson.isEmpty()) {
                    // 解析失败必须报错, 不能静默吞掉装没高级参数。
                    try { advObj = new JSONObject(advJson); }
                    catch (Exception e) {
                        throw new Exception("链接 adv 高级参数解析失败: "
                                + e.getMessage());
                    }
                }
                // adv JSON 键名小写归一 (已知键), NAT64/DNS64
                // 键明说忽略不整条拒绝, hop 端口段/look-name=auto
                // 归一掉。
                {
                    java.util.Set<String> known0 = new HashSet<>();
                    for (String[] prm : ADV_PARAMS) known0.add(prm[0]);
                    JSONObject canon = new JSONObject();
                    Iterator<String> ak0 = advObj.keys();
                    while (ak0.hasNext()) {
                        String k = ak0.next();
                        String low = k.trim().toLowerCase(Locale.ROOT);
                        String ck = known0.contains(low)
                                || isDeadAdvKey(low)
                                || "via-password".equals(low)
                                ? low : k;
                        if (ImportPolicy.isNat64Key(ck)) {
                            LogBus.add("导入链接 adv 含 NAT64/DNS64 "
                                    + "前缀键 " + ck
                                    + ": App 不认已忽略");
                            continue;
                        }
                        canon.put(ck, advObj.optString(k, ""));
                    }
                    advObj = canon;
                    if (ImportPolicy.isHopPortRange(
                            advObj.optString("hop", ""))) {
                        LogBus.add("导入链接 adv hop 端口段已忽略 "
                                + "(核心 hop 只认时长如 10m)");
                        advObj.remove("hop");
                    }
                    if ("auto".equalsIgnoreCase(advObj.optString(
                            "look-name", "").trim())) {
                        LogBus.add("导入链接 adv look-name=auto "
                                + "已按自动选站导入 (look-name 空)");
                        advObj.remove("look-name");
                    }
                }
                // x-fec-min/x-fec-gen/x-keepalive 别名认:
                // adv/顶层显式键优先, 别名不盖; 明说。
                for (String alias : new String[]{"x-fec-min",
                        "x-fec-gen", "x-keepalive"}) {
                    if (!p.has(alias)) continue;
                    String target = ImportPolicy.xAliasTarget(alias);
                    String val = p.optString(alias, "").trim();
                    if (!advObj.optString(target, "").isEmpty()
                            || !p.optString(target, "").isEmpty()) {
                        LogBus.add("导入链接 " + alias + " 与 "
                                + target + " 同写: 以 " + target
                                + " 为准, " + alias + " 已忽略");
                    } else if (!val.isEmpty()) {
                        advObj.put(target, val);
                        LogBus.add("导入链接 " + alias + " 已按 "
                                + target + " 导入");
                    }
                    p.remove(alias);
                }
                // 顶层直写的高级参也认 (hop/max-rate/paths 等官方
                // 配置键): 官方链接没这些参, 是咱们扩展写法, 与 adv
                // JSON 等价, 顶层优先。via 留 params (未生效明示)。
                {
                    java.util.Set<String> advKnown = new HashSet<>();
                    for (String[] prm : ADV_PARAMS) advKnown.add(prm[0]);
                    java.util.List<String> pKeys = new ArrayList<>();
                    Iterator<String> pk = p.keys();
                    while (pk.hasNext()) pKeys.add(pk.next());
                    for (String k : pKeys) {
                        if (advKnown.contains(k) && !"look".equals(k)) {
                            advObj.put(k, p.optString(k, ""));
                            p.remove(k);
                        }
                    }
                }
                if (!obfsPrefix.isEmpty()
                        && advObj.optString("obfs.prefix", "").isEmpty())
                    advObj.put("obfs.prefix", obfsPrefix);
                // 官方链接写法 look=quic&sni=域名 (与 adv 里的
                // look/look-name 等价, 官方参数优先)。
                String linkLook = p.optString("look", "").trim()
                        .toLowerCase();
                // obfs=quic/tls-look 翻译的 look 只在没写
                // look= 时补位; 显式 look 优先明说。
                if (!translatedLook.isEmpty()) {
                    if (linkLook.isEmpty()) {
                        linkLook = translatedLook;
                    } else if (!linkLook.equals(translatedLook)) {
                        LogBus.add("导入链接 look 与 obfs 旧写法同写: "
                                + "以 look=" + linkLook
                                + " 为准, obfs 翻译已忽略");
                    }
                }
                if (!linkLook.isEmpty() && !"quic".equals(linkLook)
                        && !"tls".equals(linkLook)
                        && !"none".equals(linkLook))
                    throw new Exception("tsubasa 链接 look 只认 quic/tls, "
                            + "当前 " + linkLook);
                if (!linkLook.isEmpty() && !"none".equals(linkLook)
                        && obfs)
                    throw new Exception("tsubasa 链接 look 与 obfs 不能"
                            + "同开 (官方规则)");
                String rawSni = p.optString("sni", "").trim();
                String linkSni = ImportPolicy.normalizeSni(rawSni);
                if (!rawSni.isEmpty() && linkSni.isEmpty())
                    LogBus.add("导入链接 sni=auto 已按自动选站导入 "
                            + "(look-name 空, 核心挑站)");
                p.remove("look");
                p.remove("sni");
                if (!linkLook.isEmpty()) advObj.put("look", linkLook);
                if (!linkSni.isEmpty()) {
                    // 官方 sni 只在 look 开时是 look-name; 无 look
                    // 的 sni 是已删 TCP 通道残留, 丢弃不装生效。
                    String effLook = advTomlTopValue(advToml, "look");
                    if (effLook.isEmpty())
                        effLook = advObj.optString("look", "").trim();
                    if (!effLook.isEmpty() && !"none".equals(effLook))
                        advObj.put("look-name", linkSni);
                }
                // adv 校验: 未知键配置生成时会静默丢弃, 导入时就拦;
                // 类型先转一遍 TOML 校验; look 缺 look-name 当场报。
                // 旧 toml-only 链接 adv 不生效, 跳过不误报。
                // adv JSON 里的 via-password 同样迁移生效,
                // 不当未知键拒、也不静默丢。
                if (!advObj.optString("via-password", "").isEmpty()) {
                    JSONObject pp0 = nodeParams(n);
                    if (pp0.optString("via", "").isEmpty()
                            && pp0.optString("via-password", "")
                                    .isEmpty())
                        pp0.put("via",
                                advObj.optString("via-password", ""));
                    n.put("params", pp0);
                }
                advObj.remove("via-password");
                boolean advEffective = !("toml".equals(advMode)
                        && !advToml.trim().isEmpty());
                if (advEffective && advObj.length() > 0) {
                    java.util.Set<String> known = new HashSet<>();
                    for (String[] prm : ADV_PARAMS) known.add(prm[0]);
                    Iterator<String> ak2 = advObj.keys();
                    java.util.List<String> deadKeys =
                            new ArrayList<>();
                    while (ak2.hasNext()) {
                        String k = ak2.next();
                        if (isDeadAdvKey(k)) {
                            deadKeys.add(k); // 旧 adv 死键丢弃不拒
                            continue;
                        }
                        if (!known.contains(k))
                            throw new Exception("链接 adv 含未知高级参数: "
                                    + k + " (不会生效, 已拒绝导入)");
                    }
                    for (String k : deadKeys) advObj.remove(k);
                    advFormToToml(advObj);
                }
                // 粘贴优先: look/look-name 先认 adv_toml, 其次 adv;
                // look-name 可空=自动选站 (含只有粘贴带 look 的链接)。
                String lk = advTomlTopValue(advToml, "look")
                        .toLowerCase(Locale.ROOT);
                if (lk.isEmpty() && advEffective)
                    lk = advObj.optString("look", "").trim()
                            .toLowerCase(Locale.ROOT);
                // 313.33: look 开但无 look-name/sni = 自动选站
                // (核心从16个站点挑, 被拦换名+端口), 合法导入,
                // 不拒、不降 obfs; 节点列表标自动选站。
                if (advObj.length() > 0) n.put("adv", advObj);
                // look 与 obfs 不共用: look 开则 obfs 关。
                if (!lk.isEmpty() && !"none".equals(lk))
                    n.put("obfs", false);
                // hello 默认: 链接显式优先; 没写只 look=quic 开。
                n.put("hello", ViaGuard.helloDefault(rawHello, lk));
                if (!advToml.isEmpty()) {
                    for (String note9
                            : advTomlNormalizeNotes(advToml))
                        LogBus.add("导入高级 TOML: " + note9);
                    // 整份官方配置也可: 身份键自动去掉, 与常用/开关
                    // 重复不报错 (粘贴优先), 同键最后一遍为准。
                    advToml = normalizeAdvToml(advToml,
                            !lk.isEmpty() && !"none".equals(lk));
                    // 旧 toml-only 链接 adv 不生效: 不拿过期 adv
                    // 参与 china/domestic 冲突校验误拒导入 (3855)。
                    String advWarn = validateAdvToml(advToml,
                            advEffective ? advObj : null);
                    if (!advWarn.isEmpty())
                        LogBus.add("导入高级 TOML: " + advWarn);
                    // adv_toml via-password 迁移生效进 params.via,
                    // TOML 剥掉只留一份; 与链接 via 不一致明说拒。
                    String tomlVia = advTomlTopValueRaw(advToml,
                            "via-password");
                    if (tomlVia != null && !tomlVia.isEmpty()) {
                        advToml = ViaGuard.stripTopKey(advToml,
                                "via-password").trim();
                        JSONObject pp = nodeParams(n);
                        String curVia = pp.optString("via", "");
                        if (curVia.isEmpty())
                            curVia = pp.optString("via-password", "");
                        if (curVia.isEmpty()) {
                            pp.put("via", tomlVia);
                            n.put("params", pp);
                        } else if (!curVia.equals(tomlVia)) {
                            throw new Exception("tsubasa 链接中转"
                                    + "链密码不一致: via 与 adv_toml "
                                    + "via-password 不是同一个, "
                                    + "已拒绝导入");
                        }
                    }
                    // form+非空 TOML 统一记 both (生效口径一致,
                    // 编辑保存不再突然激活)。
                    n.put("advMode", "toml".equals(advMode)
                            ? "toml" : "both");
                    n.put("advToml", advToml);
                }
                // params.via-password 别名归一到 via, 只留一份。
                {
                    JSONObject pp = nodeParams(n);
                    String alias = pp.optString("via-password", "");
                    if (!alias.isEmpty()) {
                        String curVia = pp.optString("via", "");
                        if (curVia.isEmpty()) pp.put("via", alias);
                        else if (!curVia.equals(alias))
                            throw new Exception("tsubasa 链接中转"
                                    + "链密码不一致: via 与 "
                                    + "via-password 不是同一个, "
                                    + "已拒绝导入");
                    }
                    pp.remove("via-password");
                    n.put("params", pp);
                    advObj.remove("via-password");
                    if (advObj.length() > 0) n.put("adv", advObj);
                }
                // via 统一校验 (导入收尾): 传输已迁移 udp,
                // 只查链密码一致。
                validateViaTransport(n);
                return n;
            }
            case "hysteria2":
            case "hy2":
            case "hysteria":
            case "tuic":
            case "anytls":
            case "ssr":
            case "wireguard":
            case "wg":
                throw new Exception("不支持 " + scheme
                        + " 协议 (Xray 核心不支持), 该节点未导入");
            default:
                throw new Exception("不支持的链接类型: " + scheme
                        + " (只支持 tsubasa/vless/vmess/trojan/ss/socks"
                        + " 和 http(s) 订阅)");
        }
    }

    private EditText dialogInput(String hint, int minLines) {
        EditText e = input("", hint);
        e.setSingleLine(minLines <= 1);
        if (minLines > 1) e.setMinLines(minLines);
        return e;
    }

    private void importLinkDialog() {
        LinearLayout form = new LinearLayout(this);
        form.setOrientation(LinearLayout.VERTICAL);
        form.setPadding(dp(20), dp(8), dp(20), dp(12));
        form.setBackgroundColor(CARD);
        EditText link = dialogInput(
                "tsubasa://… / vless://… / vmess://… / ss://…\n"
                        + "也可以粘贴 http(s):// 订阅地址", 4);
        form.addView(label("粘贴分享链接, 一行一条; 订阅地址也行"));
        form.addView(link);
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("粘贴导入")
                .setView(form)
                .setPositiveButton("导入", (d, w) -> {
                    String text = link.getText().toString().trim();
                    if (text.isEmpty()) { toast("先粘贴链接"); return; }
                    importFromText(text);
                })
                .setNeutralButton("从剪贴板", (d, w) -> importFromClipboard())
                .setNegativeButton("取消", null)
                .show();
    }

    private void subscriptionDialog() {
        LinearLayout form = new LinearLayout(this);
        form.setOrientation(LinearLayout.VERTICAL);
        form.setPadding(dp(20), dp(8), dp(20), dp(12));
        form.setBackgroundColor(CARD);
        EditText url = dialogInput("https://… 订阅地址", 2);
        url.setText(prefs.getString("subUrl", ""));
        form.addView(label("订阅地址 (拉取后批量导入, 多线路回退)"));
        form.addView(url);
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("订阅导入")
                .setView(form)
                .setPositiveButton("拉取导入", (d, w) -> {
                    String u = url.getText().toString().trim();
                    if (!u.startsWith("http://") && !u.startsWith("https://")) {
                        toast("订阅地址要以 http:// 或 https:// 开头");
                        return;
                    }
                    prefs.edit().putString("subUrl", u).apply();
                    importFromText(u);
                })
                .setNeutralButton("从剪贴板", (d, w) -> importFromClipboard())
                .setNegativeButton("取消", null)
                .show();
    }

    private void importFromClipboard() {
        ClipboardManager cm = (ClipboardManager)
                getSystemService(Context.CLIPBOARD_SERVICE);
        CharSequence cs = null;
        if (cm != null && cm.hasPrimaryClip()
                && cm.getPrimaryClip() != null
                && cm.getPrimaryClip().getItemCount() > 0) {
            cs = cm.getPrimaryClip().getItemAt(0).coerceToText(this);
        }
        String text = cs == null ? "" : cs.toString().trim();
        if (text.isEmpty()) {
            toast("剪贴板是空的, 先复制链接或订阅地址");
            return;
        }
        importFromText(text);
    }

    // 导入入口: 分享链接逐行 / http(s) 订阅拉取 / 整段 base64 订阅内容。
    // 订阅拉取走 routesFor 回退 (普通模式本机 SOCKS -> 直连 ->
    // 镜像; 集成模式跳过 SOCKS), 异步执行。
    private void importFromText(String text) {
        List<String> lines = new ArrayList<>();
        List<String> subUrls = new ArrayList<>();
        String trimmed = text.trim();
        if (!trimmed.contains("://")) {
            // 整段 base64 订阅内容
            try {
                String decoded = b64Decode(trimmed);
                if (decoded.contains("://")) trimmed = decoded;
            } catch (Exception ignored) {}
        }
        // 终端/聊天复制长链接常被折行: 不以 scheme 开头的行是上一条
        // 链接的续行, 拼回去; 链接内空白一律去掉 (分享链接已编码,
        // 本就不含空白)。否则逐行解析全是无效碎片, 看着像全跳过。
        List<String> joined = new ArrayList<>();
        for (String line : trimmed.split("\\n")) {
            String l = line.replaceAll("\\s+", "");
            if (l.isEmpty()) continue;
            if (l.contains("://") || joined.isEmpty()) {
                joined.add(l);
            } else {
                int last = joined.size() - 1;
                joined.set(last, joined.get(last) + l);
            }
        }
        for (String l : joined) {
            if (l.startsWith("http://") || l.startsWith("https://")) {
                subUrls.add(l);
            } else {
                lines.add(l);
            }
        }
        if (subUrls.isEmpty()) {
            finishImport(lines, new ArrayList<>(), lines.size() == 1);
            return;
        }
        toast("拉取订阅中…(" + downloadRouteHint() + ")");
        new Thread(() -> {
          try (UpdateSession sess = acquireUpdateSocks()) {
            List<String> all = new ArrayList<>(lines);
            List<String> errors = new ArrayList<>();
            for (String u : subUrls) {
                try {
                    String body = httpGet(u, sess.port).trim();
                    if (!body.contains("://")) {
                        try {
                            String decoded = b64Decode(body);
                            if (decoded.contains("://")) body = decoded;
                        } catch (Exception ignored) {}
                    }
                    if (body.contains("proxies:") && !body.contains("://")) {
                        throw new Exception("订阅是 Clash YAML 格式, "
                                + "本 App 只认 base64/分享链接订阅");
                    }
                    int added = 0;
                    for (String line : body.split("\\n")) {
                        String l = line.trim();
                        if (!l.isEmpty()) { all.add(l); added++; }
                    }
                    if (added == 0) throw new Exception("订阅内容为空");
                } catch (Exception e) {
                    errors.add("订阅拉取失败: " + e.getMessage());
                }
            }
            runOnUiThread(() -> finishImport(all, errors, false));
          }
        }, "sub-import").start();
    }

    // manualSingle: 用户手动粘贴的单条链接, 导入后选中并生效;
    // 订阅/批量导入不劫持选中 (最小必改口径)。同服务器+密码的
    // 已有节点不再跳过: 用新链接覆盖更新 (高级参数 adv 以新链接
    // 为准), 否则改了 look/hop 重新导入永远不生效。
    // 导入先解析全部, 同 key 覆盖已有节点且参数有差异时
    // 先弹窗提示键名级 diff (脱敏不显示密码/地址值),
    // 确认才覆盖, 取消本次导入全部不生效、原参数保留。
    // 无差异直接覆盖不弹窗。
    private void finishImport(List<String> lines, List<String> preErrors,
                              boolean manualSingle) {
        List<JSONObject> parsed = new ArrayList<>();
        List<String> errors = new ArrayList<>(preErrors);
        for (String line : lines) {
            try {
                parsed.add(parseShareLink(line));
            } catch (Exception e) {
                errors.add(e.getMessage());
            }
        }
        // 已有节点按 key 索引 (重复时当前选中优先, 同 apply 口径)。
        Map<String, JSONObject> existing = new HashMap<>();
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject en = nodes.optJSONObject(i);
            if (en == null) continue;
            String k = nodeKey(en);
            if (!existing.containsKey(k) || i == nodeSel)
                existing.put(k, en);
        }
        // 同批同 key 以最后一条为准 (apply 顺序覆盖同口径)。
        Map<String, JSONObject> lastByKey =
                new java.util.LinkedHashMap<>();
        for (JSONObject n : parsed) lastByKey.put(nodeKey(n), n);
        StringBuilder diffText = new StringBuilder();
        int diffNodes = 0;
        for (Map.Entry<String, JSONObject> e : lastByKey.entrySet()) {
            JSONObject oldNode = existing.get(e.getKey());
            if (oldNode == null) continue;
            JSONObject n = e.getValue();
            List<String> diff = ImportPolicy.diffKeys(
                    nodeSnapshot(oldNode, null),
                    nodeSnapshot(n, effectiveImportRemark(oldNode, n)));
            if (diff.isEmpty()) continue;
            diffNodes++;
            if (diffNodes <= 8) {
                diffText.append("节点「")
                        .append(oldNode.optString("remark", "节点"))
                        .append("」覆盖已有节点:\n");
                for (String d : diff)
                    diffText.append("· ").append(d).append('\n');
            }
            // 日志只记键名级 diff (脱敏), 事后可查清了什么。
            LogBus.add("重导入覆盖 diff (键名级): "
                    + String.join("; ", diff));
        }
        if (diffNodes == 0) {
            applyImport(parsed, errors, manualSingle);
            return;
        }
        if (diffNodes > 8)
            diffText.append("…还有 ").append(diffNodes - 8)
                    .append(" 个节点有参数差异\n");
        diffText.append("\n确认后整节点覆盖 (仅保留备注/延迟); "
                + "取消则本次导入全部不生效, 原节点参数保留。");
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("重导入覆盖确认")
                .setMessage(diffText.toString())
                .setPositiveButton("覆盖导入", (d, w) ->
                        applyImport(parsed, errors, manualSingle))
                .setNegativeButton("取消", (d, w) -> {
                    toast("已取消导入, 原节点参数未改");
                    LogBus.add("重导入覆盖已取消, 原节点参数保留");
                })
                .show();
    }

    // 覆盖后实际备注: 用户改过的备注不被链接默认备注冲掉。
    private static String effectiveImportRemark(JSONObject oldNode,
                                                JSONObject n) {
        String oldRemark = oldNode.optString("remark", "");
        String newRemark = n.optString("remark", "");
        if (!oldRemark.isEmpty()
                && (newRemark.isEmpty()
                        || "tsubasa".equals(newRemark)
                        || newRemark.equals(
                                hostOf(n.optString("server", "")))))
            return oldRemark;
        return newRemark;
    }

    // 节点参数快照 (覆盖 diff 用): 键->值, diff 只输出键名
    // 不输出值 (脱敏)。开关用实际生效值, 缺失字段与显式
    // 默认值不算差异。
    private static Map<String, String> nodeSnapshot(JSONObject n,
                                                    String remark) {
        Map<String, String> m = new java.util.LinkedHashMap<>();
        m.put("remark", remark == null
                ? n.optString("remark", "") : remark);
        if ("tsubasa".equals(nodeType(n))) {
            m.put("fec", nodeFec(n) ? "开" : "关");
            m.put("obfs", nodeObfs(n) ? "开" : "关");
            m.put("cc", nodeCc(n) ? "开" : "关");
            m.put("streams", nodeStreams(n) ? "开" : "关");
            m.put("streamsUdp", nodeStreamsUdp(n) ? "开" : "关");
            m.put("hello", nodeHello(n) ? "开" : "关");
            m.put("pureV6", nodePureV6(n) ? "开" : "关");
            m.put("cutNet", nodeCutNet(n) ? "开" : "关");
            m.put("transport", effectiveTransport(n));
            m.put("tunAddr", nodeTunAddr(n));
            m.put("fecTarget", nodeFecTarget(n));
            m.put("also", nodeAlso(n));
        }
        String toml = n.optString("advToml", "");
        m.put("advMode", toml.trim().isEmpty() ? "form"
                : n.optString("advMode", "form"));
        JSONObject adv = nodeAdv(n);
        Iterator<String> ak = adv.keys();
        while (ak.hasNext()) {
            String k = ak.next();
            m.put("adv." + k, adv.optString(k, ""));
        }
        for (Map.Entry<String, String> e
                : tomlKeyValues(toml).entrySet())
            m.put("advToml." + e.getKey(), e.getValue());
        JSONObject params = nodeParams(n);
        Iterator<String> pk = params.keys();
        while (pk.hasNext()) {
            String k = pk.next();
            // via/密码同 key 判定已保证相同且敏感, 不进 diff。
            if ("via".equals(k) || "via-password".equals(k)
                    || "password".equals(k)) continue;
            m.put("params." + k, params.optString(k, ""));
        }
        return m;
    }

    // TOML 全键->解码值 (同键最后一遍为准), diff 快照用。
    private static Map<String, String> tomlKeyValues(String toml) {
        Map<String, String> out = new java.util.LinkedHashMap<>();
        if (toml == null || toml.trim().isEmpty()) return out;
        String section = "";
        int depth = 0;
        for (String raw : normalizeAdvToml(toml, false).split("\n")) {
            String line = raw.trim();
            if (depth > 0) { depth += tomlBracketDelta(line); continue; }
            if (line.isEmpty() || line.startsWith("#")) continue;
            String secName = tomlSectionName(line);
            if (secName != null) { section = secName; continue; }
            int eq = line.indexOf('=');
            if (eq < 0) continue;
            depth = Math.max(0, tomlBracketDelta(
                    line.substring(eq + 1)));
            String key = line.substring(0, eq).trim();
            String full = section.isEmpty() ? key : section + "." + key;
            String v = ViaGuard.decodeValue(line.substring(eq + 1));
            out.put(full, v == null ? line.substring(eq + 1).trim()
                    : v.trim());
        }
        return out;
    }

    private void applyImport(List<JSONObject> parsed,
                             List<String> errors,
                             boolean manualSingle) {
        int ok = 0;
        int updated = 0;
        int importedIdx = -1;
        boolean changedCurrent = false;
        // 先清存量重复 (同节点两种格式各导入过一次留下的):
        // 同 key 只留一个, 当前选中优先保留。
        {
            Map<String, Integer> seen = new HashMap<>();
            for (int i = 0; i < nodes.length(); i++) {
                JSONObject en = nodes.optJSONObject(i);
                if (en == null) continue;
                String k = nodeKey(en);
                Integer prev = seen.get(k);
                if (prev == null) {
                    seen.put(k, i);
                } else {
                    int drop = (i == nodeSel) ? prev : i;
                    int keep = (i == nodeSel) ? i : prev;
                    nodes.remove(drop);
                    if (drop < nodeSel) nodeSel--;
                    if (keep > drop) keep--;
                    seen.put(k, keep);
                    i--;
                }
            }
        }
        Map<String, Integer> existing = new HashMap<>();
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n != null) existing.put(nodeKey(n), i);
        }
        for (JSONObject n : parsed) {
            try {
                Integer dupIdx = existing.get(nodeKey(n));
                if (dupIdx != null) {
                    JSONObject oldNode = nodes.optJSONObject(dupIdx);
                    if (oldNode != null) {
                        if (oldNode.has("delayMs")) {
                            n.put("delayMs", oldNode.optLong("delayMs", -1));
                            n.put("delayAt", oldNode.optLong("delayAt", 0));
                        }
                        n.put("remark",
                                effectiveImportRemark(oldNode, n));
                    }
                    nodes.put(dupIdx.intValue(), n);
                    importedIdx = dupIdx;
                    if (dupIdx == nodeSel) changedCurrent = true;
                    updated++;
                    continue;
                }
                existing.put(nodeKey(n), nodes.length());
                nodes.put(n);
                importedIdx = nodes.length() - 1;
                ok++;
            } catch (Exception e) {
                errors.add(e.getMessage());
            }
        }
        boolean selectedImported = false;
        if (ok > 0 || updated > 0) {
            if (manualSingle && importedIdx >= 0) {
                selectedImported = nodeSel != importedIdx;
                nodeSel = importedIdx;
            } else if (nodeSel < 0 || nodeSel >= nodes.length()) {
                nodeSel = Math.max(0, nodes.length() - 1);
            }
            saveNodes();
            rebuildNodeList();
            refreshHome();
            // 更新的是当前节点或单链接切到新节点: 运行中自动重启
            // 让高级参数真正生效, 不用手动关开。
            if (changedCurrent || selectedImported)
                scheduleAutoRestart("导入更新节点");
        }
        StringBuilder msg = new StringBuilder();
        msg.append("导入成功 ").append(ok).append(" 个");
        if (updated > 0) msg.append(", 更新已有 ").append(updated)
                .append(" 个 (高级参数已覆盖)");
        if (manualSingle && importedIdx >= 0 && errors.isEmpty())
            msg.append(", 已选中生效");
        else if (ok > 0 && !manualSingle)
            msg.append(", 未切换当前节点");
        if (!errors.isEmpty()) {
            msg.append(", 失败 ").append(errors.size()).append(" 个:\n");
            for (int i = 0; i < Math.min(6, errors.size()); i++) {
                msg.append("· ").append(errors.get(i)).append("\n");
            }
            if (errors.size() > 6) {
                msg.append("…还有 ").append(errors.size() - 6).append(" 条");
            }
        }
        if (errors.isEmpty()) {
            toast(msg.toString());
        } else {
            new AlertDialog.Builder(this, dialogTheme())
                    .setTitle("导入结果")
                    .setMessage(msg.toString())
                    .setPositiveButton("知道了", null)
                    .show();
        }
        LogBus.add("导入节点: " + msg.toString().replace("\n", " "));
    }

    // 同一节点判定: 类型+服务器+密码+生效链密码。同地址同
    // 出口密码的直连/via (或不同链密码) 是不同节点, 不许
    // 互相覆盖; 官方/自定义格式导入同一节点仍覆盖更新。
    // 主机名大小写/尾点/IPv6 括号归一, 备注不参与判定。
    private static String nodeKey(JSONObject n) {
        String server = n.optString("server", "").trim();
        try {
            String[] hp = splitHostPort(server);
            String host = hp[0].trim().toLowerCase();
            if (host.startsWith("[") && host.endsWith("]"))
                host = host.substring(1, host.length() - 1);
            if (host.endsWith(".")) host = host.substring(
                    0, host.length() - 1);
            server = host + ":" + Integer.parseInt(hp[1].trim());
        } catch (Exception ignored) {
            server = server.toLowerCase();
        }
        return nodeType(n) + "|" + server + "|"
                + n.optString("password", "") + "|"
                + effectiveVia(n);
    }

    private static String paramsToText(JSONObject p) {
        StringBuilder sb = new StringBuilder();
        java.util.Iterator<String> keys = p.keys();
        while (keys.hasNext()) {
            String k = keys.next();
            if (sb.length() > 0) sb.append('&');
            try {
                sb.append(k).append('=').append(java.net.URLEncoder
                        .encode(p.optString(k, ""), "UTF-8")
                        .replace("+", "%20"));
            } catch (Exception e) {
                sb.append(k).append('=').append(p.optString(k, ""));
            }
        }
        return sb.toString();
    }

    // ---------- node export ----------

    private static String urlEncode(String s) {
        try {
            return java.net.URLEncoder.encode(s == null ? "" : s, "UTF-8")
                    .replace("+", "%20");
        } catch (Exception e) {
            return s == null ? "" : s;
        }
    }

    private static String b64Encode(String s) {
        return Base64.encodeToString(s.getBytes(StandardCharsets.UTF_8),
                Base64.NO_WRAP);
    }

    private static String queryText(JSONObject p, String... exclude) {
        java.util.Set<String> skip = new java.util.HashSet<>(
                java.util.Arrays.asList(exclude));
        StringBuilder sb = new StringBuilder();
        java.util.Iterator<String> keys = p.keys();
        while (keys.hasNext()) {
            String k = keys.next();
            if (skip.contains(k)) continue;
            if (sb.length() > 0) sb.append('&');
            sb.append(urlEncode(k)).append('=')
                    .append(urlEncode(p.optString(k, "")));
        }
        return sb.toString();
    }

    private static String hostPortText(String host, String port) {
        return host.contains(":") && !host.startsWith("[")
                ? "[" + host + "]:" + port : host + ":" + port;
    }

    // 导出用 adv_toml: 归一化 + 剥 via-password (链密码只
    // 经 via= 带生效值一份, 旧密码不随 adv_toml 泄露)。
    private static String exportAdvToml(JSONObject n, boolean lookOn) {
        String t = normalizeAdvToml(n.optString("advToml", ""), lookOn);
        return ViaGuard.stripTopKey(t, "via-password").trim();
    }

    private static String exportAdvMode(JSONObject n) {
        return "toml".equals(n.optString("advMode", "form"))
                ? "toml" : "both";
    }

    // 节点拼回分享链接。tsubasa 照 vless 式 host:port?query, 密码放 query 不放前面。
    private static String nodeToShareLink(JSONObject n) throws Exception {
        // 导出前统一校验: 存量 via+非 udp 节点不导出 (导出的
        // 链接自己再导入会被拒绝), 拦截并说明改 UDP。
        validateViaTransport(n);
        String type = nodeType(n);
        String[] hp = splitHostPort(n.optString("server", ""));
        String hostPort = hostPortText(hp[0], hp[1]);
        String cred = n.optString("password", "");
        String remark = n.optString("remark", "");
        String frag = remark.isEmpty() ? "" : "#" + urlEncode(remark);
        JSONObject p = nodeParams(n);
        switch (type) {
            case "tsubasa": {
                StringBuilder sb = new StringBuilder("tsubasa://")
                        .append(hostPort)
                        .append("?password=").append(urlEncode(cred))
                        .append("&fec=").append(nodeFec(n) ? "1" : "0")
                        .append("&obfs=").append(nodeObfs(n) ? "1" : "0")
                        .append("&cc=").append(nodeCc(n) ? "1" : "0")
                        .append("&streams=").append(nodeStreams(n) ? "1" : "0")
                        .append("&streams_udp=")
                        .append(nodeStreamsUdp(n) ? "1" : "0")
                        .append("&transport=").append(nodeTransport(n));
                if (!nodeAlso(n).isEmpty())
                    sb.append("&also=")
                            .append(urlEncode(nodeAlso(n)));
                if (nodeHello(n)) sb.append("&hello=browser");
                if (nodePureV6(n)) sb.append("&x-pure-v6=1");
                if (nodeCutNet(n)) sb.append("&x-cut-net=1");
                if (!nodeFecTarget(n).isEmpty())
                    sb.append("&x-fec-target=")
                            .append(urlEncode(nodeFecTarget(n)));
                // 自定义隧道地址导出带回 (3848: 分享链接以前
                // 丢 tunAddr, 再导入回默认 10.9.0.2)。
                String outTunAddr = n.optString("tunAddr", "").trim();
                if (!outTunAddr.isEmpty()
                        && !"10.9.0.2".equals(outTunAddr))
                    sb.append("&ip=")
                            .append(urlEncode(outTunAddr));
                // 生效链密码保真只带一份。
                if (!effectiveVia(n).isEmpty())
                    sb.append("&via=")
                            .append(urlEncode(effectiveVia(n)));
                JSONObject advOut = new JSONObject(nodeAdv(n).toString());
                advOut.remove("via-password");
                advOut.remove("streams.http3");
                // 开关字段存在时 adv 两键已被开关覆盖, 导出
                // 不带旧值防再导入打架 (x-cut-net 带开关)。
                if (n.has("cutNet")) {
                    advOut.remove("renew-flows");
                    advOut.remove("knock");
                }
                for (String dead : new String[]{"tcp-sni",
                        "tcp-insecure", "cc.compete", "failover",
                        "diag", "sni", "transport"})
                    advOut.remove(dead);
                // 粘贴优先: 导出 look/look-name 按实际生效值。
                String outLook = advTomlMode(n) ? advTomlTopValue(
                        n.optString("advToml", ""), "look") : "";
                if (outLook.isEmpty())
                    outLook = advOut.optString("look", "").trim();
                String outLookName = advTomlMode(n) ? advTomlTopValue(
                        n.optString("advToml", ""), "look-name") : "";
                if (outLookName.isEmpty())
                    outLookName = advOut.optString("look-name", "").trim();
                advOut.remove("look");
                advOut.remove("look-name");
                if (!outLook.isEmpty() && !"none".equals(outLook)) {
                    sb.append("&look=").append(urlEncode(outLook));
                    // look 关时保留的 look-name 不导出 sni。
                    if (!outLookName.isEmpty())
                        sb.append("&sni=").append(urlEncode(outLookName));
                }
                if (advOut.length() > 0)
                    sb.append("&adv=").append(urlEncode(advOut.toString()));
                String expToml = exportAdvToml(n,
                        !outLook.isEmpty() && !"none".equals(outLook));
                if (!expToml.isEmpty())
                    sb.append("&adv_mode=")
                            .append(urlEncode(exportAdvMode(n)))
                            .append("&adv_toml=")
                            .append(urlEncode(expToml));
                String extra = queryText(p, "password", "fec", "obfs",
                        "cc", "streams", "streams_udp", "reject_quic",
                        "transport",
                        "x-fec-target", "fec-target", "x-tun-addr", "via", "also",
                        "hello", "via-password", "x-pure-v6", "x-cut-net",
                        "adv", "adv_mode", "adv_toml", "look", "sni");
                if (!extra.isEmpty()) sb.append('&').append(extra);
                return sb.append(frag).toString();
            }
            case "vless":
            case "trojan": {
                String q = queryText(p, "via", "via-password");
                return type + "://" + urlEncode(cred) + "@" + hostPort
                        + (q.isEmpty() ? "" : "?" + q) + frag;
            }
            case "ss": {
                String method = param(p, "method");
                if (method.isEmpty()) {
                    throw new Exception("Shadowsocks 缺加密方式");
                }
                String q = queryText(p, "method", "via",
                        "via-password");
                return "ss://" + b64Encode(method + ":" + cred) + "@"
                        + hostPort + (q.isEmpty() ? "" : "?" + q) + frag;
            }
            case "socks": {
                String q = queryText(p, "via", "via-password");
                String userinfo = cred.isEmpty() ? ""
                        : b64Encode(cred) + "@";
                return "socks://" + userinfo + hostPort
                        + (q.isEmpty() ? "" : "?" + q) + frag;
            }
            case "vmess": {
                JSONObject o = new JSONObject();
                o.put("v", "2");
                o.put("ps", remark);
                o.put("add", hp[0]);
                try {
                    o.put("port", Integer.parseInt(hp[1]));
                } catch (Exception e) {
                    o.put("port", hp[1]);
                }
                o.put("id", cred);
                String aid = param(p, "aid", "alterId");
                try {
                    o.put("aid", Integer.parseInt(aid.isEmpty() ? "0" : aid));
                } catch (Exception e) {
                    o.put("aid", aid);
                }
                String scy = param(p, "scy", "cipher");
                o.put("scy", scy.isEmpty() ? "auto" : scy);
                o.put("net", normalizedNetwork(p));
                String htype = param(p, "headerType");
                o.put("type", htype.isEmpty() ? "none" : htype);
                o.put("host", param(p, "host"));
                o.put("path", param(p, "path"));
                o.put("tls", "tls".equals(normalizedSecurity(p, "vmess"))
                        ? "tls" : "");
                o.put("sni", param(p, "sni", "serverName", "peer"));
                o.put("alpn", param(p, "alpn"));
                o.put("fp", param(p, "fp", "fingerprint"));
                if ("1".equals(param(p, "insecure"))) {
                    o.put("allowInsecure", true);
                }
                java.util.Set<String> used = new java.util.HashSet<>(
                        java.util.Arrays.asList("via", "via-password",
                                "type", "network", "headerType",
                                "host", "path", "security", "sni", "serverName",
                                "peer", "alpn", "fp", "fingerprint", "aid",
                                "alterId", "scy", "cipher", "insecure"));
                java.util.Iterator<String> keys = p.keys();
                while (keys.hasNext()) {
                    String k = keys.next();
                    if (!used.contains(k) && !o.has(k)) {
                        o.put(k, p.optString(k, ""));
                    }
                }
                return "vmess://" + b64Encode(o.toString());
            }
            default:
                throw new Exception("不支持的节点类型: " + type);
        }
    }

    // 官方格式导出: tsubasa://密码@host:port?transport=&obfs=tls
    // &sni=&look=&via=#备注 (subscribe.go URI), 官方客户端可直接
    // 导入。官方没有的自有参 (fec/cc/streams/auto/adv/adv_toml)
    // 作扩展参附在后面, 官方忽略未知参, 咱们导入恢复不丢。
    private static String nodeToOfficialLink(JSONObject n)
            throws Exception {
        // 同 nodeToShareLink: via+非 udp 存量节点导出拦截说明。
        validateViaTransport(n);
        if (!"tsubasa".equals(nodeType(n))) return nodeToShareLink(n);
        String[] hp = splitHostPort(n.optString("server", ""));
        String hostPort = hostPortText(hp[0], hp[1]);
        String cred = n.optString("password", "");
        String remark = n.optString("remark", "");
        String frag = remark.isEmpty() ? "" : "#" + urlEncode(remark);
        JSONObject params = nodeParams(n);
        java.util.List<String> q = new ArrayList<>();
        if (!"udp".equals(effectiveTransport(n)))
            q.add("transport=" + urlEncode(effectiveTransport(n)));
        String look = nodeLook(n).trim().toLowerCase();
        boolean lookOn = !look.isEmpty() && !"none".equals(look);
        JSONObject advOut = new JSONObject(nodeAdv(n).toString());
        if (lookOn) {
            q.add("look=" + urlEncode(look));
            String ln = nodeLookName(n).trim();
            if (!ln.isEmpty()) q.add("sni=" + urlEncode(ln));
        } else if (nodeObfs(n)) {
            String prefix = advTomlMode(n) ? advTomlTopValue(
                    n.optString("advToml", ""), "obfs.prefix") : "";
            if (prefix.isEmpty())
                prefix = advOut.optString("obfs.prefix", "").trim();
            if (prefix.isEmpty()) prefix = "tls";
            q.add("obfs=" + urlEncode(prefix.toLowerCase()));
        }
        String via = effectiveVia(n);
        if (!via.isEmpty()) q.add("via=" + urlEncode(via));
        if (!nodeAlso(n).isEmpty())
            q.add("also=" + urlEncode(nodeAlso(n)));
        if (lookOn && nodeHello(n)) q.add("hello=browser");
        if (nodePureV6(n)) q.add("x-pure-v6=1");
        if (nodeCutNet(n)) q.add("x-cut-net=1");
        // 以下扩展参官方忽略, 咱们导入恢复。
        if (!nodeFec(n)) q.add("fec=0");
        if (nodeCc(n)) q.add("cc=1");
        if (!nodeStreams(n)) q.add("streams=0");
        if (nodeStreamsUdp(n)) q.add("streams_udp=1");
        String tunAddr = n.optString("tunAddr", "").trim();
        if (!tunAddr.isEmpty() && !"10.9.0.2".equals(tunAddr))
            q.add("ip=" + urlEncode(tunAddr));
        if (!nodeFecTarget(n).isEmpty())
            q.add("x-fec-target=" + urlEncode(nodeFecTarget(n)));
        advOut.remove("look");
        advOut.remove("look-name");
        advOut.remove("obfs.prefix");
        advOut.remove("via-password");
        advOut.remove("streams.http3");
        if (n.has("cutNet")) {
            advOut.remove("renew-flows");
            advOut.remove("knock");
        }
        for (String dead : new String[]{"tcp-sni", "tcp-insecure",
                "cc.compete", "failover", "diag", "sni",
                "transport"})
            advOut.remove(dead);
        if (advOut.length() > 0)
            q.add("adv=" + urlEncode(advOut.toString()));
        String expToml2 = exportAdvToml(n, lookOn);
        if (!expToml2.isEmpty()) {
            q.add("adv_mode=" + urlEncode(exportAdvMode(n)));
            q.add("adv_toml=" + urlEncode(expToml2));
        }
        String extra = queryText(params, "password", "fec", "obfs",
                "cc", "streams", "streams_udp", "reject_quic",
                "transport", "x-transport",
                "x-tun-addr", "x-fec-target", "fec-target",
                "adv", "adv_mode", "adv_toml", "look", "sni", "via",
                "also", "hello", "via-password", "x-pure-v6", "x-cut-net");
        if (!extra.isEmpty()) q.add(extra);
        return "tsubasa://"
                + (cred.isEmpty() ? "" : urlEncode(cred) + "@")
                + hostPort
                + (q.isEmpty() ? "" : "?" + String.join("&", q))
                + frag;
    }

    private void copyToClipboard(String label, String text) {
        ClipboardManager cm = (ClipboardManager)
                getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm != null) {
            cm.setPrimaryClip(ClipData.newPlainText(label, text));
        }
    }

    // 复制链接不弹窗选格式, 直接复制官方格式 (普通节点为其
    // 标准链接); 自定义格式只在导出全部节点时可选。
    private void copyNodeLink(JSONObject n) {
        try {
            copyToClipboard("tsuxray-node", nodeToOfficialLink(n));
            toast("已复制官方格式链接: " + n.optString("remark", ""));
        } catch (Exception e) {
            toast("导出失败: " + e.getMessage());
        }
    }

    private void exportAllNodes() {
        if (nodes.length() == 0) {
            toast("暂无节点可导出");
            return;
        }
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("导出全部节点格式")
                .setItems(new String[]{"官方格式 (官方客户端可导入)",
                        "自定义格式 (咱们的旧格式)"},
                        (d, w) -> doExportAllNodes(w == 0))
                .show();
    }

    private void doExportAllNodes(boolean official) {
        StringBuilder sb = new StringBuilder();
        int ok = 0;
        int fail = 0;
        String firstFail = "";
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n == null) continue;
            try {
                String link = official ? nodeToOfficialLink(n)
                        : nodeToShareLink(n);
                if (sb.length() > 0) sb.append('\n');
                sb.append(link);
                ok++;
            } catch (Exception e) {
                fail++;
                if (firstFail.isEmpty())
                    firstFail = n.optString("remark", "节点" + (i + 1))
                            + ": " + e.getMessage();
                LogBus.add("导出跳过节点 " + n.optString("remark", "")
                        + ": " + e.getMessage());
            }
        }
        if (ok == 0) {
            toast("导出失败, 没有可导出的节点"
                    + (firstFail.isEmpty() ? "" : " (" + firstFail + ")"));
            return;
        }
        copyToClipboard("tsuxray-nodes", sb.toString());
        toast("已复制 " + ok + " 个节点链接"
                + (fail > 0 ? ", " + fail + " 个失败 (" + firstFail + ")"
                        : ""));
    }

    // ---------- core management ----------

    private File coresDir() {
        File dir = new File(getFilesDir(), "cores");
        if (!dir.exists()) dir.mkdirs();
        return dir;
    }

    // 旧版单文件 cores/xray 迁移成按版本存 cores/xray-<ver> 并设为当前使用。
    private void migrateLegacyCore() {
        try {
            File legacy = new File(getFilesDir(), "cores/xray");
            if (legacy.exists()) {
                String ver = prefs.getString("xrayDlVersion", "custom");
                if (ver == null || ver.isEmpty()) ver = "custom";
                File dest = new File(coresDir(), "xray-" + sanitizeName(ver));
                if (!dest.exists()) legacy.renameTo(dest);
                else legacy.delete();
                if (!prefs.contains("xraySelected")) {
                    prefs.edit().putString("xraySelected", sanitizeName(ver)).apply();
                }
                prefs.edit().remove("xrayDlVersion").apply();
            }
        } catch (Exception ignored) {
        }
    }

    private static String sanitizeName(String s) {
        String n = s.trim().replaceAll("[^A-Za-z0-9._-]", "-");
        while (n.startsWith(".")) n = n.substring(1);
        return n.isEmpty() ? "custom" : n;
    }

    private String xraySelected() {
        return prefs.getString("xraySelected", "builtin");
    }

    private String yamabikoSelected() {
        return prefs.getString("yamabikoSelected", "builtin");
    }

    // TUN 集成核心 (.so) 独立选版, 与 SOCKS 的 yamabikoSelected 互不带动。
    private String gojniSelected() { return "builtin"; }

    // 下载核心能力门控: 选中的下载核心不具备新能力 (缺
    // android.mode/control-token, 见 CoreCapability) 就强制切回
    // 内置: prefs 落盘 builtin (commit, 开机恢复/CoreService
    // 读到的也是新值), 日志+toast 只说已自动切换至内置核心,
    // 旧入口文件直接删除。
    // 返回门控后的有效选中。已是 builtin/具备能力时无副作用,
    // 各生效点 (启动/连接前/写配置前/列表/设置刷新) 可反复调。
    private String enforceGojniCapability(String where, boolean notify) {
        String sel = prefs.getString("gojniSelected", "builtin");
        if (sel != null && !"builtin".equals(sel)) {
            prefs.edit().putString("gojniSelected", "builtin").commit();
            LogBus.add("隧道核心只用内置，忽略已下载核心选择 " + sel
                    + " [" + where + "]");
            if (notify) toast("隧道核心只用内置");
        }
        return "builtin";
    }

    private static String coreKindLabel(String kind) {
        if ("xray".equals(kind)) return "Xray";
        if ("gojni".equals(kind)) return "TUN 集成";
        return "SOCKS 隧道";
    }

    private void refreshVersions() {
        if (versionView == null || settingsEditing()) return;
        enforceGojniCapability("设置页刷新", false);
        String xs = xraySelected();
        String tunLine = "TUN 集成核心 内置 (" + VER_TSUBASA + ")";
        String xrayLine;
        if ("builtin".equals(xs)) {
            xrayLine = "Xray " + VER_XRAY_BUILTIN + " (内置)";
        } else if (xs.matches("v\\d+.*")) {
            xrayLine = "Xray " + xs + " (下载版)";
        } else {
            xrayLine = "Xray " + xs + " (自定义/导入版)";
        }
        versionView.setText("TsuXray App " + currentVersionName() + "\n"
                + tunLine + "\n"
                + xrayLine + "\n" + VER_HEV);
        if (yamaEntrySub != null) {
            yamaEntrySub.setText("内置 " + VER_TSUBASA + " · 只用内置");
        }
        if (xrayEntrySub != null) {
            xrayEntrySub.setText(coreEntrySub(
                    "builtin".equals(xs) ? "内置 " + VER_XRAY_BUILTIN : xs,
                    latestUnusedCore("xray", xs)));
        }
    }

    // 设置页核心入口小字行: 当前用的 + 切换/更新; 有已下载未用的改报未切换。
    private static String coreEntrySub(String current, String unused) {
        if (unused != null) return "当前 " + current + " · 已下载 "
                + unused + " 未切换";
        return "当前 " + current + " · 切换/更新";
    }

    // 本地已下载但当前没在用的核心里最近修改的一个, 没有返回 null。
    private String latestUnusedCore(String kind, String selected) {
        String best = null;
        long bestAt = -1;
        for (String name : localCoreNames(kind)) {
            if (name.equals(selected)) continue;
            if ("xray".equals(kind) && name.equals(VER_XRAY_BUILTIN)) continue;
            long at = new File(coresDir(), kind + "-" + name).lastModified();
            if (at > bestAt) { bestAt = at; best = name; }
        }
        return best;
    }

    // GitHub 直连常被墙: 先走本机 SOCKS (普通模式核心运行时),
    // 再直连, 最后试镜像前缀。集成模式无 SOCKS 监听且本 App
    // 被排除在 TUN 外, 跳过 SOCKS 线路只走直连/镜像。
    private static class Route {
        final String name;
        final String url;
        final Proxy proxy; // null = 直连

        Route(String name, String url, Proxy proxy) {
            this.name = name;
            this.url = url;
            this.proxy = proxy;
        }
    }

    private int socksPort() {
        try {
            String s = portInput != null
                    ? portInput.getText().toString().trim()
                    : prefs.getString("port", "1080");
            int p = Integer.parseInt(s);
            if (p > 0 && p < 65536) return p;
        } catch (Exception ignored) {
        }
        return 1080;
    }

    // 更新流量全走临时 SOCKS: 集成模式连接时经 control 临时开
    // SOCKS 入口走隧道 (本 App 被排除在 TUN 外, 直连 GitHub 被墙),
    // 用完关; 普通模式已有本机 SOCKS 入站直接用; 未连接返回
    // port=-1, 线路回退镜像/直连。引用计数在核心侧, 并发更新
    // 共用一个监听, 最后一个关。
    private static class UpdateSession implements AutoCloseable {
        int port = -1;
        boolean temp = false;
        String lease = "";
        MainActivity owner;
        @Override public void close() {
            if (temp && owner != null) owner.releaseUpdateSocks(lease);
            temp = false;
        }
    }


    // 313.33 control-plane authorization: at a TCP address/port only
    // lookable GETs answer (/status polling unaffected); driving POSTs
    // such as /update-socks/* answer only on the unix socket file
    // beside the configuration. TunService tells the core the real
    // config path in the files dir (Mobile.setConfigPath), so the
    // socket is config.sock / config-next.sock there, matching
    // runtimeConfigFile. With a control token set there is no TCP
    // fallback for POSTs (shared loopback; the core refuses them
    // there anyway); without one (older core) TCP remains.
    private String controlPost(String path) throws Exception {
        String token = prefs.getString("runtimeControlToken", "");
        try {
            LocalSocket sock = new LocalSocket();
            try {
                String cfgName = prefs.getString(
                        "runtimeConfigFile", "config.toml");
                String sockName = (cfgName != null
                        && cfgName.endsWith(".toml")
                        ? cfgName.substring(0, cfgName.length() - 5)
                        : "config") + ".sock";
                sock.connect(new LocalSocketAddress(
                        new java.io.File(getFilesDir(), sockName)
                                .getAbsolutePath(),
                        LocalSocketAddress.Namespace.FILESYSTEM));
                sock.setSoTimeout(3000);
                StringBuilder req = new StringBuilder();
                req.append("POST ").append(path)
                        .append(" HTTP/1.1\r\nHost: localhost\r\n")
                        .append("Content-Length: 0\r\n")
                        .append("Connection: close\r\n");
                if (token != null && token.matches("[0-9a-f]{32}"))
                    req.append("Authorization: Bearer ")
                            .append(token).append("\r\n");
                req.append("\r\n");
                sock.getOutputStream().write(
                        req.toString().getBytes(StandardCharsets.UTF_8));
                sock.getOutputStream().flush();
                java.io.ByteArrayOutputStream buf =
                        new java.io.ByteArrayOutputStream();
                byte[] chunk = new byte[4096];
                int n;
                while ((n = sock.getInputStream().read(chunk)) > 0)
                    buf.write(chunk, 0, n);
                String resp = buf.toString("UTF-8");
                int sp = resp.indexOf(' ');
                int code = sp > 0 ? Integer.parseInt(
                        resp.substring(sp + 1, sp + 4)) : -1;
                if (code < 200 || code >= 300)
                    throw new Exception("HTTP " + code + " (unix control)");
                int body = resp.indexOf("\r\n\r\n");
                return body >= 0 ? resp.substring(body + 4) : "";
            } finally {
                try { sock.close(); } catch (Exception ignored) {}
            }
        } catch (Exception unixErr) {
            if (token != null && token.matches("[0-9a-f]{32}"))
                throw new Exception("unix control failed, no TCP "
                        + "fallback with token: " + errText(unixErr));
            int controlPort = prefs.getInt("runtimeControlPort", -1);
            HttpURLConnection c = controlConn(controlPort, path);
            c.setRequestMethod("POST");
            c.setConnectTimeout(3000);
            c.setReadTimeout(3000);
            c.setUseCaches(false);
            int code = c.getResponseCode();
            if (code < 200 || code >= 300)
                throw new Exception("HTTP " + code
                        + " (unix: " + errText(unixErr) + ")");
            StringBuilder sb = new StringBuilder();
            try (BufferedReader br = new BufferedReader(
                    new InputStreamReader(c.getInputStream(),
                            StandardCharsets.UTF_8))) {
                String line;
                while ((line = br.readLine()) != null) sb.append(line);
            }
            return sb.toString();
        }
    }

    private UpdateSession acquireUpdateSocks() {
        UpdateSession sess = new UpdateSession();
        sess.owner = this;
        if (!CoreService.running) return sess;
        if (!runningIntegrated()) {
            sess.port = socksPort();
            return sess;
        }
        // lease nonce (3855): start 成功但响应丢失时凭 nonce
        // stop 只释放自己那一份引用, 不漏引用也不误关别人。
        sess.lease = java.util.UUID.randomUUID().toString();
        try {
            String body = controlPost(
                    "/update-socks/start?lease=" + sess.lease);
            sess.port = new JSONObject(body).optInt("port", -1);
            if (sess.port <= 0) throw new Exception("核心未返回端口");
            sess.temp = true;
            LogBus.add("更新临时 SOCKS 已开 127.0.0.1:" + sess.port
                    + " (走隧道, 用完关)");
        } catch (Exception e) {
            sess.port = -1;
            releaseUpdateSocks(sess.lease); // 响应丢失不漏引用
            LogBus.add("更新临时 SOCKS 开失败, 回退镜像/直连: "
                    + errText(e));
        }
        return sess;
    }

    private void releaseUpdateSocks(String lease) {
        try {
            controlPost("/update-socks/stop?lease=" + lease);
            LogBus.add("更新临时 SOCKS 已关");
        } catch (Exception ignored) {
        }
    }

    private String downloadRouteHint() {
        if (runningIntegrated()) return "临时 SOCKS 走隧道";
        return CoreService.running
                ? "走本机 SOCKS 代理"
                : "未连接, 直连/镜像";
    }

    private List<Route> routesFor(String url, int sessionPort) {
        List<Route> routes = new ArrayList<>();
        if (sessionPort > 0) {
            Proxy socks = new Proxy(Proxy.Type.SOCKS,
                    new InetSocketAddress("127.0.0.1", sessionPort));
            routes.add(new Route(runningIntegrated()
                    ? "临时SOCKS隧道" : "SOCKS代理", url, socks));
        }
        boolean github = url.startsWith("https://github.com/")
                || url.startsWith("https://api.github.com/")
                || url.startsWith("https://raw.githubusercontent.com/");
        // 线路顺序统一: 隧道 (临时 SOCKS) > 直连 > 镜像。镜像是
        // 第三方, 只作最后兜底 (其来源的 digest 未独立验证, 下载
        // 完成日志/状态会标注)。直连被墙时靠 connectTimeoutFor
        // 给 GitHub 直连短连接超时快速落镜像, 不串行干等。
        // mirror.ghproxy.com 已失效, 不再浪费一轮超时。
        routes.add(new Route("直连", url, null));
        if (github) {
            routes.add(new Route("镜像gh-proxy",
                    "https://gh-proxy.com/" + url, null));
        }
        return routes;
    }

    private static String errText(Throwable e) {
        String m = e.getMessage();
        return e.getClass().getSimpleName()
                + (m == null || m.isEmpty() ? "" : ": " + m);
    }

    // 打开连接并校验 HTTP 状态码, 非 2xx 抛带状态码的异常。
    private HttpURLConnection openRoute(Route r, int connectMs, int readMs,
                                        boolean githubApi) throws Exception {
        HttpURLConnection c = (HttpURLConnection) (r.proxy != null
                ? new URL(r.url).openConnection(r.proxy)
                : new URL(r.url).openConnection());
        c.setConnectTimeout(connectMs);
        c.setReadTimeout(readMs);
        c.setInstanceFollowRedirects(true);
        // 禁缓存: GitHub API/镜像都可能回旧列表 (max-age/镜像缓存),
        // 拉版本列表必须拿最新 release。
        c.setUseCaches(false);
        c.setRequestProperty("Cache-Control", "no-cache");
        c.setRequestProperty("Pragma", "no-cache");
        c.setRequestProperty("User-Agent", "TsuXray");
        if (githubApi) {
            c.setRequestProperty("Accept", "application/vnd.github+json");
        }
        int code = c.getResponseCode();
        if (code < 200 || code >= 300) {
            c.disconnect();
            throw new Exception("HTTP " + code);
        }
        return c;
    }

    // GitHub 直连被墙时连接常挂到超时才失败: 直连线路连接超时
    // 压到 3 秒快速落镜像; 隧道/镜像/自定义站保持原超时。
    private static int connectTimeoutFor(Route r, String url, int defMs) {
        if ("直连".equals(r.name)
                && (url.startsWith("https://github.com/")
                        || url.startsWith("https://api.github.com/"))) {
            return Math.min(defMs, 3000);
        }
        return defMs;
    }

    private String httpGet(String url, int sessionPort) throws Exception {
        return httpGet(url, null, sessionPort);
    }

    // onRoute: 每试一条线路回调一次 (界面显示进度, 不再像没反应)。
    private String httpGet(String url,
                           java.util.function.Consumer<String> onRoute,
                           int sessionPort)
            throws Exception {
        StringBuilder errors = new StringBuilder();
        for (Route r : routesFor(url, sessionPort)) {
            try {
                if (onRoute != null) onRoute.accept(r.name);
                HttpURLConnection c = openRoute(r,
                        connectTimeoutFor(r, url, 5000), 8000, true);
                StringBuilder sb = new StringBuilder();
                try (BufferedReader br = new BufferedReader(new InputStreamReader(
                        c.getInputStream(), StandardCharsets.UTF_8))) {
                    String line;
                    // 保留换行: 明文多行订阅靠换行逐条切分, 拼掉换行
                    // 会把多条链接粘成一条; base64 订阅解码不受影响,
                    // JSON 解析也不受影响。
                    while ((line = br.readLine()) != null) {
                        sb.append(line).append('\n');
                    }
                }
                if (sb.length() == 0) throw new Exception("空响应");
                return sb.toString();
            } catch (Exception e) {
                if (errors.length() > 0) errors.append("; ");
                errors.append(r.name).append(" ").append(errText(e));
            }
        }
        throw new Exception(errors.toString());
    }

    // 界面只显示简短原因, 完整多线路错误进日志, 避免刷屏。
    private static String shortErr(Throwable e) {
        String m = errText(e);
        int http = m.indexOf("HTTP ");
        if (http >= 0 && http + 8 <= m.length()) {
            return m.substring(http, http + 8).trim();
        }
        if (m.contains("SocketTimeoutException")
                || m.contains("timed out") || m.contains("timeout")) {
            return "超时";
        }
        if (m.contains("UnknownHostException")) return "DNS 失败";
        if (m.contains("ConnectException")) return "连接失败";
        if (m.contains("SSL")) return "TLS 失败";
        return "网络错误";
    }

    private String latestTag(String repo, int sessionPort) {
        try {
            // releases/latest 排除 prerelease (tsubasa 只有 rc 版会 404),
            // 改取 releases 列表第一个 (含 prerelease); 无 release 再查 tags。
            JSONArray rels = new JSONArray(httpGet(
                    "https://api.github.com/repos/" + repo
                            + "/releases?per_page=5", sessionPort));
            for (int i = 0; i < rels.length(); i++) {
                JSONObject o = rels.optJSONObject(i);
                if (o == null) continue;
                String tag = o.optString("tag_name", "");
                if (!tag.isEmpty()) return tag;
            }
            JSONArray tags = new JSONArray(httpGet(
                    "https://api.github.com/repos/" + repo
                            + "/tags?per_page=1", sessionPort));
            for (int i = 0; i < tags.length(); i++) {
                JSONObject o = tags.optJSONObject(i);
                if (o == null) continue;
                String name = o.optString("name", "");
                if (!name.isEmpty()) return name;
            }
            return "无 release";
        } catch (Exception e) {
            LogBus.add("检查更新查询 " + repo + " 失败: " + errText(e));
            return "查询失败(" + shortErr(e) + ")";
        }
    }

    private void checkUpdates() {
        updateView.setText("检查中…(" + downloadRouteHint() + ")");
        new Thread(() -> {
          try (UpdateSession sess = acquireUpdateSocks()) {
            AppRelease app = fetchAppRelease(sess.port);
            String xray = latestTag("XTLS/Xray-core", sess.port);
            String hev = latestTag("heiher/hev-socks5-tunnel", sess.port);
            String xrayNote = (xray.startsWith("查询失败")
                    || xray.equals("无 release")) ? ""
                    : (xray.equals(VER_XRAY_BUILTIN) ? ", 已最新" : ", 可在 Xray 核心页下载 (自动切换)");
            String appLine;
            int cmp = app == null ? 0
                    : compareVersion(app.tag, currentVersionName());
            if (app == null) {
                appLine = "App 当前版 " + currentVersionName() + ", 最新版查询失败";
            } else if (cmp > 0) {
                appLine = "App 当前版 " + currentVersionName() + ", 最新版 "
                        + app.tag + " (有更新)";
            } else if (cmp < 0) {
                appLine = "App 当前版 " + currentVersionName() + ", 已发布最新版 "
                        + app.tag + " (当前比已发布版新, 未发布)";
            } else {
                appLine = "App 当前版 " + currentVersionName() + ", 最新版 "
                        + app.tag + " (已最新)";
            }
            String msg = appLine
                    + "\n隧道核心 内置 " + VER_TSUBASA + " (只用内置，随 App 更新)"
                    + "\nXray " + xray + " (内置 " + VER_XRAY_BUILTIN
                    + xrayNote + ")"
                    + "\nhev " + hev + " (JNI 库, 随 App 更新)";
            runOnUiThread(() -> {
                updateView.setText(msg);
                // 手动检查不受 24 小时节流和「不再提示此版本」限制。
                if (app != null
                        && compareVersion(app.tag, currentVersionName()) > 0) {
                    showAppUpdateDialog(app);
                }
            });
          }
        }, "check-update").start();
    }

    // ---------- App 本身更新 (bigcow666/tsuxray releases) ----------

    private static class AppRelease {
        String tag, body, htmlUrl, apkUrl;
    }

    private String currentVersionName() {
        try {
            String v = getPackageManager()
                    .getPackageInfo(getPackageName(), 0).versionName;
            return v == null ? "0" : v;
        } catch (Exception e) {
            return "0";
        }
    }

    // 语义版本比较: 去 v 前缀, 按 . 分段比数字, 后缀 (-rc 等) 忽略。
    private static int compareVersion(String a, String b) {
        int[] x = versionParts(a), y = versionParts(b);
        for (int i = 0; i < Math.max(x.length, y.length); i++) {
            int xv = i < x.length ? x[i] : 0;
            int yv = i < y.length ? y[i] : 0;
            if (xv != yv) return xv < yv ? -1 : 1;
        }
        return 0;
    }

    private static int[] versionParts(String v) {
        if (v == null) return new int[0];
        String t = v.trim();
        if (t.startsWith("v") || t.startsWith("V")) t = t.substring(1);
        int cut = t.length();
        for (int i = 0; i < t.length(); i++) {
            char c = t.charAt(i);
            if (c == '-' || c == '+' || c == ' ') { cut = i; break; }
        }
        String[] parts = t.substring(0, cut).split("\\.");
        int[] out = new int[parts.length];
        for (int i = 0; i < parts.length; i++) {
            try { out[i] = Integer.parseInt(parts[i].trim()); }
            catch (Exception e) { out[i] = 0; }
        }
        return out;
    }

    private AppRelease fetchAppRelease(int sessionPort) {
        try {
            JSONObject o = new JSONObject(httpGet(
                    "https://api.github.com/repos/bigcow666/tsuxray/releases/latest",
                    sessionPort));
            AppRelease r = new AppRelease();
            r.tag = o.optString("tag_name", "");
            if (r.tag.isEmpty()) return null;
            r.body = o.optString("body", "");
            r.htmlUrl = o.optString("html_url",
                    "https://github.com/bigcow666/tsuxray/releases");
            JSONArray assets = o.optJSONArray("assets");
            if (assets != null) {
                for (int i = 0; i < assets.length(); i++) {
                    JSONObject a = assets.optJSONObject(i);
                    if (a == null) continue;
                    String name = a.optString("name", "");
                    if (!name.toLowerCase().endsWith(".apk")) continue;
                    // 优先 arm64 的 APK, 没有才用任意 APK。
                    if (r.apkUrl == null
                            || name.toLowerCase().contains("arm64")) {
                        r.apkUrl = a.optString("browser_download_url", "");
                        if (name.toLowerCase().contains("arm64")) break;
                    }
                }
            }
            return r;
        } catch (Exception e) {
            LogBus.add("App 更新检查失败: " + errText(e));
            return null;
        }
    }

    // 启动自动查一次, 24 小时节流, 失败静默。
    private void maybeAutoCheckAppUpdate() {
        long now = System.currentTimeMillis();
        long last = prefs.getLong("appUpdateLastCheck", 0);
        if (now - last < 24L * 3600 * 1000) return;
        prefs.edit().putLong("appUpdateLastCheck", now).apply();
        new Thread(() -> {
          try (UpdateSession sess = acquireUpdateSocks()) {
            AppRelease r = fetchAppRelease(sess.port);
            if (r == null) return;
            if (compareVersion(r.tag, currentVersionName()) <= 0) return;
            if (r.tag.equals(prefs.getString("appUpdateSkipped", ""))) return;
            runOnUiThread(() -> {
                if (!isFinishing()) showAppUpdateDialog(r);
            });
          }
        }, "app-update-check").start();
    }

    // 发版说明标记: body 含 [必须升级服务端] (或「必须升级服务端」
    // 字样) 时, 更新提示醒目警告须同步升服务端。普通版本不带标记。
    private static boolean needsServerUpgrade(String body) {
        return body != null && body.contains("必须升级服务端");
    }

    private void showAppUpdateDialog(AppRelease r) {
        String notes = r.body == null ? "" : r.body.trim();
        boolean serverUpgrade = needsServerUpgrade(notes);
        notes = notes.replace("[必须升级服务端]", "").trim();
        if (notes.length() > 600) notes = notes.substring(0, 600) + "…";
        String msg = "当前版 " + currentVersionName() + " → 最新版 " + r.tag
                + (serverUpgrade
                        ? "\n\n⚠️ 本版核心 " + Diagnostics.CORE_VERSION + " 须同步升级服务端到 "
                                + Diagnostics.CORE_VERSION + " (服务器跑 s.sh 一键更新), "
                                + "旧服务端速度/新功能受限。"
                        : "")
                + (notes.isEmpty() ? "" : "\n\n" + notes);
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("TsuXray 有新版本")
                .setMessage(msg)
                .setPositiveButton("浏览器下载", (d, w) -> openBrowserDownload(r))
                .setNegativeButton("稍后", null)
                .setNeutralButton("不再提示此版本", (d, w) ->
                        prefs.edit().putString("appUpdateSkipped", r.tag).apply())
                .show();
    }

    // 更新包交给浏览器下载, App 内不下载、不拉安装器、不需要安装未知应用权限。
    private void openBrowserDownload(AppRelease r) {
        String url = (r.apkUrl != null && !r.apkUrl.isEmpty())
                ? r.apkUrl : r.htmlUrl;
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url)));
        } catch (Exception e) {
            toast("打不开浏览器: " + url);
            LogBus.add("浏览器下载打开失败: " + errText(e));
        }
    }

    // ---------- core list pages ----------

    private View corePageShell(String title, TextView[] statusOut,
                               LinearLayout[] listOut) {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);
        page.setPadding(dp(16), dp(16), dp(16), dp(16));
        page.setBackgroundColor(BG);
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        Button back = smallButton("‹ 返回");
        back.setOnClickListener(v -> showTab(3));
        head.addView(back);
        TextView t = text(title, 20, TXT, true);
        t.setPadding(dp(10), 0, 0, 0);
        head.addView(t);
        head.setPadding(0, 0, 0, dp(10));
        page.addView(head);
        TextView status = text("", 13, SUB, false);
        status.setPadding(0, 0, 0, dp(8));
        page.addView(status);
        statusOut[0] = status;
        ScrollView sv = new ScrollView(this);
        LinearLayout list = new LinearLayout(this);
        list.setOrientation(LinearLayout.VERTICAL);
        sv.addView(list);
        sv.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        page.addView(sv);
        listOut[0] = list;
        page.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT));
        return page;
    }

    private View buildXrayCorePage() {
        TextView[] status = new TextView[1];
        LinearLayout[] list = new LinearLayout[1];
        View page = corePageShell("Xray 核心", status, list);
        xrayCoreStatus = status[0];
        xrayCoreList = list[0];
        LinearLayout outer = (LinearLayout) page;
        Button refresh = smallButton("拉取 GitHub 版本列表");
        refresh.setOnClickListener(v -> fetchXrayReleases());
        outer.addView(refresh, 2);
        xrayCustomUrl = input(prefs.getString("customXrayUrl", ""),
                "自定义 URL (zip 或二进制)");
        outer.addView(xrayCustomUrl);
        Button dlCustom = smallButton("按自定义 URL 下载并使用");
        dlCustom.setOnClickListener(v -> {
            String url = xrayCustomUrl.getText().toString().trim();
            if (url.isEmpty()) { toast("先填 URL"); return; }
            confirmHttpCustomUrl(url, () -> {
                prefs.edit().putString("customXrayUrl", url).apply();
                downloadCore(url, "xray", nameFromUrl(url, "custom"),
                        true, false, xrayCoreStatus);
            });
        });
        outer.addView(dlCustom);
        Button importBtn = smallButton("从本地文件导入");
        importBtn.setOnClickListener(v -> pickCoreFile(10));
        outer.addView(importBtn);
        return page;
    }

    private View buildYamabikoCorePage() {
        TextView[] status = new TextView[1];
        LinearLayout[] list = new LinearLayout[1];
        View page = corePageShell("隧道核心", status, list);
        yamaCoreStatus = status[0];
        yamaCoreList = list[0];
        status[0].setText("隧道核心只用内置 (" + VER_TSUBASA
                + ")，随 App 更新；已下载核心文件会被忽略。");
        return page;
    }

    private static String nameFromUrl(String url, String fallback) {
        try {
            String path = new URL(url).getPath();
            String base = path.substring(path.lastIndexOf('/') + 1);
            base = base.replaceAll("(?i)\\.(zip|tar\\.gz|tgz|so)$", "");
            base = sanitizeName(base);
            return base.isEmpty() ? fallback : base;
        } catch (Exception e) {
            return fallback;
        }
    }

    private void coreRow(LinearLayout list, String title, String state,
                         boolean current, Runnable onClick,
                         Runnable onLongClick) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setBackground(rounded(current ? SELROW : CARD, dp(12)));
        row.setPadding(dp(14), dp(12), dp(14), dp(12));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(8);
        row.setLayoutParams(lp);
        TextView name = text(title, 15, TXT, true);
        name.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        row.addView(name);
        TextView st = text(state, 13,
                current ? GOOD : SUB, false);
        row.addView(st);
        row.setOnClickListener(v -> onClick.run());
        if (onLongClick != null) {
            row.setOnLongClickListener(v -> {
                onLongClick.run();
                return true;
            });
        }
        list.addView(row);
    }

    private List<String> localCoreNames(String prefix) {
        List<String> names = new ArrayList<>();
        File[] files = coresDir().listFiles();
        if (files != null) {
            for (File f : files) {
                String n = f.getName();
                if (n.startsWith(prefix + "-") && f.isFile()) {
                    names.add(n.substring(prefix.length() + 1));
                }
            }
        }
        Collections.sort(names);
        return names;
    }


    private void rebuildXrayCoreList() {
        if (xrayCoreList == null) return;
        xrayCoreList.removeAllViews();
        String sel = xraySelected();
        coreRow(xrayCoreList, VER_XRAY_BUILTIN + " (内置)",
                "builtin".equals(sel) ? "当前使用" : "内置",
                "builtin".equals(sel),
                () -> selectCore("xray", "builtin"), null);
        Set<String> shown = new HashSet<>();
        for (String[] rel : xrayReleases) {
            String tag = rel[0];
            if (tag.equals(VER_XRAY_BUILTIN)) continue;
            shown.add(tag);
            boolean downloaded = new File(coresDir(), "xray-" + tag).exists();
            boolean current = tag.equals(sel);
            coreRow(xrayCoreList, tag,
                    current ? "当前使用" : (downloaded ? "已下载 · 点此切换" : "未下载"),
                    current,
                    () -> {
                        if (new File(coresDir(), "xray-" + tag).exists()) {
                            selectCore("xray", tag);
                        } else {
                            downloadCore(rel[1], "xray", tag, true, true,
                                    xrayCoreStatus,
                                    rel.length > 2 ? rel[2] : null);
                        }
                    },
                    downloaded ? () -> confirmDeleteCore("xray", tag) : null);
        }
        for (String name : localCoreNames("xray")) {
            if (shown.contains(name) || name.equals(VER_XRAY_BUILTIN)) continue;
            boolean current = name.equals(sel);
            coreRow(xrayCoreList, name,
                    current ? "当前使用" : "已下载 · 点此切换", current,
                    () -> selectCore("xray", name),
                    () -> confirmDeleteCore("xray", name));
        }
        if (xrayReleases.isEmpty()) {
            TextView hint = text("点上方按钮拉取 GitHub 版本列表 ("
                    + downloadRouteHint() + ")", 12, SUB, false);
            xrayCoreList.addView(hint);
        }
    }

    private void rebuildYamabikoCoreList() {
        if (yamaCoreList == null) return;
        yamaCoreList.removeAllViews();
        coreRow(yamaCoreList, "内置 (" + VER_TSUBASA + ")", "当前使用",
                true, () -> toast("隧道核心只用内置"), null);
    }

    // 当前活动模式是否真在用该核心: 集成只用 gojni, 普通只用
    // xray; yamabiko SOCKS 核心恒集成后已不用。没运行返回 false
    // (scheduleAutoRestart 本就 no-op, 只存选中)。
    private boolean coreUsedInCurrentMode(String kind) {
        if (!CoreService.running) return false;
        if ("gojni".equals(kind)) return runningIntegrated();
        if ("xray".equals(kind)) return !runningIntegrated();
        return false;
    }

    // 返回是否接受该选择。gojni 过旧核心拒绝: 切回内置并删
    // 旧入口文件, toast+日志只说已自动切换至内置核心;
    // 下载/导入后自动选也走这里, 调用方
    // 按返回值改状态文案, 不许报"已切换使用"假成功。
    private boolean selectCore(String kind, String name) {
        if ("gojni".equals(kind) && !"builtin".equals(name)) {
            prefs.edit().putString("gojniSelected", "builtin").commit();
            LogBus.add("隧道核心只用内置，忽略选择 " + name);
            toast("隧道核心只用内置");
            refreshVersions();
            return false;
        }
        boolean changed = !name.equals(
                prefs.getString(kind + "Selected", "builtin"));
        prefs.edit().putString(kind + "Selected", name).apply();
        refreshVersions();
        if ("xray".equals(kind)) rebuildXrayCoreList();
        else rebuildYamabikoCoreList();
        toast("已切换" + coreKindLabel(kind) + "核心: "
                + ("builtin".equals(name) ? "内置" : name));
        LogBus.add("切换核心 " + kind + " -> " + name);
        // 运行中且当前模式真在用该核心才自动重启生效 (集成模式
        // 会杀 :tun 重建加载新库); 当前模式不用该核心只存选中,
        // 不触发无关重启, 下次切到用到它的模式时生效。
        if (changed && coreUsedInCurrentMode(kind)) {
            scheduleAutoRestart("切换" + coreKindLabel(kind) + "核心");
        } else if (changed && CoreService.running) {
            LogBus.add("当前模式不使用" + coreKindLabel(kind)
                    + "核心, 已保存选择不重启连接");
        }
        return true;
    }

    private void confirmDeleteCore(String kind, String name) {
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("删除核心")
                .setMessage("删除" + coreKindLabel(kind) + "核心 " + name + "?")
                .setPositiveButton("删除", (d, w) -> {
                    File f = new File(coresDir(), kind + "-" + name);
                    if (f.exists()) f.delete();
                    boolean wasSelected = name.equals(
                            prefs.getString(kind + "Selected", ""));
                    SharedPreferences.Editor ed = prefs.edit()
                            .remove(kind + "Hash-" + name);
                    if (wasSelected) {
                        ed.putString(kind + "Selected", "builtin");
                    }
                    ed.apply();
                    refreshVersions();
                    if ("xray".equals(kind)) rebuildXrayCoreList();
                    else rebuildYamabikoCoreList();
                    toast("已删除");
                    // 同 selectCore: 当前模式不用该核心不无关重启。
                    if (wasSelected && coreUsedInCurrentMode(kind)) {
                        scheduleAutoRestart("当前核心已删除, 回退内置");
                    }
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void fetchXrayReleases() {
        xrayCoreStatus.setText("拉取版本列表中…(" + downloadRouteHint() + ")");
        new Thread(() -> {
            try (UpdateSession sess = acquireUpdateSocks()) {
                JSONArray arr = new JSONArray(httpGet(
                        "https://api.github.com/repos/XTLS/Xray-core"
                                + "/releases?per_page=30", sess.port));
                List<String[]> rels = new ArrayList<>();
                for (int i = 0; i < arr.length(); i++) {
                    JSONObject o = arr.optJSONObject(i);
                    if (o == null) continue;
                    String tag = o.optString("tag_name", "");
                    if (tag.isEmpty()) continue;
                    String url = "https://github.com/XTLS/Xray-core"
                            + "/releases/download/" + tag
                            + "/Xray-android-arm64-v8a.zip";
                    String digest = "";
                    JSONArray assets = o.optJSONArray("assets");
                    if (assets != null) {
                        for (int j = 0; j < assets.length(); j++) {
                            JSONObject a = assets.optJSONObject(j);
                            if (a != null && "Xray-android-arm64-v8a.zip"
                                    .equals(a.optString("name", ""))) {
                                url = a.optString("browser_download_url", url);
                                // GitHub API asset digest (sha256:...),
                                // 下载后强制校验; 旧资产可能没有。
                                digest = a.optString("digest", "");
                                break;
                            }
                        }
                    }
                    rels.add(new String[]{tag, url, digest});
                }
                if (rels.isEmpty()) throw new Exception("版本列表为空");
                runOnUiThread(() -> {
                    xrayReleases.clear();
                    xrayReleases.addAll(rels);
                    xrayCoreStatus.setText("共 " + rels.size()
                            + " 个版本, 点未下载的下载并自动切换, 点已下载的切换, 长按删除");
                    rebuildXrayCoreList();
                });
            } catch (Exception e) {
                runOnUiThread(() -> xrayCoreStatus.setText(
                        "拉取失败: " + e.getMessage()));
            }
        }, "xray-releases").start();
    }

    // ---------- core download / import (只剩 Xray) ----------

    private void pickCoreFile(int requestCode) {
        Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        i.setType("*/*");
        i.addCategory(Intent.CATEGORY_OPENABLE);
        try {
            startActivityForResult(i, requestCode);
        } catch (Exception e) {
            toast("打不开文件选择器: " + e.getMessage());
        }
    }

    private void importCore(Uri uri, String kind) {
        if (!"xray".equals(kind)) { toast("隧道核心只用内置，不再导入"); return; }
        TextView status = "xray".equals(kind) ? xrayCoreStatus : yamaCoreStatus;
        String display = "imported";
        try (Cursor c = getContentResolver().query(uri,
                new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null)) {
            if (c != null && c.moveToFirst()) {
                String n = c.getString(0);
                if (n != null && !n.isEmpty()) display = n;
            }
        } catch (Exception ignored) {
        }
        String base = display.replaceAll("(?i)\\.(zip|so|bin)$", "");
        if (base.startsWith(kind + "-")) base = base.substring(kind.length() + 1);
        final String name = uniqueCoreName(kind, sanitizeName(base));
        status.setText("导入 " + display + " 中…");
        new Thread(() -> {
            try {
                File tmp = new File(coresDir(), kind + ".import.tmp");
                try (InputStream in = getContentResolver().openInputStream(uri);
                     FileOutputStream out = new FileOutputStream(tmp)) {
                    if (in == null) throw new Exception("读不到文件");
                    byte[] buf = new byte[65536];
                    int n;
                    while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
                }
                installCoreFile(tmp, kind, name);
                String hash = recordCoreHash(kind, name);
                LogBus.add("核心已导入: " + kind + "-" + name
                        + " sha256=" + hashPrefix(hash));
                runOnUiThread(() -> {
                    boolean accepted = selectCore(kind, name);
                    status.setText(accepted
                            ? "已导入并切换使用: " + name
                                    + ", 自动重启生效"
                            : "已自动切换至内置核心");
                });
            } catch (Throwable e) {
                new File(coresDir(), kind + ".import.tmp").delete();
                new File(coresDir(), kind + ".bin.tmp").delete();
                runOnUiThread(() -> status.setText(
                        "导入失败: " + errText(e)));
            }
        }, "core-import").start();
    }

    private String uniqueCoreName(String kind, String name) {
        String n = name;
        int i = 2;
        while (new File(coresDir(), kind + "-" + n).exists()) {
            n = name + "-" + (i++);
        }
        return n;
    }

    // fixedName: 版本列表下载落盘 cores/<kind>-<tag> 固定名 (列表按 tag 判定
    // 已下载/当前使用); 自定义 URL 用 unique 名避免覆盖已有文件。
    private interface RouteAction {
        void run() throws Exception;
    }

    // 按 routesFor 回退顺序 (普通模式本机 SOCKS -> 直连 ->
    // gh-proxy -> ghproxy; 集成模式无 SOCKS 线路)
    // 下载到 tmp; after 做校验/安装, 失败则换下一条线路重试。
    // 返回成功的线路名, 全失败抛聚合错误。
    private String downloadViaRoutes(String url, File tmp, RouteAction after,
                                     int sessionPort)
            throws Exception {
        StringBuilder errors = new StringBuilder();
        for (Route r : routesFor(url, sessionPort)) {
            try {
                HttpURLConnection c = openRoute(r,
                        connectTimeoutFor(r, url, 10000), 60000, false);
                try (InputStream in = new BufferedInputStream(
                        c.getInputStream());
                     FileOutputStream out = new FileOutputStream(tmp)) {
                    byte[] buf = new byte[65536];
                    int n;
                    while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
                }
                if (after != null) after.run();
                return r.name;
            } catch (Exception e) {
                if (errors.length() > 0) errors.append("; ");
                errors.append(r.name).append(" ").append(errText(e));
            }
        }
        throw new Exception(errors.toString());
    }

    // 自定义 URL 是明文 http: 无 TLS 且无 digest 可验, 二次确认
    // 警告后再下载; https 直接放行。
    private void confirmHttpCustomUrl(String url, Runnable go) {
        if (!url.toLowerCase(Locale.US).startsWith("http://")) {
            go.run();
            return;
        }
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("明文 HTTP 下载核心")
                .setMessage("该自定义 URL 是 http 明文, 下载内容可被"
                        + "中间人篡改, 且没有 digest 可校验。\n\n"
                        + url + "\n\n确定继续下载并使用?")
                .setPositiveButton("仍要下载", (d, w) -> go.run())
                .setNegativeButton("取消", null)
                .show();
    }

    private void downloadCore(String url, String kind, String name,
                              boolean selectAfter, boolean fixedName,
                              TextView status) {
        downloadCore(url, kind, name, selectAfter, fixedName, status, null);
    }

    // expectedDigest: GitHub API asset digest (sha256:...)。有则下载后
    // 必须匹配才安装, 不匹配删下载文件报错并换下一条线路重试;
    // 无 digest (自定义 URL/旧资产) 记录实际 hash 到 prefs 与日志。
    private void downloadCore(String url, String kind, String name,
                              boolean selectAfter, boolean fixedName,
                              TextView status, String expectedDigest) {
        if (!"xray".equals(kind)) { toast("隧道核心只用内置，不再下载"); return; }
        final String destName = fixedName ? name : uniqueCoreName(kind, name);
        final boolean hasDigest = expectedDigest != null
                && !expectedDigest.trim().isEmpty();
        if (!hasDigest) {
            // 无 digest (旧资产/自定义 URL) 警告放行不堵回退:
            // 只记录实际 hash, 完整性未经验证, 日志+状态明说。
            LogBus.add("警告: " + coreKindLabel(kind) + "核心 " + destName
                    + " 无 digest 可校验, 完整性未验证 (警告放行)");
        }
        status.setText("下载" + coreKindLabel(kind) + "核心 " + destName + " 中…"
                + (hasDigest ? "" : " (无 digest, 未验证)"));
        new Thread(() -> {
            File tmp = new File(coresDir(), kind + ".dl.tmp");
            try (UpdateSession sess = acquireUpdateSocks()) {
                String via = downloadViaRoutes(url, tmp, () -> {
                    verifyAssetDigest(tmp, expectedDigest);
                    installCoreFile(tmp, kind, destName);
                }, sess.port);
                String hash = recordCoreHash(kind, destName);
                runOnUiThread(() -> {
                    boolean accepted = true;
                    if (selectAfter) accepted = selectCore(kind, destName);
                    else {
                        refreshVersions();
                        rebuildXrayCoreList();
                        rebuildYamabikoCoreList();
                    }
                    // 镜像是第三方: 即使 digest 对上了, digest 本身
                    // 也可能经镜像取得, 标注未独立验证; 无 digest
                    // 同样标注未验证。
                    String verifyNote = !hasDigest
                            ? "无 digest 未验证"
                            : (via.contains("镜像")
                                    ? "镜像来源 digest 未独立验证"
                                    : "digest 已校验");
                    status.setText(coreKindLabel(kind) + "核心 " + destName
                            + (!accepted
                                    ? " 已自动切换至内置核心"
                                    : selectAfter
                                    ? " 已下载并切换使用 (" + via
                                            + "), 自动重启生效"
                                    : " 已下载 (" + via + ")")
                            + " · " + verifyNote);
                    LogBus.add("核心已下载: " + kind + "-" + destName
                            + " via " + via + " sha256=" + hashPrefix(hash)
                            + " (" + verifyNote + ")");
                });
            } catch (Throwable e) {
                tmp.delete();
                new File(coresDir(), kind + ".bin.tmp").delete();
                final String msg = e.getMessage();
                runOnUiThread(() -> status.setText("下载失败: " + msg));
            }
        }, "core-download").start();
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

    private static String hashPrefix(String hash) {
        return hash == null || hash.isEmpty() ? "(无)"
                : hash.substring(0, Math.min(12, hash.length())) + "…";
    }

    // 校验下载资产本身 (安装/解 zip 前): digest 不匹配删文件抛错,
    // downloadViaRoutes 会换下一条线路; 全部线路都不匹配则整体失败,
    // 已有同名核心文件不被覆盖/删除。
    private static void verifyAssetDigest(File tmp, String expectedDigest)
            throws Exception {
        if (expectedDigest == null || expectedDigest.trim().isEmpty()) return;
        String want = expectedDigest.trim().toLowerCase(java.util.Locale.US);
        if (want.startsWith("sha256:")) want = want.substring(7);
        if (!want.matches("[0-9a-f]{64}")) {
            throw new Exception("asset digest 格式无法识别: " + expectedDigest);
        }
        String got = sha256Hex(tmp);
        if (!want.equals(got)) {
            tmp.delete();
            throw new Exception("SHA256 校验不匹配, 已删下载文件 (期望 "
                    + hashPrefix(want) + " 实际 " + hashPrefix(got) + ")");
        }
    }

    // 记录已安装核心文件的实际 hash: prefs <kind>Hash-<name>,
    // TunService 预加载时对照并打出 tag+hash 前缀。失败返回空串不阻断。
    private String recordCoreHash(String kind, String name) {
        try {
            String hash = sha256Hex(new File(coresDir(), kind + "-" + name));
            prefs.edit().putString(kind + "Hash-" + name, hash).apply();
            return hash;
        } catch (Exception e) {
            LogBus.add("核心 hash 记录失败 " + kind + "-" + name + ": " + errText(e));
            return "";
        }
    }

    // ---------- geodata 手动更新 ----------

    private static final long GEODATA_AUTO_MS = 15L * 24 * 3600 * 1000;

    private long geodataLastSuccessAt() {
        long at = prefs.getLong("geodataUpdatedAt", 0);
        return at > 0 ? at : prefs.getLong("geodataBaseAt", 0);
    }

    private void refreshGeodataStatus() {
        if (geodataView == null || settingsEditing()) return;
        java.text.SimpleDateFormat fmt = new java.text.SimpleDateFormat(
                "yyyy-MM-dd HH:mm", java.util.Locale.US);
        long at = prefs.getLong("geodataUpdatedAt", 0);
        String cur = at > 0
                ? "geodata: 已更新 " + fmt.format(new java.util.Date(at))
                        + " (Loyalsoldier)"
                : "geodata: 内置 (随 App)";
        if (prefs.getBoolean("geodataAutoDisabled", false)) {
            geodataView.setText(cur
                    + " · 自动更新已停 (上次失败), 请手动更新");
            return;
        }
        String next = new java.text.SimpleDateFormat(
                "yyyy-MM-dd", java.util.Locale.US).format(
                new java.util.Date(geodataLastSuccessAt() + GEODATA_AUTO_MS));
        geodataView.setText(cur + " · 下次自动更新约 " + next);
    }

    // 启动时检查: 距上次成功更新 (或首次基准) >=15 天才后台静默更新。
    // 自动更新失败一次就停自动、改手动, 不再重试; 手动成功后恢复。
    private void maybeAutoUpdateGeodata() {
        if (prefs.getBoolean("geodataAutoDisabled", false)) return;
        long now = System.currentTimeMillis();
        if (now - geodataLastSuccessAt() < GEODATA_AUTO_MS) return;
        if (now - prefs.getLong("geodataLastAttemptAt", 0)
                < 24L * 3600 * 1000) return;
        prefs.edit().putLong("geodataLastAttemptAt", now).apply();
        LogBus.add("geodata 已满 15 天, 后台自动更新…");
        updateGeodata(true);
    }

    private static void validateGeodata(File f, String name, long minSize)
            throws Exception {
        if (f.length() < minSize) {
            throw new Exception(name + " 太小 (" + f.length()
                    + " 字节), 疑似错误页");
        }
        try (InputStream in = new FileInputStream(f)) {
            int b;
            // 跳过空白/BOM 后首字节是 '<' 说明下到的是 HTML 错误页。
            do {
                b = in.read();
            } while (b == ' ' || b == '\t' || b == '\r' || b == '\n'
                    || b == 0xEF || b == 0xBB || b == 0xBF);
            if (b == '<' || b < 0) {
                throw new Exception(name + " 不是 dat 文件 (疑似 HTML 错误页)");
            }
        }
    }

    private static void moveReplace(File tmp, File dest) throws Exception {
        try {
            java.nio.file.Files.move(tmp.toPath(), dest.toPath(),
                    java.nio.file.StandardCopyOption.ATOMIC_MOVE,
                    java.nio.file.StandardCopyOption.REPLACE_EXISTING);
        } catch (Exception e) {
            java.nio.file.Files.move(tmp.toPath(), dest.toPath(),
                    java.nio.file.StandardCopyOption.REPLACE_EXISTING);
        }
    }

    // 两个文件都下载校验成功才替换, 任一失败保留旧文件。
    // 线路复用 downloadViaRoutes 回退顺序。auto=true 为 15 天自动更新:
    // 静默 (不弹窗), 成功不立刻重启连接, 下次重启生效;
    // 手动更新成功后运行中自动重启生效。
    private void updateGeodata(boolean auto) {
        if (geodataUpdating) return;
        geodataUpdating = true;
        geodataBtn.setEnabled(false);
        geodataBtn.setText("更新 geodata 中…");
        final String base = "https://github.com/Loyalsoldier/"
                + "v2ray-rules-dat/releases/latest/download/";
        final String[] names = {"geosite.dat", "geoip.dat"};
        final long[] minSizes = {1024 * 1024, 500 * 1024};
        new Thread(() -> {
            File[] tmps = new File[names.length];
            try (UpdateSession sess = acquireUpdateSocks()) {
                for (int i = 0; i < names.length; i++) {
                    final String name = names[i];
                    final long minSize = minSizes[i];
                    runOnUiThread(() -> geodataView.setText(
                            "geodata: 下载 " + name + " 中…"));
                    tmps[i] = new File(getFilesDir(), name + ".dl.tmp");
                    final File tmp = tmps[i];
                    String via = downloadViaRoutes(base + name, tmp,
                            () -> validateGeodata(tmp, name, minSize),
                            sess.port);
                    LogBus.add("geodata " + name + " 已下载 (" + tmp.length()
                            + " 字节) via " + via);
                }
                for (int i = 0; i < names.length; i++) {
                    moveReplace(tmps[i], new File(getFilesDir(), names[i]));
                }
                long now = System.currentTimeMillis();
                // 手动成功恢复自动周期 (计时从本次成功起);
                // 自动成功时该标记本就为 false, 一并清掉无害。
                prefs.edit().putLong("geodataUpdatedAt", now)
                        .putBoolean("geodataAutoDisabled", false).apply();
                LogBus.add("geodata 已更新 (Loyalsoldier/v2ray-rules-dat)");
                // 同步重生成智能 DNS 域名表, 赶在下面自动重启连接前
                // 落盘; 失败保留旧文件, 不影响本次 geodata 更新。
                GeositeCn.regenerate(this);
                runOnUiThread(() -> {
                    geodataUpdating = false;
                    geodataBtn.setEnabled(true);
                    geodataBtn.setText("更新 geodata");
                    refreshGeodataStatus();
                    if (auto) {
                        LogBus.add("geodata 自动更新完成, "
                                + "下次连接重启时生效");
                    } else {
                        toast("geodata 已更新");
                        if (CoreService.running) {
                            scheduleAutoRestart("geodata 更新");
                        } else {
                            LogBus.add("geodata 下次启动生效");
                        }
                    }
                });
            } catch (Exception e) {
                for (File t : tmps) if (t != null) t.delete();
                LogBus.add("geodata 更新失败: " + errText(e));
                if (auto) {
                    prefs.edit()
                            .putBoolean("geodataAutoDisabled", true)
                            .apply();
                    LogBus.add("geodata 自动更新失败, 已改为手动更新");
                }
                // 手动失败不改标记: 不停自动, 也不恢复已停的自动。
                runOnUiThread(() -> {
                    geodataUpdating = false;
                    geodataBtn.setEnabled(true);
                    geodataBtn.setText("更新 geodata");
                    refreshGeodataStatus();
                    if (!auto) toast("geodata 更新失败: " + shortErr(e));
                });
            }
        }, "geodata-update").start();
    }

    // tmp 可能是 zip 或裸二进制; 取出核心二进制, 校验 ELF+arm64 后按版本落盘。
    private void installCoreFile(File tmp, String kind, String name)
            throws Exception {
        File bin = new File(coresDir(), kind + ".bin.tmp");
        byte[] head = new byte[4];
        try (InputStream in = new FileInputStream(tmp)) {
            if (in.read(head) != 4) throw new Exception("文件太小");
        }
        boolean isZip = head[0] == 'P' && head[1] == 'K';
        if (isZip) {
            boolean found = false;
            try (ZipInputStream zis = new ZipInputStream(
                    new BufferedInputStream(new FileInputStream(tmp)))) {
                ZipEntry e;
                byte[] buf = new byte[65536];
                while ((e = zis.getNextEntry()) != null) {
                    String en = e.getName();
                    String base = en.substring(en.lastIndexOf('/') + 1);
                    boolean match;
                    if ("xray".equals(kind)) {
                        match = base.equals("xray");
                    } else if ("gojni".equals(kind)) {
                        // TUN 集成 .so: 裸资产名或 aar/zip 里的 libgojni.so。
                        match = base.equals("libgojni.so")
                                || base.equals("yamabiko-tun-arm64.so")
                                || (base.contains("gojni")
                                        && base.endsWith(".so"))
                                || (base.contains("yamabiko-tun")
                                        && base.endsWith(".so"));
                    } else {
                        // SOCKS 二进制: 排除 .so, 免得把 TUN 集成库误装成 SOCKS。
                        match = base.contains("yamabiko")
                                && !base.endsWith(".so")
                                && !base.endsWith(".toml")
                                && !base.endsWith(".md");
                    }
                    if (!match || e.isDirectory()) continue;
                    try (FileOutputStream out = new FileOutputStream(bin)) {
                        int n;
                        while ((n = zis.read(buf)) > 0) out.write(buf, 0, n);
                    }
                    found = true;
                    break;
                }
            }
            if (!found) throw new Exception("zip 里没有 " + kind + " 二进制");
        } else {
            if (!tmp.renameTo(bin)) {
                try (InputStream in = new FileInputStream(tmp);
                     FileOutputStream out = new FileOutputStream(bin)) {
                    byte[] buf = new byte[65536];
                    int n;
                    while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
                }
            }
        }
        tmp.delete();
        try {
            validateArm64Elf(bin, kind);
        } catch (Exception e) {
            bin.delete();
            throw e;
        }
        File dest = new File(coresDir(), kind + "-" + name);
        if (dest.exists()) dest.delete();
        if (!bin.renameTo(dest)) throw new Exception("保存失败");
        dest.setExecutable(true, false);
    }

    private static void validateArm64Elf(File f, String kind) throws Exception {
        if (f.length() < 1024 * 1024) {
            throw new Exception("文件太小 (" + f.length() + " 字节), 疑似损坏");
        }
        byte[] h = new byte[20];
        try (InputStream in = new FileInputStream(f)) {
            if (in.read(h) != 20) throw new Exception("文件太小");
        }
        if (h[0] != 0x7f || h[1] != 'E' || h[2] != 'L' || h[3] != 'F') {
            throw new Exception("不是 ELF 二进制");
        }
        int machine = (h[18] & 0xff) | ((h[19] & 0xff) << 8);
        if (machine != 183) {
            throw new Exception("不是 arm64 二进制 (e_machine=" + machine + ")");
        }
        if ("gojni".equals(kind)) {
            // TUN 集成核心必须是共享库 ET_DYN(3), 可执行文件 ET_DYN
            // 之外的类型 System.load 加载不了, 提前拒绝。
            int eType = (h[16] & 0xff) | ((h[17] & 0xff) << 8);
            if (eType != 3) {
                throw new Exception("不是 ET_DYN 共享库 (e_type=" + eType
                        + "), TUN 集成核心必须是 .so");
            }
        }
    }

    // ---------- ui helpers ----------

    private GradientDrawable rounded(int color, int radius) {
        GradientDrawable d = new GradientDrawable();
        d.setColor(color);
        d.setCornerRadius(radius);
        return d;
    }

    private GradientDrawable roundedStroke(int color, int radius,
                                           int strokeColor, int strokeW) {
        GradientDrawable d = rounded(color, radius);
        d.setStroke(strokeW, strokeColor);
        return d;
    }

    // 静态圆角背景: 原 RippleDrawable 按下后持续动画约
    // 300ms (120Hz 约 36 帧), 是突发帧来源; 颜色/圆角不变,
    // 只去水波动画。方法名保留, 调用点零改动。
    private GradientDrawable rippleBg(int color, int radius) {
        return rounded(color, radius);
    }

    // 类型徽标 / 状态胶囊。
    private TextView badge(String label, int fg, int bg) {
        TextView t = text(label, 11, fg, true);
        t.setBackground(rounded(bg, dp(999)));
        t.setPadding(dp(7), dp(2), dp(7), dp(2));
        t.setSingleLine(true);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.rightMargin = dp(6);
        t.setLayoutParams(lp);
        return t;
    }

    private int alphaOf(int color, int alpha) {
        return Color.argb(alpha, Color.red(color), Color.green(color),
                Color.blue(color));
    }

    private TextView text(String s, int sp, int color, boolean bold) {
        TextView t = new TextView(this);
        t.setText(s);
        t.setTextSize(sp * uiScale);
        t.setTextColor(color);
        if (bold) t.setTypeface(Typeface.DEFAULT_BOLD);
        return t;
    }

    private TextView label(String s) {
        TextView t = text(s, 12, LABEL2, true);
        t.setPadding(dp(2), dp(12), 0, dp(2));
        return t;
    }

    private LinearLayout card(LinearLayout parent, String heading) {
        LinearLayout c = new LinearLayout(this);
        c.setOrientation(LinearLayout.VERTICAL);
        c.setBackground(rounded(CARD, dp(24)));
        c.setElevation(dp(2));
        c.setPadding(dp(18), dp(16), dp(18), dp(18));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(14);
        c.setLayoutParams(lp);
        TextView h = text(heading, 13, ACCENT, true);
        h.setLetterSpacing(0.06f);
        h.setPadding(0, 0, 0, dp(8));
        c.addView(h);
        parent.addView(c);
        return c;
    }

    private EditText input(String value, String hint) {
        EditText e = new EditText(this);
        e.setHint(hint);
        e.setSingleLine(true);
        e.setText(value == null ? "" : value);
        e.setTextColor(TXT);
        e.setHintTextColor(HINT);
        e.setBackground(roundedStroke(FIELD, dp(14), OUTLINE, dp(1)));
        e.setPadding(dp(14), dp(12), dp(14), dp(12));
        e.setTextSize(15 * uiScale);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.topMargin = dp(4);
        lp.bottomMargin = dp(6);
        e.setLayoutParams(lp);
        return e;
    }

    private Switch switchRow(LinearLayout parent, String label, boolean checked) {
        Switch sw = new Switch(this);
        sw.setText(label);
        sw.setChecked(checked);
        sw.setTextColor(TXT);
        // 整行全宽可点: 短标签 (如 UDP datagram) 以前宽度只包文字,
        // 右侧空白点不到开关, 看着像没反应。
        sw.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        sw.setMinHeight(dp(48));
        sw.setClickable(true);
        sw.setFocusable(true);
        // 开/关状态色分明: 开轨道 accent, 关轨道灰; 以前两态同色
        // 只靠滑块位置, 点了也看不出变没变。
        styleSwitchColors(sw);
        sw.setPadding(0, dp(8), 0, dp(8));
        parent.addView(sw);
        return sw;
    }

    private static class DarkSpinnerAdapter extends ArrayAdapter<String> {
        private final MainActivity act;
        boolean rightValue; // 节点编辑页: 值右对齐带 ›
        DarkSpinnerAdapter(MainActivity act, String[] items) {
            super(act, android.R.layout.simple_spinner_dropdown_item, items);
            this.act = act;
        }
        @Override
        public View getView(int pos, View convert, ViewGroup parent) {
            TextView v = (TextView) super.getView(pos, convert, parent);
            v.setTextColor(TXT);
            if (rightValue) {
                v.setText(getItem(pos) + "  \u203a");
                v.setGravity(Gravity.END | Gravity.CENTER_VERTICAL);
                v.setTextSize(15 * uiScale);
                v.setPadding(0, 0, 0, 0);
            }
            return v;
        }
        @Override
        public View getDropDownView(int pos, View convert, ViewGroup parent) {
            TextView v = (TextView) super.getDropDownView(pos, convert, parent);
            v.setTextColor(TXT);
            v.setBackgroundColor(CARD);
            v.setPadding(act.dp(16), act.dp(12), act.dp(16), act.dp(12));
            return v;
        }
    }

    private Spinner spinner(String[] items, int sel) {
        Spinner sp = new Spinner(this);
        ArrayAdapter<String> adapter = new DarkSpinnerAdapter(this, items);
        sp.setAdapter(adapter);
        sp.setPopupBackgroundDrawable(rounded(CARD, dp(16)));
        sp.setSelection(Math.min(sel, items.length - 1));
        sp.setBackground(roundedStroke(FIELD, dp(14), OUTLINE, dp(1)));
        sp.setPadding(dp(10), dp(8), dp(10), dp(8));
        return sp;
    }

    // 值下拉: 空值显示「(默认)」; 导入值不在预设里时动态加一项不丢。
    private Spinner valueSpinner(String[] values, String current) {
        List<String> vals = new ArrayList<>();
        for (String v : values) vals.add(v);
        if (current != null && !current.isEmpty() && !vals.contains(current)) {
            vals.add(current);
        }
        String[] labels = new String[vals.size()];
        for (int i = 0; i < vals.size(); i++) {
            labels[i] = vals.get(i).isEmpty() ? "(默认)" : vals.get(i);
        }
        Spinner sp = spinner(labels, Math.max(0, vals.indexOf(
                current == null ? "" : current)));
        sp.setTag(vals.toArray(new String[0]));
        return sp;
    }

    private static String spinnerValue(Spinner sp) {
        String[] vals = (String[]) sp.getTag();
        int pos = sp.getSelectedItemPosition();
        return vals != null && pos >= 0 && pos < vals.length ? vals[pos] : "";
    }

    // 表单字段行: 节点编辑页行式 (标签左值右), 整行显隐。
    private LinearLayout fieldRow(LinearLayout parent, String labelText,
                                  View control) {
        if (control instanceof EditText)
            styleEditInput((EditText) control);
        else if (control instanceof Spinner)
            styleEditSpinner((Spinner) control);
        return editRow(parent, labelText, control);
    }

    // 设置页核心入口: 整行可点, 标题加粗左对齐+右侧箭头, 下一行小字状态。
    // 返回小字 TextView, refreshVersions 更新其文本。
    private TextView coreEntryRow(LinearLayout parent, String title,
                                  View.OnClickListener click) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.VERTICAL);
        row.setBackground(rippleBg(FIELD, dp(16)));
        row.setPadding(dp(16), dp(12), dp(16), dp(12));
        row.setClickable(true);
        row.setFocusable(true);
        row.setOnClickListener(click);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.topMargin = dp(8);
        row.setLayoutParams(lp);

        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        TextView t = text(title, 15, TXT, true);
        t.setGravity(Gravity.START | Gravity.CENTER_VERTICAL);
        head.addView(t, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        TextView arrow = text("›", 18, SUB, false);
        arrow.setGravity(Gravity.END | Gravity.CENTER_VERTICAL);
        head.addView(arrow);
        row.addView(head);

        TextView sub = text("", 12, SUB, false);
        sub.setGravity(Gravity.START | Gravity.CENTER_VERTICAL);
        sub.setSingleLine(true);
        sub.setEllipsize(TextUtils.TruncateAt.END);
        sub.setPadding(0, dp(2), 0, 0);
        row.addView(sub, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));

        parent.addView(row);
        return sub;
    }

    private Button smallButton(String s) {
        Button b = new Button(this);
        b.setText(s);
        b.setTextColor(BTNTXT2);
        b.setAllCaps(false);
        b.setBackground(rippleBg(FIELD, dp(999)));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.topMargin = dp(6);
        lp.bottomMargin = dp(2);
        lp.leftMargin = dp(4);
        b.setLayoutParams(lp);
        return b;
    }

    private int dp(int v) {
        return (int) (v * getResources().getDisplayMetrics().density
                * uiScale + 0.5f);
    }

    // 日志 UI 上限与 LogBus 一致约 500 行。字符数超阈值才批量截断,
    // 按行边界删最早部分, 避免每条全量重排。
    private final java.util.List<String> pendingLogLines =
            new java.util.ArrayList<>();
    private boolean logFlushPosted = false;

    // 日志页可见时也攒批: 200ms 内多行合并一次 append+滚动,
    // 不逐行触发 TextView 全量 relayout。日志本身在 LogBus 照常存。
    private void queueLogLine(String line) {
        synchronized (pendingLogLines) {
            pendingLogLines.add(line);
            if (logFlushPosted) return;
            logFlushPosted = true;
        }
        statusHandler.postDelayed(() -> {
            java.util.List<String> batch;
            synchronized (pendingLogLines) {
                batch = new java.util.ArrayList<>(pendingLogLines);
                pendingLogLines.clear();
                logFlushPosted = false;
            }
            if (!activityResumed || curTab != 2) return; // 回页 rebuild 全量补
            StringBuilder sb = new StringBuilder();
            for (String l : batch) sb.append(l).append('\n');
            appendLog(sb.toString());
        }, 200);
    }

    private void appendLog(String line) {
        if (logView == null || curTab != 2) return;
        logView.append(line.endsWith("\n") ? line : line + "\n");
        if (logView.length() > 120_000) {
            CharSequence text = logView.getText();
            int lines = 0;
            int cut = -1;
            for (int i = text.length() - 1; i >= 0; i--) {
                if (text.charAt(i) == '\n' && ++lines > 500) {
                    cut = i + 1;
                    break;
                }
            }
            if (cut > 0) logView.setText(text.subSequence(cut, text.length()));
        }
        logScroll.post(() -> logScroll.fullScroll(ScrollView.FOCUS_DOWN));
    }

    private void rebuildLogView() {
        synchronized (pendingLogLines) { pendingLogLines.clear(); }
        if (logView == null || curTab != 2) return;
        StringBuilder sb = new StringBuilder();
        for (String line : LogBus.snapshot()) sb.append(line).append('\n');
        logView.setText(sb.toString());
        if (logScroll != null) {
            logScroll.post(() -> logScroll.fullScroll(ScrollView.FOCUS_DOWN));
        }
    }

    private void requestIgnoreBattery() {
        PowerManager pm = getSystemService(PowerManager.class);
        if (pm.isIgnoringBatteryOptimizations(getPackageName())) {
            toast("已忽略电池优化");
            return;
        }
        try {
            Intent i = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS);
            i.setData(Uri.parse("package:" + getPackageName()));
            startActivity(i);
        } catch (Exception e) {
            try {
                startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
            } catch (Exception ignored) {}
        }
    }

    // ---------- 备份与恢复 (本地文件 + WebDAV) ----------
    // 备份 = prefs "cfg" 全量 JSON (节点/订阅/规则/设置都在里面),
    // 排除瞬态键: runtime* 运行状态、geodata*/appUpdate* 时间戳、
    // 核心选择与哈希 (核心文件不在备份里, 恢复后用内置)、tab、
    // WebDAV 密码本身 (备份文件常就存在该服务器上)。
    private static boolean backupKeyExcluded(String k) {
        return k.startsWith("runtime") || k.startsWith("geodata")
                || k.startsWith("appUpdate") || k.equals("tab")
                || k.equals("activePortSet") || k.equals("webdavPass")
                || k.endsWith("Selected") || k.contains("Hash-");
    }

    // 备份 nodes 设防/修正 (导出与恢复共用): via 节点传输
    // 强制 udp (节点字段 + advToml transport 行归一改写,
    // 大小写/转义写法也认), 链密码只留 params.via 一份
    // (TOML via-password 迁移后剥掉), 非 tsubasa 残留 via
    // 清掉, advToml 全量校验。修不了的 (链密码冲突/via+TLS
    // 伪装/advToml 坏) 抛错指明节点: 导出时不产出恢复不了
    // 的备份, 恢复时不整份被一个可修的 via+auto 节点拖死。
    // 返回修正后 nodes JSON 串; changed[0] 记修正节点数。
    private static String sanitizeBackupNodes(String sv,
                                              int[] changed)
            throws Exception {
        JSONArray arr = new JSONArray(sv);
        for (int i = 0; i < arr.length(); i++) {
            JSONObject n = arr.optJSONObject(i);
            if (n == null) continue;
            String name = n.optString("remark", "节点" + (i + 1));
            JSONObject params = n.optJSONObject("params");
            if (!"tsubasa".equals(nodeType(n))) {
                boolean cleared = false;
                if (params != null && (params.has("via")
                        || params.has("via-password")
                        || params.has("also"))) {
                    params.remove("via");
                    params.remove("via-password");
                    params.remove("also");
                    n.put("params", params);
                    cleared = true;
                }
                // also 只对 tsubasa 节点落盘。
                if (!n.optString("also", "").isEmpty()) {
                    n.put("also", "");
                    cleared = true;
                }
                if (cleared && changed != null) changed[0]++;
                continue;
            }
            String advToml = n.optString("advToml", "");
            if (!advToml.trim().isEmpty()) {
                try {
                    String advWarn = validateAdvToml(
                            normalizeAdvToml(advToml, false), null);
                    if (!advWarn.isEmpty())
                        LogBus.add("节点 (" + name + ") 高级 TOML: "
                                + advWarn);
                } catch (Exception e) {
                    throw new Exception("节点 (" + name + ") 高级 "
                            + "TOML 不合法: " + e.getMessage());
                }
            }
            // 存量清理: also 保留 (官版), 传输迁移 udp,
            // adv 死键删, look=tls 保留联动校验。
            {
                boolean cleaned = false;
                validateAlso(nodeAlso(n), effectiveTransport(n), viaOn(n));
                String oldTransport = n.optString("transport", "udp")
                        .trim().toLowerCase(Locale.ROOT);
                if ("tcp".equals(oldTransport)
                        || "auto".equals(oldTransport)) {
                    n.put("transport", "udp");
                    cleaned = true;
                    LogBus.add("节点 (" + name + ") 传输 " + oldTransport
                            + " 已迁移 udp (TCP 通道已删)");
                }
                JSONObject adv0 = n.optJSONObject("adv");
                if (adv0 != null) {
                    java.util.List<String> dead = new ArrayList<>();
                    Iterator<String> ak = adv0.keys();
                    while (ak.hasNext()) {
                        String k = ak.next();
                        if (isDeadAdvKey(k)) dead.add(k);
                    }
                    for (String k : dead) adv0.remove(k);
                    if (!dead.isEmpty()) cleaned = true;
                    n.put("adv", adv0);
                }
                if (!advToml.trim().isEmpty()) {
                    String t0 = normalizeAdvToml(advToml, false);
                    if (!t0.equals(advToml.trim())) cleaned = true;
                    n.put("advToml", t0);
                    advToml = t0;
                }
                if (cleaned && changed != null) changed[0]++;
            }
            validateViaTransport(n); // 备份恢复也拦 look 联动/via 组合
            if (!viaOn(n)) continue;
            if (viaConflict(n))
                throw new Exception("节点 (" + name + ") 中转链"
                        + "密码不一致 (via 与 TOML via-password "
                        + "不是同一个), 请先在节点里改好");
            // via+look=tls 联动校验拦 (tls 只配 faketcp)。
            boolean fixed = false;
            if (params == null) params = new JSONObject();
            if (!effectiveVia(n).equals(
                    params.optString("via", ""))) fixed = true;
            params.put("via", effectiveVia(n));
            params.remove("via-password");
            n.put("params", params);
            if (!advToml.trim().isEmpty()) {
                String t = normalizeAdvToml(advToml, false);
                String stripped = ViaGuard.stripTopKey(t,
                        "via-password");
                if (!stripped.equals(t)) fixed = true;
                t = stripped;
                String tv = advTomlTopValue(t, "transport");
                if (!tv.isEmpty() && !tv.trim().toLowerCase(Locale.ROOT)
                        .equals(ViaGuard.normalizeTransport(tv))) {
                    t = ViaGuard.rewriteTopKey(t, "transport",
                            ViaGuard.normalizeTransport(tv));
                    fixed = true;
                }
                n.put("advToml", t.trim());
                n.put("advMode", "toml".equals(
                        n.optString("advMode", "form"))
                        ? "toml" : "both");
            }
            JSONObject adv = n.optJSONObject("adv");
            if (adv != null && adv.has("via-password")) {
                adv.remove("via-password");
                n.put("adv", adv);
                fixed = true;
            }
            if (fixed && changed != null) changed[0]++;
        }
        return arr.toString();
    }

    private String buildBackupJson() throws Exception {
        saveSettingsQuiet();
        JSONObject vals = new JSONObject();
        for (Map.Entry<String, ?> e : prefs.getAll().entrySet()) {
            String k = e.getKey();
            if (backupKeyExcluded(k) || e.getValue() == null) continue;
            JSONObject item = new JSONObject();
            Object v = e.getValue();
            if ("nodes".equals(k) && v instanceof String) {
                // 导出设防: via 坏节点先修正/报错, 不产出
                // 自己恢复不了的备份。
                int[] changed = {0};
                v = sanitizeBackupNodes((String) v, changed);
                if (changed[0] > 0)
                    LogBus.add("备份导出: 已修正 " + changed[0]
                            + " 个 via 节点 (传输改 UDP/链密码"
                            + "只留一份), 备份可正常恢复");
            }
            if (v instanceof String) {
                item.put("t", "s"); item.put("v", v);
            } else if (v instanceof Integer) {
                item.put("t", "i"); item.put("v", v);
            } else if (v instanceof Boolean) {
                item.put("t", "b"); item.put("v", v);
            } else if (v instanceof Long) {
                item.put("t", "l"); item.put("v", v);
            } else if (v instanceof Float) {
                item.put("t", "f"); item.put("v", ((Float) v).doubleValue());
            } else if (v instanceof Set) {
                JSONArray arr = new JSONArray();
                for (Object o : (Set<?>) v) arr.put(String.valueOf(o));
                item.put("t", "set"); item.put("v", arr);
            } else {
                continue;
            }
            vals.put(k, item);
        }
        JSONObject root = new JSONObject();
        root.put("app", "TsuXray");
        root.put("kind", "backup");
        root.put("version", 1);
        root.put("appVersion", currentVersionName());
        root.put("exportedAt", new SimpleDateFormat(
                "yyyy-MM-dd HH:mm:ss", Locale.US).format(new Date()));
        root.put("prefs", vals);
        return root.toString(2);
    }

    private void setBackupStatus(String s) {
        runOnUiThread(() -> {
            if (backupStatus != null) backupStatus.setText(s);
        });
    }

    private void exportBackupLocal() {
        Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT);
        i.setType("application/json");
        i.addCategory(Intent.CATEGORY_OPENABLE);
        i.putExtra(Intent.EXTRA_TITLE, "tsuxray-backup-"
                + new SimpleDateFormat("yyyyMMdd-HHmm", Locale.US)
                        .format(new Date()) + ".json");
        try {
            startActivityForResult(i, 20);
        } catch (Exception e) {
            toast("打不开文件选择器: " + e.getMessage());
        }
    }

    private void writeBackupLocal(Uri uri) {
        new Thread(() -> {
            try {
                String json = buildBackupJson();
                try (OutputStream os = getContentResolver()
                        .openOutputStream(uri, "wt")) {
                    if (os == null) throw new Exception("无法打开目标文件");
                    os.write(json.getBytes(StandardCharsets.UTF_8));
                }
                LogBus.add("备份已导出到本地文件 (" + json.length() + " 字符)");
                setBackupStatus("已导出本地备份");
                runOnUiThread(() -> toast("备份已导出"));
            } catch (Exception e) {
                LogBus.add("本地备份导出失败: " + errText(e));
                setBackupStatus("导出失败: " + e.getMessage());
            }
        }, "backup-export").start();
    }

    private void importBackupLocal() {
        Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        i.setType("*/*");
        i.addCategory(Intent.CATEGORY_OPENABLE);
        try {
            startActivityForResult(i, 21);
        } catch (Exception e) {
            toast("打不开文件选择器: " + e.getMessage());
        }
    }

    private void readBackupLocal(Uri uri) {
        new Thread(() -> {
            try (InputStream is = getContentResolver().openInputStream(uri)) {
                if (is == null) throw new Exception("无法打开文件");
                String json = readAllText(is);
                runOnUiThread(() -> confirmRestore(json, "本地文件"));
            } catch (Exception e) {
                LogBus.add("本地备份读取失败: " + errText(e));
                setBackupStatus("读取失败: " + e.getMessage());
            }
        }, "backup-import").start();
    }

    private static String readAllText(InputStream is) throws Exception {
        java.io.ByteArrayOutputStream bos =
                new java.io.ByteArrayOutputStream();
        byte[] buf = new byte[16384];
        int n;
        while ((n = is.read(buf)) > 0) {
            bos.write(buf, 0, n);
            if (bos.size() > 10 * 1024 * 1024) {
                throw new Exception("文件过大 (>10MB), 不是备份文件");
            }
        }
        return bos.toString("UTF-8");
    }

    // 解析校验后弹窗确认才覆盖: 显示导出时间与节点数。
    private void confirmRestore(String json, String source) {
        final JSONObject root;
        try {
            root = new JSONObject(json);
            if (!"TsuXray".equals(root.optString("app"))
                    || !"backup".equals(root.optString("kind"))) {
                throw new Exception("不是 TsuXray 备份文件");
            }
            if (root.optInt("version", 0) > 1) {
                throw new Exception("备份版本太新, 先更新 App");
            }
            // 语义校验全量先行: 损坏备份在弹窗前就被拒, 旧配置完好。
            validateBackup(root);
        } catch (Exception e) {
            toast("恢复失败: " + e.getMessage());
            setBackupStatus("恢复失败: " + e.getMessage());
            return;
        }
        int nodeCount = 0;
        try {
            JSONObject item = root.getJSONObject("prefs")
                    .optJSONObject("nodes");
            if (item != null) {
                nodeCount = new JSONArray(item.optString("v")).length();
            }
        } catch (Exception ignored) {}
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("恢复备份")
                .setMessage("来源: " + source
                        + "\n导出时间: " + root.optString("exportedAt", "未知")
                        + "\n节点数: " + nodeCount
                        + "\n\n将覆盖当前全部节点与设置, 确定恢复?")
                .setPositiveButton("恢复", (d, w) -> applyBackup(root))
                .setNegativeButton("取消", null)
                .show();
    }

    // 已知键的期望类型 (s/i/b/l/f/set); 未知键返回 0 只做信封
    // 类型校验 (向前兼容新版本备份的未知设置)。
    private static char backupExpectedType(String k) {
        switch (k) {
            case "nodes": case "server": case "password": case "port":
            case "subUrl": case "bypass": case "dnsDirect":
            case "dnsProxy": case "fecTarget": case "manualRules":
            case "customXrayUrl": case "customGojniUrl":
            case "webdavUrl": case "webdavUser": case "xrayDlVersion":
                return 's';
            case "nodeSel": case "ruleMode": case "appMode":
            case "ipv6Mode": case "heartbeatMode": case "themeMode": case "memLimitMode":
            case "logLevel":
                return 'i';
            case "tun": case "bootStart": case "smartDns":
            case "residentWakeLock": case "memLimitNo64Migrated":
            case "memLimitDefaultFreeMigrated":
            case "dnsDirectDohMigrated":
            case "logLevelInfoMigrated": case "smartDnsOffMigrated":
            case "fecTargetMigrated001":
                return 'b';
            default:
                return 0;
        }
    }

    private static long backupIntegral(String k, Object v) throws Exception {
        if (!(v instanceof Number)) {
            throw new Exception("备份损坏: " + k + " 不是数字");
        }
        double d = ((Number) v).doubleValue();
        if (Double.isNaN(d) || Double.isInfinite(d)
                || d != Math.floor(d)) {
            throw new Exception("备份损坏: " + k + " 不是整数");
        }
        return ((Number) v).longValue();
    }

    // 恢复前语义校验 (删键之前全量完成): prefs 非空、每项信封
    // 类型与值类型一致、已知键类型/范围正确、nodes 结构合法。
    // 任一不过抛错, 调用方不得动现有配置。返回可恢复项数。
    private static int validateBackup(JSONObject root) throws Exception {
        JSONObject vals = root.optJSONObject("prefs");
        if (vals == null || vals.length() == 0) {
            throw new Exception("备份内容为空 (prefs 为空), 拒绝恢复");
        }
        if (vals.length() > 500) {
            throw new Exception("备份损坏: 配置项过多 (" + vals.length() + ")");
        }
        int count = 0;
        int nodeCount = -1;
        int nodeSelVal = -1;
        Iterator<String> it = vals.keys();
        while (it.hasNext()) {
            String k = it.next();
            if (k == null || k.isEmpty() || k.length() > 128) {
                throw new Exception("备份损坏: 配置键名不合法");
            }
            if (backupKeyExcluded(k)) continue;
            JSONObject item = vals.optJSONObject(k);
            if (item == null || !item.has("t") || !item.has("v")
                    || item.isNull("v")) {
                throw new Exception("备份损坏: " + k + " 缺类型/值");
            }
            Object tObj = item.opt("t");
            if (!(tObj instanceof String)
                    || !("s".equals(tObj) || "i".equals(tObj)
                            || "b".equals(tObj) || "l".equals(tObj)
                            || "f".equals(tObj) || "set".equals(tObj))) {
                throw new Exception("备份损坏: " + k + " 类型标记不合法");
            }
            String t = (String) tObj;
            char expect = backupExpectedType(k);
            if (expect != 0 && !t.equals(String.valueOf(expect))) {
                throw new Exception("备份损坏: " + k + " 类型应为 "
                        + expect + " 实际 " + t);
            }
            Object v = item.opt("v");
            switch (t) {
                case "s": {
                    if (!(v instanceof String)) {
                        throw new Exception("备份损坏: " + k + " 不是字符串");
                    }
                    String sv = (String) v;
                    if (sv.length() > 2 * 1024 * 1024) {
                        throw new Exception("备份损坏: " + k + " 过长");
                    }
                    if ("nodes".equals(k)) {
                        nodeCount = validateBackupNodes(sv);
                    } else if ("port".equals(k)) {
                        int port;
                        try {
                            port = Integer.parseInt(sv.trim());
                        } catch (Exception e) {
                            throw new Exception("备份损坏: port 不是数字");
                        }
                        if (port < 1 || port > 65535) {
                            throw new Exception("备份损坏: port 超范围");
                        }
                    } else if ("fecTarget".equals(k)
                            && !sv.trim().isEmpty()) {
                        // 与 normalizeFecTarget 同口径 (0, 0.1]。
                        try {
                            java.math.BigDecimal d =
                                    new java.math.BigDecimal(sv.trim());
                            if (d.signum() <= 0 || d.compareTo(
                                    new java.math.BigDecimal("0.1")) > 0) {
                                throw new Exception("备份损坏: "
                                        + "fecTarget 超范围");
                            }
                        } catch (NumberFormatException e) {
                            throw new Exception("备份损坏: "
                                    + "fecTarget 不是数字");
                        }
                    } else if (("subUrl".equals(k)
                            || "customXrayUrl".equals(k)
                            || "customGojniUrl".equals(k)
                            || "webdavUrl".equals(k))
                            && !sv.trim().isEmpty()
                            && !sv.trim().startsWith("http://")
                            && !sv.trim().startsWith("https://")) {
                        throw new Exception("备份损坏: " + k
                                + " 不是 http(s) 地址");
                    }
                    break;
                }
                case "i": {
                    long iv = backupIntegral(k, v);
                    if (iv < Integer.MIN_VALUE || iv > Integer.MAX_VALUE) {
                        throw new Exception("备份损坏: " + k + " 超 int 范围");
                    }
                    if ("nodeSel".equals(k)) {
                        if (iv < 0 || iv > 100000) {
                            throw new Exception("备份损坏: nodeSel 超范围");
                        }
                        nodeSelVal = (int) iv;
                    } else if (expect == 'i' && (iv < 0 || iv > 2)
                            && !("ipv6Mode".equals(k) && iv == 3)) {
                        // ruleMode/appMode/ipv6Mode/heartbeatMode/
                        // themeMode/logLevel 均为三档 0..2; 旧备份
                        // ipv6Mode=3 (旧隧道档) 放行, 读时迁到 2。
                        throw new Exception("备份损坏: " + k
                                + " 超范围 (应 0..2)");
                    }
                    break;
                }
                case "b":
                    if (!(v instanceof Boolean)) {
                        throw new Exception("备份损坏: " + k + " 不是布尔");
                    }
                    break;
                case "l":
                    backupIntegral(k, v);
                    break;
                case "f": {
                    if (!(v instanceof Number)) {
                        throw new Exception("备份损坏: " + k + " 不是数字");
                    }
                    double d = ((Number) v).doubleValue();
                    if (Double.isNaN(d) || Double.isInfinite(d)) {
                        throw new Exception("备份损坏: " + k + " 不是有限数");
                    }
                    break;
                }
                case "set": {
                    if (!(v instanceof JSONArray)) {
                        throw new Exception("备份损坏: " + k + " 不是数组");
                    }
                    JSONArray arr = (JSONArray) v;
                    for (int i = 0; i < arr.length(); i++) {
                        if (!(arr.opt(i) instanceof String)) {
                            throw new Exception("备份损坏: " + k
                                    + " 含非字符串元素");
                        }
                    }
                    break;
                }
                default:
                    throw new Exception("备份损坏: " + k + " 未知类型 " + t);
            }
            count++;
        }
        if (count == 0) {
            throw new Exception("备份无可恢复项, 拒绝恢复");
        }
        if (nodeSelVal >= 0 && nodeCount >= 0
                && nodeSelVal >= Math.max(1, nodeCount)) {
            throw new Exception("备份损坏: nodeSel 超出节点数");
        }
        return count;
    }

    // nodes 结构: 须为 JSONArray, 每节点为对象; server 必填非空
    // 字符串, type 若有须为已知类型 (旧节点无 type 按 tsubasa),
    // password/remark 若有须字符串, params 若有须对象且值标量,
    // fec/obfs/cc/streams/streamsUdp 若有须布尔, transport 若有须 auto/udp/tcp,
    // delayMs/delayAt 若有须数字。返回节点数。
    private static int validateBackupNodes(String sv) throws Exception {
        JSONArray arr;
        try {
            arr = new JSONArray(sv);
        } catch (Exception e) {
            throw new Exception("备份损坏: nodes 不是 JSON 数组");
        }
        if (arr.length() > 10000) {
            throw new Exception("备份损坏: 节点过多 (" + arr.length() + ")");
        }
        for (int i = 0; i < arr.length(); i++) {
            JSONObject n = arr.optJSONObject(i);
            if (n == null) {
                throw new Exception("备份损坏: 第 " + (i + 1)
                        + " 个节点不是对象");
            }
            Object server = n.opt("server");
            if (!(server instanceof String)
                    || ((String) server).trim().isEmpty()) {
                throw new Exception("备份损坏: 第 " + (i + 1)
                        + " 个节点 server 缺失/类型不对");
            }
            if (n.has("type")) {
                Object type = n.opt("type");
                if (!(type instanceof String)
                        || indexOf(NODE_TYPES, (String) type) < 0) {
                    throw new Exception("备份损坏: 第 " + (i + 1)
                            + " 个节点 type 不合法");
                }
            }
            for (String fk : new String[]{"password", "remark",
                    "fecTarget", "tunAddr"}) {
                if (n.has(fk) && !(n.opt(fk) instanceof String)) {
                    throw new Exception("备份损坏: 第 " + (i + 1)
                            + " 个节点 " + fk + " 不是字符串");
                }
            }
            if (n.has("fecTarget")
                    && !n.optString("fecTarget", "").trim().isEmpty()
                    && !validFecTarget(n.optString("fecTarget", ""))) {
                throw new Exception("备份损坏: 第 " + (i + 1)
                        + " 个节点 fecTarget 超范围");
            }
            if (n.has("params")) {
                JSONObject params = n.optJSONObject("params");
                if (params == null) {
                    throw new Exception("备份损坏: 第 " + (i + 1)
                            + " 个节点 params 不是对象");
                }
                Iterator<String> pk = params.keys();
                while (pk.hasNext()) {
                    Object pv = params.opt(pk.next());
                    if (!(pv instanceof String) && !(pv instanceof Number)
                            && !(pv instanceof Boolean)) {
                        throw new Exception("备份损坏: 第 " + (i + 1)
                                + " 个节点 params 含非标量值");
                    }
                }
            }
            for (String fk : new String[]{"fec", "obfs", "cc", "streams", "streamsUdp"}) {
                if (n.has(fk) && !(n.opt(fk) instanceof Boolean)) {
                    throw new Exception("备份损坏: 第 " + (i + 1)
                            + " 个节点 " + fk + " 不是布尔");
                }
            }
            if (n.has("transport")) {
                Object tr = n.opt("transport");
                // 大小写/旧传输值放行 (恢复时迁移 udp),
                // 不整份拒。
                if (!(tr instanceof String)
                        || !ViaGuard.isKnownTransport((String) tr)) {
                    throw new Exception("备份损坏: 第 " + (i + 1)
                            + " 个节点 transport 不合法");
                }
            }
            if (n.has("adv") && !(n.opt("adv") instanceof JSONObject)) {
                throw new Exception("备份损坏: 第 " + (i + 1)
                        + " 个节点 adv 不是对象");
            }
            for (String fk : new String[]{"advMode", "advToml"}) {
                if (n.has(fk) && !(n.opt(fk) instanceof String)) {
                    throw new Exception("备份损坏: 第 " + (i + 1)
                            + " 个节点 " + fk + " 不是字符串");
                }
            }
            for (String fk : new String[]{"delayMs", "delayAt"}) {
                if (n.has(fk) && !(n.opt(fk) instanceof Number)) {
                    throw new Exception("备份损坏: 第 " + (i + 1)
                            + " 个节点 " + fk + " 不是数字");
                }
            }
        }
        // advToml 全量校验 + via 修正预检 (大小写/转义 transport
        // 归一后判): via+非 udp 可修 (恢复时强制 udp) 不整份
        // 拒绝; 链密码冲突/via+TLS/advToml 坏才拒绝并指明节点。
        try {
            sanitizeBackupNodes(sv, null);
        } catch (Exception e) {
            throw new Exception("备份恢复拒绝: " + e.getMessage());
        }
        return arr.length();
    }

    // 当前可备份键快照 (恢复写入失败回滚用), Set 深拷贝。
    private Map<String, Object> snapshotBackupKeys() {
        Map<String, Object> snap = new HashMap<>();
        for (Map.Entry<String, ?> e : prefs.getAll().entrySet()) {
            if (backupKeyExcluded(e.getKey()) || e.getValue() == null) {
                continue;
            }
            Object v = e.getValue();
            if (v instanceof Set) v = new HashSet<>((Set<?>) v);
            snap.put(e.getKey(), v);
        }
        return snap;
    }

    private boolean restoreSnapshot(Map<String, Object> snap) {
        SharedPreferences.Editor ed = prefs.edit();
        for (String k : prefs.getAll().keySet()) {
            if (!backupKeyExcluded(k)) ed.remove(k);
        }
        for (Map.Entry<String, Object> e : snap.entrySet()) {
            Object v = e.getValue();
            if (v instanceof String) ed.putString(e.getKey(), (String) v);
            else if (v instanceof Integer) {
                ed.putInt(e.getKey(), (Integer) v);
            } else if (v instanceof Boolean) {
                ed.putBoolean(e.getKey(), (Boolean) v);
            } else if (v instanceof Long) ed.putLong(e.getKey(), (Long) v);
            else if (v instanceof Float) ed.putFloat(e.getKey(), (Float) v);
            else if (v instanceof Set) {
                Set<String> set = new HashSet<>();
                for (Object o : (Set<?>) v) set.add(String.valueOf(o));
                ed.putStringSet(e.getKey(), set);
            }
        }
        return ed.commit();
    }

    private void applyBackup(JSONObject root) {
        Map<String, Object> snapshot = null;
        try {
            // 校验在删键之前全量完成 (confirmRestore 已校验过,
            // 这里再校验一次防绕过), 损坏备份旧配置完好。
            int count = validateBackup(root);
            JSONObject vals = root.getJSONObject("prefs");
            snapshot = snapshotBackupKeys();
            SharedPreferences.Editor ed = prefs.edit();
            // 先删现有可备份键 (备份里没有的也清掉, 真恢复),
            // 瞬态键不动, 运行中核心不受影响。
            for (String k : prefs.getAll().keySet()) {
                if (!backupKeyExcluded(k)) ed.remove(k);
            }
            Iterator<String> it = vals.keys();
            while (it.hasNext()) {
                String k = it.next();
                if (backupKeyExcluded(k)) continue;
                JSONObject item = vals.getJSONObject(k);
                switch (item.getString("t")) {
                    case "s": {
                        String sv2 = item.getString("v");
                        if ("nodes".equals(k)) {
                            int[] changed = {0};
                            sv2 = sanitizeBackupNodes(sv2, changed);
                            if (changed[0] > 0)
                                LogBus.add("备份恢复: 已修正 "
                                        + changed[0] + " 个 via "
                                        + "节点 (传输改 UDP/链密码"
                                        + "只留一份)");
                        }
                        ed.putString(k, sv2);
                        break;
                    }
                    case "i": ed.putInt(k, item.getInt("v")); break;
                    case "b": ed.putBoolean(k, item.getBoolean("v")); break;
                    case "l": ed.putLong(k, item.getLong("v")); break;
                    case "f":
                        ed.putFloat(k, (float) item.getDouble("v")); break;
                    case "set": {
                        Set<String> set = new HashSet<>();
                        JSONArray arr = item.getJSONArray("v");
                        for (int i = 0; i < arr.length(); i++) {
                            set.add(arr.getString(i));
                        }
                        ed.putStringSet(k, set);
                        break;
                    }
                    default:
                        throw new Exception("备份损坏: 未知类型");
                }
            }
            if (!ed.commit()) throw new Exception("写入配置失败");
            snapshot = null; // 已落盘, 后续异常不再回滚
            boolean running = CoreService.running;
            LogBus.add("备份已恢复 (" + count + " 项配置)"
                    + (running ? ", 运行中请断开重连生效" : ""));
            toast(running ? "已恢复, 断开重连后生效" : "已恢复备份");
            // 设置页控件还是旧值, 不重建会被自动保存覆盖回去。
            recreate();
        } catch (Exception e) {
            // 写入阶段失败/异常: 回滚恢复前快照, 不留半恢复状态。
            if (snapshot != null) {
                boolean rolled = false;
                try { rolled = restoreSnapshot(snapshot); }
                catch (Exception ignored) {}
                LogBus.add("备份恢复失败已回滚快照: " + e.getMessage()
                        + (rolled ? "" : " (回滚写入也失败, 请检查配置)"));
            }
            toast("恢复失败: " + e.getMessage());
            setBackupStatus("恢复失败: " + e.getMessage());
        }
    }

    private String webdavFileUrl(String raw) throws Exception {
        String u = raw == null ? "" : raw.trim();
        if (!u.startsWith("http://") && !u.startsWith("https://")) {
            throw new Exception("WebDAV 地址要以 http:// 或 https:// 开头");
        }
        if (u.toLowerCase(Locale.US).endsWith(".json")) return u;
        if (!u.endsWith("/")) u += "/";
        return u + "tsuxray-backup.json";
    }

    private HttpURLConnection webdavConn(String url, String method,
            String user, String pass, Proxy proxy) throws Exception {
        HttpURLConnection c = (HttpURLConnection) (proxy != null
                ? new URL(url).openConnection(proxy)
                : new URL(url).openConnection());
        c.setRequestMethod(method);
        c.setConnectTimeout(10000);
        c.setReadTimeout(30000);
        c.setUseCaches(false);
        c.setInstanceFollowRedirects(true);
        c.setRequestProperty("User-Agent", "TsuXray");
        if (user != null && !user.isEmpty()) {
            String auth = Base64.encodeToString(
                    (user + ":" + (pass == null ? "" : pass))
                            .getBytes(StandardCharsets.UTF_8),
                    Base64.NO_WRAP);
            c.setRequestProperty("Authorization", "Basic " + auth);
        }
        return c;
    }

    // WebDAV 上传/恢复: 先直连 (局域网 NAS 只能直连), 失败再走
    // 临时 SOCKS 隧道 (公网服务器被墙时)。目录不存在自动 MKCOL。
    private void webdavBackup(boolean upload) {
        if (backupBusy) { toast("备份进行中"); return; }
        final String rawUrl = webdavUrlInput.getText().toString().trim();
        final String user = webdavUserInput.getText().toString().trim();
        final String pass = webdavPassInput.getText().toString();
        prefs.edit().putString("webdavUrl", rawUrl)
                .putString("webdavUser", user)
                .putString("webdavPass", pass).apply();
        final String fileUrl;
        try {
            fileUrl = webdavFileUrl(rawUrl);
        } catch (Exception e) {
            toast(e.getMessage());
            return;
        }
        backupBusy = true;
        setBackupStatus(upload ? "正在上传到 WebDAV…" : "正在从 WebDAV 下载…");
        new Thread(() -> {
            StringBuilder errors = new StringBuilder();
            try (UpdateSession sess = acquireUpdateSocks()) {
                Proxy socks = sess.port > 0 ? new Proxy(Proxy.Type.SOCKS,
                        new InetSocketAddress("127.0.0.1", sess.port)) : null;
                Proxy[] routes = socks != null
                        ? new Proxy[]{null, socks} : new Proxy[]{null};
                String[] names = {"直连", "临时SOCKS隧道"};
                for (int r = 0; r < routes.length; r++) {
                    try {
                        if (upload) {
                            webdavPut(fileUrl, user, pass, routes[r],
                                    buildBackupJson());
                            LogBus.add("备份已上传 WebDAV (" + names[r]
                                    + "): " + fileUrl);
                            setBackupStatus("已上传到 WebDAV (" + names[r] + ")");
                            runOnUiThread(() -> toast("已上传备份"));
                        } else {
                            String json = webdavGet(fileUrl, user, pass,
                                    routes[r]);
                            LogBus.add("已从 WebDAV 下载备份 (" + names[r] + ")");
                            setBackupStatus("已下载, 待确认恢复");
                            runOnUiThread(() ->
                                    confirmRestore(json, "WebDAV"));
                        }
                        return;
                    } catch (Exception e) {
                        if (errors.length() > 0) errors.append("; ");
                        errors.append(names[r]).append(" ")
                                .append(errText(e));
                    }
                }
                throw new Exception(errors.toString());
            } catch (Exception e) {
                LogBus.add("WebDAV 备份" + (upload ? "上传" : "下载")
                        + "失败: " + e.getMessage());
                setBackupStatus("失败: " + e.getMessage());
            } finally {
                backupBusy = false;
            }
        }, "backup-webdav").start();
    }

    private void webdavPut(String url, String user, String pass,
            Proxy proxy, String json) throws Exception {
        byte[] body = json.getBytes(StandardCharsets.UTF_8);
        for (int attempt = 0; attempt < 2; attempt++) {
            HttpURLConnection c = webdavConn(url, "PUT", user, pass, proxy);
            c.setDoOutput(true);
            c.setRequestProperty("Content-Type", "application/json");
            c.setFixedLengthStreamingMode(body.length);
            try (OutputStream os = c.getOutputStream()) {
                os.write(body);
            }
            int code = c.getResponseCode();
            c.disconnect();
            if (code >= 200 && code < 300) return;
            if ((code == 404 || code == 409) && attempt == 0) {
                // 父目录不存在: MKCOL 建一层再重试。
                String parent = url.substring(0, url.lastIndexOf('/') + 1);
                HttpURLConnection m = webdavConn(parent, "MKCOL",
                        user, pass, proxy);
                int mc = m.getResponseCode();
                m.disconnect();
                if (mc >= 200 && mc < 300 || mc == 405) continue;
                throw new Exception("建目录失败 HTTP " + mc
                        + ", 先在服务器上建好目录");
            }
            throw new Exception(webdavHttpError(code));
        }
    }

    private String webdavGet(String url, String user, String pass,
            Proxy proxy) throws Exception {
        HttpURLConnection c = webdavConn(url, "GET", user, pass, proxy);
        int code = c.getResponseCode();
        if (code < 200 || code >= 300) {
            c.disconnect();
            throw new Exception(code == 404
                    ? "服务器上还没有备份文件 (先上传一次)"
                    : webdavHttpError(code));
        }
        try (InputStream is = c.getInputStream()) {
            return readAllText(is);
        } finally {
            c.disconnect();
        }
    }

    private static String webdavHttpError(int code) {
        if (code == 401 || code == 403) {
            return "HTTP " + code + " 认证失败, 检查用户名/密码";
        }
        return "HTTP " + code;
    }

    private void toast(String s) {
        Toast.makeText(this, s, Toast.LENGTH_SHORT).show();
    }
}
