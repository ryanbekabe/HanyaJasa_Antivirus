package sistem

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDaftarRinciWindows(t *testing.T) {
	c := exec.Command("cmd.exe", "/c", "ping -n 30 127.0.0.1 >nul & rem Пуск-uji "+strings.Repeat("x", 6000))
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run(); c.Wait() }()
	time.Sleep(1500 * time.Millisecond)
	mulai := time.Now()
	d, err := DaftarRinci()
	t.Logf("%d proses dalam %v", len(d), time.Since(mulai))
	mulai = time.Now()
	DaftarRinci()
	t.Logf("pembacaan kedua %v", time.Since(mulai))
	if err != nil {
		t.Fatal(err)
	}
	var saya, cmd, ping *ProsesRinci
	isi := 0
	for i := range d {
		p := &d[i]
		if p.Perintah != "" {
			isi++
		}
		switch {
		case p.PID == os.Getpid():
			saya = p
		case p.PID == c.Process.Pid:
			cmd = p
		case p.Induk == c.Process.Pid && strings.EqualFold(p.Nama, "ping.exe"):
			ping = p
		}
	}
	if saya == nil || cmd == nil || ping == nil {
		t.Fatalf("tidak lengkap: %v %v %v", saya, cmd, ping)
	}
	t.Logf("%d proses punya baris perintah; ping: %+v", isi, *ping)
	if cmd.Induk != saya.PID || cmd.Dalam != saya.Dalam+1 || ping.Dalam != cmd.Dalam+1 {
		t.Errorf("susunan: %d %d %d", saya.Dalam, cmd.Dalam, ping.Dalam)
	}
	if !strings.Contains(cmd.Perintah, "Пуск-uji") || !strings.HasSuffix(strings.TrimRight(cmd.Perintah, `" `), "xxx") || len(cmd.Perintah) < 6000 {
		t.Errorf("baris perintah: %.200q", cmd.Perintah)
	}
	if !strings.Contains(ping.Perintah, "127.0.0.1") || ping.Keterangan == "" || !strings.Contains(ping.Perusahaan, "Microsoft") {
		t.Errorf("%+v", *ping)
	}
	if saya.Privat == 0 || saya.Memori == 0 || cmd.Mulai == 0 {
		t.Errorf("%+v", *saya)
	}
}
