package cc.bgb.tsuxray;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.res.Configuration;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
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
import android.text.Editable;
import android.text.InputType;
import android.text.TextWatcher;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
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
import android.widget.PopupMenu;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.Switch;
import android.widget.TextView;
import android.widget.Toast;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedInputStream;
import java.io.BufferedReader;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URLDecoder;
import java.net.Proxy;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.zip.ZipEntry;
import java.util.zip.ZipInputStream;

public class MainActivity extends Activity {
    // 主题颜色变量, onCreate 时按日间/夜间模式赋值, 切换后 recreate 重绘。
    private static int BG, CARD, FIELD, TXT, SUB, ACCENT, GREEN;
    private static int TABBG, GOOD, BTNBG, SELROW, LOGTXT, LABEL2, HINT, BTNTXT2, SWITCHOFF, IDLEBTN;
    private static boolean darkTheme = true;
    private static final String[] THEME_MODES = {"跟随系统", "浅色", "深色"};

    private void applyThemeColors() {
        int mode = prefs.getInt("themeMode", 0);
        boolean sysDark = (getResources().getConfiguration().uiMode
                & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
        darkTheme = mode == 2 || (mode == 0 && sysDark);
        if (darkTheme) {
            BG = Color.rgb(18, 20, 26); CARD = Color.rgb(28, 31, 40);
            FIELD = Color.rgb(38, 42, 54); TXT = Color.rgb(230, 235, 242);
            SUB = Color.rgb(150, 160, 175); ACCENT = Color.rgb(120, 200, 255);
            GREEN = Color.rgb(46, 160, 90); TABBG = Color.rgb(24, 27, 35);
            GOOD = Color.rgb(120, 220, 160); BTNBG = Color.rgb(44, 84, 120);
            SELROW = Color.rgb(34, 52, 44); LOGTXT = Color.rgb(170, 220, 180);
            LABEL2 = Color.rgb(175, 185, 200); HINT = Color.rgb(155, 165, 180);
            BTNTXT2 = Color.rgb(180, 190, 205); SWITCHOFF = Color.rgb(90, 100, 118);
            IDLEBTN = Color.rgb(90, 98, 112);
        } else {
            BG = Color.rgb(244, 246, 250); CARD = Color.rgb(255, 255, 255);
            FIELD = Color.rgb(232, 236, 243); TXT = Color.rgb(24, 28, 36);
            SUB = Color.rgb(96, 106, 122); ACCENT = Color.rgb(0, 105, 190);
            GREEN = Color.rgb(34, 140, 76); TABBG = Color.rgb(255, 255, 255);
            GOOD = Color.rgb(20, 130, 70); BTNBG = Color.rgb(0, 105, 190);
            SELROW = Color.rgb(220, 242, 228); LOGTXT = Color.rgb(30, 90, 50);
            LABEL2 = Color.rgb(70, 80, 96); HINT = Color.rgb(130, 140, 155);
            BTNTXT2 = Color.rgb(50, 62, 80); SWITCHOFF = Color.rgb(170, 178, 190);
            IDLEBTN = Color.rgb(130, 140, 155);
        }
    }

    private int dialogTheme() {
        return darkTheme ? android.R.style.Theme_Material_Dialog_Alert
                : android.R.style.Theme_Material_Light_Dialog_Alert;
    }
    private static final String[] RULE_MODES = {"国内直连", "全局代理", "全局直连"};
    private static final String[] APP_MODES = {"全部应用", "白名单只代理选中", "绕过选中"};
    private static final String[] LOG_LEVELS = {"info", "warning", "error"};
    private static final String[] TRANSPORTS = {"auto", "udp", "tcp"};
    private static final String[] TRANSPORT_LABELS =
            {"自动 auto (UDP 优先, 失败切 TCP)", "仅 UDP", "仅 TCP"};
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
    private static final String VER_YAMABIKO = "yamabiko 1cdd0f5 (2026-12-16)";
    private static final String VER_TSUBASA = "tsubasa 9acd15d (v1.0.0-rc.2.5)";
    private static final String VER_XRAY_BUILTIN = "v26.11.9";
    private static final String VER_HEV = "hev-socks5-tunnel 2.21.0";

    private SharedPreferences prefs;
    private JSONArray nodes = new JSONArray();
    private int nodeSel = 0;

    private final View[] pages = new View[7]; // home, nodes, log, settings, apps, xray cores, yamabiko cores
    private final Button[] tabBtns = new Button[4];
    private int curTab = 0;

    // home
    private TextView homeState, homeNode, homeNodeType, homeRule, homeTransport;
    private TextView speedView, lossView, lossLabel, rttView, rttLabel, homeDelayNote;
    private Button toggleButton;
    private LinearLayout toggleBar;
    // nodes
    private LinearLayout nodeList;
    private boolean testingAll;
    // log
    private TextView logView;
    private ScrollView logScroll;
    // settings
    private EditText dnsDirectInput, dnsProxyInput, portInput;
    private Button xrayEntryBtn, yamaEntryBtn;
    private LinearLayout xrayCoreList, yamaCoreList;
    private TextView xrayCoreStatus, yamaCoreStatus;
    private EditText xrayCustomUrl, yamaCustomUrl;
    private final List<String[]> xrayReleases = new ArrayList<>(); // tag, assetUrl
    private final List<String[]> yamaReleases = new ArrayList<>(); // tag, assetUrl
    private Switch tunSwitch;
    private Switch bootSwitch;
    private Spinner ruleSpinner, appSpinner, logSpinner;
    private TextView appEntrySummary, versionView, updateView;
    // apps page
    private ListView appListView;
    private EditText appSearch;
    private Spinner appModeSpinner2;
    private final List<AppItem> allApps = new ArrayList<>();
    private final List<AppItem> shownApps = new ArrayList<>();
    private final Set<String> checkedPkgs = new HashSet<>();
    private AppAdapter appAdapter;

    private final Handler statusHandler = new Handler(Looper.getMainLooper());
    private long lastRx = -1, lastTx = -1, lastTime = 0;
    // 隧道延迟兜底: control stats 的 rtt/min_rtt 为 0 时, 经本机 SOCKS 实测。
    private final AtomicBoolean socksProbing = new AtomicBoolean(false);
    private volatile boolean controlRttValid = false;
    private volatile String fallbackRtt = "--";
    private volatile long fallbackRttAt = 0;
    private volatile long lastSocksProbeAt = 0;
    // control 轮询降频: 速度 1 秒差分, control 每 3 秒查一次, 中间显示缓存。
    private long lastControlPollAt = 0;
    private volatile String cachedLoss = "--";
    private volatile String cachedLossLabel = "丢包";
    private volatile String cachedRtt = "--";
    private String lastStatusDiagKey = "";
    private long lastStatusDiagAt = 0;
    // 配置变更自动重启: 多次改动合并成一次, 重启中再改则排队补一次。
    private boolean suppressAutoRestart = false;
    private boolean restartInProgress = false;
    private boolean restartQueued = false;
    private boolean pendingVpnRestart = false;
    private boolean activityResumed = false;
    private final Runnable autoRestartRunnable = this::doAutoRestart;
    private final Runnable tickRunnable = this::tickLoop;

    private static class AppItem {
        String name, pkg;
        Drawable icon;
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        applyThemeColors();
        migrateLegacyCore();
        loadNodes();
        loadChecked();

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(BG);

        FrameLayout container = new FrameLayout(this);
        container.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        pages[0] = buildHomePage();
        pages[1] = buildNodesPage();
        pages[2] = buildLogPage();
        pages[3] = buildSettingsPage();
        pages[4] = buildAppsPage();
        pages[5] = buildXrayCorePage();
        pages[6] = buildYamabikoCorePage();
        for (View p : pages) container.addView(p);
        root.addView(container);

        // 启动/停止大按钮固定在主页底部, 选项卡上方, 只在主页显示
        toggleBar = new LinearLayout(this);
        toggleBar.setOrientation(LinearLayout.VERTICAL);
        toggleBar.setBackgroundColor(BG);
        toggleBar.setPadding(dp(16), dp(6), dp(16), dp(10));
        toggleButton = new Button(this);
        toggleButton.setTextSize(20);
        toggleButton.setTypeface(Typeface.DEFAULT_BOLD);
        toggleButton.setTextColor(Color.WHITE);
        toggleButton.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(64)));
        toggleButton.setOnClickListener(v -> toggle());
        toggleBar.addView(toggleButton);
        root.addView(toggleBar);

        LinearLayout tabBar = new LinearLayout(this);
        tabBar.setOrientation(LinearLayout.HORIZONTAL);
        tabBar.setBackgroundColor(TABBG);
        String[] tabs = {"主页", "节点", "日志", "设置"};
        for (int i = 0; i < 4; i++) {
            Button b = new Button(this);
            b.setText(tabs[i]);
            b.setTextSize(15);
            b.setBackgroundColor(Color.TRANSPARENT);
            b.setLayoutParams(new LinearLayout.LayoutParams(0, dp(56), 1f));
            final int idx = i;
            b.setOnClickListener(v -> showTab(idx));
            tabBtns[i] = b;
            tabBar.addView(b);
        }
        root.addView(tabBar);
        setContentView(root);
        showTab(savedInstanceState == null ? 0 : savedInstanceState.getInt("tab", 0));
        refreshHome();
        rebuildNodeList();
        for (String line : LogBus.snapshot()) appendLog(line);
        LogBus.setListener(line -> runOnUiThread(() -> {
            appendLog(line);
            refreshHome();
        }));

