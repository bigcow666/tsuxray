#!/usr/bin/env bash
# tsubasa 协议服务端 管理菜单
# https://github.com/bigcow666/tsuxray
set -u

BIN=/usr/local/bin/tsubasa-tun
CONF_DIR=/etc/tsubasa
CONF=$CONF_DIR/config
CONF_301=$CONF_DIR/config-301.01
CONF_310=$CONF_DIR/config-310.29
LOG=/var/log/tsubasa.log
SWAPFILE=/swapfile-tsubasa
PORT=20000
PASSWORD=""
MIGRATED=""
STREAMS=1
PORTS=8
LAST_PORTS=8
MAXRATE=""
LOOK=""
LOOKSITE=""
HOP=10m
TAILREPAIR=1
FEC=1
OBFS=1
CC=0
IDLE=""
FAKETCP=0
CLIENT2CLIENT=0
PROFILE=310.29
SCRIPT_VERSION=9.7.14
SCRIPT_URL=https://raw.githubusercontent.com/bigcow666/tsuxray/main/s.sh
# 自更新走 GitHub API (缓存60秒), 不走 raw CDN (缓存300秒, 加时间戳也常拉旧版)
SCRIPT_API_URL="https://api.github.com/repos/bigcow666/tsuxray/contents/s.sh?ref=main"

# ---------- 基础 ----------

die() { echo "错误: $*" >&2; }

# 开关显示: 1=开 其余=关 (菜单/状态不用 1/0)
onoff() { [ "$1" = "1" ] && echo "开" || echo "关"; }
# obfs 有效值: look 开时 obfs 不共用, 有效恒关
obfs_eff() { [ -n "$LOOK" ] && echo "关(look伪装占用,不共用)" || onoff "$OBFS"; }
# hop 显示: off/空=关, 其余为间隔 (默认开 10m, 显式关记 off, 空是旧配置按默认开)
hop_disp() { case "$HOP" in ''|off) echo "关";; *) echo "$HOP";; esac; }

need_root() {
    [ "$(id -u)" = "0" ] || { die "请用 root 运行"; exit 1; }
}

# curl 管道运行时 stdin 是脚本，键盘从 /dev/tty 读
ask() { # ask 提示 默认值 -> REPLY
    local prompt="$1" def="${2:-}"
    if [ -n "$def" ]; then prompt="$prompt [$def]"; fi
    printf '%s: ' "$prompt" > /dev/tty
    IFS= read -r REPLY < /dev/tty || REPLY=""
    [ -n "$REPLY" ] || REPLY="$def"
}

pause() {
    printf '按回车继续...' > /dev/tty
    IFS= read -r _ < /dev/tty || true
}

is_systemd() { [ -d /run/systemd/system ]; }
is_alpine() { [ -f /etc/alpine-release ]; }

load_conf() {
    PORT=20000; PASSWORD=""; MIGRATED=""; STREAMS=1; PORTS=8; LAST_PORTS=8; MAXRATE=""; LOOK=""; LOOKSITE=""; HOP=10m; TAILREPAIR=1; FEC=1; OBFS=1; CC=0; IDLE=""; FAKETCP=0; CLIENT2CLIENT=0; PROFILE=310.29
    if [ -f "$CONF" ]; then
        # shellcheck disable=SC1090
        . "$CONF"
        # hop 默认开: 旧配置空值按默认 10m; 显式关存 off, 不会被重新打开
        [ -z "$HOP" ] && HOP=10m
        # fake-TCP 安卓客户端要 root 用不了, 选项已去掉: 旧配置
        # 开着也强制关, 下次写服务改真 TCP 监听 (-tcp-listen)。
        FAKETCP=0
        # 两档保留: 旧配置按其 PROFILE; 无/无效按旧版 301.01 (现役服务端)
        case "$PROFILE" in 301.01|310.29) ;; *) PROFILE=301.01;; esac
        # 记住上次多端口数量: 当前多端口就以当前为准; 旧配置没有/无效默认8
        case "$LAST_PORTS" in ''|*[!0-9]*) LAST_PORTS=8;; esac
        if [ "$LAST_PORTS" -lt 2 ] || [ "$LAST_PORTS" -gt 64 ]; then LAST_PORTS=8; fi
        case "$PORTS" in ''|*[!0-9]*) PORTS=1;; esac
        if [ "$PORTS" -gt 1 ]; then LAST_PORTS="$PORTS"; fi
    fi
}

save_conf() {
    case "$PORTS" in ''|*[!0-9]*) ;; *) [ "$PORTS" -gt 1 ] && LAST_PORTS="$PORTS";; esac
    case "${LAST_PORTS:-}" in ''|*[!0-9]*) LAST_PORTS=8;; esac
    mkdir -p "$CONF_DIR"
    printf 'PORT=%s\nPASSWORD=%q\nSTREAMS=%s\nPORTS=%s\nMAXRATE=%q\nLOOK=%q\nLOOKSITE=%q\nHOP=%q\nTAILREPAIR=%s\nFEC=%s\nOBFS=%s\nCC=%s\nIDLE=%q\nFAKETCP=%s\nCLIENT2CLIENT=%s\nPROFILE=%s\nLAST_PORTS=%s\n' "$PORT" "$PASSWORD" "$STREAMS" "$PORTS" "$MAXRATE" "$LOOK" "$LOOKSITE" "$HOP" "$TAILREPAIR" "$FEC" "$OBFS" "$CC" "$IDLE" "$FAKETCP" "$CLIENT2CLIENT" "$PROFILE" "$LAST_PORTS" > "$CONF"
    [ -n "$MIGRATED" ] && printf 'MIGRATED=%s\n' "$MIGRATED" >> "$CONF"
    chmod 600 "$CONF"
    # 两档分开存: 当前档快照单独一份, 切换互不覆盖
    case "$PROFILE" in
        301.01) cp "$CONF" "$CONF_301"; chmod 600 "$CONF_301";;
        310.29) cp "$CONF" "$CONF_310"; chmod 600 "$CONF_310";;
    esac
}

