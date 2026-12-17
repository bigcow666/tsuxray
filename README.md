# TsuXray

安卓 arm64 客户端：**yamabiko / tsubasa 隧道核心 + Xray 规则 + hev TUN**。

流量路径：手机流量 → TUN（hev-socks5-tunnel）→ Xray 规则判断 → 直连 / 隧道出口。官方 yamabiko 没有安卓端，这是第三方客户端，代码 AI 辅助，真机实测可用。

当前版本 0.1.8，内置隧道核心为上游 v1.0.0-rc.2.5。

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

## 服务端

服务端跑 tsubasa-tun 网关模式，UDP 与 TCP 同端口都开（TCP 为兜底），例如 20000。FEC、obfs 两端必须对齐；Copa 要开服务端也要加 `-cc`。paths 是客户端参数，服务端不用改。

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
