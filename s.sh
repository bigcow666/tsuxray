#!/usr/bin/env bash
# tsubasa 协议服务端 管理菜单
# https://github.com/bigcow666/tsuxray
set -u

BIN=/usr/local/bin/tsubasa-tun
CONF_DIR=/etc/tsubasa
CONF=$CONF_DIR/config
LOG=/var/log/tsubasa.log
SWAPFILE=/swapfile-tsubasa
PORT=20000
PASSWORD=""

# ---------- 基础 ----------

die() { echo "错误: $*" >&2; }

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
    PORT=20000; PASSWORD=""
    if [ -f "$CONF" ]; then
        # shellcheck disable=SC1090
        . "$CONF"
    fi
}

save_conf() {
    mkdir -p "$CONF_DIR"
    printf 'PORT=%s\nPASSWORD=%s\n' "$PORT" "$PASSWORD" > "$CONF"
    chmod 600 "$CONF"
}

installed() { [ -x "$BIN" ] && [ -f "$CONF" ]; }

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
    echo "导入链接（复制到 TsuXray 节点页粘贴导入）:"
    echo "tsubasa://$ip:$PORT?password=$(urlencode "$PASSWORD")&fec=1&obfs=1&transport=auto#tsubasa"
    echo "安全组放行 UDP + TCP $PORT"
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
    tag=$(curl -fsSL --max-time 10 https://api.github.com/repos/AFK-in-RL/tsubasa/releases/latest 2>/dev/null \
        | grep -m1 '"tag_name"' | cut -d'"' -f4)
    [ -n "$tag" ] || tag=v1.0.0-rc.2.5
    echo "下载官方 tsubasa $tag (linux-$arch)..."
    url="https://github.com/AFK-in-RL/tsubasa/releases/download/$tag/tsubasa-$tag-linux-$arch.tar.gz"
    tmp=$(mktemp -d)
    if ! curl -fSL --max-time 120 -o "$tmp/t.tar.gz" "$url" || [ ! -s "$tmp/t.tar.gz" ]; then
        die "下载失败: $url"; rm -rf "$tmp"; return 1
    fi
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
    local args="-mode server -listen :$PORT -tcp-listen :$PORT -tun-addr 10.9.0.1/24 -gateway -fec -obfs -streams"
    local memlimit=""
    [ "$(mem_mb)" -lt 256 ] && memlimit=1
    if is_systemd; then
        {
            echo "[Unit]"
            echo "Description=tsubasa"
            echo "After=network.target"
            echo "[Service]"
            echo "Environment=TSUBASA_PASSWORD=$PASSWORD"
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
            echo "export TSUBASA_PASSWORD=\"$PASSWORD\""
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

do_install() {
    load_conf
    local old_port="$PORT"
    if installed; then
        echo "已安装，将更新二进制，沿用旧端口 $old_port 和旧密码"
    else
        ask "端口" "20000"; PORT="$REPLY"
        case "$PORT" in ''|*[!0-9]*) die "端口无效"; return;; esac
        PASSWORD=$(gen_password)
        save_conf
        echo "已生成随机密码并保存到 $CONF"
    fi
    install_deps || { die "依赖安装失败"; return; }
    download_bin || return
    [ "$(mem_mb)" -lt 256 ] && setup_swap
    enable_bbr
    write_service || return
    svc restart
    sleep 2
    echo
    if pgrep -x tsubasa-tun >/dev/null 2>&1; then
        echo "安装完成，服务运行中"
    else
        echo "服务未起来，看日志菜单 [6]"
    fi
    show_link
}

# ---------- 其他菜单 ----------

do_status() {
    if ! installed; then echo "未安装"; return; fi
    load_conf
    echo "端口: $PORT"
    if is_systemd; then
        systemctl --no-pager -l status tsubasa 2>/dev/null | head -n 5
    elif is_alpine; then
        rc-service tsubasa status
    fi
    local pid
    pid=$(pgrep -x tsubasa-tun | head -n1)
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
    echo "端口已更换，安全组放行新端口 UDP+TCP"
    show_link
}

do_restart() {
    installed || { echo "未安装，先选 [1]"; return; }
    svc restart
    sleep 1
    pgrep -x tsubasa-tun >/dev/null 2>&1 && echo "已重启，运行中" || echo "重启后未运行，看日志 [6]"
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
    echo "已卸载（快捷命令 tsu 保留）"
}

install_shortcut() {
    # 把自己装成 /usr/local/bin/tsu，下次直接敲 tsu 打开菜单
    if [ -f "$0" ] && [ "$0" != "/usr/local/bin/tsu" ]; then
        cp "$0" /usr/local/bin/tsu 2>/dev/null && chmod +x /usr/local/bin/tsu
    elif [ ! -f "$0" ]; then
        # curl 管道运行：从仓库拉一份装成快捷命令
        curl -fsSL --max-time 15 https://raw.githubusercontent.com/bigcow666/tsuxray/main/s.sh \
            -o /usr/local/bin/tsu 2>/dev/null && chmod +x /usr/local/bin/tsu
    fi
}

menu() {
    while true; do
        echo
        echo "===== tsubasa 协议服务端 管理菜单 ====="
        echo "https://github.com/bigcow666/tsuxray"
        if installed; then load_conf; echo "状态: 已安装，端口 $PORT"; else echo "状态: 未安装"; fi
        echo " 1. 安装/更新"
        echo " 2. 查看状态与导入链接"
        echo " 3. 换密码"
        echo " 4. 换端口"
        echo " 5. 重启"
        echo " 6. 日志"
        echo " 7. 卸载"
        echo " 0. 退出"
        ask "选择" "0"
        case "$REPLY" in
            1) do_install; pause;;
            2) do_status; pause;;
            3) do_change_password; pause;;
            4) do_change_port; pause;;
            5) do_restart; pause;;
            6) do_log; pause;;
            7) do_uninstall; pause;;
            0) exit 0;;
            *) echo "无效选择";;
        esac
    done
}

need_root
install_shortcut
menu
