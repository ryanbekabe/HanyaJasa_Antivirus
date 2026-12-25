package internet

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Antivirus dan layanan DNS membuka hosts sesaat setelah berkasnya ditulis. Itu tidak boleh menggagalkan pencopotan.
func TestHostsSedangDibuka(t *testing.T) {
	j := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(j, []byte("127.0.0.1 localhost\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kunci := func(lama time.Duration) {
		n, _ := syscall.UTF16PtrFromString(j)
		h, err := syscall.CreateFile(n, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(lama, func() { syscall.CloseHandle(h) })
	}
	kunci(time.Second)
	if n, err := TerapkanHosts(j, []string{"jahat.example"}, nil); err != nil || n != 1 {
		t.Fatalf("terapkan: %d %v", n, err)
	}
	kunci(time.Second)
	if err := LepasHosts(j); err != nil {
		t.Fatalf("lepas: %v", err)
	}
	if b, _ := os.ReadFile(j); string(b) != "127.0.0.1 localhost\r\n" {
		t.Fatalf("isi hosts: %q", b)
	}
}
