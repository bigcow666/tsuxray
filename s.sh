#!/usr/bin/env bash
# tsubasa 协议服务端 管理菜单
# https://github.com/bigcow666/tsuxray
set -u

BIN=/usr/local/bin/tsubasa-tun
BIN_MIDDLE=/usr/local/bin/tsubasa-middle
CONF_DIR=/etc/tsubasa
CONF=$CONF_DIR/config
CONF_301=$CONF_DIR/config-301.01
CONF_310=$CONF_DIR/config-312.25
CONF_313=$CONF_DIR/config-313.05
CONF_31333=$CONF_DIR/config-313.33
CONF_31334=$CONF_DIR/config-313.34
CONF_31343=$CONF_DIR/config-313.43
CONF_31371=$CONF_DIR/config-313.71
CONF_31390=$CONF_DIR/config-313.90
CONF_31403=$CONF_DIR/config-314.03
CONF_31472=$CONF_DIR/config-314.72
CONF_31475=$CONF_DIR/config-314.75
CONF_310_OLD=$CONF_DIR/config-310.30
CONF_310_OLD2=$CONF_DIR/config-310.29
CONF_310_OLD3=$CONF_DIR/config-310.34
RELAY_CONF=$CONF_DIR/relay-config
SYSTEMD_DIR=${TSU_SYSTEMD_DIR:-/etc/systemd/system}
INITD_DIR=${TSU_INITD_DIR:-/etc/init.d}
LEGACY_RELAY_BIN=/usr/local/bin/tsubasa-relay.sh
LEGACY_RELAY_STATE=/run/tsubasa-relay.state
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
FIREWALL=1
HELLO=1
VERBOSE=0
RELAY_MODE=none
RELAY_NEXT=""
RELAY_PASSWORD=""
RELAY_CARRY_PORT=""
RELAY_PORT=""
RELAY_COUNT=""
RELAY_DISG=""
RELAY_TRANSPORT=udp
RELAY_UP_TRANSPORT=follow
CARRY_ON=""
RELAY_DROPPED=0
RELAY_LEGACY_FORWARD=0
MIDDLE_PROFILE=314.75
RELAY_FEC=""
RELAY_CC=""
RELAY_FIREWALL=""
RELAY_MIGRATED=0
CONF_CORRUPT=0
RELAY_CONF_CORRUPT=0
PORT_RAW=""; PORT_INVALID=0; PORTS_RAW=""; PORTS_INVALID=0
SERVER_PROSPECTIVE=0
SAVE_CREATE_CONF=0
SAVE_CREATE_RELAY=0
FORCE_SAVE_CONF=0
FORCE_SAVE_RELAY=0
CARRY_OMITTED=0
PROFILE=314.75
SCRIPT_VERSION=9.7.52
LATEST_PROFILE=314.75
SCRIPT_URL=https://raw.githubusercontent.com/bigcow666/tsuxray/main/s.sh
# 自更新走 GitHub API (缓存60秒), 不走 raw CDN (缓存300秒, 加时间戳也常拉旧版)
SCRIPT_API_URL="https://api.github.com/repos/bigcow666/tsuxray/contents/s.sh?ref=main"

# ---------- 基础 ----------

die() { echo "错误: $*" >&2; }

# 开关显示: 1=开 其余=关 (菜单/状态不用 1/0)
onoff() { [ "$1" = "1" ] && echo "开" || echo "关"; }
# obfs 有效值: look 开时 obfs 不共用, 有效恒关
obfs_eff() { [ -n "$LOOK" ] && echo "关(look伪装占用,不共用)" || onoff "$OBFS"; }
# look 站点提醒 (官方 313): google/youtube/facebook 有些网络会拦、卡三分钟;
# 只提醒不拦截, 填了照常保存生效 (li 定版只提醒)。
warn_look_site() { # warn_look_site [host:port]
    local h="${1:-$LOOKSITE}"; h="${h%:*}"; h=$(printf '%s' "$h" | tr 'A-Z' 'a-z'); h="${h%.}"; h="${h#www.}"
    case "$h" in google.com|youtube.com|facebook.com)
        echo "提醒: look 站点 $1 官方 313 说有些网络会拦这个名字、隧道卡三分钟, 建议换隧道外能直开的站点; 只提醒不拦截, 已照常保存";; esac
}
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


# ---------- 数值/配置地基 ----------
# 端口等一律十进制解析: 前导零不能按八进制算 (08 不能崩, 020000 就是 20000)
is_num() { case "${1:-}" in ''|*[!0-9]*) return 1;; *) return 0;; esac; }
norm_num() { # 去前导零, 非数字原样返回
    local v="${1:-}"
    is_num "$v" || { printf '%s' "$v"; return; }
    v="${v#"${v%%[!0]*}"}"
    printf '%s' "${v:-0}"
}
# 段尾显示: 无效值显示 ? 不崩
seg_end() { # seg_end 首端口 数量
    if is_num "${1:-}" && is_num "${2:-}" && [ "${#1}" -le 6 ] && [ "${#2}" -le 3 ]; then
        echo $((10#$1 + 10#$2 - 1))
    else
        echo "?"
    fi
}
conf_syntax_ok() { [ -f "$1" ] && bash -n "$1" 2>/dev/null; }
# 保留配置文件里的未知字段行 (保存不丢未知字段); $1=文件 $2=已知键正则
unknown_conf_lines() {
    [ -f "$1" ] || return 0
    grep -E '^[A-Za-z_][A-Za-z0-9_]*=' "$1" 2>/dev/null | grep -Ev "^($2)=" || true
}
# 原子写文件: 内容从 stdin, 先写临时再替换, 失败不毁旧文件
atomic_write() { # atomic_write 目标 权限
    local dst="$1" mode="${2:-600}" tmp
    mkdir -p "$(dirname "$dst")" || return 1
    tmp=$(mktemp "$(dirname "$dst")/.tsu-tmp.XXXXXX") || return 1
    if ! cat > "$tmp"; then rm -f "$tmp"; return 1; fi
    chmod "$mode" "$tmp" 2>/dev/null
    if ! mv -f "$tmp" "$dst"; then rm -f "$tmp"; return 1; fi
    chmod "$mode" "$dst" 2>/dev/null
    return 0
}
# 校验 host:port (主机名/IP 字符集 + 十进制端口), look 站点/出口组共用
valid_host_port() {
    case "${1:-}" in *:*) ;; *) return 1;; esac
    local host="${1%:*}" port="${1##*:}"
    [ -n "$host" ] || return 1
    # auto 是菜单关键词 (清空自动选站), 不是真站点: auto:443 绝不接受,
    # 否则链接会出 sni=auto、单元会带 -look-site auto:443, 客户端连不上。
    case "$(printf '%s' "$host" | tr 'A-Z' 'a-z')" in auto) return 1;; esac
    case "$host" in *[!A-Za-z0-9._-]*|.*|*..*) return 1;; esac
    is_num "$port" || return 1
    [ "${#port}" -le 5 ] || return 1
    port=$(norm_num "$port")
    [ "$port" -ge 1 ] && [ "$port" -le 65535 ]
}
valid_nexts() { # 出口组: 逗号分隔 host:port, 至少一个
    local list="${1// /}" item oldifs="$IFS"
    [ -n "$list" ] || return 1
    IFS=,
    for item in $list; do
        IFS="$oldifs"
        valid_host_port "$item" || return 1
        IFS=,
    done
    IFS="$oldifs"
    return 0
}
# 中转程序版本策略 (统一): 中转程序版本独立记录 MIDDLE_PROFILE, 默认 314.75,
# 菜单13可改 301.01/312.25/313.05/313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75 (须与下一跳同代; 313 与 312 同 310 代互通); 装/更新/切服务端档不擅自覆盖
# 已装中转程序的版本, 状态页显示实际版本。链入口代次随服务端档, 切档须警告。
# 有效版本以已装二进制实际版本为准: 记录缺失/无效/与二进制不一致时绝不默认
# 最新版, 否则一键更新中转会静默升档 (异代下一跳连不上); 二进制没装/读不到
# 才用记录, 记录也没有才默认最新版 (新装)。
middle_profile_detected_raw() {
    [ -x "$BIN_MIDDLE" ] || return 0
    local v; v=$("$BIN_MIDDLE" -version 2>/dev/null | head -n1)
    case "$v" in *301.01*) echo 301.01;; *314.75*) echo 314.75;; *314.72*) echo 314.72;; *314.03*) echo 314.03;; *313.90*) echo 313.90;; *313.71*) echo 313.71;; *313.43*) echo 313.43;; *313.34*) echo 313.34;; *313.33*) echo 313.33;; *313.05*) echo 313.05;; *312.25*|*310.34*|*310.30*|*310.29*) echo 312.25;; *) ;; esac
}
middle_profile_eff() {
    local d; d=$(middle_profile_detected_raw)
    [ -n "$d" ] && { echo "$d"; return; }
    case "${MIDDLE_PROFILE:-}" in 301.01|312.25|313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) echo "$MIDDLE_PROFILE";; *) echo 314.75;; esac
}
middle_bin_version() {
    [ -x "$BIN_MIDDLE" ] || { echo "未装"; return; }
    local v; v=$("$BIN_MIDDLE" -version 2>/dev/null | head -n1)
    echo "${v:-已装(版本读不到)}"
}
middle_profile_detected() {
    local d; d=$(middle_profile_detected_raw)
    [ -n "$d" ] && echo "$d" || middle_profile_eff
}
relay_fec_eff() { case "${RELAY_FEC:-}" in 0|1) echo "$RELAY_FEC";; *) echo "${FEC:-1}";; esac; }
relay_cc_eff() { case "${RELAY_CC:-}" in 0|1) echo "$RELAY_CC";; *) echo "${CC:-0}";; esac; }
# firewall 官方默认开 (true): 开不传参, 关才传 -firewall=false, 且只给 313 档二进制传
# (旧档二进制不认这个新参数, 传了会起不来; 关的设置保留, 切回 313 自动生效)。
# 中转默认跟随服务端 FIREWALL, 菜单13选9可单独改 (同中转 FEC/CC 口径)。
relay_firewall_eff() { case "${RELAY_FIREWALL:-}" in 0|1) echo "$RELAY_FIREWALL";; *) case "${FIREWALL:-1}" in 0) echo 0;; *) echo 1;; esac;; esac; }
# 把一个键写回 relay-config (保留其余行/未知字段), 文件不存在则只建这一行
update_relay_conf_key() { # key value
    mkdir -p "$CONF_DIR" || return 1
    local tmp; tmp=$(mktemp) || return 1
    if [ -f "$RELAY_CONF" ]; then grep -Ev "^$1=" "$RELAY_CONF" > "$tmp" 2>/dev/null || true; fi
    printf '%s=%q\n' "$1" "$2" >> "$tmp"
    atomic_write "$RELAY_CONF" 600 < "$tmp"; local rc=$?
    rm -f "$tmp"; return "$rc"
}

load_conf() {
    PORT=20000; PASSWORD=""; MIGRATED=""; STREAMS=1; PORTS=8; LAST_PORTS=8; MAXRATE=""; LOOK=""; LOOKSITE=""; HOP=10m; TAILREPAIR=1; FEC=1; OBFS=1; CC=0; IDLE=""; FAKETCP=0; CLIENT2CLIENT=0; FIREWALL=1; HELLO=1; VERBOSE=0; RELAY_MODE=none; RELAY_NEXT=""; RELAY_PASSWORD=""; RELAY_CARRY_PORT=""; RELAY_PORT=""; RELAY_COUNT=""; RELAY_DISG=""; RELAY_TRANSPORT=udp; RELAY_UP_TRANSPORT=follow; CARRY_ON=""; RELAY_DROPPED=0; RELAY_LEGACY_FORWARD=0; MIDDLE_PROFILE=314.75; RELAY_FEC=""; RELAY_CC=""; RELAY_FIREWALL=""; RELAY_MIGRATED=0; PROFILE=314.75
    CONF_CORRUPT=0; RELAY_CONF_CORRUPT=0; PORT_RAW=""; PORT_INVALID=0; PORTS_RAW=""; PORTS_INVALID=0
    local conf_ok=0
    if [ -f "$CONF" ]; then
        if conf_syntax_ok "$CONF"; then
            # shellcheck disable=SC1090
            . "$CONF"
            conf_ok=1
        else
            CONF_CORRUPT=1
            [ -n "${CONF_CORRUPT_WARNED:-}" ] || { echo "警告: 主配置 $CONF 已损坏读不了, 原文件保留不覆盖; 选 [1] 修复/重装前先备份它" >&2; CONF_CORRUPT_WARNED=1; }
        fi
    fi
    if [ "$conf_ok" = "1" ]; then
        [ -z "$HOP" ] && HOP=10m
        # 永不裸连: 手改/旧配置 LOOK 空且 OBFS=0 时归一开 obfs
        # (312.25 服务端自动识别伪装, 裸连会静默成功)。
        if [ -z "$LOOK" ] && [ "$OBFS" != "1" ]; then OBFS=1; fi
        # 存量误填 LOOKSITE=auto:443 归一为空 (自动选站), 不带进单元/链接
        case "$(printf '%s' "${LOOKSITE%:*}" | tr 'A-Z' 'a-z')" in auto) LOOKSITE="";; esac
        FAKETCP=0
        case "$PROFILE" in 301.01|312.25|313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) ;; 310.29|310.30|310.34) PROFILE=312.25;; *) PROFILE=301.01;; esac
        if [ ! -f "$CONF_310" ]; then
            if [ -f "$CONF_310_OLD3" ]; then cp "$CONF_310_OLD3" "$CONF_310" 2>/dev/null && chmod 600 "$CONF_310";
            elif [ -f "$CONF_310_OLD" ]; then cp "$CONF_310_OLD" "$CONF_310" 2>/dev/null && chmod 600 "$CONF_310";
            elif [ -f "$CONF_310_OLD2" ]; then cp "$CONF_310_OLD2" "$CONF_310" 2>/dev/null && chmod 600 "$CONF_310"; fi
        fi
    fi
    # 中转/链入口独立配置: 没有主配置也必须读它 (只装中转/残留链入口都靠它),
    # 不能因为没主配置就读成关、更不能保存时把原中转配置清空。
    if [ -f "$RELAY_CONF" ]; then
        if conf_syntax_ok "$RELAY_CONF"; then
            # shellcheck disable=SC1090
            . "$RELAY_CONF"
        else
            RELAY_CONF_CORRUPT=1
            [ -n "${RELAY_CORRUPT_WARNED:-}" ] || { echo "警告: 中转配置 $RELAY_CONF 已损坏读不了, 原文件和现行中转单元都保留不删不覆盖; 修好或菜单13重设前不要卸载" >&2; RELAY_CORRUPT_WARNED=1; }
        fi
    fi
    relay_normalize_mode
    # 数值十进制归一 + 无效值不崩: PORT/PORTS 无效时用安全值显示并标记,
    # 原值记在 *_RAW, 保存时若没改过仍写回原值, 不悄悄改端口。
    PORT_RAW="$PORT"
    if is_num "$PORT" && [ "${#PORT}" -le 5 ]; then
        PORT=$(norm_num "$PORT")
        if [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then PORT_INVALID=1; PORT=20000; fi
    else
        PORT_INVALID=1; PORT=20000
    fi
    PORTS_RAW="$PORTS"
    if is_num "$PORTS" && [ "${#PORTS}" -le 3 ]; then
        PORTS=$(norm_num "$PORTS")
        if [ "$PORTS" -lt 1 ] || [ "$PORTS" -gt 64 ]; then PORTS_INVALID=1; PORTS=1; fi
    else
        PORTS_INVALID=1; PORTS=1
    fi
    if is_num "$LAST_PORTS" && [ "${#LAST_PORTS}" -le 3 ]; then
        LAST_PORTS=$(norm_num "$LAST_PORTS")
        if [ "$LAST_PORTS" -lt 2 ] || [ "$LAST_PORTS" -gt 64 ]; then LAST_PORTS=8; fi
    else
        LAST_PORTS=8
    fi
    if [ "$PORTS" -gt 1 ]; then LAST_PORTS="$PORTS"; fi
    is_num "$RELAY_PORT" && RELAY_PORT=$(norm_num "$RELAY_PORT")
    is_num "$RELAY_COUNT" && RELAY_COUNT=$(norm_num "$RELAY_COUNT")
    is_num "$RELAY_CARRY_PORT" && RELAY_CARRY_PORT=$(norm_num "$RELAY_CARRY_PORT")
    case "$RELAY_TRANSPORT" in udp|faketcp|auto) ;; *) RELAY_TRANSPORT=udp;; esac
    case "${RELAY_UP_TRANSPORT:-follow}" in follow|udp|faketcp|auto) ;; *) RELAY_UP_TRANSPORT=follow;; esac
    MIDDLE_PROFILE=$(middle_profile_eff)
    case "${RELAY_FEC:-}" in ''|0|1) ;; *) RELAY_FEC="";; esac
    case "${RELAY_CC:-}" in ''|0|1) ;; *) RELAY_CC="";; esac
    # 存量迁移: 旧配置没有 FIREWALL/HELLO/RELAY_FIREWALL 时按默认
    # (firewall 官方默认开; hello 默认开但只在 313 档链接里写, 旧档不写;
    #  中转 firewall 空=跟随服务端)。手改成无效值也归一回默认, 不带进单元。
    case "${FIREWALL:-}" in 0|1) ;; *) FIREWALL=1;; esac
    case "${HELLO:-}" in 0|1) ;; *) HELLO=1;; esac
    case "${VERBOSE:-}" in 0|1) ;; *) VERBOSE=0;; esac
    case "${RELAY_FIREWALL:-}" in ''|0|1) ;; *) RELAY_FIREWALL="";; esac
    case "${RELAY_MIGRATED:-}" in 1) RELAY_MIGRATED=1;; *) RELAY_MIGRATED=0;; esac
    if [ "$CONF_CORRUPT" != "1" ] && [ "$RELAY_CONF_CORRUPT" != "1" ]; then
        relay_migrate_legacy
    fi
}

# 保存拆分: 服务端配置与中转配置分开写。没主配置时保存中转绝不建假主配置,
# 没中转配置且中转全关无残留时不建中转配置; 损坏的配置文件不覆盖 (除非强制重设)。
save_server_conf() {
    if [ "$CONF_CORRUPT" = "1" ] && [ "$FORCE_SAVE_CONF" != "1" ]; then
        die "主配置已损坏, 没覆盖 $CONF (先备份/修复, 或选 [1] 重装)"
        return 1
    fi
    [ -f "$CONF" ] || [ "$SAVE_CREATE_CONF" = "1" ] || return 0
    case "$PORTS" in ''|*[!0-9]*) ;; *) [ "$(norm_num "$PORTS")" -gt 1 ] 2>/dev/null && LAST_PORTS="$(norm_num "$PORTS")";; esac
    is_num "$LAST_PORTS" || LAST_PORTS=8
    local wport="$PORT" wports="$PORTS"
    [ "$PORT_INVALID" = "1" ] && [ "$PORT" = "20000" ] && wport="$PORT_RAW"
    [ "$PORTS_INVALID" = "1" ] && [ "$PORTS" = "1" ] && wports="$PORTS_RAW"
    mkdir -p "$CONF_DIR" || return 1
    {
        printf 'PORT=%s\nPASSWORD=%q\nSTREAMS=%s\nPORTS=%s\nMAXRATE=%q\nLOOK=%q\nLOOKSITE=%q\nHOP=%q\nTAILREPAIR=%s\nFEC=%s\nOBFS=%s\nCC=%s\nIDLE=%q\nFAKETCP=%s\nCLIENT2CLIENT=%s\nFIREWALL=%s\nHELLO=%s\nVERBOSE=%s\nPROFILE=%s\nLAST_PORTS=%s\n' "$wport" "$PASSWORD" "$STREAMS" "$wports" "$MAXRATE" "$LOOK" "$LOOKSITE" "$HOP" "$TAILREPAIR" "$FEC" "$OBFS" "$CC" "$IDLE" "$FAKETCP" "$CLIENT2CLIENT" "$FIREWALL" "$HELLO" "$VERBOSE" "$PROFILE" "$LAST_PORTS"
        [ -n "$MIGRATED" ] && printf 'MIGRATED=%s\n' "$MIGRATED"
        unknown_conf_lines "$CONF" 'PORT|PASSWORD|STREAMS|PORTS|MAXRATE|LOOK|LOOKSITE|HOP|TAILREPAIR|FEC|OBFS|CC|IDLE|FAKETCP|CLIENT2CLIENT|FIREWALL|HELLO|VERBOSE|PROFILE|LAST_PORTS|MIGRATED|RELAY_MODE|RELAY_NEXT|RELAY_PASSWORD|RELAY_CARRY_PORT|RELAY_PORT|RELAY_COUNT|RELAY_DISG|RELAY_TRANSPORT|RELAY_UP_TRANSPORT|CARRY_ON|RELAY_DROPPED|RELAY_LEGACY_FORWARD|MIDDLE_PROFILE|RELAY_FEC|RELAY_CC|RELAY_FIREWALL|RELAY_MIGRATED'
    } | atomic_write "$CONF" 600 || { die "主配置保存失败"; return 1; }
    local snapdst=""
    case "$PROFILE" in
        301.01) snapdst="$CONF_301";; 312.25) snapdst="$CONF_310";;
        313.05) snapdst="$CONF_313";; 313.33) snapdst="$CONF_31333";; 313.34) snapdst="$CONF_31334";; 313.43) snapdst="$CONF_31343";; 313.71) snapdst="$CONF_31371";; 313.90) snapdst="$CONF_31390";; 314.03) snapdst="$CONF_31403";; 314.72) snapdst="$CONF_31472";; 314.75) snapdst="$CONF_31475";;
    esac
    # 快照写失败必须明说并返回失败: 吞掉会留旧快照, 以后切档/一键更新悄悄回退旧端口密码
    if [ -n "$snapdst" ] && ! { cp "$CONF" "$snapdst" && chmod 600 "$snapdst"; }; then
        die "档位快照保存失败 ($snapdst), 主配置已写但 $PROFILE 快照没更新"
        return 1
    fi
    return 0
}
save_relay_conf() {
    if [ "$RELAY_CONF_CORRUPT" = "1" ] && [ "$FORCE_SAVE_RELAY" != "1" ]; then
        die "中转配置已损坏, 没覆盖 $RELAY_CONF (先备份/修复, 或菜单13重设中转)"
        return 1
    fi
    if [ ! -f "$RELAY_CONF" ] && [ "$SAVE_CREATE_RELAY" != "1" ] \
        && [ "$RELAY_MODE" != "middle" ] && [ "${CARRY_ON:-0}" != "1" ] \
        && [ -z "$RELAY_NEXT" ] && [ -z "$RELAY_CARRY_PORT" ] && [ -z "$RELAY_PASSWORD" ]; then
        return 0
    fi
    case "${CARRY_ON:-}" in 1) CARRY_ON=1;; *) CARRY_ON=0;; esac
    case "$RELAY_MODE" in middle) ;; *) RELAY_MODE=none;; esac
    mkdir -p "$CONF_DIR" || return 1
    {
        printf 'RELAY_MODE=%q\nRELAY_NEXT=%q\nRELAY_PASSWORD=%q\nRELAY_CARRY_PORT=%q\nRELAY_PORT=%q\nRELAY_COUNT=%q\nRELAY_DISG=%q\nRELAY_TRANSPORT=%q\nRELAY_UP_TRANSPORT=%q\nCARRY_ON=%s\nRELAY_DROPPED=%s\nRELAY_LEGACY_FORWARD=%s\nMIDDLE_PROFILE=%s\nRELAY_FEC=%q\nRELAY_CC=%q\nRELAY_FIREWALL=%q\nRELAY_MIGRATED=%s\n' "$RELAY_MODE" "$RELAY_NEXT" "$RELAY_PASSWORD" "$RELAY_CARRY_PORT" "$RELAY_PORT" "$RELAY_COUNT" "$RELAY_DISG" "$RELAY_TRANSPORT" "${RELAY_UP_TRANSPORT:-follow}" "$CARRY_ON" "${RELAY_DROPPED:-0}" "${RELAY_LEGACY_FORWARD:-0}" "$(middle_profile_eff)" "${RELAY_FEC:-}" "${RELAY_CC:-}" "${RELAY_FIREWALL:-}" "${RELAY_MIGRATED:-0}"
        unknown_conf_lines "$RELAY_CONF" 'FIREWALL|HELLO|RELAY_MODE|RELAY_NEXT|RELAY_PASSWORD|RELAY_CARRY_PORT|RELAY_PORT|RELAY_COUNT|RELAY_DISG|RELAY_TRANSPORT|RELAY_UP_TRANSPORT|CARRY_ON|RELAY_DROPPED|RELAY_LEGACY_FORWARD|MIDDLE_PROFILE|RELAY_FEC|RELAY_CC|RELAY_FIREWALL|RELAY_MIGRATED'
    } | atomic_write "$RELAY_CONF" 600 || { die "中转配置保存失败"; return 1; }
    return 0
}
save_conf() {
    local rc=0
    save_server_conf || rc=1
    save_relay_conf || rc=1
    return "$rc"
}

# 切换内核档: 先存当前档, 再载目标档快照 (没有则以当前设置为初始), 下对应二进制重启

