# TsuXray

安卓 arm64 客户端：**tsubasa 集成 TUN 核心 + Xray 普通节点**。

当前版本 **0.2.0.7**（内部标记 3871，正式版），内置隧道核心为 tsubasa / yamabiko **313.71**（服务端请同步升级到 313.71，旧服务端可连但速度/新功能需两端同升），只用内置核心，随 App 更新，不再下载或读取外部隧道核心。

> **注意：服务端请同步升级到 313.71**。官方说明：313.43 及以前的服务端，有其密码者可使其停机，应更新；旧服务端仍可连（310/312/313 空口互通），但速度/新功能需两端同升。

0.2.0.7：核心升官方 313.71（内部标记 3871）：合官方 313.70+313.71——服务端/客户端防停机修复、look 伪装数据报不超浏览器 1250 字节且自动选站扩到 29 站、上传批量发送（服务端/Linux，安卓端不用批量发送、保持逐包直写）、握手/报告更省、内存占用降低、规则系统扩展（桌面端为主，安卓分应用/手动规则不变）、[apps] 旧表兼容读取；QUIC 仍官方 VN、无自创开关，主页仍官方计数；日志脱敏、配置原子写入、损坏配置备份恢复。服务端脚本现行 s.sh 9.7.42（本次未改，新装默认 313.71+look 自动，菜单 [2] 一键升 313.71），本次 App 推送不含 s.sh（仓库现行版即 9.7.42）。

0.2.0.6：核心升官方 313.43；QUIC 改官方 VN（`streams.http3 = false`，无 App 自创拒绝开关，见下「QUIC：官方 VN」）；主页丢包/已修复改官方计数（入站丢包 `loss_pct`、已修复 `recovered`/`delivered` 单行、每 path 官方 `loss`/`loss_in`，无数据显 `--`、有真零显 0，不再自创换算）；主页轮询跟随心跳档位（省电稳态 10 秒/有流量 5 秒、均衡 5/1 秒、快速 2/1 秒，首数未出时短窗快轮）；look 自动选站与 hello 沿用 313.33 口径（域名可空自动选站、被拦自动换名换端口须服务端 Linux+313.33+，look=quic 新建/导入 hello 默认开）。服务端 s.sh 现行 9.7.41（新装默认 313.43+look 自动，菜单 [2] 一键升 313.43），本次推送不含 s.sh（仓库现行版即 9.7.41）。

0.2.0.5：核心升官方 313.33（伪装站自动选站：look 域名可留空、核心自动挑站，被拦自动换名换端口，服务端须 Linux+313.33；边下边传互不拖累；改设置热生效；安全加固）；App 适配：自动选站链接导入/导出按官方格式（`look=quic` 无 `sni`=自动，节点列表标「自动选站/指定域名」）；首包与图片加载修复（合成器聚合、抑制期包隧道兜底、拒绝回退时延、日志批量、control socket 本地绑定加固、会话串扰修复）。s.sh 现行 9.7.38（一键更新到 313.33 并把伪装站设为 auto），本次未改脚本。

0.2.0.4：App 兼容修复（桌面/死参数不再写进安卓生成配置、保存时点名提醒，`dns`/`names.probe`/`apps.smart-dns` 安卓真生效保留）；坏参数保存时拦截；分享链接导出带回自定义隧道地址；hello 开关新建/导入节点 look=quic 时默认开。核心未动，s.sh 本次未改（现行 9.7.35）。

0.2.0.3：核心升官方 313.05（App 适配内核）；主页上下行 10 秒窗真数（没出显最近、开始才 0，下行守卫防填洞假高），每 path 上/下线路丢包（未用轨不显陈旧值）；QUIC 拒绝单开关默认拒绝；分身/双开绑物理网修复；空闲轮询 5 秒。s.sh 本次未改（现行 9.7.35）。

