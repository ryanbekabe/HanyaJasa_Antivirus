//go:build windows

package sistem

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procNotifyIcon    = shell32.NewProc("Shell_NotifyIconW")
	procRegisterClass = user32.NewProc("RegisterClassExW")
	procCreateWindow  = user32.NewProc("CreateWindowExW")
	procDefWindow     = user32.NewProc("DefWindowProcW")
	procGetMessage    = user32.NewProc("GetMessageW")
	procDispatch      = user32.NewProc("DispatchMessageW")
	procRegisterMsg   = user32.NewProc("RegisterWindowMessageW")
	procFilterMsg     = user32.NewProc("ChangeWindowMessageFilterEx")
	procIkonDari      = user32.NewProc("CreateIconFromResourceEx")
	procBuatMenu      = user32.NewProc("CreatePopupMenu")
	procTambahMenu    = user32.NewProc("AppendMenuW")
	procBawaanMenu    = user32.NewProc("SetMenuDefaultItem")
	procTampilMenu    = user32.NewProc("TrackPopupMenu")
	procHapusMenu     = user32.NewProc("DestroyMenu")
	procKursor        = user32.NewProc("GetCursorPos")
	procDepan         = user32.NewProc("SetForegroundWindow")
	procPost          = user32.NewProc("PostMessageW")
	procTimer         = user32.NewProc("SetTimer")
	procModul         = kernel32.NewProc("GetModuleHandleW")
)

const (
	pesanTray = 0x8001 // WM_APP+1
	nimTambah = 0
	nimUbah   = 1
	nimHapus  = 2
)

// dataIkon = NOTIFYICONDATAW
type dataIkon struct {
	Ukuran     uint32
	Jendela    uintptr
	ID         uint32
	Tanda      uint32
	Pesan      uint32
	Ikon       uintptr
	Tip        [128]uint16
	Keadaan    uint32
	MaskerKead uint32
	Info       [256]uint16
	Versi      uint32
	JudulInfo  [64]uint16
	TandaInfo  uint32
	GUID       [16]byte
	IkonBalon  uintptr
}

type kelasJendela struct {
	Ukuran, Gaya            uint32
	Proc                    uintptr
	EkstraKelas, EkstraJndl int32
	Instans, Ikon, Kursor   uintptr
	Latar                   uintptr
	Menu, Nama              *uint16
	IkonKecil               uintptr
}

type pesanWindows struct {
	Jendela uintptr
	Pesan   uint32
	W, L    uintptr
	Waktu   uint32
	X, Y    int32
	_       uint32
}

var tray struct {
	sync.Mutex
	h      uintptr
	ikon   [3]uintptr
	warna  Warna
	tip    string
	ada    bool // ikon benar-benar terpasang di taskbar
	tutup  bool
	menu   bool   // hanya disentuh utas jendela
	dibuat uint32 // pesan "TaskbarCreated"
	aksi   Tray
}

func salin16(ke []uint16, s string) {
	r := []rune(s)
	for {
		u, _ := syscall.UTF16FromString(string(r))
		if len(u) <= len(ke) {
			copy(ke, u)
			return
		}
		r = r[:len(r)-1]
	}
}

// kirimIkon dipanggil dengan tray terkunci.
func kirimIkon(aksi uintptr, isi func(d *dataIkon)) bool {
	d := dataIkon{Jendela: tray.h, ID: 1, Tanda: 1 | 2 | 4, Pesan: pesanTray, Ikon: tray.ikon[tray.warna]}
	d.Ukuran = uint32(unsafe.Sizeof(d))
	salin16(d.Tip[:], tray.tip)
	if isi != nil {
		isi(&d)
	}
	r, _, _ := procNotifyIcon.Call(aksi, uintptr(unsafe.Pointer(&d)))
	return r != 0
}

func pasangIkon() {
	tray.Lock()
	defer tray.Unlock()
	if !tray.ada && !tray.tutup {
		tray.ada = kirimIkon(nimTambah, nil)
	}
}

