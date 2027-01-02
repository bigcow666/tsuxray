# Settings

Every setting of `yamabiko.toml`. The panel's *Settings* page has the same ones as forms, so most people never
need this page. A file to start from, with all of them in it, is
[`yamabiko.example.toml`](../yamabiko.example.toml).

- [The file](#the-file)
- [Servers](#servers)
- [A server's link](#a-servers-link)
- [What goes where](#what-goes-where)
- [Names](#names)
- [The line](#the-line)
- [This device](#this-device)
- [Your own machines](#your-own-machines)
- [The proxy](#the-proxy)
- [Control and log](#control-and-log)
- [Older ways to write something](#older-ways-to-write-something)

## The file

**Where it is.** Where yamabiko was made a service, which the panel does on macOS and Linux and with *Start
with Windows*, the service has a file of its own:

| | |
|---|---|
| Windows | `C:\ProgramData\yamabiko\yamabiko.toml` |
| macOS | `/Library/Application Support/yamabiko/yamabiko.toml` |
| Linux | `/var/lib/yamabiko/yamabiko.toml` |

Otherwise it is the one that `-config` names, or `yamabiko.toml` in the current folder, or
`/etc/tsubasa/yamabiko.toml`.

**What belongs to it lies beside it**: this device's place in [your network](#your-own-machines) (`mesh`) and
in what others share with you (`shared`), your answers where a rule asks first (`asked.json`), and the lists
and scripts that rules name. When yamabiko becomes a service, the lists go along. Copy `mesh`, `shared`,
`asked.json` and your scripts from beside the old file to beside the service's, and start yamabiko again.

**How it is written.** Settings that belong to no section come first. A name with a dot here, as
`fec.enabled`, is a section and a setting:

```toml
[fec]
enabled = true
```

Text stands in quotes, and a time is text: `"15s"`, `"30m"`, `"24h"`. A list may take several lines.
`yamabiko -config FILE -check` says what is wrong with a file. A name that it does not know is an error, so a
slip of the pen does not go unnoticed.

**When a change counts.** What you save in the panel counts at once, and open connections go on. A file that
you edit by hand is read when yamabiko next starts. These wait for the next start either way: `mode`,
`socks-listen`, `tun`, `tun-addr`, `tun-mtu`, `route.auto`, `route.ipv6`, `conn-window`, `control`,
`names.enabled`, `names.remember`.

In the tables, the second column is what holds when a setting is left out.

## Servers

| setting | left out | |
|---|---|---|
| `nodes` | | your servers, each by its [link](#a-servers-link). `[]` for a device that only reaches [your own machines](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/machines.md) |
| `active` | the first that answers | the server to use, by its name. One of your own machines is `"attic.internal"`, or `"home>attic.internal"` by way of another. A [lane's](routing.md#several-servers-at-once) name, or `"country:jp"`, has several of them in use |
| `lanes.NAME` | | a name for one server or several, to use in rules: `video = ["home", "office"]` under `[lanes]`, or `"country:jp"` for all that come out in Japan. Of several, the nearest that answers; with `"by:site"` or `"by:connection"` among them all at once ([more](routing.md#several-servers-at-once)). With `"goes:last"` what goes by it has what all else leaves ([more](routing.md#what-nobody-waits-for)) |
| `server-ports` | any | use only these UDP ports of the servers, and all of them: `[443, 8443]` |
| `ask-where` | `true` | ask for one small page through each server that is used, `https://1.1.1.1/cdn-cgi/trace`: it tells in which country the server comes out and how far sites are from it, for [the choice of the nearest](routing.md#several-servers-at-once) |
| `subscription.url` | | an `https` address with a list of links. Fetching it again replaces what it gave before and keeps servers that you added yourself. The panel fetches it; `updated` and `nodes` in the same section are its notes |

## A server's link

```
tsubasa://PASSWORD@server.example:15300?obfs=tls&ip=10.9.0.0/24#home
```

The server prints it. After the `#` is the server's name, which you can choose. The parts after the `?` are
joined by `&`:

| part | |
|---|---|
| `obfs=tls` | nothing in the packets says what they are |
| `look=quic` | in its place: [look like a browser](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/difficult-networks.md#look-like-a-browser). With `transport=faketcp` it is `look=tls` |
| `sni=www.example.org` | with a look: the website to look like. Several with commas |
| `hello=browser` | with a look: the server is of version 313 or later, so nothing has to be tried first |
| `transport=faketcp-auto` | [go as TCP](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/difficult-networks.md#go-as-tcp) where that does better; `faketcp`: always |
| `ports=443,8443` | as `server-ports`, for this server alone |
| `also=2001:db8::7` | another address of the same server, or `ADDRESS:PORT` of a machine that forwards to it. The best of them is used, or as many at once as `paths` says. Several with commas |
| `via=PASSWORD` | the address is that of a machine in between, and this is the password there. That machine cannot read what it passes on |
| `ip=10.9.0.0/24` | the server's network, from which yamabiko takes `tun-addr` at the first start |

A sign in the password that is no letter or digit is written as in a web address: a space is `%20`.

## What goes where

[Routing](routing.md) explains how these work together.

| setting | left out | |
|---|---|---|
| `route.rules` | none | what goes where, one rule after another: `["suffix,example.com,direct", "app,game.exe,office"]` |
| `route.mode` | `"rules"` | `"global"`: everything goes by the server in use, whatever the rules say. Only `route.direct` and the networks you are in stay outside |
| `route.domestic` | `"cn"` | your country, by its two-letter code. Its networks stay outside the tunnel. `"none"` for no country |
| `route.direct` | none | more networks that stay outside: `["198.51.100.0/24"]` |
| `route.ipv6` | `"block"` | IPv6 to the internet is refused, and programs take IPv4. `"tunnel"` carries it, and needs an IPv6 address in `tun-addr`. `"direct"` lets it out beside the tunnel |
| `route.refresh` | `"24h"` | how old a list fetched from an address may get. `"0s"` fetches it once |
| `route.geosite` | the community's | another file of categories, beside this one or at an `https` address |
| `ads.level` | `"off"` | adverts and trackers are blocked: `"standard"`, or `"ultra"` for what reports about you as well. [What that does](routing.md#adverts) |
| `ads.lists` | none | more lists of names to block, each an `https` address or a file beside this one |
| `ads.allow` | none | sites that are open all the same, each with all under it: `["example.com"]` |
| `route.auto` | `true` | `false`: yamabiko makes its network adapter and sets no routes and no DNS. For [a router that sets its own](systems.md#a-router-that-sets-its-own-routes) |
| `route.split` | `"system"` | on a phone: `"client"` has yamabiko sort packets itself, in place of the system |
| `streams.tcp` | `true` | downloads stay fast on a bad line. `false` sends TCP packet by packet |
| `streams.udp` | `false` | `true`: the server opens UDP connections itself. For a server that cannot forward packets; games and calls then rarely connect directly |
| `streams.http3` | `false` | `true` lets browsers use HTTP/3. Without it they use TCP, which is faster here |

## Names

yamabiko reads the DNS questions on this device and decides by the name where a connection goes.

| setting | left out | |
|---|---|---|
| `dns` | `["1.1.1.1", "8.8.8.8"]` | who is asked, through the tunnel. `[]` leaves the system's DNS as it is |
| `names.domestic` | for `cn` `["223.5.5.5", "119.29.29.29"]`, else your network's own | who is asked for names that go direct, outside the tunnel |
| `names.auto` | `true` | find out by a question through the tunnel whether a site that no rule names is one of your country |
| `names.probe` | `["8.8.8.8", "8.8.4.4"]` | who is asked that. It has to be a resolver that takes a client's network into account |
| `names.subnet` | a network of your country | the network to ask as, from `/16` to `/24` |
| `names.at-once` | `true` | do not wait for DNS when a name is new: the server connects by the name |
| `names.serve-stale` | `"1h"` | how long after its time an answer is still used while it is renewed. `"0s"` keeps none |
| `names.remember` | `true` | keep what was found out for the next start, encrypted |
| `names.enabled` | `true` | `false`: decide by address alone, and block no adverts |

In `names.domestic` and `names.probe` an address such as `"https://223.5.5.5/dns-query"` is asked over HTTPS.

## The line

| setting | left out | |
|---|---|---|
| `fec.enabled` | `false` | rebuild lost packets. **Have this on.** Every file that yamabiko writes has it |
| `paths` | `1` | how many routes to the server are used at once, up to 16. Try 4 on a line that loses a lot |
| `max-rate` | found out | your upload speed, as `"30M"`. With it, an upload does not make everything else wait |
| `conn-window` | `"32M"` | how much may arrive before programs have read it, for all downloads together. One gets half |
| `keepalive` | `"15s"` | how often an idle connection says something, so that routers do not forget it |
| `hop` | with a look `"15m"`, else never | how often to change to a new connection in a quiet moment. `"0"`: never |
| `renew-flows` | `true` | with a look: go on by a new connection where the network cuts one |
| `knock` | `true` | with a look: where the network cuts what your side begins, the server begins it, if that helps. Both ends have to be new |
| `reorder` | `true` | put packets back into order before programs see them |
| `reorder-hold` | `"40ms"` | how long to wait for a missing one |
| `reorder-depth` | `256` | how many packets to hold behind it |
| `mtu` | `1452` | the largest datagram on the line, in bytes |
| `calibrate` | `true` | find out which packet sizes the path drops, and avoid them |
| `pmtu` | `true` | find out the largest size that it carries |
| `window` | `"auto"` | the sizes to avoid, if you know them, with the IP header counted: `"340-560"` |
| `policy` | `"auto"` | how to avoid them: `"padup"` makes packets larger, `"split"` smaller |
| `fec.gen`, `fec.min`, `fec.target`, `fec.harq` | `16`, `0`, `0.001`, `true` | how repairs are made, for a server of version 312 or older. Newer ones find out for themselves |
| `cc.enabled` | `false` | an experiment: send at the speed measured on the path. Needs `cc` at the server too |

## This device

| setting | left out | |
|---|---|---|
| `tun-addr` | **needed** | this device's address in the tunnel, another one on each device: `"10.9.0.2/24"`. With IPv6: `"10.9.0.2/24,fd09::2/64"` |
| `let-in` | `false` | `true`: other devices of the same server may open connections to this one, if the server has `client-to-client` |
| `tun` | `"yamabiko0"` | what the network adapter is called. macOS gives its own name |
| `tun-mtu` | `1380` | the largest packet that the adapter takes |
| `mode` | by what is set | `"adapter"` or `"proxy"`, for a file that has the settings of both |
| `gateway.enabled` | `false` | serve [the other devices at home](home.md) (Linux) |
| `gateway.lan` | the private networks this device is on | which networks to serve |

## Your own machines

The panel writes these when a machine starts a
[network](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/machines.md) or joins one.

| setting | left out | |
|---|---|---|
| `mesh.dir` | none | the folder with this machine's key and what it knows of the others |
| `mesh.find` | `true` | look for a machine that has moved in BitTorrent's public directory, by sealed notes |

## The proxy

yamabiko can be a SOCKS5 and HTTP proxy in place of a network adapter ([more](home.md#as-a-proxy)). It then
needs no administrator rights and has no rules, and its servers are written in another way, with one password
for all:

```toml
socks-listen = "127.0.0.1:1080"
exits        = ["home=server.example:15300"]
password     = "a long random secret"

[fec]
enabled = true

[obfs]
enabled = true
```

| setting | left out | |
|---|---|---|
| `socks-listen` | | where the proxy listens. `"0.0.0.0:1080"` serves the devices at home too |
| `exits`, `server` | | the servers, as `"NAME=ADDRESS:PORT"`; `active` names one. Or, as `server`, one without a name |
| `password` | | the servers' password. `TSUBASA_PASSWORD` in the environment comes before it |
| `obfs.enabled` | `false` | what `obfs=tls` is in a link |
| `obfs.prefix` | by the transport | how each packet begins. Leave it out |
| `transport`, `look`, `look-name` | `"udp"`, none, chosen | what `transport`, `look` and `sni` are in a link |
| `socks-keys.DEVICE` | none | a key for each device at home. `yamabiko -new-key DEVICE` makes one |
| `socks.no-key` | none | devices that need no key, by their address |
| `socks.allow` | none | networks to serve beside the private ones. Those always need a key |
| `apps.smart-dns` | `"1.1.1.1"` | who is asked for names, through the tunnel |

`password`, `transport`, `look`, `look-name` and `[obfs]` are for `exits` alone. A server in `nodes` has all
of that in its link.

## Control and log

| setting | left out | |
|---|---|---|
| `control` | `"unix:yamabiko.sock"` | where yamabiko is [controlled](control.md): a file beside this one. `"127.0.0.1:9301"` lets every program on this device look, but not change anything. `""`: nowhere |
| `metrics` | off | an address that serves figures for Prometheus: `"127.0.0.1:9302"` |
| `verbose` | `false` | say more in the log |
| `report` | off | write the figures of each route to the log this often: `"1h"` |
| `autotune` | off | try this often which form of `obfs` loses less on the path |

## Older ways to write something

Still read, but no longer needed: `route.china-direct` (`route.domestic`), `apps.enabled` and `apps.direct`
(`app` rules). Read and without effect: `apps.smart`, `apps.proxy`, `cc.compete`, `tcp-sni`, `tcp-insecure`.
