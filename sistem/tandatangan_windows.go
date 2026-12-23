//go:build windows

package sistem

import (
	"encoding/hex"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	wintrust         = syscall.NewLazyDLL("wintrust.dll")
	crypt32          = syscall.NewLazyDLL("crypt32.dll")
	procPercaya      = wintrust.NewProc("WinVerifyTrust")
	procDataTT       = wintrust.NewProc("WTHelperProvDataFromStateData")
	procPenandaTT    = wintrust.NewProc("WTHelperGetProvSignerFromChain")
	procSertTT       = wintrust.NewProc("WTHelperGetProvCertFromChain")
	procKatBuka2     = wintrust.NewProc("CryptCATAdminAcquireContext2") // Windows 8 ke atas
	procKatBuka      = wintrust.NewProc("CryptCATAdminAcquireContext")
	procKatTutup     = wintrust.NewProc("CryptCATAdminReleaseContext")
	procKatHash2     = wintrust.NewProc("CryptCATAdminCalcHashFromFileHandle2")
	procKatHash      = wintrust.NewProc("CryptCATAdminCalcHashFromFileHandle")
	procKatCari      = wintrust.NewProc("CryptCATAdminEnumCatalogFromHash")
	procKatInfo      = wintrust.NewProc("CryptCATCatalogInfoFromContext")
	procKatLepas     = wintrust.NewProc("CryptCATAdminReleaseCatalogContext")
	procNamaSert     = crypt32.NewProc("CertGetNameStringW")
	aksiPeriksaUmum2 = syscall.GUID{Data1: 0x00AAC56B, Data2: 0xCD44, Data3: 0x11D0, Data4: [8]byte{0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE}}
)

type wtBerkas struct { // WINTRUST_FILE_INFO
	ukuran uint32
	jalur  *uint16
	berkas uintptr
	subjek *syscall.GUID
}

type wtKatalog struct { // WINTRUST_CATALOG_INFO
	ukuran, versi          uint32
	katalog, tag, anggota  *uint16
	berkas                 uintptr
	hash                   *byte
	panjangHash            uint32
	konteksKatalog, kelola uintptr
}

type wtData struct { // WINTRUST_DATA
	ukuran                   uint32
	kebijakan, sip           uintptr
	tampilan, cabut, pilihan uint32
	isi                      unsafe.Pointer
	tindakan                 uint32
	keadaan                  uintptr
	url                      *uint16
	bendera, konteks         uint32
	pengaturan               uintptr
}

// TandaTangan memeriksa tanda tangan di dalam berkas, lalu katalog Windows: sebagian besar program bawaan Windows
// ditandatangani lewat katalog. Tidak memakai jaringan, jadi pencabutan sertifikat yang baru tidak terlihat.
func TandaTangan(f *os.File) (keadaan, penanda string) {
	if procPercaya.Find() != nil {
		return TTTakTau, ""
	}
	j, err := syscall.UTF16PtrFromString(f.Name())
	if err != nil {
		return TTTakTau, ""
	}
	b := &wtBerkas{jalur: j, berkas: f.Fd()}
	b.ukuran = uint32(unsafe.Sizeof(*b))
	keadaan, penanda = percaya(1, unsafe.Pointer(b))
	if keadaan != TTTanpa {
		return
	}
	for _, algo := range []string{"SHA256", "SHA1"} {
		if k, p := lewatKatalog(f, j, algo); k == TTSah {
			return k, p
		}
	}
	return TTTanpa, ""
}