0.2.0.2：省电与首包优化（空闲核心约 2.5–4.5% 单核，面板约 0.5%；FEC 停泊唤醒+每次新鲜扫描，图片/首包更跟手；双开隔离修复；日志启动打版本号标记）；310.34 核心（stream 提速+忙时丢数据修复，空口不变、310各版互通）；Xray v26.12.22 扁平配置；事件回调（普通日志攒批、空闲零唤醒）；silent 重连退避、涓流停滞看门狗、切网数据面验证；官方加密链中转（测试功能，未真机验证：节点填中转链密码走链，链密码整条链同一个，连接密钥是落地服务端密码，via 只走 UDP、MTU 自动 1343）；首页提示服务端须自行同步升级到 310.29 以上；节点长按拖动排序。服务端跑 s.sh 一键更新同步。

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
- 握手伪装四选一互斥：关闭 / Chrome QUIC / TLS / obfs 混淆，新建节点默认 Chrome QUIC、伪装域名可留空自动选站（填了则固定该域名）；切 TCP 自动跳 TLS，切回 UDP 向跳 Chrome QUIC 并提示；传输策略只有自动（UDP 优先、回退真 TCP）/UDP/TCP，fake-TCP 安卓需 root 已去掉，旧链接 faketcp/faketcp-auto 导入自动转 tcp/auto，QUIC/TLS 须服务端同步开启 look（域名可空自动选站，自动选站/被拦换名换端口须服务端 Linux+313.33+）
- 节点编辑：基本配置与高级网络选项行式卡片，常用参数默认展开，多路径 paths 节点内 +/- 调节（1–8，默认 4）；服务器地址与端口分开填，IPv6 地址不用括号（填错当场提示；域名解析出 IPv6 也能连）；隧道地址可自定义（默认 10.9.0.2，互通时各设备填不同，IPv6 随之对应）
- 高级 TOML 全屏编辑：单独入口打开显示当前配置，粘贴整份官方配置也可，保存后以 TOML 为准覆盖菜单选择，没改动不显示保存，保存前确认，可清空恢复菜单选择
- 链接导入导出：官方格式与自定义格式都认；复制链接直接复制官方格式，导出全部可选官方或自定义格式；同节点两种格式导入只留一个、覆盖更新，备注可重复；折行链接自动拼接
- 官方链接格式：`tsubasa://密码@服务器:端口?x-transport=auto&look=quic&hello=browser#备注`（无 `sni`=自动选站；指定域名带 `sni=域名`），一键脚本生成的就是官方格式，官方客户端也能导入；旧显式/obfs 链接仍可导入
- 规则：国内 IP + 私有网段直连、其余走隧道，国外黑名单强制隧道；手动分流规则优先于三档与智能 DNS（智能 DNS 默认关）；分应用全部 / 白名单 / 绕过
- 主页显示速度、官方入站丢包（`loss_pct`）、已修复（`recovered`/`delivered` 单行）、每 path 官方丢包（`loss`/`loss_in`，固定列对齐、无数据 `--` 不留陈旧值）、真实 TCP 延迟（绕 TUN 直连测），及隧道实际协商状态；轮询跟随心跳档位（省电 10/5 秒、均衡 5/1 秒、快速 2/1 秒）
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

## QUIC：官方 VN 与浏览器握手 hello

### QUIC 官方 VN（默认，无 App 开关）

本版没有 App 自创的「拒绝 QUIC」开关。QUIC 一律走官方 VN：生成配置默认写 `streams.http3 = false`，由核心 VN 拒绝隧道方向的 QUIC、逼应用回退 TCP 走 streams。

- 好处：下载与图片加载走 streams 更跟手，不叠 QUIC 套隧道再套 FEC 的双重开销与队头阻塞；行为与官方客户端一致。
- 代价：Meta 系应用可能反复重试 QUIC，后台唤醒费电发热；少数不回退 TCP 的应用可能卡住或打不开。
- 放行：高级 TOML 里显式粘贴 `streams.http3 = true` 是唯一放行方式（官方口径），QUIC 随即进隧道；删掉该行恢复官方 VN。存量节点里旧开关值不再生效，启动日志会打印当前 QUIC 模式（官方 VN 拒绝 / 放行）。

### 浏览器握手 hello（look=quic 默认开）

hello=browser 是 313 官方链接参数：服务端按浏览器原样接收 look 握手，省一遍探测握手。只配 QUIC/TLS 伪装生效，伪装关或 obfs 时存着不生效。

- 新建/导入节点：look=quic 时默认开（重装后重新导入也默认开，不用再手动拨）；look=TLS、关闭或 obfs 时默认关——TLS 伪装对旧服务端提交浏览器握手形状可能握手失败，默认关更稳。链接里显式带 `hello=browser` 的按链接开。
- 已保存节点：开关值原样保留，升级 App 不会改。卸载重装会清掉 App 数据，节点重新导入后按上面的默认规则走。
- 服务端须 313 且 hello 开（s.sh 默认开）；旧服务端不认 hello，照旧探测握手，不影响连接。

