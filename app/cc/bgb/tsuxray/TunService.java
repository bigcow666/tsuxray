package cc.bgb.tsuxray;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.IntentFilter;
import android.content.Intent;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.Process;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.net.VpnService;
import android.os.ParcelFileDescriptor;
import android.os.PowerManager;

import java.io.BufferedInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.security.MessageDigest;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;

import hev.htproxy.TProxyService;
import mobile.EventHandler;
import mobile.Mobile;
import mobile.Protector;

public class TunService extends VpnService {
    public static final String ACTION_START = "cc.bgb.tsuxray.TUN_START";
    public static final String ACTION_STOP = "cc.bgb.tsuxray.TUN_STOP";
    // 设置常驻 WakeLock 开关运行中切换: CoreService 发此 action
    // 即时在 :tun 持/放锁, 不重连、不动会话 token。
    public static final String ACTION_WAKELOCK = "cc.bgb.tsuxray.TUN_WAKELOCK";
    // TUN/hev 跑在独立子进程 (:tun): LogBus 静态变量跨进程不共享,
    // 日志与启停确认一律广播回主进程 CoreService, 不能假报。
    public static final String ACTION_EVENT = "cc.bgb.tsuxray.TUN_EVENT";
    public static final String ACTION_MONITOR = "cc.bgb.tsuxray.TUN_MONITOR";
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
    private volatile boolean coreEventRunning = false;
    private volatile int coreDeadChecks = 0;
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
    // 延迟复扫整会话重建 (3838) 需原样重放本会话参数:
    // 核心已启动后才判定双开, 只绑进程救不回旧 socket 与
    // 内层 .2 同址, 必须停核心关 TUN 重建 (.3+绑网后再起
    // 核心)。参数在 startTun/startTunIntegrated 入口保存。
    private volatile boolean integratedStarting = false;
    private volatile String lastConfigFile = null;
    private volatile int lastPort = -1;
    private volatile String lastBypass = "";
    private volatile int lastAppMode = 0;
    private volatile String lastTunAddr = "10.9.0.2";
    private volatile boolean lastIpv6Tunnel = false;
    // 实际生效 route.ipv6 (block/direct/tunnel), MainActivity
    // 经 CoreService 传来, 只为 TUN 日志打真值。
    private volatile String lastIpv6Effective = "block";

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

    // ---------- 网络状态只读观察 (不钉网络) ----------
    // 定版口径: App 只负责读取状态, 不钉网络。不再
    // bindProcessToNetwork 把 :tun 进程钉到某张物理网, 不再
    // setUnderlyingNetworks 把 VPN 底层钉到指定网络; 底层由
    // 系统按默认网自动判定, WiFi 自动连接/验证/默认网切换
    // 全归系统, App 不插手。核心 socket 靠 protect() 绕过
    // 本 VPN 接口走系统默认网 (常规 VPN 做法)。
    // 双开例外 (2310, 真机定性): 先启动者上行 0、后启动
    // 者上行丢包约 15%——protect 只能绕自己那层 TUN, 绕
    // 不过先启动的那层 VPN, 与谁是分身谁是主系统无关,
    // 只看启动顺序。故 establish 前检测: 已有另一层 VPN
    // 存在 = 本实例是后启动者, 才 bindProcess +
    // setUnderlying 到已验证物理网绕开; 先启动/单开保持
    // 只读不钉, WiFi 自动连接归系统 (2250 真机已验)。
    // 普通节点出站 socket 在 Xray 子进程, 不在本进程覆
    // 盖内, 行为不变。
    // 这里只被动读: registerNetworkCallback 是监听不是
    // requestNetwork, 不保活任何网络、不影响系统选网;
    // 观察结果只进日志与 protect 失败判读, 不参与选网。
    private volatile Network observedPhysicalNetwork = null;
    // 观察到时缓存描述: 网络消失后 getNetworkCapabilities
    // 返回 null, 事后 describe 只会读成"其他 未验证"误报
    // (2245 日志缓存修, 只读版保留)。
    private volatile String observedPhysicalDesc = null;
    private volatile ConnectivityManager.NetworkCallback networkCallback = null;
    private volatile long observedSinceMs = 0;
    // caps 回调触发重读的节流时刻: 非观察蜂窝 caps 高频
    // 更新不能每次全量扫描 (发热守卫)。
    private volatile long lastCapsRescanMs = 0;
    // 双开后启动绑定模式: establish 前判定一次, 会话内不
    // 翻转 (先启动者后来被另一层顶上时, 后来者自己会绑,
    // 本实例保持只读正是上行 0 的那侧)。boundNetwork 是
    // 已绑物理网; wifiYielding 记录正为未验证 WiFi 让路,
    // 防日志刷屏。
    private volatile boolean dualBindMode = false;
    private volatile boolean dualRebuildDone = false;
    // 双开内部分开: 绑定侧实际 TUN 内层地址 (与只读侧错开,
    // 同节点同默认 10.9.0.2 时服务端 hub 按内层地址分发回包,
    // 同址会互抢路由)。establish 时定, 配置 tun-addr 同步改。
    private volatile String effectiveTunAddr = null;
    private volatile String requestedTunAddr = null;
    private volatile String dualBindReason = "";
    private volatile Network boundNetwork = null;
    // 残钉清绑令牌: 只清本会话 (token+pid) 绑的, 旧会话迟到
    // 清理不误清新会话/对方 (对方进程绑定本就清不到, 这里防
    // 本进程旧线程)。
    private volatile long boundToken = 0;
    private volatile boolean wifiYielding = false;
    // 让路起始时刻: 未验证 WiFi 久不验证 (死候选/门户页)
    // 时不能无限期解绑丢上行, 超时回绑蜂窝; WiFi 后来真
    // 验证了 caps 回调会再绑 WiFi, 两向都通。
    private volatile long wifiYieldingSinceMs = 0;
    // 让路已超时回绑蜂窝的闩锁: 同一未验证候选还在时不
    // 再反复解绑/回绑; 候选消失或验证后清闩锁。
    private volatile boolean wifiYieldTimedOut = false;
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