# 切换内核档: 先存当前档, 再载目标档快照 (没有则以当前设置为初始), 下对应二进制重启
switch_profile() { # switch_profile 301.01|310.29
    local target="$1" snap
    load_conf
    [ "$PROFILE" = "$target" ] && { echo "已是 $target"; return 0; }
    save_conf
    case "$target" in 301.01) snap="$CONF_301";; 310.29) snap="$CONF_310";; *) die "未知内核 $target"; return 1;; esac
    if [ -f "$snap" ]; then cp "$snap" "$CONF"; chmod 600 "$CONF"; else PROFILE="$target"; save_conf; fi
    load_conf
    echo "切换内核到 $PROFILE (另一档配置已单独保留, 切回不丢)"
    echo "注意: 310 与 301 空口不互通, App 须同代版本"
    install_deps || { die "依赖安装失败"; return 1; }
    download_bin || return 1
    write_service || return 1
    svc restart; sleep 2
    svc_running && echo "已切到 $PROFILE, 服务运行中" || echo "服务未起来, 看日志菜单 [9]"
    show_link
}

do_switch_profile() {
    installed || { echo "未安装, 先选 [1]"; return; }
    load_conf
    echo "----- 切换内核 -----"
    echo " 1. 310.29 (新空口, 须 App 310 版) $([ "$PROFILE" = 310.29 ] && echo '[当前]')"
    echo " 2. 301.01 (旧空口, 须 App .16 及以前) $([ "$PROFILE" = 301.01 ] && echo '[当前]')"
    echo " 0. 返回"
    ask "选择" "0"
    case "$REPLY" in
        1) switch_profile 310.29;;
        2) switch_profile 301.01;;
        0) return;;
        *) echo "无效选择";;
    esac
}

installed() { [ -x "$BIN" ] && [ -f "$CONF" ]; }

# 旧版手动安装：无新配置，但旧服务文件里有密码/端口。解析到密码才算可迁移。
# extract_legacy [文件...] -> LEGACY_PASSWORD / LEGACY_PORT，成功返回 0
extract_legacy() {
    LEGACY_PASSWORD=""; LEGACY_PORT=""
    local files=("$@") f pw port
    [ "${#files[@]}" -gt 0 ] || files=(/etc/init.d/tsubasa /etc/systemd/system/tsubasa.service)
    for f in "${files[@]}"; do
        [ -f "$f" ] || continue
        pw=$(sed -n 's/.*TSUBASA_PASSWORD="\([^"]*\)".*/\1/p' "$f" | head -n1)
        [ -n "$pw" ] || pw=$(sed -n "s/.*TSUBASA_PASSWORD='\([^']*\)'.*/\1/p" "$f" | head -n1)
        [ -n "$pw" ] || pw=$(sed -n 's/.*TSUBASA_PASSWORD=\([^[:space:]"]*\).*/\1/p' "$f" | head -n1)
        [ -n "$pw" ] || continue
        port=$(grep -oE '(^|[[:space:]])-listen[= ][^[:space:]"]+' "$f" | head -n1 | grep -oE '[0-9]+$')
        LEGACY_PASSWORD="$pw"
        LEGACY_PORT="${port:-20000}"
        return 0
    done
    return 1
}

legacy_installed() { [ ! -f "$CONF" ] && extract_legacy; }

public_ip() {
    local ip=""
    for u in https://api.ipify.org https://ifconfig.me/ip https://ip.sb; do
        ip=$(curl -4 -fsS --max-time 4 "$u" 2>/dev/null | tr -d '[:space:]')
        case "$ip" in *.*.*.*) echo "$ip"; return;; esac
    done
    ip=$(ip -4 -o addr show scope global 2>/dev/null | awk '{print $4}' | cut -d/ -f1 | head -n1)
    echo "${ip:-你的服务器IP}"
}

urlencode() {
    local s="$1" out="" c i
    for i in $(seq 1 ${#s}); do
        c=$(printf '%s' "$s" | cut -c"$i")
        case "$c" in
            [a-zA-Z0-9._~-]) out="$out$c";;
            *) out="$out$(printf '%%%02X' "'$c")";;
        esac
    done
    printf '%s' "$out"
}

show_link() {
    load_conf
    local ip; ip=$(public_ip)
    # 官方格式 (yamabiko subscribe.go): tsubasa://密码@host:port?transport/obfs/look/sni/via
    # 密码进 userinfo; 缺 transport=udp, 缺 obfs=关, look 与 obfs 不共用。
    # 官方链接没有的 (x-transport/fec/cc/streams/hop/max-rate) 作顶层扩展参附后,
    # 官方客户端忽略未知参, TsuXray 导入识别生效。
    # look 开时出自动链接 (UDP 优先 QUIC 伪装, 回退真 TCP):
    # fake-TCP 安卓要 root 已去掉, 服务端恒 -tcp-listen。
    local q="" link
    add_q() { [ -n "$q" ] && q="$q&"; q="$q$1"; }
    if [ -n "$LOOK" ] && [ -n "$LOOKSITE" ]; then
        echo "导入链接（官方格式，复制到 TsuXray 节点页粘贴导入）:"
        add_q "x-transport=auto"
        add_q "look=quic"
        add_q "sni=$(urlencode "${LOOKSITE%:*}")"
    else
        echo "导入链接（官方格式，复制到 TsuXray 节点页粘贴导入）:"
        add_q "x-transport=auto"
        if [ "$OBFS" = "1" ]; then
            add_q "obfs=tls"
        fi
    fi
    add_q "fec=$FEC"
    add_q "cc=$CC"
    add_q "streams=$STREAMS"
    [ -n "$HOP" ] && [ "$HOP" != "off" ] && add_q "hop=$(urlencode "$HOP")"
    [ -n "$MAXRATE" ] && add_q "max-rate=$(urlencode "$MAXRATE")"
    link="tsubasa://$(urlencode "$PASSWORD")@$ip:$PORT?$q"
    echo "$link#tsubasa"
    if [ "$PORTS" -gt 1 ] 2>/dev/null; then
        echo "安全组放行 UDP $PORT-$((PORT+PORTS-1)) + TCP $PORT (多端口 $PORTS 个, 客户端自动试流)"
    else
        echo "安全组放行 UDP + TCP $PORT"
    fi
}

