package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	unit             = "hanyajasa-pusat"
	jalurUnit        = "/etc/systemd/system/" + unit + ".service"
	petunjukLog      = "Lihat: journalctl -u " + unit + " -n 50"
	petunjukFirewall = "Bila firewall komputer ini aktif, izinkan port tersebut hanya untuk jaringan lokal; caranya di README Pusat."
)

// isiUnit membatasi layanan pada folder datanya sendiri dan jaringan.
const isiUnit = `[Unit]
Description=HanyaJasa Pusat
Wants=network-online.target
After=network-online.target

[Service]
User=` + unit + `
Group=` + unit + `
ExecStart=/usr/local/bin/hanyajasa-pusat layanan
Restart=always
RestartSec=5
UMask=0077
StateDirectory=` + unit + `
StateDirectoryMode=0700
NoNewPrivileges=yes
CapabilityBoundingSet=
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
RestrictNamespaces=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
SystemCallArchitectures=native

[Install]
WantedBy=multi-user.target
`

func folderLayanan() string { return "/var/lib/" + unit }
func exeLayanan() string    { return "/usr/local/bin/hanyajasa-pusat" }
func layananAda() bool      { return ada(jalurUnit) }
func berhakAdmin() bool     { return os.Geteuid() == 0 }

func jalankanPerintah(nama string, arg ...string) error {
	if o, err := exec.Command(nama, arg...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", nama, strings.Join(arg, " "), err, strings.TrimSpace(string(o)))
	}
	return nil
}

func hentikanLayanan() error { return jalankanPerintah("systemctl", "stop", unit) }
func nyalakanLayanan() error { return jalankanPerintah("systemctl", "restart", unit) }

func siapkanLayanan() error {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return errors.New("Linux ini tidak memakai systemd; jalankan sendiri dengan: hanyajasa-pusat jalan")
	}
	u, err := user.Lookup(unit)
	if err != nil {
		if err := jalankanPerintah("useradd", "--system", "--user-group", "--home-dir", folderLayanan(), "--no-create-home", "--shell", "/usr/sbin/nologin", unit); err != nil {
			return err
		}
		if u, err = user.Lookup(unit); err != nil {
			return err
		}
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	if uid == 0 {
		return fmt.Errorf("akun %s tidak boleh root", unit)
	}
	d := folderLayanan()
	if err := os.Mkdir(d, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if st, err := os.Lstat(d); err != nil || !st.IsDir() {
		return fmt.Errorf("%s bukan folder", d)
	}
	return errors.Join(os.Chmod(d, 0o700), os.Lchown(d, uid, gid))
}

func daftarkanLayanan(pengaturan) error {
	if err := os.WriteFile(jalurUnit, []byte(isiUnit), 0o644); err != nil {
		return err
	}
	if err := jalankanPerintah("systemctl", "daemon-reload"); err != nil {
		return err
	}
	return jalankanPerintah("systemctl", "enable", unit)
}

func lepasLayanan() error {
	if !layananAda() {
		return nil
	}
	if err := jalankanPerintah("systemctl", "disable", "--now", unit); err != nil {
		return err
	}
	return errors.Join(os.Remove(jalurUnit), jalankanPerintah("systemctl", "daemon-reload"))
}

func jalankanLayanan(kerja func(berhenti <-chan struct{}) error) error { return kerja(nil) }

// samakanPemilik: berkas yang ditulis root (mis. sandi baru) harus tetap terbaca akun layanan.
func samakanPemilik(jalur string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	st, err := os.Stat(filepath.Dir(jalur))
	if err != nil {
		return err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return os.Lchown(jalur, int(s.Uid), int(s.Gid))
}
