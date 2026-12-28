// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package local

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func mask(int) int { return 0 }

// In a directory where the user may make a file and not write to one, as an administrator who is
// asked for it may in Program Files, the socket is for him, and for whom the directory's files are.
func TestTheFileIsForWhoStartedTheProgram(t *testing.T) {
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	dir := short(t)
	who := me.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + who + ")(A;OICIIO;FR;;;" + who + ")(A;OICIIO;FR;;;BU)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	connects := func(path string) bool {
		c, err := net.Dial("unix", path)
		if err == nil {
			c.Close()
		}
		return err == nil
	}
	bare := filepath.Join(dir, "bare.sock")
	ln, err := listen(bare)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if connects(bare) {
		t.Fatal("the directory does not do what the test is about")
	}
	path := filepath.Join(dir, "a.sock")
	ln, _, err = Listen("unix:"+path, filepath.Join(dir, "a.toml"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if !connects(path) {
		t.Error("who started it cannot connect")
	}
	is, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if s := is.String(); !strings.Contains(s, "ID;FR;;;BU)") || strings.Contains(s, ";;;WD)") {
		t.Errorf("the directory's own are not there as they were: %s", s)
	}
}

func owner(os.FileInfo) (uid, gid int) { return 0, 0 }