gen_password() {
    if command -v openssl >/dev/null 2>&1; then
        openssl rand -base64 24 | tr -d '/+=' | cut -c1-32
    else
        head -c 48 /dev/urandom | od -An -tx1 | tr -d ' \n' | cut -c1-32
    fi
}

mem_mb() { awk '/MemTotal/{print int($2/1024)}' /proc/meminfo; }

# ---------- 安装 ----------

install_deps() {
    if is_alpine; then
        command -v ip >/dev/null 2>&1 && command -v iptables >/dev/null 2>&1 && command -v curl >/dev/null 2>&1 && command -v tar >/dev/null 2>&1 && return
        apk add --no-cache curl tar iproute2 iptables
    elif command -v apt-get >/dev/null 2>&1; then
        command -v ip >/dev/null 2>&1 && command -v iptables >/dev/null 2>&1 && command -v curl >/dev/null 2>&1 && return
        apt-get update -qq && apt-get install -y -qq curl tar iproute2 iptables ca-certificates
    fi
}

download_bin() {
    local arch tag url tmp
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64;;
        aarch64|arm64) arch=arm64;;
        *) die "不支持的架构 $(uname -m)"; return 1;;
    esac
    # 固定版本, 拉本仓库镜像, 不追上游最新 (保稳定); 310.29/301.01 两档可选
    local ver sha
    load_conf
    case "$PROFILE" in
        301.01) tag=tsubasa-v301.01; ver=301.01
            case "$arch" in
                amd64) sha=56313080c510659da7604eac8027a27171dadcd7a2dc9b107da2b96a8f2aa6d5;;
                arm64) sha=67b82bb9e0af72118098cd2b3365ed3d33e6afbca19d6fdd33287406d8142c80;;
            esac;;
        *) tag=tsubasa-v310.29; ver=310.29
            case "$arch" in
                amd64) sha=7bd024596e800c9a1292476147be5fe662db4aca8b234c4cdd506d35b8e0ab2a;;
                arm64) sha=f73a0b170941939e943415fb83654db49617ceead8d682b732bd1b6e63a89bc2;;
            esac;;
    esac
    echo "下载 tsubasa $ver (linux-$arch, 本仓库固定版)..."
    url="https://github.com/bigcow666/tsuxray/releases/download/$tag/tsubasa-$ver-linux-$arch.tar.gz"
    tmp=$(mktemp -d)
    if ! curl -fSL --max-time 120 -o "$tmp/t.tar.gz" "$url" || [ ! -s "$tmp/t.tar.gz" ]; then
        die "下载失败: $url"; rm -rf "$tmp"; return 1
    fi
    echo "$sha  $tmp/t.tar.gz" | sha256sum -c - >/dev/null 2>&1 || { die "SHA256 校验失败"; rm -rf "$tmp"; return 1; }
    tar -xzf "$tmp/t.tar.gz" -C "$tmp" || { die "解压失败"; rm -rf "$tmp"; return 1; }
    local found
    found=$(find "$tmp" -name tsubasa-tun -type f | head -n1)
    [ -n "$found" ] && [ -s "$found" ] || { die "包里没有 tsubasa-tun"; rm -rf "$tmp"; return 1; }
    install -m 755 "$found" "$BIN"
    rm -rf "$tmp"
    echo "二进制已装到 $BIN"
}

setup_swap() {
    local total
    total=$(awk '/SwapTotal/{print $2}' /proc/meminfo)
    [ "${total:-0}" -gt 0 ] && return
    [ -f "$SWAPFILE" ] && return
    echo "无 swap，建 256MB swapfile 兜底..."
    if dd if=/dev/zero of="$SWAPFILE" bs=1M count=256 status=none 2>/dev/null \
        && chmod 600 "$SWAPFILE" && mkswap "$SWAPFILE" >/dev/null 2>&1 \
        && swapon "$SWAPFILE" 2>/dev/null; then
        grep -q "$SWAPFILE" /etc/fstab 2>/dev/null || echo "$SWAPFILE none swap sw 0 0" >> /etc/fstab
        echo "swap 已启用"
    else
        echo "swap 创建失败，继续（不影响安装）"
        rm -f "$SWAPFILE"
    fi
}

enable_bbr() {
    local cur
    cur=$(sysctl -n net.ipv4.tcp_congestion_control 2>/dev/null)
    [ "$cur" = "bbr" ] && { echo "BBR 已开启"; return; }
    grep -q 'tcp_congestion_control' /etc/sysctl.conf 2>/dev/null \
        || printf 'net.core.default_qdisc=fq\nnet.ipv4.tcp_congestion_control=bbr\n' >> /etc/sysctl.conf
    sysctl -w net.core.default_qdisc=fq >/dev/null 2>&1
    if sysctl -w net.ipv4.tcp_congestion_control=bbr >/dev/null 2>&1; then
        echo "BBR 已开启"
    else
        echo "BBR 开启失败（内核可能不支持），不影响 UDP 隧道"
    fi
}

