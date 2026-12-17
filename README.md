# TsuXray

安卓 arm64 客户端：**yamabiko / tsubasa 隧道核心 + Xray 规则 + hev TUN**。

tsubasa 是两台自己机器之间的 UDP 抗丢包隧道：FEC 前向纠错补丢包、多路径、包长躲避，UDP 不通时切 TCP 伪装 TLS。它不是 VLESS/SS 那种代理协议，是传输层隧道，服务端跑 tsubasa-tun 网关模式，客户端连上去整机流量走隧道。

流量路径：手机流量 → TUN（hev-socks5-tunnel）→ Xray 规则判断 → 直连 / 隧道出口。官方没有安卓端，这是第三方客户端，代码 AI 辅助，真机实测可用。

当前版本 0.1.9.3，内置隧道核心为上游 v1.0.0-rc.2.5。

## 安卓客户端下载（本仓库）

# [⬇️ TsuXray v0.1.9.3 Release 下载](https://github.com/bigcow666/tsuxray/releases/tag/v0.1.9.3)

## 界面预览

<p align="center"><a href="docs/preview.webp"><img src="docs/preview.webp" width="720" alt="TsuXray 界面预览（主页 / 节点 / 设置）"></a></p>

- 官方隧道核心 tsubasa（服务端装这个）：https://github.com/AFK-in-RL/tsubasa
- 官方桌面客户端 yamabiko（Windows / Linux，不是安卓）：https://github.com/AFK-in-RL/yamabiko

## 功能

- TUN 全局 / 纯 SOCKS 两种模式
- 规则：国内直连（geosite:cn / geoip:cn / 私有网段直连，其余走代理）/ 全局代理 / 全局直连；分应用全部 / 白名单 / 绕过
- 节点导入导出：tsubasa / VLESS / VMess / Trojan / Shadowsocks / SOCKS，粘贴、剪贴板、订阅批量导入，长按节点复制分享链接，菜单导出全部
- tsubasa 链接格式：`tsubasa://服务器:端口?password=密码&fec=1&obfs=1&transport=auto&cc=0#备注`
- 每隧道节点独立 FEC / 混淆 obfs / 传输方式（auto / udp / tcp）/ Copa 拥塞控制开关（默认关）
- 多路径 paths=4：客户端 4 个源端口连服务端同一端口，主页显示各轨道状态、RTT、丢包
- 主页显示速度、下行丢包、已补回、上行丢包、残余丢包、延迟，及隧道实际 UDP / TCP 回退状态
- IPv6 三档（自动 / 禁止 / 允许）：自动档隧道节点把国外 IPv6 连接改写为 IPv4 经隧道拨号
- 双核心管理：隧道核心与 Xray 核心分别列版本、下载并自动切换、长按删除、自定义 URL、本地导入；下载版起不来回退内置版
- geodata 手动更新 + 15 天自动更新（自动失败一次停自动，改手动）
- 保活：前台服务、核心异常自动重启、开机自启（默认关）
- App 更新提示，跳浏览器下载 APK
- 切节点并行预启动新栈，只杀 TUN 子进程重建，断流短

## tsubasa 协议服务端安装教程

这是官方 tsubasa 的服务端程序，不是 TsuXray 的。TsuXray 只是安卓客户端，连的就是这个服务端。一台能开 TUN 的 VPS 就行，容器机大概率不行。安全组放行 UDP + TCP 20000（UDP 为主，TCP 为兜底）。

### 一键脚本（推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/bigcow666/tsuxray/main/s.sh | bash
```

菜单式管理：安装/更新、查看状态与导入链接、换密码、换端口、重启、日志、卸载。安装时随机生成强密码（更新沿用旧密码/端口），装完直接打印 `tsubasa://` 导入链接，复制到 App 导入即可。systemd / Alpine 自动识别，服务带自动重启保活（systemd `Restart=always`，Alpine supervise-daemon 托管），并自动把自己装成快捷命令 `ts`，以后敲 `ts` 打开菜单。小内存机器自动加 swap 兜底、开 BBR。

