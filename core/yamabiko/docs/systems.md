# Systems

Installing yamabiko on each system, where it keeps its files, and what is special there.

- [Windows](#windows)
- [macOS](#macos)
- [Linux](#linux)
- [OpenWrt](#openwrt)
- [Android](#android)
- [iPhone and iPad](#iphone-and-ipad)
- [FreeBSD](#freebsd)
- [Without the panel: a service](#without-the-panel-a-service)
- [A router that sets its own routes](#a-router-that-sets-its-own-routes)
- [Good to know on every system](#good-to-know-on-every-system)

## Windows

Windows 10 or 11. Unpack the archive where it is to stay and open `yamabiko_gui.exe`. Windows asks for
administrator rights when the tunnel starts, because it needs a network adapter.

- **Start with Windows** in the panel's menu makes yamabiko a service. It then starts before anybody signs in
  and asks for no rights again. Its files are in `C:\ProgramData\yamabiko`, the program is in
  `C:\Program Files\yamabiko`.
- **To remove it**, take it out of the services in the same menu and delete the folder. The configuration,
  with your servers' passwords, stays in `C:\ProgramData\yamabiko` until you delete that too.
- **Going as TCP** (`faketcp`) needs a driver. Take WinDivert 2.2.2 from its
  [releases](https://github.com/basil00/WinDivert/releases), and put `x64\WinDivert.dll` and
  `x64\WinDivert64.sys` beside `yamabiko.exe`. It is loaded only when fake-TCP is first used. Some games'
  anti-cheat refuses to run beside such a driver.
- **Another VPN** at the same time: yamabiko goes out by the physical network card, not through the other VPN.
  Two that both want all traffic do not get along.
- **A program that connects to an IPv6 address** waits about two seconds before it takes IPv4. That is Windows
  trying again.

## macOS

Unpack the archive and put `Yamabiko.app` into *Applications*. Apple does not know the developer, so the first
time macOS refuses to open it. Either run

```sh
xattr -dr com.apple.quarantine /Applications/Yamabiko.app
```

or open it, close the message, and allow it under *System Settings*, *Privacy & Security*, **Open Anyway**.

- **The first start** asks for an administrator's password and makes yamabiko a service. Later starts and
  updates do not ask. macOS may say that an item can now run in the background: this is it.
- **To remove it**, quit it and put the application into the Trash. The service goes too, within a quarter of a
  minute. The configuration, with your servers' passwords, stays in `/Library/Application Support/yamabiko`
  until you delete that too.
- **Files**: `/Library/Application Support/yamabiko` and `/Library/PrivilegedHelperTools/yamabiko`.
- **Rules by program are not available**, nor is the gateway for other devices. What is to go direct has to be
  named by site, list or network.

## Linux

**With a desktop**, take the archive that ends in `-panel`, unpack it where it is to stay, and open
`yamabiko_gui`. It puts itself among your applications. It needs GTK 3 and glibc 2.34, as Ubuntu 22.04, Debian
12 and RHEL 9 have. The first start asks for an administrator's password and makes yamabiko a service of
systemd.

**Without one**, see [below](#without-the-panel-a-service).

- **To remove it**, quit it and delete its folder. The service goes too, and the configuration stays in
  `/var/lib/yamabiko`.
- **Files**: `/var/lib/yamabiko`, `/usr/local/libexec/yamabiko` and `/etc/systemd/system/yamabiko.service`.
- **GNOME shows no tray icons** without the AppIndicator extension. The panel then closes with its window, and
  the tunnel stays up.
- **DNS** goes through systemd-resolved where that runs. Where it does not, yamabiko takes the questions of
  your programs by a firewall rule, and removes it when it stops.
- **In a container**, or as a proxy without root, let UDP sockets hold more, on the host:
  `sysctl -w net.core.rmem_max=8388608`.
- **A machine that nobody sits at** can run it with fewer rights:
  [`yamabiko.service`](../deploy/systemd/yamabiko.service) is a unit to start from. The panel makes a service of
  the same name: have one of the two.

## OpenWrt

yamabiko runs on the router itself and serves every device behind it. [A page of its own](openwrt.md) has the
steps.

## Android

Android 8 or later, on a phone with a 64-bit ARM processor, as nearly all have. Open the `.apk` and allow it
to be installed. It is a preview.

- **Choose which apps use the tunnel** under *Settings*, *Tunnel*. Rules by program are for computers.
- **Have it always on**: in Android's settings under *Network & internet*, *VPN*, yamabiko, turn on *Always-on
  VPN*. *Block connections without VPN* also keeps apps off the network while yamabiko is off.
- **Private DNS**: if you have named a resolver there, Android asks it directly. yamabiko then takes the names
  from the connections.
- **Going as TCP** is not possible on a phone. A server set to it is reached over UDP.
- **If the VPN stops when you swipe yamabiko away**, or after a while in the background, the phone's maker
  ends apps to save battery. Allow yamabiko to start by itself and to run in the background without limits.
  Every maker calls that something else: [dontkillmyapp.com](https://dontkillmyapp.com) has the steps for
  each. Until then opening yamabiko and turning it on is enough.

## iPhone and iPad

iOS 16 or later. It is a preview, and not in the App Store. The release has an unsigned package, which can be
installed

- with a paid Apple Developer membership: sign the app and its extension with identifiers of your own, each
  with the Network Extensions entitlement ([how to build it](../mobile/vpn/README.md#build));
- with [TrollStore](https://github.com/opa334/TrollStore), on the versions of iOS that it supports.

A free Apple ID is not enough, because Apple does not give it that entitlement.

- iOS ends a VPN that uses more than 50 MB of memory, and yamabiko keeps below that. Should it end one day
  under heavy use, turn it on again.
- There are no rules by program: iOS does not say which app a connection is from.

## FreeBSD

The command and its network adapter, without the panel, rules by program or the gateway. Tested with FreeBSD
14.5. DNS is set by `resolvconf`; a `resolv.conf` that you keep by hand is left alone.

## Without the panel: a service

On Windows, macOS and a Linux with systemd:

```sh
sudo yamabiko -install -config yamabiko.toml
```

On Windows it is the same without `sudo`, in a terminal opened as Administrator. yamabiko copies itself, the
configuration and its lists to the places above; [the rest that belongs to it](settings.md#the-file) you copy.
From then on that copy is the configuration: change it there, or from the panel.

| | |
|---|---|
| `-by-hand` as well (macOS, Linux) | does not start with the system, only when asked |
| `-for USER` as well | who may control it, if not you |
| `yamabiko -install` without `-config` | puts this version in the place of the installed one |
| `yamabiko -update` | fetches the newest release, for the next start |
| `yamabiko -uninstall` | removes the service and the program, and leaves the configuration. Where you use a panel with it, it goes when you remove that |

On Windows, `sc.exe start yamabiko` and `sc.exe stop yamabiko` start and stop it. On macOS and Linux:

```sh
cd /var/lib/yamabiko        # on macOS: cd "/Library/Application Support/yamabiko"
curl -X POST --unix-socket keeper.sock   http://localhost/start
curl -X POST --unix-socket yamabiko.sock http://localhost/quit
```

## A router that sets its own routes

Where BGP, or you, say what goes where, yamabiko can make its network adapter and leave the rest alone:

```toml
tun-addr = "10.9.0.2/24,fd09::2/64"   # the server has -tun-addr 10.9.0.1/24,fd09::1/64
let-in = true                         # connections may begin at the server's side too

[route]
auto = false                          # no routes, no DNS, no firewall rule
ipv6 = "tunnel"                       # for the IPv6 address of the adapter

[streams]
tcp = false                           # TCP as packets, with the addresses it has
```

What you route into the adapter goes to the server and comes back from there, by IPv4 and IPv6. The way to the
server itself must not lead into the adapter. Without `auto = false` a rule on Linux turns away what others on your
own network send to the adapter's address. Here that is for your firewall:
`nft add rule inet filter input ip daddr 10.9.0.2 iifname != "yamabiko0" fib saddr type != local drop`.

## Good to know on every system

- **IPv6 is refused while the tunnel is up**, so that nothing goes out beside it. Programs take IPv4.
  `ipv6 = "tunnel"` carries it, if
  [your server](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/server.md#ipv6) has it; `ipv6 = "direct"`
  lets it out beside the tunnel.
- **Nobody at the server's side reaches this device**, unless you set `let-in = true` or it is in a
  [network of your machines](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/machines.md).
- **After a crash or a kill** some routes may be left. The next start removes them, and so does a restart of
  the system.
- **A browser with DNS of its own** hides its questions from yamabiko. For HTTPS and HTTP the name is then
  read from the connection, and your rules still hold.
- **A browser is kept off HTTP/3**, because TCP is faster here. `http3 = true` under `[streams]` lets it.
