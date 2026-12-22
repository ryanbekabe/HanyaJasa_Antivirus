package sistem

import (
	"runtime"
	"strings"
	"testing"
)

func TestNamaOS(t *testing.T) {
	for _, k := range []struct{ produk, rilis, build, ars, mau string }{
		{"Windows 10 Pro", "24H2", "26100", "AMD64", "Windows 11 24H2 (build 26100) x64"},
		{"Windows 10 Home Single Language", "22H2", "19045", "x86", "Windows 10 22H2 (build 19045) x86"},
		{"Windows Server 2012 R2 Standard", "", "9600", "AMD64", "Windows Server 2012 R2 (build 9600) x64"},
		{"Windows 8.1 Pro", "", "9600", "", "Windows 8.1 (build 9600)"},
		{"Aneh", "", "1", "", "Windows (build 1)"},
		{"", "", "", "", runtime.GOOS + " " + runtime.GOARCH},
	} {
		if s := namaOS(map[string]string{"ProductName": k.produk, "DisplayVersion": k.rilis, "CurrentBuildNumber": k.build}, k.ars); s != k.mau {
			t.Errorf("%s: %q, mau %q", k.produk, s, k.mau)
		}
	}
	s := VersiOS()
	t.Log(s)
	if runtime.GOOS == "windows" && !(polaWindows.MatchString(s) && strings.Contains(s, "(build ")) {
		t.Errorf("Windows sungguhan: %q", s)
	}
}