# ---------- 安装/更新/切档事务 ----------
# 先快照再改配置/下载/写单元; 任一步失败整体回滚, 菜单不显示新档配旧二进制。
TX_DIR=""
TX_WAS_SVC_RUNNING=0; TX_WAS_MIDDLE_RUNNING=0
tx_begin() {
    [ -n "$TX_DIR" ] && return 0
    # 不 load_conf: 调用方可能已设好待保存的端口/密码/档位, 不能覆盖
    svc_running && TX_WAS_SVC_RUNNING=1 || TX_WAS_SVC_RUNNING=0
    middle_running && TX_WAS_MIDDLE_RUNNING=1 || TX_WAS_MIDDLE_RUNNING=0
    TX_DIR=$(mktemp -d) || { TX_DIR=""; return 1; }
    local pair src dst
    for pair in "$CONF config" "$CONF_301 config-301.01" "$CONF_310 config-312.25" "$CONF_313 config-313.05" "$CONF_31333 config-313.33" "$CONF_31334 config-313.34" "$CONF_31343 config-313.43" "$CONF_31371 config-313.71" "$CONF_31390 config-313.90" "$CONF_31403 config-314.03" "$CONF_31472 config-314.72" "$CONF_31475 config-314.75" "$RELAY_CONF relay-config" \
                "$SYSTEMD_DIR/tsubasa.service unit-server-systemd" "$SYSTEMD_DIR/tsubasa-middle.service unit-middle-systemd" \
                "$INITD_DIR/tsubasa unit-server-initd" "$INITD_DIR/tsubasa-middle unit-middle-initd" \
                "$BIN bin-server" "$BIN_MIDDLE bin-middle"; do
        src=${pair% *}; dst=${pair##* }
        if [ -f "$src" ]; then cp "$src" "$TX_DIR/$dst" 2>/dev/null || { rm -rf "$TX_DIR"; TX_DIR=""; return 1; }
        else : > "$TX_DIR/$dst.absent"; fi
    done
    return 0
}
tx_clear() { [ -n "$TX_DIR" ] && rm -rf "$TX_DIR"; TX_DIR=""; }
tx_rollback() {
    [ -n "$TX_DIR" ] || return 0
    echo "操作失败, 回滚到操作前状态 (配置/档位/单元/二进制都恢复)..."
    local pair src dst
    for pair in "$CONF config" "$CONF_301 config-301.01" "$CONF_310 config-312.25" "$CONF_313 config-313.05" "$CONF_31333 config-313.33" "$CONF_31334 config-313.34" "$CONF_31343 config-313.43" "$CONF_31371 config-313.71" "$CONF_31390 config-313.90" "$CONF_31403 config-314.03" "$CONF_31472 config-314.72" "$CONF_31475 config-314.75" "$RELAY_CONF relay-config" \
                "$SYSTEMD_DIR/tsubasa.service unit-server-systemd" "$SYSTEMD_DIR/tsubasa-middle.service unit-middle-systemd" \
                "$INITD_DIR/tsubasa unit-server-initd" "$INITD_DIR/tsubasa-middle unit-middle-initd" \
                "$BIN bin-server" "$BIN_MIDDLE bin-middle"; do
        src=${pair% *}; dst=${pair##* }
        if [ -f "$TX_DIR/$dst.absent" ]; then rm -f "$src"
        elif [ -f "$TX_DIR/$dst" ]; then
            mkdir -p "$(dirname "$src")" 2>/dev/null
            case "$dst" in
                # 二进制原子换名恢复: 不截断正在运行的进程文件 (热升级同理)
                bin-*) cp "$TX_DIR/$dst" "$src.tmp.$$" 2>/dev/null && mv -f "$src.tmp.$$" "$src" && chmod 755 "$src";;
                unit-*-initd) cp "$TX_DIR/$dst" "$src" 2>/dev/null; chmod 700 "$src";;
                *) cp "$TX_DIR/$dst" "$src" 2>/dev/null; chmod 600 "$src";;
            esac
        fi
    done
    is_systemd && systemctl daemon-reload >/dev/null 2>&1
    load_conf
    if installed && [ "$TX_WAS_SVC_RUNNING" = "1" ]; then svc_restart_wait >/dev/null 2>&1; fi
    if relay_has_middle && [ -x "$BIN_MIDDLE" ] && [ "$TX_WAS_MIDDLE_RUNNING" = "1" ]; then middle_restart_wait >/dev/null 2>&1; fi
    tx_clear
    echo "已回滚: 档位/配置与二进制一致, 没留半新半旧"
}

switch_profile() { # switch_profile 301.01|312.25|313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75
    local target="$1" snap tport tports
    load_conf
    [ "$PROFILE" = "$target" ] && { echo "已是 $target"; return 0; }
    case "$target" in 301.01) snap="$CONF_301";; 312.25) snap="$CONF_310";; 313.05) snap="$CONF_313";; 313.33) snap="$CONF_31333";; 313.34) snap="$CONF_31334";; 313.43) snap="$CONF_31343";; 313.71) snap="$CONF_31371";; 313.90) snap="$CONF_31390";; 314.03) snap="$CONF_31403";; 314.72) snap="$CONF_31472";; 314.75) snap="$CONF_31475";; *) die "未知内核 $target"; return 1;; esac
    if relay_has_exit; then
        echo "警告: 链入口开着, 切到 $target 后链入口代次随服务端变; 上一级中转机须同为 $target 代才能连上, 异代连不上"
    fi
    if relay_has_middle; then
        echo "警告: 本机中转机开着, 中转程序版本保持 $(middle_profile_detected) 不随服务端档变; 它须与下一跳同代, 不一致请菜单 [13] 改中转程序版本"
    fi
    if [ -f "$snap" ] && conf_syntax_ok "$snap"; then
        tport=$(. "$snap" >/dev/null 2>&1; echo "${PORT:-}")
        tports=$(. "$snap" >/dev/null 2>&1; echo "${PORTS:-}")
    else
        tport="$PORT"; tports="$PORTS"
    fi
    if relay_has_middle || relay_has_exit; then
        relay_conflict_check "$tport" "$tports" || { echo "没切档: 目标档服务端段与中转/链入口重叠, 先改端口 (菜单13/7) 再切"; return 1; }
    fi
    tx_begin || { die "事务快照失败, 没切档"; return 1; }
    # 先存当前档到它自己的快照, 再载目标档快照; 绝不拿当前设置覆盖目标档快照
    save_conf || { tx_rollback; return 1; }
    if [ -f "$snap" ] && conf_syntax_ok "$snap"; then
        cp "$snap" "$CONF" && chmod 600 "$CONF" || { tx_rollback; return 1; }
    fi
    load_conf
    PROFILE="$target"
    SAVE_CREATE_CONF=1; save_conf || { tx_rollback; return 1; }
    echo "切换内核到 $PROFILE (另一档服务端配置已单独保留, 中转/链入口独立保留)"
    case "$PROFILE" in 313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) [ "$CLIENT2CLIENT" = "1" ] && echo "提醒: 客户端互通开着, 313.33 起客户端须 let-in=true 才允许别人连入 (App 高级TOML), 不填默认不放行连入";; esac
    echo "注意: 310 与 301 空口不互通, App 须同代版本; 服务端重启会断一下, 客户端自动重连"
    install_deps || { die "依赖安装失败"; tx_rollback; return 1; }
    download_bin || { tx_rollback; return 1; }
    load_conf; PROFILE="$target"; SAVE_CREATE_CONF=1; save_conf || { tx_rollback; return 1; }
    relay_conflict_check || { echo "切档后端口重叠"; tx_rollback; return 1; }
    write_service || { tx_rollback; return 1; }
    if ! svc_restart_wait; then die "服务端重启失败"; tx_rollback; return 1; fi
    if relay_has_middle; then
        if write_middle_service && relay_svc tsubasa-middle enable && middle_restart_wait; then
            echo "中转单元已按当前配置重写并重启 (中转程序版本 $(middle_profile_detected), 未被切档覆盖)"
        else
            echo "中转单元重写/重启失败 (看上面报错); 服务端已切到 $target, 中转请菜单 [13] 选 4 重试"
            tx_clear
            svc_running && echo "已切到 $PROFILE, 服务端运行中 (中转待修复)" || echo "服务端未起来, 看日志菜单 [9]"
            show_link; return 1
        fi
    fi
    tx_clear
    svc_running && echo "已切到 $PROFILE, 服务运行中" || echo "服务未起来, 看日志菜单 [9]"
    show_link
}

do_switch_profile() {
    installed || { echo "未安装, 先选 [1]"; return; }
    load_conf
    echo "----- 切换内核 -----"
    echo " 1. 314.75 (最新, 与 310/312/313/314 互通, 含 314.03 安全修复; 服务端校验和修复升服务端即得) $([ "$PROFILE" = 314.75 ] && echo '[当前]')"
    echo " 2. 314.72 (与 310/312/313/314 互通, 含 314.03 安全修复; 同址多设备改址服务端自动生效) $([ "$PROFILE" = 314.72 ] && echo '[当前]')"
    echo " 3. 314.03 (与 310/312/313 互通, 含 314.03 安全修复: 有密码者可停服务端/耗内存, 建议升服务端) $([ "$PROFILE" = 314.03 ] && echo '[当前]')"
    echo " 4. 313.90 (与 310/312/313 互通, 含 313.70 安全修复) $([ "$PROFILE" = 313.90 ] && echo '[当前]')"
    echo " 5. 313.71 (与 310/312/313 互通, 含 313.70 安全修复) $([ "$PROFILE" = 313.71 ] && echo '[当前]')"
    echo " 6. 313.43 (与 310/312/313 互通, 首次访问站点不等DNS往返须两端同升) $([ "$PROFILE" = 313.43 ] && echo '[当前]')"
    echo " 7. 313.34 (与 310/312/313 互通) $([ "$PROFILE" = 313.34 ] && echo '[当前]')"
    echo " 8. 313.33 (与 310/312/313 互通, 新功能须两端同升) $([ "$PROFILE" = 313.33 ] && echo '[当前]')"
    echo " 9. 313.05 (与 310/312 互通) $([ "$PROFILE" = 313.05 ] && echo '[当前]')"
    echo " 10. 312.25 (与 310.29/310.30 互通) $([ "$PROFILE" = 312.25 ] && echo '[当前]')"
    echo "    注意: 310.29以后服务端须配 v0.2.0.0 及以后客户端, 旧客户端用 301.01 档; 310各版互通升级非必须"
    echo " 11. 301.01 (旧空口, 须 App .16 及以前) $([ "$PROFILE" = 301.01 ] && echo '[当前]')"
    echo " 0. 返回"
    ask "选择" "0"
    case "$REPLY" in
        1|2|3|4|5|6|7|8|9|10|11)
           local _t=314.75; [ "$REPLY" = "2" ] && _t=314.72; [ "$REPLY" = "3" ] && _t=314.03; [ "$REPLY" = "4" ] && _t=313.90; [ "$REPLY" = "5" ] && _t=313.71; [ "$REPLY" = "6" ] && _t=313.43; [ "$REPLY" = "7" ] && _t=313.34; [ "$REPLY" = "8" ] && _t=313.33; [ "$REPLY" = "9" ] && _t=313.05; [ "$REPLY" = "10" ] && _t=312.25; [ "$REPLY" = "11" ] && _t=301.01
           if [ "$_t" != "$PROFILE" ] && { relay_has_middle || relay_has_exit; }; then
               echo "警告: 中转/链入口开着。链入口代次随服务端档变, 上一级中转须同代; 本机中转程序版本保持 $(middle_profile_detected) 不变, 须与下一跳同代。异代连不上。"
               ask "确认切到 $_t? (y/N)" "N"
               case "$REPLY" in y|Y) ;; *) echo "已取消切档"; return;; esac
           fi
           switch_profile "$_t";;

        0) return;;
        *) echo "无效选择";;
    esac
}

# 服务端装没装看服务单元: 只装中转时整包顺带落了服务端二进制+配置,
# 但没写服务端服务, 不能算装了服务端 (否则一键更新会把服务端装上启动)。
# 服务端判定加固: 配置里有非空密码才算配过服务端; 假主配置 (密码空) 不算已装,
# 绝不拿它写空密码单元。单元/二进制丢了是"已配置待修复", 不是没装过,
# 修复沿用原密码/链入口, 不重新生成密码清链。
server_password_configured() {
    [ -f "$CONF" ] && conf_syntax_ok "$CONF" || return 1
    local pw; pw=$(. "$CONF" >/dev/null 2>&1; printf '%s' "${PASSWORD:-}")
    [ -n "$pw" ]
}
server_configured() { server_password_configured; }
server_unit_exists() { [ -f "$SYSTEMD_DIR/tsubasa.service" ] || [ -f "$INITD_DIR/tsubasa" ]; }
installed() { [ -x "$BIN" ] && server_password_configured && server_unit_exists; }
server_broken() { server_configured && ! installed; }
fake_conf() { [ -f "$CONF" ] && ! server_password_configured && ! extract_legacy; }
# 只装了中转没装服务端: 中转程序在、本机没装服务端就算 (没开链/关链后也算,
# 一键更新只更新中转, 菜单1默认选2)。旧手动服务端待迁移时不算只装中转。
relay_only() { [ -x "$BIN_MIDDLE" ] && ! installed && ! server_configured && ! legacy_installed; }

# 旧版手动安装：无新配置，但旧服务文件里有密码/端口。解析到密码才算可迁移。
# extract_legacy [文件...] -> LEGACY_PASSWORD / LEGACY_PORT，成功返回 0
extract_legacy() {
    LEGACY_PASSWORD=""; LEGACY_PORT=""
    local files=("$@") f pw port
    [ "${#files[@]}" -gt 0 ] || files=("$INITD_DIR/tsubasa" "$SYSTEMD_DIR/tsubasa.service")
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
    if ! server_configured; then
        echo "本机没装服务端, 没有直连导入链接 (装服务端选 [1] 再选 1)"
        relay_status_line
        return 0
    fi
    [ "$PORT_INVALID" = "1" ] && echo "警告: 旧配置服务端端口无效 ($PORT_RAW), 下面按 $PORT 显示; 菜单 [7] 改成有效端口"
    local ip; ip=$(public_ip)
    # 官方格式 (yamabiko subscribe.go): tsubasa://密码@host:port?transport/obfs/look/sni/via
    # 密码进 userinfo; 缺 transport=udp, 缺 obfs=关, look 与 obfs 不共用。
    # 官方链接没有的 (x-transport/fec/cc/streams/hop/max-rate) 作顶层扩展参附后,
    # 官方客户端忽略未知参, TsuXray 导入识别生效。
    # look 开时出自动链接 (UDP 优先 QUIC 伪装, 回退真 TCP):
    # fake-TCP 安卓要 root 已去掉, 服务端恒 -tcp-listen。
    local q="" link
    add_q() { [ -n "$q" ] && q="$q&"; q="$q$1"; }
    if [ -n "$LOOK" ]; then
        echo "导入链接（官方格式，复制到 TsuXray 节点页粘贴导入）:"
        # look 开恒出 look=quic (官方 subscribe.go 格式), 站点留空=自动选站
        # 只省略 sni, 绝不写 sni=auto; 老客户端靠 look=quic 识别伪装,
        # 缺了会误导入成 obfs 与服务端对不上。存量误填 auto:443 同样省略。
        add_q "look=quic"
        case "$(printf '%s' "${LOOKSITE%:*}" | tr 'A-Z' 'a-z')" in
            ''|auto) ;;
            *) add_q "sni=$(urlencode "${LOOKSITE%:*}")" ;;
        esac
    else
        echo "导入链接（官方格式，复制到 TsuXray 节点页粘贴导入）:"
                if [ "$OBFS" = "1" ]; then
            add_q "obfs=tls"
        fi
    fi
    # hello=browser 是官方新标识: 告诉客户端服务端较新。只在服务端档
    # 313 且开关开时写; 旧档 (312.25/301.01) 链接绝不写, 不能冒充新服务端。
    case "$PROFILE" in 313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) _hello_ok=1;; *) _hello_ok=0;; esac; if [ "$_hello_ok" = "1" ] && [ "$HELLO" = "1" ] && [ -n "$LOOK" ]; then add_q "hello=browser"; fi
    add_q "fec=$FEC"
    add_q "cc=$CC"
    add_q "streams=$STREAMS"
    if [ "$HOP" = "off" ]; then add_q "hop=0"; elif [ -n "$HOP" ]; then add_q "hop=$(urlencode "$HOP")"; fi
    [ -n "$MAXRATE" ] && add_q "max-rate=$(urlencode "$MAXRATE")"
    link="tsubasa://$(urlencode "$PASSWORD")@$ip:$PORT?$q"
    echo "$link#tsubasa"
    if [ "$PORTS" -gt 1 ] 2>/dev/null; then
        echo "安全组只放行 UDP $PORT-$(seg_end "$PORT" "$PORTS") ($PROFILE 无 TCP 通道; 不要整段全放行其它端口)"
    else
        echo "安全组放行 UDP $PORT ($PROFILE 无 TCP 通道)"
    fi
    # 直连链接照常输出; 链密码单独提示 (中转机/App填法), 关时明说关+菜单13开
    SHOW_LINK_IP="$ip"; relay_status_line; SHOW_LINK_IP=""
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

# 依赖齐不齐: 下载要 curl/tar/sha256sum
deps_ok() {
    command -v ip >/dev/null 2>&1 && command -v curl >/dev/null 2>&1 \
        && command -v tar >/dev/null 2>&1 && command -v sha256sum >/dev/null 2>&1
}

install_deps() {
    deps_ok && return 0
    if is_alpine; then
        apk add --no-cache curl tar iproute2 coreutils || return 1
    elif command -v apt-get >/dev/null 2>&1; then
        apt-get update -qq && apt-get install -y -qq curl tar iproute2 coreutils ca-certificates || return 1
    else
        die "缺依赖 (curl/tar/sha256sum) 且不是 Alpine/Debian 系, 装不了, 请先手动装齐"
        return 1
    fi
    deps_ok || { die "依赖装完仍缺 (curl/tar/sha256sum), 请手动装齐再来"; return 1; }
}

download_bin() { # download_bin [middle] [档位]  middle=只装中转程序; 档位只决定下哪个包
    local arch tag url tmp only_middle="${1:-}" profile_override="${2:-}"
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64;;
        aarch64|arm64) arch=arm64;;
        *) die "不支持的架构 $(uname -m)"; return 1;;
    esac
    local ver sha repo want_profile
    load_conf
    if [ "$only_middle" = "middle" ]; then
        want_profile="${profile_override:-$(middle_profile_eff)}"
    else
        want_profile="${profile_override:-$PROFILE}"
    fi
    case "$want_profile" in
        301.01) repo=bigcow666/tsuxray; tag=tsubasa-v301.01; ver=301.01
            case "$arch" in
                amd64) sha=56313080c510659da7604eac8027a27171dadcd7a2dc9b107da2b96a8f2aa6d5;;
                arm64) sha=67b82bb9e0af72118098cd2b3365ed3d33e6afbca19d6fdd33287406d8142c80;;
            esac;;
        314.75) repo=AFK-in-RL/tsubasa; tag=v314.75; ver=314.75
            case "$arch" in
                amd64) sha=0a007d6cdb64bbfecf0e3b07886713b54e2721bbe4440dbe6fc6758d4b979793;;
                arm64) sha=cc8f496af42cfce1cb6ecba2b38802bc8632a65de9ce94ad1f1d7710776a067f;;
            esac;;
        314.72) repo=AFK-in-RL/tsubasa; tag=v314.72; ver=314.72
            case "$arch" in
                amd64) sha=bcc472dbf219d10934611d89e6c391d8be172ca5b1e88cf2ae5b0167898cba02;;
                arm64) sha=e8f24b5ca67adb77c8077b4b294d94bb2d01314bb66eb0179b3b001b8f555644;;
            esac;;
        314.03) repo=AFK-in-RL/tsubasa; tag=v314.03; ver=314.03
            case "$arch" in
                amd64) sha=231b2512a50da41e0e3c6f26368c56453a38921fe8f68f9568b92ade9218e4a0;;
                arm64) sha=5d8a8c819e7cb91ed290dddc67f0c2467b49c99c3f8c47595374fd7d4e92a57d;;
            esac;;
        313.90) repo=AFK-in-RL/tsubasa; tag=v313.90; ver=313.90
            case "$arch" in
                amd64) sha=eabc88cc8b18bb5f433bea66ee3cfdb7407a4e42b6ad5a643e54b42b9b81f1c2;;
                arm64) sha=d716438dac4b2fc9b6ab05e6a4722ea3a3b2e9ab0768ab325581ac4b678ac397;;
            esac;;
        313.71) repo=AFK-in-RL/tsubasa; tag=v313.71; ver=313.71
            case "$arch" in
                amd64) sha=475ebd87a81eb9fa998a881c8b62e1ab8045139b97b6f5b88e812655300170de;;
                arm64) sha=991cf805afa470affb608059b330617cbf09f4187111aa1f082a6d29383e7d51;;
            esac;;
        313.43) repo=AFK-in-RL/tsubasa; tag=v313.43; ver=313.43
            case "$arch" in
                amd64) sha=7602b5024d66b56d0b546d570c5fe7ea928478d445b0319ab530f4db08e890ae;;
                arm64) sha=b46975a6e4e631561d805ec0cbf4b2b7e7526247db7478835fb0f6bb0d698d6e;;
            esac;;
        313.34) repo=AFK-in-RL/tsubasa; tag=v313.34; ver=313.34
            case "$arch" in
                amd64) sha=3b021ad7aa36b9c31b0aa3940bccf31f66a40106e9891218618b9243a04ea95b;;
                arm64) sha=3bb2efcc7d868d6e393a38afd4812283125e4a2b50091b2f426eaf07389f7654;;
            esac;;
        313.33) repo=AFK-in-RL/tsubasa; tag=v313.33; ver=313.33
            case "$arch" in
                amd64) sha=46380e26d8533871c59ac7d8d315532e74a373827f1d3bd2d0bf2608fb1a7764;;
                arm64) sha=dd48736906c2735116d4e349469b5108454e5e0ea2d9c1640d2af43d737f7934;;
            esac;;
        313.05) repo=AFK-in-RL/tsubasa; tag=v313.05; ver=313.05
            case "$arch" in
                amd64) sha=1f933f51f209799c05dcd6e185f9537d0cee3c7579fdb1b1594e8083e575e0b9;;
                arm64) sha=383af906033123ada0805462d4193f91bc6bd2151b053a78883da6e5521f99cd;;
            esac;;
        312.25) repo=AFK-in-RL/tsubasa; tag=v312.25; ver=312.25
            case "$arch" in
                amd64) sha=8d092ed65d06c7b0ef5d9749bd3439c754ae856cfbf5171e6910690465b9977f;;
                arm64) sha=42a0d4b6fc53862b5e122a4dc17b67c4bcbc466d3f49aacefb504b6519dba672;;
            esac;;
        *) die "未知档位 $want_profile, 没下载 (档位输错不默认 310)"; return 1;;
    esac
    echo "下载 tsubasa $ver (linux-$arch, 固定版)..."
    url="https://github.com/$repo/releases/download/$tag/tsubasa-$ver-linux-$arch.tar.gz"
    tmp=$(mktemp -d) || { die "临时目录建失败"; return 1; }
    if ! curl -fSL --max-time 120 -o "$tmp/t.tar.gz" "$url" || [ ! -s "$tmp/t.tar.gz" ]; then
        die "下载失败: $url"; rm -rf "$tmp"; return 1
    fi
    echo "$sha  $tmp/t.tar.gz" | sha256sum -c - >/dev/null 2>&1 || { die "SHA256 校验失败, 没安装"; rm -rf "$tmp"; return 1; }
    tar -xzf "$tmp/t.tar.gz" -C "$tmp" || { die "解压失败, 没安装"; rm -rf "$tmp"; return 1; }
    local found found_mid
    found_mid=$(find "$tmp" -name tsubasa-middle -type f | head -n1)
    # install 失败必须明说并恢复旧二进制, 不许照报已装
    install_checked() { # 源 目标 名称
        local src="$1" dst="$2" name="$3" bak=""
        [ -n "$src" ] && [ -s "$src" ] || { die "包里没有$name, 没安装"; return 1; }
        mkdir -p "$(dirname "$dst")" || { die "$name 目标目录建失败, 没安装"; return 1; }
        if [ -f "$dst" ]; then bak="$tmp/bak-$(basename "$dst")"; cp "$dst" "$bak" || { die "$name 旧版备份失败, 没安装"; return 1; }; fi
        # 原子换名装新二进制: 先装到同目录临时名再 mv 覆盖, 不截断正在运行的
        # 旧二进制文件 (直接覆盖运行中文件可能 ETXTBSY/截断); 313 热升级
        # 靠这个换名 + SIGHUP 让旧进程 exec 新文件, 已有连接不断。
        local tmpdst="$dst.tmp.$$"
        if ! install -m 755 "$src" "$tmpdst" || ! mv -f "$tmpdst" "$dst" || [ ! -x "$dst" ] || [ ! -s "$dst" ]; then
            rm -f "$tmpdst"
            die "$name 安装失败 (install 报错或装完不可执行), 没装成"
            if [ -n "$bak" ] && [ -f "$bak" ]; then install -m 755 "$bak" "$tmpdst" && mv -f "$tmpdst" "$dst" && echo "已恢复旧$name"; else rm -f "$dst"; fi
            return 1
        fi
        return 0
    }
    if [ "$only_middle" = "middle" ]; then
        install_checked "$found_mid" "$BIN_MIDDLE" "中转程序 tsubasa-middle" || { rm -rf "$tmp"; return 1; }
        MIDDLE_PROFILE="$ver"
        update_relay_conf_key MIDDLE_PROFILE "$ver" || echo "提醒: 中转程序已装 $ver, 但版本记录写失败, 状态页以二进制实际版本为准"
        rm -rf "$tmp"
        echo "中转程序已装到 $BIN_MIDDLE ($ver, 没装服务端)"
        return 0
    fi
    found=$(find "$tmp" -name tsubasa-tun -type f | head -n1)
    install_checked "$found" "$BIN" "服务端 tsubasa-tun" || { rm -rf "$tmp"; return 1; }
    # 中转程序版本统一策略: 已装中转且版本与服务端包不同, 保留现有中转不覆盖;
    # 没装中转才顺带装包里的, 并记录版本; 同版本才更新。
    if [ -n "$found_mid" ] && [ -s "$found_mid" ]; then
        if [ -x "$BIN_MIDDLE" ] && [ "$(middle_profile_detected)" != "$ver" ]; then
            echo "保留现有中转程序 $(middle_profile_detected), 没被服务端 $ver 包覆盖 (改中转版本在菜单 [13])"
        else
            if install_checked "$found_mid" "$BIN_MIDDLE" "中转程序 tsubasa-middle"; then
                MIDDLE_PROFILE="$ver"; update_relay_conf_key MIDDLE_PROFILE "$ver" || true
            else
                echo "服务端已装, 中转程序顺带安装失败 (看上面); 中转需要时菜单 [1] 选 2 单独装"
                rm -rf "$tmp"; return 1
            fi
        fi
    fi
    rm -rf "$tmp"
    echo "二进制已装到 $BIN ($ver)"
    return 0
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

