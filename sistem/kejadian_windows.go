//go:build windows

package sistem

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procMulaiSesi  = advapi32.NewProc("StartTraceW")
	procAturSesi   = advapi32.NewProc("ControlTraceW")
	procBukaSesi   = advapi32.NewProc("OpenTraceW")
	procBacaSesi   = advapi32.NewProc("ProcessTrace")
	procTutupSesi  = advapi32.NewProc("CloseTrace")
	guidProses     = syscall.GUID{Data1: 0x3D6FA8D0, Data2: 0xFE05, Data3: 0x11D0, Data4: [8]byte{0x9D, 0xDA, 0x00, 0xC0, 0x4F, 0xD7, 0xBA, 0x7C}}
	guidSesiProses = syscall.GUID{Data1: 0x6B1D5E0C, Data2: 0x2F6B, Data3: 0x4C57, Data4: [8]byte{0x9A, 0x4E, 0x48, 0x4A, 0x41, 0x56, 0x50, 0x31}}
)

// namaSesiProses: hanya satu sesi bernama sama yang bisa hidup; yang baru menghentikan yang lama.
var namaSesiProses = "HanyaJasaAV-Proses"

// sifatSesi adalah EVENT_TRACE_PROPERTIES beserta ruang namanya. WNODE_HEADER diawali 48 byte.
type sifatSesi struct {
	ukuran, penyedia                                     uint32
	riwayat, waktu                                       [2]uint32
	guid                                                 syscall.GUID
	jam, bendera                                         uint32
	penampung, minPenampung, maksPenampung, maksBerkas   uint32
	mode, siram, nyala                                   uint32
	umur                                                 int32
	jumlah, kosong, hilang, ditulis, hilangLog, hilangRT uint32
	utas                                                 uintptr
	letakBerkas, letakNama                               uint32
	_                                                    uint32 // ukuran EVENT_TRACE_PROPERTIES di Windows 32-bit dibulatkan ke 120
	nama                                                 [256]uint16
}

func sifatBaru() *sifatSesi {
	s := &sifatSesi{}
	s.ukuran = uint32(unsafe.Sizeof(*s))
	s.letakNama = uint32(unsafe.Offsetof(s.nama))
	return s
}

// arg64 memecah nilai 64-bit yang diteruskan apa adanya: dua argumen di Windows 32-bit.
func arg64(v uint64) []uintptr {
	if unsafe.Sizeof(uintptr(0)) == 4 {
		return []uintptr{uintptr(uint32(v)), uintptr(uint32(v >> 32))}
	}
	return []uintptr{uintptr(v)}
}

// HentikanSesiProses menutup sesi pengawasan, termasuk sisa proses yang berhenti mendadak: sesi ETW tidak ikut mati.
func HentikanSesiProses() {
	n, _ := syscall.UTF16PtrFromString(namaSesiProses)
	procAturSesi.Call(append(arg64(0), uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(sifatBaru())), 1)...) // EVENT_TRACE_CONTROL_STOP
}

var sesiProses struct { // panggilan balik Windows tidak bisa dilepas, jadi cukup dibuat sekali
	sync.Mutex
	balik uintptr
	lapor func(KejadianProses)
}

// kepalaRekam adalah awal EVENT_RECORD.
type kepalaRekam struct {
	ukuran, jenis, bendera, sifat uint16
	utas, pid                     uint32
	waktu                         [2]uint32
	penyedia                      syscall.GUID
	id                            uint16
	versi, saluran, tingkat, op   uint8
	tugas                         uint16
	kunci                         [2]uint32
	cpu                           [2]uint32
	aktivitas                     syscall.GUID
	konteks                       uint32
	jumlahTambahan, panjang       uint16
	tambahan                      uintptr
	data                          *byte
}

func terimaRekam(r *kepalaRekam) uintptr {
	if r == nil || r.penyedia != guidProses || r.op < ProsesMulai || r.op > ProsesSemula || r.data == nil || r.panjang == 0 {
		return 0
	}
	ptr := 8
	if r.bendera&0x20 != 0 { // EVENT_HEADER_FLAG_32_BIT_HEADER
		ptr = 4
	}
	if k, ok := bacaKejadian(int(r.op), int(r.versi), ptr, unsafe.Slice(r.data, r.panjang)); ok {
		k.Nama = teksANSI([]byte(k.Nama))
		sesiProses.lapor(k)
	}
	return 0
}

