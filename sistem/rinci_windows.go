//go:build windows

package sistem

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procTanyaProses = ntdll.NewProc("NtQueryInformationProcess")
	procMemori      = kernel32.NewProc("K32GetProcessMemoryInfo")
	versiDLL        = syscall.NewLazyDLL("version.dll")
	procVersiUkuran = versiDLL.NewProc("GetFileVersionInfoSizeW")
	procVersi       = versiDLL.NewProc("GetFileVersionInfoW")
	procVersiNilai  = versiDLL.NewProc("VerQueryValueW")
)

// DaftarRinci mengembalikan semua proses yang berjalan dalam susunan pohon. Kolom yang ditolak Windows dibiarkan kosong.
func DaftarRinci() ([]ProsesRinci, error) {
	var o []ProsesRinci
	err := telusuriProses(func(p Proses, nama string, h syscall.Handle) {
		if p.PID == 0 { // System Idle Process
			return
		}
		r := ProsesRinci{PID: p.PID, Induk: p.Induk, Mulai: p.Mulai, Nama: nama, Jalur: p.Jalur}
		if h != 0 {
			r.Perintah = barisPerintah(h)
			r.Privat, r.Memori = memoriProses(h)
			var c, k, t, u syscall.Filetime
			if syscall.GetProcessTimes(h, &c, &k, &t, &u) == nil {
				r.CPU = (lama100ns(t) + lama100ns(u)) / 10000
			}
		}
		if p.Jalur != "" {
			r.Keterangan, r.Perusahaan = keteranganBerkas(p.Jalur)
		}
		o = append(o, r)
	})
	return SusunPohon(o), err
}

func lama100ns(f syscall.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }

// barisPerintah memakai ProcessCommandLineInformation (Windows 8.1 ke atas), yang tidak perlu membaca memori proses itu.
func barisPerintah(h syscall.Handle) string {
	type teksUnicode struct {
		panjang, maks uint16
		isi           uintptr
	}
	const kepala = unsafe.Sizeof(teksUnicode{})
	b := make([]uintptr, 512) // uintptr agar rata untuk teksUnicode
	for i := 0; i < 3; i++ {
		ukuran := uintptr(len(b)) * unsafe.Sizeof(b[0])
		var perlu uint32
		r, _, _ := procTanyaProses.Call(uintptr(h), 60, uintptr(unsafe.Pointer(&b[0])), ukuran, uintptr(unsafe.Pointer(&perlu)))
		switch uint32(r) {
		case 0:
			t := (*teksUnicode)(unsafe.Pointer(&b[0]))
			awal := t.isi - uintptr(unsafe.Pointer(&b[0]))
			if t.panjang == 0 || awal < kepala || awal+uintptr(t.panjang) > ukuran {
				return ""
			}
			return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Add(unsafe.Pointer(&b[0]), awal)), t.panjang/2))
		case 0xC0000004, 0xC0000023, 0x80000005: // penampung kurang besar
			if perlu == 0 || perlu > 1<<20 {
				return ""
			}
			b = make([]uintptr, uintptr(perlu)/unsafe.Sizeof(b[0])+2)
		default:
			return ""
		}
	}
	return ""
}

func memoriProses(h syscall.Handle) (privat, kerja uint64) {
	var m struct { // PROCESS_MEMORY_COUNTERS_EX
		ukuran, salah                                     uint32
		puncakKerja, kerja, a, b, c, d, halaman, puncakHl uintptr
		privat                                            uintptr
	}
	m.ukuran = uint32(unsafe.Sizeof(m))
	if r, _, _ := procMemori.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.ukuran)); r == 0 {
		return 0, 0
	}
	return uint64(m.privat), uint64(m.kerja)
}

type ketBerkas struct {
	ukuran, ubah           int64
	keterangan, perusahaan string
}

var ingatKet = struct {
	sync.Mutex
	d map[string]ketBerkas
}{d: map[string]ketBerkas{}}

// keteranganBerkas membaca Description dan Company Name dari berkas program; hasilnya diingat selama berkasnya tetap.
func keteranganBerkas(j string) (string, string) {
	st, err := os.Stat(j)
	if err != nil {
		return "", ""
	}
	ingatKet.Lock()
	defer ingatKet.Unlock()
	k, ada := ingatKet.d[j]
	if !ada || k.ukuran != st.Size() || k.ubah != st.ModTime().UnixNano() {
		k = ketBerkas{ukuran: st.Size(), ubah: st.ModTime().UnixNano()}
		k.keterangan, k.perusahaan = bacaVersiBerkas(j)
		if len(ingatKet.d) > 5000 {
			ingatKet.d = map[string]ketBerkas{}
		}
		ingatKet.d[j] = k
	}
	return k.keterangan, k.perusahaan
}

func bacaVersiBerkas(j string) (keterangan, perusahaan string) {
	p, err := syscall.UTF16PtrFromString(j)
	if err != nil {
		return
	}
	n, _, _ := procVersiUkuran.Call(uintptr(unsafe.Pointer(p)), 0)
	if n == 0 || n > 16<<20 {
		return
	}
	b := make([]byte, n)
	if r, _, _ := procVersi.Call(uintptr(unsafe.Pointer(p)), 0, n, uintptr(unsafe.Pointer(&b[0]))); r == 0 {
		return
	}
	nilai := func(kunci string) []uint16 { // panjang dalam satuan yang dikembalikan Windows
		q, _ := syscall.UTF16PtrFromString(kunci)
		var isi *uint16
		var pj uint32
		if r, _, _ := procVersiNilai.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&isi)), uintptr(unsafe.Pointer(&pj))); r == 0 || isi == nil || pj == 0 {
			return nil
		}
		return unsafe.Slice(isi, pj)
	}
	bahasa := []string{"040904b0", "040904e4", "000004b0"}
	if t := nilai(`\VarFileInfo\Translation`); len(t) >= 4 { // panjangnya byte: pasangan pertama selalu 4 byte
		bahasa = append([]string{fmt.Sprintf("%04x%04x", t[0], t[1])}, bahasa...)
	}
	for _, x := range bahasa {
		keterangan = syscall.UTF16ToString(nilai(`\StringFileInfo\` + x + `\FileDescription`))
		perusahaan = syscall.UTF16ToString(nilai(`\StringFileInfo\` + x + `\CompanyName`))
		if keterangan != "" || perusahaan != "" {
			return
		}
	}
	return
}