write_service() {
    load_conf
    local listen=":$PORT"
    [ "$PORTS" -gt 1 ] 2>/dev/null && listen=":$PORT-$((PORT+PORTS-1))"
    local tunaddr="10.9.0.1/24,fd09::1/64"
    local args="-mode server -listen $listen -tun-addr $tunaddr -gateway"
    args="$args -tcp-listen :$PORT -multi"
    [ "$FEC" = "1" ] && args="$args -fec"
    if [ -n "$LOOK" ]; then
        args="$args -look $LOOK"
        [ -n "$LOOKSITE" ] && args="$args -look-site $LOOKSITE"
    elif [ "$OBFS" = "1" ]; then
        args="$args -obfs"
    fi
    [ "$CC" = "1" ] && args="$args -cc"
    [ "$STREAMS" = "1" ] && args="$args -streams"
    [ "$TAILREPAIR" = "0" ] && args="$args -tail-repair=false"
    [ -n "$MAXRATE" ] && args="$args -max-rate $MAXRATE"
    [ "$CLIENT2CLIENT" = "1" ] && args="$args -client-to-client"
    [ -n "$IDLE" ] && args="$args -idle $IDLE"
    # 旧版密码可能含特殊字符，进双引号前转义
    local pw_esc=${PASSWORD//\\/\\\\}; pw_esc=${pw_esc//\"/\\\"}; pw_esc=${pw_esc//\$/\\$}; pw_esc=${pw_esc//\`/\\\`}
    local memlimit=""
    [ "$(mem_mb)" -lt 256 ] && memlimit=1
    if is_systemd; then
        {
            echo "[Unit]"
            echo "Description=tsubasa"
            echo "After=network.target"
            echo "[Service]"
            echo "Environment=\"TSUBASA_PASSWORD=$pw_esc\""
            [ -n "$memlimit" ] && echo "Environment=GOMEMLIMIT=90MiB" && echo "Environment=GOGC=50"
            echo "ExecStart=$BIN $args"
            echo "Restart=always"
            echo "[Install]"
            echo "WantedBy=multi-user.target"
        } > /etc/systemd/system/tsubasa.service
        chmod 600 /etc/systemd/system/tsubasa.service
        systemctl daemon-reload
        systemctl enable tsubasa >/dev/null 2>&1
    elif is_alpine; then
        # 旧版 command_background 迁移：先停旧服务再换 supervise 托管
        [ -f /etc/init.d/tsubasa ] && rc-service tsubasa stop >/dev/null 2>&1
        {
            echo '#!/sbin/openrc-run'
            echo 'supervisor="supervise-daemon"'
            echo "command=\"$BIN\""
            echo "command_args=\"$args\""
            echo 'respawn_delay=5'
            echo 'respawn_max=0'
            echo 'pidfile="/run/tsubasa.pid"'
            echo "output_log=\"$LOG\""
            echo "error_log=\"$LOG\""
            echo "export TSUBASA_PASSWORD=\"$pw_esc\""
            [ -n "$memlimit" ] && echo 'export GOMEMLIMIT=90MiB GOGC=50'
        } > /etc/init.d/tsubasa
        chmod 700 /etc/init.d/tsubasa
        rc-update add tsubasa default >/dev/null 2>&1
    else
        die "只支持 systemd 或 Alpine OpenRC"
        return 1
    fi
}

svc() { # svc start|stop|restart|status
    if is_systemd; then
        systemctl "$1" tsubasa
    elif is_alpine; then
        rc-service tsubasa "$1"
    fi
}

tun_pid() { # 主进程 pid（busybox pgrep -x 查不到，改全命令行锚定匹配，排除 supervise-daemon 行）
    local pid
    pid=$(pgrep -f '^/usr/local/bin/tsubasa-tun -mode' 2>/dev/null | head -n1)
    [ -z "$pid" ] && pid=$(pidof tsubasa-tun 2>/dev/null | awk '{print $1}')
    echo "$pid"
}

svc_running() { # 优先问服务管理器，兜底查进程
    if is_systemd; then
        systemctl is-active --quiet tsubasa 2>/dev/null && return 0
    elif is_alpine; then
        rc-service tsubasa status >/dev/null 2>&1 && return 0
    fi
    [ -n "$(tun_pid)" ]
}

bin_version() { "$BIN" -version 2>/dev/null | head -n1; }

# 旧版迁移提示: 默认新功能全开 (多端口8等)
do_migrate_prompt() {
    local ver; ver=$(bin_version)
    case "$ver" in *310.29*) return 0;; esac
    echo "检测到旧版服务端: ${ver:-未知版本/旧手动安装}"
    echo "最新版 310.29: streams 条带修复、多端口(默认8)、max-rate、look QUIC伪装、端口跳跃时间(默认10m)、tail-repair、隧道内 IPv6、客户端互通"
    echo "注意: 310 空口换代, 旧 App 连不上, 两端必须一起升; 菜单 [12] 可切回 301.01。"
    echo "多端口默认8: 安全组须放行 UDP $PORT-$((PORT+7)) + TCP $PORT, 不放行则只有首端口可用。"
    ask "是否更新至最新版 310.29 并启用新功能? (Y/n)" "Y"
    case "$REPLY" in n|N) echo "已取消更新, 保持旧版"; return 1;; esac
    PORTS=8
    echo "更新至 310.29, 新功能默认启用 (菜单 [4] 可改)"
    return 0
}