# 写服务端单元: 先校验全部 ExecStart 参数再替换单元 (校验失败不动旧单元)。
# 与中转解耦: 只查服务端段 vs 链入口段, 中转监听坏了不误杀服务端设置;
# 链入口配置无效时默认只撤链入口保服务端 (CARRY_OMITTED=1 明说),
# 传 strict 时链入口无效整体失败 (开链入口流程用, 失败回滚链入口)。
write_service() { # write_service [strict]
    load_conf
    CARRY_OMITTED=0
    [ -n "$PASSWORD" ] || { die "服务端密码为空, 没写单元 (假配置/损坏配置先选 [1] 修复, 不写空密码单元)"; return 1; }
    valid_segment "$PORT" "$PORTS" "服务端" || return 1
    if [ -n "$MAXRATE" ] && ! [[ "$MAXRATE" =~ ^[0-9]+[kMG]?$ ]]; then die "max-rate 格式无效 ($MAXRATE), 没写单元"; return 1; fi
    if [ -n "$IDLE" ] && ! [[ "$IDLE" =~ ^[0-9]+[smh]$ ]]; then die "idle 格式无效 ($IDLE), 没写单元"; return 1; fi
    case "$LOOK" in ''|quic) ;; *) die "look 值无效 ($LOOK), 没写单元"; return 1;; esac
    if [ -n "$LOOK" ] && [ -n "$LOOKSITE" ] && ! valid_host_port "$LOOKSITE"; then
        die "look 站点须 host:port 且端口 1-65535 ($LOOKSITE), 没写单元"; return 1
    fi
    local v
    for v in "$FEC" "$OBFS" "$CC" "$STREAMS" "$TAILREPAIR" "$CLIENT2CLIENT" "$FIREWALL" "$HELLO" "$VERBOSE"; do
        case "$v" in 0|1) ;; *) die "开关值无效 ($v), 没写单元"; return 1;; esac
    done
    # 只查服务端 vs 链入口 (中转监听传 - 跳过, 中转坏不连坐服务端)
    if relay_has_exit; then
        relay_conflict_check "$PORT" "$PORTS" "-" "-" "$RELAY_CARRY_PORT" || {
            if [ "${1:-}" = "strict" ]; then return 1; fi
            echo "提醒: 链入口端口与服务端重叠/无效, 本次服务端单元先不带链入口 (链入口配置保留, 菜单 [13] 改端口后选 4 应用)"
            CARRY_OMITTED=1
        }
    else
        relay_conflict_check "$PORT" "$PORTS" "-" "-" "-" || return 1
    fi
    local listen=":$PORT"
    [ "$PORTS" -gt 1 ] && listen=":$PORT-$(seg_end "$PORT" "$PORTS")"
    local tunaddr="10.9.0.1/24,fd09::1/64"
    local args="-mode server -listen $listen -tun-addr $tunaddr -gateway"
    # 带 warp 的机器（尤其纯 v6 机）warp 网卡 MTU 默认 1400，默认 tun-mtu 1380 加上
    # WireGuard 每包约 60 字节 = 1440 > 1400，大包被 DF 丢弃：小请求的网页能开，
    # 视频/大文件会断流。降到 1280（1280+60=1340，实测 warp PMTU 1400 下安全）。
    if ip link show warp >/dev/null 2>&1; then
        args="$args -tun-mtu 1280"
    fi
    # multi 无条件传 (314.72 同址多设备改址服务端自动生效, 旧档照旧传);
    # knock 不传参=官方默认开 (314.67+, 须双端新+look+客户端 renew-flows 才触发, 不加菜单开关)
    args="$args -multi"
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
    # firewall 官方默认开: 开不传参; 关只给 313 档传 -firewall=false
    # (旧档二进制不认新参数, 不传; 设置保留, 切回 313 自动生效)
    case "$PROFILE" in 313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) _fw_ok=1;; *) _fw_ok=0;; esac; if [ "$FIREWALL" = "0" ] && [ "$_fw_ok" = "1" ]; then args="$args -firewall=false"; fi
    local carry_esc=""
    if relay_has_exit && [ "$CARRY_OMITTED" != "1" ]; then
        if [ -z "$RELAY_CARRY_PORT" ] || [ -z "$RELAY_PASSWORD" ] || [ "$RELAY_PASSWORD" = "$PASSWORD" ]; then
            if [ "${1:-}" = "strict" ]; then
                die "链入口开着但端口/链密码没填对或链密码与服务端密码相同, 菜单 [13] 选 3 重设"
                return 1
            fi
            echo "提醒: 链入口配置无效 (端口/链密码), 本次服务端单元先不带链入口; 菜单 [13] 选 3 重设后选 4 应用"
            CARRY_OMITTED=1
        else
            local carry_listen=":$RELAY_CARRY_PORT"
            [ "$PORTS" -gt 1 ] && carry_listen=":$RELAY_CARRY_PORT-$(seg_end "$RELAY_CARRY_PORT" "$PORTS")"
            args="$args -carry-listen $carry_listen"
            carry_esc=${RELAY_PASSWORD//\\/\\\\}; carry_esc=${carry_esc//\"/\\\"}; carry_esc=${carry_esc//\$/\\$}; carry_esc=${carry_esc//\`/\\\`}
        fi
    fi
    [ -n "$IDLE" ] && args="$args -idle $IDLE"
    # 详细日志官方 -v: 默认关; 开时服务端日志多打握手到达/拒绝/session up/监听 socket,
    # 排查 v6 握手无应答时开, 查完关掉免日志刷屏。全部档位二进制都认 -v。
    [ "$VERBOSE" = "1" ] && args="$args -v"
    # 313.71/313.90/314.03/314.72/314.75 官方 -check 预检: 二进制与档位同为其一 时先验整套启动参数, 不合格不写单元
    # (旧档二进制没这个开关, 绝不传; 参数与单元 ExecStart 完全一致, 密码走 env 同单元)。
    if { [ "$PROFILE" = "313.71" ] || [ "$PROFILE" = "313.90" ] || [ "$PROFILE" = "314.03" ] || [ "$PROFILE" = "314.72" ] || [ "$PROFILE" = "314.75" ]; } && [ -x "$BIN" ]; then
        case "$(bin_version)" in *"$PROFILE"*)
            # shellcheck disable=SC2086
            if ! TSUBASA_PASSWORD="$PASSWORD" TSUBASA_CARRY_PASSWORD="${RELAY_PASSWORD:-}" "$BIN" $args -check >/dev/null 2>&1; then
                die "$PROFILE 官方 -check 预检没过, 没写单元 (参数与当前二进制冲突, 看日志/菜单 [12] 切档)"
                return 1
            fi;;
        esac
    fi
    local pw_esc=${PASSWORD//\\/\\\\}; pw_esc=${pw_esc//\"/\\\"}; pw_esc=${pw_esc//\$/\\$}; pw_esc=${pw_esc//\`/\\\`}
    local memlimit=""
    [ "$(mem_mb)" -lt 256 ] 2>/dev/null && memlimit=1
    # 先把新单元写临时文件, 再备份旧单元替换; daemon-reload 失败恢复旧单元
    local tmpunit bakunit=""
    tmpunit=$(mktemp) || return 1
    if is_systemd; then
        {
            echo "[Unit]"
            echo "Description=tsubasa"
            echo "After=network.target"
            echo "[Service]"
            echo "Environment=\"TSUBASA_PASSWORD=$pw_esc\""
            [ -n "$carry_esc" ] && echo "Environment=\"TSUBASA_CARRY_PASSWORD=$carry_esc\""
            [ -n "$memlimit" ] && echo "Environment=GOMEMLIMIT=90MiB" && echo "Environment=GOGC=50"
            echo "ExecStart=$BIN $args"
            # 热升级: 313 服务端收 SIGHUP 不断连换新二进制 (官方 tsubasa-tun);
            # 只给 313 单元写, 旧档进程收 HUP 会被默认动作杀掉, 绝不写。
            case "$PROFILE" in 313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) echo "ExecReload=/bin/kill -HUP \$MAINPID";; esac
            echo "Restart=always"
            echo "[Install]"
            echo "WantedBy=multi-user.target"
        } > "$tmpunit"
        [ -f "$INITD_DIR/tsubasa" ] && echo "提醒: 还有另一套 OpenRC 单元 $INITD_DIR/tsubasa 残留, 当前用 systemd; 卸载时会两套一起清"
        [ -f "$SYSTEMD_DIR/tsubasa.service" ] && { bakunit=$(mktemp); cp "$SYSTEMD_DIR/tsubasa.service" "$bakunit"; }
        if ! atomic_write "$SYSTEMD_DIR/tsubasa.service" 600 < "$tmpunit"; then
            die "服务端单元写失败, 旧单元未动"; rm -f "$tmpunit" "$bakunit"; return 1
        fi
        if ! systemctl daemon-reload; then
            die "systemctl daemon-reload 失败, 恢复旧服务端单元"
            if [ -n "$bakunit" ] && [ -f "$bakunit" ]; then atomic_write "$SYSTEMD_DIR/tsubasa.service" 600 < "$bakunit"; systemctl daemon-reload >/dev/null 2>&1; else rm -f "$SYSTEMD_DIR/tsubasa.service"; fi
            rm -f "$tmpunit" "$bakunit"; return 1
        fi
        systemctl enable tsubasa >/dev/null 2>&1 || echo "提醒: 服务端开机自启 enable 失败, 手动 systemctl enable tsubasa"
        rm -f "$tmpunit" "$bakunit"
    elif is_alpine; then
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
            [ -n "$carry_esc" ] && echo "export TSUBASA_CARRY_PASSWORD=\"$carry_esc\""
            [ -n "$memlimit" ] && echo 'export GOMEMLIMIT=90MiB GOGC=50'
        } > "$tmpunit"
        [ -f "$SYSTEMD_DIR/tsubasa.service" ] && echo "提醒: 还有另一套 systemd 单元 $SYSTEMD_DIR/tsubasa.service 残留, 当前用 OpenRC; 卸载时会两套一起清"
        [ -f "$INITD_DIR/tsubasa" ] && { bakunit=$(mktemp); cp "$INITD_DIR/tsubasa" "$bakunit"; rc-service tsubasa stop >/dev/null 2>&1; }
        if ! atomic_write "$INITD_DIR/tsubasa" 700 < "$tmpunit"; then
            die "服务端单元写失败"
            [ -n "$bakunit" ] && [ -f "$bakunit" ] && atomic_write "$INITD_DIR/tsubasa" 700 < "$bakunit"
            rm -f "$tmpunit" "$bakunit"; return 1
        fi
        rc-update add tsubasa default >/dev/null 2>&1 || echo "提醒: 服务端开机自启 rc-update 失败"
        rm -f "$tmpunit" "$bakunit"
    else
        rm -f "$tmpunit"
        die "只支持 systemd 或 Alpine OpenRC"
        return 1
    fi
    return 0
}

svc() { # svc start|stop|restart|status
    if is_systemd; then
        systemctl "$1" tsubasa
    elif is_alpine; then
        rc-service tsubasa "$1"
    elif [ "$1" = "stop" ]; then
        return 0
    else
        die "本机不是 systemd 也不是 OpenRC (Alpine), 服务端服务托管不了, 不支持"
        return 1
    fi
}

tun_pid() {
    # 有单元时以服务管理器 MainPID 为准, 不拿旧进程冒充新单元在跑
    if is_systemd && [ -f "$SYSTEMD_DIR/tsubasa.service" ]; then
        local mp; mp=$(systemctl show -p MainPID --value tsubasa 2>/dev/null)
        case "$mp" in ''|0|*[!0-9]*) echo "";; *) echo "$mp";; esac
        return
    fi
    pgrep -f "^$BIN -mode" 2>/dev/null | head -n1
}

svc_running() {
    # 真查单元状态: 有单元只信服务管理器, 新单元失败时旧进程残留不报已开;
    # 没单元才兜底查进程 (孤儿进程会在状态页标明无单元)。
    if is_systemd && [ -f "$SYSTEMD_DIR/tsubasa.service" ]; then
        systemctl is-active --quiet tsubasa 2>/dev/null
        return $?
    fi
    if is_alpine && [ -f "$INITD_DIR/tsubasa" ]; then
        rc-service tsubasa status >/dev/null 2>&1
        return $?
    fi
    [ -n "$(pgrep -f "^$BIN -mode" 2>/dev/null | head -n1)" ]
}

# 重启判活: 不只等 1 秒看 is-active。旧进程端口没释放完/look 站点解析瞬时失败时
# 新进程可能晚几秒起来, 或 Restart=always 崩溃重启中 is-active 闪一下 active。
# 判据: 服务 active 且 MainPID 已换新 (原来没跑则任意 PID) 且同一 PID 连查两次稳定。
wait_up_stable() { # wait_up_stable 旧PID pid函数 running函数
    local old="$1" pidfn="$2" runfn="$3" i pid prev=""
    for i in 1 2 3 4 5 6 7 8 9 10; do
        if "$runfn"; then
            pid=$("$pidfn")
            if [ -n "$pid" ] && [ "$pid" != "$old" ]; then
                [ "$pid" = "$prev" ] && return 0
                prev="$pid"
            else
                prev=""
            fi
        else
            prev=""
        fi
        [ "$i" -lt 10 ] && sleep 1
    done
    return 1
}
svc_log_tail() { # svc_log_tail 单元名
    echo "---- $1 最近日志 ----"
    if is_systemd; then
        journalctl -u "$1" --no-pager -n 20 2>/dev/null || true
    elif [ -f "$LOG" ]; then
        tail -n 20 "$LOG" 2>/dev/null || true
    fi
    echo "---- 日志完 (菜单 [9] 看全部) ----"
}
# 服务端重启+判活, 没起来自动再重启一次; 两次都失败打印日志尾部并返回失败,
# 不许假报已生效 (改 look 后手动重启才生效就是旧判活只等 1 秒的毛病)。
svc_restart_wait() {
    local old attempt
    old=$(tun_pid)
    for attempt in 1 2; do
        if svc restart && wait_up_stable "$old" tun_pid svc_running; then
            return 0
        fi
        [ "$attempt" = "1" ] && echo "服务端重启后还没起来, 再重启一次..."
    done
    die "服务端重启两次都没起来"
    svc_log_tail tsubasa
    return 1
}
# 单元运行签名: ExecStart+Environment 两类行。热升级只换二进制不换参数,
# 签名变了 (改端口/密码/开关等) 必须重启才生效, reload 换了也还是旧参数。
unit_run_signature() { [ -f "$1" ] && grep -E '^(ExecStart|Environment)=' "$1" 2>/dev/null; }
# reload 判活: 服务 active + 有 PID + 同一 PID 连查两次稳定 + exe 不是已删除的
# 旧文件 (二进制原子换名后旧进程 exe 带 (deleted), exec 新文件后恢复正常路径;
# 一直 deleted 说明没换成新二进制)。PID 变了也算活 (真死了靠 Restart 拉起的新
# 进程同样是新二进制在跑, 再重启只会多断一次), 但不冒充不断连。
svc_reload_wait() { # svc_reload_wait 旧PID
    local i pid prev="" exe
    for i in 1 2 3 4 5 6 7 8 9 10; do
        if svc_running; then
            pid=$(tun_pid)
            if [ -n "$pid" ]; then
                exe=$(readlink "/proc/$pid/exe" 2>/dev/null || true)
                if [ "$exe" != "$BIN (deleted)" ]; then
                    [ "$pid" = "$prev" ] && return 0
                    prev="$pid"
                else
                    prev=""
                fi
            else
                prev=""
            fi
        else
            prev=""
        fi
        [ "$i" -lt 10 ] && sleep 1
    done
    return 1
}
# 更新后让新二进制生效: 更新前已是 313 档、参数签名未变、systemd 且在跑时
# 优先 reload 热升级 (不断连), 判活失败回退 restart; 其余情况直接 restart。
# 中转程序 SIGHUP 支持未证实, 不走这里 (中转仍重启, 见 restart_relay_if_on)。
profile_rank() { case "$1" in 301.01) echo 1;; 312.25) echo 2;; 313.05) echo 3;; 313.33) echo 4;; 313.34) echo 5;; 313.43) echo 6;; 313.71) echo 7;; 313.90) echo 8;; 314.03) echo 9;; 314.72) echo 10;; 314.75) echo 11;; *) echo 0;; esac; }
svc_reload_or_restart() { # svc_reload_or_restart 更新前档位 更新前单元签名 更新前二进制版本
    local was_profile="$1" old_sig="$2" was_version="${3:-}" old_pid new_sig was313=0
    old_pid=$(tun_pid)
    new_sig=$(unit_run_signature "$SYSTEMD_DIR/tsubasa.service")
    # 正在跑的进程必须是 313 本人才收 HUP: 配置档写 313 但二进制还是旧版的
    # 半坏状态下 HUP 会杀旧进程, 这种情况直接重启换新二进制。
    # 降档 (如 313.34->313.33) 热升级未证实, 不走 reload, 直接重启 (安全)。
    case "$was_profile" in 313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) case "$was_version" in *313.05*|*313.33*|*313.34*|*313.43*|*313.71*|*313.90*|*314.03*|*314.72*|*314.75*) was313=1;; esac;; esac
    local was_ver_profile=""
    case "$was_version" in *314.75*) was_ver_profile=314.75;; *314.72*) was_ver_profile=314.72;; *314.03*) was_ver_profile=314.03;; *313.90*) was_ver_profile=313.90;; *313.71*) was_ver_profile=313.71;; *313.43*) was_ver_profile=313.43;; *313.34*) was_ver_profile=313.34;; *313.33*) was_ver_profile=313.33;; *313.05*) was_ver_profile=313.05;; *312.25*) was_ver_profile=312.25;; *301.01*) was_ver_profile=301.01;; esac
    if [ "$(profile_rank "$PROFILE")" -lt "$(profile_rank "$was_profile")" ] || [ "$(profile_rank "$PROFILE")" -lt "$(profile_rank "$was_ver_profile")" ]; then was313=0; fi
    if [ "$was313" = "1" ] && { [ "$PROFILE" = "313.05" ] || [ "$PROFILE" = "313.33" ] || [ "$PROFILE" = "313.34" ] || [ "$PROFILE" = "313.43" ] || [ "$PROFILE" = "313.71" ] || [ "$PROFILE" = "313.90" ] || [ "$PROFILE" = "314.03" ] || [ "$PROFILE" = "314.72" ] || [ "$PROFILE" = "314.75" ]; } && is_systemd \
        && [ -n "$old_pid" ] && svc_running \
        && grep -qs '^ExecReload=' "$SYSTEMD_DIR/tsubasa.service" \
        && [ -n "$old_sig" ] && [ "$old_sig" = "$new_sig" ]; then
        echo "更新前已是 313 且启动参数未变: 热升级 reload (SIGHUP 不断连换新二进制)..."
        if systemctl reload tsubasa && svc_reload_wait "$old_pid"; then
            echo "热升级完成, 服务运行中 (没重启)"
            return 0
        fi
        echo "热升级 reload 没判活, 回退重启 (会断一下, 客户端自动重连)..."
    elif [ "$was313" = "1" ] && { [ "$PROFILE" = "313.05" ] || [ "$PROFILE" = "313.33" ] || [ "$PROFILE" = "313.34" ] || [ "$PROFILE" = "313.43" ] || [ "$PROFILE" = "313.71" ] || [ "$PROFILE" = "313.90" ] || [ "$PROFILE" = "314.03" ] || [ "$PROFILE" = "314.72" ] || [ "$PROFILE" = "314.75" ]; } && is_systemd && svc_running; then
        echo "启动参数已变或旧单元没 ExecReload, 热升级不适用, 改重启生效 (会断一下)..."
    fi
    svc_restart_wait
}
middle_pid() {
    if is_systemd && [ -f "$SYSTEMD_DIR/tsubasa-middle.service" ]; then
        local mp; mp=$(systemctl show -p MainPID --value tsubasa-middle 2>/dev/null)
        case "$mp" in ''|0|*[!0-9]*) echo "";; *) echo "$mp";; esac
        return
    fi
    middle_pids 2>/dev/null | head -n1
}
middle_restart_wait() {
    local old attempt
    old=$(middle_pid)
    for attempt in 1 2; do
        if relay_svc tsubasa-middle restart && wait_up_stable "$old" middle_pid middle_running; then
            return 0
        fi
        [ "$attempt" = "1" ] && echo "中转重启后还没起来, 再重启一次..."
    done
    die "中转重启两次都没起来"
    svc_log_tail tsubasa-middle
    return 1
}

bin_version() { [ -x "$BIN" ] && "$BIN" -version 2>/dev/null | head -n1 || echo "未装"; }
# 313.70 安全修复提醒: 存量档不静默升, 但旧档风险必须明说 (312.25-313.43 有密码者可停服务端)
warn_old_profile_security() {
    case "$PROFILE" in 312.25|313.05|313.33|313.34|313.43|313.71|313.90)
        echo "安全提醒: 当前服务端档 $PROFILE 在 314.03 安全修复之前 (有密码者可停服务端/耗内存), 建议菜单 [2] 一键更新到 314.75; 存量档不会被静默升级";;
    esac
}

# 旧版迁移提示: 默认新功能全开 (多端口8等)
do_migrate_prompt() {
    local ver; ver=$(bin_version)
    case "$ver" in *314.75*) return 0;; esac
    echo "检测到旧版服务端: ${ver:-未知版本/旧手动安装}"
    echo "最新版 314.75: 与 310/312/313/314 互通; 含 314.03 安全修复 (有密码者可停服务端/耗内存, 只升服务端即堵), 服务端校验和修复升服务端即得, 新功能须两端同升"
    echo "注意: 310.29以后服务端须配 v0.2.0.0 及以后客户端, 旧客户端用 301.01 档; 310各版互通升级非必须; 菜单 [12] 可切回 301.01。"
    echo "多端口默认8: 安全组须放行 UDP $PORT-$((PORT+7)) , 不放行则只有首端口可用。"
    ask "是否更新至最新版 314.75? (Y/n)" "Y"
    case "$REPLY" in n|N) echo "已取消更新, 保持旧版"; return 1;; esac
    PORTS=8
    echo "更新至 314.75 (菜单 [12] 可切档)"
    return 0
}

choose_profile() { # choose_profile [fresh]  输错重问, 不默认 310
    local def=1
    [ "$PROFILE" = "314.72" ] && def=2
    [ "$PROFILE" = "314.03" ] && def=3
    [ "$PROFILE" = "313.90" ] && def=4
    [ "$PROFILE" = "313.71" ] && def=5
    [ "$PROFILE" = "313.43" ] && def=6
    [ "$PROFILE" = "313.34" ] && def=7
    [ "$PROFILE" = "313.33" ] && def=8
    [ "$PROFILE" = "313.05" ] && def=9
    [ "$PROFILE" = "312.25" ] && def=10
    [ "$PROFILE" = "301.01" ] && def=11
    echo "请选择内核版本 (各档配置分开存, 菜单 [12] 可切换):"
    echo " 1. 314.75 (最新, 与 310/312/313/314 互通; 含 314.03 安全修复, 服务端校验和修复升服务端即得; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 2. 314.72 (与 310/312/313/314 互通; 含 314.03 安全修复; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 3. 314.03 (与 310/312/313 互通; 含 314.03 安全修复建议升服务端; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 4. 313.90 (与 310/312/313 互通; 含 313.70 安全修复; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 5. 313.71 (与 310/312/313 互通; 含 313.70 安全修复; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 6. 313.43 (与 310/312/313 互通; 首次访问站点不等DNS往返须两端同升; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 7. 313.34 (与 310/312/313 互通; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 8. 313.33 (与 310/312/313 互通; look伪装站自动选+多端口8+端口跳跃10m+FEC+Streams)"
    echo " 9. 313.05 (与 310/312 互通)"
    echo " 10. 312.25 (与 310.29/310.30 互通)"
    echo "    注意: 310.29以后服务端须配 v0.2.0.0 及以后客户端, 旧客户端用 301.01 档; 310各版互通升级非必须"
    echo " 11. 301.01 (旧空口, 须 App .16 及以前)"
    echo " 0. 返回"
    while true; do
        ask "选择" "$def"
        case "$REPLY" in
            0) return 1;;
            1) PROFILE=314.75;;
            2) PROFILE=314.72;;
            3) PROFILE=314.03;;
            4) PROFILE=313.90;;
            5) PROFILE=313.71;;
            6) PROFILE=313.43;;
            7) PROFILE=313.34;;
            8) PROFILE=313.33;;
            9) PROFILE=313.05;;
            10) PROFILE=312.25;;
            11) PROFILE=301.01;;
            *) echo "无效选择: 填 1 / 2 / 3 / 4 / 5 / 6 / 7 / 8 / 9 / 10 / 11 / 0, 输错不会默认选"; continue;;
        esac
        if [ "${1:-}" = "fresh" ]; then
            LOOK=quic; case "$PROFILE" in 313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) LOOKSITE="";; *) LOOKSITE=${LOOKSITE:-www.bing.com:443};; esac; OBFS=0; PORTS=8; HOP=10m; STREAMS=1; FEC=1; CC=0; TAILREPAIR=1; FIREWALL=1; HELLO=1; VERBOSE=0
        fi
        echo "已选 配置 $PROFILE"
        return 0
    done
}

choose_port_mode() {
    echo "请选择端口模式 (端口可改, 例如多端口可改 30000-30007, 单端口可改 30000):"
    echo " 1. 多端口 (默认8个可改, UDP $PORT-$((PORT+7)) , 端口跳跃10m, 装完功能设置可改任意范围)"
    echo " 2. 单端口 (只用 UDP+TCP $PORT, 端口跳跃10m保留, 装完可改任意端口)"
    while true; do
        ask "选择" "1"
        case "$REPLY" in
            1) while true; do
                   ask "多端口数量 (1-64, 例如 16 就是 UDP $PORT-$((PORT+15)))" "8"
                   case "$REPLY" in ''|*[!0-9]*) echo "数量无效, 填 1-64"; continue;; esac
                   REPLY=$(norm_num "$REPLY")
                   if [ "$REPLY" -lt 1 ] || [ "$REPLY" -gt 64 ] || [ $((PORT+REPLY-1)) -gt 65535 ]; then
                       echo "数量无效: 1-64, 且 $PORT+数量-1 不能超过 65535"; continue
                   fi
                   PORTS="$REPLY"; LAST_PORTS="$PORTS"; break
               done
               HOP=10m; echo "已选 多端口$PORTS 个 (UDP $PORT-$(seg_end "$PORT" "$PORTS") )"; return 0;;
            2) PORTS=1; HOP=10m; echo "已选 单端口, 端口跳跃10m保留"; return 0;;
            *) echo "请输入 1 或 2";;
        esac
    done
}

