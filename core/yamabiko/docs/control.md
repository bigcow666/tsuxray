# Control

The panel drives yamabiko over HTTP, and so can a script.

```sh
curl --unix-socket yamabiko.sock http://localhost/status
```

- [Where](#where)
- [What there is](#what-there-is)
- [Waiting for a change](#waiting-for-a-change)
- [Figures for Prometheus](#figures-for-prometheus)

## Where

By default at a socket file, `yamabiko.sock`, in the folder of the configuration. Whoever may write the
configuration may use it, and nobody else. (On Windows: whoever may write in that folder.)

With `control = "127.0.0.1:9301"` it is an address, where every program on this device can ask. So only the
requests marked ○ work there; the others still go by the socket file. Requests from other machines and from
web pages are refused.

## What there is

| request | | |
|---|---|---|
| `GET /status` | ○ | the server in use, the others, each route with its round trip and loss. `where` has for each server, once it is known, the countries where it is entered and comes out, its address there, and how many milliseconds farther than the server sites are. With `?brief=1`: only the server in use, the others, and `waiting` until one has answered |
| `GET /flows` | ○ | what each program is connected to, by which server and which rule |
| `GET /names` | ○ | the names asked for, which way each went, and why |
| `GET /ads` | ○ | the adverts blocked today, by which entry of which list, and how the lists are ([adverts](routing.md#adverts)) |
| `POST /ads/pause?minutes=N` | | blocks none for so long, a day at the most; `0` blocks them again |
| `GET /route/try?name=N&app=A&port=P` | ○ | where such a connection would go, and by which rule ([more](routing.md#why-did-it-go-there)) |
| `GET /connections` | ○ | the system's list of connections and their programs |
| `GET /metrics`, `GET /healthz`, `GET /v1/about` | ○ | figures for Prometheus; `ok`; the version |
| `POST /switch?exit=NAME` | | changes to another server. It answers once that server does; if it does not, all stays as it was |
| `POST /switch?exit=NAME&lane=LANE` | | sets a lane to another server, or with `country:jp` to all that come out in Japan |
| `POST /switch?rest=LANE` | | has all that no rule is about go by a lane, or with `country:jp` by the servers there, in the place of one server |
| `POST /switch?mode=global` | | everything goes by the server in use, whatever the rules say; `mode=rules` goes by them again |
| `GET /config`, `POST /config` | | the configuration. What is posted is checked, saved, and counts at once |
| `POST /flows/cut?name=N` | | closes the connections to a site |
| `GET /nodes` | | tries every server and says how far each is |
| `POST /subscription?url=…` | | fetches a subscription; without `url` the one it has |
| `GET /asks`, `POST /asks?who=W&what=S&say=yes` | | what waits for an answer ([asking first](routing.md#be-asked-first)), and the answer: `yes`, `no`, or `nothing` to be asked again |
| `GET /logs?after=N` | | the log from line N |
| `GET /socks/keys`, `POST` and `DELETE /socks/keys?name=N` | | the keys of the [proxy](home.md#as-a-proxy) |
| `GET /mesh`, `POST /mesh…` | | the network of your own machines |
| `/at/NAME/…` | | the same requests, to another of your machines |
| `GET /v1/update`, `POST /v1/update` | | whether there is a newer release; takes it |
| `POST /v1/restart`, `POST /quit` | | starts anew; stops, and takes back what was changed on the system |

`/v1` will only grow. The rest is made for the panel of the same version and may change with it.

## Waiting for a change

`/status`, `/flows`, `/names`, `/ads`, `/asks` and `/mesh` have a `since` in their answer. Ask again with `?since=`
that value, and the answer comes when something has changed. For the log it is `/logs?after=N&wait=1`. A
script then never has to ask at intervals. `/status` changes with every packet, `/status?brief=1` only when
another server is in use.

## Figures for Prometheus

`metrics = "127.0.0.1:9302"` serves them at `/metrics`, and as JSON at `/`: round trip, loss before and after
repair, bandwidth, and what was sent and received.