choose_profile() {
    echo "请选择内核版本 (两档配置分开存, 菜单 [12] 可切换):"
    echo " 1. 310.29 (新空口, 须 App 310 版; look QUIC伪装+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 2. 301.01 (旧空口, 须 App .16 及以前)"
    echo " 0. 返回"
    ask "选择" "1"
    case "$REPLY" in
        0) return 1;;
        2) PROFILE=301.01
           if [ "${1:-}" = "fresh" ]; then
               LOOK=quic; LOOKSITE=${LOOKSITE:-www.bing.com:443}; OBFS=0; PORTS=8; HOP=10m; STREAMS=1; FEC=1; CC=0; TAILREPAIR=1
           fi
           echo "已选 配置 301.01";;
        *) PROFILE=310.29
           if [ "${1:-}" = "fresh" ]; then
               LOOK=quic; LOOKSITE=${LOOKSITE:-www.bing.com:443}; OBFS=0; PORTS=8; HOP=10m; STREAMS=1; FEC=1; CC=0; TAILREPAIR=1
           fi
           echo "已选 配置 310.29";;
    esac
}

choose_port_mode() {
    echo "请选择端口模式 (端口可改, 例如多端口可改 30000-30007, 单端口可改 30000):"
    echo " 1. 多端口 (默认8个可改, UDP $PORT-$((PORT+7)) + TCP $PORT, 端口跳跃10m, 装完功能设置可改任意范围)"
    echo " 2. 单端口 (只用 UDP+TCP $PORT, 端口跳跃10m保留, 装完可改任意端口)"
    while true; do
        ask "选择" "1"
        case "$REPLY" in
            1) while true; do
                   ask "多端口数量 (1-64, 例如 16 就是 UDP $PORT-$((PORT+15)))" "8"
                   case "$REPLY" in ''|*[!0-9]*) echo "数量无效, 填 1-64"; continue;; esac
                   if [ "$REPLY" -lt 1 ] || [ "$REPLY" -gt 64 ] || [ $((PORT+REPLY-1)) -gt 65535 ]; then
                       echo "数量无效: 1-64, 且 $PORT+数量-1 不能超过 65535"; continue
                   fi
                   PORTS="$REPLY"; LAST_PORTS="$PORTS"; break
               done
               HOP=10m; echo "已选 多端口$PORTS 个 (UDP $PORT-$((PORT+PORTS-1)) + TCP $PORT)"; return 0;;
            2) PORTS=1; HOP=10m; echo "已选 单端口, 端口跳跃10m保留"; return 0;;
            *) echo "请输入 1 或 2";;
        esac
    done
}

do_update_latest() {
    if ! installed; then
        if extract_legacy; then
            PORT="$LEGACY_PORT"; PASSWORD="$LEGACY_PASSWORD"; MIGRATED=1
        else
            echo "未安装，先选 [1] 安装"; return
        fi
    else
        load_conf
    fi
    if ! installed || [ "$PROFILE" != "310.29" ]; then
        echo "注意: 310.29 空口换代, 旧 App (.16 及以前) 连不上, 必须先升级到新 App (310 版) 再更新服务端。"
        ask "确认已准备新 App 并更新到 310.29? (y/N)" "N"
        case "$REPLY" in y|Y) ;; *) echo "已取消更新, 保持当前版本"; return;; esac
    fi
    save_conf
    PROFILE=310.29
    if [ -f "$CONF_310" ]; then cp "$CONF_310" "$CONF"; load_conf; else save_conf; fi
    echo "一键更新到最新版 310.29，沿用该档端口 $PORT 和密码 (301.01 配置单独保留, 菜单 [12] 可切回)"
    install_deps || { die "依赖安装失败"; return; }
    download_bin || return
    write_service || return
    svc restart
    sleep 2
    svc_running && echo "已更新到 310.29，服务运行中" || echo "服务未起来，看日志菜单 [9]"
    show_link
}

do_install() {
    load_conf
    local old_port="$PORT"
    if installed; then
        choose_profile || return
        save_conf
        echo "已安装，将更新二进制，沿用旧端口 $old_port 和旧密码"
    elif extract_legacy; then
        PORT="$LEGACY_PORT"; PASSWORD="$LEGACY_PASSWORD"; MIGRATED=1
        choose_profile || return
        save_conf
        echo "检测到旧版安装，沿用旧端口 $PORT 和旧密码，配置已迁移到 $CONF"
    else
        # 新装默认 look quic + 必应 (国内可连/支持 HTTP3), obfs 关 (互斥);
        # 老安装/旧版迁移走上面分支继承原配置, 不强制改。
        choose_profile fresh || return
        ask "端口" "20000"; PORT="$REPLY"
        case "$PORT" in ''|*[!0-9]*) die "端口无效"; return;; esac
        choose_port_mode
        PASSWORD=$(gen_password)
        save_conf
        echo "已生成随机密码并保存到 $CONF"
        echo "配置已启用 ($PROFILE), 菜单 [4] 可改"
    fi
    install_deps || { die "依赖安装失败"; return; }
    download_bin || return
    [ "$(mem_mb)" -lt 256 ] && setup_swap
    enable_bbr
    write_service || return
    svc restart
    sleep 2
    echo
    if svc_running; then
        echo "安装完成，服务运行中"
    else
        echo "服务未起来，看日志菜单 [9]"
    fi
    show_link
}

# ---------- 其他菜单 ----------