# 只下中转程序: 按记录档位包下载, 但不改本机内核档位、不写任何配置快照。
# (旧做法临时切档+save_conf, 下载后档位/快照被改不恢复; 现在档位只作下载参数。)
# 只下中转程序: 按记录的中转程序版本下载 (默认 314.75, 菜单13可改),
# 不改本机服务端档位、不写服务端快照、不建假主配置。
download_middle_keep_profile() {
    local keep_profile="$PROFILE" rc=0
    download_bin middle "$(middle_profile_eff)" || rc=$?
    load_conf
    [ -f "$CONF" ] && PROFILE="$keep_profile"
    return "$rc"
}

# 链密码: 空或与服务端密码相同就随机生成一个不同的 (整条链同一个)
ensure_carry_password() {
    if [ -z "$RELAY_PASSWORD" ] || [ "$RELAY_PASSWORD" = "$PASSWORD" ]; then
        RELAY_PASSWORD=$(gen_password)
        while [ "$RELAY_PASSWORD" = "$PASSWORD" ] || [ -z "$RELAY_PASSWORD" ]; do
            RELAY_PASSWORD=$(gen_password)
        done
        echo "已生成随机链密码 (与服务端密码不同): $RELAY_PASSWORD"
        echo "链密码整条链同一个: 中转机、落地机、App 都填这个; 连接密钥是落地服务端密码"
    fi
}

# 下载新二进制后: 中转开着就自动重启中转服务, 让新版中转程序生效; 失败明说
# 更新后中转: 重写单元 (修单元缺失/密码/出口/传输过期) 再重启并真查运行;
# 重启/没跑起来明说失败, 不报成功。只更新二进制不重写单元是旧 bug。
restart_relay_if_on() {
    relay_has_middle || return 0
    echo "中转配置开着, 重写中转单元并重启换新版..."
    if ! write_middle_service; then
        echo "中转单元重写失败 (看上面报错), 中转没更新生效; 修好后菜单 [13] 选 4 应用/重启中转"
        return 1
    fi
    load_conf
    if ! relay_svc tsubasa-middle enable; then
        echo "中转服务启用失败, 中转没更新生效; 菜单 [13] 选 4 重试"
        return 1
    fi
    if ! middle_restart_wait; then
        echo "中转重启失败/没跑起来 (看上面报错与日志), 不报成功; 中转可能还在跑旧版或已停, 菜单 [13] 选 4 重试, 日志菜单 [9]"
        return 1
    fi
    echo "中转单元已重写并重启, 新版中转程序 $(middle_profile_detected) 运行中"
    return 0
}

do_update_latest() {
    load_conf
    # 热升级判定材料: 更新前档位 + 更新前单元签名 (下载/写单元前先记下)
    local was_profile="$PROFILE" old_unit_sig="" was_version=""
    old_unit_sig=$(unit_run_signature "$SYSTEMD_DIR/tsubasa.service"); was_version=$(bin_version)
    if relay_only; then
        echo "本机只装了中转, 没装服务端: 一键更新只更新中转程序 ($(middle_profile_eff)), 重写中转单元并重启, 不装不启服务端"
        [ "$(middle_profile_eff)" != "314.75" ] && echo "提醒: 中转程序保持 $(middle_profile_eff) 不静默升档 (须与下一跳同代); 要升 314.75 菜单 [13] 选 6 改中转程序版本, 下一跳服务端建议同升 (含 314.03 安全修复)"
        tx_begin || { die "事务快照失败, 没更新"; return; }
        install_deps || { die "依赖安装失败"; tx_rollback; return; }
        download_middle_keep_profile || { tx_rollback; return; }
        load_conf
        if relay_has_middle; then
            restart_relay_if_on || { echo "中转程序已下载但单元/重启失败, 不报更新成功; 修好后菜单 [13] 选 4"; tx_clear; return; }
        else
            echo "中转程序已更新到 $(middle_profile_detected); 中转配置关着, 没写单元没启动 (菜单 [13] 开中转)"
        fi
        tx_clear
        echo "中转更新完成 (本机仍没装服务端, 要装服务端选 [1] 再选 1)"
        return
    fi
    local migrating=0
    if ! installed && ! server_configured; then
        if extract_legacy; then
            migrating=1
        else
            echo "未安装，先选 [1] 安装"; return
        fi
    fi
    load_conf
    if [ "$migrating" = "1" ]; then PORT="$LEGACY_PORT"; PASSWORD="$LEGACY_PASSWORD"; MIGRATED=1; fi
    if [ "$PROFILE" != "314.75" ] || [ "$migrating" = "1" ]; then
        echo "注意: 310.29以后服务端须配 v0.2.0.0 及以后客户端, 旧客户端用 301.01 档; 310各版互通升级非必须。"
        echo "314.75 含 314.03 安全修复 (有密码者可停服务端/耗内存, 只升服务端即堵; 313.90 及以前均受影响); 服务端校验和修复升服务端即得 (网卡校验和卸载机型多端口不再被拖慢)"
        [ "${CARRY_ON:-}" = "1" ] && echo "警告: 链入口开着, 更新到 314.75 后链入口代次为 310, 上一级中转须同为 310 代, 异代连不上"
        relay_has_middle && echo "警告: 本机中转程序版本保持 $(middle_profile_detected) 不被更新覆盖, 须与下一跳同代"
        [ -n "$LOOK" ] && echo "一键更新会把 look 伪装站改成 auto (清空自动选站, 被拦自动换名换端口; 旧档快照保留原站点, 菜单 [12] 切回即恢复)"
        ask "确认更新到 314.75? (与 310/312/313/314 客户端互通, 新功能须两端同升) (y/N)" "N"
        case "$REPLY" in y|Y) ;; *) echo "已取消更新, 保持当前版本"; return;; esac
    fi
    # 快照优先级: 已在 313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75 时沿用当前运行配置升到 314.75 (端口/密码不变),
    # 绝不因本档快照缺失/损坏或有旧的 313 档快照就回退到旧快照的端口密码;
    # 更旧档 (313.05/312.25/301.01) 才按新到旧载 313/314 档快照 (314.75>314.72>314.03>313.90>313.71>313.43>313.34>313.33>313.05),
    # 都没有则以当前设置为初始 (首次升 313 沿用当前端口密码)。
    local snap313=""
    case "$PROFILE" in
        313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) snap313="";;
        *) snap313="$CONF_31475"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_31472"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_31403"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_31390"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_31371"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_31343"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_31334"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_31333"; { [ -f "$snap313" ] && conf_syntax_ok "$snap313"; } || snap313="$CONF_313";;
    esac
    if [ -f "$snap313" ] && conf_syntax_ok "$snap313" && { relay_has_middle || relay_has_exit; }; then
        local tport tports
        tport=$(. "$snap313" >/dev/null 2>&1; echo "${PORT:-}")
        tports=$(. "$snap313" >/dev/null 2>&1; echo "${PORTS:-}")
        relay_conflict_check "$tport" "$tports" || { echo "没更新: 313档服务端段与中转/链入口重叠, 先改端口 (菜单13/7)"; return; }
        load_conf
        [ "$migrating" = "1" ] && { PORT="$LEGACY_PORT"; PASSWORD="$LEGACY_PASSWORD"; MIGRATED=1; }
    fi
    tx_begin || { die "事务快照失败, 没更新"; return; }
    # 先存当前档到自己快照, 再载 313 档快照; 下载/写单元失败整体回滚,
    # 菜单不会显示 314.75 却跑旧二进制。
    SAVE_CREATE_CONF=1; save_conf || { tx_rollback; return; }
    if [ -f "$snap313" ] && conf_syntax_ok "$snap313" && [ "$migrating" != "1" ]; then
        cp "$snap313" "$CONF" && chmod 600 "$CONF" || { tx_rollback; return; }
        load_conf
    fi
    PROFILE=314.75
    # 一键更新到 314.75: look 开着就把伪装站改 auto (清空自动选站, 被拦自动换名换端口)。
    # 只此入口改; 菜单 [12] 手动切档/[1] 安装选择保留已填站点, 填 auto 才清。
    # 旧档快照已在上面 save_conf 存好原站点, 切回旧档即恢复; obfs/look 关不动。
    if [ -n "$LOOK" ] && [ -n "$LOOKSITE" ]; then
        echo "一键更新: look 伪装站 $LOOKSITE 改为 auto (清空自动选站; 旧档快照保留原站点, 菜单 [12] 切回即恢复, 菜单 [4] 选 3 可再填固定站点)"
        LOOKSITE=""
    elif [ -n "$LOOK" ]; then
        echo "一键更新: look 伪装站已是 auto (自动选站)"
    fi
    SAVE_CREATE_CONF=1; save_conf || { tx_rollback; return; }
    [ "$CLIENT2CLIENT" = "1" ] && echo "提醒: 客户端互通开着, 313.33 起客户端须 let-in=true 才允许别人连入 (App 高级TOML), 不填默认不放行连入"
    echo "一键更新到最新版 314.75，沿用端口 $PORT 和密码 (旧档配置单独保留, 菜单 [12] 可切回; 中转/链入口独立保留, 中转程序版本不覆盖)"
    relay_conflict_check || { echo "没更新: 端口重叠, 先改端口 (菜单13/7)"; tx_rollback; return; }
    install_deps || { die "依赖安装失败"; tx_rollback; return; }
    download_bin || { tx_rollback; return; }
    load_conf; PROFILE=314.75; SAVE_CREATE_CONF=1; save_conf || { tx_rollback; return; }
    write_service || { tx_rollback; return; }
    if ! svc_reload_or_restart "$was_profile" "$old_unit_sig" "$was_version"; then die "服务端重启失败"; tx_rollback; return; fi
    local relay_rc=0
    restart_relay_if_on || relay_rc=1
    tx_clear
    if svc_running; then
        [ "$relay_rc" = "0" ] && echo "已更新到 314.75，服务运行中" || echo "服务端已更新到 314.75 并运行中, 但中转单元/重启失败 (看上面), 菜单 [13] 选 4 修中转"
    else
        echo "服务未起来，看日志菜单 [9]"
    fi
    show_link
}

do_install_server() {
    load_conf
    local fresh=0 migrating=0 repairing=0
    # 热升级判定材料: 更新前档位 + 更新前单元签名 (同档修复更新才可能 reload)
    local was_profile="$PROFILE" old_unit_sig="" was_version=""
    old_unit_sig=$(unit_run_signature "$SYSTEMD_DIR/tsubasa.service"); was_version=$(bin_version)
    # 旧手动安装被假配置毒化过 (有配置但密码空、旧服务里有密码): 按旧版迁移恢复
    if [ -z "$PASSWORD" ] && extract_legacy; then
        migrating=1
    elif installed || server_configured; then
        repairing=1
        installed || echo "检测到服务端已配置但二进制/单元缺失: 按修复处理, 沿用原密码/端口/链入口, 不重新生成密码"
    elif extract_legacy; then
        migrating=1
    elif [ -f "$CONF" ]; then
        echo "检测到主配置存在但密码为空/配置损坏, 不能当已安装写空密码单元。"
        ask "备份后按新装处理 (生成新密码, 中转配置保留)? (y/N)" "N"
        case "$REPLY" in y|Y) ;; *) echo "已取消, 原配置未动"; return;; esac
        cp "$CONF" "$CONF.fake.bak" 2>/dev/null && echo "旧假配置已备份 $CONF.fake.bak"
        rm -f "$CONF"; FORCE_SAVE_CONF=1; load_conf; fresh=1
    else
        fresh=1
    fi
    if [ "$migrating" = "1" ]; then
        PORT=$(norm_num "$LEGACY_PORT"); PASSWORD="$LEGACY_PASSWORD"; MIGRATED=1
        choose_profile || return
        tx_begin || { die "事务快照失败, 没安装"; return; }
        SAVE_CREATE_CONF=1; save_conf || { tx_rollback; return; }
        echo "检测到旧版安装，沿用旧端口 $PORT 和旧密码，配置已迁移到 $CONF (链入口不强开, 菜单 [13] 可开)"
    elif [ "$repairing" = "1" ]; then
        local old_profile="$PROFILE" old_port="$PORT"
        choose_profile || return
        tx_begin || { die "事务快照失败, 没安装"; return; }
        if [ "$PROFILE" != "$old_profile" ]; then
            # 改档: 先存旧档到旧档快照, 再载目标档快照; 不覆盖目标档快照
            local target="$PROFILE" snap=""
            case "$target" in 301.01) snap="$CONF_301";; 312.25) snap="$CONF_310";; 313.05) snap="$CONF_313";; 313.33) snap="$CONF_31333";; 313.34) snap="$CONF_31334";; 313.43) snap="$CONF_31343";; 313.71) snap="$CONF_31371";; 313.90) snap="$CONF_31390";; 314.03) snap="$CONF_31403";; 314.72) snap="$CONF_31472";; 314.75) snap="$CONF_31475";; esac
            PROFILE="$old_profile"; save_conf || { tx_rollback; return; }
            if [ -n "$snap" ] && [ -f "$snap" ] && conf_syntax_ok "$snap"; then
                cp "$snap" "$CONF" && chmod 600 "$CONF" || { tx_rollback; return; }
                load_conf; PROFILE="$target"
                echo "已载入 $target 档原有配置 (端口 $PORT), 没拿 $old_profile 设置覆盖它"
            else
                load_conf; PROFILE="$target"
                echo "$target 档没有旧快照, 以当前设置为初始"
            fi
            [ "${CARRY_ON:-}" = "1" ] && echo "警告: 链入口代次随服务端档变 $target, 上一级中转须同代"
        fi
        [ "${CARRY_ON:-}" = "1" ] && ensure_carry_password
        SAVE_CREATE_CONF=1; save_conf || { tx_rollback; return; }
        echo "已安装/已配置，将更新二进制并重写单元，沿用端口 $PORT 和原密码 (链入口: $([ "${CARRY_ON:-}" = "1" ] && echo 开 || echo "关, 菜单 [13] 可开"); 中转程序版本 $(middle_profile_detected) 不覆盖)"
    else
        # 新装服务端默认不带链入口: 不问链入口端口、不生成链密码; 要中转菜单13开链入口时再问。
        # 已有中转配置/链密码保留不清空, 残留链入口开关关掉 (端口/密码保留, 菜单13开时沿用)
        choose_profile fresh || return
        while true; do
            ask "服务端端口" "20000"; PORT="$REPLY"
            case "$PORT" in ''|*[!0-9]*) echo "端口无效, 填 1-65535"; continue;; esac
            PORT=$(norm_num "$PORT")
            [ "$PORT" -ge 1 ] && [ "$PORT" -le 65535 ] && break
            echo "端口无效, 填 1-65535"
        done
        choose_port_mode
        SERVER_PROSPECTIVE=1
        while ! relay_conflict_check "$PORT" "$PORTS" "" "" "-"; do
            echo "服务端端口段与已有中转监听重叠, 换个服务端端口"
            ask "服务端端口" "$((PORT+2000))"; PORT="$REPLY"
            case "$PORT" in ''|*[!0-9]*) echo "端口无效, 填 1-65535"; PORT=20000; continue;; esac
            PORT=$(norm_num "$PORT")
            if [ "$PORT" -lt 1 ] || [ $((PORT+PORTS-1)) -gt 65535 ]; then
                echo "端口无效: 服务端段 $PORT-$(seg_end "$PORT" "$PORTS") 超出 1-65535"; PORT=20000; continue
            fi
        done
        CARRY_ON=0
        echo "新装默认不带链入口; 要接中转机, 装完菜单 [13] 选 3 开链入口 (那时再填链入口端口/链密码)"
        PASSWORD=$(gen_password)
        while [ -n "$RELAY_PASSWORD" ] && [ "$PASSWORD" = "$RELAY_PASSWORD" ]; do PASSWORD=$(gen_password); done
        tx_begin || { die "事务快照失败, 没安装"; SERVER_PROSPECTIVE=0; return; }
        SAVE_CREATE_CONF=1; save_conf || { tx_rollback; SERVER_PROSPECTIVE=0; return; }
        echo "已生成随机服务端密码并保存到 $CONF (链入口关, 默认不带链, 菜单 [13] 开链入口)"
        echo "配置已启用 ($PROFILE), 菜单 [4] 可改"
    fi
    install_deps || { die "依赖安装失败"; tx_rollback; SERVER_PROSPECTIVE=0; return; }
    download_bin || { tx_rollback; SERVER_PROSPECTIVE=0; return; }
    load_conf; SAVE_CREATE_CONF=1; save_conf || { tx_rollback; SERVER_PROSPECTIVE=0; return; }
    [ "$(mem_mb)" -lt 256 ] 2>/dev/null && setup_swap
    enable_bbr
    write_service || { tx_rollback; SERVER_PROSPECTIVE=0; return; }
    if ! svc_reload_or_restart "$was_profile" "$old_unit_sig" "$was_version"; then die "服务端重启失败"; tx_rollback; SERVER_PROSPECTIVE=0; return; fi
    local relay_rc=0
    restart_relay_if_on || relay_rc=1
    tx_clear; SERVER_PROSPECTIVE=0
    echo
    if svc_running; then
        [ "$relay_rc" = "0" ] && echo "安装完成，服务运行中" || echo "服务端安装完成并运行中, 但中转单元/重启失败 (看上面), 菜单 [13] 选 4 修中转"
    else
        echo "服务未起来，看日志菜单 [9]"
    fi
    show_link
}


# 只装/更新中转端: 只下中转程序, 不写服务端服务、不启服务端。
# 中转程序按记录版本下载 (默认 314.75, 菜单13可改), 不改本机服务端档位/快照, 不覆盖已有不同版本中转。
# 旧手动安装机先选这里: 不建假配置, 旧密码端口迁移入口保留 (选 [1] 再选 1 迁移)。
do_install_middle() {
    load_conf
    local legacy=0
    if [ ! -f "$CONF" ] && extract_legacy; then legacy=1; fi
    echo "中转程序版本: $(middle_profile_eff) (统一策略: 独立记录, 默认 314.75, 须与下一跳同代; 菜单 [13] 可改版本)"
    tx_begin || { die "事务快照失败, 没装中转端"; return 1; }
    install_deps || { die "依赖安装失败"; tx_rollback; return 1; }
    if ! download_middle_keep_profile; then
        echo "中转端没装成 (看上面报错), 服务端未动"
        tx_rollback; return 1
    fi
    load_conf
    if relay_has_middle; then
        if restart_relay_if_on; then
            echo "中转端已更新, 中转单元已重写并运行 (服务端未动)"
        else
            echo "中转程序已下载, 但单元重写/重启失败, 不报更新成功; 菜单 [13] 选 4 修"
            tx_clear
            [ "$legacy" = "1" ] && echo "提醒: 本机有旧版服务端 (端口 $LEGACY_PORT), 没动它、没建假配置; 要迁移服务端选 [1] 再选 1"
            return 1
        fi
    else
        echo "中转端程序已装好 ($(middle_profile_detected)), 还没开链: 菜单 [13] 中转设置里选中转机填出口组和链密码"
        installed || server_configured || echo "本机没装服务端, 只跑中转; 以后装服务端选 [1] 再选 1 (新装默认不带链, 菜单13开链入口)"
    fi
    tx_clear
    [ "$legacy" = "1" ] && echo "提醒: 本机有旧版服务端 (端口 $LEGACY_PORT), 没动它、没建假配置; 要迁移服务端选 [1] 再选 1, 沿用旧密码端口"
    return 0
}

# 菜单 [1] 安装/更新: 先选装什么, 中转机不用再防误选服务端
do_install() {
    load_conf
    local def=1
    relay_only && def=2
    echo "----- 安装/更新: 本机装什么 -----"
    echo " 1. 服务端 (App 直连本机; 新装默认不带链入口, 要中转菜单13开链入口; 老装已有链入口不强关)"
    echo " 2. 中转端 (中转机: 只装中转程序, 不装服务端; 开链在菜单 [13])"
    echo " 3. 都装 (服务端 + 中转端, 同机共存; 新装默认不带链入口, 菜单13开链入口; 中转程序版本独立不被服务端包覆盖)"
    echo " 0. 返回"
    ask "选择" "$def"
    case "$REPLY" in
        1) do_install_server;;
        2) do_install_middle;;
        3) do_install_server
           if installed; then
               do_install_middle || echo "服务端已装好, 中转端没装成 (看上面); 修好后选 [1] 再选 2 单独装中转"
           else echo "服务端没装成, 中转端先不装; 修好后重选 [1]"; fi;;
        0) return;;
        *) echo "无效选择";;
    esac
}

# ---------- 其他菜单 ----------

do_status() {
    load_conf
    if ! installed && ! server_configured && legacy_installed; then
        echo "已安装（旧版，端口 $LEGACY_PORT），选 [1] 迁移配置，密码端口不变"
        echo "中转程序: $(middle_bin_version) (记录版本 $(middle_profile_eff))"
        relay_status_line
        return
    fi
    if ! installed && ! server_configured; then
        if relay_only || [ -x "$BIN_MIDDLE" ] || relay_has_middle; then
            echo "只装了中转, 没装服务端 (装服务端选 [1] 再选 1, 新装默认不带链, 菜单13开链入口)"
            echo "中转程序: $(middle_bin_version) (记录版本 $(middle_profile_eff), 须与下一跳同代)"
            echo "中转: $(relay_disp)"
            relay_status_line
        else
            echo "未安装"
            [ -f "$RELAY_CONF" ] && { echo "有中转残留配置:"; relay_status_line; }
        fi
        return
    fi
    if server_broken; then
        echo "服务端已配置但二进制/单元缺失 (待修复): 选 [1] 再选 1 修复, 沿用原密码/端口/链入口, 不重新生成密码"
    fi
    echo "版本配置: $PROFILE  服务端二进制: $(bin_version)  端口: $PORT$([ "$PORT_INVALID" = "1" ] && echo " (旧配置端口无效: $PORT_RAW, 菜单 [7] 改)")"
    echo "中转程序: $(middle_bin_version) (记录版本 $(middle_profile_eff), 独立于服务端档, 须与下一跳同代)"
    warn_old_profile_security
    [ "$STREAMS" = "1" ] && echo "Streams: 开 (TCP 走 streams 条带修复, 须 App 核心同代)" || echo "Streams: 关 (datagrams 包模式, TCP 进 FEC)"
    echo "多端口: $PORTS 个 (UDP $PORT-$(seg_end "$PORT" "$PORTS"))  max-rate: ${MAXRATE:-不限}  look伪装: $([ -n "$LOOK" ] && echo "开 $LOOK ${LOOKSITE:-自动选站}" || echo "关")  端口跳跃时间(链接): $(hop_disp)"
    [ -n "$LOOK" ] && warn_look_site "$LOOKSITE"
    echo "中转: $(relay_disp)"
    echo "客户端互通: $(onoff "$CLIENT2CLIENT")  tail-repair: $(onoff "$TAILREPAIR")  fec: $(onoff "$FEC")  obfs: $(obfs_eff)  cc: $(onoff "$CC")  idle: ${IDLE:-官方2m}"
    echo "firewall: $(onoff "$FIREWALL")$([ "$FIREWALL" = "0" ] && case "$PROFILE" in 313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) ;; *) echo " (旧档不传 -firewall=false, 切回313生效)";; esac)  hello=browser链接: $(onoff "$HELLO")$([ "$PROFILE" != "313.05" ] && [ "$PROFILE" != "313.33" ] && [ "$PROFILE" != "313.34" ] && [ "$PROFILE" != "313.43" ] && [ "$PROFILE" != "313.71" ] && [ "$PROFILE" != "313.90" ] && [ "$PROFILE" != "314.03" ] && [ "$PROFILE" != "314.72" ] && [ "$PROFILE" != "314.75" ] && echo " (旧档链接不写, 切到313后按开关写)")  (菜单 [4] 选 11/12 改)"
    echo "详细日志 -v: $(onoff "$VERBOSE") (菜单 [9] 选 3 改; 开时日志打握手/session/监听详情, 查完建议关)"
    case "$PROFILE" in 313.05|313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) is_systemd && echo "热升级: 已是313时菜单 [2] 更新优先 reload 不断连换新二进制, 判活失败自动回退重启";; esac
    echo "中转 FEC: $(onoff "$(relay_fec_eff)")$([ -z "${RELAY_FEC:-}" ] && echo "(跟随服务端)")  中转 CC: $(onoff "$(relay_cc_eff)")$([ -z "${RELAY_CC:-}" ] && echo "(跟随服务端)")  中转 firewall: $(onoff "$(relay_firewall_eff)")$([ -z "${RELAY_FIREWALL:-}" ] && echo "(跟随服务端)") (菜单 [13] 可单独改)"
    [ "$CLIENT2CLIENT" = "1" ] && echo "风险提示: 客户端互通已开启, 连入同一服务器的设备可互相访问, 请勿分享节点, 以免被他人利用; 不用时请关闭"
    case "$PROFILE" in 313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) [ "$CLIENT2CLIENT" = "1" ] && echo "提醒: 313.33 起客户端须 let-in=true 才允许别人连入 (App 高级TOML), 不填默认不放行连入";; esac
    if is_systemd && [ -f "$SYSTEMD_DIR/tsubasa.service" ]; then
        systemctl --no-pager -l status tsubasa 2>/dev/null | head -n 5
    elif is_alpine && [ -f "$INITD_DIR/tsubasa" ]; then
        rc-service tsubasa status
    else
        echo "服务端单元: 缺失 (选 [1] 修复)"
    fi
    local pid; pid=$(tun_pid)
    if svc_running; then
        echo "服务端进程: 运行中${pid:+ pid=$pid}"
    elif [ -n "$(pgrep -f "^$BIN -mode" 2>/dev/null | head -n1)" ]; then
        echo "服务端进程: 单元未运行, 但有旧进程残留 (不算已开; 菜单 [8] 重启或 [10] 卸载清理)"
    else
        echo "服务端进程: 未运行"
    fi
    if relay_has_middle; then
        middle_running && echo "中转进程: 运行中" || echo "中转进程: 配置开但未运行 (菜单 [13] 选 4 应用/重启, 日志菜单 [9])"
    fi
    show_link
}

