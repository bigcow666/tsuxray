#!/usr/bin/env python3
"""从核心 knownKeys 自动生成 App 参数表 AdvParams.java。

核心加新键 -> 重跑本脚本, App 参数表自动跟上; 中文标签在
scripts/labels.json, 没有标签的新键先显示键名。
校验 (任一不过直接报错退出, 不写文件):
- knownKeys 解析不到/太少: 上游格式变了, 人工核对再改正则
- skip 名单里的键必须都在 knownKeys 里 (防名单过期)
- 身份/App 管理类键 (password/token/secret/server/control/
  subscription/nodes/exits 等字样) 必须在 skip 名单里,
  上游新加这类键不会被自动放进参数表
- labels.json 的键必须是参数表子集, type 只能 s/b/i/f/l/r
"""
import re, json, pathlib, sys

root = pathlib.Path(__file__).resolve().parent.parent
_candidates = [root / "yamabiko/internal/yamabiko/main.go",
               root / "core/yamabiko/internal/yamabiko/main.go"]
_main_path = next((c for c in _candidates if c.exists()), None)
if _main_path is None:
    sys.exit(f"错误: 找不到 yamabiko main.go, 试过 {_candidates}")
main_go = _main_path.read_text()
m = re.search(r"var knownKeys = map\[string\]bool\{(.*?)\n\}", main_go, re.S)
if not m:
    sys.exit("错误: main.go 里找不到 knownKeys, 上游格式可能变了")
keys = re.findall(r'"([\w.-]+)":\s*true', m.group(1))
if len(keys) < 50:
    sys.exit(f"错误: knownKeys 只解析出 {len(keys)} 个, 格式可能变了")
if len(set(keys)) != len(keys):
    sys.exit("错误: knownKeys 有重复键")

labels = json.loads((root / "scripts/labels.json").read_text())
# 身份/App 管理键不进参数表 (节点表单/开关另有入口)
skip = {"password", "via-password", "server", "tun-addr", "tun", "exits", "active",
        "control", "control-token", "nodes",
        "subscription.url", "subscription.updated", "subscription.nodes",
        "android.mode", "android.rules", "android.smart-domains",
        "android.direct-domains",
        "fec.enabled", "cc.enabled", "obfs.enabled", "streams.tcp",
        "streams.udp", "transport", "socks-listen", "route.domestic",
        "route.refresh",
        # 死键/桌面专属/身份类: 安卓参数表不暴露 (3868 口径)
        "cc.compete", "tcp-sni", "tcp-insecure", "mode", "let-in",
        "names.at-once", "mesh.dir", "mesh.find", "failover", "diag",
        # 314.72 新功能不上 App UI (3909 处置): ads 默认 off 不暴露,
        # route.mode/lane 核心合入不暴露, route.auto 安卓入口拒绝 false
        "ads.level", "ads.lists", "ads.allow", "route.mode", "route.auto",
        # server-ports 在 MainActivity advToml 白名单另有入口, 参数表不重复
        # (3904 表即无此行; 此前守卫误报致生成器在基线就跑不通)
        "server-ports", "android.pure-v6"}  # pure-v6 节点开关另有入口
stale = skip - set(keys)
if stale:
    sys.exit(f"错误: skip 名单有 knownKeys 里不存在的键 {sorted(stale)}, 名单过期先核对")

# 身份类字样守卫: 新键带这些字样又不在 skip 里 -> 停下人工确认
identity = re.compile(
    r"password|passwd|token|secret|credential|private|server|control|"
    r"subscription|nodes?|exits?|active|listen|auth|key$|\.key\b", re.I)
suspect = [k for k in keys if k not in skip and identity.search(k)]
# socks.no-key/socks.allow 是桌面参数 (标签已注明安卓不生效), 明确放行
suspect = [k for k in suspect if k not in ("socks.no-key", "socks.allow")]
if suspect:
    sys.exit(f"错误: 疑似身份/App 管理键 {suspect} 不在 skip 名单, 人工确认后再跑")

rows = []
# 参数表顺序以 labels.json 为准 (人工排版), 无标签新键按 knownKeys 顺序追加
ordered = [k for k in labels if k in keys and k not in skip]
ordered += [k for k in keys if k not in skip and k not in labels]
for k in ordered:
    lab = labels.get(k, {})
    t = lab.get("type", "s")
    if t not in "sbifl r".replace(" ", ""):
        sys.exit(f"错误: {k} 的 type={t} 不在 s/b/i/f/l/r")
    rows.append((k, lab.get("label", k), t))
extra_labels = set(labels) - {r[0] for r in rows}
if extra_labels:
    sys.exit(f"错误: labels.json 有参数表外的键 {sorted(extra_labels)}")

out = ["package cc.bgb.tsuxray;", "",
       "// 自动生成: scripts/gen-adv-params.py 从核心 knownKeys 生成, 不要手改。",
       "final class AdvParams {",
       "    static final String[][] TABLE = {"]
for k, label, t in rows:
    out.append(f'        {{"{k}", {json.dumps(label, ensure_ascii=False)}, "{t}"}},')
out += ["    };", "}"]
_out_candidates = [root / "app-src/cc/bgb/tsuxray/AdvParams.java",
                   root / "app/cc/bgb/tsuxray/AdvParams.java"]
_out_path = next((c for c in _out_candidates if c.parent.exists()), None)
if _out_path is None:
    sys.exit(f"错误: 找不到 AdvParams.java 目录, 试过 {_out_candidates}")
_out_path.write_text("\n".join(out) + "\n")
print(f"{len(rows)} 个参数 -> AdvParams.java (knownKeys {len(keys)}, skip {len(skip)})")