func tampilkanMenu(h uintptr) {
	if tray.menu {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	m, _, _ := procBuatMenu.Call()
	if m == 0 {
		return
	}
	defer procHapusMenu.Call(m)
	pertama := true
	for _, x := range tray.aksi.Menu() {
		if x.Teks == "" {
			procTambahMenu.Call(m, 0x800, 0, 0)
			continue
		}
		f := uintptr(0)
		if x.Mati {
			f |= 1
		}
		if x.Centang {
			f |= 8
		}
		t, _ := syscall.UTF16PtrFromString(x.Teks)
		procTambahMenu.Call(m, f, uintptr(x.ID), uintptr(unsafe.Pointer(t)))
		if pertama && !x.Mati {
			procBawaanMenu.Call(m, uintptr(x.ID), 0)
			pertama = false
		}
	}
	var p struct{ X, Y int32 }
	procKursor.Call(uintptr(unsafe.Pointer(&p)))
	procDepan.Call(h) // tanpa ini menu tidak menutup saat mengeklik tempat lain
	id, _, _ := procTampilMenu.Call(m, 0x100|0x80|0x2, uintptr(p.X), uintptr(p.Y), 0, h, 0)
	procPost.Call(h, 0, 0, 0)
	if id != 0 {
		go tray.aksi.Pilih(int(id))
	}
}

func prosesJendela(h, pesan, w, l uintptr) uintptr {
	switch uint32(pesan) {
	case pesanTray:
		switch uint32(l) & 0xffff {
		case 0x203, 0x405: // klik ganda, klik notifikasi
			go tray.aksi.Buka()
		case 0x205: // klik kanan
			tampilkanMenu(h)
		}
		return 0
	case 0x113: // WM_TIMER: Explorer mungkin belum siap saat login
		pasangIkon()
		return 0
	case tray.dibuat: // Explorer dimulai ulang: ikon harus dipasang lagi
		tray.Lock()
		tray.ada = false
		tray.Unlock()
		pasangIkon()
		return 0
	}
	r, _, _ := procDefWindow.Call(h, pesan, w, l)
	return r
}

// MulaiTray memasang ikon di dekat jam dan melayani menunya di utas tersendiri.
func MulaiTray(a Tray) error {
	siap := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		tray.aksi = a
		for i := range tray.ikon {
			d := dibIkon(Warna(i), 32)
			tray.ikon[i], _, _ = procIkonDari.Call(uintptr(unsafe.Pointer(&d[0])), uintptr(len(d)), 1, 0x30000, 32, 32, 0)
			if tray.ikon[i] == 0 {
				siap <- fmt.Errorf("ikon tidak bisa dibuat")
				return
			}
		}
		n, _ := syscall.UTF16PtrFromString("TaskbarCreated")
		r, _, _ := procRegisterMsg.Call(uintptr(unsafe.Pointer(n)))
		tray.dibuat = uint32(r)
		inst, _, _ := procModul.Call(0)
		nama, _ := syscall.UTF16PtrFromString("HanyaJasaAVTray")
		k := kelasJendela{Proc: syscall.NewCallback(prosesJendela), Instans: inst, Nama: nama}
		k.Ukuran = uint32(unsafe.Sizeof(k))
		if r, _, err := procRegisterClass.Call(uintptr(unsafe.Pointer(&k))); r == 0 {
			siap <- fmt.Errorf("RegisterClassEx: %w", err)
			return
		}
		// Jendela biasa yang tidak pernah ditampilkan: jendela "message-only" tidak menerima TaskbarCreated.
		h, _, err := procCreateWindow.Call(0, uintptr(unsafe.Pointer(nama)), uintptr(unsafe.Pointer(nama)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
		if h == 0 {
			siap <- fmt.Errorf("CreateWindowEx: %w", err)
			return
		}
		// Berjalan sebagai Administrator: izinkan pesan dari Explorer yang berhak lebih rendah.
		procFilterMsg.Call(h, uintptr(tray.dibuat), 1, 0)
		procFilterMsg.Call(h, pesanTray, 1, 0)
		tray.Lock()
		tray.h = h
		if tray.tip == "" {
			tray.tip = "HanyaJasa Antivirus"
		}
		tray.Unlock()
		pasangIkon()
		procTimer.Call(h, 1, 5000, 0)
		siap <- nil
		var m pesanWindows
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	return <-siap
}

// AturTray mengubah warna ikon dan teks yang muncul saat kursor di atasnya.
func AturTray(w Warna, tip string) {
	tray.Lock()
	defer tray.Unlock()
	if w == tray.warna && tip == tray.tip {
		return
	}
	tray.warna, tray.tip = w, tip
	if tray.ada {
		kirimIkon(nimUbah, nil)
	}
}

// TutupTray menghapus ikon agar tidak tertinggal setelah program keluar.
func TutupTray() {
	tray.Lock()
	defer tray.Unlock()
	tray.tutup = true
	if tray.ada {
		kirimIkon(nimHapus, nil)
		tray.ada = false
	}
}

// Notifikasi menampilkan pemberitahuan di pojok layar; tanpa ikon tray, yang penting memakai kotak pesan.
func Notifikasi(judul, pesan string, penting bool) {
	if Kabarkan != nil {
		Kabarkan(judul, pesan, penting, false)
		return
	}
	tray.Lock()
	tampil := tray.ada && kirimIkon(nimUbah, func(d *dataIkon) {
		d.Tanda |= 0x10
		d.TandaInfo = 1
		if penting {
			d.TandaInfo = 2
		}
		salin16(d.JudulInfo[:], judul)
		salin16(d.Info[:], pesan)
	})
	tray.Unlock()
	if !tampil && penting {
		Peringatan(judul, pesan)
	}
}
