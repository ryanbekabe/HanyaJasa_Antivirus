//go:build !windows

package sistem

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

var kunciTunggal *os.File

func HanyaDiAwan(fs.FileInfo) bool { return false }

// KunciTunggal memastikan hanya satu perlindungan berjalan per folder data.
func KunciTunggal(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, "kunci"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return false
	}
	kunciTunggal = f
	return true
}

// LepasKunci menyerahkan kunci (saat digantikan versi baru).
func LepasKunci() {
	if kunciTunggal != nil {
		kunciTunggal.Close()
		kunciTunggal = nil
	}
}

var errWindows = errors.New("hanya tersedia di Windows")

func JalurPanjang(j string) string                      { return j }
func PrioritasRendah()                                  {}
func MulaiTray(Tray) error                              { return errWindows }
func AturTray(Warna, string)                            {}
func TutupTray()                                        {}
func Tanya(judul, pesan string) bool                    { return false }
func PesanTunggu(judul, pesan string)                   { Peringatan(judul, pesan) }
func DriveLepas() []string                              { return nil }
func Sembunyikan(string)                                {}
func PulihkanTersembunyi(string) []string               { return nil }
func FolderPasang() string                              { return "" }
func JalankanAdmin(string, ...string) error             { return errWindows }
func PasangIntegrasi(exe, pengguna, versi string) error { return errWindows }
func SelaraskanVersi(string)                            {}
func LepasIntegrasi() []error                           { return nil }
func HapusDiriNanti(string) error                       { return errWindows }
func TugasTerpasang() bool                              { return false }
func JalankanTugas() error                              { return errWindows }
func buatTugas(exe, pengguna string, nyala bool) error  { return errWindows }
func regBaca(string) ([]NilaiReg, error)                { return nil, errWindows }
func regTelusuri(string, func(NilaiReg)) error          { return errWindows }
func teksANSI(b []byte) string                          { return string(b) }
func regAda(string) bool                                { return false }
func regHapusNilai(kunci, nama string) error            { return errWindows }
func autostartRegistri() bool                           { return false }

func Notifikasi(judul, pesan string, penting bool) {
	if Kabarkan != nil {
		Kabarkan(judul, pesan, penting, false)
		return
	}
	Peringatan(judul, pesan)
}

func AuditBerkas() (uint32, error)                                              { return 0, errWindows }
func AturAudit(uint32) error                                                    { return errWindows }
func AuditLogin() (uint32, error)                                               { return 0, errWindows }
func AturAuditLogin(uint32) error                                               { return errWindows }
func LoginGagal(time.Duration) ([]GagalLogin, error)                            { return nil, errWindows }
func TandaiLacak(string) error                                                  { return errWindows }
func JejakUmpan([]string, time.Time) ([]JejakTulis, error)                      { return nil, errWindows }
func BekukanProses(int, string, time.Time) (int64, error)                       { return 0, errWindows }
func LanjutkanProses(int, string, int64) error                                  { return errWindows }
func MatikanProses(int, string, int64) error                                    { return errWindows }
func DaftarProses() ([]Proses, error)                                           { return nil, errWindows }
func DaftarRinci() ([]ProsesRinci, error)                                       { return nil, errWindows }
func HapusSaatNyala(string) error                                               { return errWindows }
func HentikanSesiProses()                                                       {}
func BacaProses(int) (Proses, bool)                                             { return Proses{}, false }
func AwasiProses(context.Context, func(), func(KejadianProses)) error           { return errWindows }
func SedangDitulis(string) bool                                                 { return false }
func PantauPerubahan(context.Context, string, func(), func(string, bool)) error { return errWindows }
func JalankanService(func(<-chan struct{})) error                               { return errWindows }
func KeadaanService() (KeadaanSvc, error)                                       { return SvcTidakAda, nil }
func ServiceTerpasang() bool                                                    { return false }
func MulaiService() error                                                       { return errWindows }
func HentikanService() error                                                    { return nil }
func PasangService(string) error                                                { return errWindows }
func HapusService() error                                                       { return errWindows }
func HapusTugas() error                                                         { return errWindows }
func PasangTugas(exe, pengguna string) error                                    { return errWindows }
func FolderDataUmum(string) string                                              { return "" }
func SiapkanFolderAkun(string, LayananWindows) error                            { return errWindows }
func (LayananWindows) Jalankan(func(<-chan struct{})) error                     { return errWindows }
func (LayananWindows) Keadaan() (KeadaanSvc, error)                             { return SvcTidakAda, nil }
func (LayananWindows) Terpasang() bool                                          { return false }
func (LayananWindows) Mulai() error                                             { return errWindows }
func (LayananWindows) Hentikan() error                                          { return nil }
func (LayananWindows) Pasang(_, _, _, _, _ string) error                        { return errWindows }
func (LayananWindows) Hapus() error                                             { return errWindows }
func FolderService() string                                                     { return "" }
func SiapkanFolderService() error                                               { return errWindows }
func SesiPengguna() []uint32                                                    { return nil }
func JalankanDiSesi(uint32, string, ...string) error                            { return errWindows }
func SesiIni() uint32                                                           { return 0 }
func KunciIkon() bool                                                           { return true }
func LepasKunciIkon()                                                           {}
func sidMasuk() []string                                                        { return nil }
func BukaUntukHapus(j string) (*os.File, error)                                 { return os.Open(j) }
func HapusTerbuka(f *os.File) error                                             { return os.Remove(f.Name()) }
func TandaTangan(*os.File) (keadaan, penanda string)                            { return TTTakTau, "" }
