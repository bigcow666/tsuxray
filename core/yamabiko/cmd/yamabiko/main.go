// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Command yamabiko is the client: a VPN (TUN) or a SOCKS/HTTP proxy over a
// tsubasa tunnel, with split routing and a control plane for the panel. All
// of it is the package this calls, which other programs can use as well.
package main

import "github.com/AFK-in-RL/yamabiko/internal/yamabiko"

func main() { yamabiko.Main() }