### 手动安装

先去官方下 release（当前 v1.0.0-rc.2.5）：https://github.com/AFK-in-RL/tsubasa/releases

解压把 `tsubasa-tun` 放到 `/usr/local/bin/`，密码改成自己的，App 里填同一个。然后按系统二选一：

#### systemd（Debian/Ubuntu 等）

```bash
cat > /etc/systemd/system/tsubasa.service <<'EOF'
[Unit]
Description=tsubasa
After=network.target
[Service]
Environment=TSUBASA_PASSWORD=改成你的密码
ExecStart=/usr/local/bin/tsubasa-tun -mode server -listen :20000 -tcp-listen :20000 -tun-addr 10.9.0.1/24 -gateway -fec -obfs -streams
Restart=always
[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload && systemctl enable --now tsubasa
```

#### Alpine（OpenRC）

```bash
apk add --no-cache iproute2 iptables
cat > /etc/init.d/tsubasa <<'EOF'
#!/sbin/openrc-run
command="/usr/local/bin/tsubasa-tun"
command_args="-mode server -listen :20000 -tcp-listen :20000 -tun-addr 10.9.0.1/24 -gateway -fec -obfs -streams"
command_background=true
pidfile="/run/tsubasa.pid"
output_log="/var/log/tsubasa.log"
error_log="/var/log/tsubasa.log"
export TSUBASA_PASSWORD="改成你的密码"
EOF
chmod +x /etc/init.d/tsubasa
rc-update add tsubasa default && rc-service tsubasa start
```

128MB 小内存也能跑，常驻约 25MB，启动时 Argon2 临时占约 64MB，加个 256MB swap 兜底更稳。内核 BBR 建议开上，TCP 回退时用得上。

## App 使用

1. 从 [releases](https://github.com/bigcow666/tsuxray/releases) 装 APK（arm64，自签名侧载，系统报开发者未验证正常）
2. 节点页添加 tsubasa 节点：服务器 `IP:20000`（域名也行，灰云 DNS），密码和服务端一致，FEC、混淆保持开，传输 auto
3. 主页点启动，日志里出现 `UDP established` 就是通了
4. 链接导入导出也支持：`tsubasa://服务器:端口?password=密码&fec=1&obfs=1&transport=auto#备注`

注意事项：FEC、obfs 两端必须对齐，关一边直接连不上；Copa 默认关，要开服务端也得加 `-cc`；paths 是客户端参数，服务端不用改，服务端只有一个端口。

## 构建

仓库不放大二进制核心和 geodata，构建脚本自动下载：

- 隧道核心：[bigcow666/yamabiko](https://github.com/bigcow666/yamabiko) 最新 release 的 `yamabiko-android-arm64`（上游 [AFK-in-RL/yamabiko](https://github.com/AFK-in-RL/yamabiko) + [AFK-in-RL/tsubasa](https://github.com/AFK-in-RL/tsubasa)）
- Xray 核心与 geoip.dat / geosite.dat：[XTLS/Xray-core](https://github.com/XTLS/Xray-core) 官方安卓 arm64 版
- hev-socks5-tunnel 库：heiher/hev-socks5-tunnel release

需要 JDK 17+、Android SDK build-tools 34、platform android-34：

```bash
export ANDROID_HOME=/path/to/android-sdk
bash scripts/build-apk.sh
```

产物 `tsuxray.apk`（arm64-v8a，minSdk 26）。签名默认生成 debug keystore，可用 `KEYSTORE` / `KEYSTORE_PASS` 环境变量指定自己的。

## 说明

- tsubasa / yamabiko 为 PolyForm Noncommercial 1.0.0，非商业使用
- 自签名侧载，安装时系统提示开发者未验证属正常
