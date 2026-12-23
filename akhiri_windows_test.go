package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"hanyajasa/antivirus/sistem"
)

// Proses sungguhan: tanpa anak hanya induknya yang mati, dengan anak semuanya.
func TestAkhiriProsesWindows(t *testing.T) {
	l := layananUji(t)
	for _, anak := range []bool{false, true} {
		c := exec.Command("cmd.exe", "/c", "ping -n 60 127.0.0.1 >nul & exit")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		cari := func(pid, induk int) *sistem.ProsesRinci {
			d, err := sistem.DaftarRinci()
			if err != nil {
				t.Fatal(err)
			}
			for i, p := range d {
				if pid != 0 && p.PID == pid || induk != 0 && p.Induk == induk && strings.EqualFold(p.Nama, "ping.exe") {
					return &d[i]
				}
			}
			return nil
		}
		var ping *sistem.ProsesRinci
		for i := 0; i < 100 && ping == nil; i++ {
			time.Sleep(100 * time.Millisecond)
			ping = cari(0, c.Process.Pid)
		}
		cmd := cari(c.Process.Pid, 0)
		if ping == nil || cmd == nil {
			t.Fatal("proses uji tidak muncul")
		}
		pesan, err := l.akhiriProses(cmd.PID, cmd.Mulai, anak)
		t.Log(pesan, err)
		if err != nil {
			t.Fatal(err)
		}
		c.Wait()
		x := cari(ping.PID, 0)
		if hidup := x != nil && x.Mulai == ping.Mulai; hidup == anak {
			t.Errorf("anak=%v, ping masih hidup: %v", anak, hidup)
		}
		if !anak {
			if _, err := l.akhiriProses(ping.PID, ping.Mulai, false); err != nil {
				t.Error(err)
			}
		}
		if _, err := l.akhiriProses(cmd.PID, cmd.Mulai, false); err == nil {
			t.Error("proses yang sudah berakhir harus ditolak")
		}
	}
	d, _ := sistem.DaftarRinci()
	for _, p := range d { // proses inti sungguhan harus dilindungi
		if n := strings.ToLower(p.Nama); (n == "lsass.exe" || n == "csrss.exe" || n == "winlogon.exe" || n == "services.exe" || n == "system") && !l.lindungiProses(p) {
			t.Errorf("tidak dilindungi: %+v", p)
		}
	}
}
