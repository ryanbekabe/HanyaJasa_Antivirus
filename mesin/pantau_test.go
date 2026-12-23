package mesin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func tungguBerkas(t *testing.T, dapat <-chan string, mau string, batas time.Duration) {
	t.Helper()
	select {
	case j := <-dapat:
		if j != mau {
			t.Fatalf("dapat %s, mau %s", j, mau)
		}
	case <-time.After(batas):
		t.Fatalf("%s tidak terdeteksi dalam %v", mau, batas)
	}
}

func tidakAda(t *testing.T, dapat <-chan string, lama time.Duration) {
	t.Helper()
	select {
	case j := <-dapat:
		t.Fatalf("tidak diharapkan: %s", j)
	case <-time.After(lama):
	}
}

// Kabar tiruan: pemotretan dibuat sangat jarang agar yang diuji hanya jalur seketika.
func TestPemantauKabar(t *testing.T) {
	d := t.TempDir()
	dapat := make(chan string, 100)
	siapCh := make(chan func(string, bool), 1)
	var sibuk atomic.Bool
	p := &Pemantau{Folder: []string{d}, Interval: time.Hour, Berkas: func(j string) { dapat <- j },
		kabar: func(ctx context.Context, _ string, siap func(), lapor func(string, bool)) error {
			siap()
			siapCh <- lapor
			<-ctx.Done()
			return nil
		},
		ditulis: func(string) bool { return sibuk.Load() }}
	ctx, batal := context.WithCancel(context.Background())
	defer batal()
	go p.Jalankan(ctx)
	lapor := <-siapCh

	sibuk.Store(true)
	exe := tulis(t, d, "a/b/c/dalam.exe", []byte("MZ"))
	for i := 0; i < 5; i++ {
		lapor(exe, false) // banyak kabar, satu pemindaian
	}
	tidakAda(t, dapat, 700*time.Millisecond) // masih ditulis
	sibuk.Store(false)
	tungguBerkas(t, dapat, exe, 3*time.Second)
	lapor(exe, false) // kabar susulan tanpa perubahan
	tidakAda(t, dapat, 700*time.Millisecond)
	tulis(t, d, "a/b/c/dalam.exe", []byte("MZ isi lain")) // sungguh berubah
	lapor(exe, false)
	tungguBerkas(t, dapat, exe, 3*time.Second)

	lapor(tulis(t, d, "a/b/c/catatan.txt", []byte("x")), true) // dalam dan bukan program
	hilang := tulis(t, d, "hilang.exe", []byte("MZ"))
	lapor(hilang, true)
	os.Remove(hilang)
	tidakAda(t, dapat, 2500*time.Millisecond)

	isi := tulis(t, d, "folder-baru/x/setup.exe", []byte("MZ"))
	lapor(filepath.Join(d, "folder-baru"), true) // dipindahkan masuk
	tungguBerkas(t, dapat, isi, 3*time.Second)
	txt := tulis(t, d, "surat.txt", []byte("x"))
	lapor(txt, true)
	tungguBerkas(t, dapat, txt, 5*time.Second)
	tidakAda(t, dapat, 300*time.Millisecond)
}

// Kabar yang terlewat (penampung penuh) memicu pemotretan ulang.
func TestPemantauTerlewat(t *testing.T) {
	d := t.TempDir()
	dapat := make(chan string, 10)
	siapCh := make(chan func(string, bool), 1)
	p := &Pemantau{Folder: []string{d}, Interval: 200 * time.Millisecond, Berkas: func(j string) { dapat <- j },
		kabar: func(ctx context.Context, _ string, siap func(), lapor func(string, bool)) error {
			siap()
			siapCh <- lapor
			<-ctx.Done()
			return nil
		},
		ditulis: func(string) bool { return false }}
	ctx, batal := context.WithCancel(context.Background())
	defer batal()
	go p.Jalankan(ctx)
	lapor := <-siapCh
	time.Sleep(600 * time.Millisecond) // sesudah ini pemotretan tiap 30 detik
	j := tulis(t, d, "terlewat.exe", []byte("MZ"))
	lapor("", false)
	tungguBerkas(t, dapat, j, 5*time.Second)
}

func TestPantauWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("khusus Windows")
	}
	d := t.TempDir()
	dapat := make(chan string, 1000)
	p := &Pemantau{Folder: []string{d}, Interval: time.Hour, Berkas: func(j string) { dapat <- j }}
	ctx, batal := context.WithCancel(context.Background())
	selesai := make(chan struct{})
	go func() { p.Jalankan(ctx); close(selesai) }()
	time.Sleep(time.Second)

	mulai := time.Now()
	j := tulis(t, d, "a/b/c/d/virus.exe", []byte("MZ"))
	tungguBerkas(t, dapat, j, 3*time.Second)
	t.Logf("program baru terdeteksi dalam %v", time.Since(mulai))

	// unduhan yang masih terbuka tidak dipindai sebelum ditutup
	j = filepath.Join(d, "unduhan.exe")
	f, err := os.Create(j)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("MZ")
	tidakAda(t, dapat, 1500*time.Millisecond)
	f.Close()
	tungguBerkas(t, dapat, j, 3*time.Second)

	// diganti nama setelah selesai, seperti peramban
	tmp := tulis(t, d, "x.crdownload", []byte("MZ"))
	j = filepath.Join(d, "jadi.exe")
	if err := os.Rename(tmp, j); err != nil {
		t.Fatal(err)
	}
	tungguBerkas(t, dapat, j, 3*time.Second)

	// folder dipindahkan masuk dari luar
	luar := t.TempDir()
	tulis(t, luar, "paket/dalam/alat.exe", []byte("MZ"))
	if err := os.Rename(filepath.Join(luar, "paket"), filepath.Join(d, "paket")); err != nil {
		t.Fatal(err)
	}
	tungguBerkas(t, dapat, filepath.Join(d, "paket", "dalam", "alat.exe"), 3*time.Second)

	// banyak berkas sekaligus
	const n = 300
	for i := 0; i < n; i++ {
		tulis(t, d, "banyak/f"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+time.Duration(i).String()+".exe", []byte("MZ"))
	}
	ada := map[string]bool{}
	batas := time.After(20 * time.Second)
	for len(ada) < n {
		select {
		case j := <-dapat:
			ada[j] = true
		case <-batas:
			t.Fatalf("hanya %d dari %d berkas terdeteksi", len(ada), n)
		}
	}
	batal()
	select {
	case <-selesai:
	case <-time.After(3 * time.Second):
		t.Fatal("pemantau tidak berhenti")
	}
}
