package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"hanyajasa/antivirus/sistem"
)

const (
	svc              = sistem.LayananWindows("HanyaJasaPusat")
	petunjukLog      = `Lihat log.txt di C:\ProgramData\HanyaJasaPusat (sebagai Administrator).`
	petunjukFirewall = "Port itu sudah dibuka di Windows Firewall, hanya untuk jaringan lokal."
)

func folderLayanan() string { return sistem.FolderDataUmum("HanyaJasaPusat") }
func exeLayanan() string {
	return filepath.Join(filepath.Dir(sistem.FolderPasang()), namaLayanan, "hanyajasa-pusat.exe")
}
func layananAda() bool       { return svc.Terpasang() }
func berhakAdmin() bool      { return sistem.Admin() }
func hentikanLayanan() error { return svc.Hentikan() }
func nyalakanLayanan() error { return svc.Mulai() }
func siapkanLayanan() error  { return sistem.SiapkanFolderAkun(folderLayanan(), svc) }

func netsh(arg ...string) error {
	if o, err := sistem.Perintah("netsh", append([]string{"advfirewall", "firewall"}, arg...)...).CombinedOutput(); err != nil {
		return fmt.Errorf("Windows Firewall: %w: %s", err, strings.TrimSpace(string(o)))
	}
	return nil
}

func daftarkanLayanan(p pengaturan) error {
	dari, err := p.jaringanFirewall()
	if err != nil {
		return err
	}
	if err := svc.Pasang(exeLayanan(), "layanan", svc.Akun(), namaLayanan, "Dasbor keadaan komputer yang memakai HanyaJasa Antivirus di jaringan ini."); err != nil {
		return err
	}
	netsh("delete", "rule", "name="+namaLayanan) // gagal bila belum ada
	return netsh("add", "rule", "name="+namaLayanan, "dir=in", "action=allow", "protocol=TCP", "localport="+strconv.Itoa(p.Port), "remoteip="+dari, "program="+exeLayanan())
}

func lepasLayanan() error {
	if err := svc.Hapus(); err != nil {
		return err
	}
	netsh("delete", "rule", "name="+namaLayanan)
	return nil
}

// jalankanLayanan dipanggil Windows. Log ditulis ke folder data karena service tidak punya layar.
func jalankanLayanan(kerja func(berhenti <-chan struct{}) error) error {
	var hasil error
	err := svc.Jalankan(func(berhenti <-chan struct{}) {
		j, tanda := filepath.Join(folderLayanan(), "log.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY
		if st, err := os.Stat(j); err == nil && st.Size() > 1<<20 {
			tanda = os.O_CREATE | os.O_TRUNC | os.O_WRONLY
		}
		if f, err := os.OpenFile(j, tanda, 0o600); err == nil {
			log.SetOutput(f)
			os.Stdout = f
		}
		if hasil = kerja(berhenti); hasil != nil {
			log.Print("Gagal: ", hasil)
			os.Exit(1) // berakhir tidak wajar: Windows menyalakannya lagi
		}
	})
	return errors.Join(err, hasil)
}

func samakanPemilik(string) error { return nil } // hak berkas diwarisi dari foldernya
