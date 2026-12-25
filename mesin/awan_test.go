package mesin

import (
	"context"
	"io/fs"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Berkas yang hanya ada di awan tidak dibaca; begitu diunduh, langsung diperiksa.
func TestBerkasAwan(t *testing.T) {
	var diunduh atomic.Bool
	asli := hanyaDiAwan
	hanyaDiAwan = func(i fs.FileInfo) bool { return strings.HasPrefix(i.Name(), "awan") && !diunduh.Load() }

	d := t.TempDir()
	tulis(t, d, "awan-lama.exe", []byte("MZ"))
	biasa := tulis(t, d, "biasa.txt", []byte("x"))
	dilewati := 0
	if err := PemindaiBaru(&Basis{}).PindaiJalur(context.Background(), d, func(h Hasil) {
		if h.Tingkat == Dilewati {
			dilewati++
		} else if h.Jalur != biasa {
			t.Errorf("dibaca: %s", h.Jalur)
		}
	}); err != nil || dilewati != 1 {
		t.Fatalf("dilewati %d, %v", dilewati, err)
	}

	dapat := make(chan string, 10)
	siapCh := make(chan func(string, bool), 1)
	p := &Pemantau{Folder: []string{d}, Interval: 200 * time.Millisecond, Berkas: func(j string) { dapat <- j },
		kabar: func(ctx context.Context, _ string, _ func(), lapor func(string, bool)) error { // tanpa siap: potret tiap Interval
			siapCh <- lapor
			<-ctx.Done()
			return nil
		},
		ditulis: func(string) bool { return false }}
	ctx, batal := context.WithCancel(context.Background())
	selesai := make(chan struct{})
	go func() { p.Jalankan(ctx); close(selesai) }()
	defer func() { batal(); <-selesai; hanyaDiAwan = asli }()
	lapor := <-siapCh
	time.Sleep(300 * time.Millisecond)
	baru := tulis(t, d, "awan-baru.exe", []byte("MZ"))
	lapor(baru, true)
	tidakAda(t, dapat, 1200*time.Millisecond)

	diunduh.Store(true)
	ada := map[string]bool{}
	for len(ada) < 2 {
		select {
		case j := <-dapat:
			ada[j] = true
		case <-time.After(5 * time.Second):
			t.Fatalf("setelah diunduh hanya %v", ada)
		}
	}
}