do_change_password() {
    server_configured || { echo "未安装，先选 [1]"; return; }
    load_conf
    ask "新密码（回车随机生成）" ""
    if [ -n "$REPLY" ]; then PASSWORD="$REPLY"; else PASSWORD=$(gen_password); fi
    if [ "${CARRY_ON:-}" = "1" ] && [ "$PASSWORD" = "$RELAY_PASSWORD" ]; then
        die "服务端密码不能与链密码相同, 没改"; return
    fi
    save_conf || return
    if write_service && svc_restart_wait; then echo "密码已更换 (服务端重启会断一下, 客户端自动重连)，App 里同步改"
    else echo "密码已保存但单元/重启失败, 服务端可能还在用旧密码; 看日志 [9], 修好后菜单 [8] 重启"; return; fi
    show_link
}

do_change_port() {
    server_configured || { echo "未安装，先选 [1]"; return; }
    load_conf
    ask "新端口" "$PORT"
    case "$REPLY" in ''|*[!0-9]*) die "端口无效, 填 1-65535"; return;; esac
    REPLY=$(norm_num "$REPLY")
    if [ "$REPLY" -lt 1 ] || [ $((REPLY+PORTS-1)) -gt 65535 ]; then
        die "端口无效: 服务端段 $REPLY-$(seg_end "$REPLY" "$PORTS") 超出 1-65535"; return
    fi
    relay_conflict_check "$REPLY" "$PORTS" || { echo "没改端口: 先改中转监听/链入口端口, 或换个服务端端口"; return; }
    PORT="$REPLY"; PORT_INVALID=0; PORT_RAW="$PORT"
    save_conf || return
    if write_service && svc_restart_wait; then echo "端口已更换 (服务端重启会断一下)，多端口范围随之变为 $PORT-$(seg_end "$PORT" "$PORTS")，安全组只放行 UDP 范围 "
    else echo "端口已保存但单元/重启失败; 看日志 [9], 修好后菜单 [8] 重启"; return; fi
    show_link
}

do_toggle_streams() {
    server_configured || { echo "未安装，先选 [1]"; return; }
    load_conf
    if [ "$STREAMS" = "1" ]; then STREAMS=0; else STREAMS=1; fi
    save_conf || return
    if ! write_service || ! svc_restart_wait; then echo "Streams 设置已保存但单元/重启失败, 还没生效; 看日志 [9]"; return; fi
    echo "(服务端重启会断一下, 客户端自动重连)"
    if [ "$STREAMS" = "1" ]; then
        echo "Streams 已开: TCP 走 streams 条带修复，App 节点开关须同步开、核心须同为 300 代 (异代核心连不上)"
    else
        echo "Streams 已关: datagrams 包模式 TCP 进 FEC 一起补偿，App 节点开关须同步关"
    fi
    show_link
}

apply_settings() { # apply_settings [middle-follow]  middle-follow=服务端成功后中转跟随项一并同步重启中转 (firewall 用)
    # 菜单4只动服务端: 中转监听坏/重叠不误杀服务端设置, 链入口无效只撤链入口保服务端并明说;
    # 中转实例本身不重启, 但伪装改了须各端同步。
    save_conf || { echo "设置保存失败, 没应用"; return; }
    if relay_has_middle || relay_has_exit; then
        echo "提醒: 中转/链入口开着, 伪装改了须中转机与落地机同步改, 不一致连不上; 本次不重启中转实例"
    fi
    if relay_conflict_check "$PORT" "$PORTS" "-" "-" "-"; then
        if write_service && svc_restart_wait; then
            [ "$CARRY_OMITTED" = "1" ] && echo "服务端设置已生效并运行中, 但链入口因配置无效本次没带上 (菜单 [13] 修链入口后选 4); 中转实例未重启" \
                || echo "已生效, 运行中 (服务端重启会断一下; 中转实例未重启)"
            if [ "${1:-}" = "middle-follow" ] && relay_has_middle && [ -z "${RELAY_FIREWALL:-}" ]; then
                echo "中转 firewall 跟随服务端, 一并重写中转单元并重启中转..."
                restart_relay_if_on || echo "中转 firewall 没同步生效 (看上面), 菜单 [13] 选 4 重试"
            fi
        else
            echo "设置已保存, 但服务端单元/重启失败, 还没生效; 看日志 [9] (中转实例未动)"
        fi
    else
        echo "设置已保存, 但服务端端口段无效, 服务端没重启; 先改端口 (换端口 [7])"
    fi
    show_link
}

do_toggle_port_mode() {
    server_configured || { echo "未安装，先选 [1] 安装/更新"; return; }
    load_conf
    local _old_profile="$PROFILE"
    if [ "$PORTS" = "1" ]; then
        while true; do
            ask "多端口数量 (2-64, 回车用上次 $LAST_PORTS 个, 例如 16 就是 UDP $PORT-$((PORT+15)))" "$LAST_PORTS"
            case "$REPLY" in ''|*[!0-9]*) echo "数量无效, 填 2-64"; continue;; esac
            REPLY=$(norm_num "$REPLY")
            if [ "$REPLY" -lt 2 ] || [ "$REPLY" -gt 64 ] || [ $((PORT+REPLY-1)) -gt 65535 ]; then
                echo "数量无效: 2-64, 且 $PORT+数量-1 不能超过 65535"; continue
            fi
            if ! relay_conflict_check "$PORT" "$REPLY"; then
                echo "没切多端口: 先改中转监听/链入口端口, 或选小一点的数量"; continue
            fi
            PORTS="$REPLY"; LAST_PORTS="$PORTS"; break
        done
        echo "已切多端口$PORTS 个: 内核 $PROFILE, UDP $PORT-$(seg_end "$PORT" "$PORTS") , 端口跳跃保持 $(hop_disp)"
        echo "安全组放行 UDP $PORT-$(seg_end "$PORT" "$PORTS") "
    else
        LAST_PORTS="$PORTS"
        PORTS=1
        echo "已切单端口: 内核 $PROFILE, 只用端口 $PORT (UDP), 端口跳跃保持 $(hop_disp), 上次多端口 $LAST_PORTS 个已记住"
        echo "安全组只放行 UDP+TCP $PORT"
    fi
    apply_settings
}

do_settings_menu() {
    server_configured || { echo "未安装，先选 [1]"; return; }
    while true; do
        load_conf
        echo
        echo "----- 功能设置 (服务端) -----"
        echo " 1. 多端口范围 (当前 $PORT-$(seg_end "$PORT" "$PORTS"), 可改任意范围, 例如 30000-30007 或单个 30000, 最多64个; 首端口为主端口, 安全组放行 UDP 范围 + TCP 首端口)"
        echo " 2. max-rate 限速 (当前 ${MAXRATE:-不限}, 如 100M, off=不限/清空)"
        echo " 3. look QUIC伪装 (当前 $([ -n "$LOOK" ] && echo "开 $LOOK ${LOOKSITE:-自动选站}" || echo "关"), 已填站点固定不变不随机换, 菜单3填auto清空或一键更新到314.75改auto才启用自动选/被拦换名换端口, 新装默认留空自动选, off关, 与 obfs 不共用, 须 App 同开 look)"
        echo " 4. 端口跳跃时间 (当前 $(hop_disp), 默认开10m, 客户端功能经链接下发, off=关)"
        echo " 5. tail-repair 尾修补 (当前 $(onoff "$TAILREPAIR"), 官方默认开)"
        echo " 6. FEC (当前 $(onoff "$FEC"))"
        echo " 7. obfs (当前 $(obfs_eff))"
        echo " 8. cc Copa (当前 $(onoff "$CC"))"
        echo " 9. idle 空闲断开 (当前 ${IDLE:-官方2m}, 如 5m, off=官方/清空)"
        echo " 10. 客户端互通 (当前 $(onoff "$CLIENT2CLIENT"), 同一服务器的客户端互通; 313.33 起客户端还须 let-in=true 才允许连入, App 高级TOML填)"
        echo " 11. firewall 官方防火墙 (当前 $(onoff "$FIREWALL"), 官方默认开; 关只在313.05/313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75传 -firewall=false, 旧档不传防旧二进制不认参数; 中转默认跟随此开关, 菜单13选9可单独改)"
        echo " 12. hello=browser 链接标识 (当前 $(onoff "$HELLO"), 默认开; 仅313.05/313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75生成的链接写, 告诉客户端服务端较新, 旧档链接不写; 只改链接不重启服务端)"
        echo " 0. 返回"
        ask "选择" "0"
        case "$REPLY" in
            1) ask "多端口范围 可改任意范围, 例如 30000-30007 (单个端口只填一个数, 例如 30000)" "$PORT-$(seg_end "$PORT" "$PORTS")"
               case "$REPLY" in
                   *-*) _lo=${REPLY%%-*}; _hi=${REPLY##*-};;
                   *) _lo=$REPLY; _hi=$REPLY;;
               esac
               case "$_lo" in ''|*[!0-9]*) die "范围无效, 如 20000-20007"; continue;; esac
               case "$_hi" in ''|*[!0-9]*) die "范围无效, 如 20000-20007"; continue;; esac
               _lo=$(norm_num "$_lo"); _hi=$(norm_num "$_hi")
               if [ "$_lo" -lt 1 ] || [ "$_hi" -gt 65535 ] || [ "$_hi" -lt "$_lo" ] || [ $((_hi-_lo+1)) -gt 64 ]; then
                   die "范围无效: 起<=止, 1-65535, 最多64个"; continue
               fi
               relay_conflict_check "$_lo" $((_hi-_lo+1)) || { echo "没改范围: 先改中转监听/链入口端口, 或换个不重叠的范围"; continue; }
               PORT="$_lo"; PORT_INVALID=0; PORT_RAW="$PORT"; PORTS=$((_hi-_lo+1)); PORTS_INVALID=0; PORTS_RAW="$PORTS"; [ "$PORTS" -gt 1 ] && LAST_PORTS="$PORTS"
               echo "多端口已设 $PORT-$(seg_end "$PORT" "$PORTS") (共 $PORTS 个, 首端口 $PORT 为主端口/链接端口)"
               apply_settings;;
            2) ask "max-rate 如 100M (off=不限/清空, 回车保持)" "${MAXRATE:-off}"
               case "$REPLY" in off|0) MAXRATE=""; echo "max-rate 已清空 (不限)";;
                   *) if [[ "$REPLY" =~ ^[0-9]+[kMG]?$ ]]; then MAXRATE="$REPLY"; else die "格式无效, 如 100M 或 off"; continue; fi;; esac
               apply_settings;;
            3) ask "look-site 真站点 host:port (已填=固定不随机换; auto=清空启用自动选[313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75], off=关, 回车保持)" "${LOOKSITE:-auto}"
               case "$REPLY" in
                   off|0) LOOK=""; OBFS=1; echo "look 已关, obfs 已自动开 (站点已记住, 不共用)";;
                   auto) LOOK=quic; LOOKSITE=""; OBFS=0; echo "look 已开, 站点留空自动选 (313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75 服务端被拦自动换名换端口; 旧档服务端请填站点), obfs 已自动关";;
                   *) if valid_host_port "$REPLY"; then
                          LOOK=quic; LOOKSITE="${REPLY%:*}:$(norm_num "${REPLY##*:}")"; OBFS=0; echo "look 已开 $LOOKSITE, obfs 已自动关 (不共用)"; warn_look_site "$LOOKSITE"
                      else die "look 站点须 host:port, 主机名/IP + 端口 1-65535 (如 www.bing.com:443) 或 off"; continue; fi;;
               esac; apply_settings;;
            4) ask "端口跳跃时间 如 10m (off=关)" "$(hop_disp | sed 's/^关$/off/')"
               case "$REPLY" in off|0) HOP=off;; *) if [[ "$REPLY" =~ ^[0-9]+[smh]$ ]]; then HOP="$REPLY"; else die "格式无效, 如 10m 或 off"; continue; fi;; esac
               apply_settings;;
            5) [ "$TAILREPAIR" = "1" ] && TAILREPAIR=0 || TAILREPAIR=1; apply_settings;;
            6) [ "$FEC" = "1" ] && FEC=0 || FEC=1; apply_settings;;
            7) if [ -z "$LOOK" ] && [ "$OBFS" = "1" ]; then OBFS=0; LOOK=quic; case "$PROFILE" in 313.33|313.34|313.43|313.71|313.90|314.03|314.72|314.75) ;; *) LOOKSITE=${LOOKSITE:-www.bing.com:443};; esac; echo "obfs 已关, look 已自动开 ${LOOKSITE:-自动选站} (不共用)"
               else OBFS=1; if [ -n "$LOOK" ]; then LOOK=""; echo "obfs 已开, look 已自动关 (站点已记住, 不共用)"; else echo "obfs 已开"; fi; fi
               apply_settings;;
            8) [ "$CC" = "1" ] && CC=0 || CC=1; apply_settings;;
            9) ask "idle 如 5m (off=官方/清空, 回车保持)" "${IDLE:-off}"
               case "$REPLY" in off|0) IDLE=""; echo "idle 已清空 (官方默认)";;
                   *) if [[ "$REPLY" =~ ^[0-9]+[smh]$ ]]; then IDLE="$REPLY"; else die "格式无效, 如 5m 或 off"; continue; fi;; esac
               apply_settings;;
            10) [ "$CLIENT2CLIENT" = "1" ] && CLIENT2CLIENT=0 || CLIENT2CLIENT=1; echo "客户端互通已$(onoff "$CLIENT2CLIENT")"; [ "$CLIENT2CLIENT" = "1" ] && echo "313.33 起: 客户端须 let-in=true 才允许别人连入 (App 高级TOML), 不填默认不放行连入"; [ "$CLIENT2CLIENT" = "1" ] && echo "风险提示: 连入同一服务器的设备可互相访问, 请勿分享节点, 以免被他人利用; 不用时请关闭"; apply_settings;;
            11) [ "$FIREWALL" = "1" ] && FIREWALL=0 || FIREWALL=1
               echo "firewall 已$(onoff "$FIREWALL"): $([ "$FIREWALL" = "0" ] && echo "313.05/313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75 传 -firewall=false 关官方防火墙, 旧档不传 (切回313自动生效)" || echo "官方默认开, 不传参数"); 中转跟随此开关时一并同步, 菜单13单独设过的中转不动"
               apply_settings middle-follow;;
            12) [ "$HELLO" = "1" ] && HELLO=0 || HELLO=1
               save_conf || { echo "hello 设置保存失败, 没改"; continue; }
               echo "hello=browser 链接标识已$(onoff "$HELLO"): 仅313.05/313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75生成的链接写 (当前档 $PROFILE$([ "$PROFILE" != "313.05" ] && [ "$PROFILE" != "313.33" ] && [ "$PROFILE" != "313.34" ] && [ "$PROFILE" != "313.43" ] && [ "$PROFILE" != "313.71" ] && [ "$PROFILE" != "313.90" ] && [ "$PROFILE" != "314.03" ] && [ "$PROFILE" != "314.72" ] && [ "$PROFILE" != "314.75" ] && echo ", 当前旧档链接不写, 切到313后按此开关写")); 只改链接不用重启服务端, 重新复制下面链接导入"
               show_link;;
            0) return;;
            *) echo "无效选择";;
        esac
    done
}

# ---------- 中转 (可选项) ----------
# 官方加密链一条链: 中转机跑官方 tsubasa-middle 转给下一跳; 服务端默认
# 链入口 (-carry-listen, 只收 UDP) 接中转机, 直连并存; 新装默认不带链, 菜单13开链入口。
# 没有单独的落地机选项: 装了服务端就有链入口开关。老装已有链入口不强关。
# 出口组多个地址 = 官方 -next 故障转移 (当前静默才切下一个, 不分流)。
# 链密码整条链同一个: 中转机、落地机、App 都填同一个; 连接密钥是落地
# 服务端密码, 链密码不能与服务端密码相同。伪装中转机与落地机须一致。
# 三段端口 (服务端/中转监听/链入口) 不能重叠, 撞了拦下提示改端口。
# 中转/链入口配置独立存 relay-config, 不随内核档快照分裂。
# 测试功能, 未真机验证。

relay_normalize_mode() {
    case "$RELAY_MODE" in
        exit) CARRY_ON=1; RELAY_MODE=none;;
        both) CARRY_ON=1; RELAY_MODE=middle;;
        chains) RELAY_MODE=middle;;
        forward) RELAY_MODE=none; RELAY_LEGACY_FORWARD=1;;
        middle|none) ;;
        *) RELAY_CONF_CORRUPT=1; RELAY_MODE=none
           [ -n "${RELAY_CORRUPT_WARNED:-}" ] || { echo "警告: 中转配置模式值无效, 按损坏处理: 原文件和现行中转单元保留不删不覆盖, 菜单13重设前先备份" >&2; RELAY_CORRUPT_WARNED=1; };;
    esac
    case "${CARRY_ON:-}" in 1) CARRY_ON=1;; *) CARRY_ON=0;; esac
}
relay_has_middle() { [ "$RELAY_MODE" = "middle" ]; }
relay_has_exit() { [ "${CARRY_ON:-0}" = "1" ]; }
# 中转传输分两段分别设置:
# 监听传输 (接 App/上一跳) 官方 -transport udp|faketcp|auto (auto=双听);
# 上行传输 (去下一跳) 官方 -up-transport follow|udp|faketcp|auto,
# follow=不传参数按官方默认跟随监听 (udp->udp, faketcp->faketcp, auto->udp)。
# 链入口官方写死只收 UDP: 上行须 UDP 才能直达, faketcp/auto 上行连不上落地入口。
relay_transport() { case "${RELAY_TRANSPORT:-udp}" in faketcp|auto) echo "$RELAY_TRANSPORT";; *) echo udp;; esac; }
relay_up_setting() { case "${RELAY_UP_TRANSPORT:-follow}" in udp|faketcp|auto) echo "$RELAY_UP_TRANSPORT";; *) echo follow;; esac; }
relay_up_transport() { case "$(relay_up_setting)" in follow) case "$(relay_transport)" in faketcp) echo faketcp;; *) echo udp;; esac;; *) relay_up_setting;; esac; }
relay_up_disp() { if [ "$(relay_up_setting)" = "follow" ]; then echo "跟随监听($(relay_up_transport))"; else echo "$(relay_up_setting)"; fi; }
relay_sg_proto() { case "$1" in faketcp) echo "TCP";; auto) echo "TCP+UDP";; *) echo "UDP";; esac; } # 安全组不过开: faketcp只TCP, auto双听才TCP+UDP
relay_disg_eff() { if [ "$(relay_transport)" != "udp" ] || [ "$(relay_up_transport)" != "udp" ]; then echo "obfs(非UDP强制,原伪装配置保留)"; else echo "${RELAY_DISG:-obfs}"; fi; }
server_disg_disp() {
    if [ -n "$LOOK" ]; then echo "look:${LOOKSITE:-自动选站}"
    elif [ "$OBFS" = "1" ]; then echo "obfs"
    else echo "无伪装"; fi
}
ranges_overlap() { [ "$(norm_num "$1")" -le "$(norm_num "$4")" ] && [ "$(norm_num "$3")" -le "$(norm_num "$2")" ]; } # lo1 hi1 lo2 hi2 十进制

# 端口段校验: 首端口 1-65535, 数量 >=1 且 <=64, 段尾不超 65535。
# 无效值一律拦截报错, 不当空段跳过。valid_segment 首端口 数量 名称
valid_segment() { # valid_segment 首端口 数量 名称  十进制解析, 前导零不按八进制
    if ! is_num "${1:-}" || ! is_num "${2:-}" || [ "${#1}" -gt 6 ] || [ "${#2}" -gt 3 ]; then
        echo "端口无效: $3 首端口/数量没填对 (首端口 1-65535, 数量 1-64)"
        return 1
    fi
    local lo=$((10#$1)) cnt=$((10#$2))
    if [ "$lo" -lt 1 ] || [ "$lo" -gt 65535 ] || [ "$cnt" -lt 1 ] || [ "$cnt" -gt 64 ] || [ $((lo+cnt-1)) -gt 65535 ]; then
        echo "端口无效: $3 $lo-$((lo+cnt-1)) (共 $cnt 个) 超出 1-65535 或数量不对 (1-64)"
        return 1
    fi
    return 0
}

# 三段端口校验+重叠校验: 服务端 vs 中转监听 vs 链入口。
# relay_conflict_check [服务端首端口 数量] [中转首端口 数量] [链入口首端口]
# 不传的段用当前配置 (中转/链入口只在开着时查; 传了就查, 设置中途预检)。
# 三段端口校验+重叠校验。传 "-" 表示该段不存在/不查;
# 不传服务端段且本机没装服务端 (也没在装) 时, 不拿默认 20000-20007 幻影段占位,
# 只装中转的监听可以选 20000, 报错也不会让改不存在的服务端。
# relay_conflict_check [服务端首端口|- 数量] [中转首端口|-|空 数量] [链入口首端口|-]
relay_conflict_check() {
    local check_server=1 slo scount shi=""
    if [ "${1:-}" = "-" ]; then
        check_server=0; slo=""; scount="${2:-$PORTS}"
    elif [ -n "${1:-}" ]; then
        slo="$1"; scount="${2:-$PORTS}"
    elif installed || server_configured || [ "$SERVER_PROSPECTIVE" = "1" ]; then
        slo="$PORT"; scount="$PORTS"
    else
        check_server=0; slo=""; scount="$PORTS"
    fi
    if [ "$check_server" = "1" ]; then
        valid_segment "$slo" "$scount" "服务端" || return 1
        slo=$(norm_num "$slo"); scount=$(norm_num "$scount"); shi=$((slo+scount-1))
    fi
    local check_mid=0 mlo="" mcount=""
    if [ "${3:-}" = "-" ]; then check_mid=0
    elif [ -n "${3:-}" ]; then check_mid=1; mlo="$3"; mcount="${4:-}"
    elif relay_has_middle; then check_mid=1; mlo="${RELAY_PORT:-}"; mcount="${RELAY_COUNT:-}"; fi
    local check_carry=0 clo=""
    if [ "${5:-}" = "-" ]; then check_carry=0
    elif [ -n "${5:-}" ]; then check_carry=1; clo="$5"
    elif relay_has_exit && { installed || server_configured || [ "$SERVER_PROSPECTIVE" = "1" ]; }; then
        check_carry=1; clo="${RELAY_CARRY_PORT:-}"
    fi
    local mhi="" chi="" bad=0 carry_count="$scount"
    is_num "$carry_count" || carry_count=8
    if [ "$check_mid" = "1" ]; then
        valid_segment "$mlo" "$mcount" "中转监听" || return 1
        mlo=$(norm_num "$mlo"); mcount=$(norm_num "$mcount"); mhi=$((mlo+mcount-1))
    fi
    if [ "$check_carry" = "1" ]; then
        valid_segment "$clo" "$carry_count" "链入口" || return 1
        clo=$(norm_num "$clo"); chi=$((clo+$(norm_num "$carry_count")-1))
    fi
    if [ "$check_server" = "1" ] && [ "$check_mid" = "1" ] && ranges_overlap "$mlo" "$mhi" "$slo" "$shi"; then
        echo "端口重叠: 中转监听 $mlo-$mhi 与服务端 $slo-$shi 撞了, 改中转监听端口 (菜单13) 或服务端端口 (菜单7)"
        bad=1
    fi
    if [ "$check_server" = "1" ] && [ "$check_carry" = "1" ] && ranges_overlap "$clo" "$chi" "$slo" "$shi"; then
        echo "端口重叠: 链入口 $clo-$chi 与服务端 $slo-$shi 撞了, 改链入口端口 (菜单13) 或服务端端口 (菜单7)"
        bad=1
    fi
    if [ "$check_mid" = "1" ] && [ "$check_carry" = "1" ] && ranges_overlap "$mlo" "$mhi" "$clo" "$chi"; then
        echo "端口重叠: 中转监听 $mlo-$mhi 与链入口 $clo-$chi 撞了, 改其中一个端口 (菜单13)"
        bad=1
    fi
    [ "$bad" = "0" ]
}

# 给中转监听挑个不重叠的默认端口: 已填且合法不撞就用已填, 否则服务端+2000 起跳
suggest_middle_port() { # suggest_middle_port 数量
    local count="$(norm_num "${1:-8}")" cand="${RELAY_PORT:-}" base
    is_num "$count" || count=8
    if installed || server_configured || [ "$SERVER_PROSPECTIVE" = "1" ]; then base="$PORT"; else base=20000; fi
    if is_num "$cand" && relay_conflict_check >/dev/null 2>&1; then :; fi
    if is_num "$cand"; then
        if installed || server_configured || [ "$SERVER_PROSPECTIVE" = "1" ]; then
            relay_conflict_check "$PORT" "$PORTS" "$cand" "$count" >/dev/null 2>&1 && { norm_num "$cand"; return; }
        else
            relay_conflict_check "-" "$PORTS" "$cand" "$count" "-" >/dev/null 2>&1 && { norm_num "$cand"; return; }
        fi
    fi
    cand=$((base+2000))
    if ! installed && ! server_configured && [ "$SERVER_PROSPECTIVE" != "1" ]; then cand=20000; fi
    while [ $((cand+count-1)) -le 65535 ]; do
        if installed || server_configured || [ "$SERVER_PROSPECTIVE" = "1" ]; then
            relay_conflict_check "$PORT" "$PORTS" "$cand" "$count" >/dev/null 2>&1 && { echo "$cand"; return; }
        else
            relay_conflict_check "-" "$PORTS" "$cand" "$count" "-" >/dev/null 2>&1 && { echo "$cand"; return; }
        fi
        cand=$((cand+1000))
    done
    echo $((base+2000))
}

# 给链入口挑个不重叠的默认端口: 已填且合法不撞就用已填, 否则服务端+1000 起跳
suggest_carry_port() {
    local cand="${RELAY_CARRY_PORT:-}"
    if is_num "$cand" && relay_conflict_check "$PORT" "$PORTS" "" "" "$cand" >/dev/null 2>&1; then
        echo "$cand"; return
    fi
    cand=$((PORT+1000))
    while [ $((cand+PORTS-1)) -le 65535 ]; do
        relay_conflict_check "$PORT" "$PORTS" "" "" "$cand" >/dev/null 2>&1 && { echo "$cand"; return; }
        cand=$((cand+1000))
    done
    cand=10000
    while [ $((cand+PORTS-1)) -le 65535 ]; do
        relay_conflict_check "$PORT" "$PORTS" "" "" "$cand" >/dev/null 2>&1 && { echo "$cand"; return; }
        cand=$((cand+1000))
    done
    echo $((PORT+1000))
}

relay_disp() {
    # 配置开不等于运行中: 分开说
    local mid="" carry=""
    if relay_has_middle; then
        middle_running && mid="中转机配置开·运行中" || mid="中转机配置开·未运行"
    fi
    if relay_has_exit; then
        if installed && svc_running; then carry="链入口配置开·服务端运行中"
        elif server_configured; then carry="链入口配置开·服务端未运行"
        else carry="链入口残留配置 (本机没装服务端, 未生效)"; fi
    fi
    if [ -n "$mid" ] && [ -n "$carry" ]; then echo "$mid + $carry (测试功能, 未真机验证)"
    elif [ -n "$mid" ]; then echo "$mid (一条链, 出口组故障转移; 测试功能, 未真机验证)"
    elif [ -n "$carry" ]; then echo "$carry (测试功能, 未真机验证)"
    elif [ -n "$RELAY_NEXT" ] || [ -n "$RELAY_CARRY_PORT" ]; then echo "关 (中转/链入口配置保留, 菜单13可重开)"
    else echo "关"; fi
}

relay_status_line() {
    if relay_has_middle; then
        if valid_segment "${RELAY_PORT:-}" "${RELAY_COUNT:-}" "中转监听" >/dev/null 2>&1; then
            echo " 中转链 本机 $RELAY_PORT-$(seg_end "$RELAY_PORT" "$RELAY_COUNT") 出口组 $RELAY_NEXT (官方故障转移, 当前出口以官方日志为准)"
            echo "  中转程序版本 $(middle_profile_detected) (记录 $(middle_profile_eff)); 监听传输 $(relay_transport) (接App), 上行传输 $(relay_up_disp) (去下一跳)$([ "$(relay_up_setting)" = "follow" ] && echo "; 跟随=不传 -up-transport 参数, 按官方默认跟随监听")"
            echo "  伪装 $(relay_disg_eff) (配置 ${RELAY_DISG:-obfs}); FEC $(onoff "$(relay_fec_eff)") CC $(onoff "$(relay_cc_eff)") firewall $(onoff "$(relay_firewall_eff)")$([ -z "${RELAY_FIREWALL:-}" ] && echo "(跟随服务端)")"
            echo "  App 填法: 服务器填本机IP, 端口 $RELAY_PORT, 连接密钥填落地服务端密码, 中转链密码填链密码, 传输填 $(relay_transport), 伪装填 $(relay_disg_eff) (须与落地一致)"
            case "$(relay_transport)" in faketcp|auto)
                echo "  提醒: 客户端/上级中转端选 faketcp 时，客户端或者上级中转端必须有root权限 (Android 未 root 选不了 faketcp, 只能 UDP)";; esac
            [ "$(relay_up_transport)" != "udp" ] && echo "  提醒: 上行 $(relay_up_transport) 连不上落地链入口 (入口只收 UDP); 直达落地请把上行传输改 UDP 或跟随(UDP/auto监听), faketcp/auto 上行只适合下一跳也是中转机"
            echo "  安全组只放行本机 $(relay_sg_proto "$(relay_transport)") $RELAY_PORT-$(seg_end "$RELAY_PORT" "$RELAY_COUNT") (不要多放)"
        else
            echo " 中转链端口无效 (首端口 ${RELAY_PORT:-空} 数量 ${RELAY_COUNT:-空}), 菜单 [13] 选 2 重设"
        fi
    fi
    if relay_has_exit && ! server_configured; then
        echo " 链入口: 残留配置 (本机没装服务端, 未生效; 不显示填法。装服务端选 [1] 再选 1 后才生效, 残留端口/链密码保留)"
    elif relay_has_exit; then
        if valid_segment "${RELAY_CARRY_PORT:-}" "$PORTS" "链入口" >/dev/null 2>&1; then
            echo " 链入口: 配置开 UDP $RELAY_CARRY_PORT-$(seg_end "$RELAY_CARRY_PORT" "$PORTS")$([ "$(svc_running && echo x)" = "x" ] && echo "·服务端运行中" || echo "·服务端未运行")"
            echo " 链密码: $RELAY_PASSWORD"
            echo "  填法: 中转机出口组填 ${SHOW_LINK_IP:-本机IP}:$RELAY_CARRY_PORT (上行传输须 UDP, 入口只收 UDP), App 填中转机IP+链密码+传输/伪装 (伪装 $(server_disg_disp)); 链密码整条链同一个 (中转机/落地机/App 同填), 连接密钥是落地服务端密码"
            echo "  安全组只放中转机 IP 的 UDP $RELAY_CARRY_PORT-$(seg_end "$RELAY_CARRY_PORT" "$PORTS"), 不要对全网放行"
        else
            echo " 链入口: 配置开但端口无效 (首端口 ${RELAY_CARRY_PORT:-空}), 菜单 [13] 选 3 重设"
        fi
    elif server_configured; then
        echo " 链入口: 关 (默认不带链; 开链入口在菜单 [13] 选 3, 那时再填端口/链密码; 直连照常, 开/关时服务端重启会断一下)"
        if is_num "$RELAY_CARRY_PORT"; then
            echo "  保留配置 UDP $RELAY_CARRY_PORT-$(seg_end "$RELAY_CARRY_PORT" "$PORTS"), 重开沿用原端口和链密码"
        elif [ -n "$RELAY_CARRY_PORT" ]; then
            echo "  保留配置端口无效 ($RELAY_CARRY_PORT), 重开时重设"
        fi
    else
        echo " 链入口: 关 (本机没装服务端; 选 [1] 装服务端, 新装默认不带链, 菜单13开链入口)"
    fi
    [ "${RELAY_DROPPED:-0}" -gt 0 ] 2>/dev/null && \
        echo " 提醒: 旧多链配置只保留第一条, 其余 $RELAY_DROPPED 条已去掉 (原文件备份 relay-chains.multi.bak)"
    return 0
}

# stop/disable 是清理动作, 单元不存在也算过; enable/start/restart 失败必须报出来,
# 不许吞错误假报中转已开。非 systemd/OpenRC 明说不支持。
relay_svc() { # relay_svc 单元名 start|stop|restart|enable|disable
    if is_systemd; then
        case "$2" in
            stop|disable) systemctl "$2" "$1" >/dev/null 2>&1; return 0;;
            *) systemctl "$2" "$1";;
        esac
    elif is_alpine; then
        case "$2" in
            enable) rc-update add "$1" default;;
            disable) rc-update del "$1" default >/dev/null 2>&1; return 0;;
            stop) rc-service "$1" stop >/dev/null 2>&1; return 0;;
            *) rc-service "$1" "$2";;
        esac
    else
        case "$2" in
            stop|disable) return 0;;
            *) die "本机不是 systemd 也不是 OpenRC (Alpine), 中转服务托管不了, 不支持"; return 1;;
        esac
    fi
}