// AwasiProses mengabarkan setiap proses yang lahir dan berakhir, langsung dari kernel, sampai ctx dibatalkan (nil) atau
// sesinya terputus. Butuh Administrator dan Windows 8 ke atas. lapor dipanggil di utas Windows: harus cepat.
func AwasiProses(ctx context.Context, siap func(), lapor func(KejadianProses)) error {
	sesiProses.Lock()
	defer sesiProses.Unlock()
	sesiProses.lapor = lapor
	if sesiProses.balik == 0 {
		sesiProses.balik = syscall.NewCallback(terimaRekam)
	}
	nama, _ := syscall.UTF16PtrFromString(namaSesiProses)
	HentikanSesiProses()
	mulai := func(mode, siram uint32) uintptr {
		s := sifatBaru()
		s.guid, s.jam, s.bendera = guidSesiProses, 1, 0x20000 // WNODE_FLAG_TRACED_GUID
		s.penampung, s.minPenampung, s.maksPenampung = 64, 8, 64
		s.mode, s.siram = 0x02000000|0x100|mode, siram // SYSTEM_LOGGER | REAL_TIME
		s.nyala = 1                                    // EVENT_TRACE_FLAG_PROCESS
		var h [1]uint64
		r, _, _ := procMulaiSesi.Call(uintptr(unsafe.Pointer(&h[0])), uintptr(unsafe.Pointer(nama)), uintptr(unsafe.Pointer(s)))
		return r
	}
	r := mulai(0x10, 100) // EVENT_TRACE_USE_MS_FLUSH_TIMER: kabar diteruskan tiap 0,1 detik
	if r == 87 {
		r = mulai(0, 1)
	}
	if r != 0 {
		return syscall.Errno(r)
	}
	defer HentikanSesiProses()

	// EVENT_TRACE_LOGFILEW; letak isinya berbeda antara 32 dan 64 bit
	const u = unsafe.Sizeof(uintptr(0))
	b := make([]uint64, 64)
	letak := func(l32, l64 uintptr) unsafe.Pointer {
		if u == 4 {
			return unsafe.Add(unsafe.Pointer(&b[0]), l32)
		}
		return unsafe.Add(unsafe.Pointer(&b[0]), l64)
	}
	*(*uintptr)(letak(4, 8)) = uintptr(unsafe.Pointer(nama))
	*(*uint32)(letak(20, 28)) = 0x100 | 0x10000000 // REAL_TIME | EVENT_RECORD
	*(*uintptr)(letak(400, 424)) = sesiProses.balik
	r1, r2, err := procBukaSesi.Call(uintptr(unsafe.Pointer(&b[0])))
	runtime.KeepAlive(nama)
	h := uint64(r1)
	if u == 4 {
		h |= uint64(r2) << 32
	}
	if h == ^uint64(0) || u == 4 && uint32(h) == ^uint32(0) {
		return err
	}
	var tutup sync.Once
	akhiri := func() { tutup.Do(func() { procTutupSesi.Call(arg64(h)...) }) }
	defer akhiri()
	usai := make(chan struct{})
	defer close(usai)
	go func() {
		select {
		case <-ctx.Done():
			HentikanSesiProses() // membuat ProcessTrace kembali
			akhiri()
		case <-usai:
		}
	}()
	siap()
	hs := []uint64{h}
	r, _, _ = procBacaSesi.Call(uintptr(unsafe.Pointer(&hs[0])), 1, 0, 0)
	if ctx.Err() != nil {
		return nil
	}
	if r != 0 {
		return syscall.Errno(r)
	}
	return errors.New("sesi pengawasan dihentikan program lain")
}

// BacaProses mengambil jalur dan waktu lahir satu proses; false bila sudah berakhir atau ditolak Windows.
func BacaProses(pid int) (Proses, bool) {
	x, err := syscall.OpenProcess(0x1000, false, uint32(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return Proses{}, false
	}
	defer syscall.CloseHandle(x)
	b := make([]uint16, 32768)
	n := uint32(len(b))
	if r, _, _ := procNamaProses.Call(uintptr(x), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 || n == 0 {
		return Proses{}, false
	}
	p := Proses{PID: pid, Jalur: jalurAsli(syscall.UTF16ToString(b[:n]))}
	var c, k, t, u syscall.Filetime
	if syscall.GetProcessTimes(x, &c, &k, &t, &u) == nil {
		p.Mulai = c.Nanoseconds()
	}
	return p, true
}