do_status() {
    if ! installed && legacy_installed; then
        echo "已安装（旧版，端口 $LEGACY_PORT），选 [1] 迁移配置，密码端口不变"
        return
    fi
    if ! installed; then echo "未安装"; return; fi
    load_conf
    echo "版本配置: $PROFILE  端口: $PORT"
    [ "$STREAMS" = "1" ] && echo "Streams: 开 (TCP 走 streams 条带修复, 须 App 核心同代)" || echo "Streams: 关 (datagrams 包模式, TCP 进 FEC)"
    echo "多端口: $PORTS 个 (UDP $PORT-$((PORT+PORTS-1)))  max-rate: ${MAXRATE:-不限}  look伪装: $([ -n "$LOOK" ] && echo "开 $LOOK $LOOKSITE" || echo "关")  端口跳跃时间(链接): $(hop_disp)"
    echo "客户端互通: $(onoff "$CLIENT2CLIENT")  tail-repair: $(onoff "$TAILREPAIR")  fec: $(onoff "$FEC")  obfs: $(obfs_eff)  cc: $(onoff "$CC")  idle: ${IDLE:-官方2m}"
    [ "$CLIENT2CLIENT" = "1" ] && echo "风险提示: 客户端互通已开启, 连入同一服务器的设备可互相访问, 请勿分享节点, 以免被他人利用; 不用时请关闭"
    if is_systemd; then
        systemctl --no-pager -l status tsubasa 2>/dev/null | head -n 5
    elif is_alpine; then
        rc-service tsubasa status
    fi
    local pid
    pid=$(tun_pid)
    if [ -n "$pid" ]; then
        echo "进程: pid=$pid 内存 $(awk '/VmRSS/{print int($2/1024)"MB"}' /proc/"$pid"/status 2>/dev/null)"
    else
        echo "进程: 未运行"
    fi
    show_link
}

do_change_password() {
    installed || { echo "未安装，先选 [1]"; return; }
    load_conf
    ask "新密码（回车随机生成）" ""
    if [ -n "$REPLY" ]; then PASSWORD="$REPLY"; else PASSWORD=$(gen_password); fi
    save_conf
    write_service && svc restart
    sleep 1
    echo "密码已更换，App 里同步改"
    show_link
}

do_change_port() {
    installed || { echo "未安装，先选 [1]"; return; }
    load_conf
    ask "新端口" "$PORT"
    case "$REPLY" in ''|*[!0-9]*) die "端口无效"; return;; esac
    PORT="$REPLY"
    save_conf
    write_service && svc restart
    sleep 1
    echo "端口已更换，多端口范围随之变为 $PORT-$((PORT+PORTS-1))，安全组放行 UDP 范围 + TCP $PORT"
    show_link
}

do_toggle_streams() {
    installed || { echo "未安装，先选 [1]"; return; }
    load_conf
    if [ "$STREAMS" = "1" ]; then STREAMS=0; else STREAMS=1; fi
    save_conf
    write_service && svc restart
    sleep 1
    if [ "$STREAMS" = "1" ]; then
        echo "Streams 已开: TCP 走 streams 条带修复，App 节点开关须同步开、核心须同为 300 代 (异代核心连不上)"
    else
        echo "Streams 已关: datagrams 包模式 TCP 进 FEC 一起补偿，App 节点开关须同步关"
    fi
    show_link
}

apply_settings() { save_conf; write_service && svc restart; sleep 1; svc_running && echo "已生效, 运行中" || echo "未运行, 看日志 [9]"; show_link; }

do_toggle_port_mode() {
    installed || { echo "未安装，先选 [1] 安装/更新"; return; }
    load_conf
    local _old_profile="$PROFILE"
    if [ "$PORTS" = "1" ]; then
        while true; do
            ask "多端口数量 (2-64, 回车用上次 $LAST_PORTS 个, 例如 16 就是 UDP $PORT-$((PORT+15)))" "$LAST_PORTS"
            case "$REPLY" in ''|*[!0-9]*) echo "数量无效, 填 2-64"; continue;; esac
            if [ "$REPLY" -lt 2 ] || [ "$REPLY" -gt 64 ] || [ $((PORT+REPLY-1)) -gt 65535 ]; then
                echo "数量无效: 2-64, 且 $PORT+数量-1 不能超过 65535"; continue
            fi
            PORTS="$REPLY"; LAST_PORTS="$PORTS"; break
        done
        echo "已切多端口$PORTS 个: 内核 $PROFILE, UDP $PORT-$((PORT+PORTS-1)) + TCP $PORT, 端口跳跃保持 $(hop_disp)"
        echo "安全组放行 UDP $PORT-$((PORT+PORTS-1)) + TCP $PORT"
    else
        LAST_PORTS="$PORTS"
        PORTS=1
        echo "已切单端口: 内核 $PROFILE, 只用端口 $PORT (UDP+TCP), 端口跳跃保持 $(hop_disp), 上次多端口 $LAST_PORTS 个已记住"
        echo "安全组只放行 UDP+TCP $PORT"
    fi
    apply_settings
}