func percaya(pilihan uint32, isi unsafe.Pointer) (keadaan, penanda string) {
	d := &wtData{
		tampilan: 2, // WTD_UI_NONE
		pilihan:  pilihan,
		isi:      isi,
		tindakan: 1,             // WTD_STATEACTION_VERIFY
		bendera:  0x10 | 0x1000, // WTD_REVOCATION_CHECK_NONE | WTD_CACHE_ONLY_URL_RETRIEVAL
	}
	d.ukuran = uint32(unsafe.Sizeof(*d))
	aksi := aksiPeriksaUmum2
	const tanpaJendela = ^uintptr(0) // INVALID_HANDLE_VALUE: jangan pernah bertanya
	r, _, _ := procPercaya.Call(tanpaJendela, uintptr(unsafe.Pointer(&aksi)), uintptr(unsafe.Pointer(d)))
	keadaan = keadaanTT(uint32(r))
	if d.keadaan != 0 {
		if keadaan != TTTanpa {
			penanda = namaPenanda(d.keadaan)
		}
		d.tindakan = 2 // WTD_STATEACTION_CLOSE
		procPercaya.Call(tanpaJendela, uintptr(unsafe.Pointer(&aksi)), uintptr(unsafe.Pointer(d)))
	}
	return
}

func namaPenanda(keadaan uintptr) string {
	data, _, _ := procDataTT.Call(keadaan)
	if data == 0 {
		return ""
	}
	tanda, _, _ := procPenandaTT.Call(data, 0, 0, 0)
	if tanda == 0 {
		return ""
	}
	r, _, _ := procSertTT.Call(tanda, 0)
	if r == 0 {
		return ""
	}
	s := *(**struct { // awal CRYPT_PROVIDER_CERT
		ukuran uint32
		sert   uintptr
	})(unsafe.Pointer(&r))
	if s.sert == 0 {
		return ""
	}
	var nama [256]uint16
	procNamaSert.Call(s.sert, 4, 0, 0, uintptr(unsafe.Pointer(&nama[0])), uintptr(len(nama))) // CERT_NAME_SIMPLE_DISPLAY_TYPE
	return syscall.UTF16ToString(nama[:])
}

// lewatKatalog mencari hash berkas di katalog keamanan Windows.
func lewatKatalog(f *os.File, jalur *uint16, algo string) (keadaan, penanda string) {
	var kelola uintptr
	baru := procKatBuka2.Find() == nil && procKatHash2.Find() == nil
	if baru {
		a, _ := syscall.UTF16PtrFromString(algo)
		procKatBuka2.Call(uintptr(unsafe.Pointer(&kelola)), 0, uintptr(unsafe.Pointer(a)), 0, 0)
	} else if algo == "SHA1" { // Windows 7 hanya mengenal SHA-1
		procKatBuka.Call(uintptr(unsafe.Pointer(&kelola)), 0, 0)
	}
	if kelola == 0 {
		return TTTanpa, ""
	}
	defer procKatTutup.Call(kelola, 0)

	hash := make([]byte, 64)
	n := uint32(len(hash))
	var ok uintptr
	if baru {
		ok, _, _ = procKatHash2.Call(kelola, f.Fd(), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&hash[0])), 0)
	} else {
		ok, _, _ = procKatHash.Call(f.Fd(), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&hash[0])), 0)
	}
	if ok == 0 || n == 0 || int(n) > len(hash) {
		return TTTanpa, ""
	}
	hash = hash[:n]
	kat, _, _ := procKatCari.Call(kelola, uintptr(unsafe.Pointer(&hash[0])), uintptr(n), 0, 0)
	if kat == 0 {
		return TTTanpa, ""
	}
	defer procKatLepas.Call(kelola, kat, 0)
	var info struct { // CATALOG_INFO
		ukuran uint32
		jalur  [syscall.MAX_PATH]uint16
	}
	info.ukuran = uint32(unsafe.Sizeof(info))
	if r, _, _ := procKatInfo.Call(kat, uintptr(unsafe.Pointer(&info)), 0); r == 0 {
		return TTTanpa, ""
	}
	tag, _ := syscall.UTF16PtrFromString(strings.ToUpper(hex.EncodeToString(hash)))
	k := &wtKatalog{katalog: &info.jalur[0], tag: tag, anggota: jalur, berkas: f.Fd(), hash: &hash[0], panjangHash: n, kelola: kelola}
	k.ukuran = uint32(unsafe.Sizeof(*k))
	return percaya(2, unsafe.Pointer(k))
}
