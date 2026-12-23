# TsuXray

安卓 arm64 客户端：**tsubasa 集成 TUN 核心 + Xray 普通节点**。

当前版本 **0.2.0.0**，内置隧道核心为 tsubasa / yamabiko **310.29**（协议代 310，与 301.01/300.x 服务端不互通，App 与服务端须同步更新），只用内置核心，随 App 更新，不再下载或读取外部隧道核心。

0.2.0.0：310.29 核心；单开只读不钉网（WiFi 自动连接不受影响）、后启动绑物理网双开、配置去重防重复重启、同节点双开内部分离、秒开、常驻 WakeLock 开关改到 :tun 进程（默认关）。服务端跑 s.sh 一键更新同步。

tsubasa 是两台自己机器之间的 UDP 抗丢包隧道：FEC 前向纠错补丢包、streams 条带修复、多端口试流、握手伪装。服务端跑 tsubasa-tun 网关模式，客户端连上去整机流量走隧道。官方没有安卓端，这是第三方客户端，代码 AI 辅助，真机实测可用。

流量路径：tsubasa 节点走集成核心 TUN 直喂（不经 Xray/hev）；普通节点（VLESS/VMess/Trojan/SS/SOCKS）走 Xray + hev TUN。

## 下载

<p align="center"><a href="docs/preview.webp"><img src="docs/preview.webp" width="720" alt="TsuXray 界面预览（主页 / 节点 / 设置）"></a></p>

# 📥 下载安卓 App 安装包 (latest)

## https://github.com/bigcow666/tsuxray/releases/latest

- 官方桌面客户端 yamabiko（Windows / macOS / Linux）：https://github.com/AFK-in-RL/yamabiko
- 官方 tsubasa：https://github.com/AFK-in-RL/tsubasa/releases

## 功能

- 双模式：tsubasa 集成 TUN 直喂；普通节点 Xray + hev TUN，TUN 开关只管普通节点
- 301.01：streams 条带修复、多端口试流（服务端开多端口范围，客户端自动试流选路）、端口跳跃时间、max-rate 限速、隧道内 IPv6、客户端互通（服务端开关，默认关）
- 握手伪装四选一互斥：关闭 / Chrome QUIC / TLS / obfs 混淆，新建节点默认 Chrome QUIC、伪装域名留空自己填；切 TCP 自动跳 TLS，切回 UDP 向跳 Chrome QUIC 并提示；传输策略只有自动（UDP 优先、回退真 TCP）/UDP/TCP，fake-TCP 安卓需 root 已去掉，旧链接 faketcp/faketcp-auto 导入自动转 tcp/auto，QUIC/TLS 须服务端同步开启并填伪装域名
- 节点编辑：基本配置与高级网络选项行式卡片，常用参数默认展开，多路径 paths 节点内 +/- 调节（1–8，默认 4）；服务器地址与端口分开填，IPv6 地址不用括号（填错当场提示；域名解析出 IPv6 也能连）；隧道地址可自定义（默认 10.9.0.2，互通时各设备填不同，IPv6 随之对应）
- 高级 TOML 全屏编辑：单独入口打开显示当前配置，粘贴整份官方配置也可，保存后以 TOML 为准覆盖菜单选择，没改动不显示保存，保存前确认，可清空恢复菜单选择
- 链接导入导出：官方格式与自定义格式都认；复制链接直接复制官方格式，导出全部可选官方或自定义格式；同节点两种格式导入只留一个、覆盖更新，备注可重复；折行链接自动拼接
- 官方链接格式：`tsubasa://密码@服务器:端口?x-transport=auto&look=quic&sni=www.bing.com#备注`，一键脚本生成的就是官方格式，官方客户端也能导入
- 规则：国内 IP + 私有网段直连、其余走隧道，国外黑名单强制隧道，UDP443 拒绝逼 TCP；手动分流规则优先于三档与智能 DNS（智能 DNS 默认关）；分应用全部 / 白名单 / 绕过
- 主页显示速度、下行丢包、已补回、上行丢包、残余丢包、真实 TCP 延迟（绕 TUN 直连测），及隧道实际协商状态
- IPv6 三档：自动（逼回 IPv4，默认）/ 禁止 / 允许（IPv6 走隧道或代理，不直连；tsubasa 节点须 300.04+ 服务端，普通节点纯 IPv6 站可连）；日志 IPv6 连接标 [IPv6]
- 本地/WebDAV 备份恢复（设置→备份与恢复，含节点密码勿分享）
- 保活：前台服务、核心异常自动重启、开机自启（默认关）；手动开启自动清旧缓存，节点/规则/设置保留
- 分应用页内存优化：图标小图懒加载缓存、应用名磁盘缓存（系统应用按需取标签），打开分应用内存峰值从约 445MB 降到 80MB 内，不再全量加载全部应用资源
- 快速切节点/改名单不再出现 operation not permitted 丢包（等旧 VPN 拆除再重建；白名单清空挂起不重启，自动选中后一轮切换）
- 日志页可导出日志（保存到文件 / 分享发送）；主系统+分身双开可用（:tun 绑物理网络，互不干扰）
- 高级 TOML 保存校验：未知键、点号键、单引号、未闭合双引号、look 与 tcp-sni 冲突当场拦截提示
- 发热优化：网络回调守卫（带宽估计等高频回调不再全量扫描网络）、轻流量 ack 降频（试探路径测量期间不降频，不拖长判定）
- FEC 残余丢包目标：全局默认 0.001（官方默认），节点里可单独覆盖（空=用全局，烂线路填 0.0005），链接带 x-fec-target
- App 更新提示，跳浏览器下载 APK

