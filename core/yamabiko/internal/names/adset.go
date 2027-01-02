// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package names

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"runtime"
	"slices"
	"strings"
)

// An Ads is a list of the names of adverts and trackers, a hundred thousand of them and more, compiled into a file that is mapped: a
// name is eight bytes there, 56 bits of its hash and whether it is blocked or let through, in order, and found by its first bits. Of 500,000
// names one in 10^11 that is not in it is taken for one that is.
//
//	"tsuads01" | how many u32 | bits u32 | where each value of those begins, and the end, u32 each | the names, u64 each | the patterns with a star, a line each
type Ads struct {
	List  string // what it is called
	Path  string // where it is mapped from: another file has another
	first []byte
	names []byte
	shift int
	stars map[uint64][]star // by the hash of what follows the last star
	n     int
}

type star struct {
	of   string
	open bool
}

const (
	adsMagic = "tsuads01"
	adsHead  = 16
	adsShut  = 1 // and 0 is let through, which comes first
	adSeed   = 0xcbf29ce484222325
)

// adHash goes on from the hash of what is to the right of c.
func adHash(h uint64, c byte) uint64 { return (h ^ uint64(c)) * 0x100000001b3 }

func adKey(h uint64) uint64 {
	h = (h ^ h>>32) * 0xd6e8feb86659fd93
	h = (h ^ h>>32) * 0xd6e8feb86659fd93
	return (h ^ h>>32) &^ 0xff
}

func hashOf[T string | []byte](name T) uint64 {
	h := uint64(adSeed)
	for i := len(name) - 1; i >= 0; i-- {
		h = adHash(h, name[i])
	}
	return h
}

// Hit says which entry has name, the one that says the most of it, "" for none, and whether any lets it through.
func (a *Ads) Hit(name string) (entry string, open bool) {
	h := uint64(adSeed)
	for i := len(name) - 1; i >= -1; i-- {
		if i >= 0 && name[i] != '.' {
			h = adHash(h, name[i])
			continue
		}
		if v := a.find(adKey(h)); v != 0 {
			entry, open = name[i+1:], open || v&0xff == 0
		}
		if i >= 0 {
			for _, s := range a.stars[h] {
				if fits(s.of, name) {
					entry, open = s.of, open || s.open
				}
			}
			h = adHash(h, '.')
		}
	}
	runtime.KeepAlive(a) // what it has is no longer mapped after
	return entry, open
}

func (a *Ads) find(key uint64) uint64 {
	b := key >> a.shift
	for i := binary.LittleEndian.Uint32(a.first[4*b:]); i < binary.LittleEndian.Uint32(a.first[4*b+4:]); i++ {
		if v := binary.LittleEndian.Uint64(a.names[8*i:]); v&^0xff == key {
			return v
		}
	}
	return 0
}

// fits says whether name, or what it is under, is pattern, in which a star is any characters.
func fits(pattern, name string) bool {
	for {
		if glob(pattern, name) {
			return true
		}
		_, up, ok := strings.Cut(name, ".")
		if !ok {
			return false
		}
		name = up
	}
}

func glob(p, s string) bool {
	head, rest, is := strings.Cut(p, "*")
	if !strings.HasPrefix(s, head) {
		return false
	}
	if s = s[len(head):]; !is {
		return s == ""
	}
	for {
		part, more, is := strings.Cut(rest, "*")
		if !is {
			return strings.HasSuffix(s, part)
		}
		i := strings.Index(s, part)
		if i < 0 {
			return false
		}
		s, rest = s[i+len(part):], more
	}
}

// Len is how many names it has, and patterns.
func (a *Ads) Len() int { return a.n }

// adLine reads one line of a list, in any form that such lists are in: a name, one behind an address, ||name^, @@||name^, local=/name/,
// *.name, a name with stars. kind is 'n' for a name, 's' for one with a star, 0 for nothing, '?' for what is about something else.
func adLine(line []byte) (name []byte, let bool, kind byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 || line[0] == '!' || line[0] == '#' || line[0] == '[' || line[0] == ';' {
		return nil, false, 0
	}
	if i := bytes.Index(line, []byte(" #")); i > 0 {
		line = bytes.TrimSpace(line[:i])
	}
	if rest, ok := bytes.CutPrefix(line, []byte("@@")); ok {
		let, line = true, rest
	}
	if rest, ok := bytes.CutPrefix(line, []byte("||")); ok {
		body, how, has := bytes.Cut(rest, []byte("$"))
		if has && !bytes.Equal(how, []byte("important")) {
			return nil, false, '?'
		}
		line = bytes.TrimSuffix(bytes.TrimSuffix(body, []byte("|")), []byte("^"))
	} else if i := bytes.IndexAny(line, " \t"); i > 0 {
		switch string(line[:i]) {
		case "0.0.0.0", "127.0.0.1", "::", "::1":
			line = bytes.TrimSpace(line[i:])
		default:
			return nil, false, '?'
		}
	} else if _, rest, ok := bytes.Cut(line, []byte("=/")); ok { // dnsmasq
		if line, _, ok = bytes.Cut(rest, []byte("/")); !ok {
			return nil, false, '?'
		}
	}
	line = bytes.ToLower(line)
	for _, p := range []string{"*.", "+.", "."} {
		line = bytes.TrimPrefix(line, []byte(p))
	}
	line, kind = bytes.TrimSuffix(line, []byte(".")), 'n'
	dots := 0
	for i, c := range line {
		switch {
		case c == '*':
			kind = 's'
		case c == '.':
			if dots++; i == 0 || line[i-1] == '.' {
				return nil, false, '?'
			}
		case c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_':
		default:
			return nil, false, '?'
		}
	}
	if dots == 0 || len(line) > maxNameLen || bytes.HasPrefix(line, []byte("0.0.0.0")) || bytes.Equal(line, []byte("localhost.localdomain")) {
		return nil, false, '?'
	}
	return line, let, kind
}