middle_pids() { pgrep -f "^$BIN_MIDDLE( |$)" 2>/dev/null; }
middle_running() {
    # 真查单元: 有单元只信服务管理器, 旧进程残留不让新单元失败报已开
    if is_systemd && [ -f "$SYSTEMD_DIR/tsubasa-middle.service" ]; then
        systemctl is-active --quiet tsubasa-middle 2>/dev/null; return $?
    fi
    if is_alpine && [ -f "$INITD_DIR/tsubasa-middle" ]; then
        rc-service tsubasa-middle status >/dev/null 2>&1; return $?
    fi
    [ -n "$(middle_pids | head -n1)" ]
}
# 等进程真退出: 先等, 还在就 TERM, 再等, 还在就 KILL; 最后确认, 不留孤儿假报清完
wait_pids_gone() { # wait_pids_gone 名称 pgrep函数
    local name="$1" fn="$2" i pids
    for i in 1 2 3 4 5; do
        pids=$("$fn"); [ -z "$pids" ] && return 0; sleep 1
    done
    pids=$("$fn")
    if [ -n "$pids" ]; then
        echo "提醒: $name 进程还没退出 (pid $pids), 发 TERM 结束它"
        # shellcheck disable=SC2086
        kill $pids 2>/dev/null
        for i in 1 2 3; do pids=$("$fn"); [ -z "$pids" ] && return 0; sleep 1; done
    fi
    pids=$("$fn")
    if [ -n "$pids" ]; then
        echo "提醒: $name 进程仍没退出 (pid $pids), 发 KILL 强制结束"
        # shellcheck disable=SC2086
        kill -9 $pids 2>/dev/null
        sleep 1; pids=$("$fn"); [ -z "$pids" ] && return 0
    fi
    echo "错误: $name 进程没退干净 (pid $pids), 仍有孤儿进程, 手动 kill 后再操作"
    return 1
}

# 应用事务: 设置流程改配置前先快照, 应用失败回滚配置+重写旧实例,
# 不留新配置配旧监听/旧配置配新监听。菜单4直接应用失败则清旧中转监听。
RELAY_TX_DIR=""; PREV_RELAY_MODE=""; PREV_CARRY_ON=""; PREV_RELAY_PASSWORD=""; PREV_RELAY_CARRY_PORT=""; PREV_RELAY_NEXT=""; PREV_RELAY_PORT=""; PREV_RELAY_COUNT=""; PREV_RELAY_DISG=""; PREV_RELAY_TRANSPORT=""; PREV_RELAY_UP_TRANSPORT=""; PREV_RELAY_FEC=""; PREV_RELAY_CC=""; PREV_RELAY_FIREWALL=""; APPLY_TOUCHED_MIDDLE=0; APPLY_SCOPE=both
relay_tx_begin() {
    load_conf
    PREV_RELAY_MODE="$RELAY_MODE"; PREV_CARRY_ON="${CARRY_ON:-0}"; PREV_RELAY_PASSWORD="$RELAY_PASSWORD"; PREV_RELAY_CARRY_PORT="$RELAY_CARRY_PORT"
    PREV_RELAY_NEXT="$RELAY_NEXT"; PREV_RELAY_PORT="$RELAY_PORT"; PREV_RELAY_COUNT="$RELAY_COUNT"; PREV_RELAY_DISG="$RELAY_DISG"
    PREV_RELAY_TRANSPORT="$RELAY_TRANSPORT"; PREV_RELAY_UP_TRANSPORT="$RELAY_UP_TRANSPORT"; PREV_RELAY_FEC="${RELAY_FEC:-}"; PREV_RELAY_CC="${RELAY_CC:-}"; PREV_RELAY_FIREWALL="${RELAY_FIREWALL:-}"
    RELAY_TX_DIR=$(mktemp -d) || { RELAY_TX_DIR=""; return 1; }
    local pair src dst
    for pair in "$CONF config" "$CONF_301 config-301.01" "$CONF_310 config-312.25" "$CONF_313 config-313.05" "$CONF_31333 config-313.33" "$CONF_31334 config-313.34" "$CONF_31343 config-313.43" "$CONF_31371 config-313.71" "$CONF_31390 config-313.90" "$CONF_31403 config-314.03" "$CONF_31472 config-314.72" "$CONF_31475 config-314.75" "$RELAY_CONF relay-config"; do
        src=${pair% *}; dst=${pair##* }
        if [ -f "$src" ]; then cp "$src" "$RELAY_TX_DIR/$dst" || { rm -rf "$RELAY_TX_DIR"; RELAY_TX_DIR=""; return 1; }
        else : > "$RELAY_TX_DIR/$dst.absent"; fi
    done
    return 0
}
relay_tx_clear() {
    [ -n "$RELAY_TX_DIR" ] && rm -rf "$RELAY_TX_DIR"
    RELAY_TX_DIR=""
}
# 按范围回滚: scope=middle 只回滚中转字段+中转实例, 不动服务端/链入口;
# scope=carry 只回滚链入口字段+服务端单元, 不动中转实例;
# scope=both 两边都回滚 (菜单13选4两边都失败时用)。
relay_tx_rollback() { # relay_tx_rollback [middle|carry|both]
    local scope="${1:-both}"
    echo "应用失败, 只回滚失败的那部分 ($scope), 已成功/未动的那部分不连坐..."
    load_conf
    case "$scope" in
        middle)
            RELAY_MODE="$PREV_RELAY_MODE"; RELAY_NEXT="$PREV_RELAY_NEXT"; RELAY_PORT="$PREV_RELAY_PORT"
            RELAY_COUNT="$PREV_RELAY_COUNT"; RELAY_DISG="$PREV_RELAY_DISG"; RELAY_TRANSPORT="$PREV_RELAY_TRANSPORT"
            RELAY_UP_TRANSPORT="$PREV_RELAY_UP_TRANSPORT"; RELAY_FEC="$PREV_RELAY_FEC"; RELAY_CC="$PREV_RELAY_CC"; RELAY_FIREWALL="$PREV_RELAY_FIREWALL"
            # 链密码: 链入口开着且服务端单元里是旧密码时才恢复旧密码保持一致;
            # 否则保留当前密码 (中转已按新密码跑的情形由调用方处理, 这里中转失败)
            [ "${CARRY_ON:-0}" = "1" ] && RELAY_PASSWORD="$PREV_RELAY_PASSWORD"
            SAVE_CREATE_RELAY=1; save_relay_conf
            cleanup_middle_instances
            if relay_has_middle; then
                if write_middle_service && relay_svc tsubasa-middle enable && middle_restart_wait; then
                    echo "旧中转实例已恢复 (链入口未动)"
                else
                    echo "旧中转实例恢复失败 (看上面报错), 修好后菜单 [13] 选 4 重试 (链入口未动)"
                fi
            else
                echo "中转已恢复为关 (链入口未动)"
            fi
            ;;
        carry)
            CARRY_ON="$PREV_CARRY_ON"; RELAY_CARRY_PORT="$PREV_RELAY_CARRY_PORT"; RELAY_PASSWORD="$PREV_RELAY_PASSWORD"
            SAVE_CREATE_RELAY=1; save_relay_conf
            if installed || server_configured; then
                if write_service && svc_restart_wait; then
                    echo "服务端已按回滚配置运行 (中转实例未动)"
                else
                    echo "服务端回滚重写失败 (看上面报错), 看日志 [9] (中转实例未动)"
                fi
            fi
            ;;
        *)
            local pair src dst
            for pair in "$CONF config" "$CONF_301 config-301.01" "$CONF_310 config-312.25" "$CONF_313 config-313.05" "$CONF_31333 config-313.33" "$CONF_31334 config-313.34" "$CONF_31343 config-313.43" "$CONF_31371 config-313.71" "$CONF_31390 config-313.90" "$CONF_31403 config-314.03" "$CONF_31472 config-314.72" "$CONF_31475 config-314.75" "$RELAY_CONF relay-config"; do
                src=${pair% *}; dst=${pair##* }
                if [ -f "$RELAY_TX_DIR/$dst.absent" ]; then rm -f "$src"
                elif [ -f "$RELAY_TX_DIR/$dst" ]; then mkdir -p "$CONF_DIR"; cp "$RELAY_TX_DIR/$dst" "$src"; chmod 600 "$src"; fi
            done
            load_conf
            cleanup_middle_instances
            if relay_has_middle; then
                if write_middle_service && relay_svc tsubasa-middle enable && middle_restart_wait; then
                    echo "旧中转实例已恢复"
                else
                    echo "旧中转实例恢复失败 (看上面报错), 修好后菜单 [13] 选 4 重试"
                fi
            fi
            if installed || server_configured; then
                if write_service && svc_restart_wait; then
                    echo "服务端已按回滚配置运行"
                else
                    echo "服务端回滚重写失败 (看上面报错), 看日志 [9]"
                fi
            fi
            ;;
    esac
    relay_tx_clear
    echo "已回滚失败部分: 配置与运行一致, 没留半新半旧"
}



# 旧配置迁移: 9.7.19 多链只保留第一条并提醒; 单纯转发已删不迁。
# 端口/数量/出口/伪装逐项校验, 无效链丢弃计数; 伪装原样保留写回。
# 迁完原链文件改名备份, 不再反复迁移覆盖新配置。
relay_migrate_legacy() {
    if [ "$RELAY_MODE" = "forward" ]; then
        RELAY_MODE=none; RELAY_LEGACY_FORWARD=1; return
    fi
    # 迁移只做一次: 标记在 relay-config, 迁过不再拿旧链覆盖新配置
    [ "${RELAY_MIGRATED:-0}" = "1" ] && return
    local f="$CONF_DIR/relay-chains"
    [ -f "$f" ] || return
    # 已有新中转配置: 旧链不覆盖新配置, 只备份+标记+提醒
    local have_new=0
    [ -n "$RELAY_NEXT" ] && have_new=1
    local a b c d e g h count=0 invalid=0
    local f_port="" f_count="" f_next="" f_pw="" f_disg=""
    while IFS="$(printf '\t')" read -r a b c d e g h; do
        local p cnt nxt pw disg
        case "$a" in
            middle) p="$b"; cnt="$c"; nxt="$d"; pw="$e"; disg="$h";;
            forward) invalid=$((invalid+1)); continue;;
            *) p="$a"; cnt="$b"; nxt="$c"; pw="$d"; disg="$e";;
        esac
        [ -n "${disg:-}" ] || disg="obfs"
        case "$disg" in
            obfs|none) ;;
            look:*) valid_host_port "${disg#look:}" || { invalid=$((invalid+1)); continue; };;
            *) invalid=$((invalid+1)); continue;;
        esac
        valid_segment "$p" "$cnt" "旧链" >/dev/null 2>&1 || { invalid=$((invalid+1)); continue; }
        valid_nexts "$nxt" || { invalid=$((invalid+1)); continue; }
        local dec_pw
        dec_pw="$(printf '%s' "$pw" | base64 -d 2>/dev/null)"
        [ -n "$dec_pw" ] || { invalid=$((invalid+1)); continue; }
        count=$((count+1))
        if [ "$count" -eq 1 ]; then
            f_port="$(norm_num "$p")"; f_count="$(norm_num "$cnt")"; f_next="$nxt"; f_pw="$dec_pw"; f_disg="$disg"
        fi
    done < "$f"
    # 先备份成功才应用迁移; 备份失败停, 不应用不标记, 下次修好备份再迁
    local bak="$CONF_DIR/relay-chains.multi.bak" n=1
    while [ -e "$bak" ]; do bak="$CONF_DIR/relay-chains.multi.bak.$n"; n=$((n+1)); done
    if ! mv "$f" "$bak" 2>/dev/null || [ -e "$f" ] || [ ! -f "$bak" ]; then
        echo "警告: 旧链配置备份失败 ($f -> $bak), 迁移已停, 没覆盖现行配置; 修好 $CONF_DIR 权限后重开菜单再迁" >&2
        return
    fi
    chmod 600 "$bak" 2>/dev/null
    RELAY_MIGRATED=1
    if [ "$have_new" = "1" ]; then
        RELAY_DROPPED=$(( ${RELAY_DROPPED:-0} + count + invalid ))
        echo "提醒: 已有新中转配置, 旧链文件已备份 $bak 没覆盖新配置 (旧链 $count 条去掉)"
        SAVE_CREATE_RELAY=1; save_relay_conf
        return
    fi
    if [ "$count" -eq 0 ]; then
        [ -z "$RELAY_NEXT" ] && RELAY_MODE=none
        [ "$invalid" -gt 0 ] && RELAY_DROPPED=$(( ${RELAY_DROPPED:-0} + invalid ))
        SAVE_CREATE_RELAY=1; save_relay_conf
        return
    fi
    if ! relay_has_middle; then
        RELAY_DROPPED=$((count + invalid))
        SAVE_CREATE_RELAY=1; save_relay_conf
        return
    fi
    RELAY_PORT="$f_port"; RELAY_COUNT="$f_count"; RELAY_NEXT="$f_next"
    RELAY_PASSWORD="$f_pw"; RELAY_DISG="$f_disg"
    RELAY_DROPPED=$((count - 1 + invalid))
    SAVE_CREATE_RELAY=1; save_relay_conf
}

# 清掉中转实例 (含旧多链 tsubasa-middle-<链号>), 写新实例前/关中转时用
cleanup_middle_instances() {
    local f unit rc=0
    if is_systemd; then
        for f in "$SYSTEMD_DIR"/tsubasa-middle*.service; do
            [ -e "$f" ] || continue
            unit=$(basename "$f" .service)
            relay_svc "$unit" stop; relay_svc "$unit" disable
            rm -f "$f"
        done
        systemctl daemon-reload >/dev/null 2>&1
    elif is_alpine; then
        for f in "$INITD_DIR"/tsubasa-middle*; do
            [ -e "$f" ] || continue
            unit=$(basename "$f")
            relay_svc "$unit" stop; relay_svc "$unit" disable
            rm -f "$f" "/run/$unit.pid"
        done
    fi
    # 两套 init 的残留都清 (另一套也删), 不只清当前这套
    local other=""
    if is_systemd; then for f in "$INITD_DIR"/tsubasa-middle*; do [ -e "$f" ] && other="$other $f"; done
    elif is_alpine; then for f in "$SYSTEMD_DIR"/tsubasa-middle*.service; do [ -e "$f" ] && other="$other $f"; done; fi
    [ -n "$other" ] && echo "清理另一套 init 中转残留 (删前明说):$other"
    rm -f "$SYSTEMD_DIR"/tsubasa-middle*.service "$INITD_DIR"/tsubasa-middle* 2>/dev/null
    is_systemd && systemctl daemon-reload >/dev/null 2>&1
    wait_pids_gone "中转" middle_pids || rc=1
    return "$rc"
}

# 只清旧残留实例: 旧多链实例必清; 中转没开时主中转单元也是残留, 一并清。
# 中转开着时主单元是现行实例, 不动。打开菜单时自动跑, 不等应用/卸载。
cleanup_legacy_middle_instances() {
    # 配置损坏/模式无效时不删现行中转单元: 读成 none 不能当残留删
    if [ "$RELAY_CONF_CORRUPT" = "1" ] || [ "$CONF_CORRUPT" = "1" ]; then
        if [ -f "$SYSTEMD_DIR/tsubasa-middle.service" ] || [ -f "$INITD_DIR/tsubasa-middle" ]; then
            echo "提醒: 配置损坏, 现行中转单元保留没删; 修好配置后再清理残留"
        fi
        return 0
    fi
    local f unit targets=""
    for f in "$SYSTEMD_DIR"/tsubasa-middle-*.service "$INITD_DIR"/tsubasa-middle-*; do
        [ -e "$f" ] && targets="$targets $f"
    done
    if ! relay_has_middle; then
        [ -f "$SYSTEMD_DIR/tsubasa-middle.service" ] && targets="$targets $SYSTEMD_DIR/tsubasa-middle.service"
        [ -f "$INITD_DIR/tsubasa-middle" ] && targets="$targets $INITD_DIR/tsubasa-middle"
    fi
    [ -n "$targets" ] || return 0
    echo "清理旧中转残留单元 (删前明说):$targets"
    for f in $targets; do
        unit=$(basename "$f" .service)
        relay_svc "$unit" stop; relay_svc "$unit" disable
        rm -f "$f" "/run/$unit.pid"
    done
    is_systemd && systemctl daemon-reload >/dev/null 2>&1
    if ! relay_has_middle; then
        wait_pids_gone "旧中转残留" middle_pids || echo "提醒: 旧中转进程没退干净, 见上面"
    fi
    return 0
}

# 旧测试版残留清理: 单纯转发已删, 装过旧版的机器把它的服务/规则清掉
legacy_forward_cleanup() {
    local targets=""
    [ -f "$SYSTEMD_DIR/tsubasa-relay.service" ] && targets="$targets $SYSTEMD_DIR/tsubasa-relay.service"
    [ -f "$SYSTEMD_DIR/tsubasa-relay-watch.service" ] && targets="$targets $SYSTEMD_DIR/tsubasa-relay-watch.service"
    [ -f "$INITD_DIR/tsubasa-relay" ] && targets="$targets $INITD_DIR/tsubasa-relay"
    [ -f "$INITD_DIR/tsubasa-relay-watch" ] && targets="$targets $INITD_DIR/tsubasa-relay-watch"
    [ -e "$LEGACY_RELAY_BIN" ] && targets="$targets $LEGACY_RELAY_BIN"
    [ -e "$LEGACY_RELAY_STATE" ] && targets="$targets $LEGACY_RELAY_STATE"
    if command -v nft >/dev/null 2>&1 && nft list table inet tsubasa_relay >/dev/null 2>&1; then targets="$targets nft表tsubasa_relay"; fi
    if command -v iptables >/dev/null 2>&1 && iptables -t nat -S TSU_RELAY_PRE >/dev/null 2>&1; then targets="$targets iptables链TSU_RELAY_*"; fi
    if [ -n "$targets" ]; then
        echo "清理旧单纯转发残留 (删前明说):$targets 及旧 NAT 规则 (nft tsubasa_relay / iptables TSU_RELAY_*)"
    fi
    relay_svc tsubasa-relay-watch stop; relay_svc tsubasa-relay-watch disable
    relay_svc tsubasa-relay stop; relay_svc tsubasa-relay disable
    [ -x "$LEGACY_RELAY_BIN" ] && "$LEGACY_RELAY_BIN" stop >/dev/null 2>&1
    if command -v nft >/dev/null 2>&1; then nft delete table inet tsubasa_relay 2>/dev/null; fi
    if command -v iptables >/dev/null 2>&1; then
        iptables -t nat -D PREROUTING -j TSU_RELAY_PRE 2>/dev/null
        iptables -t nat -D POSTROUTING -j TSU_RELAY_POST 2>/dev/null
        iptables -t nat -F TSU_RELAY_PRE 2>/dev/null
        iptables -t nat -F TSU_RELAY_POST 2>/dev/null
        iptables -t nat -X TSU_RELAY_PRE 2>/dev/null
        iptables -t nat -X TSU_RELAY_POST 2>/dev/null
    fi
    rm -f "$LEGACY_RELAY_BIN" "$LEGACY_RELAY_STATE"
    rm -f "$SYSTEMD_DIR/tsubasa-relay.service" "$SYSTEMD_DIR/tsubasa-relay-watch.service"
    rm -f "$INITD_DIR/tsubasa-relay" "$INITD_DIR/tsubasa-relay-watch" /run/tsubasa-relay-watch.pid
    is_systemd && systemctl daemon-reload >/dev/null 2>&1
    return 0
}