## 服务端一键脚本

服务端是官方 tsubasa 程序，TsuXray 只是安卓客户端。一台能开 TUN 的 VPS 就行，容器机大概率不行。安全组放行 UDP 端口范围 + TCP 首端口。

```bash
curl -fsSL https://raw.githubusercontent.com/bigcow666/tsuxray/main/s.sh | bash
```

脚本现行版 **9.7.30**，菜单式管理：安装/更新（菜单 1 选装服务端/中转端/都装）、一键更新到最新版、查看状态与导入链接、功能设置（obfs/look 伪装一键互切，站点记住；填 off 关 look 自动开 obfs、永不裸连）、Streams、换密码、换端口、重启、日志、卸载、一键切换多端口/单端口（菜单 11）、切换内核（菜单 12，310.34/301.01 两档配置分开存）、中转设置（菜单 13）。310 档为官方 **310.34** 包（写死版本+校验 SHA256，不自动拉最新；310 各版互通，310.29 以后服务端须配 v0.2.0.0 及以后客户端，旧客户端用 301.01 档），301.01 档为本仓库镜像。look QUIC 伪装+端口跳跃 10m+FEC+Streams；全新安装可选多端口（默认 8 个、数量可改）或单端口，两种模式都保留端口跳跃；支持隧道内 IPv6、客户端互通，空闲断线自动重连。生成的导入链接是官方格式，复制到 App 导入即可。

中转（菜单 13，**测试功能，未真机验证**）：官方加密链一条链，中转机转给出口组（多个出口=故障转移，不分流）；**默认不带链**，新装服务端不带链入口，要中转时在落地机菜单 13 开链入口（服务端另开一组 UDP 端口，安全组须放行，最好只放中转机 IP），直连照常。链密码整条链同一个：中转机、落地机、App 都填同一个，App 连接密钥填落地服务端密码；查看链接时会单独提示链入口端口和链密码。监听（接 App）与上行（去下一跳）传输分开设（UDP/faketcp/auto），链入口只收 UDP、上行须 UDP 才能直达落地；选 faketcp 时客户端或者上级中转端必须有 root 权限，Android 未 root 选不了 faketcp。伪装中转机与落地机须一致。

## App 使用

1. 从 [releases](https://github.com/bigcow666/tsuxray/releases) 装 APK（arm64，自签名侧载，系统报开发者未验证正常）
2. 服务端跑一键脚本，复制它打印的官方格式链接，在 App 节点页粘贴导入
3. 主页点启动，日志显示协商成功就是通了

注意事项：FEC、握手伪装两端必须对齐；Chrome QUIC 伪装须服务端同步开启 look 并填同名伪装域名。客户端互通须服务端手动开启，开启后连入同一服务器的设备可互相访问，请勿分享节点。

> **⚠️ 注意：新 App 0.2.0.0 及以后只支持 310 内核**
>
> - App 0.2.0.0 起内置核心为 **310.29**（协议代 310），**只支持 310 服务端**，与 **301.01 / 300.x / rc3 旧服务端不互通**：旧服务端握手直接失败、连不上，不是慢一点，是完全断联。
> - 反过来也一样：310 服务端不认旧 App（0.1.9.x，301.01/300 核心），旧 App 连 310 服务端同样握手失败。
> - **App 和服务端必须同步更新**，只升一边必断联。顺序：先在服务器跑一键更新升到 310.29，再装 App 0.2.0.0；或两边一起升，升完再连。
> - 服务端升级命令（菜单里一键更新到最新版，或直接跑）：
>   ```bash
>   curl -fsSL https://raw.githubusercontent.com/bigcow666/tsuxray/main/s.sh | bash
>   ```
> - 还要用旧 App 的：服务端别升，或用脚本菜单 12 切回 301.01 档配旧 App（两档配置分开存，切回不丢原配置）；切回后 0.2.0.0 就连不上了，两边只能选一代。
> - 310.29 与 310.30 互通（310.30 只是加了包模式警告，空口没变），服务端是 310.30 也能配 0.2.0.0，不用为 310.30 单独升 App。

## 构建

隧道核心源码在 `core/`（`core/tsubasa` + `core/yamabiko`，310.29 含安卓 TUN 接口与本地扩展，许可证见各自 LICENSE/NOTICE）。仓库不放大二进制：核心里的图片等二进制资源未收入，`core/yamabiko/internal/countries/networks.gz` 以 base64 文本 `networks.gz.b64` 存放，构建核心前先解码还原：

```bash
base64 -d core/yamabiko/internal/countries/networks.gz.b64 > core/yamabiko/internal/countries/networks.gz
```

隧道核心只用内置：用 gomobile 从 `core/` 编出集成核心 `mobile.aar` 后再构建 App，不从网上下载隧道核心。Xray 核心、hev-socks5-tunnel 与 geodata 构建时下载。

需要 JDK 17+、Android SDK build-tools 34、platform android-34：

```bash
export ANDROID_HOME=/path/to/android-sdk
export MOBILE_AAR=/path/to/mobile.aar
bash scripts/build-apk.sh
```

产物 `tsuxray.apk`（arm64-v8a，minSdk 26）。签名默认生成 debug keystore，可用 `KEYSTORE` / `KEYSTORE_PASS` 环境变量指定自己的。

## 说明

- tsubasa / yamabiko 为 PolyForm Noncommercial 1.0.0，非商业使用
- 自签名侧载，安装时系统提示开发者未验证属正常