    // 只读判读当前物理网络 (日志用, 不参与选网): 非 VPN +
    // INTERNET + 已验证, WiFi/有线优先于蜂窝。已验证是硬
    // 门槛: 只有未验证 WiFi 时报无已验证物理网络, 不把
    // 未验证网络报成可用出口。
    // 双开绑定例外 (3838): 分身里物理网可能未验证/对分身
    // 不可见已验证标记, 硬门槛会解绑裸奔上行嵌套真丢。
    // allowUnvalidated 时已验证仍绝对优先 (+100), 无已验
    // 证才回退未验证 WiFi/蜂窝照样绑 (bindProcess 不要求
    // 已验证), 不解绑。
    private Network bestPhysicalNetwork(ConnectivityManager cm) {
        return bestPhysicalNetwork(cm, false);
    }
    private Network bestPhysicalNetwork(ConnectivityManager cm,
                                        boolean allowUnvalidated) {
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
                boolean validated = caps.hasCapability(
                        NetworkCapabilities.NET_CAPABILITY_VALIDATED);
                if (!validated && !allowUnvalidated) {
                    continue;
                }
                int score = validated ? 110 : 10;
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

    // 另一层 VPN 检测 (可靠性审计):
    // - 时机在 establish 之前: 本实例 VPN 还不存在, 扫到
    //   的 VPN 必然是别人先启动的。先启动/单开扫不到,
    //   保持只读; 后启动者必然扫到先启动那层。
    // - ownerUid (API29+) 排除本进程旧会话残留 VPN (旧
    //   TUN 拆除慢时 owner==myUid, 不算另一层, 不误绑)。
    //   分身/主系统 uid 不同 (userId 编码在高位), 互扫
    //   都命中。API<29 读不到 owner, 有 VPN 即按另一层
    //   处理: 残留误判只多绑一次物理网, 不丢包。
    // - 不用 EPERM/丢包触发: protect 本身成功, 丢包在核
    //   心侧事后才看得到, 触发了也救不回当前会话。
    // - 同用户另一 VPN App establish 时会被系统顶掉不共
    //   存, 扫到它绑一次也无害, 下次重建重新判定。
    // 3903 身份地址 (去掉钉网只 protect) (基线 3891, 不叠 3895-3897): 内层地址
    // 按身份 (包名 x userId) 定, 不按启动顺序。userId =
    // uid / 100000 (分身/工作资料是第二个用户, 包名相同
    // appId 相同)。正式主 .2/分身 .3/共存主 .4/共存分身
    // .5, 自定义基址起算偏移。旧顺序错位: 主屏在分身挂着
    // 时重启被判后启翻到 .3 与分身撞址, hub 回包被截走
    // 持续断网切节点无效。
    static String identityTunAddr(String tunAddr, String pkg, int uid) {
        try {
            int dot = tunAddr.lastIndexOf('.');
            int last = Integer.parseInt(tunAddr.substring(dot + 1));
            int offset = (pkg != null && pkg.endsWith(".coexist") ? 2 : 0)
                    + (uid / 100000 != 0 ? 1 : 0);
            int shifted = 2 + (last - 2 + offset) % 253;
            return tunAddr.substring(0, dot + 1) + shifted;
        } catch (Exception e) {
            return tunAddr;
        }
    }

    // 3903 去掉钉网只 protect (li 判): 双开/单开/集成/hev
    // 全不 bindProcess/setUnderlying/bindSocket 钉物理网,
    // 核心 socket 只 protect() 绕本 VPN 跟随系统默认网,
    // 对齐 v2rayNG 双开不钉。旧后启钉网切空间回来仍连接
    // 中, 嵌套截获假设无日志直证。身份定址保留。迟判定
    // 转绑定/延迟重建同受此判定门控, 永不翻转 dualBindMode。
    static boolean shouldBindPhysical(boolean integrated,
                                      boolean otherVpnPresent) {
        return false;
    }

    private volatile int otherVpnOwnerUid = -1;
    private boolean scanOtherVpn(ConnectivityManager cm) {
        if (cm == null) return false;
        try {
            for (Network net : cm.getAllNetworks()) {
                NetworkCapabilities caps =
                        cm.getNetworkCapabilities(net);
                if (caps == null || !caps.hasTransport(
                        NetworkCapabilities.TRANSPORT_VPN)) {
                    continue;
                }
                if (Build.VERSION.SDK_INT >= 29) {
                    int owner = caps.getOwnerUid();
                    if (owner > 0 && owner == Process.myUid()) {
                        continue;
                    }
                    otherVpnOwnerUid = owner;
                    dualBindReason = "另一层 VPN 已存在 (ownerUid="
                            + owner + ", 本进程 uid="
                            + Process.myUid() + ")";
                } else {
                    dualBindReason = "另一层 VPN 已存在"
                            + " (低版本读不到 ownerUid)";
                }
                return true;
            }
        } catch (Exception ignored) {}
        return false;
    }

    // scan 日志清单 (3838): establish 判定时打印扫到的全部
    // 网络 (类型/ownerUid/已验证), 分身不可见还是竞态漏检
    // 一眼定性, 不靠猜。只打类型与 uid, 不打 SSID/地址。
    private String networkInventory(ConnectivityManager cm) {
        if (cm == null) return "无 ConnectivityManager";
        StringBuilder sb = new StringBuilder();
        try {
            for (Network net : cm.getAllNetworks()) {
                NetworkCapabilities caps =
                        cm.getNetworkCapabilities(net);
                if (sb.length() > 0) sb.append("; ");
                if (caps == null) {
                    sb.append(net).append(" caps=null");
                    continue;
                }
                sb.append(describeNetwork(cm, net));
                if (Build.VERSION.SDK_INT >= 29) {
                    sb.append(" ownerUid=").append(caps.getOwnerUid());
                }
                if (!caps.hasCapability(
                        NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
                    sb.append(" 无INTERNET");
                }
            }
        } catch (Exception e) {
            sb.append("清单读取失败:").append(e);
        }
        return sb.length() == 0 ? "空 (无可见网络)" : sb.toString();
    }


    private boolean isCellular(ConnectivityManager cm, Network net) {
        if (cm == null || net == null) return false;
        try {
            NetworkCapabilities caps = cm.getNetworkCapabilities(net);
            return caps != null && caps.hasTransport(
                    NetworkCapabilities.TRANSPORT_CELLULAR);
        } catch (Exception e) {
            return false;
        }
    }

    private void unbindDual(ConnectivityManager cm) {
        unbindDual(cm, token);
    }
    private void unbindDual(ConnectivityManager cm, long sessionToken) {
        // 令牌守卫: 旧会话迟到回调/清理线程不误清新会话绑定。
        // 但当前会话 (sessionToken==token) 清上一会话残钉必须
        // 放行 (3838): establish 开头 token 已是新会话、
        // boundToken 是旧会话, 旧守卫直接返回不清残钉。
        // boundToken=0 是残钉, 允许清。
        if (boundToken != 0 && boundToken != sessionToken
                && sessionToken != token) return;
        try { cm.bindProcessToNetwork(null); }
        catch (Exception ignored) {}
        try { setUnderlyingNetworks(null); }
        catch (Exception ignored) {}
        boundNetwork = null;
        boundToken = 0;
    }

    // 仅双开后启动者调用: 绑物理网绕开先启动那层 (已验证
    // 优先, 无已验证回退未验证也绑, 3838)。
    // 不再 WiFi 让路解绑: 已绑蜂窝而未验证 WiFi 出现时旧
    // 逻辑解绑等验证最长 8 秒, 这段上行嵌套真丢 (分身
    // 90%); 让路只在有已验证替代网时才换绑, 未验证候选
    // 不解绑裸奔。WiFi 真验证后 best 切 WiFi 正常换绑。
    private void applyDualBind(ConnectivityManager cm, Network best,
                               long sessionToken) {
        if (cm == null || !dualBindMode) return;
        wifiYielding = false;
        wifiYieldingSinceMs = 0;
        wifiYieldTimedOut = false;
        if (best == null) {
            // 无网必解绑 (含 boundNetwork 跟踪为 null 时的
            // 残钉), 日志只在真解过绑时打防刷屏。
            boolean wasBound = boundNetwork != null;
            unbindDual(cm, sessionToken);
            if (wasBound) {
                log("双开后启动绑定: 无物理网 (含未验证), 已解绑",
                        sessionToken);
            }
            return;
        }
        if (best.equals(boundNetwork)) return;
        try {
            boolean ok = cm.bindProcessToNetwork(best);
            // 3300-dual 验证: bind 返回 true 不等于进程真绑上,
            // 读回 boundNetwork 核对, 不符重试一次。双开无效
            // 时日志能定性是没绑/绑错/绑上仍丢。
            if (ok && !best.equals(cm.getBoundNetworkForProcess())) {
                ok = cm.bindProcessToNetwork(best)
                        && best.equals(cm.getBoundNetworkForProcess());
            }
            try {
                // 绑蜂窝只绑进程不声明 underlying=蜂窝: 声明
                // 底层蜂窝会压 WiFi 自动连 (审查3); WiFi 才声明。
                setUnderlyingNetworks(isCellular(cm, best)
                        ? null : new Network[]{best});
            } catch (Exception ignored) {}
            boundNetwork = ok ? best : null;
            boundToken = ok ? sessionToken : 0;
            log("双开后启动绑定: " + dualBindReason + ", 已绑"
                    + "物理网 " + describeNetwork(cm, best)
                    + (ok ? " (已验证 boundNetwork)" : " (bindProcess 未生效)"),
                    sessionToken);
        } catch (Exception e) {
            boundNetwork = null;
            log("双开后启动绑定失败: " + e
                    + ", 后启动者上行可能丢包", sessionToken);
        }
    }

    // 只读刷新观察状态: initial=true 是启动时首次读 (读不
    // 到也打日志); 回调触发时只在观察对象变化时打, 防刷屏。
    // 不绑进程、不声明 underlying, 唯一写操作是清掉本进程
    // 可能残留的旧版绑定 (bindProcessToNetwork(null) 只解
    // 钉不钉新网), 保证跟随系统默认网。
    private synchronized void observePhysicalNetwork(long sessionToken,
                                                     boolean initial) {
        ConnectivityManager cm = connectivityManager();
        if (initial && cm != null && !dualBindMode) {
            try { cm.bindProcessToNetwork(null); }
            catch (Exception ignored) {}
            try { setUnderlyingNetworks(null); }
            catch (Exception ignored) {}
        }
        // 双开模式未验证物理网也算可用绑定目标 (3838),
        // 只读模式仍只认已验证不误报出口。
        Network best = bestPhysicalNetwork(cm, dualBindMode);
        if (best != null && best.equals(observedPhysicalNetwork)) {
            // 观察未变也要补绑: establish 前后读到同一张网
            // 时靠这里生效。
            applyDualBind(cm, best, sessionToken);
            return;
        }
        long now = System.currentTimeMillis();
        long sinceObservedSec = observedSinceMs == 0 ? -1
                : (now - observedSinceMs) / 1000;
        if (best == null) {
            if (observedPhysicalNetwork != null) {
                log("网络状态(只读): 原观察的 "
                        + (observedPhysicalDesc != null
                                ? observedPhysicalDesc
                                : describeNetwork(cm,
                                        observedPhysicalNetwork))
                        + " 已消失且无其他已验证物理网络"
                        + " (距上次变化 " + sinceObservedSec
                        + " 秒), 出口跟随系统默认网", sessionToken);
                observedPhysicalNetwork = null;
                observedPhysicalDesc = null;
                observedSinceMs = now;
            } else if (initial) {
                log("网络状态(只读): 无已验证物理网络 (只有 VPN"
                        + " 可见或未验证), 出口跟随系统默认网",
                        sessionToken);
            }
            applyDualBind(cm, null, sessionToken);
            return;
        }
        observedPhysicalNetwork = best;
        observedPhysicalDesc = describeNetwork(cm, best);
        observedSinceMs = now;
        log("网络状态(只读): 物理网络 " + observedPhysicalDesc
                + (initial ? " (启动读取)"
                        : " (网络切换, 距上次变化 "
                                + sinceObservedSec + " 秒)")
                + (dualBindMode
                        ? ", 双开后启动模式绑此物理网"
                        : ", 出口跟随系统默认网, 不钉网络"),
                sessionToken);
        applyDualBind(cm, best, sessionToken);
    }

    private void registerNetworkObserver(final long sessionToken) {
        if (networkCallback != null) return;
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
                            observePhysicalNetwork(token, false);
                        }
                        @Override
                        public void onLost(Network network) {
                            observePhysicalNetwork(token, false);
                        }
                        @Override
                        public void onCapabilitiesChanged(
                                Network network,
                                NetworkCapabilities caps) {
                            // caps 变化含带宽估计等高频更新,
                            // 每次全量扫描是纯浪费。用回调自带
                            // caps 先判, 不扫:
                            // - 已观察网络仍 INTERNET+已验证:
                            //   状态不变, return (丢验证落到
                            //   下面重读; 消失有 onLost)。
                            // - 非观察网络已验证 WiFi/有线: 可能
                            //   成为新物理网络, 重读。
                            // - 非观察蜂窝/其他已验证: 30 秒节流
                            //   重读一次, caps 高频不全量扫。
                            // - 未观察到任何网络: 只有已验证才
                            //   重读, 未验证 caps 更新不扫。
                            Network observed = observedPhysicalNetwork;
                            boolean validated = caps != null
                                    && caps.hasCapability(
                                        NetworkCapabilities
                                            .NET_CAPABILITY_VALIDATED);
                            if (observed != null
                                    && network.equals(observed)) {
                                if (validated && caps.hasCapability(
                                        NetworkCapabilities
                                            .NET_CAPABILITY_INTERNET)) {
                                    return;
                                }
                            } else if (!validated) {
                                // 双开绑蜂窝时未验证 WiFi 出现
                                // 要触发让路检查; 其余未验证
                                // caps 更新不扫 (发热守卫)。
                                if (dualBindMode && caps != null
                                        && caps.hasTransport(
                                                NetworkCapabilities
                                                    .TRANSPORT_WIFI)) {
                                    observePhysicalNetwork(token, false);
                                }
                                return;
                            } else if (observed != null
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
                            observePhysicalNetwork(token, false);
                        }
                    };
            cm.registerNetworkCallback(req, cb);
            networkCallback = cb;
        } catch (Exception e) {
            log("网络状态(只读): 注册网络回调失败 (" + e
                    + "), 网络切换时日志不更新, 不影响连接",
                    sessionToken);
        }
    }