# 打开菜单时自动清旧残留 (旧单纯转发 NAT/服务 + 旧多实例), 提醒标记落盘不丢。
# 没装过 (无主配置) 不建假配置, 旧手动安装迁移入口保留。
menu_open_cleanup() {
    # 打开主菜单就清旧残留 (不是等进菜单13), 删前明说; 配置损坏不误删现行中转;
    # 只在提醒标记变化时落盘, 不建假主配置、不覆盖中转配置。
    load_conf
    local before_fwd="${RELAY_LEGACY_FORWARD:-0}" before_drop="${RELAY_DROPPED:-0}"
    legacy_forward_cleanup
    cleanup_legacy_middle_instances
    load_conf
    if [ "$CONF_CORRUPT" != "1" ] && [ "$RELAY_CONF_CORRUPT" != "1" ]; then
        if [ "${RELAY_LEGACY_FORWARD:-0}" != "$before_fwd" ] || [ "${RELAY_DROPPED:-0}" != "$before_drop" ] \
            || [ -f "$RELAY_CONF" ]; then
            [ -f "$RELAY_CONF" ] && save_relay_conf
        fi
    fi
    return 0
}

# 一条链一个官方中转程序实例: tsubasa-middle
# 写中转单元: 先校验全部参数+把新单元写临时文件, 再停旧实例替换;
# 配置无效时旧可用中转不动; 替换/daemon-reload 失败恢复旧单元。
write_middle_service() {
    load_conf
    relay_has_middle || { die "中转配置关着, 没写中转单元"; return 1; }
    [ -x "$BIN_MIDDLE" ] || { die "中转程序没装 ($BIN_MIDDLE), 先菜单 [1] 选 2 装中转端"; return 1; }
    valid_segment "$RELAY_PORT" "$RELAY_COUNT" "中转监听" || return 1
    valid_nexts "$RELAY_NEXT" || { die "出口组没填对 (IP:端口, 多个逗号分隔), 没动旧中转单元"; return 1; }
    [ -n "$RELAY_PASSWORD" ] || { die "链密码为空, 没动旧中转单元"; return 1; }
    if relay_has_exit && server_configured && [ "$RELAY_PASSWORD" = "$PASSWORD" ]; then
        die "链密码不能与服务端密码相同, 没动旧中转单元"; return 1
    fi
    case "$(relay_transport)" in udp|faketcp|auto) ;; *) die "监听传输无效, 没动旧中转单元"; return 1;; esac
    case "$(relay_up_setting)" in follow|udp|faketcp|auto) ;; *) die "上行传输无效, 没动旧中转单元"; return 1;; esac
    local disg="${RELAY_DISG:-obfs}"
    case "$disg" in
        obfs|none) ;;
        look:*) valid_host_port "${disg#look:}" || { die "look 站点须 host:port 且端口 1-65535 ($disg), 没动旧中转单元"; return 1; };;
        *) die "伪装值无效 ($disg), 没动旧中转单元"; return 1;;
    esac
    relay_conflict_check || { echo "端口重叠/无效, 没动旧中转单元"; return 1; }
    local port="$(norm_num "$RELAY_PORT")" count="$(norm_num "$RELAY_COUNT")"
    local listen=":$port"
    [ "$count" -gt 1 ] && listen=":$port-$(seg_end "$port" "$count")"
    local args="-listen $listen -next $RELAY_NEXT -transport $(relay_transport)"
    [ "$(relay_up_setting)" != "follow" ] && args="$args -up-transport $(relay_up_setting)"
    [ "$(relay_fec_eff)" = "1" ] && args="$args -fec"
    if [ "$(relay_transport)" != "udp" ] || [ "$(relay_up_transport)" != "udp" ]; then
        args="$args -obfs"
    else
        case "$disg" in
            look:*) local site="${disg#look:}"
                    args="$args -look quic -look-name ${site%:*} -look-site ${site%:*}:$(norm_num "${site##*:}")";;
            none) ;;
            *) args="$args -obfs";;
        esac
    fi
    [ "$(relay_cc_eff)" = "1" ] && args="$args -cc"
    # firewall 同服务端口径: 开不传参, 关只给 313 档中转程序传 -firewall=false
    # (旧版中转不认新参数不传; 设置保留, 中转升到313后自动生效)。
    # 中转程序 SIGHUP 热升级未证实: 中转单元不写 ExecReload, 防 HUP 默认杀进程。
    # knock 不传参=官方默认开 (314.67+ 中转同理, 不加菜单开关)。
    if [ "$(relay_firewall_eff)" = "0" ] && { [ "$(middle_profile_detected)" = "313.05" ] || [ "$(middle_profile_detected)" = "313.33" ] || [ "$(middle_profile_detected)" = "313.34" ] || [ "$(middle_profile_detected)" = "313.43" ] || [ "$(middle_profile_detected)" = "313.71" ] || [ "$(middle_profile_detected)" = "313.90" ] || [ "$(middle_profile_detected)" = "314.03" ] || [ "$(middle_profile_detected)" = "314.72" ] || [ "$(middle_profile_detected)" = "314.75" ]; }; then args="$args -firewall=false"; fi
    local pw_esc=${RELAY_PASSWORD//\\/\\\\}; pw_esc=${pw_esc//\"/\\\"}; pw_esc=${pw_esc//\$/\\$}; pw_esc=${pw_esc//\`/\\\`}
    local tmpunit bakunit="" dst mode
    tmpunit=$(mktemp) || return 1
    if is_systemd; then
        dst="$SYSTEMD_DIR/tsubasa-middle.service"; mode=600
        {
            echo "[Unit]"
            echo "Description=tsubasa 官方加密链中转 (一条链, 测试功能, 未真机验证)"
            echo "After=network.target"
            echo "[Service]"
            echo "Environment=\"TSUBASA_PASSWORD=$pw_esc\""
            echo "ExecStart=$BIN_MIDDLE $args"
            echo "Restart=always"
            echo "[Install]"
            echo "WantedBy=multi-user.target"
        } > "$tmpunit"
    elif is_alpine; then
        dst="$INITD_DIR/tsubasa-middle"; mode=700
        {
            echo '#!/sbin/openrc-run'
            echo 'supervisor="supervise-daemon"'
            echo "command=\"$BIN_MIDDLE\""
            echo "command_args=\"$args\""
            echo 'respawn_delay=5'
            echo 'respawn_max=0'
            echo 'pidfile="/run/tsubasa-middle.pid"'
            echo "output_log=\"$LOG\""
            echo "error_log=\"$LOG\""
            echo "export TSUBASA_PASSWORD=\"$pw_esc\""
        } > "$tmpunit"
    else
        rm -f "$tmpunit"
        die "本机不是 systemd 也不是 OpenRC (Alpine), 中转服务托管不了, 不支持"
        return 1
    fi
    [ -f "$dst" ] && { bakunit=$(mktemp); cp "$dst" "$bakunit"; }
    # 校验全过才停旧实例; 停不干净明说, 不留孤儿冒充新实例
    cleanup_middle_instances || { echo "旧中转实例没清干净, 没写新单元"; rm -f "$tmpunit" "$bakunit"; return 1; }
    if ! atomic_write "$dst" "$mode" < "$tmpunit"; then
        die "中转单元写失败, 恢复旧单元"
        [ -n "$bakunit" ] && [ -f "$bakunit" ] && atomic_write "$dst" "$mode" < "$bakunit"
        rm -f "$tmpunit" "$bakunit"; return 1
    fi
    if is_systemd && ! systemctl daemon-reload; then
        die "systemctl daemon-reload 失败, 恢复旧中转单元"
        if [ -n "$bakunit" ] && [ -f "$bakunit" ]; then atomic_write "$dst" "$mode" < "$bakunit"; else rm -f "$dst"; fi
        systemctl daemon-reload >/dev/null 2>&1
        rm -f "$tmpunit" "$bakunit"; return 1
    fi
    rm -f "$tmpunit" "$bakunit"
    return 0
}

# 按当前设置应用: 中转机和链入口各自独立, 可共存, 互不清除。
# 失败返回 1, 由 apply_relay 回滚 (设置流程) 或清旧监听 (菜单4)。
# 应用解耦: 中转部分与链入口部分各自独立应用/独立回滚。
# 菜单4/开链入口失败不误杀已成功中转; 中转失败不连坐链入口。
# scope: middle=只中转, carry=只链入口, both=两边都应用但互不连坐。
apply_middle_part() {
    load_conf
    if relay_has_middle; then
        valid_nexts "$RELAY_NEXT" || { die "出口组没填对, 先在中转菜单选 2 设置"; return 1; }
        [ -n "$RELAY_PASSWORD" ] || { die "链密码为空, 先在中转菜单选 2 设置"; return 1; }
        install_deps || { die "依赖没装齐, 中转没开成"; return 1; }
        if [ ! -x "$BIN_MIDDLE" ]; then
            echo "本机还没有官方中转程序, 先下载 ($(middle_profile_eff), 不改本机服务端档位)..."
            download_middle_keep_profile || { die "中转程序下载失败, 中转没开成"; return 1; }
            load_conf
        fi
        [ -x "$BIN_MIDDLE" ] || { die "官方包里没找到中转程序, 中转没开成"; return 1; }
        APPLY_TOUCHED_MIDDLE=1
        write_middle_service || { die "中转服务写失败, 中转没开成 (旧单元已保留/恢复)"; return 1; }
        load_conf
        relay_svc tsubasa-middle enable || { die "中转服务启用失败, 中转没开成"; return 1; }
        middle_restart_wait || { die "中转服务启动失败/没跑起来 (看上面报错与日志), 中转没开成"; return 1; }
        echo "中转机已开并运行中: 官方加密链一条链, 中转程序 $(middle_profile_detected) (测试功能, 未真机验证; 重启会断一下已有链连接)"
        echo "App 填法: 服务器地址填本机 IP, 端口 $RELAY_PORT, 连接密钥填落地服务端密码, 中转链密码填: $RELAY_PASSWORD, 传输填 $(relay_transport), 伪装填 $(relay_disg_eff)"
        echo "链密码整条链同一个: 中转机、落地机、App 都填同一个; 落地伪装须与本机一致 (本机配置: ${RELAY_DISG:-obfs}, 生效: $(relay_disg_eff)); 安全组只放行本机 $(relay_sg_proto "$(relay_transport)") $RELAY_PORT-$(seg_end "$RELAY_PORT" "$RELAY_COUNT")"
        echo "传输: 监听 $(relay_transport) (接App), 上行 $(relay_up_disp) (去下一跳)$([ "$(relay_up_setting)" = "follow" ] && echo "; 跟随=不传 -up-transport 参数, 按官方默认")"
        [ "$(relay_up_transport)" != "udp" ] && echo "提醒: 上行 $(relay_up_transport) 连不上落地链入口 (入口只收 UDP); 直达落地请改上行 UDP, faketcp/auto 上行只适合下一跳也是能收 faketcp 的中转机"
        case "$(relay_transport)" in faketcp|auto)
            echo "提醒: 客户端/上级中转端选 faketcp 时，客户端或者上级中转端必须有root权限 (Android 未 root 选不了 faketcp, 只能 UDP); 伪装生效 obfs, 原伪装配置保留";; esac
    else
        cleanup_middle_instances || { die "中转实例没清干净"; return 1; }
        echo "中转机已关, 中转实例已清并确认退出 (配置保留, 菜单 [13] 可重开; 已有链连接会断)"
    fi
    return 0
}

apply_carry_part() {
    load_conf
    local prev_carry="${PREV_CARRY_ON:-${CARRY_ON:-0}}"
    [ -n "$RELAY_TX_DIR" ] || prev_carry="${CARRY_ON:-0}"
    if relay_has_exit; then
        server_configured || { die "链入口开着但本机没装服务端, 先选 [1] 安装服务端 (残留链入口未生效)"; return 1; }
        if [ -n "$RELAY_TX_DIR" ] && [ "$prev_carry" = "1" ] && [ "$RELAY_PASSWORD" = "$PREV_RELAY_PASSWORD" ] && [ "$RELAY_CARRY_PORT" = "$PREV_RELAY_CARRY_PORT" ] && svc_running \
            && grep -qs 'carry-listen' "$SYSTEMD_DIR/tsubasa.service" "$INITD_DIR/tsubasa" 2>/dev/null; then
            echo "链入口照常开: UDP $RELAY_CARRY_PORT-$(seg_end "$RELAY_CARRY_PORT" "$PORTS") (服务端未重启)"
            return 0
        fi
        write_service strict || return 1
        load_conf
        svc_restart_wait || { die "服务端重启失败/没跑起来, 链入口没开成"; return 1; }
        echo "链入口已开并运行中: UDP $RELAY_CARRY_PORT-$(seg_end "$RELAY_CARRY_PORT" "$PORTS") (入口只收 UDP; 服务端重启会断一下直连, 客户端自动重连; 测试功能, 未真机验证)"
        echo "中转机那边填: 出口组填本机 IP:$RELAY_CARRY_PORT, 上行传输须 UDP, 链密码填: $RELAY_PASSWORD (整条链同一个; App 连接密钥填本机服务端密码, 伪装 $(server_disg_disp))"
        echo "伪装须与中转机一致 (本机: $(server_disg_disp)); 安全组只放中转机 IP 的 UDP $RELAY_CARRY_PORT-$(seg_end "$RELAY_CARRY_PORT" "$PORTS"), 不要对全网放行"
    elif [ "$prev_carry" = "1" ] && server_configured; then
        write_service || return 1
        load_conf
        svc_restart_wait || { die "服务端重启失败/没跑起来, 链入口没撤掉"; return 1; }
        echo "链入口已关: 入口已撤, 服务端运行中 (重启会断一下直连, 客户端自动重连; 配置保留, 菜单 [13] 选 3 可重开)"
    elif server_configured && grep -qs 'carry-listen' "$SYSTEMD_DIR/tsubasa.service" "$INITD_DIR/tsubasa" 2>/dev/null; then
        write_service || return 1
        load_conf
        svc_restart_wait || { die "服务端重启失败/没跑起来, 残留链入口没撤掉"; return 1; }
        echo "残留链入口已撤, 服务端运行中 (重启会断一下直连)"
    else
        echo "链入口关着, 服务端未动"
    fi
    return 0
}

apply_relay_inner() { # 兼容旧调用: 两边独立应用
    apply_relay both
}

apply_relay() { # apply_relay [middle|carry|both]
    local scope="${1:-both}" mid_rc=0 carry_rc=0
    APPLY_SCOPE="$scope"; APPLY_TOUCHED_MIDDLE=0
    legacy_forward_cleanup
    load_conf
    # 端口重叠只拦相关部分: 中转段坏不拦链入口, 链入口段坏不拦中转
    case "$scope" in
        middle)
            if relay_has_middle && ! relay_conflict_check "-" "$PORTS" "$RELAY_PORT" "$RELAY_COUNT" "-"; then
                echo "中转监听端口无效/与链入口重叠, 没应用中转 (链入口未动); 菜单 [13] 选 2 改端口"
                [ -n "$RELAY_TX_DIR" ] && relay_tx_rollback middle
                return 1
            fi
            if relay_has_middle && { installed || server_configured; } && ! relay_conflict_check "$PORT" "$PORTS" "$RELAY_PORT" "$RELAY_COUNT" "-"; then
                echo "中转监听与服务端段重叠, 没应用中转 (链入口/服务端未动); 改中转监听或服务端端口"
                [ -n "$RELAY_TX_DIR" ] && relay_tx_rollback middle
                return 1
            fi
            apply_middle_part || mid_rc=1
            if [ "$mid_rc" != "0" ]; then
                if [ -n "$RELAY_TX_DIR" ]; then relay_tx_rollback middle
                elif [ "$APPLY_TOUCHED_MIDDLE" = "1" ]; then cleanup_middle_instances; echo "中转应用失败: 中转监听已清, 配置保留, 链入口未动; 菜单 [13] 选 4 重试"; fi
                return 1
            fi
            # 中转改了链密码且本机链入口开着: 同步服务端单元密码, 失败不杀已成功中转
            load_conf
            if relay_has_exit && server_configured && [ -n "$RELAY_TX_DIR" ] && [ "$RELAY_PASSWORD" != "$PREV_RELAY_PASSWORD" ]; then
                echo "链密码已改, 同步本机链入口单元密码..."
                if apply_carry_part; then
                    echo "链入口密码已同步"
                else
                    echo "提醒: 中转已按新链密码运行, 但本机链入口同步失败 (仍是旧密码), 经本机链入口的链暂时连不上; 菜单 [13] 选 4 重试同步, 中转没被关掉"
                    relay_tx_clear; return 1
                fi
            fi
            relay_tx_clear; return 0
            ;;
        carry)
            apply_carry_part || carry_rc=1
            if [ "$carry_rc" != "0" ]; then
                [ -n "$RELAY_TX_DIR" ] && relay_tx_rollback carry
                echo "链入口应用失败已回滚链入口部分, 中转实例未动"
                return 1
            fi
            load_conf
            if relay_has_middle && [ -n "$RELAY_TX_DIR" ] && [ "$RELAY_PASSWORD" != "$PREV_RELAY_PASSWORD" ]; then
                echo "链密码已改, 同步本机中转单元密码..."
                if apply_middle_part; then
                    echo "中转密码已同步"
                else
                    echo "提醒: 链入口已按新链密码运行, 但本机中转同步失败 (仍是旧密码); 菜单 [13] 选 4 重试, 链入口没被关掉"
                    relay_tx_clear; return 1
                fi
            fi
            relay_tx_clear; return 0
            ;;
        *)
            apply_middle_part || mid_rc=1
            apply_carry_part || carry_rc=1
            if [ "$mid_rc" != "0" ] && [ "$carry_rc" != "0" ]; then
                [ -n "$RELAY_TX_DIR" ] && relay_tx_rollback both
                return 1
            elif [ "$mid_rc" != "0" ]; then
                echo "中转部分失败, 链入口部分已成功保留不连坐"
                if [ -n "$RELAY_TX_DIR" ]; then
                    local keep_pw="$RELAY_PASSWORD"
                    relay_tx_rollback middle
                    load_conf; RELAY_PASSWORD="$keep_pw"; SAVE_CREATE_RELAY=1; save_relay_conf
                fi
                return 1
            elif [ "$carry_rc" != "0" ]; then
                echo "链入口部分失败, 中转部分已成功保留不连坐"
                [ -n "$RELAY_TX_DIR" ] && relay_tx_rollback carry
                return 1
            fi
            relay_tx_clear; return 0
            ;;
    esac
}

# 中转机监听传输选择 (接 App/上一跳): 结果放 TRANSPORT_TMP。
ask_relay_transport() {
    local cur def=1
    cur=$(relay_transport)
    case "$cur" in faketcp) def=2;; auto) def=3;; esac
    echo "监听传输 (接 App 那段):"
    echo " 1. UDP (默认)"
    echo " 2. faketcp (客户端/上级中转端须选 faketcp; 客户端或者上级中转端必须有root权限, Android 未 root 选不了 faketcp; 伪装强制 obfs; 安全组放行 TCP+UDP)"
    echo " 3. auto 双听 (UDP+faketcp 都听, 客户端/上级中转端可选 UDP 或 faketcp; 客户端/上级中转端选 faketcp 时，客户端或者上级中转端必须有root权限, Android 未 root 选不了; 伪装强制 obfs; 安全组放行 TCP+UDP)"
    ask "选择监听传输" "$def"
    case "$REPLY" in
        1) TRANSPORT_TMP=udp;;
        2) TRANSPORT_TMP=faketcp;;
        3) TRANSPORT_TMP=auto;;
        *) die "无效选择"; return 1;;
    esac
    [ "$TRANSPORT_TMP" != "udp" ] && echo "提醒: 客户端/上级中转端选 faketcp 时，客户端或者上级中转端必须有root权限 (Android 未 root 选不了 faketcp, 只能选 UDP)"
    echo "监听传输: $TRANSPORT_TMP"
    return 0
}

# 中转机上行传输选择 (去下一跳): 结果放 UP_TRANSPORT_TMP。
ask_relay_up_transport() {
    local cur def=1
    cur=$(relay_up_setting)
    case "$cur" in udp) def=2;; faketcp) def=3;; auto) def=4;; esac
    echo "上行传输 (去下一跳那段, 与监听分开设):"
    echo " 1. 跟随监听 (官方默认: 监听 UDP/auto 上行 UDP, 监听 faketcp 上行 faketcp)"
    echo " 2. UDP (可直达落地链入口, 入口只收 UDP)"
    echo " 3. faketcp (下一跳须能收 faketcp; 落地链入口只收 UDP, 直达落地不通, 只适合下一跳也是中转机; 伪装强制 obfs)"
    echo " 4. auto (UDP/faketcp 择优; 下一跳须能收 faketcp; 落地链入口只收 UDP, 直达落地不通; 伪装强制 obfs)"
    ask "选择上行传输" "$def"
    case "$REPLY" in
        1) UP_TRANSPORT_TMP=follow;;
        2) UP_TRANSPORT_TMP=udp;;
        3) UP_TRANSPORT_TMP=faketcp;;
        4) UP_TRANSPORT_TMP=auto;;
        *) die "无效选择"; return 1;;
    esac
    case "$UP_TRANSPORT_TMP" in faketcp|auto)
        echo "提醒: 上行 $UP_TRANSPORT_TMP 时下一跳须能收 faketcp; 落地链入口只收 UDP, 直达落地不通";; esac
    echo "上行传输: $UP_TRANSPORT_TMP"
    return 0
}

# 官方加密链伪装: 中转机与落地机必须一致, 不一致握不上。
# 默认 look QUIC www.bing.com:443, 与服务端新装默认一致。结果放 DISG_TMP。
ask_relay_disguise() {
    # 默认保持原伪装: 原 obfs/自定义 look/无伪装回车不重置成 look bing
    local cur="${RELAY_DISG:-}" def=1 cursite="www.bing.com:443"
    case "$cur" in
        obfs) def=3;;
        none) def=4;;
        look:www.bing.com:443) def=1;;
        look:*) def=2; cursite="${cur#look:}";;
        '') def=1;;
        *) def=3;;
    esac
    echo "伪装 (须与落地机一致, 不一致连不上; 回车保持当前 ${cur:-look:www.bing.com:443}):"
    echo " 1. look QUIC www.bing.com:443 (服务端新装默认)"
    echo " 2. look QUIC 自定义站点"
    echo " 3. obfs"
    echo " 4. 无伪装 (落地机无伪装时选这个匹配)"
    ask "选择伪装" "$def"
    case "$REPLY" in
        1) DISG_TMP="look:www.bing.com:443";;
        2) ask "look 站点 host:port (须与落地机填的一样)" "$cursite"
           if valid_host_port "$REPLY"; then
               DISG_TMP="look:${REPLY%:*}:$(norm_num "${REPLY##*:}")"
           else die "look 站点须 host:port, 主机名/IP + 端口 1-65535"; return 1; fi;;
        3) DISG_TMP="obfs";;
        4) DISG_TMP="none";;
        *) die "无效选择"; return 1;;
    esac
    echo "本机伪装: $DISG_TMP (落地机那边须一样)"
    return 0
}

# 设置中转机一条链: 本机监听端口段 + 出口组 + 链密码 + 伪装
ask_relay_middle() {
    load_conf
    echo "----- 中转机: 官方加密链一条链 (测试功能, 未真机验证) -----"
    echo "App 连本机, 本机转给出口组 (下一跳); 出口组多个=故障转移, 不分流"
    if installed || server_configured; then
        echo "中转可与本机服务端/链入口共存, 监听段不能与服务端 $PORT-$(seg_end "$PORT" "$PORTS") 重叠"
    else
        echo "本机没装服务端, 只跑中转; 监听段不受不存在的服务端段限制 (可用 20000 起)"
    fi
    echo "中转程序版本 $(middle_profile_detected) (记录 $(middle_profile_eff), 须与下一跳同代; 改版本在中转菜单选 6)"
    local defcount="${RELAY_COUNT:-}"
    is_num "$defcount" || defcount="$PORTS"
    is_num "$defcount" || defcount=8
    local port="" count=""
    while true; do
        ask "本机监听端口 (App 连这个端口)" "$(suggest_middle_port "$defcount")"
        case "$REPLY" in ''|*[!0-9]*) echo "端口无效, 填 1-65535"; continue;; esac
        port=$(norm_num "$REPLY")
        ask "端口数量 (多端口范围, 1=单端口)" "$defcount"
        case "$REPLY" in ''|*[!0-9]*) echo "数量无效, 填 1-64"; continue;; esac
        count=$(norm_num "$REPLY")
        if [ "$port" -lt 1 ] || [ "$count" -lt 1 ] || [ "$count" -gt 64 ] || [ $((port+count-1)) -gt 65535 ]; then
            echo "端口无效: 首端口 1-65535, 数量 1-64, 且端口+数量-1 不超过 65535"; continue
        fi
        defcount="$count"
        if installed || server_configured; then
            relay_conflict_check "$PORT" "$PORTS" "$port" "$count" && break
        else
            relay_conflict_check "-" "$PORTS" "$port" "$count" "-" && break
        fi
        echo "改个不重叠的中转监听端口再填"
    done
    ask_relay_transport || return 1
    local transport="$TRANSPORT_TMP"
    ask_relay_up_transport || return 1
    local up_transport="$UP_TRANSPORT_TMP"
    local up_eff="$up_transport"
    if [ "$up_eff" = "follow" ]; then case "$transport" in faketcp) up_eff=faketcp;; *) up_eff=udp;; esac; fi
    if [ "$up_eff" = "udp" ]; then
        echo "出口组填下一跳链入口 IP:端口 (上行 UDP 可直达落地链入口)"
    else
        echo "出口组填下一跳中转机 IP:端口 (上行 $up_eff 连不上落地链入口, 入口只收 UDP)"
    fi
    ask "出口组 (下一跳 IP:端口, 多个逗号分隔=故障转移, 第一个是主出口)" "$RELAY_NEXT"
    local nexts="${REPLY// /}"
    valid_nexts "$nexts" || { die "出口组须 IP:端口 (端口 1-65535), 多个逗号分隔"; return 1; }
    # 出口组端口十进制归一
    local norm_nexts="" item oldifs="$IFS"
    IFS=,
    for item in $nexts; do
        IFS="$oldifs"
        norm_nexts="${norm_nexts:+$norm_nexts,}${item%:*}:$(norm_num "${item##*:}")"
        IFS=,
    done
    IFS="$oldifs"; nexts="$norm_nexts"
    local pw=""
    while true; do
        ask "链密码 (回车保持/随机生成; 整条链同一个, 中转机/落地机/App 都填这个)" "$RELAY_PASSWORD"
        pw="$REPLY"
        [ -n "$pw" ] || pw=$(gen_password)
        if server_configured && [ "$pw" = "$PASSWORD" ]; then
            echo "链密码不能与本机服务端密码相同, 换一个"
            continue
        fi
        break
    done
    if [ "$transport" != "udp" ] || [ "$up_eff" != "udp" ]; then
        # 非 UDP 生效伪装强制 obfs, 但原伪装配置保留, 切回 UDP 自动恢复原伪装
        DISG_TMP="${RELAY_DISG:-look:www.bing.com:443}"
        echo "伪装: 监听 $transport / 上行 $up_transport 生效强制 obfs (look QUIC 只走 UDP), 原伪装配置 $DISG_TMP 保留, 切回 UDP 恢复; 落地机那边生效伪装须一样; 安全组只放行 $(relay_sg_proto "$transport") $port-$(seg_end "$port" "$count")"
    else
        ask_relay_disguise || return 1
    fi
    relay_tx_begin || return 1
    # tx_begin 会 load_conf 覆盖上面选的值? 不会: 选的值都在局部变量, 这里才写入全局
    RELAY_PORT="$port"; RELAY_COUNT="$count"; RELAY_NEXT="$nexts"
    RELAY_PASSWORD="$pw"; RELAY_DISG="$DISG_TMP"; RELAY_DROPPED=0
    RELAY_TRANSPORT="$transport"; RELAY_UP_TRANSPORT="$up_transport"
    RELAY_MODE=middle
    FORCE_SAVE_RELAY=1; RELAY_CONF_CORRUPT=0
    SAVE_CREATE_RELAY=1; save_relay_conf || { relay_tx_rollback middle; return 1; }
    apply_relay middle
}