// CompileAds writes the list that r has for OpenAds, and says how many names are in it.
func CompileAds(w io.Writer, r io.Reader) (n int, err error) {
	var all []uint64
	var stars strings.Builder
	in := bufio.NewScanner(r)
	in.Buffer(make([]byte, 16<<10), 1<<20)
	for in.Scan() {
		name, let, kind := adLine(bytes.TrimPrefix(in.Bytes(), []byte("\xef\xbb\xbf")))
		switch kind {
		case 's':
			if let {
				stars.WriteString("@@")
			}
			stars.Write(append(name, '\n'))
		case 'n':
			v := adKey(hashOf(name))
			if !let {
				v |= adsShut
			}
			all = append(all, v)
		}
	}
	if err := in.Err(); err != nil {
		return 0, err
	}
	if len(all)+stars.Len() == 0 {
		return 0, errors.New("there is no name in it")
	}
	slices.Sort(all)
	all = slices.CompactFunc(all, func(a, b uint64) bool { return a|0xff == b|0xff })
	of := max(bits.Len(uint(len(all)))-3, 1)
	out, b := bufio.NewWriterSize(w, 32<<10), make([]byte, 8)
	u32 := func(v int) { binary.LittleEndian.PutUint32(b, uint32(v)); _, _ = out.Write(b[:4]) }
	_, _ = out.WriteString(adsMagic)
	u32(len(all))
	u32(of)
	at := 0
	for i := range uint64(1)<<of + 1 {
		for at < len(all) && all[at]>>(64-of) < i {
			at++
		}
		u32(at)
	}
	for _, v := range all {
		binary.LittleEndian.PutUint64(b, v)
		_, _ = out.Write(b)
	}
	_, _ = out.WriteString(stars.String())
	return len(all) + strings.Count(stars.String(), "\n"), out.Flush()
}

// AdsIn is the list that r has, called name, in memory.
func AdsIn(name string, r io.Reader) (*Ads, error) {
	var b bytes.Buffer
	if _, err := CompileAds(&b, r); err != nil {
		return nil, err
	}
	return adsFrom(name, b.Bytes())
}

// OpenAds maps the file at path, whose list is called name.
func OpenAds(name, path string) (*Ads, error) {
	data, done, err := mapFile(path)
	if err != nil {
		return nil, err
	}
	a, err := adsFrom(name, data)
	if err != nil {
		_ = done()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	a.Path = path
	runtime.AddCleanup(a, func(done func() error) { _ = done() }, done) // whoever has rules with it may still ask
	return a, nil
}

func adsFrom(name string, data []byte) (*Ads, error) {
	bad := errors.New("no compiled list, or not all of it")
	if len(data) < adsHead || string(data[:8]) != adsMagic {
		return nil, bad
	}
	n, of := int(binary.LittleEndian.Uint32(data[8:])), int(binary.LittleEndian.Uint32(data[12:]))
	if of < 1 || of > 28 || len(data) < adsHead+4*(1<<of+1)+8*n {
		return nil, bad
	}
	a := &Ads{List: name, first: data[adsHead : adsHead+4*(1<<of+1)], shift: 64 - of, stars: map[uint64][]star{}, n: n}
	rest := data[adsHead+len(a.first):]
	a.names = rest[:8*n]
	if binary.LittleEndian.Uint32(a.first[4<<of:]) != uint32(n) {
		return nil, bad
	}
	for l := range strings.Lines(string(rest[8*n:])) {
		of, open := strings.CutPrefix(strings.TrimSuffix(l, "\n"), "@@")
		_, tail, _ := strings.Cut(of[strings.LastIndexByte(of, '*')+1:], ".")
		a.stars[hashOf(tail)] = append(a.stars[hashOf(tail)], star{of, open})
		a.n++
	}
	return a, nil
}
