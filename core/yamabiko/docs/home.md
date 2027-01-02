# For all devices at home

One machine with yamabiko can serve the TV, the console and the phones as well.

- [Which way](#which-way)
- [As the gateway](#as-the-gateway)
- [Hand it out with DHCP](#hand-it-out-with-dhcp)
- [As a proxy](#as-a-proxy)

## Which way

| | runs on | the devices need |
|---|---|---|
| **on the router** | a router with OpenWrt | nothing ([how](openwrt.md)) |
| **[as the gateway](#as-the-gateway)** | a Linux machine that is always on | its address as their gateway and DNS server |
| **[as a proxy](#as-a-proxy)** | any computer | a proxy setting in each app |

The first two carry everything a device does, games and calls included, and your [rules](routing.md) hold for
the devices too. A proxy carries what an app sends to it, and has no rules.

## As the gateway

On the Linux machine, in `yamabiko.toml`:

```toml
[gateway]
enabled = true
```

Then give each device that is to use it this machine's address as its gateway and as its DNS server, in the
device's network settings.

- **A rule for one device**: `"device,192.168.1.50,office"` sends all of the TV's traffic by one server.
- **Which networks are served**: the private ones that the machine is on. `lan = ["192.168.1.0/24"]` names
  others.
- **IPv6**: if your router gives it out, a device would go out by it beside this machine. So yamabiko tells
  the devices that use it, and no others, that there is no IPv6. It is back when yamabiko stops, on some
  phones after they rejoin the network. If your router hands out DNS servers by DHCPv6, or a switch blocks
  such messages, turn IPv6 off in the router.
- **Games between players work**: whoever sends to a port that a console has gone out by reaches it.

## Hand it out with DHCP

Many routers cannot hand out another gateway. Then let this machine do it. Turn DHCP off in the router, give
this machine a fixed address, install `dnsmasq`, and write:

```
# /etc/dnsmasq.d/home.conf, on the machine with yamabiko, here 192.168.1.2
port=0                                       # only DHCP: yamabiko answers DNS
interface=eth0
dhcp-range=192.168.1.100,192.168.1.200,12h
dhcp-option=option:router,192.168.1.2
dhcp-option=option:dns-server,192.168.1.2

# a device that is to use the router as before, by its MAC address
dhcp-host=02:00:00:00:00:01,set:direct
dhcp-option=tag:direct,option:router,192.168.1.1
dhcp-option=tag:direct,option:dns-server,192.168.1.1
```

While this machine is off, new devices get no address.

## As a proxy

A SOCKS5 and HTTP proxy needs no administrator rights and no network adapter. Everything that an app sends to
it goes through the tunnel. It is for machines without those rights and for apps that only take a proxy;
wherever you can, use the adapter.

```toml
socks-listen = "0.0.0.0:1080"                # "127.0.0.1:1080" for this machine alone
exits        = ["home=server.example:15300"]
password     = "a long random secret"

[fec]
enabled = true

[obfs]
enabled = true
```

It serves this machine and private networks, and nobody else, even if your router forwards the port by
mistake. To let only your own devices in, give each a key:

```sh
yamabiko -config yamabiko.toml -new-key phone
```

This prints links for the phone's proxy app; the panel's *Devices* page shows them as QR codes. From the first
key on, every other device needs one. Keys are for a network of your own, as every proxy's password is.