# 链入口开关: 开=服务端另开 UDP 口接中转机 (直连照常); 关=撤入口, 配置保留。
toggle_carry() {
    load_conf
    if relay_has_exit && server_configured; then
        echo "关链入口会重启服务端, 直连会断一下自动重连; 中转实例不重启"
        relay_tx_begin || return 1
        CARRY_ON=0
        SAVE_CREATE_RELAY=1; save_relay_conf || { relay_tx_rollback carry; return 1; }
        apply_relay carry
        return $?
    fi
    if relay_has_exit && ! server_configured; then
        echo "链入口是残留配置 (本机没装服务端, 未生效)。装服务端选 [1] 再选 1 后生效; 现在选此只清残留开关, 配置保留"
        relay_tx_begin || return 1
        CARRY_ON=0
        SAVE_CREATE_RELAY=1; save_relay_conf
        relay_tx_clear
        echo "残留链入口开关已关 (端口/链密码保留)"
        return 0
    fi
    server_configured || { echo "本机还没装服务端, 先选 [1] 安装服务端 (新装默认不带链, 菜单13开链入口)"; return 1; }
    echo "----- 打开链入口 (测试功能, 未真机验证) -----"
    echo "服务端另开一个 UDP 口接中转机; 开时服务端重启, 直连会断一下自动重连; 中转实例不重启"
    local cport=""
    while true; do
        ask "链入口端口 (中转机连这个端口, 回车用建议值, 一般是服务端+1000)" "$(suggest_carry_port)"
        case "$REPLY" in ''|*[!0-9]*) echo "端口无效, 填 1-65535"; continue;; esac
        REPLY=$(norm_num "$REPLY")
        if [ "$REPLY" -lt 1 ] || [ $((REPLY+PORTS-1)) -gt 65535 ]; then
            echo "端口无效: 链入口段 $REPLY-$(seg_end "$REPLY" "$PORTS") 超出 65535"; continue
        fi
        relay_conflict_check "$PORT" "$PORTS" "" "" "$REPLY" && { cport="$REPLY"; break; }
        echo "改个不重叠的链入口端口再填"
    done
    local pw=""
    while true; do
        ask "链密码 (回车保持/随机生成; 整条链同一个, 不能与服务端密码相同)" "$RELAY_PASSWORD"
        pw="$REPLY"
        [ -n "$pw" ] || pw=$(gen_password)
        if [ "$pw" = "$PASSWORD" ]; then
            echo "链密码不能与服务端密码相同, 换一个"
            continue
        fi
        break
    done
    relay_tx_begin || return 1
    RELAY_CARRY_PORT="$cport"; RELAY_PASSWORD="$pw"; CARRY_ON=1
    FORCE_SAVE_RELAY=1; RELAY_CONF_CORRUPT=0
    SAVE_CREATE_RELAY=1; save_relay_conf || { relay_tx_rollback carry; return 1; }
    apply_relay carry
}

# 链入口开着也能改链密码 (不用先关): 改完同步服务端单元, 本机中转开着也同步;
# 其它机器/App 须同步改, 改完重启会断一下。
change_chain_password() {
    load_conf
    if ! relay_has_middle && ! relay_has_exit; then
        echo "中转机和链入口都没开, 先选 2 开中转机或 3 开链入口再改链密码"
        return 1
    fi
    echo "----- 改链密码 (整条链同一个) -----"
    echo "改完本机中转/链入口单元同步新密码并重启 (断一下重连); 其它中转机/落地机/App 须同步改成新密码, 不改连不上"
    local pw=""
    while true; do
        ask "新链密码 (回车随机生成)" ""
        pw="$REPLY"; [ -n "$pw" ] || pw=$(gen_password)
        if server_configured && [ "$pw" = "$PASSWORD" ]; then
            echo "链密码不能与服务端密码相同, 换一个"; continue
        fi
        break
    done
    relay_tx_begin || return 1
    RELAY_PASSWORD="$pw"
    SAVE_CREATE_RELAY=1; save_relay_conf || { relay_tx_rollback both; return 1; }
    echo "新链密码: $pw"
    apply_relay both
}

# 改中转程序版本 (统一策略的显式入口): 下载对应档 middle 并重写单元重启;
# 失败回滚二进制/记录, 不报成功。
change_middle_profile() {
    load_conf
    echo "----- 中转程序版本 -----"
    echo "当前记录 $(middle_profile_eff), 实际 $(middle_bin_version); 中转程序须与下一跳同代 (310 与 301 空口不互通)"
    echo " 1. 314.75 (默认, 配 310 落地/下一跳, 与 312/313/314 互通)"
    echo " 2. 314.72 (配 310 落地/下一跳, 与 312/313/314 互通)"
    echo " 3. 314.03 (配 310 落地/下一跳, 与 312/313 互通)"
    echo " 4. 313.90 (配 310 落地/下一跳, 与 312/313 互通)"
    echo " 5. 313.71 (配 310 落地/下一跳, 与 312/313 互通)"
    echo " 6. 313.43 (配 310 落地/下一跳, 与 312/313 互通)"
    echo " 7. 313.34 (配 310 落地/下一跳, 与 312/313 互通)"
    echo " 8. 313.33 (配 310 落地/下一跳, 与 312/313 互通)"
    echo " 9. 313.05 (配 310 落地/下一跳, 与 312 互通)"
    echo " 10. 312.25 (配 310 落地/下一跳)"
    echo " 11. 301.01 (配 301 落地/下一跳)"
    echo " 0. 返回"
    ask "选择" "0"
    local target=""
    case "$REPLY" in
        1) target=314.75;; 2) target=314.72;; 3) target=314.03;; 4) target=313.90;; 5) target=313.71;; 6) target=313.43;; 7) target=313.34;; 8) target=313.33;; 9) target=313.05;; 10) target=312.25;; 11) target=301.01;; 0) return 0;;
        *) echo "无效选择: 填 1 / 2 / 3 / 4 / 5 / 6 / 7 / 8 / 9 / 10 / 11 / 0, 输错不默认"; return 1;;
    esac
    if [ "$target" = "$(middle_profile_detected)" ] && [ -x "$BIN_MIDDLE" ]; then
        # 记录与实际不一致时顺手把记录修回实际版本, 防以后一键更新按错记录静默升/降档
        update_relay_conf_key MIDDLE_PROFILE "$target" || echo "提醒: 中转记录版本写失败, 以二进制实际版本 $target 为准"
        echo "已是 $target"; return 0
    fi
    tx_begin || { die "事务快照失败, 没改中转版本"; return 1; }
    install_deps || { die "依赖安装失败"; tx_rollback; return 1; }
    if ! download_bin middle "$target"; then
        echo "中转程序 $target 没装成, 保持原版本"
        tx_rollback; return 1
    fi
    load_conf
    if relay_has_middle; then
        if restart_relay_if_on; then
            echo "中转程序已切到 $target 并运行中 (下一跳须同代, 异代连不上)"
        else
            echo "中转程序已下载 $target, 但单元/重启失败, 不报切换成功; 菜单 [13] 选 4 修"
            tx_clear; return 1
        fi
    else
        echo "中转程序已切到 $target (中转配置关着, 开中转时生效)"
    fi
    tx_clear
    return 0
}

# 中转 FEC/CC/firewall 单独开关 (只装中转也能改; 默认跟随服务端, 改后单独记录)
toggle_relay_fec_cc() { # fec|cc|firewall
    load_conf
    local which="$1" cur
    if [ "$which" = "fec" ]; then cur=$(relay_fec_eff); elif [ "$which" = "firewall" ]; then cur=$(relay_firewall_eff); else cur=$(relay_cc_eff); fi
    local new=1; [ "$cur" = "1" ] && new=0
    relay_tx_begin || return 1
    if [ "$which" = "fec" ]; then RELAY_FEC="$new"; elif [ "$which" = "firewall" ]; then RELAY_FIREWALL="$new"; else RELAY_CC="$new"; fi
    SAVE_CREATE_RELAY=1; save_relay_conf || { relay_tx_rollback middle; return 1; }
    echo "中转 $(echo "$which" | tr a-z A-Z) 已设为 $(onoff "$new") (单独记录, 不再跟随服务端; 改回跟随需手动删 relay-config 里对应行)"
    [ "$which" = "firewall" ] && echo "firewall 关只给313.05/313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75中转程序传 -firewall=false (当前中转 $(middle_profile_detected)); 旧版不传, 升到313后自动生效"
    if relay_has_middle; then
        apply_relay middle
    else
        relay_tx_clear
        echo "中转配置关着, 开中转时生效"
    fi
}

close_middle() {
    load_conf
    relay_has_middle || { echo "中转机本来就关着"; return 0; }
    echo "关中转机会停中转实例, 已有链连接会断; 链入口/服务端不重启"
    relay_tx_begin || return 1
    RELAY_MODE=none
    SAVE_CREATE_RELAY=1; save_relay_conf || { relay_tx_rollback middle; return 1; }
    apply_relay middle
}

do_relay_menu() {
    menu_open_cleanup
    while true; do
        load_conf
        echo
        echo "----- 中转设置: 官方加密链 (测试功能, 未真机验证) -----"
        [ "${RELAY_LEGACY_FORWARD:-0}" = "1" ] && echo "提醒: 旧的单纯转发已删并清理; 要中转请选中转机, 服务端开链入口接中转机"
        echo "当前: $(relay_disp)"
        echo "中转程序: $(middle_bin_version) (记录 $(middle_profile_eff), 须与下一跳同代)"
        relay_status_line
        echo " 1. 关中转机 (只停中转实例, 链入口/服务端不重启; 配置保留)"
        echo " 2. 中转机 (本机当中转, 一条链转给出口组; App 填本机 IP + 链密码 + 传输/伪装; 可与本机服务端共存, 只装中转也能用)"
        if relay_has_exit && server_configured; then
            echo " 3. 链入口: 当前配置开 (选此关掉, 撤 UDP 入口, 服务端重启断一下; 配置保留可重开)"
        elif relay_has_exit; then
            echo " 3. 链入口: 残留配置 (本机没装服务端未生效; 选此清残留开关, 配置保留)"
        else
            echo " 3. 链入口: 当前关 (选此打开, 服务端另开 UDP 口接中转机; 新装默认不带链, 选此开链入口时再填端口/链密码, 开时服务端重启断一下)"
        fi
        echo " 4. 应用/重启中转 (中转机和链入口各自独立应用, 一边失败不连坐另一边)"
        echo " 5. 改链密码 (链入口/中转开着也能改, 改完同步本机单元; 其它机器/App 须同步改)"
        echo " 6. 中转程序版本 (当前 $(middle_profile_eff); 314.75/314.72/314.03/313.90/313.71/313.43/313.34/313.33/313.05/312.25/301.01, 须与下一跳同代)"
        echo " 7. 中转 FEC (当前 $(onoff "$(relay_fec_eff)")$([ -z "${RELAY_FEC:-}" ] && echo ", 跟随服务端"); 只装中转也能改)"
        echo " 8. 中转 CC (当前 $(onoff "$(relay_cc_eff)")$([ -z "${RELAY_CC:-}" ] && echo ", 跟随服务端"); 只装中转也能改)"
        echo " 9. 中转 firewall 官方防火墙 (当前 $(onoff "$(relay_firewall_eff)")$([ -z "${RELAY_FIREWALL:-}" ] && echo ", 跟随服务端"); 官方默认开, 关只给313.05/313.33/313.34/313.43/313.71/313.90/314.03/314.72/314.75中转程序传 -firewall=false; 只装中转也能改)"
        echo " 0. 返回"
        echo "说明: 已装的服务端/中转监听/链入口三段端口不能重叠; 没装服务端就不占服务端段。"
        echo "出口组填多个=官方故障转移 (主出口挂了切备选, 不分流)。"
        echo "链密码整条链同一个: 中转机、落地机、App 都填同一个; App 连接密钥填落地服务端密码。"
        echo "传输分两段分别设: 监听(接App) UDP/faketcp/auto, 上行(去下一跳) 跟随/UDP/faketcp/auto; 跟随=不传 -up-transport 参数按官方默认; 客户端/上级中转端选faketcp时，客户端或者上级中转端必须有root权限; 链入口只收UDP, 上行须UDP才能直达落地。"
        echo "伪装中转机与落地机须一致 (含无伪装), 不一致连不上; 非UDP生效强制obfs, 原伪装配置保留切回UDP恢复。"
        echo "安全组不过开: 链入口只放中转机IP, 中转监听按传输只放需要的协议/端口段。"
        ask "选择" "0"
        case "$REPLY" in
            1) close_middle;;
            2) ask_relay_middle;;
            3) toggle_carry;;
            4) if relay_has_middle || relay_has_exit; then apply_relay both
               else echo "中转机和链入口都没开, 先选 2 开中转机或 3 开链入口"; fi;;
            5) change_chain_password;;
            6) change_middle_profile;;
            7) toggle_relay_fec_cc fec;;
            8) toggle_relay_fec_cc cc;;
            9) toggle_relay_fec_cc firewall;;
            0) return;;
            *) echo "无效选择";;
        esac
    done
}

do_restart() {
    load_conf
    local has_srv=0 has_mid=0
    server_configured && has_srv=1
    { relay_has_middle || [ -x "$BIN_MIDDLE" ]; } && has_mid=1
    if [ "$has_srv" = "0" ] && [ "$has_mid" = "0" ]; then echo "未安装，先选 [1]"; return; fi
    local choice=3
    if [ "$has_srv" = "1" ] && [ "$has_mid" = "1" ]; then
        echo "重启哪个? (重启会断一下连接, 客户端自动重连)"
        echo " 1. 服务端"
        echo " 2. 中转"
        echo " 3. 都重启"
        echo " 0. 返回"
        ask "选择" "3"; choice="$REPLY"
    elif [ "$has_mid" = "1" ]; then
        choice=2
    else
        choice=1
    fi
    case "$choice" in
        0) return;;
        1|2|3) ;;
        *) echo "无效选择"; return;;
    esac
    if [ "$choice" = "1" ] || [ "$choice" = "3" ]; then
        if [ "$has_srv" = "1" ]; then
            if relay_conflict_check "$PORT" "$PORTS" "-" "-" "-"; then
                if write_service && svc_restart_wait; then
                    echo "服务端已重启，运行中"
                else
                    echo "服务端单元/重启失败，看日志 [9]"
                fi
            else
                echo "没重启服务端: 服务端端口段无效, 先菜单 [7] 改端口 (中转未动)"
            fi
        fi
    fi
    if [ "$choice" = "2" ] || [ "$choice" = "3" ]; then
        if relay_has_middle; then
            restart_relay_if_on || echo "中转重启失败 (看上面), 日志菜单 [9]"
        elif [ "$has_mid" = "1" ]; then
            echo "中转配置关着, 没重启中转 (菜单 [13] 开中转)"
        fi
    fi
}

# 日志菜单简化 (li 选定): 只留服务端日志完整版最近100行 (永远不过滤,
# 不分详细日志开关形态, paths/fec 原样保留, 最新在最下面)、中转日志、
# 详细日志开关。显示层只读 journal/日志文件, 绝不删除/截断/改写原日志。
show_server_log() {
    local _raw="" _raw_latest=""
    if is_systemd && [ -f "$SYSTEMD_DIR/tsubasa.service" ]; then
        _raw=$(journalctl -u tsubasa --no-pager -n 100 2>/dev/null)
    elif [ -f "$LOG" ]; then
        _raw=$(tail -n 100 "$LOG" 2>/dev/null)
    else
        echo "无服务端日志"; return
    fi
    _raw_latest=$(printf '%s\n' "$_raw" | tail -n 1 | sed -n 's/^\([0-9]\{4\}\/[0-9]\{2\}\/[0-9]\{2\} [0-9:]\{8\}\).*/\1/p')
    echo "----- 服务端日志完整版 (详细日志 -v: $(onoff "$VERBOSE"); 最近100行原始日志, 不过滤, 最新在最下面, 含 paths/fec; 原日志不动) -----"
    if [ -n "$_raw" ]; then
        printf '%s\n' "$_raw"
    else
        echo "暂无日志行: 原始日志为空, 重试连接后再选 1 看。"
    fi
    echo "----- 原始日志最新行: ${_raw_latest:-无} -----"
}

toggle_verbose_log() {
    server_configured || { echo "未安装服务端，先选 [1]"; return; }
    load_conf
    [ "$VERBOSE" = "1" ] && VERBOSE=0 || VERBOSE=1
    echo "详细日志 -v 已$(onoff "$VERBOSE"): $([ "$VERBOSE" = "1" ] && echo "服务端重启后日志打握手/session/监听详情, 回菜单 [9] 选 1 看完整版最近100行 (不过滤); 查完选 3 关掉" || echo "恢复普通日志, [9] 选 1 看完整版最近100行 (不过滤)")"
    apply_settings
}

do_log() {
    while true; do
        load_conf
        local has_mid=0
        { relay_has_middle || [ -x "$BIN_MIDDLE" ]; } && has_mid=1
        echo
        echo "----- 日志 -----"
        echo " 1. 服务端日志 (完整版, 最近100行原始日志最新在最下面, 不过滤, 含 paths/fec; 原日志不动)"
        echo " 2. 中转日志"
        echo " 3. 详细日志 -v 开关 (当前 $(onoff "$VERBOSE"), 默认关; 切换自动重启服务端, 开时打握手到达/拒绝/session up/监听 socket, 排查连不上时开, 查完关掉免刷屏)"
        echo " 0. 返回"
        ask "选择" "1"
        case "$REPLY" in
            1) show_server_log;;
            2) if [ "$has_mid" = "1" ]; then
                   echo "----- 中转日志 -----"
                   if is_systemd && [ -f "$SYSTEMD_DIR/tsubasa-middle.service" ]; then
                       journalctl -u tsubasa-middle --no-pager -n 50
                   elif [ -f "$LOG" ]; then
                       tail -n 50 "$LOG"
                   else
                       echo "无中转日志 (中转单元缺失时菜单 [13] 选 4 重写应用)"
                   fi
               else
                   echo "没装中转, 无中转日志"
               fi;;
            3) toggle_verbose_log;;
            0) return;;
            *) echo "无效选择";;
        esac
    done
}

do_uninstall() {
    echo "卸载范围 (删前明说):"
    echo " - 服务端+中转+旧转发: systemd 与 OpenRC 两套单元都删 (含另一套残留), 并确认进程真退出"
    echo " - 旧 NAT 规则: nft 表 tsubasa_relay、iptables TSU_RELAY_PRE/POST 全删"
    echo " - 二进制 $BIN、$BIN_MIDDLE、旧转发脚本; 配置目录 $CONF_DIR 全删 (含中转/链密码/快照)"
    echo " - swapfile $SWAPFILE 及 fstab 行; 不动系统包, 快捷命令 ts 保留"
    ask "确认卸载？(y/N)" "N"
    case "$REPLY" in y|Y) ;; *) echo "已取消"; return;; esac
    local rc=0
    svc stop 2>/dev/null
    relay_svc tsubasa-middle stop; relay_svc tsubasa-middle disable
    if is_systemd; then
        systemctl disable tsubasa >/dev/null 2>&1
        systemctl disable tsubasa-middle >/dev/null 2>&1
    fi
    if is_alpine; then
        rc-update del tsubasa default >/dev/null 2>&1
        rc-update del tsubasa-middle default >/dev/null 2>&1
    fi
    legacy_forward_cleanup
    cleanup_middle_instances || rc=1
    rm -f "$SYSTEMD_DIR/tsubasa.service" "$SYSTEMD_DIR/tsubasa-middle.service" "$SYSTEMD_DIR"/tsubasa-middle-*.service
    rm -f "$SYSTEMD_DIR/tsubasa-relay.service" "$SYSTEMD_DIR/tsubasa-relay-watch.service"
    rm -f "$INITD_DIR/tsubasa" "$INITD_DIR/tsubasa-middle" "$INITD_DIR"/tsubasa-middle-*
    rm -f "$INITD_DIR/tsubasa-relay" "$INITD_DIR/tsubasa-relay-watch" /run/tsubasa.pid /run/tsubasa-middle.pid /run/tsubasa-relay-watch.pid
    is_systemd && systemctl daemon-reload >/dev/null 2>&1
    tun_pids() { pgrep -f "^$BIN -mode" 2>/dev/null; }
    wait_pids_gone "服务端" tun_pids || rc=1
    rm -f "$BIN_MIDDLE" "$BIN"
    rm -rf "$CONF_DIR"
    if [ -f "$SWAPFILE" ]; then
        swapoff "$SWAPFILE" 2>/dev/null
        rm -f "$SWAPFILE"
        sed -i "\#$SWAPFILE#d" /etc/fstab 2>/dev/null
    fi
    if [ "$rc" = "0" ]; then
        echo "已卸载（两套 init 单元/旧 NAT/二进制/配置全删, 进程已确认退出; 快捷命令 ts 保留）"
    else
        echo "卸载完成但有进程没退干净 (见上面), 手动 kill 孤儿进程后再确认"
    fi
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
    # 版本逐段比 (9.7.24 > 9.7.23), 不能 a+0 把第三段丢了
    ver_cmp=$(awk -v a="${remote_ver:-0}" -v b="$SCRIPT_VERSION" 'BEGIN{n=split(a,A,"."); m=split(b,B,"."); k=(n>m?n:m); for(i=1;i<=k;i++){x=A[i]+0; y=B[i]+0; if(x<y){print -1; exit} if(x>y){print 1; exit}} print 0}')
    if [ "$ver_cmp" = "-1" ]; then
        echo "远端拉到旧版 v${remote_ver:-?} (缓存未刷新), 当前 v$SCRIPT_VERSION 继续"
        rm -f "$tmp"; install_shortcut; return
    fi
    if [ "$ver_cmp" = "0" ]; then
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
    menu_open_cleanup
    while true; do
        echo
        echo "===== tsubasa 协议服务端 管理菜单 v$SCRIPT_VERSION ====="
        echo "https://github.com/bigcow666/tsuxray"
        echo "快捷命令: 敲 ts 打开本菜单"
        load_conf
        if installed; then
            if [ -n "$MIGRATED" ]; then echo "状态: 已安装服务端（旧版迁移），端口 $PORT，中转 $(relay_disp)"; else echo "状态: 已安装服务端，端口 $PORT，中转 $(relay_disp)"; fi
        elif server_broken; then echo "状态: 服务端已配置但二进制/单元缺失待修复 (选 [1] 修复沿用原密码)，中转 $(relay_disp)"
        elif legacy_installed; then echo "状态: 已安装（旧版迁移待确认，选 [1] 沿用旧密码端口）"
        elif relay_only || relay_has_middle; then echo "状态: 只装了中转，没装服务端 (装服务端选 [1] 再选 1)，中转 $(relay_disp)"
        else echo "状态: 未安装"; fi
        installed && warn_old_profile_security
        echo " 1. 安装/更新 (选装服务端/中转端/都装)"
        if relay_only; then
            echo " 2. 一键更新中转程序 ($(middle_profile_eff); 本机是中转机, 只更新中转并重写单元, 不装服务端)"
        else
            echo " 2. 一键更新到最新版 ($LATEST_PROFILE; 服务端+中转一起更新, look开着时伪装站改auto自动选, 只装中转时只更新中转)"
        fi
        echo " 3. 查看状态与导入链接"
        echo " 4. 功能设置 (多端口/max-rate/look/端口跳跃时间 等)"
        load_conf
        [ "$STREAMS" = "1" ] && echo " 5. Streams 切换 (当前开, TCP 走 streams)" || echo " 5. Streams 切换 (当前关, TCP 进 FEC)"
        echo " 6. 换密码"
        echo " 7. 换端口"
        echo " 8. 重启 (服务端/中转可选)"
        echo " 9. 日志 (服务端日志/中转/详细日志开关)"
        echo " 10. 卸载"
        if [ "$PORTS" = "1" ]; then echo " 11. 一键切换多端口/单端口 (当前单端口, 选后选数量切多端口, 默认上次 $LAST_PORTS 个)"; else echo " 11. 一键切换多端口/单端口 (当前多端口 $PORTS 个, 选后切单端口)"; fi
        echo " 12. 切换内核 $LATEST_PROFILE/314.72/314.03/313.90/313.71/313.43/313.34/313.33/313.05/312.25/301.01 (当前 $PROFILE, 服务端各档分开存, 中转/链入口不丢)"
        echo " 13. 中转设置 (中转机/链入口/链密码/中转版本, 当前 $(relay_disp), 中转程序 $(middle_profile_eff))"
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
            13) do_relay_menu;;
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