    private synchronized void unregisterNetworkObserver() {
        ConnectivityManager cm = connectivityManager();
        if (cm != null && networkCallback != null) {
            try { cm.unregisterNetworkCallback(networkCallback); }
            catch (Exception ignored) {}
        }
        networkCallback = null;
        // 只清不钉: 解掉本进程可能残留的旧版绑定与 underlying
        // 声明 (null=系统自动判定底层), 停 TUN 后不留残钉。
        if (cm != null) {
            try { cm.bindProcessToNetwork(null); }
            catch (Exception ignored) {}
        }
        try { setUnderlyingNetworks(null); }
        catch (Exception ignored) {}
        observedPhysicalNetwork = null;
        observedPhysicalDesc = null;
        observedSinceMs = 0;
        boundNetwork = null;
        // 同步重置 boundToken (3838): 只清实际绑定不重置令
        // 牌, 下会话 establish 清残钉会被旧令牌守卫挡住。
        boundToken = 0;
        wifiYielding = false;
        wifiYieldingSinceMs = 0;
        wifiYieldTimedOut = false;
        dualBindMode = false;
        dualRebuildDone = false;
        dualBindReason = "";
    }

    // protect 包装: 失败限频打日志并计数, 带当前观察网络与
    // 距变化秒数区分启动/切换窗口瞬时失败与持续失败 (分身
    // 双开 EPERM 判读靠这个)。返回值原样给核心, 行为不变。
    private volatile long bindSocketFailCount = 0;
    private boolean protectWithLog(int fd, long sessionToken) {
        // 双开每 socket 先 bindSocket 绑物理网再 protect
        // (3838): protect 只绕自己那层 TUN, 绕不过先启动
        // 那层; 进程绑定只影响新 socket 且时机可能晚于核心
        // 建 socket。逐 socket 绑不依赖进程绑定时机, 探活
        // 新 path/重连 socket 同样生效。fd 是 int, 经
        // ParcelFileDescriptor.fromFd dup 后 bindSocket:
        // dup 与原 fd 同一 socket, 绑 dup 即绑原 socket,
        // 关 dup 不关原 fd。
        Network bound = boundNetwork;
        if (dualBindMode && bound != null) {
            ParcelFileDescriptor dup = null;
            try {
                dup = ParcelFileDescriptor.fromFd(fd);
                bound.bindSocket(dup.getFileDescriptor());
            } catch (Exception e) {
                long count = ++bindSocketFailCount;
                if (count == 1 || count % 100 == 0) {
                    log("双开 bindSocket 失败: 累计 " + count
                            + " 次, " + e
                            + ", 仍 protect 继续", sessionToken);
                }
            } finally {
                if (dup != null) {
                    try { dup.close(); } catch (Exception ignored) {}
                }
            }
        }
        boolean ok = protect(fd);
        if (!ok) {
            long count = ++protectFailCount;
            long now = System.currentTimeMillis();
            if (count == 1 || now - lastProtectFailLogMs > 60000) {
                lastProtectFailLogMs = now;
                long sinceObservedSec = observedSinceMs == 0 ? -1
                        : (now - observedSinceMs) / 1000;
                log("protect 失败: 累计 " + count + " 次, 当前观察 "
                        + (observedPhysicalDesc == null ? "无"
                                : observedPhysicalDesc)
                        + ", 距网络变化 " + sinceObservedSec + " 秒",
                        sessionToken);
            }
        }
        return ok;
    }

