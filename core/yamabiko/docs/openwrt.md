# On a router with OpenWrt

yamabiko on the router serves every device behind it, with nothing to set on them.

**You need** a router with an x86-64 or ARM64 processor, OpenWrt 24.10 or later, 40 MB of free storage and 90
MB of free memory (it takes about 30 MB once it runs). Tested with OpenWrt 25.12.

## Install

On the router:

1. **Two packages** that OpenWrt does not come with. On 24.10 it is
   `opkg update && opkg install kmod-tun ip-full`.

   ```sh
   apk update && apk add kmod-tun ip-full
   ```

2. **The program**, from the `linux-amd64` or `linux-arm64` archive of the
   [latest release](https://github.com/AFK-in-RL/yamabiko/releases/latest). In the folder that it unpacks to:

   ```sh
   cp yamabiko /usr/bin/ && cp deploy/openwrt/yamabiko.init /etc/init.d/yamabiko
   chmod +x /usr/bin/yamabiko /etc/init.d/yamabiko
   ```

3. **The configuration**, from your server's link. `-home` is your country, if its sites are to stay outside
   the tunnel.

   ```sh
   mkdir -p /etc/tsubasa
   echo 'tsubasa://…' | yamabiko -config /etc/tsubasa/yamabiko.toml -init -gateway -home jp
   ```

4. **Start it**, now and with the router:

   ```sh
   /etc/init.d/yamabiko enable && /etc/init.d/yamabiko start
   ```

`logread -e yamabiko` shows the log. It works once that says `the exit takes streams` and
`gateway for [192.168.1.0/24]`, with your network in it.

**To keep it over a new firmware**, run this once. The two packages have to be installed again after one.

```sh
printf '/etc/tsubasa/\n/usr/bin/yamabiko\n/etc/init.d/yamabiko\n' >> /etc/sysupgrade.conf
```

## Control it from your computer

OpenWrt's web page knows nothing of yamabiko. The panel on your computer controls it: on the *Machines* page
press **Add a machine**, and on the router:

```sh
echo 'tsubasa-join:…' | yamabiko -config /etc/tsubasa/yamabiko.toml -join
```

The router is then on that page, with its settings, its log and its updates. Without the panel,
`yamabiko -update && /etc/init.d/yamabiko restart` updates it.

## Good to know

- **The router's DNS stays in charge.** Names like `nas.lan`, and whatever you block there, work as before. If
  it asks others encrypted (DNS over HTTPS or TLS), yamabiko cannot see its questions and answers the devices
  itself; `nas.lan` is then not found.
- **Every private network behind the router is served**, guests too, and the router's firewall still keeps
  them apart. `lan` under `[gateway]` names others.
- **Services that you have opened to the outside** work as before.
- **IPv6**: the devices use IPv4 to the internet while yamabiko runs. `ipv6 = "direct"` under `[route]` lets
  IPv6 out by your line.
- **When yamabiko stops**, everything goes out by your line. When the server does not answer, only what should
  go through it fails.
