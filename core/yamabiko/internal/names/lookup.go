// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"context"
	"math/rand/v2"
	"net/netip"
	"time"
)

// A program may have an address from somebody else than the desk: a browser's own encrypted DNS, the
// system's, a line in the hosts file. The desk cannot tell what that is for. Once the program has said so
// itself, as it does who it is that it connects to, the desk is asked here, as the program should have.

// Told says whether a needs no such question: the desk has given it out, as an address of a name or for one, or a
// rule is about it alone.
func (d *Desk) Told(a netip.Addr) bool {
	a = a.Unmap()
	if d.rules.Load().Names(a) {
		return true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return StandIns.Contains(a) || d.told[a].name != ""
}

// Wrong notes that a program had a for name, which is not there: whoever it asked does not know better.
func (d *Desk) Wrong(name string, a netip.Addr) {
	d.count(func(s *Stats) { s.Wrong++; s.WrongName, s.WrongAddr = name, a.String() })
	d.News.Tell()
}

// Answered is what a name's addresses are, for who goes by a stand-in (Stand).
func Answered(name string, addrs []netip.Addr) Stand { return Stand{Name: name, said: answered(addrs)} }

// Lookup is what the IPv4 addresses of name are (Seek), if that is known by the time that ctx is over.
func (d *Desk) Lookup(ctx context.Context, name string, resolver netip.AddrPort) []netip.Addr {
	return d.Seek(name, resolver).Addrs(ctx)
}

const seekFor = 10 * time.Second // and then it is given up

// Seek is name, whose IPv4 addresses are asked for as by a program that asks resolver. The rules, the probes, the answers that
// are kept and the routes see to it as they do for any. What is kept, there or here from the last time, is known at once, and before
// the rest is a connection can begin by the name.
func (d *Desk) Seek(name string, resolver netip.AddrPort) Stand {
	d.mu.Lock()
	h := d.sought[name]
	if h != nil && (!h.isKnown() || d.opt().Now().Before(h.until)) {
		d.mu.Unlock()
		return Stand{Name: name, Resolver: resolver, said: h.answer}
	}
	if d.sought == nil || len(d.sought) >= maxHomes {
		d.sought = map[string]*home{}
	}
	h = &home{answer: &answer{known: make(chan struct{})}}
	d.sought[name] = h
	d.mu.Unlock()
	came, asked := make(chan []addrTTL, 1), []holdKey(nil)
	ask := func() bool {
		id := uint16(d.seq.Add(1) * 40503)
		msg, ok := buildQuery(id, name, typeA, netip.Prefix{})
		from := netip.AddrPortFrom(StandIns.Addr(), uint16(49152+rand.IntN(16384)))
		pkt, fits := buildUDP(from, resolver, msg)
		if !ok || !fits || d.opt().Ask == nil {
			return false
		}
		asked = append(asked, holdKey{from, resolver, id})
		d.lookups.Store(asked[len(asked)-1], came)
		if d.RouteOutbound(pkt) {
			d.opt().Ask(pkt)
		}
		return true
	}
	take := func(addrs []addrTTL) {
		for _, a := range addrs { // of nothing nothing is kept
			h.addrs, h.until = append(h.addrs, a.Addr), d.opt().Now().Add(keepsFor(a))
		}
		for _, k := range asked {
			d.lookups.Delete(k)
		}
		close(h.known)
	}
	if ask() {
		select {
		case addrs := <-came:
			take(addrs)
		default:
			go func() {
				over := time.After(seekFor)
				for wait := askAgain; ; wait *= 2 {
					select {
					case addrs := <-came:
						take(addrs)
						return
					case <-time.After(wait):
						ask()
					case <-over:
						take(nil)
						return
					}
				}
			}()
		}
	} else {
		take(nil)
	}
	return Stand{Name: name, Resolver: resolver, said: h.answer}
}

// toApp gives a program its answer.
func (d *Desk) toApp(pkt []byte) {
	if !d.looked(pkt) {
		_ = d.opt().ToApp(pkt)
	}
}

// looked says whether pkt answers a question of the desk's own, and gives it to the Lookup that waits for it.
func (d *Desk) looked(pkt []byte) bool {
	u, ok := parseUDP(pkt)
	if !ok || u.Dst.Addr() != StandIns.Addr() || len(u.Payload) < dnsHeader {
		return false
	}
	if came, ok := d.lookups.LoadAndDelete(holdKey{u.Dst, u.Src, binaryID(u.Payload)}); ok {
		_, _, _, _, addrs, _ := parseResponse(u.Payload)
		select {
		case came.(chan []addrTTL) <- addrs:
		default:
		}
	}
	return true
}

// ownDNS are names that a system or a browser asks for to find out whether it may go by an encrypted DNS of its own, or by
// a relay, in the place of the resolver it was given: the names desk would hear of no name then. That there is
// no such name is how each of them wants to be told that it may not (RFC 9462; Mozilla's and Apple's notes for networks).
var ownDNS = map[string]bool{
	"_dns.resolver.arpa":      true,
	"use-application-dns.net": true,
	"mask.icloud.com":         true,
	"mask-h2.icloud.com":      true,
}