    // 心跳: 主进程靠它判活。安卓 SELinux/hidepid 下主进程看不到
    // 子进程 /proc, 用 /proc 判活会恒误判死亡、循环重建 TUN。
    private static volatile boolean heartbeatRunning = false;
    private static volatile long heartbeatMs = 10000;
    // 心跳代次: 新会话 startHeartbeat 必须换新 token 的线程,
    // 旧线程捕获旧 token 继续发会被主进程 token 守卫丢弃,
    // 心跳过期误判子进程死亡。代次变旧线程下一轮自退。
    private static volatile long heartbeatGen = 0;
    private static volatile long heartbeatToken = 0;

    // :tun 自己升前台服务挂通知保活 (豁免 cached freezer)。
    // 设置常驻 WakeLock 开关 (默认关): 开才在 :tun 持
    // PARTIAL_WAKE_LOCK 常驻 (集成核心与 hev->Xray 普通节点
    // 共用本进程, 两模式都保); 关不持, 照 git 正式版熄屏睡
    // 亮屏自愈。开关值由 CoreService 经 intent 传 (prefs 跨
    // 进程缓存不可靠), 运行中切换走 ACTION_WAKELOCK 即时
    // 持/放。停止/撤销/销毁释放并撤通知。
    private PowerManager.WakeLock tunWakeLock;
    private volatile long tunForegroundToken = 0;

    private synchronized void applyTunWakeLock(boolean enabled) {
        try {
            if (enabled) {
                PowerManager pm = getSystemService(PowerManager.class);
                if (pm == null) return;
                if (tunWakeLock == null) {
                    tunWakeLock = pm.newWakeLock(
                            PowerManager.PARTIAL_WAKE_LOCK, "cc.bgb.tsuxray:tun");
                    tunWakeLock.setReferenceCounted(false);
                }
                if (!tunWakeLock.isHeld()) {
                    tunWakeLock.acquire();
                    log(":tun 常驻 WakeLock 已持有 (设置开关开, 熄屏保活, 费电)",
                            tunForegroundToken);
                }
            } else if (tunWakeLock != null && tunWakeLock.isHeld()) {
                tunWakeLock.release();
                log(":tun 常驻 WakeLock 已释放 (设置开关关, 照正式版熄屏睡亮屏自愈)",
                        tunForegroundToken);
            }
        } catch (Exception e) {
            log(":tun WakeLock 切换失败: " + e, tunForegroundToken);
        }
    }