        if (Build.VERSION.SDK_INT >= 33
                && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
                != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, 1);
        }
        maybeAutoCheckAppUpdate();
    }

    @Override
    protected void onSaveInstanceState(Bundle out) {
        super.onSaveInstanceState(out);
        out.putInt("tab", curTab);
    }

    // ---------- pages ----------

    private ScrollView scrollPage(LinearLayout inner) {
        inner.setOrientation(LinearLayout.VERTICAL);
        inner.setPadding(dp(16), dp(16), dp(16), dp(16));
        ScrollView sv = new ScrollView(this);
        sv.setBackgroundColor(BG);
        sv.addView(inner);
        sv.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        return sv;
    }

    private View buildHomePage() {
        LinearLayout page = new LinearLayout(this);
        TextView title = text("TsuXray", 24, TXT, true);
        page.addView(title);
        TextView sub = text("抗丢包隧道 · 规则分流", 13, SUB, false);
        sub.setPadding(0, dp(2), 0, dp(14));
        page.addView(sub);

        LinearLayout stateCard = card(page, "连接状态 (点卡片切换节点)");
        homeState = text("未连接", 22, SUB, true);
        stateCard.addView(homeState);
        homeNode = text("", 17, TXT, true);
        homeNode.setPadding(0, dp(8), 0, 0);
        stateCard.addView(homeNode);
        homeNodeType = text("", 14, ACCENT, false);
        homeNodeType.setPadding(0, dp(4), 0, 0);
        stateCard.addView(homeNodeType);
        homeRule = text("", 13, SUB, false);
        homeRule.setPadding(0, dp(4), 0, 0);
        stateCard.addView(homeRule);
        homeTransport = text("", 14, ACCENT, true);
        homeTransport.setPadding(0, dp(4), 0, 0);
        stateCard.addView(homeTransport);
        Button switchBtn = new Button(this);
        switchBtn.setText("切换节点 ›");
        switchBtn.setTextSize(15);
        switchBtn.setTextColor(TXT);
        switchBtn.setBackground(rounded(FIELD, dp(10)));
        LinearLayout.LayoutParams swlp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, dp(48));
        swlp.topMargin = dp(12);
        switchBtn.setLayoutParams(swlp);
        switchBtn.setOnClickListener(v -> showNodePicker());
        stateCard.addView(switchBtn);
        stateCard.setOnClickListener(v -> showNodePicker());

        LinearLayout stats = new LinearLayout(this);
        stats.setOrientation(LinearLayout.HORIZONTAL);
        speedView = statCell(stats, "速度 KB/s", "--", null);
        TextView[] lossLabelOut = new TextView[1];
        lossView = statCell(stats, "丢包", "--", lossLabelOut);
        lossLabel = lossLabelOut[0];
        TextView[] rttLabelOut = new TextView[1];
        rttView = statCell(stats, "延迟", "--", rttLabelOut);
        rttLabel = rttLabelOut[0];
        LinearLayout.LayoutParams stlp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        stlp.bottomMargin = dp(8);
        stats.setLayoutParams(stlp);
        page.addView(stats);

        homeDelayNote = text("", 12, SUB, false);
        homeDelayNote.setPadding(dp(4), 0, dp(4), dp(12));
        page.addView(homeDelayNote);
        return scrollPage(page);
    }

    private TextView statCell(LinearLayout parent, String label, String value,
                              TextView[] labelOut) {
        LinearLayout cell = new LinearLayout(this);
        cell.setOrientation(LinearLayout.VERTICAL);
        cell.setGravity(Gravity.CENTER);
        cell.setBackground(rounded(CARD, dp(14)));
        cell.setPadding(dp(6), dp(12), dp(6), dp(12));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f);
        lp.leftMargin = dp(4);
        lp.rightMargin = dp(4);
        cell.setLayoutParams(lp);
        TextView v = text(value, 15, GOOD, true);
        v.setGravity(Gravity.CENTER);
        v.setTypeface(Typeface.MONOSPACE);
        cell.addView(v);
        TextView l = text(label, 12, SUB, false);
        l.setGravity(Gravity.CENTER);
        l.setPadding(0, dp(4), 0, 0);
        cell.addView(l);
        if (labelOut != null) labelOut[0] = l;
        parent.addView(cell);
        return v;
    }

    private Button bigActionButton(String s) {
        Button b = new Button(this);
        b.setText(s);
        b.setTextSize(16);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setTextColor(Color.WHITE);
        b.setBackground(rounded(BTNBG, dp(12)));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                0, dp(54), 1f);
        lp.leftMargin = dp(4);
        lp.rightMargin = dp(4);
        lp.bottomMargin = dp(8);
        b.setLayoutParams(lp);
        return b;
    }

    private View buildNodesPage() {
        LinearLayout page = new LinearLayout(this);
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        head.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        TextView t = text("节点", 22, TXT, true);
        t.setLayoutParams(new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
        head.addView(t);
        Button menuBtn = new Button(this);
        menuBtn.setText("⋮");
        menuBtn.setTextSize(24);
        menuBtn.setTextColor(TXT);
        menuBtn.setBackground(rounded(FIELD, dp(12)));
        menuBtn.setLayoutParams(new LinearLayout.LayoutParams(dp(48), dp(48)));
        menuBtn.setOnClickListener(v -> {
            PopupMenu menu = new PopupMenu(this, v);
            menu.getMenu().add(0, 1, 0, "粘贴导入");
            menu.getMenu().add(0, 2, 1, "剪贴板导入");
            menu.getMenu().add(0, 3, 2, "订阅导入");
            menu.getMenu().add(0, 4, 3, "手动添加");
            menu.getMenu().add(0, 5, 4, "测全部延迟");
            menu.setOnMenuItemClickListener(item -> {
                switch (item.getItemId()) {
                    case 1: importLinkDialog(); return true;
                    case 2: importFromClipboard(); return true;
                    case 3: subscriptionDialog(); return true;
                    case 4: editNodeDialog(-1); return true;
                    case 5: testAllDelays(); return true;
                    default: return false;
                }
            });
            menu.show();
        });
        head.addView(menuBtn);
        head.setPadding(0, 0, 0, dp(12));
        page.addView(head);

        nodeList = new LinearLayout(this);
        nodeList.setOrientation(LinearLayout.VERTICAL);
        page.addView(nodeList);

        TextView note = text("点节点选中, 点延迟数字单测; 导入和测全部延迟在右上角菜单。",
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
        LinearLayout head = new LinearLayout(this);
        head.setOrientation(LinearLayout.HORIZONTAL);
        head.setGravity(Gravity.CENTER_VERTICAL);
        head.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        TextView t = text("日志", 22, TXT, true);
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
        head.addView(copy);
        Button clear = smallButton("清空");
        clear.setOnClickListener(v -> {
            LogBus.clear();
            logView.setText("");
        });
        head.addView(clear);
        head.setPadding(0, 0, 0, dp(10));
        page.addView(head);
        logView = new TextView(this);
        logView.setTextSize(11);
        logView.setTypeface(Typeface.MONOSPACE);
        logView.setTextColor(LOGTXT);
        logView.setTextIsSelectable(true);
        logScroll = new ScrollView(this);
        logScroll.setBackground(rounded(CARD, dp(14)));
        logScroll.setPadding(dp(12), dp(10), dp(12), dp(10));
        logScroll.addView(logView);
        logScroll.setLayoutParams(new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f));
        page.addView(logScroll);
        page.setLayoutParams(new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        return page;
    }

    private View buildSettingsPage() {
        LinearLayout page = new LinearLayout(this);
        page.addView(text("设置", 22, TXT, true));
        LinearLayout spacer = new LinearLayout(this);
        spacer.setLayoutParams(new LinearLayout.LayoutParams(1, dp(12)));
        page.addView(spacer);

        LinearLayout themeCard = card(page, "外观");
        themeCard.addView(label("日间/夜间模式"));
        Spinner themeSpinner = spinner(THEME_MODES, prefs.getInt("themeMode", 0));
        themeCard.addView(themeSpinner);
        themeSpinner.setOnItemSelectedListener(new ThemeSpinnerListener(this));

        LinearLayout dnsCard = card(page, "DNS");
        dnsCard.addView(label("直连 DNS"));
        dnsDirectInput = input(prefs.getString("dnsDirect", "223.5.5.5"), "223.5.5.5");
        dnsCard.addView(dnsDirectInput);
        dnsCard.addView(label("代理 DNS (DoH 地址或 IP)"));
        dnsProxyInput = input(prefs.getString("dnsProxy", "https://1.1.1.1/dns-query"),
                "https://1.1.1.1/dns-query");
        dnsCard.addView(dnsProxyInput);

        LinearLayout ruleCard = card(page, "规则与分应用");
        tunSwitch = switchRow(ruleCard, "TUN 全局模式 (局域网直连)",
                prefs.getBoolean("tun", true));
        ruleCard.addView(label("规则模式"));
        ruleSpinner = spinner(RULE_MODES, prefs.getInt("ruleMode", 0));
        ruleCard.addView(ruleSpinner);
        Button appEntry = new Button(this);
        appEntry.setTextColor(TXT);
        appEntry.setBackground(rounded(FIELD, dp(10)));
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
        logSpinner = spinner(LOG_LEVELS, prefs.getInt("logLevel", 1));
        coreCard.addView(logSpinner);
        Button battery = smallButton("忽略电池优化");
        battery.setOnClickListener(v -> requestIgnoreBattery());
        coreCard.addView(battery);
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
        yamaEntryBtn = smallButton("");
        yamaEntryBtn.setOnClickListener(v -> {
            saveSettingsQuiet();
            rebuildYamabikoCoreList();
            showTab(6);
        });
        verCard.addView(yamaEntryBtn);
        xrayEntryBtn = smallButton("");
        xrayEntryBtn.setOnClickListener(v -> {
            saveSettingsQuiet();
            rebuildXrayCoreList();
            showTab(5);
        });
        verCard.addView(xrayEntryBtn);
        updateView = text("", 13, SUB, false);
        updateView.setPadding(0, dp(6), 0, dp(6));
        verCard.addView(updateView);
        updateView.setText("App 当前版 " + currentVersionName()
                + ", 点检查更新看最新版");
        Button checkBtn = smallButton("检查更新 (App + 核心)");
        checkBtn.setOnClickListener(v -> checkUpdates());
        verCard.addView(checkBtn);
        TextView note = text("隧道核心默认源 bigcow666/yamabiko 的 GitHub releases"
                + "(自动编译), 也可自定义 URL 下载或本地导入;"
                + "hev 是 JNI 库不能热替换。下载/导入版经 linker64 执行, 起不来自动回退内置。",
                12, SUB, false);
        note.setPadding(0, dp(8), 0, 0);
        verCard.addView(note);
        refreshVersions();
        refreshAppEntry();
        attachSettingsListeners();
        return scrollPage(page);
    }

    private Button appEntryBtn;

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
        head.addView(t);
        head.setPadding(0, 0, 0, dp(10));
        page.addView(head);

        appModeSpinner2 = spinner(APP_MODES, prefs.getInt("appMode", 0));
        appModeSpinner2.setOnItemSelectedListener(new AppModeListener(this));
        page.addView(appModeSpinner2);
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

    private void showAppsPage() {
        for (int i = 0; i < pages.length; i++) pages[i].setVisibility(i == 4 ? View.VISIBLE : View.GONE);
        appModeSpinner2.setSelection(prefs.getInt("appMode", 0));
        if (allApps.isEmpty()) loadAppsAsync();
        else filterApps();
    }

    private void loadAppsAsync() {
        toast("加载应用列表…");
        new Thread(() -> {
            PackageManager pm = getPackageManager();
            List<ApplicationInfo> infos = pm.getInstalledApplications(0);
            List<AppItem> list = new ArrayList<>();
            for (ApplicationInfo ai : infos) {
                if (ai.packageName.equals(getPackageName())) continue;
                AppItem it = new AppItem();
                it.pkg = ai.packageName;
                CharSequence label = pm.getApplicationLabel(ai);
                it.name = label == null ? ai.packageName : label.toString();
                try { it.icon = pm.getApplicationIcon(ai); } catch (Exception ignored) {}
                list.add(it);
            }
            Collections.sort(list, (a, b) -> a.name.compareToIgnoreCase(b.name));
            runOnUiThread(() -> {
                allApps.clear();
                allApps.addAll(list);
                filterApps();
            });
        }, "load-apps").start();
    }

    private void filterApps() {
        String q = appSearch.getText().toString().trim().toLowerCase();
        shownApps.clear();
        for (AppItem it : allApps) {
            if (q.isEmpty() || it.name.toLowerCase().contains(q)
                    || it.pkg.toLowerCase().contains(q)) shownApps.add(it);
        }
        appAdapter.notifyDataSetChanged();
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

    private static class AppModeListener
            implements AdapterView.OnItemSelectedListener {
        private final MainActivity act;
        AppModeListener(MainActivity act) { this.act = act; }
        @Override public void onItemSelected(AdapterView<?> p, View v,
                                             int pos, long id) {
            if (pos != act.prefs.getInt("appMode", 0)) {
                act.prefs.edit().putInt("appMode", pos).apply();
                act.refreshAppEntry();
                act.scheduleAutoRestart("分应用模式变更");
            }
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
            icon.setImageDrawable(it.icon);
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
        if (appEntryBtn == null) return;
        int mode = prefs.getInt("appMode", 0);
        appEntryBtn.setText("分应用代理: " + APP_MODES[mode]
                + (mode == 0 ? "" : " (" + checkedPkgs.size() + " 个)") + "  ›");
    }

    // ---------- nodes ----------

    private void loadNodes() {
        try {
            String s = prefs.getString("nodes", "");
            if (s != null && !s.isEmpty()) nodes = new JSONArray(s);
        } catch (Exception ignored) { nodes = new JSONArray(); }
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
            nodeList.addView(text("暂无节点, 点右上角菜单导入或添加", 14, SUB, false));
            return;
        }
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n == null) continue;
            final int idx = i;
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.HORIZONTAL);
            row.setGravity(Gravity.CENTER_VERTICAL);
            row.setBackground(rounded(i == nodeSel ? SELROW : CARD, dp(14)));
            row.setPadding(dp(16), dp(12), dp(8), dp(12));
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            lp.bottomMargin = dp(10);
            row.setLayoutParams(lp);
            LinearLayout texts = new LinearLayout(this);
            texts.setOrientation(LinearLayout.VERTICAL);
            texts.setLayoutParams(new LinearLayout.LayoutParams(0,
                    ViewGroup.LayoutParams.WRAP_CONTENT, 1f));
            texts.addView(text((i == nodeSel ? "● " : "○ ") + n.optString("remark", "节点"),
                    16, TXT, true));
            String summary = nodeSummary(n);
            if ("tsubasa".equals(nodeType(n))) {
                summary += "\nFEC " + (nodeFec(n) ? "开" : "关")
                        + " · 混淆 " + (nodeObfs(n) ? "开" : "关")
                        + " · " + nodeTransport(n);
            }
            texts.addView(text(summary, 13, SUB, false));
            row.addView(texts);
            TextView delay = text(delayText(n, true), 14,
                    delayColor(n), true);
            delay.setTypeface(Typeface.MONOSPACE);
            delay.setGravity(Gravity.CENTER);
            delay.setPadding(dp(6), dp(10), dp(6), dp(10));
            delay.setOnClickListener(v -> testOneDelay(idx));
            row.addView(delay);
            Button edit = smallButton("编辑");
            edit.setOnClickListener(v -> editNodeDialog(idx));
            row.addView(edit);
            Button del = smallButton("删除");
            del.setOnClickListener(v -> {
                boolean wasSelected = idx == nodeSel;
                nodes.remove(idx);
                if (idx < nodeSel) nodeSel--;
                if (nodeSel >= nodes.length()) nodeSel = Math.max(0, nodes.length() - 1);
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
            });
            row.addView(del);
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

    // ---------- 节点延迟 (手动 TCP 连接计时, 结果存节点 JSON 随 prefs 持久化) ----------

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

    // TCP 连接计时 (含 DNS 解析)。隧道节点 UDP 无响应, 同样测 TCP 连通。
    private static long tcpDelayMs(JSONObject n) {
        Socket sock = new Socket();
        try {
            String[] hp = splitHostPort(n.optString("server", ""));
            long t0 = System.nanoTime();
            sock.connect(new InetSocketAddress(hp[0],
                    Integer.parseInt(hp[1])), 3000);
            long ms = (System.nanoTime() - t0) / 1000000L;
            return Math.max(1, ms);
        } catch (Exception e) {
            return -1;
        } finally {
            try { sock.close(); } catch (Exception ignored) {}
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
        toast("测全部延迟中 (TCP 连接计时)…");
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
        form.setPadding(dp(20), dp(8), dp(20), dp(12));
        form.setBackgroundColor(CARD);
        int typeIdx = Math.max(0, indexOf(NODE_TYPES, oldType));
        Spinner typeSpinner = spinner(NODE_TYPE_LABELS, typeIdx);
        EditText remark = input(old == null ? "" : old.optString("remark", ""), "备注, 如 新加坡");
        EditText server = input(old == null ? "" : old.optString("server", ""), "IP:20000 或 域名:443");
        EditText password = input(old == null ? "" : old.optString("password", ""), "密码 / UUID (SOCKS 可填 user:pass)");

        // 隧道节点表单: FEC/混淆/传输, 新建默认开/开/auto。
        LinearLayout tunnelForm = new LinearLayout(this);
        tunnelForm.setOrientation(LinearLayout.VERTICAL);
        boolean initFec = old != null ? nodeFec(old) : true;
        boolean initObfs = old != null ? nodeObfs(old) : true;
        String initTransport = old != null ? nodeTransport(old) : "auto";
        Switch nodeFecSwitch = switchRow(tunnelForm, "FEC 纠错", initFec);
        Switch nodeObfsSwitch = switchRow(tunnelForm, "混淆 obfs", initObfs);
        tunnelForm.addView(label("传输方式"));
        Spinner nodeTransportSpinner = spinner(TRANSPORT_LABELS,
                transportIndex(initTransport));
        tunnelForm.addView(nodeTransportSpinner);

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
        rows.put("pbk", fieldRow(proxyForm, "pbk (Reality 公钥)", pbk));
        EditText sid = input(fields.optString("sid", ""), "Reality shortId");
        rows.put("sid", fieldRow(proxyForm, "sid (Reality shortId)", sid));
        EditText spx = input(fields.optString("spx", ""), "spiderX, 如 /");
        rows.put("spx", fieldRow(proxyForm, "spx (spiderX)", spx));
        Spinner fpSpinner = valueSpinner(FP_VALUES,
                fields.optString("fp", ""));
        rows.put("fp", fieldRow(proxyForm, "指纹 fp (uTLS)", fpSpinner));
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
        rows.put("advanced", fieldRow(proxyForm,
                "高级参数 (其余 params, 原样保留)", advanced));

        NodeFormListener formListener = new NodeFormListener(this,
                typeSpinner, netSpinner, secSpinner, tunnelForm, proxyForm,
                rows);
        typeSpinner.setOnItemSelectedListener(formListener);
        netSpinner.setOnItemSelectedListener(formListener);
        secSpinner.setOnItemSelectedListener(formListener);
        updateNodeFormVisibility(typeSpinner, netSpinner, secSpinner,
                tunnelForm, proxyForm, rows);

        form.addView(label("类型")); form.addView(typeSpinner);
        form.addView(label("备注")); form.addView(remark);
        form.addView(label("服务器地址:端口")); form.addView(server);
        form.addView(label("密码 / UUID")); form.addView(password);
        form.addView(tunnelForm);
        form.addView(proxyForm);
        ScrollView sv = new ScrollView(this);
        sv.addView(form);
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle(idx >= 0 ? "编辑节点" : "新增节点")
                .setView(sv)
                .setPositiveButton("保存", (d, w) -> {
                    String srv = server.getText().toString().trim();
                    String type = NODE_TYPES[typeSpinner.getSelectedItemPosition()];
                    try {
                        splitHostPort(srv);
                        JSONObject n = new JSONObject();
                        String r = remark.getText().toString().trim();
                        n.put("type", type);
                        n.put("remark", r.isEmpty() ? hostOf(srv) : r);
                        n.put("server", srv);
                        n.put("password", password.getText().toString());
                        if ("tsubasa".equals(type)) {
                            // 隧道不用 params, 原样保留不丢。
                            n.put("params", new JSONObject(
                                    oldParams.toString()));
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
                            n.put("params", assembleParams(oldParams,
                                    advancedParams, visible));
                        }
                        n.put("fec", nodeFecSwitch.isChecked());
                        n.put("obfs", nodeObfsSwitch.isChecked());
                        n.put("transport", TRANSPORTS[
                                nodeTransportSpinner.getSelectedItemPosition()]);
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
                    } catch (Exception e) { toast("保存失败: " + e.getMessage()); }
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private static String hostOf(String server) {
        int c = server.lastIndexOf(':');
        return c > 0 ? server.substring(0, c) : server;
    }

    // ---------- tabs / home ----------

    private void showTab(int idx) {
        curTab = idx;
        if (toggleBar != null) {
            toggleBar.setVisibility(idx == 0 ? View.VISIBLE : View.GONE);
        }
        saveSettingsQuiet();
        for (int i = 0; i < pages.length; i++)
            pages[i].setVisibility(i == idx ? View.VISIBLE : View.GONE);
        for (int i = 0; i < 4; i++)
            tabBtns[i].setTextColor(i == idx ? ACCENT : SUB);
        if (idx == 0) refreshHome();
        if (idx == 1) rebuildNodeList();
    }

    private void refreshHome() {
        if (homeState == null) return;
        boolean running = CoreService.running;
        homeState.setText(running ? "已连接" : "未连接");
        homeState.setTextColor(running ? GOOD : SUB);
        JSONObject n = selNode();
        homeNode.setText(n == null ? "暂无节点, 去节点页添加/导入"
                : n.optString("remark", "节点"));
        if (homeNodeType != null) {
            homeNodeType.setText(n == null ? ""
                    : "类型: " + nodeSummary(n));
        }
        int mode = prefs.getInt("ruleMode", 0);
        homeRule.setText("规则: " + RULE_MODES[Math.min(mode, 2)]
                + (prefs.getBoolean("tun", true) ? " · TUN 全局" : " · 纯 SOCKS"));
        boolean tunnel = n != null && "tsubasa".equals(nodeType(n));
        refreshTransportLabel(tunnel, running);
        if (rttLabel != null) {
            rttLabel.setText(tunnel && running
                    ? "延迟·隧道实测" : "延迟·手动测速");
        }
        if (homeDelayNote != null) {
            homeDelayNote.setText(tunnel
                    ? "延迟说明: 隧道节点连接后自动实测 (隧道往返, 每秒刷新);"
                            + "未连接时显示节点页手动测速值。"
                    : "延迟说明: 普通节点显示手动测速值, 去节点页点「测全部延迟」更新;"
                            + "丢包只隧道节点有。");
        }
        if (!running || !tunnel) {
            // 未连接或普通节点: 主页延迟显示手动测速值, 不等自动实测
            if (rttView != null) {
                rttView.setText(n == null ? "--" : delayText(n, false));
            }
            if (!tunnel && lossView != null) lossView.setText("--");
            if (!tunnel && lossLabel != null) lossLabel.setText("丢包");
        }
        if (toggleButton != null) {
            toggleButton.setText(running ? "■ 停止" : "▶ 启动");
            toggleButton.setBackground(rounded(running ? GREEN : IDLEBTN, dp(14)));
        }
    }

    private void refreshTransportLabel(boolean tunnel, boolean running) {
        if (homeTransport == null) return;
        if (!tunnel || !running) {
            homeTransport.setVisibility(View.GONE);
            return;
        }
        homeTransport.setVisibility(View.VISIBLE);
        String t = CoreService.tunnelTransport;
        if ("udp".equals(t)) homeTransport.setText("隧道 UDP");
        else if ("tcp-fallback".equals(t)) homeTransport.setText("隧道 TCP 回退");
        else if ("tcp".equals(t)) homeTransport.setText("隧道 TCP");
        else homeTransport.setText("隧道连接中…");
    }

    private void showNodePicker() {
        if (nodes.length() == 0) {
            toast("暂无节点, 先添加/导入");
            showTab(1);
            return;
        }
        String[] items = new String[nodes.length()];
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n == null) { items[i] = "?"; continue; }
            items[i] = n.optString("remark", "节点") + "  ·  "
                    + nodeSummary(n) + "  ·  "
                    + delayText(n, true);
        }
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("切换节点")
                .setSingleChoiceItems(items, nodeSel, (d, which) -> {
                    boolean changed = nodeSel != which;
                    nodeSel = which;
                    saveNodes();
                    rebuildNodeList();
                    refreshHome();
                    JSONObject n = selNode();
                    toast("已选中 " + (n == null ? ""
                            : n.optString("remark", "") + " ("
                                    + nodeTypeLabel(nodeType(n)) + ")"));
                    d.dismiss();
                    if (changed) scheduleAutoRestart("切换节点");
                })
                .setNeutralButton("去节点页", (d, w) -> showTab(1))
                .setNegativeButton("取消", null)
                .show();
    }

    @Override
    protected void onResume() {
        super.onResume();
        // 从「允许安装未知应用」设置回来后, 续上刚才下好的更新包安装。
        String pending = prefs.getString("pendingInstallApk", "");
        if (!pending.isEmpty() && Build.VERSION.SDK_INT >= 26
                && getPackageManager().canRequestPackageInstalls()) {
            prefs.edit().remove("pendingInstallApk").apply();
            File f = new File(pending);
            if (f.isFile()) launchInstaller(f);
        }
        activityResumed = true;
        refreshHome();
        statusHandler.removeCallbacks(tickRunnable);
        statusHandler.post(tickRunnable);
        if (restartQueued && CoreService.running && !restartInProgress) {
            restartQueued = false;
            scheduleAutoRestart("回到前台补重启");
        }
    }

    @Override
    protected void onPause() {
        activityResumed = false;
        saveSettingsQuiet();
        statusHandler.removeCallbacks(tickRunnable);
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        LogBus.setListener(null);
        super.onDestroy();
    }

    private void tickLoop() {
        pollStatus();
        statusHandler.postDelayed(tickRunnable, 1000);
    }

    private void pollStatus() {
        int uid = Process.myUid();
        long rx = TrafficStats.getUidRxBytes(uid);
        long tx = TrafficStats.getUidTxBytes(uid);
        long now = System.currentTimeMillis();
        String up = "--", down = "--";
        if (lastRx >= 0 && rx >= lastRx && tx >= lastTx && now > lastTime) {
            double sec = (now - lastTime) / 1000.0;
            down = String.format(java.util.Locale.US, "%.0f", (rx - lastRx) / 1024.0 / sec);
            up = String.format(java.util.Locale.US, "%.0f", (tx - lastTx) / 1024.0 / sec);
        }
        lastRx = rx; lastTx = tx; lastTime = now;
        final String speed = "↑" + up + " ↓" + down;
        JSONObject sel = selNode();
        boolean tunnel = sel != null && "tsubasa".equals(nodeType(sel));
        refreshTransportLabel(tunnel, CoreService.running);
        if (!CoreService.running || !tunnel) {
            // 普通节点没有隧道控制面: 延迟显示手动测速值, 丢包无数据
            controlRttValid = false;
            fallbackRtt = "--";
            fallbackRttAt = 0;
            lastSocksProbeAt = 0;
            lastControlPollAt = 0;
            cachedLoss = "--";
            cachedLossLabel = "丢包";
            cachedRtt = "--";
            speedView.setText(speed);
            lossView.setText("--");
            if (lossLabel != null) lossLabel.setText("丢包");
            rttView.setText(sel == null ? "--" : delayText(sel, false));
            if (rttLabel != null) rttLabel.setText("延迟·手动测速");
            return;
        }
        if (rttLabel != null) rttLabel.setText("延迟·隧道实测");
        speedView.setText(speed);
        maybeSocksProbe();
        // control 每 3 秒查一次; 未到时间只刷新速度, 丢包/延迟显示缓存。
        if (now - lastControlPollAt < 3000) {
            lossView.setText(cachedLoss);
            if (lossLabel != null) lossLabel.setText(cachedLossLabel);
            rttView.setText(!"--".equals(cachedRtt) ? cachedRtt
                    : (now - fallbackRttAt < 30000 ? fallbackRtt : "--"));
            return;
        }
        lastControlPollAt = now;
        new Thread(() -> {
            String loss = "--", lossLabelText = "丢包", rtt = "--";
            try {
                HttpURLConnection c = (HttpURLConnection) new URL(
                        "http://127.0.0.1:9301/status").openConnection();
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
                JSONObject stats = root.optJSONObject("stats");
                if (stats == null) {
                    statusDiag("stats-missing",
                            "延迟诊断: control /status 无 stats, 原始响应="
                                    + truncate(sb.toString(), 500));
                }
                if (stats != null && stats.has("loss_pct")) {
                    long delivered = Math.max(0, stats.optLong("delivered", 0));
                    long recovered = Math.max(0, stats.optLong("recovered", 0));
                    boolean unmeasured = (stats.has("received")
                            && stats.optLong("received", 0) == 0)
                            || (stats.has("delivered")
                            && delivered == 0 && recovered == 0);
                    if (!unmeasured) {
                        double lossPct = stats.optDouble("loss_pct", 0);
                        if (lossPct == 0 && recovered > 0) {
                            // streams 模式核心不测 loss_pct；用 FEC 已恢复包占比
                            // 表示实际发生并被恢复的丢包，原始 stats 仍进诊断日志。
                            double recoveredPct = recovered * 100.0
                                    / (delivered + recovered);
                            loss = String.format(java.util.Locale.US, "%.1f%%",
                                    recoveredPct);
                            lossLabelText = "丢包·已恢复";
                        } else {
                            loss = String.format(java.util.Locale.US, "%.1f%%",
                                    lossPct);
                        }
                    }
                    double r = stats.optDouble("rtt_ms", 0);
                    if (r <= 0) r = stats.optDouble("min_rtt_ms", 0);
                    if (r > 0) {
                        rtt = String.format(java.util.Locale.US, "%.0f ms", r);
                    }
                }
                JSONArray paths = root.optJSONArray("paths");
                if (paths != null && paths.length() > 0) {
                    double bestLoss = -1;
                    long bestRtt = -1;
                    for (int i = 0; i < paths.length(); i++) {
                        JSONObject pa = paths.optJSONObject(i);
                        if (pa == null || pa.optBoolean("dead", false)) continue;
                        if (pa.has("received") && pa.optLong("received", 0) == 0) continue;
                        if (pa.has("loss")) {
                            double l = pa.optDouble("loss", 0) * 100;
                            if (bestLoss < 0 || l < bestLoss) bestLoss = l;
                        }
                        long r = pa.optLong("rtt_ms", -1);
                        if (r > 0 && (bestRtt < 0 || r < bestRtt)) bestRtt = r;
                    }
                    if (bestLoss >= 0) {
                        loss = String.format(java.util.Locale.US, "%.1f%%", bestLoss);
                        lossLabelText = "丢包";
                    }
                    if (bestRtt > 0) rtt = bestRtt + " ms";
                }
                controlRttValid = !"--".equals(rtt);
                if (stats != null) {
                    statusDiag(controlRttValid ? "stats-ok" : "stats-zero",
                            "延迟诊断: control stats=" + truncate(stats.toString(), 500)
                                    + ", paths=" + (paths == null ? 0 : paths.length())
                                    + ", 解析延迟=" + rtt + ", 解析丢包=" + loss
                                    + " (" + lossLabelText + ")"
                                    + (controlRttValid ? ""
                                            : ", 改用 SOCKS+HTTP HEAD 首字节兜底实测"));
                }
            } catch (Exception e) {
                controlRttValid = false;
                statusDiag("control-error:" + e.getClass().getSimpleName(),
                        "延迟诊断: control 127.0.0.1:9301/status 请求失败: "
                                + e.getClass().getSimpleName()
                                + (e.getMessage() == null ? "" : ": " + e.getMessage())
                                + ", 改用 SOCKS+HTTP HEAD 首字节兜底实测");
            }
            final String lossF = loss;
            final String lossLabelF = lossLabelText;
            final String rttF = !"--".equals(rtt) ? rtt
                    : (System.currentTimeMillis() - fallbackRttAt < 30000
                            ? fallbackRtt : "--");
            cachedLoss = lossF;
            cachedLossLabel = lossLabelF;
            cachedRtt = rtt;
            runOnUiThread(() -> {
                lossView.setText(lossF);
                if (lossLabel != null) lossLabel.setText(lossLabelF);
                rttView.setText(rttF);
            });
        }, "status-poll").start();
    }

    // 同类诊断最多每 60 秒写一次; 类别变化时立即写, 避免每秒轮询刷屏。
    private void statusDiag(String key, String message) {
        long now = System.currentTimeMillis();
        synchronized (this) {
            if (key.equals(lastStatusDiagKey) && now - lastStatusDiagAt < 60000) {
                return;
            }
            lastStatusDiagKey = key;
            lastStatusDiagAt = now;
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

    // control stats 没给出 RTT 时的兜底: 每 15 秒经本机 SOCKS5 连
    // 1.1.1.1:80 发 HTTP HEAD, 等响应首字节计时。yamabiko 可能本地
    // 立即回 SOCKS CONNECT 成功, 只测 CONNECT 会变成本机握手时间;
    // 等 HTTP 响应首字节才包含经隧道到目标再返回的真实往返。
    private void maybeSocksProbe() {
        if (controlRttValid) return;
        long now = System.currentTimeMillis();
        if (now - lastSocksProbeAt < 15000) return;
        if (!socksProbing.compareAndSet(false, true)) return;
        lastSocksProbeAt = now;
        final int port = socksPortPref();
        new Thread(() -> {
            try {
                long ms = socksHttpHeadProbe(port);
                fallbackRtt = ms + " ms";
                fallbackRttAt = System.currentTimeMillis();
                statusDiag("fallback-ok",
                        "延迟诊断: SOCKS 127.0.0.1:" + port
                                + " -> HTTP HEAD 1.1.1.1:80 首字节兜底实测=" + ms + " ms");
                runOnUiThread(() -> {
                    JSONObject sel = selNode();
                    if (CoreService.running && sel != null
                            && "tsubasa".equals(nodeType(sel))
                            && !controlRttValid) {
                        rttView.setText(fallbackRtt);
                        if (rttLabel != null) rttLabel.setText("延迟·隧道实测");
                    }
                });
            } catch (Exception e) {
                fallbackRtt = "--";
                fallbackRttAt = 0;
                statusDiag("fallback-error:" + e.getClass().getSimpleName(),
                        "延迟诊断: SOCKS 127.0.0.1:" + port
                                + " -> HTTP HEAD 1.1.1.1:80 首字节兜底实测失败: "
                                + e.getClass().getSimpleName()
                                + (e.getMessage() == null ? "" : ": " + e.getMessage()));
            } finally {
                socksProbing.set(false);
            }
        }, "socks-rtt-probe").start();
    }

    private static long socksHttpHeadProbe(int port) throws Exception {
        long start = System.nanoTime();
        try (Socket sock = new Socket()) {
            sock.connect(new InetSocketAddress("127.0.0.1", port), 1500);
            sock.setSoTimeout(3000);
            OutputStream out = sock.getOutputStream();
            InputStream in = sock.getInputStream();
            // SOCKS5 greeting: VER=5, one method, NO AUTH.
            out.write(new byte[]{0x05, 0x01, 0x00});
            out.flush();
            byte[] greeting = readExactly(in, 2);
            if (greeting[0] != 0x05 || greeting[1] != 0x00) {
                throw new IllegalStateException("SOCKS greeting rejected");
            }
            // CONNECT 1.1.1.1:80 (IPv4).
            out.write(new byte[]{0x05, 0x01, 0x00, 0x01,
                    0x01, 0x01, 0x01, 0x01, 0x00, 0x50});
            out.flush();
            byte[] head = readExactly(in, 4);
            if (head[0] != 0x05) {
                throw new IllegalStateException("SOCKS reply version " + head[0]);
            }
            if (head[1] != 0x00) {
                throw new IllegalStateException("SOCKS CONNECT rep=" + head[1]);
            }
            int atyp = head[3] & 0xFF;
            if (atyp == 0x01) {
                readExactly(in, 6); // IPv4 + port
            } else if (atyp == 0x03) {
                int len = in.read();
                if (len < 0) throw new IllegalStateException("SOCKS reply truncated");
                readExactly(in, len + 2); // domain + port
            } else if (atyp == 0x04) {
                readExactly(in, 18); // IPv6 + port
            } else {
                throw new IllegalStateException("SOCKS reply atyp=" + atyp);
            }
            // SOCKS 成功可能只是 yamabiko 本地回的, 不代表已到目标。
            // 发 HTTP HEAD 并等响应首字节, 这才走完整条隧道往返。
            out.write(("HEAD / HTTP/1.1\r\n"
                    + "Host: one.one.one.one\r\n"
                    + "User-Agent: TsuXray/1.0\r\n"
                    + "Connection: close\r\n\r\n")
                    .getBytes(StandardCharsets.US_ASCII));
            out.flush();
            int first = in.read();
            if (first < 0) {
                throw new IllegalStateException("HTTP HEAD 无响应");
            }
            if (first != 'H') {
                throw new IllegalStateException(
                        "HTTP HEAD 响应首字节异常: " + first);
            }
            return Math.max(1, (System.nanoTime() - start) / 1000000L);
        }
    }

    private static byte[] readExactly(InputStream in, int n) throws Exception {
        byte[] buf = new byte[n];
        int off = 0;
        while (off < n) {
            int r = in.read(buf, off, n - off);
            if (r < 0) throw new IllegalStateException("SOCKS reply truncated");
            off += r;
        }
        return buf;
    }

    // ---------- settings / toggle ----------

    private String settingsSignature() {
        return prefs.getString("dnsDirect", "223.5.5.5") + "|"
                + prefs.getString("dnsProxy", "https://1.1.1.1/dns-query") + "|"
                + prefs.getString("port", "1080") + "|"
                + prefs.getBoolean("tun", true) + "|"
                + prefs.getInt("ruleMode", 0) + "|"
                + prefs.getInt("logLevel", 1) + "|"
                + prefs.getInt("appMode", 0);
    }

    private void attachSettingsListeners() {
        AdapterView.OnItemSelectedListener spinnerListener =
                new SettingsSpinnerListener(this);
        ruleSpinner.setOnItemSelectedListener(spinnerListener);
        logSpinner.setOnItemSelectedListener(spinnerListener);
        for (Switch sw : new Switch[]{tunSwitch}) {
            sw.setOnCheckedChangeListener((b, checked) -> saveSettings());
        }
        if (bootSwitch != null) {
            // 只存开关, 不触发核心自动重启。
            bootSwitch.setOnCheckedChangeListener((b, checked) ->
                    prefs.edit().putBoolean("bootStart", checked).apply());
        }
        // DNS/端口在输入框失焦时保存并自动重启, 避免逐字输入反复重启。
        View.OnFocusChangeListener focusListener = (v, hasFocus) -> {
            if (!hasFocus) saveSettings();
        };
        dnsDirectInput.setOnFocusChangeListener(focusListener);
        dnsProxyInput.setOnFocusChangeListener(focusListener);
        portInput.setOnFocusChangeListener(focusListener);
    }

    private void saveSettings() {
        if (dnsDirectInput == null) return;
        String before = settingsSignature();
        prefs.edit()
                .putString("dnsDirect", dnsDirectInput.getText().toString().trim())
                .putString("dnsProxy", dnsProxyInput.getText().toString().trim())
                .putString("port", portInput.getText().toString().trim())
                .putBoolean("tun", tunSwitch.isChecked())
                .putInt("ruleMode", ruleSpinner.getSelectedItemPosition())
                .putInt("logLevel", logSpinner == null
                        ? prefs.getInt("logLevel", 1)
                        : logSpinner.getSelectedItemPosition())
                .putInt("appMode", appModeSpinner2 == null
                        ? prefs.getInt("appMode", 0)
                        : appModeSpinner2.getSelectedItemPosition())
                .apply();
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
        LogBus.add("配置变更 (" + reason + "), 将自动重启生效");
        if (restartInProgress) {
            restartQueued = true;
            return;
        }
        statusHandler.removeCallbacks(autoRestartRunnable);
        statusHandler.postDelayed(autoRestartRunnable, 700);
    }

    private void cancelAutoRestart() {
        statusHandler.removeCallbacks(autoRestartRunnable);
        restartInProgress = false;
        restartQueued = false;
        pendingVpnRestart = false;
    }

    private void doAutoRestart() {
        if (!CoreService.running || restartInProgress) return;
        if (!activityResumed) {
            // 后台启动前台服务受限, 回到前台再重启。
            restartQueued = true;
            return;
        }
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
        statusHandler.postDelayed(() -> {
            restartInProgress = false;
            if (CoreService.running) {
                toast("配置已更新, 已重启生效");
                LogBus.add("配置已更新, 已重启生效");
            } else {
                toast("自动重启失败, 看日志");
            }
            refreshHome();
            if (restartQueued) {
                restartQueued = false;
                scheduleAutoRestart("重启期间又有配置变更");
            }
        }, 2500);
    }

    private void toggle() {
        if (CoreService.running) {
            cancelAutoRestart();
            Intent i = new Intent(this, CoreService.class);
            i.setAction(CoreService.ACTION_STOP);
            startService(i);
            toggleButton.postDelayed(this::refreshHome, 500);
            return;
        }
        prepareAndStart(false);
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
        int portNum;
        try {
            portNum = Integer.parseInt(portInput.getText().toString().trim());
            if (portNum < 1 || portNum > 65535) throw new NumberFormatException();
        } catch (Exception e) {
            toast("SOCKS 端口不对");
            return false;
        }
        // keep legacy keys in sync for any fallback paths
        prefs.edit().putString("server", server).putString("password", password).apply();
        try {
            if ("tsubasa".equals(type)) writeConfig(n, server, password, portNum);
            writeXrayConfig(portNum, n);
        } catch (Exception e) {
            toast("写配置失败: " + e);
            return false;
        }
        if (restart) {
            LogBus.add("自动重启核心, 应用新配置…");
        } else {
            LogBus.clear();
            logView.setText("");
        }
        if (tunSwitch.isChecked()) {
            Intent vpn = VpnService.prepare(this);
            if (vpn != null) {
                pendingVpnRestart = restart;
                startActivityForResult(vpn, 2);
                return false;
            }
        }
        startCoreService(portNum, restart);
        if (restart) finishAutoRestart();
        return true;
    }

    private void startCoreService(int portNum, boolean restart) {
        Intent i = new Intent(this, CoreService.class);
        i.setAction(restart ? CoreService.ACTION_RESTART : CoreService.ACTION_START);
        i.putExtra("tun", tunSwitch.isChecked());
        i.putExtra("port", portNum);
        JSONObject sel = selNode();
        i.putExtra("noYamabiko",
                sel != null && !"tsubasa".equals(nodeType(sel)));
        i.putExtra("bypass", prefs.getString("bypass", ""));
        i.putExtra("appMode", prefs.getInt("appMode", 0));
        if (Build.VERSION.SDK_INT >= 26) startForegroundService(i);
        else startService(i);
        toggleButton.postDelayed(this::refreshHome, 800);
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if ((requestCode == 10 || requestCode == 11)
                && resultCode == RESULT_OK && data != null
                && data.getData() != null) {
            importCore(data.getData(), requestCode == 10 ? "xray" : "yamabiko");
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

    private void writeConfig(JSONObject node, String server, String password, int port) throws Exception {
        String cfg = "exits = [\"exit=" + tomlEscape(server) + "\"]\n"
                + "password = \"" + tomlEscape(password) + "\"\n"
                + "socks-listen = \"127.0.0.1:" + port + "\"\n"
                + "tun-addr = \"10.9.0.2/24\"\n"
                + "transport = \"" + nodeTransport(node) + "\"\n"
                + "control = \"127.0.0.1:9301\"\n"
                + "tcp-insecure = true\n"
                + sniLine(server)
                + "\n[fec]\nenabled = " + nodeFec(node) + "\n"
                + "\n[obfs]\nenabled = " + nodeObfs(node) + "\n"
                + "\n[streams]\ntcp = true\n";
        writeFile("config.toml", cfg);
    }

    private String dnsServerJson(String addr, String domains, String expect, String tag) {
        StringBuilder sb = new StringBuilder();
        sb.append("{\"address\":").append(JSONObject.quote(addr));
        if (!addr.startsWith("https://") && !addr.startsWith("http://")) {
            sb.append(",\"port\":53");
        }
        if (domains != null) sb.append(",\"domains\":[").append(domains).append("]");
        if (expect != null) sb.append(",\"expectIPs\":[").append(expect).append("]");
        sb.append(",\"skipFallback\":true,\"tag\":").append(JSONObject.quote(tag)).append("}");
        return sb.toString();
    }

    private void writeXrayConfig(int socksPort, JSONObject node) throws Exception {
        boolean tsubasa = "tsubasa".equals(nodeType(node));
        // 非隧道节点且关 TUN 时 Xray 直接占 SOCKS 端口, 方便当本地代理用
        int xrayPort = (!tsubasa && !tunSwitch.isChecked())
                ? socksPort
                : (socksPort == 1081 ? 1082 : 1081);
        int mode = ruleSpinner.getSelectedItemPosition();
        String dnsDirect = dnsDirectInput.getText().toString().trim();
        if (dnsDirect.isEmpty()) dnsDirect = "223.5.5.5";
        String dnsProxy = dnsProxyInput.getText().toString().trim();
        if (dnsProxy.isEmpty()) dnsProxy = "https://1.1.1.1/dns-query";
        StringBuilder rules = new StringBuilder();
        rules.append("{\"type\":\"field\",\"inboundTag\":[\"dns-direct\"],\"outboundTag\":\"direct\"},");
        rules.append("{\"type\":\"field\",\"inboundTag\":[\"dns-proxy\"],\"outboundTag\":\"proxy\"},");
        rules.append("{\"type\":\"field\",\"protocol\":[\"dns\"],\"outboundTag\":\"dns-out\"},");
        rules.append("{\"type\":\"field\",\"ip\":[\"geoip:private\"],\"outboundTag\":\"direct\"}");
        if (mode == 0) {
            rules.append(",{\"type\":\"field\",\"domain\":[\"geosite:cn\"],\"outboundTag\":\"direct\"}");
            rules.append(",{\"type\":\"field\",\"ip\":[\"geoip:cn\"],\"outboundTag\":\"direct\"}");
        } else if (mode == 2) {
            rules.append(",{\"type\":\"field\",\"network\":\"tcp,udp\",\"outboundTag\":\"direct\"}");
        }
        String logLevel = LOG_LEVELS[Math.min(2, Math.max(0,
                logSpinner == null ? prefs.getInt("logLevel", 1)
                        : logSpinner.getSelectedItemPosition()))];
        String cfg = "{\"log\":{\"loglevel\":\"" + logLevel + "\"},"
                + "\"dns\":{\"queryStrategy\":\"UseIPv4\",\"servers\":["
                + dnsServerJson(dnsDirect, "\"geosite:cn\"", "\"geoip:cn\"", "dns-direct") + ","
                + dnsServerJson(dnsProxy, "\"geosite:geolocation-!cn\"", "\"geoip:!cn\"", "dns-proxy") + ","
                + dnsServerJson(dnsProxy, null, null, "dns-proxy") + "]},"
                + "\"inbounds\":[{\"tag\":\"socks-in\",\"listen\":\"127.0.0.1\",\"port\":" + xrayPort + ",\"protocol\":\"socks\","
                + "\"settings\":{\"auth\":\"noauth\",\"udp\":true},"
                + "\"sniffing\":{\"enabled\":true,\"destOverride\":[\"http\",\"tls\",\"quic\"],\"routeOnly\":false}}],"
                + "\"outbounds\":["
                + proxyOutboundJson(node, socksPort) + ","
                + "{\"tag\":\"direct\",\"protocol\":\"freedom\",\"streamSettings\":{\"sockopt\":{\"domainStrategy\":\"UseIPv4\"}}},"
                + "{\"tag\":\"dns-out\",\"protocol\":\"dns\"},"
                + "{\"tag\":\"block\",\"protocol\":\"blackhole\"}],"
                + "\"routing\":{\"domainStrategy\":\"IPIfNonMatch\",\"rules\":[" + rules + "]}}";
        writeFile("xray.json", cfg);
        prefs.edit().putInt("xrayPort", xrayPort).apply();
    }

    private void writeFile(String name, String content) throws Exception {
        File f = new File(getFilesDir(), name);
        try (FileOutputStream out = new FileOutputStream(f)) {
            out.write(content.getBytes(StandardCharsets.UTF_8));
        }
    }

    private static String sniLine(String server) {
        String host = hostOf(server);
        return host.matches(".*[a-zA-Z].*")
                ? "tcp-sni = \"" + tomlEscape(host) + "\"\n" : "";
    }

    private static String tomlEscape(String s) {
        return s.replace("\\", "\\\\").replace("\"", "\\\"");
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

    // 隧道参数每节点独立; 旧节点无字段默认 FEC/混淆开、auto。
    private static boolean nodeFec(JSONObject n) {
        return n == null || n.optBoolean("fec", true);
    }

    private static boolean nodeObfs(JSONObject n) {
        return n == null || n.optBoolean("obfs", true);
    }

    private static String nodeTransport(JSONObject n) {
        String t = n == null ? "auto" : n.optString("transport", "auto");
        return "udp".equals(t) || "tcp".equals(t) ? t : "auto";
    }

    private static int transportIndex(String t) {
        for (int i = 0; i < TRANSPORTS.length; i++) {
            if (TRANSPORTS[i].equals(t)) return i;
        }
        return 0;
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
        return sb.toString();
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
            JSONObject server = new JSONObject();
            server.put("address", "127.0.0.1");
            server.put("port", socksPort);
            JSONObject settings = new JSONObject();
            settings.put("servers", new JSONArray().put(server));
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
                JSONObject user = new JSONObject();
                user.put("id", cred);
                String enc = param(p, "encryption");
                user.put("encryption", enc.isEmpty() ? "none" : enc);
                String flow = param(p, "flow");
                if (!flow.isEmpty()) user.put("flow", flow);
                String pkt = param(p, "packetEncoding");
                if (!pkt.isEmpty()) user.put("packetEncoding", pkt);
                JSONObject vnext = new JSONObject();
                vnext.put("address", host);
                vnext.put("port", port);
                vnext.put("users", new JSONArray().put(user));
                settings.put("vnext", new JSONArray().put(vnext));
                out.put("protocol", "vless");
                break;
            }
            case "vmess": {
                if (cred.isEmpty()) throw new Exception("VMess 缺 UUID");
                JSONObject user = new JSONObject();
                user.put("id", cred);
                int aid = 0;
                try { aid = Integer.parseInt(param(p, "aid", "alterId")); }
                catch (Exception ignored) {}
                user.put("alterId", aid);
                String scy = param(p, "scy", "cipher");
                user.put("security", scy.isEmpty() ? "auto" : scy);
                JSONObject vnext = new JSONObject();
                vnext.put("address", host);
                vnext.put("port", port);
                vnext.put("users", new JSONArray().put(user));
                settings.put("vnext", new JSONArray().put(vnext));
                out.put("protocol", "vmess");
                break;
            }
            case "trojan": {
                if (cred.isEmpty()) throw new Exception("Trojan 缺密码");
                JSONObject server = new JSONObject();
                server.put("address", host);
                server.put("port", port);
                server.put("password", cred);
                settings.put("servers", new JSONArray().put(server));
                out.put("protocol", "trojan");
                break;
            }
            case "ss": {
                String method = param(p, "method");
                if (method.isEmpty()) throw new Exception("Shadowsocks 缺加密方式");
                if (cred.isEmpty()) throw new Exception("Shadowsocks 缺密码");
                JSONObject server = new JSONObject();
                server.put("address", host);
                server.put("port", port);
                server.put("method", method);
                server.put("password", cred);
                settings.put("servers", new JSONArray().put(server));
                out.put("protocol", "shadowsocks");
                break;
            }
            case "socks": {
                JSONObject server = new JSONObject();
                server.put("address", host);
                server.put("port", port);
                if (!cred.isEmpty()) {
                    int c = cred.indexOf(':');
                    JSONObject user = new JSONObject();
                    user.put("user", c > 0 ? cred.substring(0, c) : cred);
                    user.put("pass", c > 0 ? cred.substring(c + 1) : "");
                    server.put("users", new JSONArray().put(user));
                }
                settings.put("servers", new JSONArray().put(server));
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
            if (eq < 0) p.put(urlDecode(pair), "");
            else p.put(urlDecode(pair.substring(0, eq)),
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
        n.put("params", params == null ? new JSONObject() : params);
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
                        decoded = urlDecode(userinfo);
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
                String cred = urlDecode(userinfo);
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
                        + " (只支持 vless/vmess/trojan/ss/socks"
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
                "vless://… / vmess://… / trojan://… / ss://…\n"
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
        form.addView(label("订阅地址 (拉取后批量导入, 走本机代理回退直连)"));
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
    // 订阅拉取走 routesFor 回退 (本机 SOCKS -> 直连 -> 镜像), 异步执行。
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
        for (String line : trimmed.split("\\n")) {
            String l = line.trim();
            if (l.isEmpty()) continue;
            if (l.startsWith("http://") || l.startsWith("https://")) {
                subUrls.add(l);
            } else {
                lines.add(l);
            }
        }
        if (subUrls.isEmpty()) {
            finishImport(lines, new ArrayList<>());
            return;
        }
        toast("拉取订阅中…(优先走本机代理)");
        new Thread(() -> {
            List<String> all = new ArrayList<>(lines);
            List<String> errors = new ArrayList<>();
            for (String u : subUrls) {
                try {
                    String body = httpGet(u).trim();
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
            runOnUiThread(() -> finishImport(all, errors));
        }, "sub-import").start();
    }

    private void finishImport(List<String> lines, List<String> preErrors) {
        int ok = 0;
        int dup = 0;
        List<String> errors = new ArrayList<>(preErrors);
        Set<String> existing = new HashSet<>();
        for (int i = 0; i < nodes.length(); i++) {
            JSONObject n = nodes.optJSONObject(i);
            if (n != null) existing.add(nodeKey(n));
        }
        for (String line : lines) {
            try {
                JSONObject n = parseShareLink(line);
                if (existing.contains(nodeKey(n))) { dup++; continue; }
                existing.add(nodeKey(n));
                nodes.put(n);
                ok++;
            } catch (Exception e) {
                errors.add(e.getMessage());
            }
        }
        if (ok > 0) {
            nodeSel = nodes.length() - 1;
            saveNodes();
            rebuildNodeList();
            refreshHome();
            scheduleAutoRestart("导入并选中新节点");
        }
        StringBuilder msg = new StringBuilder();
        msg.append("导入成功 ").append(ok).append(" 个");
        if (dup > 0) msg.append(", 已存在跳过 ").append(dup).append(" 个");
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

    private static String nodeKey(JSONObject n) {
        return nodeType(n) + "|" + n.optString("server", "") + "|"
                + n.optString("password", "");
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

    private void refreshVersions() {
        if (versionView == null) return;
        String xs = xraySelected();
        String ys = yamabikoSelected();
        String yamaLine;
        String tsubasaLine;
        if ("builtin".equals(ys)) {
            yamaLine = VER_YAMABIKO + " (内置)";
            tsubasaLine = VER_TSUBASA + " (内置)";
        } else if (ys.startsWith("android-")) {
            // fork 自动编译的 release tag: yamabiko+tsubasa 同一次编译
            yamaLine = "yamabiko " + ys + " (bigcow666/yamabiko 下载版)";
            tsubasaLine = "tsubasa 随 " + ys
                    + " 同编译 (bigcow666/yamabiko 下载版)";
        } else {
            yamaLine = "yamabiko " + ys + " (自定义/导入版)";
            tsubasaLine = "tsubasa 随 " + ys + " 同编译 (自定义/导入版)";
        }
        String xrayLine;
        if ("builtin".equals(xs)) {
            xrayLine = "Xray " + VER_XRAY_BUILTIN + " (内置)";
        } else if (xs.matches("v\\d+.*")) {
            xrayLine = "Xray " + xs + " (下载版)";
        } else {
            xrayLine = "Xray " + xs + " (自定义/导入版)";
        }
        versionView.setText("TsuXray App " + currentVersionName() + "\n"
                + yamaLine + "\n" + tsubasaLine + "\n"
                + xrayLine + "\n" + VER_HEV);
        if (yamaEntryBtn != null) {
            yamaEntryBtn.setText("隧道核心: "
                    + ("builtin".equals(ys) ? "内置" : ys) + "  ›");
        }
        if (xrayEntryBtn != null) {
            xrayEntryBtn.setText("Xray 核心: "
                    + ("builtin".equals(xs) ? "内置 " + VER_XRAY_BUILTIN : xs)
                    + "  ›");
        }
    }

    // GitHub 直连常被墙: 先走本机 SOCKS (核心运行时), 再直连, 最后试镜像前缀。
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

    private List<Route> routesFor(String url) {
        List<Route> routes = new ArrayList<>();
        Proxy socks = new Proxy(Proxy.Type.SOCKS,
                new InetSocketAddress("127.0.0.1", socksPort()));
        routes.add(new Route("SOCKS代理", url, socks));
        routes.add(new Route("直连", url, null));
        if (url.startsWith("https://github.com/")
                || url.startsWith("https://api.github.com/")) {
            routes.add(new Route("镜像gh-proxy",
                    "https://gh-proxy.com/" + url, null));
            routes.add(new Route("镜像ghproxy",
                    "https://mirror.ghproxy.com/" + url, null));
        }
        return routes;
    }

    private static String errText(Exception e) {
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

    private String httpGet(String url) throws Exception {
        StringBuilder errors = new StringBuilder();
        for (Route r : routesFor(url)) {
            try {
                HttpURLConnection c = openRoute(r, 6000, 10000, true);
                StringBuilder sb = new StringBuilder();
                try (BufferedReader br = new BufferedReader(new InputStreamReader(
                        c.getInputStream(), StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = br.readLine()) != null) sb.append(line);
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
    private static String shortErr(Exception e) {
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

    private String latestTag(String repo) {
        try {
            // releases/latest 排除 prerelease (tsubasa 只有 rc 版会 404),
            // 改取 releases 列表第一个 (含 prerelease); 无 release 再查 tags。
            JSONArray rels = new JSONArray(httpGet(
                    "https://api.github.com/repos/" + repo
                            + "/releases?per_page=5"));
            for (int i = 0; i < rels.length(); i++) {
                JSONObject o = rels.optJSONObject(i);
                if (o == null) continue;
                String tag = o.optString("tag_name", "");
                if (!tag.isEmpty()) return tag;
            }
            JSONArray tags = new JSONArray(httpGet(
                    "https://api.github.com/repos/" + repo
                            + "/tags?per_page=1"));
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
        updateView.setText("检查中…(优先走本机代理, 核心没启动则直连/镜像)");
        new Thread(() -> {
            AppRelease app = fetchAppRelease();
            String yamabiko = latestTag("AFK-in-RL/yamabiko");
            String androidCore = latestTag("bigcow666/yamabiko");
            String tsubasa = latestTag("AFK-in-RL/tsubasa");
            String xray = latestTag("XTLS/Xray-core");
            String hev = latestTag("heiher/hev-socks5-tunnel");
            String xrayNote = (xray.startsWith("查询失败")
                    || xray.equals("无 release")) ? ""
                    : (xray.equals(VER_XRAY_BUILTIN) ? ", 已最新" : ", 可在 Xray 核心页下载");
            String androidNote = (androidCore.startsWith("查询失败")
                    || androidCore.equals("无 release")) ? ""
                    : ", 在隧道核心页下载";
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
                    + "\n上游最新: yamabiko " + yamabiko + " / tsubasa " + tsubasa
                    + "\n安卓隧道核心 (bigcow666/yamabiko) " + androidCore
                    + androidNote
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
        }, "check-update").start();
    }

    // ---------- App 本身更新 (bigcow666/tsuxray releases) ----------

    private static class AppRelease {
        String tag, body, htmlUrl, apkUrl, apkName;
        long apkSize;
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

    private AppRelease fetchAppRelease() {
        try {
            JSONObject o = new JSONObject(httpGet(
                    "https://api.github.com/repos/bigcow666/tsuxray/releases/latest"));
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
                        r.apkName = name;
                        r.apkSize = a.optLong("size", 0);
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
            AppRelease r = fetchAppRelease();
            if (r == null) return;
            if (compareVersion(r.tag, currentVersionName()) <= 0) return;
            if (r.tag.equals(prefs.getString("appUpdateSkipped", ""))) return;
            runOnUiThread(() -> {
                if (!isFinishing()) showAppUpdateDialog(r);
            });
        }, "app-update-check").start();
    }

    private void showAppUpdateDialog(AppRelease r) {
        String notes = r.body == null ? "" : r.body.trim();
        if (notes.length() > 600) notes = notes.substring(0, 600) + "…";
        String msg = "当前版 " + currentVersionName() + " → 最新版 " + r.tag
                + (notes.isEmpty() ? "" : "\n\n" + notes);
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("TsuXray 有新版本")
                .setMessage(msg)
                .setPositiveButton("下载更新", (d, w) -> downloadAppUpdate(r))
                .setNegativeButton("稍后", null)
                .setNeutralButton("不再提示此版本", (d, w) ->
                        prefs.edit().putString("appUpdateSkipped", r.tag).apply())
                .show();
    }

    private void openReleasePage(AppRelease r) {
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(r.htmlUrl)));
        } catch (Exception e) {
            toast("打不开发布页: " + r.htmlUrl);
        }
    }

    private void downloadAppUpdate(AppRelease r) {
        if (r.apkUrl == null || r.apkUrl.isEmpty()) {
            toast("发布里没有 APK 资产, 打开发布页手动下");
            openReleasePage(r);
            return;
        }
        TextView prog = text("准备下载 " + r.apkName + "…", 14, TXT, false);
        prog.setPadding(dp(20), dp(16), dp(20), dp(16));
        AlertDialog dlg = new AlertDialog.Builder(this, dialogTheme())
                .setTitle("下载更新 " + r.tag)
                .setView(prog)
                .setCancelable(false)
                .create();
        dlg.show();
        new Thread(() -> {
            StringBuilder errors = new StringBuilder();
            for (Route route : routesFor(r.apkUrl)) {
                try {
                    HttpURLConnection c = openRoute(route, 10000, 60000, false);
                    long total = c.getContentLengthLong();
                    if (total <= 0) total = r.apkSize;
                    File dir = new File(getCacheDir(), "updates");
                    dir.mkdirs();
                    File out = new File(dir, sanitizeName(r.apkName));
                    long done = 0;
                    long lastUi = 0;
                    try (InputStream in = new BufferedInputStream(
                            c.getInputStream());
                         FileOutputStream fos = new FileOutputStream(out)) {
                        byte[] buf = new byte[65536];
                        int n;
                        while ((n = in.read(buf)) > 0) {
                            fos.write(buf, 0, n);
                            done += n;
                            long now = System.currentTimeMillis();
                            if (now - lastUi > 300) {
                                lastUi = now;
                                final long d = done, t = total;
                                runOnUiThread(() -> prog.setText(
                                        "经" + route.name + "下载中 "
                                        + (d / 1048576) + " MB"
                                        + (t > 0 ? " / " + (t / 1048576)
                                                + " MB (" + (d * 100 / t)
                                                + "%)" : "")));
                            }
                        }
                    }
                    if (out.length() < 1024 * 1024) {
                        throw new Exception("下载文件太小, 疑似损坏");
                    }
                    runOnUiThread(() -> {
                        dlg.dismiss();
                        installDownloadedApk(out, r);
                    });
                    return;
                } catch (Exception e) {
                    if (errors.length() > 0) errors.append("; ");
                    errors.append(route.name).append(" ").append(errText(e));
                }
            }
            final String msg = errors.toString();
            runOnUiThread(() -> {
                dlg.dismiss();
                toast("下载失败, 打开发布页手动下");
                LogBus.add("App 更新下载失败: " + msg);
                openReleasePage(r);
            });
        }, "app-update-download").start();
    }

    private void installDownloadedApk(File apk, AppRelease r) {
        if (Build.VERSION.SDK_INT >= 26
                && !getPackageManager().canRequestPackageInstalls()) {
            // 没给「安装未知应用」权限: 先去设置授权, 回来 onResume 续装。
            prefs.edit().putString("pendingInstallApk",
                    apk.getAbsolutePath()).apply();
            toast("请允许 TsuXray 安装未知应用, 返回后自动继续");
            try {
                Intent i = new Intent(
                        Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                        Uri.parse("package:" + getPackageName()));
                startActivity(i);
            } catch (Exception e) {
                openReleasePage(r);
            }
            return;
        }
        launchInstaller(apk);
    }

    private void launchInstaller(File apk) {
        try {
            Intent i = new Intent(Intent.ACTION_VIEW);
            i.setDataAndType(UpdateFileProvider.uriFor(apk),
                    "application/vnd.android.package-archive");
            i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION
                    | Intent.FLAG_ACTIVITY_NEW_TASK);
            startActivity(i);
        } catch (Exception e) {
            toast("拉起安装器失败: " + errText(e));
            LogBus.add("拉起安装器失败: " + errText(e));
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
            prefs.edit().putString("customXrayUrl", url).apply();
            downloadCore(url, "xray", nameFromUrl(url, "custom"), true,
                    xrayCoreStatus);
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
        View page = corePageShell("隧道核心 (yamabiko)", status, list);
        yamaCoreStatus = status[0];
        yamaCoreList = list[0];
        LinearLayout outer = (LinearLayout) page;
        Button refresh = smallButton("拉取 GitHub 版本列表 (bigcow666/yamabiko)");
        refresh.setOnClickListener(v -> fetchYamabikoReleases());
        outer.addView(refresh, 2);
        TextView note = text("默认源: bigcow666/yamabiko releases 自动编译的安卓核心。"
                + "下载/导入的必须是 arm64 ELF, 且要能吃 config.toml 参数开 SOCKS。",
                12, SUB, false);
        note.setPadding(0, 0, 0, dp(8));
        outer.addView(note, 3);
        yamaCustomUrl = input(prefs.getString("customYamabikoUrl", ""),
                "自定义 URL (二进制或 zip)");
        outer.addView(yamaCustomUrl);
        Button dlCustom = smallButton("按自定义 URL 下载并使用");
        dlCustom.setOnClickListener(v -> {
            String url = yamaCustomUrl.getText().toString().trim();
            if (url.isEmpty()) { toast("先填 URL"); return; }
            prefs.edit().putString("customYamabikoUrl", url).apply();
            downloadCore(url, "yamabiko", nameFromUrl(url, "custom"), true,
                    yamaCoreStatus);
        });
        outer.addView(dlCustom);
        Button importBtn = smallButton("从本地文件导入");
        importBtn.setOnClickListener(v -> pickCoreFile(11));
        outer.addView(importBtn);
        return page;
    }

    private static String nameFromUrl(String url, String fallback) {
        try {
            String path = new URL(url).getPath();
            String base = path.substring(path.lastIndexOf('/') + 1);
            base = base.replaceAll("(?i)\\.(zip|tar\\.gz|tgz)$", "");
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
                    current ? "当前使用" : (downloaded ? "已下载" : "未下载"),
                    current,
                    () -> {
                        if (new File(coresDir(), "xray-" + tag).exists()) {
                            selectCore("xray", tag);
                        } else {
                            downloadCore(rel[1], "xray", tag, false,
                                    xrayCoreStatus);
                        }
                    },
                    downloaded ? () -> confirmDeleteCore("xray", tag) : null);
        }
        for (String name : localCoreNames("xray")) {
            if (shown.contains(name) || name.equals(VER_XRAY_BUILTIN)) continue;
            boolean current = name.equals(sel);
            coreRow(xrayCoreList, name,
                    current ? "当前使用" : "已下载", current,
                    () -> selectCore("xray", name),
                    () -> confirmDeleteCore("xray", name));
        }
        if (xrayReleases.isEmpty()) {
            TextView hint = text("点上方按钮拉取 GitHub 版本列表 "
                    + "(优先走本机代理, 先启动连接更稳)", 12, SUB, false);
            xrayCoreList.addView(hint);
        }
    }

    private void rebuildYamabikoCoreList() {
        if (yamaCoreList == null) return;
        yamaCoreList.removeAllViews();
        String sel = yamabikoSelected();
        coreRow(yamaCoreList, "内置 (" + VER_YAMABIKO + ")",
                "builtin".equals(sel) ? "当前使用" : "内置",
                "builtin".equals(sel),
                () -> selectCore("yamabiko", "builtin"), null);
        Set<String> shown = new HashSet<>();
        for (String[] rel : yamaReleases) {
            String tag = rel[0];
            shown.add(tag);
            boolean downloaded = new File(coresDir(),
                    "yamabiko-" + tag).exists();
            boolean current = tag.equals(sel);
            coreRow(yamaCoreList, tag,
                    current ? "当前使用" : (downloaded ? "已下载" : "未下载"),
                    current,
                    () -> {
                        if (new File(coresDir(), "yamabiko-" + tag).exists()) {
                            selectCore("yamabiko", tag);
                        } else {
                            downloadCore(rel[1], "yamabiko", tag, false,
                                    yamaCoreStatus);
                        }
                    },
                    downloaded ? () -> confirmDeleteCore("yamabiko", tag)
                            : null);
        }
        for (String name : localCoreNames("yamabiko")) {
            if (shown.contains(name)) continue;
            boolean current = name.equals(sel);
            coreRow(yamaCoreList, name,
                    current ? "当前使用" : "已下载", current,
                    () -> selectCore("yamabiko", name),
                    () -> confirmDeleteCore("yamabiko", name));
        }
        if (yamaReleases.isEmpty()) {
            TextView hint = text("点上方按钮拉取 bigcow666/yamabiko "
                    + "版本列表 (优先走本机代理, 先启动连接更稳)", 12, SUB, false);
            yamaCoreList.addView(hint);
        }
    }

    private void selectCore(String kind, String name) {
        boolean changed = !name.equals(
                prefs.getString(kind + "Selected", "builtin"));
        prefs.edit().putString(kind + "Selected", name).apply();
        refreshVersions();
        if ("xray".equals(kind)) rebuildXrayCoreList();
        else rebuildYamabikoCoreList();
        toast("已切换" + ("xray".equals(kind) ? " Xray " : "隧道") + "核心: "
                + ("builtin".equals(name) ? "内置" : name));
        LogBus.add("切换核心 " + kind + " -> " + name);
        if (changed) scheduleAutoRestart("切换核心");
    }

    private void confirmDeleteCore(String kind, String name) {
        new AlertDialog.Builder(this, dialogTheme())
                .setTitle("删除核心")
                .setMessage("删除 " + kind + " 核心 " + name + "?")
                .setPositiveButton("删除", (d, w) -> {
                    File f = new File(coresDir(), kind + "-" + name);
                    if (f.exists()) f.delete();
                    boolean wasSelected = name.equals(
                            prefs.getString(kind + "Selected", ""));
                    if (wasSelected) {
                        prefs.edit().putString(kind + "Selected", "builtin")
                                .apply();
                    }
                    refreshVersions();
                    if ("xray".equals(kind)) rebuildXrayCoreList();
                    else rebuildYamabikoCoreList();
                    toast("已删除");
                    if (wasSelected) scheduleAutoRestart("当前核心已删除, 回退内置");
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void fetchXrayReleases() {
        xrayCoreStatus.setText("拉取版本列表中…(优先走本机代理)");
        new Thread(() -> {
            try {
                JSONArray arr = new JSONArray(httpGet(
                        "https://api.github.com/repos/XTLS/Xray-core"
                                + "/releases?per_page=30"));
                List<String[]> rels = new ArrayList<>();
                for (int i = 0; i < arr.length(); i++) {
                    JSONObject o = arr.optJSONObject(i);
                    if (o == null) continue;
                    String tag = o.optString("tag_name", "");
                    if (tag.isEmpty()) continue;
                    String url = "https://github.com/XTLS/Xray-core"
                            + "/releases/download/" + tag
                            + "/Xray-android-arm64-v8a.zip";
                    JSONArray assets = o.optJSONArray("assets");
                    if (assets != null) {
                        for (int j = 0; j < assets.length(); j++) {
                            JSONObject a = assets.optJSONObject(j);
                            if (a != null && "Xray-android-arm64-v8a.zip"
                                    .equals(a.optString("name", ""))) {
                                url = a.optString("browser_download_url", url);
                                break;
                            }
                        }
                    }
                    rels.add(new String[]{tag, url});
                }
                if (rels.isEmpty()) throw new Exception("版本列表为空");
                runOnUiThread(() -> {
                    xrayReleases.clear();
                    xrayReleases.addAll(rels);
                    xrayCoreStatus.setText("共 " + rels.size()
                            + " 个版本, 点未下载的下载, 点已下载的切换, 长按删除");
                    rebuildXrayCoreList();
                });
            } catch (Exception e) {
                runOnUiThread(() -> xrayCoreStatus.setText(
                        "拉取失败: " + e.getMessage()));
            }
        }, "xray-releases").start();
    }

    private void fetchYamabikoReleases() {
        yamaCoreStatus.setText("拉取版本列表中…(优先走本机代理)");
        new Thread(() -> {
            try {
                JSONArray arr = new JSONArray(httpGet(
                        "https://api.github.com/repos/bigcow666/yamabiko"
                                + "/releases?per_page=30"));
                List<String[]> rels = new ArrayList<>();
                for (int i = 0; i < arr.length(); i++) {
                    JSONObject o = arr.optJSONObject(i);
                    if (o == null) continue;
                    String tag = o.optString("tag_name", "");
                    if (tag.isEmpty()) continue;
                    String url = null;
                    JSONArray assets = o.optJSONArray("assets");
                    if (assets != null) {
                        for (int j = 0; j < assets.length(); j++) {
                            JSONObject a = assets.optJSONObject(j);
                            if (a != null && "yamabiko-android-arm64"
                                    .equals(a.optString("name", ""))) {
                                url = a.optString("browser_download_url", "");
                                break;
                            }
                        }
                    }
                    if (url == null || url.isEmpty()) continue;
                    rels.add(new String[]{tag, url});
                }
                if (rels.isEmpty()) throw new Exception(
                        "暂无安卓核心 release, 先在 GitHub 启用 Actions 跑一次");
                runOnUiThread(() -> {
                    yamaReleases.clear();
                    yamaReleases.addAll(rels);
                    yamaCoreStatus.setText("共 " + rels.size()
                            + " 个版本, 点未下载的下载, 点已下载的切换, 长按删除");
                    rebuildYamabikoCoreList();
                });
            } catch (Exception e) {
                runOnUiThread(() -> yamaCoreStatus.setText(
                        "拉取失败: " + e.getMessage()));
            }
        }, "yamabiko-releases").start();
    }

    // ---------- core download / import ----------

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
                runOnUiThread(() -> {
                    selectCore(kind, name);
                    status.setText("已导入并切换使用: " + name
                            + ", 自动重启生效");
                });
            } catch (Exception e) {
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

    private void downloadCore(String url, String kind, String name,
                              boolean selectAfter, TextView status) {
        final String destName = selectAfter ? uniqueCoreName(kind, name) : name;
        status.setText("下载 " + kind + " 核心 " + destName + " 中…");
        new Thread(() -> {
            StringBuilder errors = new StringBuilder();
            for (Route r : routesFor(url)) {
                try {
                    HttpURLConnection c = openRoute(r, 10000, 60000, false);
                    File tmp = new File(coresDir(), kind + ".dl.tmp");
                    try (InputStream in = new BufferedInputStream(
                            c.getInputStream());
                         FileOutputStream out = new FileOutputStream(tmp)) {
                        byte[] buf = new byte[65536];
                        int n;
                        while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
                    }
                    installCoreFile(tmp, kind, destName);
                    runOnUiThread(() -> {
                        if (selectAfter) selectCore(kind, destName);
                        else {
                            refreshVersions();
                            rebuildXrayCoreList();
                            rebuildYamabikoCoreList();
                        }
                        status.setText(kind + " 核心 " + destName
                                + " 已下载 (" + r.name + ")"
                                + (selectAfter
                                        ? ", 已切换使用, 自动重启生效"
                                        : ", 点它切换使用"));
                        LogBus.add("核心已下载: " + kind + "-" + destName
                                + " via " + r.name);
                    });
                    return;
                } catch (Exception e) {
                    if (errors.length() > 0) errors.append("; ");
                    errors.append(r.name).append(" ").append(errText(e));
                }
            }
            final String msg = errors.toString();
            runOnUiThread(() -> status.setText("下载失败: " + msg));
        }, "core-download").start();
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
                    boolean match = "xray".equals(kind)
                            ? base.equals("xray")
                            : base.contains("yamabiko")
                                    && !base.endsWith(".toml")
                                    && !base.endsWith(".md");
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
        validateArm64Elf(bin);
        File dest = new File(coresDir(), kind + "-" + name);
        if (dest.exists()) dest.delete();
        if (!bin.renameTo(dest)) throw new Exception("保存失败");
        dest.setExecutable(true, false);
    }

    private static void validateArm64Elf(File f) throws Exception {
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
    }

    // ---------- ui helpers ----------

    private GradientDrawable rounded(int color, int radius) {
        GradientDrawable d = new GradientDrawable();
        d.setColor(color);
        d.setCornerRadius(radius);
        return d;
    }

    private TextView text(String s, int sp, int color, boolean bold) {
        TextView t = new TextView(this);
        t.setText(s);
        t.setTextSize(sp);
        t.setTextColor(color);
        if (bold) t.setTypeface(Typeface.DEFAULT_BOLD);
        return t;
    }

    private TextView label(String s) {
        TextView t = text(s, 13, LABEL2, false);
        t.setPadding(0, dp(8), 0, 0);
        return t;
    }

    private LinearLayout card(LinearLayout parent, String heading) {
        LinearLayout c = new LinearLayout(this);
        c.setOrientation(LinearLayout.VERTICAL);
        c.setBackground(rounded(CARD, dp(16)));
        c.setPadding(dp(16), dp(12), dp(16), dp(14));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.bottomMargin = dp(12);
        c.setLayoutParams(lp);
        TextView h = text(heading, 15, ACCENT, true);
        h.setPadding(0, 0, 0, dp(6));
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
        e.setBackground(rounded(FIELD, dp(10)));
        e.setPadding(dp(12), dp(10), dp(12), dp(10));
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
        sw.setThumbTintList(android.content.res.ColorStateList.valueOf(ACCENT));
        sw.setTrackTintList(android.content.res.ColorStateList.valueOf(
                SWITCHOFF));
        sw.setPadding(0, dp(6), 0, dp(6));
        parent.addView(sw);
        return sw;
    }

    private static class DarkSpinnerAdapter extends ArrayAdapter<String> {
        private final MainActivity act;
        DarkSpinnerAdapter(MainActivity act, String[] items) {
            super(act, android.R.layout.simple_spinner_dropdown_item, items);
            this.act = act;
        }
        @Override
        public View getView(int pos, View convert, ViewGroup parent) {
            TextView v = (TextView) super.getView(pos, convert, parent);
            v.setTextColor(TXT);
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
        sp.setPopupBackgroundDrawable(rounded(CARD, dp(10)));
        sp.setSelection(Math.min(sel, items.length - 1));
        sp.setBackground(rounded(FIELD, dp(10)));
        sp.setPadding(dp(8), dp(6), dp(8), dp(6));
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

    // 表单字段行: 标签+控件包一层, 整行显隐。
    private LinearLayout fieldRow(LinearLayout parent, String labelText,
                                  View control) {
        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.VERTICAL);
        row.addView(label(labelText));
        row.addView(control);
        parent.addView(row);
        return row;
    }

    private Button smallButton(String s) {
        Button b = new Button(this);
        b.setText(s);
        b.setTextColor(BTNTXT2);
        b.setBackground(rounded(FIELD, dp(10)));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        lp.topMargin = dp(6);
        lp.bottomMargin = dp(2);
        lp.leftMargin = dp(4);
        b.setLayoutParams(lp);
        return b;
    }

    private int dp(int v) {
        return (int) (v * getResources().getDisplayMetrics().density + 0.5f);
    }

    private void appendLog(String line) {
        if (logView == null) return;
        logView.append(line + "\n");
        logScroll.post(() -> logScroll.fullScroll(ScrollView.FOCUS_DOWN));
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

    private void toast(String s) {
        Toast.makeText(this, s, Toast.LENGTH_SHORT).show();
    }
}
