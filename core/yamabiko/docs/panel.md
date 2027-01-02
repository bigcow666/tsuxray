# The panel

The same panel runs on Windows, macOS, Linux, Android, iPhone and iPad. On a phone its pages are at the bottom
of the screen. It speaks English, Chinese and Japanese.

- [The first start](#the-first-start)
- [Service](#service)
- [Machines](#machines)
- [Names](#names)
- [Connections](#connections)
- [Log](#log)
- [Devices](#devices)
- [Settings](#settings)
- [Starting, stopping, updating](#starting-stopping-updating)

## The first start

![The first start](../gui/docs/first.png)

Paste the link that your server prints, or the address of a subscription, choose your country if its sites are
to stay outside the tunnel, and press **Start service**. The system asks for administrator rights, because the
tunnel needs a network adapter.

## Service

![The service page](../gui/docs/service.png)

- **Service status** shows your servers: ○ answers, △ is slow, ✕ does not answer. **Check** asks them again.
- **The station sign** is the server in use. Click another server to move there: open connections finish where
  they are, and if the new one does not answer nothing changes.
- **By the rules, or Global**: with Global [everything goes by the server in use](routing.md#everything-through-the-server),
  whatever your rules say.
- **Lanes** are names for a choice of server that your [rules](routing.md#several-servers-at-once) use. The
  arrow at the right changes the server. "All else" is what no rule is about: a server's, or a lane's.
- **Tracks** are the routes to each server, with their round trip and what they lose. The number is the
  [score](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/measurements.md#the-score-in-the-panel) of the
  last two minutes.

## Machines

![The machines page](../gui/docs/machines.png)

Your own computers and servers as
[one network](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/machines.md), sorted by how far they are.
What a machine offers is a button: a page, shared folders, a remote desktop, SSH. The arrow at the right opens
the machine itself, with its settings and its log.

## Names

![The names page](../gui/docs/names.png)

Every name that was asked for, which way it went, and why. If one goes the wrong way, choose another in its
row: this writes the rule for you, and it counts at once.

## Connections

![The connections page](../gui/docs/connections.png)

What each program is connected to, by which server, and how fast. Open a program to see its sites and the rule
behind each. A program or a site is sent another way from its row. **Blocked** has what a rule stopped in the
last minute, and **Asked** what you have answered when a rule [asked first](routing.md#be-asked-first).

What goes direct by the system's own routes does not pass through yamabiko, so it is listed without its speed.

## Log

What yamabiko has said since it started. If something does not work, look here first:
[what the lines mean](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/troubleshooting.md#what-the-log-says).

## Devices

![The devices page](../gui/docs/devices.png)

For yamabiko as a [proxy for your home](home.md#as-a-proxy): a key for each device, also as a QR code.

## Settings

![The settings page](../gui/docs/settings.png)

Every [setting](settings.md) as a form, or as the file itself under **Raw TOML**. **Save** makes the changes
count at once, and open connections go on. If something has to wait for a restart, the panel says so and
offers one.

![The adverts among the settings](../gui/docs/adverts.png)

**Adverts** blocks adverts and trackers for every program and for the devices that go through this one
([how](routing.md#adverts)). It shows what was blocked today. **Allow** lets a site through at once, and **Pause**
blocks nothing for a while, to see whether that was it.

## Starting, stopping, updating

- **The green pill** at the top right starts, stops and restarts yamabiko. Closing the window leaves the
  tunnel up.
- **The icon in the tray** brings the window back. It is grey while yamabiko does not run or has no server
  yet, and says which server is in use when the pointer is over it. Its menu has the servers, starts and
  stops yamabiko, and with **Quit** ends it together with the panel.
- **Start with Windows** (or macOS, Linux) is in the same menu.
- **Updates**: a strip tells you when there is a new version. **Update** installs it here and on your other
  machines, one after another. A version that does not work is replaced by the old one within a minute.