    private void startTunForeground(long sessionToken) {
        tunForegroundToken = sessionToken;
        try {
            NotificationManager nm = getSystemService(NotificationManager.class);
            if (nm != null && nm.getNotificationChannel("core") == null) {
                nm.createNotificationChannel(new NotificationChannel(
                        "core", "TsuXray", NotificationManager.IMPORTANCE_LOW));
            }
            Notification n = new Notification.Builder(this, "core")
                    .setContentTitle("TsuXray 运行中")
                    .setContentText("TUN 网关运行中")
                    .setSmallIcon(android.R.drawable.stat_sys_upload_done)
                    .setOngoing(true).build();
            if (Build.VERSION.SDK_INT >= 29) {
                startForeground(2, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
            } else {
                startForeground(2, n);
            }
            log(":tun 前台服务通知保活已开", sessionToken);
        } catch (Exception e) {
            log(":tun 前台服务启动失败: " + e, sessionToken);
        }
    }
    private synchronized void stopTunForeground() {
        try { stopForeground(STOP_FOREGROUND_REMOVE); } catch (Exception ignored) {}
        if (tunWakeLock != null && tunWakeLock.isHeld()) {
            try { tunWakeLock.release(); } catch (Exception ignored) {}
        }
        tunWakeLock = null;
    }

    private void startHeartbeat(long sessionToken) {
        if (heartbeatRunning && heartbeatToken == sessionToken) return;
        heartbeatRunning = true;
        heartbeatToken = sessionToken;
        final long gen = ++heartbeatGen;
        Thread t = new Thread(() -> {
            while (heartbeatRunning && gen == heartbeatGen
                    && sessionToken == token) {
                event("heartbeat", "", sessionToken);
                // 低频补查兜底: 事件通道万一漏推, 心跳周期内
                // 捞残留日志并查核心存活。判死上限约 2 个心跳
                // 周期 (默认 10 秒档约 20 秒); 亮屏广播立刻补查。
                checkCoreAlive(sessionToken);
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
        if (intent != null && ACTION_MONITOR.equals(intent.getAction())) {
            final long sessionToken = token;
            final int sid = startId;
            Thread t = new Thread(() -> {
                if (sessionToken == 0) {
                    log("[监控] 内部版本" + Diagnostics.INTERNAL_BUILD
                            + " :tun核心进程: 未运行", sessionToken);
                } else {
                    String stats0 = null;
                    try { stats0 = Mobile.packetStats(); } catch (Throwable ignored) {}
                    for (String line : Diagnostics.sampleProcess(
                            ":tun核心进程", Process.myPid(), 10)) {
                        log(line, sessionToken);
                    }
                    try {
                        String stats1 = Mobile.packetStats();
                        log("[监控] 内部版本" + Diagnostics.INTERNAL_BUILD
                                + " 唤醒差值/10秒: "
                                + Diagnostics.statsDiff(stats0, stats1),
                                sessionToken);
                    } catch (Throwable ignored) {}
                }
                if (token == 0) stopSelf(sid);
            }, "tsu-monitor");
            t.setDaemon(true);
            t.start();
            return START_NOT_STICKY;
        }
        if (intent != null && ACTION_WAKELOCK.equals(intent.getAction())) {
            // 运行中切换开关: 只持/放锁, 不动 token/心跳/会话。
            // TUN 未起 (token=0) 时不持有, 免没人释放。
            if (token != 0) {
                applyTunWakeLock(intent.getBooleanExtra(
                        "residentWakeLock", false));
            } else {
                // TUN 未起时被开关通知拉起的空实例: 不持锁,
                // 按 startId 停自己, 不误杀随后排队的启动。
                stopSelf(startId);
            }
            return START_NOT_STICKY;
        }
        if (intent != null && ACTION_STOP.equals(intent.getAction())) {
            heartbeatRunning = false;
            stopTun(token);
            stopTunForeground();
            stopSelf();
            return START_NOT_STICKY;
        }
        token = intent != null ? intent.getLongExtra("token", 0) : 0;
        final long sessionToken = token;
        // 先上报 pid: 主进程切换时靠它杀子进程清 hev native 状态。
        long hb = intent != null ? intent.getLongExtra("heartbeatMs", 10000) : 10000;
        if (hb == 2000 || hb == 5000 || hb == 10000) heartbeatMs = hb;
        startTunForeground(sessionToken);
        applyTunWakeLock(intent != null && intent.getBooleanExtra(
                "residentWakeLock", false));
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
        String ipv6Eff = intent != null
                ? intent.getStringExtra("ipv6Effective") : null;
        if (ipv6Eff != null && !ipv6Eff.isEmpty())
            lastIpv6Effective = ipv6Eff;
        else if (ipv6Tunnel) lastIpv6Effective = "tunnel";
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
    // 只有 MTU 不同: hev 1500 (普通 Xray 不变), 集成核心直连
    // 9000 与配置 tun-mtu=9000 对齐; via 按 mtu。
    private ParcelFileDescriptor establishTun(int mtu, String bypass,
                                          int appMode, boolean integrated,
                                          String tunAddr,
                                          boolean ipv6Tunnel,
                                          long sessionToken)
            throws Exception {
        Builder builder = new Builder();
        builder.setSession("TsuXray");
        builder.setMtu(mtu);
        // establish 前判定双开后启动: 已有另一层 VPN 才绑
        // 物理网绕开; 先启动/单开不声明 underlying, 底层
        // 由系统按默认网自动判定, WiFi 自动连接归系统。
        // 实际绑定在 observePhysicalNetwork(initial) 里做
        // (establish 后、核心启动前), 这里只判定+打日志。
        ConnectivityManager cm = connectivityManager();
        {
            // 先清上一会话残钉再判定: boundNetwork 跟踪重置
            // 不等于实际解绑, 残钉会让只读侧继续钉旧网。
            if (cm != null) unbindDual(cm, sessionToken);
            log("网络清单(scan): " + networkInventory(cm)
                    + ", 本进程 uid=" + Process.myUid(), sessionToken);
            boolean otherVpn = scanOtherVpn(cm);
            dualBindMode = shouldBindPhysical(integrated, otherVpn);
            // 不再睡 150ms 复扫等对方 establish 进列表:
            // establish 后立即复扫 + 1.5 秒后重建判定 (见下)
            // 已覆盖同时启动竞态, 这 150ms 只拖每次单开启动。
            boundNetwork = null;
            boundToken = 0;
            wifiYielding = false;
            wifiYieldingSinceMs = 0;
            wifiYieldTimedOut = false;
            Network physical = bestPhysicalNetwork(cm, dualBindMode);
            log(dualBindMode
                    ? "VPN 底层网络: 双开后启动 ("
                            + dualBindReason
                            + "), 绑物理网绕开先启动那层"
                            + "; 已验证优先, 未验证也绑; 当前观察: "
                            + (physical != null
                                    ? describeNetwork(cm, physical)
                                    : "无物理网络") + ")"
                    : "VPN 底层网络: 跟随系统默认 (只读观察: "
                            + (physical != null
                                    ? describeNetwork(cm, physical)
                                    : "无已验证物理网络") + ")",
                    sessionToken);
        }
        // 双开内部分开 (同节点双开): 绑定侧内层地址末段 +1
        // 与只读侧错开。会话/源端口/paths 本就是两进程各自
        // 独立握手独立 socket, 唯一共享冲突是内层地址: 服务端
        // multi hub 按内层地址把回包分发到会话, 两侧同为默认
        // 10.9.0.2 时后握手/跳跃的一侧抢走回包路由, 另一侧
        // 包面断流。只读侧保持原址, 绑定侧错开一格。
        requestedTunAddr = tunAddr;
        effectiveTunAddr = tunAddr;
        if (integrated && tunAddr != null) {
            effectiveTunAddr = identityTunAddr(tunAddr,
                    getPackageName(), Process.myUid());
            // 无条件打行 (含主屏 .2): 旧版只在错位时打,
            // 主屏实际地址在日志里验不了 (盲区)。
            log("身份定址: 内层地址 " + tunAddr + " -> "
                    + effectiveTunAddr + " (包名xuserId="
                    + (Process.myUid() / 100000)
                    + ", 与启动顺序无关)", sessionToken);
        }
        String addrForTun = effectiveTunAddr != null ? effectiveTunAddr : tunAddr;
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
            builder.addAddress(addrForTun, 24);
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
                        addrForTun.substring(addrForTun.lastIndexOf('.') + 1));
            } catch (Exception ignored) {}
            builder.addAddress("fd09::" + Integer.toHexString(last), 64);
            log("TUN IPv6 tunnel: " + addrForTun + " + fd09::"
                    + Integer.toHexString(last) + "/64, ::/0 走隧道"
                    + " (route.ipv6=tunnel)",
                    sessionToken);
        } else {
            builder.addAddress("fd00::2", 128);
            // block/direct 也打日志行 (此前只有 tunnel 有行,
            // 判读缺口): fd00::2/128 只收不漏, ::/0 进 TUN
            // 由核心按 route.ipv6 拒绝 (block) 或直连 (direct)。
            log("TUN IPv6 " + (integrated ? lastIpv6Effective
                    : "普通节点")
                    + ": fd00::2/128 只收不漏, ::/0 进 TUN"
                    + (integrated
                            ? " (route.ipv6=" + lastIpv6Effective + ")"
                            : ""),
                    sessionToken);
        }
        for (String route : PUBLIC_ROUTES) {
            int slash = route.indexOf('/');
            builder.addRoute(route.substring(0, slash),
                    Integer.parseInt(route.substring(slash + 1)));
        }
        builder.addRoute("::", 0);
        // 集成模式 DNS 必须直连国内解析器: 1.1.1.1 走隧道会把
        // 国内域名解析成海外 CDN IP。223.5.5.5 在 china-direct
        // 段内走直连。核心 dns 键安卓不读 (桌面参数), App 不
        // 自创解析器入口。Xray 路径保持 1.1.1.1 内部分流。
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
        ParcelFileDescriptor fd = builder.establish();
        // 同时启动竞态: 两侧都在对方 establish 前扫到无
        // VPN 时双双只读, 后启动者上行照样丢。establish
        // 后复扫一次 (ownerUid 排除自己): 发现另一层就
        // 转双开绑定; 对方更晚启动时它自己会扫到并绑,
        // 本侧保持只读。两侧同理, 不分主系统/分身。
        if (fd != null && !dualBindMode && shouldBindPhysical(integrated, true) && scanOtherVpn(cm)) {
            // 同时启动原子判定: 跨主系统/分身无共享文件锁
            // (各自沙盒), 用系统 VPN 列表+ownerUid 定序:
            // uid 大者绑、uid 小者只读, 两侧算出同一结论,
            // 不双绑不双不绑。先启后启的正常顺序在
            // establish 前已判定, 不走这里。
            if (otherVpnOwnerUid > 0
                    && otherVpnOwnerUid > Process.myUid()) {
                log("VPN 底层网络: 同时启动定序, 对方 uid 大"
                        + "由对方绑, 本侧只读", sessionToken);
            } else {
                dualBindMode = true;
                log("VPN 底层网络: establish 后复扫发现另一层"
                        + " VPN (同时启动定序本侧绑), 转双开"
                        + "后启动绑定: " + dualBindReason,
                        sessionToken);
                // 3300-dual: 迟判定转绑定时 TUN 内层地址已定
                // .2, 只绑物理不改址会与另一侧同址互抢回包
                // (双开无效)。核心未启动, 关 TUN 重建一次:
                // 重建走 establish 前判定, 内层错开 .3、配置
                // tun-addr 同步、绑定在核心 socket 前生效。
                // 只重建一次防循环 (dualRebuildDone 闩锁)。
                if (integrated && !dualRebuildDone) {
                    dualRebuildDone = true;
                    try { fd.close(); } catch (Exception ignored) {}
                    return establishTun(mtu, bypass, appMode,
                            integrated, tunAddr, ipv6Tunnel,
                            sessionToken);
                }
            }
        }
        if (fd != null && !dualBindMode && shouldBindPhysical(integrated, true)) {
            // 对方 establish 晚于本侧复扫的窗口: 1.5 秒后再
            // 扫一次, 发现另一层且定序归本侧才转绑定。
            new Handler(Looper.getMainLooper()).postDelayed(() -> {
                if (token == sessionToken && !dualBindMode
                        && !dualRebuildDone
                        && scanOtherVpn(connectivityManager())
                        && !(otherVpnOwnerUid > 0
                                && otherVpnOwnerUid
                                        > Process.myUid())) {
                    // 延迟命中整会话重建 (3838): 此时核心
                    // 已启动、path socket 已创建、内层地址
                    // 已定 .2, 只 bindProcess 救不回旧
                    // socket 且同址互抢。停核心关 TUN 后
                    // 重放本会话: establish 前判定双开,
                    // 内层错开 .3、绑物理网后再起核心,
                    // 与立即复扫重建路径统一。只重建一次。
                    dualRebuildDone = true;
                    log("VPN 底层网络: 延迟复扫发现另一层 VPN,"
                            + " 整会话重建转双开后启动绑定: "
                            + dualBindReason, sessionToken);
                    rebuildDualSession(sessionToken);
                }
            }, 1500);
        }
        return fd;
    }

    // 延迟复扫命中后的整会话重建 (3838): 工作线程停核心关
    // TUN, 等集成启动线程退出 (防旧线程迟到 stopTun 误杀
    // 新核心), 再按保存参数重放。stopTun 会注销观察并清
    // dualRebuildDone, 重放前重新置闩防循环重建; token 不
    // 变, CoreService 按 started 事件恢复状态。
    private void rebuildDualSession(long sessionToken) {
        Thread t = new Thread(() -> {
            boolean wasIntegrated = integratedMode;
            stopTun(sessionToken);
            long deadline = System.currentTimeMillis() + 10000;
            while (integratedStarting
                    && System.currentTimeMillis() < deadline) {
                try { Thread.sleep(100); } catch (Exception ignored) {}
            }
            if (token != sessionToken) return;
            dualRebuildDone = true;
            log("双开延迟重建: 旧会话已停, 按双开后启动重建"
                    + " (内层错开 .3, 绑物理网后起核心)",
                    sessionToken);
            if (wasIntegrated) {
                startTunIntegrated(
                        lastConfigFile == null ? "config.toml"
                                : lastConfigFile,
                        lastBypass, lastAppMode, lastTunAddr,
                        lastIpv6Tunnel, sessionToken);
            } else if (lastPort > 0) {
                startTun(lastPort, lastBypass, lastAppMode,
                        sessionToken);
            }
        }, "dual-rebuild");
        t.setDaemon(true);
        t.start();
    }

    private synchronized void startTun(int port, String bypass, int appMode,
                                       long sessionToken) {
        integratedMode = false;
        lastPort = port;
        lastBypass = bypass;
        lastAppMode = appMode;
        try {
            tunFd = establishTun(1500, bypass, appMode, false, "10.9.0.2", false,
                    sessionToken);
            if (tunFd == null) {
                log("TUN 建立失败: establish 返回 null", sessionToken);
                unregisterNetworkObserver();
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
            // hev 只连本机 127.0.0.1 的 Xray 入站; 普通节点
            // 出站 socket 在 Xray 子进程。只读观察网络状态,
            // 不钉网络 (分身双开普通节点仍可能 EPERM)。
            registerNetworkObserver(sessionToken);
            observePhysicalNetwork(sessionToken, true);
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
            unregisterNetworkObserver();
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
        lastConfigFile = configFile;
        lastBypass = bypass;
        lastAppMode = appMode;
        lastTunAddr = tunAddr;
        lastIpv6Tunnel = ipv6Tunnel;
        final long gen = ++integratedGen;
        Thread t = new Thread(() -> {
            integratedStarting = true;
            try {
                // 首次触碰 Mobile 之前预加载选中集成核心;
                // 不一致已上报 failed, 不建 TUN 等杀进程重建。
                if (!preloadGojni(sessionToken)) return;
                File cfgFile = new File(getFilesDir(), configFile);
                String config = new String(Files.readAllBytes(cfgFile.toPath()),
                        StandardCharsets.UTF_8);
                // 落盘配置守卫: 开机自启/被杀恢复直接复用旧
                // config.toml, 不经 MainActivity 写配置校验。
                // via+非 UDP (含大小写/转义写法) 拒绝启动;
                // 直连 tun-mtu 强制官方 1380, via 按 mtu 改写,
                // establish 与核心同值。
                ViaGuard.GuardResult guard =
                        ViaGuard.guardConfig(config);
                if (guard.error != null) {
                    log("启动拦截 (via 守卫): " + guard.error,
                            sessionToken);
                    unregisterNetworkObserver();
                    event("failed", "via-guard: " + guard.error,
                            sessionToken);
                    stopSelf();
                    return;
                }
                if (guard.warning != null)
                    log(guard.warning, sessionToken);
                config = guard.config;
                // 启动期间已被停止/新会话取代: 不再建 TUN、不再
                // 起核心, 免旧会话迟到 startTun 抢新会话的核心位
                // (关开偶发 "running already" 连不上)。
                if (gen != integratedGen || integratedStopping) return;
                int tunMtu = guard.tunMtu;
                if (!String.valueOf(tunMtu).equals(guard.origTunMtu)) {
                    log("配置守卫: 落盘配置 tun-mtu=" + guard.origTunMtu
                            + "->" + tunMtu + " (直连 9000/via 按 mtu)",
                            sessionToken);
                }
                try {
                    tunFd = establishTun(tunMtu, bypass, appMode, true,
                            tunAddr, ipv6Tunnel, sessionToken);
                } catch (RuntimeException e) {
                    // OEM 拒 MTU 9000: 只回退一次 1380, 核心 tun-mtu 同步。
                    if (tunMtu != ViaGuard.TUN_MTU) throw e;
                    tunMtu = ViaGuard.FALLBACK_TUN_MTU;
                    config = ViaGuard.forceTopKey(config, "tun-mtu", tunMtu);
                    log("TUN MTU 9000 建立被拒 (" + e + "), 回退 1380 重试一次", sessionToken);
                    tunFd = establishTun(tunMtu, bypass, appMode, true,
                            tunAddr, ipv6Tunnel, sessionToken);
                }
                if (tunFd == null) {
                    log("TUN 建立失败: establish 返回 null (集成模式)", sessionToken);
                    unregisterNetworkObserver();
                    event("failed", "", sessionToken);
                    stopSelf();
                    return;
                }
                // 双开内部分开: 配置 tun-addr 与实际 TUN 地址
                // 同步错开, 核心向服务端宣告的内层地址才是
                // 错开后的, hub 回包分发不与另一侧互抢。
                if (effectiveTunAddr != null && requestedTunAddr != null
                        && !effectiveTunAddr.equals(requestedTunAddr)) {
                    config = config.replace(requestedTunAddr + "/24",
                            effectiveTunAddr + "/24");
                    try {
                        int rl = Integer.parseInt(requestedTunAddr.substring(
                                requestedTunAddr.lastIndexOf('.') + 1));
                        int el = Integer.parseInt(effectiveTunAddr.substring(
                                effectiveTunAddr.lastIndexOf('.') + 1));
                        config = config.replace("fd09::" + Integer.toHexString(rl),
                                "fd09::" + Integer.toHexString(el));
                    } catch (Exception ignored) {}
                }
                // 丢弃上一会话残留日志, 免得旧 transport 行误报本会话。
                try { Mobile.logs(); } catch (Throwable ignored) {}
                startCoreEvents(gen, sessionToken);
                log("集成核心启动中 (gomobile TUN 直喂, MTU " + tunMtu + ", 配置 "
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
                // 只读观察网络状态, 不钉网络; 核心 socket 靠
                // protect 绕本 VPN 走系统默认网, 失败计数打日志。
                registerNetworkObserver(sessionToken);
                observePhysicalNetwork(sessionToken, true);
                // control socket 落沙盒: 告诉核心配置真实路径,
                // socket 绑同目录 config.sock (config-next.sock),
                // 不再是工作目录下写不进的 .sock。旧下载核心无
                // 此符号: catch 后照旧 (TCP+token), 不拦启动。
                try {
                    Mobile.setConfigPath(cfgFile.getAbsolutePath());
                } catch (Throwable ignored) {}
                if (gen != integratedGen || integratedStopping) return;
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
                coreEventRunning = false;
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
                unregisterNetworkObserver();
                event("failed", downloadedLoaded ? "gojni-run-failed" : "",
                        sessionToken);
                stopSelf();
            } finally {
                integratedStarting = false;
            }
        }, "integrated-core-start");
        t.setDaemon(true);
        t.start();
    }

    // 核心日志整批广播到主进程 (3853): 连续重复行 (如空闲时
    // "path N: closed while quiet" 一秒几十行) 折叠成一行
    // 带 ×N; 折叠后的行以 \n 连接, 一批只发一次广播, 不再
    // 逐行广播和首包唤醒抢 :tun/主进程 CPU。CoreService
    // 收到后逐行拆回 LogBus 并逐行解析, 内容/顺序与逐行
    // 广播一致。单批超 ~48K 字符才切分多发, 防 Binder
    // 事务上限把整批日志丢掉 (held 上限 500 行的正常批
    // 远在此之下, 仍是一批一广播)。
    private void emitCoreLines(java.util.List<String> lines,
                               long sessionToken) {
        StringBuilder batch = new StringBuilder();
        String prev = null;
        int repeat = 0;
        for (String line : lines) {
            if (line == null || line.trim().isEmpty()) continue;
            if (line.equals(prev)) { repeat++; continue; }
            if (prev != null) {
                appendCoreLine(batch, prev, repeat);
                if (batch.length() >= 49152) {
                    log(batch.toString(), sessionToken);
                    batch.setLength(0);
                }
            }
            prev = line;
            repeat = 0;
        }
        if (prev != null) appendCoreLine(batch, prev, repeat);
        if (batch.length() > 0) log(batch.toString(), sessionToken);
    }

    private static void appendCoreLine(StringBuilder batch,
                                       String line, int repeat) {
        if (batch.length() > 0) batch.append('\n');
        batch.append("[gojni] ").append(line);
        if (repeat > 0) batch.append(" ×").append(repeat + 1);
    }

    private boolean drainMobileLogs(long sessionToken) {
        try {
            String text = Mobile.logs();
            if (text == null || text.isEmpty()) return false;
            // Go 核心日志统一 [gojni] 前缀, 与 Java 侧日志分清;
            // CoreService 按 contains 解析 transport 不受影响。
            java.util.List<String> lines =
                    java.util.Arrays.asList(text.split("\n"));
            boolean had = false;
            for (String line : lines) {
                if (!line.trim().isEmpty()) { had = true; break; }
            }
            if (had) emitCoreLines(lines, sessionToken);
            return had;
        } catch (Throwable ignored) { return false; }
    }

    // 事件回调 (对齐 v2rayNG CoreCallbackHandler): 核心状态事件
    // 推, 不常驻轮询日志。回调只入队立刻返回; 工作线程处理:
    // 状态事件即时广播主进程, 普通日志攒批广播 (熄屏攒批、
    // 亮屏刷出, 上限 500 行丢旧保新)。队列满丢普通日志保状态。
    // 日志整批一广播 (3853), CoreService 拆行解析保留作兜底:
    // 结构化事件漏推/文案改了, 日志通道仍能判定。
    // 判死: core-ended 事件即时; 事件漏推靠心跳补查
    // checkCoreAlive (上限约 2 个心跳周期), 亮屏立刻补查。
    private final java.util.concurrent.ArrayBlockingQueue<String[]>
            coreEventQueue = new java.util.concurrent.ArrayBlockingQueue<>(64);
    private final java.util.ArrayDeque<String> heldLogLines =
            new java.util.ArrayDeque<>();
    private BroadcastReceiver screenReceiver;
    private volatile long coreEventGen = -1;
    private volatile Thread coreEventThread;

    private boolean screenOn() {
        try {
            PowerManager pm = getSystemService(PowerManager.class);
            return pm == null || pm.isInteractive();
        } catch (Exception e) { return true; }
    }

    private void startCoreEvents(long gen, long sessionToken) {
        if (coreEventRunning && coreEventGen == gen) return;
        // 新代次: 旧工作线程捕获旧 gen/token, 还在 poll 里
        // 抢队列事件又按 gen 不符丢弃; 旧 screenReceiver 也
        // 还注册着。先注销旧 receiver、打断旧线程 (它醒来
        // 见代次变自退, 已取走的事件放回队列), 再按新
        // gen/token 起新线程与 receiver。
        if (screenReceiver != null) {
            try { unregisterReceiver(screenReceiver); } catch (Exception ignored) {}
            screenReceiver = null;
        }
        Thread oldThread = coreEventThread;
        if (oldThread != null) oldThread.interrupt();
        // 新会话清队列 (3855): 旧会话未处理事件/熄屏攒日志
        // 不许串进新会话; 事件带 gen 标签, 旧线程抢走再放回
        // 的也按 gen 丢弃 (见工作线程), 清队列才真干净。
        coreEventQueue.clear();
        synchronized (heldLogLines) { heldLogLines.clear(); }
        coreEventRunning = true;
        coreEventGen = gen;
        coreDeadChecks = 0;
        try {
            Mobile.setEventHandler(new EventHandler() {
                @Override
                public void onEvent(String kind, String detail) {
                    // 只入队立刻返回, 不堵核心 dispatch 线程。
                    String[] e = {kind, detail == null ? "" : detail,
                            String.valueOf(gen)};
                    if (coreEventQueue.offer(e)) return;
                    if ("logbatch".equals(kind)) return; // 满丢普通日志
                    // 状态事件: 挤掉最旧普通日志再入队。
                    for (String[] q : coreEventQueue) {
                        if ("logbatch".equals(q[0])) {
                            coreEventQueue.remove(q);
                            break;
                        }
                    }
                    coreEventQueue.offer(e);
                }
            });
        } catch (Throwable e) {
            // 旧核心无回调接口: 退回心跳补查+日志兜底, 不假报。
            log("核心事件回调注册失败, 退回心跳补查: " + e, sessionToken);
        }
        Thread t = new Thread(() -> {
            while (coreEventRunning && gen == integratedGen) {
                String[] e;
                try {
                    e = coreEventQueue.poll(30,
                            java.util.concurrent.TimeUnit.SECONDS);
                } catch (Exception ex) { continue; }
                if (e == null) continue;
                if (gen != integratedGen) break; // 旧线程自退
                // 事件 gen 标签须与本会话一致: 旧会话事件
                // (含清队列前被旧线程抢走的) 直接丢弃, 不放回
                // 串进新会话 (3855)。
                if (e.length < 3
                        || !String.valueOf(gen).equals(e[2]))
                    continue;
                handleCoreEvent(e[0], e[1], gen, sessionToken);
            }
        }, "integrated-core-events");
        coreEventThread = t;
        t.setDaemon(true);
        t.start();
        // 亮屏立刻补查: 熄屏攒的日志刷出 + 核心存活复查,
        // 熄屏判死不拖到下一个心跳周期之后。
        try {
            screenReceiver = new BroadcastReceiver() {
                @Override
                public void onReceive(Context c, Intent i) {
                    // 3853: 解锁刷 held 日志 (上限 500 行) 不在
                    // :tun 主线程 receiver 里做, 与解锁首包抢
                    // 主线程; 入核心事件队列由工作线程整批刷
                    // 出+补查, 与 logbatch/状态事件同序处理。
                    // 非 logbatch 类, 队列满时挤掉最旧普通日志
                    // 保它 (见 onEvent)。
                    String[] e = {"flush-held", "",
                            String.valueOf(gen)};
                    if (!coreEventQueue.offer(e)) {
                        for (String[] q : coreEventQueue) {
                            if ("logbatch".equals(q[0])) {
                                coreEventQueue.remove(q);
                                break;
                            }
                        }
                        coreEventQueue.offer(e);
                    }
                }
            };
            registerReceiver(screenReceiver,
                    new IntentFilter(Intent.ACTION_USER_PRESENT));
        } catch (Exception ignored) {}
    }

    private void handleCoreEvent(String kind, String detail,
            long gen, long sessionToken) {
        // 代次+token 双查 (3855): 处理途中会话已换, 旧事件
        // 不许再广播/判死新会话。
        if (gen != integratedGen || sessionToken != token) return;
        if ("logbatch".equals(kind)) {
            if (!screenOn() && integratedStarted) {
                synchronized (heldLogLines) {
                    for (String line : detail.split("\n")) {
                        if (!line.trim().isEmpty()) heldLogLines.add(line);
                    }
                    while (heldLogLines.size() > 500) heldLogLines.poll();
                }
                return;
            }
            emitLogLines(detail, sessionToken);
            return;
        }
        // 状态事件即时: 先刷熄屏攒的日志保顺序, 再广播状态。
        flushHeldLogs(sessionToken);
        if ("flush-held".equals(kind)) {
            // 解锁: held 已在上面整批刷出, 再补查存活 (原
            // receiver 主线程的 flush+check, 现工作线程同序)。
            checkCoreAlive(sessionToken);
        } else if ("tunnel-up".equals(kind)) {
            drainMobileLogs(sessionToken);
            log("核心事件: tunnel-up", sessionToken);
        } else if ("core-ended".equals(kind)) {
            if (integratedStarted && !integratedStopping) {
                onCoreDead(sessionToken,
                        detail.isEmpty() ? "核心已结束" : detail);
            }
        } else {
            // transport-udp/tcp、smart-dns-failed、
            // stream-zombie-restart: 结构化状态直达主进程,
            // 日志行随后经 logbatch 到达再解析一次作兜底。
            event(kind, detail, sessionToken);
        }
    }

    private void emitLogLines(String text, long sessionToken) {
        emitCoreLines(java.util.Arrays.asList(text.split("\n")),
                sessionToken);
    }

    private void flushHeldLogs(long sessionToken) {
        java.util.List<String> lines;
        synchronized (heldLogLines) {
            if (heldLogLines.isEmpty()) return;
            lines = new java.util.ArrayList<>(heldLogLines);
            heldLogLines.clear();
        }
        emitCoreLines(lines, sessionToken);
    }

    // 心跳/亮屏补查: 捞残留日志 (事件漏推兜底) + tunRunning
    // 连续两次 false 判死。普通 Xray 节点不走集成核心, 无此
    // 回调, 旧路径 (hev 心跳 + CoreService 进程监视) 不变。
    private void checkCoreAlive(long sessionToken) {
        // 心跳在途 token 查 (3855): 旧心跳线程睡醒/补查时
        // 会话已换, 不许拿旧 token 判死/捞日志串新会话。
        if (sessionToken != token
                || !integratedMode || !integratedStarted
                || integratedStopping) {
            return;
        }
        // 后台降耗: 熄屏心跳补查不捞日志逐行广播唤醒主进程
        // (logbatch 熄屏本就攒批, 亮屏 USER_PRESENT 刷出;
        // 判死仍靠 tunRunning, onCoreDead 仍全量捞日志)。
        if (screenOn()) drainMobileLogs(sessionToken);
        boolean alive;
        try {
            alive = Mobile.tunRunning();
        } catch (Throwable e) {
            alive = e instanceof Exception;
            if (!alive) log("集成核心 tunRunning 查询失败: " + e, sessionToken);
        }
        if (alive) {
            coreDeadChecks = 0;
        } else if (++coreDeadChecks >= 2) {
            onCoreDead(sessionToken, "tunRunning=false (心跳补查)");
        }
    }

    private void onCoreDead(long sessionToken, String why) {
        if (sessionToken != token) return; // 旧会话判死不打新会话
        drainMobileLogs(sessionToken);
        flushHeldLogs(sessionToken);
        try {
            String le = Mobile.lastError();
            if (le != null && !le.isEmpty()) {
                log("集成核心退出原因 lastError=" + le, sessionToken);
            }
        } catch (Throwable ignored) {}
        log("集成核心异常退出 (" + why + "), 上报重建", sessionToken);
        integratedStarted = false;
        running = false;
        coreEventRunning = false;
        if (tunFd != null) {
            try { tunFd.close(); } catch (Exception ignored) {}
            tunFd = null;
        }
        unregisterNetworkObserver();
        event("failed", "", sessionToken);
        stopSelf();
    }

    private synchronized void stopTun(long sessionToken) {
        // integratedStarting 也算活动: 启动线程还在预加载/建 TUN
        // 时关连接, 核心虽未起, 旧线程随后仍会 startTun; 不停
        // 它的话新会话 startTun 撞 "running already" 偶发连不上。
        // Mobile.stopTun 幂等且等旧运行真正结束, 无运行是空转。
        boolean wasActive = running || tunFd != null || integratedStarted
                || integratedStarting;
        if (integratedMode) {
            integratedStopping = true;
            integratedGen++;
            integratedStarted = false;
            if (wasActive) {
                // 先停核心再关 fd: 核心还在读 fd 时关 fd 会让它报错退出。
                try { Mobile.stopTun(); } catch (Throwable ignored) {}
                drainMobileLogs(sessionToken);
            }
            coreEventRunning = false;
        } else if (running) {
            // TProxyStopService 阻塞等 hev 工作线程结束才返回。
            try { TProxyService.TProxyStopService(); } catch (Throwable ignored) {}
        }
        running = false;
        if (tunFd != null) {
            try { tunFd.close(); } catch (Exception ignored) {}
            tunFd = null;
        }
        // 注销只读观察并清残钉: 停 TUN 后本进程 socket 回到
        // 系统默认路由, 不留旧版绑定残留。
        unregisterNetworkObserver();
        if (screenReceiver != null) {
            try { unregisterReceiver(screenReceiver); } catch (Exception ignored) {}
            screenReceiver = null;
        }
        try { Mobile.setEventHandler(null); } catch (Throwable ignored) {}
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
        stopTunForeground();
        super.onRevoke();
    }

    @Override
    public void onDestroy() {
        heartbeatRunning = false;
        stopTun(token);
        stopTunForeground();
        if (instance == this) instance = null;
        super.onDestroy();
    }
}