do_settings_menu() {
    installed || { echo "未安装，先选 [1]"; return; }
    while true; do
        load_conf
        echo
        echo "----- 功能设置 (服务端) -----"
        echo " 1. 多端口范围 (当前 $PORT-$((PORT+PORTS-1)), 可改任意范围, 例如 30000-30007 或单个 30000, 最多64个; 首端口为主端口, 安全组放行 UDP 范围 + TCP 首端口)"
        echo " 2. max-rate 限速 (当前 ${MAXRATE:-不限}, 如 100M, 空=不限)"
        echo " 3. look QUIC伪装 (当前 $([ -n "$LOOK" ] && echo "开 $LOOK $LOOKSITE" || echo "关"), 新装默认开 www.bing.com:443, 可改站点/off关, 与 obfs 不共用, 须 App 同开 look+look-name)"
        echo " 4. 端口跳跃时间 (当前 $(hop_disp), 默认开10m, 客户端功能经链接下发, off=关)"
        echo " 5. tail-repair 尾修补 (当前 $(onoff "$TAILREPAIR"), 官方默认开)"
        echo " 6. FEC (当前 $(onoff "$FEC"))"
        echo " 7. obfs (当前 $(obfs_eff))"
        echo " 8. cc Copa (当前 $(onoff "$CC"))"
        echo " 9. idle 空闲断开 (当前 ${IDLE:-官方2m}, 如 5m, 空=官方)"
        echo " 10. 客户端互通 (当前 $(onoff "$CLIENT2CLIENT"), 同一服务器的客户端互通)"
        echo " 0. 返回"
        ask "选择" "0"
        case "$REPLY" in
            1) ask "多端口范围 可改任意范围, 例如 30000-30007 (单个端口只填一个数, 例如 30000)" "$PORT-$((PORT+PORTS-1))"
               case "$REPLY" in
                   *-*) _lo=${REPLY%%-*}; _hi=${REPLY##*-};;
                   *) _lo=$REPLY; _hi=$REPLY;;
               esac
               case "$_lo" in ''|*[!0-9]*) die "范围无效, 如 20000-20007"; continue;; esac
               case "$_hi" in ''|*[!0-9]*) die "范围无效, 如 20000-20007"; continue;; esac
               if [ "$_lo" -lt 1 ] || [ "$_hi" -gt 65535 ] || [ "$_hi" -lt "$_lo" ] || [ $((_hi-_lo+1)) -gt 64 ]; then
                   die "范围无效: 起<=止, 1-65535, 最多64个"; continue
               fi
               PORT="$_lo"; PORTS=$((_hi-_lo+1)); [ "$PORTS" -gt 1 ] && LAST_PORTS="$PORTS"
               echo "多端口已设 $PORT-$((PORT+PORTS-1)) (共 $PORTS 个, 首端口 $PORT 为主端口/链接端口)"
               apply_settings;;
            2) ask "max-rate 如 100M (空=不限)" "$MAXRATE"
               case "$REPLY" in ''|[0-9]*[kMG]|[0-9]*) MAXRATE="$REPLY";; *) die "格式无效"; continue;; esac
               apply_settings;;
            3) ask "look-site 真站点 host:port (off=关, 回车保持)" "${LOOKSITE:-www.bing.com:443}"
               case "$REPLY" in
                   off|0) LOOK=""; OBFS=1; echo "look 已关, obfs 已自动开 (站点已记住, 不共用)";;
                   *:*) LOOK=quic; LOOKSITE="$REPLY"; OBFS=0; echo "look 已开 $LOOKSITE, obfs 已自动关 (不共用)";;
                   *) die "须 host:port 或 off"; continue;;
               esac; apply_settings;;
            4) ask "端口跳跃时间 如 10m (off=关)" "$(hop_disp | sed 's/^关$/off/')"
               case "$REPLY" in off|0) HOP=off;; [0-9]*[smh]) HOP="$REPLY";; *) die "格式无效, 如 10m 或 off"; continue;; esac
               apply_settings;;
            5) [ "$TAILREPAIR" = "1" ] && TAILREPAIR=0 || TAILREPAIR=1; apply_settings;;
            6) [ "$FEC" = "1" ] && FEC=0 || FEC=1; apply_settings;;
            7) if [ -z "$LOOK" ] && [ "$OBFS" = "1" ]; then OBFS=0; LOOK=quic; LOOKSITE=${LOOKSITE:-www.bing.com:443}; echo "obfs 已关, look 已自动开 $LOOKSITE (不共用)"
               else OBFS=1; if [ -n "$LOOK" ]; then LOOK=""; echo "obfs 已开, look 已自动关 (站点已记住, 不共用)"; else echo "obfs 已开"; fi; fi
               apply_settings;;
            8) [ "$CC" = "1" ] && CC=0 || CC=1; apply_settings;;
            9) ask "idle 如 5m (空=官方)" "$IDLE"
               case "$REPLY" in ''|[0-9]*[smh]) IDLE="$REPLY";; *) die "格式无效"; continue;; esac
               apply_settings;;
            10) [ "$CLIENT2CLIENT" = "1" ] && CLIENT2CLIENT=0 || CLIENT2CLIENT=1; echo "客户端互通已$(onoff "$CLIENT2CLIENT")"; [ "$CLIENT2CLIENT" = "1" ] && echo "风险提示: 连入同一服务器的设备可互相访问, 请勿分享节点, 以免被他人利用; 不用时请关闭"; apply_settings;;
            0) return;;
            *) echo "无效选择";;
        esac
    done
}

do_restart() {
    installed || { echo "未安装，先选 [1]"; return; }
    svc restart
    sleep 1
    svc_running && echo "已重启，运行中" || echo "重启后未运行，看日志 [9]"
}

do_log() {
    if is_systemd; then
        journalctl -u tsubasa --no-pager -n 50
    elif [ -f "$LOG" ]; then
        tail -n 50 "$LOG"
    else
        echo "无日志"
    fi
}

do_uninstall() {
    ask "确认卸载？删服务/二进制/配置，不动系统包 (y/N)" "N"
    case "$REPLY" in y|Y) ;; *) echo "已取消"; return;; esac
    svc stop 2>/dev/null
    if is_systemd; then
        systemctl disable tsubasa >/dev/null 2>&1
        rm -f /etc/systemd/system/tsubasa.service
        systemctl daemon-reload
    elif is_alpine; then
        rc-update del tsubasa default >/dev/null 2>&1
        rm -f /etc/init.d/tsubasa /run/tsubasa.pid
    fi
    rm -f "$BIN"
    rm -rf "$CONF_DIR"
    if [ -f "$SWAPFILE" ]; then
        swapoff "$SWAPFILE" 2>/dev/null
        rm -f "$SWAPFILE"
        sed -i "\#$SWAPFILE#d" /etc/fstab 2>/dev/null
    fi
    echo "已卸载（快捷命令 ts 保留）"
}