## 服务端一键脚本

服务端是官方 tsubasa 程序，TsuXray 只是安卓客户端。一台能开 TUN 的 VPS 就行，容器机大概率不行。安全组放行 UDP 端口范围 + TCP 首端口。

```bash
curl -fsSL https://raw.githubusercontent.com/bigcow666/tsuxray/main/s.sh | bash
```

脚本现行版 **9.7.42**（新装默认核心 313.71、look 自动选站，菜单 [2] 一键升 313.71；本次 App 推送不含 s.sh，仓库现行版即 9.7.42），菜单式管理：安装/更新（选装服务端/中转端/都装）、一键更新到最新版、查看状态与导入链接、功能设置、Streams、换密码、换端口、重启、日志、卸载、一键切换多端口/单端口（菜单 11）、切换内核 310.34/301.01（菜单 12，两档配置分开存）、中转设置（菜单 13，官方加密链，测试功能、未真机验证）。新装服务端默认不带链入口，要中转时菜单 13 开链入口（单独 UDP 端口段，安全组须放行）；链密码整条链同一个（中转机、落地机、App 同填），App 连接密钥填落地服务端密码；查看链接时单独提示链入口端口与链密码。310.34 服务端/中转程序拉官方包并校验 SHA256，301.01 档走本仓库镜像。生成的导入链接是官方格式，复制到 App 导入即可。

## App 使用

1. 从 [releases](https://github.com/bigcow666/tsuxray/releases) 装 APK（arm64，自签名侧载，系统报开发者未验证正常）
2. 服务端跑一键脚本，复制它打印的官方格式链接，在 App 节点页粘贴导入
3. 主页点启动，日志显示协商成功就是通了

注意事项：FEC、握手伪装两端必须对齐；Chrome QUIC 伪装须服务端同步开启 look（域名可空自动选站，指定域名时两端同名）；服务端 300 代与客户端才能走新 streams，老服务端自动退回包模式不断连。客户端互通须服务端 300.04+ 手动开启，开启后连入同一服务器的设备可互相访问，请勿分享节点。

## 构建

隧道核心源码在 `core/`（`core/tsubasa` + `core/yamabiko`，313.71 含安卓 TUN 接口与本地扩展，许可证见各自 LICENSE/NOTICE）。与官方 313.71 原版对照，嫁接面为 35 个改动的官方文件 + 124 个本地独有文件，766 个文件与官方逐字相同。仓库不放大二进制：`core/yamabiko/internal/countries/networks.gz` 以 base64 文本 `networks.gz.b64` 存放，构建脚本会自动解码还原。

隧道核心只用内置：`scripts/build-apk.sh` 在 `cores/mobile.aar` 缺失时自动用 gomobile 从 `core/` 源码编出集成核心，不从网上下载隧道核心。Xray 核心、hev-socks5-tunnel 与 geodata 构建时下载。

工具链（已验证组合）：Go 1.27.5（`core/yamabiko/go.mod` 要求）、gomobile/gobind（`golang.org/x/mobile`）、Android NDK r27c、JDK 17+（验证用 JDK 21）、Android SDK build-tools 34、platform android-34。

```bash
export ANDROID_HOME=/path/to/android-sdk
export ANDROID_NDK_HOME=/path/to/android-ndk-r27c
# gomobile 须在 PATH: go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init
bash scripts/build-apk.sh
```

脚本内部编核心的等价命令：

```bash
base64 -d core/yamabiko/internal/countries/networks.gz.b64 > core/yamabiko/internal/countries/networks.gz
(cd core/yamabiko && gomobile bind -target=android/arm64 -androidapi 26 -o ../../cores/mobile.aar ./mobile)
```

产物 `tsuxray.apk`（arm64-v8a，minSdk 26）。签名默认生成 debug keystore，可用 `KEYSTORE` / `KEYSTORE_PASS` 环境变量指定自己的。已有现成 `mobile.aar` 时可用 `MOBILE_AAR=/path/to/mobile.aar` 跳过编核心。

## 说明

- tsubasa / yamabiko 为 PolyForm Noncommercial 1.0.0，非商业使用
- 自签名侧载，安装时系统提示开发者未验证属正常
