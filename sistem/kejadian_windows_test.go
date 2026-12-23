//go:build windows

package sistem

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestAwasiWindows(t *testing.T) {
	if !Admin() {
		t.Skip("butuh Administrator")
	}
	// paket uji lain berjalan bersamaan dan memakai sesi aslinya
	namaSesiProses, guidSesiProses.Data1 = "HanyaJasaAV-Proses-Uji", guidSesiProses.Data1+1
	for putaran := 0; putaran < 2; putaran++ { // sesi harus bisa dibuka lagi setelah ditutup
		ctx, batal := context.WithCancel(context.Background())
		siap, usai, kabar := make(chan struct{}), make(chan error, 1), make(chan KejadianProses, 10000)
		go func() { usai <- AwasiProses(ctx, func() { close(siap) }, func(k KejadianProses) { kabar <- k }) }()
		select {
		case <-siap:
		case err := <-usai:
			t.Fatal(err)
		case <-time.After(10 * time.Second):
			t.Fatal("tidak pernah siap")
		}
		time.Sleep(500 * time.Millisecond)
		mulai := time.Now()
		c := exec.Command("cmd.exe", "/c", "exit 0 & rem penanda-uji") // selesai dalam beberapa milidetik
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
		var lahir, berakhir bool
		semula := 0
		batas := time.After(10 * time.Second)
		for !lahir || !berakhir {
			select {
			case k := <-kabar:
				if k.Jenis == ProsesSemula {
					semula++
				}
				if k.PID != c.Process.Pid {
					continue
				}
				switch k.Jenis {
				case ProsesMulai:
					lahir = true
					t.Logf("dikabarkan dalam %v: %+v", time.Since(mulai), k)
					if !strings.EqualFold(k.Nama, "cmd.exe") || !strings.Contains(k.Perintah, "penanda-uji") {
						t.Errorf("isi salah: %+v", k)
					}
				case ProsesUsai:
					berakhir = true
				}
			case <-batas:
				t.Fatalf("lahir %v berakhir %v semula %d", lahir, berakhir, semula)
			}
		}
		t.Logf("%d proses yang sudah berjalan ikut dikabarkan", semula)
		if semula < 10 {
			t.Error("daftar awal tidak lengkap")
		}
		batal()
		select {
		case err := <-usai:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("tidak berhenti")
		}
	}
}
