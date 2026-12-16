# TsuXray

安卓客户端：**tsubasa 隧道核心 + Xray 规则核心**，双核心架构。

流量路径：手机流量 → TUN (hev-socks5-tunnel) → Xray 规则判断 → 直连 / 隧道出口。

## 支持的核心

只差这两个核心，App 本体不含核心二进制，构建时下载、运行时也可分别更新：

| 核心 | 作用 | 来源 |
|---|---|---|
| tsubasa / yamabiko 隧道核心 | UDP 抗丢包隧道（FEC、混淆 obfs、streams、TCP 兜底） | [bigcow666/yamabiko](https://github.com/bigcow666/yamabiko) releases 自动编译的安卓 arm64 版，上游 [AFK-in-RL/yamabiko](https://github.com/AFK-in-RL/yamabiko) + [AFK-in-RL/tsubasa](https://github.com/AFK-in-RL/tsubasa) |
| Xray 核心 | 规则分流、DNS 分流、普通协议出站 | [XTLS/Xray-core](https://github.com/XTLS/Xray-core) 官方安卓 arm64 版 |

两个核心在 App 设置「核心管理」里**分别指定、分别下载更新**：版本列表标记当前使用 / 已下载 / 未下载，点下载、点切换、长按删除，也支持自定义 URL 下载和本地文件导入。下载版起不来自动回退内置版。

## 节点协议

- tsubasa 隧道节点：每节点独立 FEC / 混淆 / 传输方式（auto / udp / tcp），默认 FEC 开、混淆开、auto
- VLESS / VMess / Trojan / Shadowsocks / SOCKS：粘贴分享链接、剪贴板、订阅链接批量导入
- 选中普通节点时不起隧道核心，Xray 直接出站

## 规则分流

- 国内直连（geosite:cn / geoip:cn / 私有网段直连，其余走代理）/ 全局代理 / 全局直连
- 分应用：全部 / 白名单只代理选中 / 绕过选中，应用列表勾选
- DNS 分流：直连 DNS 与代理 DNS 分开设置
- 改配置、切节点、换核心自动重启生效

## 界面

主页（连接状态、速度、丢包、延迟）/ 节点 / 日志 / 设置，浅色 / 深色 / 跟随系统。

## 构建

仓库不放大二进制核心和 geodata，构建脚本自动下载：

- 隧道核心：bigcow666/yamabiko 最新 release 的 `yamabiko-android-arm64`
- Xray 核心与 geoip.dat / geosite.dat：XTLS/Xray-core 最新 release 的安卓包
- hev-socks5-tunnel 库：heiher/hev-socks5-tunnel release

需要 JDK 17+、Android SDK build-tools 34、platform android-34：

```bash
export ANDROID_HOME=/path/to/android-sdk
bash scripts/build-apk.sh
```

产物 `tsuxray.apk`（arm64-v8a，minSdk 26）。签名默认生成 debug keystore，可用 `KEYSTORE` / `KEYSTORE_PASS` 环境变量指定自己的。

## 说明

- 服务端需 tsubasa-tun 网关模式，UDP 与 TCP 端口都开（TCP 为兜底）
- tsubasa / yamabiko 为 PolyForm Noncommercial 1.0.0，非商业使用
- 自签名侧载，安装时系统提示开发者未验证属正常
