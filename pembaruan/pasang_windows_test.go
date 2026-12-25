package pembaruan

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Program yang masih berjalan dari <nama>.lama tidak boleh menggagalkan pembaruan berikutnya.
func TestTukarSaatLamaTerkunci(t *testing.T) {
	d := t.TempDir()
	j := filepath.Join(d, "HanyaJasaAV.exe")
	b, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "PING.EXE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{j, j + akhiranLama} {
		if err := os.WriteFile(x, b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c := exec.Command(j+akhiranLama, "-t", "127.0.0.1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	mati := func() { c.Process.Kill(); c.Wait() }
	defer mati()
	if os.Remove(j+akhiranLama) == nil {
		t.Fatal("uji tidak berlaku: salinan lama tidak terkunci")
	}
	for i := 0; i < 2; i++ {
		if _, err := Tukar(map[string][]byte{j: []byte("baru")}, j, func(string) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(j); string(b) != "baru" {
		t.Error("program baru tidak terpasang")
	}
	mati()
	Bersihkan(j)
	if d, _ := os.ReadDir(d); len(d) != 1 {
		t.Error("sisa:", d)
	}
}
