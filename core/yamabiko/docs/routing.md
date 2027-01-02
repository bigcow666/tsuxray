# Routing

yamabiko decides for each connection whether it goes through the tunnel, by which server, straight out, or
nowhere. Rules tell it what you want. In the panel they are a table under *Settings*, *Routing*; in the file
they are `rules` under `[route]`.

- [An example](#an-example)
- [Writing a rule](#writing-a-rule)
- [Which rule wins](#which-rule-wins)
- [Your country](#your-country)
- [Everything through the server](#everything-through-the-server)
- [Several servers at once](#several-servers-at-once)
- [Be asked first](#be-asked-first)
- [Rules in Lua](#rules-in-lua)
- [Lists](#lists)
- [Categories](#categories)
- [Sites that no rule names](#sites-that-no-rule-names)
- [Why did it go there?](#why-did-it-go-there)
- [Rules you already have](#rules-you-already-have)
- [How it is done, and what it costs](#how-it-is-done-and-what-it-costs)
- [Limits](#limits)

## An example

```toml
nodes  = ["tsubasa://…#Tokyo", "tsubasa://…#Osaka", "tsubasa://…#Home"]
active = "Tokyo"                 # where everything goes that no rule is about

[lanes]
video = ["Tokyo", "Osaka"]       # of several servers, the nearest that answers
tv    = "country:jp"             # or of all that come out in Japan

[route]
domestic = "none"                # or your country, whose addresses then stay outside the tunnel
rules = [                        # from the top: the first that fits
  "app,mail.exe,Home",           # a program, always by the same server
  "suffix,example.com,direct",   # a site
  "geosite,netflix,video",       # a whole service
  "list,https://lists.example.org/ads.txt,block",
  "port,22,Osaka",               # a port
  "device,192.168.1.50,video",   # a TV that uses this machine as its gateway
  "lua,app == 'chrome.exe' and udp and port == 443,block",   # several things at once
  "lua,site == 'example.net' and hour < 7,Osaka",            # the time of day
]
```

![The rules in the panel, with a connection tried by them](../gui/docs/rules.png)

## Writing a rule

A rule has three parts with commas between them: what kind it is, what it is about, and where that goes.

| kind | about |
|---|---|
| `suffix,example.com,…` | the site and every name under it |
| `domain,www.example.com,…` | that name alone |
| `keyword,tracker,…` | every name with the word in it |
| `list,FILE,…`, `list,https://…,…` | every name and network in a [list](#lists) |
| `geosite,netflix,…` | the names of a [category](#categories) |
| `cidr,203.0.113.0/24,…` | an address range |
| `country,jp,…` | the networks of a country |
| `app,chrome.exe,…` | a program, by its file name. A script counts by its own name: `app,fetch.py,…` |
| `tree,claude.exe,…` | a program and everything that it starts |
| `port,22,…` | a port. `6881-6999` is several, `*` is any. `tcp,…` and `udp,…` for one of the two alone |
| `device,192.168.1.50,…` | a device that uses this machine as its [gateway](home.md#as-the-gateway) |
| `lua,CONDITION,…` | whatever a [condition](#rules-in-lua) is true of |

| where | |
|---|---|
| `direct` | outside the tunnel |
| `proxy` | through the tunnel, by the server in use |
| `block` | nowhere |
| a server's name | by that server, whichever is in use |
| a [lane's](#several-servers-at-once) name | by the lane's server |
| `ask` | it waits until you have [said yes](#be-asked-first) |

Capitals do not matter. If a server does not answer, its connections fail; they do not go by another one.

`app` and `tree` work on Windows and Linux, `device` on Linux. On macOS, FreeBSD and phones, what goes
`direct` has to be named by site, list, network or country.

## Which rule wins

**The first that fits, from the top.** In the panel you drag a rule by its number.

**Rules about sites and networks count as one**, though. Among them the one that says it most closely wins,
wherever it stands, so a rule for one site need not stand above the list that contains it. The order is: the
name itself, the longest suffix, a keyword, the smallest network, a country. A rule that you wrote wins over a
list, and a later list over an earlier one.

**Your country comes before all of them.** What is in its networks goes straight out and never reaches
yamabiko, so rules about programs, ports and devices do not see it. Nor does a rule about a site, where a
program has found the address by itself, without asking yamabiko. To have all of them see it, write the
country's rule below one about who connects:

```toml
rules = ["app,mail.exe,Home", "country,jp,direct"]
```

Now the mail goes by `Home` wherever it connects to, and the rest of the country goes direct. That passes
through yamabiko on its way, which costs some processor time and no speed. You need this too for a rule that
is to `block` a program there, or to `ask` about it. The one exception is a `device` rule with `block` or
`ask`, which always sees everything.

## Your country

`domestic = "jp"` under `[route]` keeps the addresses of that country outside the tunnel. **Left out, it is
`"cn"`**; `"none"` is no country.

The table of countries is built in. It says who holds a network, not where its machines stand, so a foreign
company's servers in the country go through the tunnel until a rule says otherwise. It has IPv4 networks only.

## Everything through the server

```toml
[route]
mode = "global"
```

Everything goes by the server in use then, whatever your rules say and whichever country it is in. Only the
networks you are in and those of `route.direct` stay outside. It is a key on the panel's front page, and takes
effect at once. Your rules are kept, and hold again when you go back to them.

## Several servers at once

A lane is a name for a choice of server. Rules send things to the lane, and you change the server behind it
without touching the rules.

```toml
nodes  = ["tsubasa://…#home", "tsubasa://…#far"]
active = "home"

[lanes]
video = "far"

[route]
rules = ["suffix,example.org,video", "list,https://lists.example.org/video.txt,video"]
```

A server's own name does as well, where one rule wants one server.

- **Of several servers the nearest is used**: `video = ["far", "farther"]`. yamabiko keeps a session with each
  and goes by the one through which a new connection has its first answer soonest. That is not always the one
  with the shortest round trip: a server at the near end of a private line comes out at the far end, and all
  of the line lies between it and the sites. What lies behind a server is found out by
  [one page asked for through it](settings.md#servers). It moves only when another is nearer by more than 10
  ms, so that sites do not see your address change for nothing, and within seconds when the one in use stops
  answering. Open connections stay where they began.
- **Or all that come out in one country**: `video = "country:jp"` is the nearest of those that sites see in
  Japan, whatever you call them. A rule can say so itself, as in `"geosite,netflix,country:jp"`. Where a
  server comes out is known once yamabiko has gone by it, and is kept. Until one is known to come out there,
  such a lane is closed.
- **Or all of them at once**, each connection going out by one of them:

  ```toml
  [lanes]
  daily = ["by:site", "line", "far", "farther"]
  files = ["by:connection", "far", "farther"]
  ```

  Whatever begins goes by the server through which it is done first. A site of which little comes goes by the
  nearest. One of which much comes goes where the line has the most to spare, so two downloads do not share
  one line while another is idle, and a private line is left to what is small. How much comes of a site,
  yamabiko sees as you use it.
  - `by:site`: a site stays with its server for as long as you use it, and an hour more. It sees one address,
    and you stay logged in. It goes to another when its own has got clearly slower. One of which much comes
    also does when its own server is busy with something else and another is not. That is seen to soon after
    it began, and later once a minute at most.
  - `by:connection`: a download in several parts goes by several servers. The site sees several addresses, and
    some do not like that. It sees one where they are
    [small machines in front of one server](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/server.md#small-machines-in-front-of-a-server).

  Take servers that come out in one country: a site's address is asked for from there. In the panel: Settings,
  Routing, under the lane's servers.
- <a id="what-nobody-waits-for"></a>**What nobody waits for goes last**, as updates, backups and copies to a
  cloud:

  ```toml
  [lanes]
  backup = ["goes:last", "far"]
  ```

  It has what all else by that server leaves: the whole line while nothing else wants it, and a sixteenth
  beside a download that would take all. A film beside eight such downloads does not stop. It holds for what
  you send too, and goes together with several servers: `["goes:last", "by:connection", "far", "farther"]`.
  Pages need no such lane, they go first anyway. Datagrams (calls, games, HTTP/3) go as they come. In the
  panel: Settings, Routing, under the lane's servers.
- **A lane whose servers do not answer is closed.** Its connections fail and go by no other server.
- **The site's name is asked by the lane's server too**, so you get the addresses that are right for there.
- **Change it** beside the lane on the panel's front page. New connections go there once the server answers.
- **What no rule is about can go by a lane too**: `active = "daily"` puts the lane in the place of the server
  in use, and `active = "country:jp"` the servers of a country. On the front page it is the row "All else".
- **One of your own machines** can be one: `video = "attic.internal"`.

Lanes need `nodes` and the network adapter.

## Be asked first

A rule about who connects (`app`, `tree`, `device`, `port`, `tcp`, `udp`, `lua`) can end in `ask`. The
connection then waits until you have said whether it may be made. This shows what a program does, an AI agent
for example, and stops what you did not mean.

```toml
rules = [
  "suffix,github.com,proxy",   # known, not asked about
  "tree,claude.exe,ask",       # the agent, and everything that it starts
]
```

You are asked once for each program and site, and your answer is kept. After a yes, the rules below decide
where the connection goes.

![What is asked, above the panel's page, and what was said before](../gui/docs/asks.png)

- **Answer in the panel**, which may be in the tray: Windows and Linux show a notification with both answers.
  Without the panel, `yamabiko -ask` in a terminal. What you have said is on the *Connections* page under
  *Asked*, where you can change it.
- **The program sees a slow connection.** If it gives up, it finds the way open when it tries again.
- **It is for what you did not mean, and no wall against malware**, which can use another program, or answer
  in your place.
- What goes to [your country](#your-country) is not asked about, unless its rule stands below.

## Rules in Lua

A line of Lua can say what the other kinds cannot. With a place to go behind it, it is a condition:

```toml
rules = [
  "lua,app == 'chrome.exe' and udp and port == 443,block",
  "lua,path:find('/steamapps/'),direct",
  "lua,(hour >= 23 or hour < 7) and weekday < 6,Osaka",
]
```

Without one, it says itself where to go. That can be a line, or a file beside the configuration:

```toml
rules = [
  "lua,country == 'jp' and (hour >= 19 and 'Osaka' or 'Tokyo')",
  "lua,route.lua",
]
```

```lua
-- route.lua

-- by Home, and if that does not answer, not at all
if app == 'qbittorrent.exe' then return { 'Home', 'block' } end

-- an agent and everything that it starts; at night there is nobody to answer
if tree('claude.exe') and not suffix('github.com') then
  if time >= '23:30' or time < '08:00' then return 'block' end
  return 'ask'
end

-- the children's tablet
-- device=192.168.1.50 host=www.example.com time=22:00 -> block
if device == '192.168.1.50' and (time >= '21:30' or time < '07:00') then return 'block' end

-- films by whichever server is nearer
if geosite('netflix') then return rtt('Osaka') < rtt('Tokyo') and 'Osaka' or 'Tokyo' end
```

It returns what the last part of a rule can be. Of several, `{ 'Home', 'Tokyo' }`, the first counts whose
server answers. If it returns nothing, the next rule is looked at.

| word | |
|---|---|
| `host`, `site` | the name, `'www.example.com'`, and its site, `'example.com'`. Empty where no name is known |
| `addr`, `country` | where it goes: `'203.0.113.9'`, `'jp'` |
| `port`, `tcp`, `udp` | a number; true or false |
| `app`, `path` | the program, `'chrome.exe'`, and its whole path, with `/` on Windows too |
| `script` | the script that an interpreter runs |
| `device` | the device behind this machine; empty for this machine itself |
| `time` | `'07:30'`, always with two digits, so it can be compared |
| `hour`, `minute`, `weekday` | numbers; Monday is 1 |

| question | |
|---|---|
| `suffix('example.com')`, `list('work.txt')`, `geosite('netflix')`, `cidr('203.0.113.0/24')`, `tree('claude.exe')` | would a rule of that kind be about this connection? |
| `up('Tokyo')` | does that server, or lane, answer? |
| `rtt('Tokyo')` | how far is it, in milliseconds, with what lies behind it? Very large while it does not answer |

- Equal is `==`, unequal is `~=`. Join them with `and`, `or` and `not`.
- All text is in small letters: `'chrome.exe'`, not `'Chrome.exe'`. Mistakes of this kind, unknown words and
  misspelt servers are reported when you save.
- **A line in the script can say what must hold**, like the one about the tablet above. These lines are tried
  whenever the rules or the script change, and a script that breaks one is not used.
- **A script that you edit counts at once.** If it has a mistake, the one before stays in use and the log says
  why.
- `print(app, host)` writes to the log, or into the answer when you [try a connection](#why-did-it-go-there).
- A script keeps nothing between connections, opens no files and runs no programs. Put long lists of names
  into a file for `list('…')`. `%b`, `%f` and `%1` are not available in patterns.

## Lists

A list is a text file with one entry on each line. These forms can be mixed:

```text
example.com
+.example.com
DOMAIN-SUFFIX,example.com
DOMAIN,www.example.com
DOMAIN-KEYWORD,tracker
DOMAIN-REGEX,^ads\d+\.
IP-CIDR,203.0.113.0/24
203.0.113.0/24
  - '+.example.com'
server=/example.com/192.0.2.53
```

That covers plain lists, rule sets in text or YAML for other clients, and dnsmasq files. A name always covers
what is under it. Entries of other kinds (`IP-CIDR6`, `PROCESS-NAME`, `IP-ASN`, `GEOSITE`) are skipped and
counted in the log. A line that is none of these makes the whole list fail, because half a list would send
things the wrong way. `.mrs` and `.srs` files are not read.

**A file** stands beside the configuration. **An address** has to be `https`. It is fetched through the
tunnel, kept in `fetched/` beside the configuration, and fetched again after a day; `refresh = "6h"` changes
that. If a fetch fails, the copy stays in use.

## Adverts

```toml
[ads]
level = "ultra"
```

Adverts and trackers are then refused by their names, for every program on this device and for the devices that
have it for their gateway. In the panel it is **Settings**, **Adverts**, where you also see what was blocked today.

| level | |
|---|---|
| `off` | nothing, which is how it is until you choose |
| `standard` | adverts, and the trackers that come with them |
| `ultra` | also what reports about you: the telemetry of systems, televisions and applications |

203 pages of news, shops and forums asked for 444 things of adverts and trackers each, on average. With
`standard` it is 19, with `ultra` 11. Of 101 that were timed, half had loaded after 2.0 s, and after 1.3 and 1.1
with them; nine of ten after 29 s, and after 2.4 and 2.0.

**If something is missing**, let its site through with `allow = ["example.com"]`, which is for all names under it
too, or with **Allow** in the panel. A few sites ask you to turn the blocking off, and have a button to read on.

The rules have no say in what is an advert: one that sends all of a company somewhere does not open its adverts.
Only a rule about that very name does.

The lists come from those who keep them: [HaGeZi](https://github.com/hagezi/dns-blocklists),
[AdGuard](https://github.com/AdguardTeam/AdGuardSDNSFilter),
[anti-AD](https://github.com/privacy-protection-tools/anti-AD) and [EasyList](https://easylist.to/). They are
fetched through the tunnel and again after a day, as `refresh` says. `lists = ["https://…", "mine.txt"]` adds
more: a name on each line, a hosts file, or the forms of AdGuard and dnsmasq.

Adverts that come from the site itself cannot be told by a name: those in videos on YouTube, among search results,
and between the posts of a social network. In a browser an extension takes care of them, and of the empty places
that are left on some pages.

## Categories

`geosite,netflix,video` covers all names of a service, from the
[community's lists](https://github.com/v2fly/domain-list-community). Each
[file there](https://github.com/v2fly/domain-list-community/tree/master/data) is a category: `netflix`,
`openai`, `category-ads-all`. `google@cn` is the part of `google` that is marked `cn`.

yamabiko fetches them once a rule asks for one. `geosite = "geosite.dat"` under `[route]` names a file of your
own.

## Sites that no rule names

If you have named a country, yamabiko finds out for each new site whether it is served there. It asks a
resolver, through the tunnel, what somebody in that country would be told. If that is an address in the
country, the site goes direct and its names are asked of your country's resolvers; otherwise it goes through
the tunnel. The answer holds for the whole site, is kept for the next start, and is looked at again after six
hours. The first question for a new site waits for this, about one round trip.

If it gets a site wrong, write a rule for it. `auto = false` under `[names]` turns this off.

Names that only your own network knows, such as `nas.lan`, are asked there and go direct.

## Why did it go there?

- **The panel's *Names* page** lists the names asked for, which way each went, and the rule that decided. A
  site that goes the wrong way is sent another way right there.
- **The *Connections* page** shows what each program is connected to, by which server and which rule. What a
  rule blocked stays there for a minute.
- **Try a connection** above the table of rules, before you save them. The same from a [script](control.md):

  ```sh
  curl --unix-socket yamabiko.sock "http://localhost/route/try?name=www.example.com&app=chrome.exe&port=443"
  ```

  The answer has `way`, where it would go, and `by`, the rule. `udp=1`, `addr=`, `device=`, `script=`,
  `time=21:30` and `weekday=6` can be given too.

A name that is not listed was never asked here: the program has DNS of its own, or connects to an address. For
HTTPS and HTTP the name is then read from the connection; anything else goes by its address.

## Rules you already have

Most rules of other rule-based clients carry over. yamabiko then takes that client's place; it is not meant to
run behind one.

| there | here |
|---|---|
| `DOMAIN-SUFFIX`, `DOMAIN`, `DOMAIN-KEYWORD`, `GEOSITE`, `PROCESS-NAME` with `DIRECT` or `REJECT` | the same lines |
| the same with a proxy or a group | the same, ending in `proxy`, a server's name or a lane's |
| `IP-CIDR,192.0.2.0/24,DIRECT,no-resolve` | the same without `no-resolve` |
| `GEOIP,JP,…` | `country,jp,…`, or `domestic = "jp"` for what goes direct |
| `RULE-SET` with a provider | `list,https://…,…`, for a set in text or YAML |
| `DST-PORT,22,…`, `NETWORK,udp,…` | `port,22,…`, `udp,*,…` |
| `SRC-IP-CIDR,192.168.1.50/32,…` | `device,192.168.1.50,…` |
| `AND,((…),(…)),…`, `PROCESS-PATH,…` | a [`lua`](#rules-in-lua) rule |
| a `select` group | a lane, or the server itself |
| a `url-test` group | a lane of several servers |
| a `fallback` group | a `lua` rule that returns several |
| `MATCH,…` | nothing: the rest goes through the tunnel |

There are no made-up addresses (fake-ip) to live with. Programs are told real ones. Only a new name is
answered at once, for one second, with an address in 198.19.0.0/16, while the real one is found out.

## How it is done, and what it costs

Each thing is decided as early as possible:

- **A site, when its name is asked for.** What goes direct is then carried by the system and never enters
  yamabiko.
- **A network, by the system's routes.**
- **Everything else, at a connection's first packet**, once. What was decided holds as long as the connection
  lasts.

A rule about a name, a port or a time takes a few millionths of a second. For a rule about a program the
system is asked once for each connection: a tenth of a millisecond on Linux, a third on Windows.

## Limits

- Rules send traffic to tsubasa servers. They cannot hand it to a SOCKS proxy or a server of another kind.
- What goes direct goes by IPv4, and lists have no IPv6 networks. A rule for a server may name one:
  `cidr,2001:db8::/32,office`.
- As a [proxy](home.md#as-a-proxy) yamabiko has no rules, and blocks no adverts.
