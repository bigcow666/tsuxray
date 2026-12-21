// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Command gencountries makes the table of each country's IPv4 networks that
// yamabiko has built in (internal/countries), from the delegation tables the
// five regional registries publish:
//
//	go run ./cmd/gencountries            # fetch the five and write internal/countries/networks.gz
//	go run ./cmd/gencountries -dir DIR   # read DIR/apnic, DIR/ripencc, DIR/arin, DIR/lacnic, DIR/afrinic
//
// Adjacent registrations of one country are joined before they are cut into
// networks. Each country also gets a sample /24: the start of its largest
// registration since 2000 (the latest of equals), or of its largest at all.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math/bits"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

var registries = []struct{ name, url string }{
	{"apnic", "https://ftp.apnic.net/apnic/stats/apnic/delegated-apnic-latest"},
	{"ripencc", "https://ftp.ripe.net/pub/stats/ripencc/delegated-ripencc-latest"},
	{"arin", "https://ftp.arin.net/pub/stats/arin/delegated-arin-extended-latest"},
	{"lacnic", "https://ftp.lacnic.net/pub/stats/lacnic/delegated-lacnic-latest"},
	{"afrinic", "https://ftp.afrinic.net/pub/stats/afrinic/delegated-afrinic-latest"},
}

type registration struct {
	start, count uint32
	date         string
}

func main() {
	dir := flag.String("dir", "", "read the registries' tables from this directory instead of fetching them")
	out := flag.String("o", "internal/countries/networks.gz", "output file")
	flag.Parse()

	by := map[string][]registration{}
	for _, reg := range registries {
		r, err := open(*dir, reg.name, reg.url)
		if err != nil {
			fail(reg.name, err)
		}
		n := 0
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			// registry|CC|ipv4|start|count|date|status[|...]
			f := strings.Split(sc.Text(), "|")
			if len(f) < 7 || f[2] != "ipv4" || len(f[1]) != 2 || (f[6] != "allocated" && f[6] != "assigned") {
				continue
			}
			start, err := netip.ParseAddr(f[3])
			count, cerr := strconv.ParseUint(f[4], 10, 32)
			if err != nil || !start.Is4() || cerr != nil || count == 0 {
				continue
			}
			a := start.As4()
			by[f[1]] = append(by[f[1]], registration{binary.BigEndian.Uint32(a[:]), uint32(count), f[5]})
			n++
		}
		r.Close()
		if err := sc.Err(); err != nil || n == 0 {
			fail(reg.name, fmt.Errorf("%d registrations read: %v", n, err))
		}
	}

	codes := make([]string, 0, len(by))
	for c := range by {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	var b bytes.Buffer
	total := 0
	for _, c := range codes {
		regs := by[c]
		nets := networks(regs)
		total += len(nets)
		b.WriteString(c)
		_ = binary.Write(&b, binary.BigEndian, sample(regs))
		_ = binary.Write(&b, binary.BigEndian, uint32(len(nets)))
		for _, p := range nets {
			a := p.Addr().As4()
			b.Write(a[:])
			b.WriteByte(byte(p.Bits()))
		}
	}
	var z bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	_, _ = zw.Write(b.Bytes())
	_ = zw.Close()
	if err := os.WriteFile(*out, z.Bytes(), 0o644); err != nil {
		fail("write", err)
	}
	fmt.Fprintf(os.Stderr, "wrote %d networks of %d countries to %s (%d bytes)\n", total, len(codes), *out, z.Len())
}

func open(dir, name, url string) (io.ReadCloser, error) {
	if dir != "" {
		return os.Open(filepath.Join(dir, name))
	}
	resp, err := (&http.Client{Timeout: 3 * time.Minute}).Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return resp.Body, nil
}

func fail(what string, err error) {
	fmt.Fprintln(os.Stderr, "gencountries:", what+":", err)
	os.Exit(1)
}

// networks joins registrations that touch or overlap and cuts each run into
// the fewest aligned networks, in order of address.
func networks(regs []registration) []netip.Prefix {
	sort.Slice(regs, func(i, j int) bool { return regs[i].start < regs[j].start })
	var out []netip.Prefix
	for i := 0; i < len(regs); {
		start, end := uint64(regs[i].start), uint64(regs[i].start)+uint64(regs[i].count)
		for i++; i < len(regs) && uint64(regs[i].start) <= end; i++ {
			end = max(end, uint64(regs[i].start)+uint64(regs[i].count))
		}
		for start < end {
			size := uint64(1) << 32
			if start != 0 {
				size = uint64(1) << bits.TrailingZeros64(start)
			}
			for size > end-start {
				size >>= 1
			}
			var a [4]byte
			binary.BigEndian.PutUint32(a[:], uint32(start))
			out = append(out, netip.PrefixFrom(netip.AddrFrom4(a), 32-bits.TrailingZeros64(size)))
			start += size
		}
	}
	return out
}

// sample is the /24 a country's registrations give for Sample.
func sample(regs []registration) uint32 {
	best, recent := -1, false
	for i, r := range regs {
		rec := r.date >= "20000101"
		switch {
		case best < 0, rec && !recent:
		case rec != recent:
			continue
		case r.count > regs[best].count, r.count == regs[best].count && r.date > regs[best].date:
		default:
			continue
		}
		best, recent = i, rec
	}
	if best < 0 {
		return 0
	}
	return regs[best].start &^ 0xFF
}