install_shortcut() {
    # 自更新拉不到时的兜底：把当前脚本装成 /usr/local/bin/ts
    if [ -f "$0" ] && [ "$0" != "/usr/local/bin/ts" ]; then
        cp "$0" /usr/local/bin/ts 2>/dev/null && chmod +x /usr/local/bin/ts
    fi
    rm -f /usr/local/bin/tsu 2>/dev/null
}

self_update() {
    # 打开菜单前拉最新版：有新版替换 ts 快捷命令并 exec 新版；失败不影响菜单
    [ "$0" = "/usr/local/bin/ts" ] && rm -f /usr/local/bin/tsu 2>/dev/null
    [ -n "${TSU_SELF_UPDATED:-}${TS_SELF_UPDATED:-}" ] && return
    command -v curl >/dev/null 2>&1 || { install_shortcut; return; }
    local tmp; tmp=$(mktemp) || { install_shortcut; return; }
    # 先走 GitHub API (缓存60秒), 失败再退 raw CDN (缓存300秒, 时间戳也常拉旧版)
    if ! { curl -fsSL -H 'Accept: application/vnd.github.raw+json' -H 'Cache-Control: no-cache' \
            --connect-timeout 3 --max-time 8 "$SCRIPT_API_URL" -o "$tmp" 2>/dev/null \
        || curl -fsSL -H 'Cache-Control: no-cache' \
            --connect-timeout 3 --max-time 8 "$SCRIPT_URL?$(date +%s)" -o "$tmp" 2>/dev/null; } \
        || [ "$(head -n1 "$tmp")" != '#!/usr/bin/env bash' ] \
        || ! bash -n "$tmp" 2>/dev/null; then
        rm -f "$tmp"; install_shortcut; return
    fi
    # 只认版本号: 远端更高才替换+exec; 等于当前只同步快捷命令不冒充更新;
    # 低于当前是缓存旧版, 绝不替换、不 exec、不提示已更新 (无版本号按 0 算)
    local remote_ver
    remote_ver=$(sed -n 's/^SCRIPT_VERSION=\([0-9][0-9.]*\).*/\1/p' "$tmp" | head -n1)
    if awk -v a="${remote_ver:-0}" -v b="$SCRIPT_VERSION" 'BEGIN{exit !(a+0 < b+0)}'; then
        echo "远端拉到旧版 v${remote_ver:-?} (缓存未刷新), 当前 v$SCRIPT_VERSION 继续"
        rm -f "$tmp"; install_shortcut; return
    fi
    if awk -v a="${remote_ver:-0}" -v b="$SCRIPT_VERSION" 'BEGIN{exit !(a+0 == b+0)}'; then
        cmp -s "$tmp" /usr/local/bin/ts 2>/dev/null || install -m 755 "$tmp" /usr/local/bin/ts 2>/dev/null
        rm -f /usr/local/bin/tsu 2>/dev/null
        rm -f "$tmp"; return
    fi
    # 远端版本更高: 装为 ts 并 exec 新版
    if install -m 755 "$tmp" /usr/local/bin/ts 2>/dev/null; then
        rm -f "$tmp"
        echo "脚本已自更新到 v$remote_ver"
        TSU_SELF_UPDATED=1 TS_SELF_UPDATED=1 exec /usr/local/bin/ts "$@"
    fi
    rm -f "$tmp"; install_shortcut
}

menu() {
    while true; do
        echo
        echo "===== tsubasa 协议服务端 管理菜单 v$SCRIPT_VERSION ====="
        echo "https://github.com/bigcow666/tsuxray"
        echo "快捷命令: 敲 ts 打开本菜单"
        if installed; then
            load_conf
            if [ -n "$MIGRATED" ]; then echo "状态: 已安装（旧版迁移），端口 $PORT"; else echo "状态: 已安装，端口 $PORT"; fi
        elif legacy_installed; then echo "状态: 已安装（旧版迁移待确认，选 [1] 沿用旧密码端口）"
        else echo "状态: 未安装"; fi
        echo " 1. 安装/更新"
        echo " 2. 一键更新到最新版 (310.29)"
        echo " 3. 查看状态与导入链接"
        echo " 4. 功能设置 (多端口/max-rate/look/端口跳跃时间 等)"
        load_conf
        [ "$STREAMS" = "1" ] && echo " 5. Streams 切换 (当前开, TCP 走 streams)" || echo " 5. Streams 切换 (当前关, TCP 进 FEC)"
        echo " 6. 换密码"
        echo " 7. 换端口"
        echo " 8. 重启"
        echo " 9. 日志"
        echo " 10. 卸载"
        if [ "$PORTS" = "1" ]; then echo " 11. 一键切换多端口/单端口 (当前单端口, 选后选数量切多端口, 默认上次 $LAST_PORTS 个)"; else echo " 11. 一键切换多端口/单端口 (当前多端口 $PORTS 个, 选后切单端口)"; fi
        echo " 12. 切换内核 310.29/301.01 (当前 $PROFILE, 两档配置分开存)"
        echo " 0. 退出"
        ask "选择" "0"
        case "$REPLY" in
            1) do_install; pause;;
            2) do_update_latest; pause;;
            3) do_status; pause;;
            4) do_settings_menu;;
            5) do_toggle_streams; pause;;
            6) do_change_password; pause;;
            7) do_change_port; pause;;
            8) do_restart; pause;;
            9) do_log; pause;;
            10) do_uninstall; pause;;
            11) do_toggle_port_mode; pause;;
            12) do_switch_profile; pause;;
            0) echo "下次敲 ts 打开菜单"; exit 0;;
            *) echo "无效选择";;
        esac
    done
}

if [ "${TSU_SOURCE_ONLY:-}" != "1" ]; then
    need_root
    self_update "$@"
    menu
fi
