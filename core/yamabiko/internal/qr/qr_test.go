// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package qr

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The sizes the versions give, and the finder patterns in their corners.
func TestStructure(t *testing.T) {
	for _, n := range []int{1, 20, 50, 100, 150, 213} {
		c, err := Encode([]byte(strings.Repeat("a", n)))
		if err != nil {
			t.Fatalf("%d bytes: %v", n, err)
		}
		if (c.Size-17)%4 != 0 || c.Size < 21 || c.Size > 57 {
			t.Fatalf("%d bytes: size %d", n, c.Size)
		}
		for _, o := range [][2]int{{0, 0}, {c.Size - 7, 0}, {0, c.Size - 7}} {
			for i := 0; i < 7; i++ {
				// a finder's ring: dark on its edge, light inside it
				if !c.Dark(o[0]+i, o[1]) || !c.Dark(o[0], o[1]+i) || c.Dark(o[0]+1+min(i, 4), o[1]+1) {
					t.Fatalf("%d bytes: no finder at %v", n, o)
				}
			}
		}
	}
	if _, err := Encode(make([]byte, 214)); err != ErrTooLong {
		t.Fatalf("214 bytes: %v", err)
	}
}

func TestRSKnownVector(t *testing.T) {
	// "HELLO WORLD" at 1-M, from the standard's worked example (Thonky):
	// data 32 91 11 120 209 114 220 77 67 64 236 17 236 17 236 17
	data := []byte{32, 91, 11, 120, 209, 114, 220, 77, 67, 64, 236, 17, 236, 17, 236, 17}
	want := []byte{196, 35, 39, 119, 235, 215, 231, 226, 93, 23}
	got := rsRemainder(data, rsGenerator(10))
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("EC %v, want %v", got, want)
		}
	}
}

// With QR_OUT set, writes PNGs for an outside decoder to read back: their
// texts are in the file names' order in texts.txt.
func TestWritePictures(t *testing.T) {
	dir := os.Getenv("QR_OUT")
	if dir == "" {
		t.Skip("set QR_OUT to write pictures")
	}
	texts := []string{
		"hi",
		"socks5://phone:yb_0123456789abcdefghjkmnpqrstvwxyz0123456789abcdefghjkmnpqrstv@192.168.1.20:1080",
		"http://tv:yb_zyxwvtsrqpnmkjhgfedcba9876543210zyxwvtsrqpnmkjhgfedcba98765@[fd00::1]:1080",
		strings.Repeat("0123456789", 21) + "abc",
	}
	for n := 3; n <= 200; n += 13 {
		texts = append(texts, strings.Repeat("Q", n))
	}
	for n := 1; n <= 213; n += 4 { // link-like texts of every length
		texts = append(texts, ("socks5://dev:yb_" + strings.Repeat("0123456789abcdefghjkmnpqrstvwxyz", 7))[:n])
	}
	var list []string
	for i, s := range texts {
		c, err := Encode([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		b, err := c.PNG(6, 4)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(dir, strconv.Itoa(i)+".png")
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
		list = append(list, s)
	}
	if err := os.WriteFile(filepath.Join(dir, "texts.txt"), []byte(strings.Join(list, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
