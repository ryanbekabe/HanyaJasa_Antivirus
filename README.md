# HanyaJasa Antivirus (versi sederhana)

Antivirus + **Internet Security** ringan untuk Windows, ditulis dalam Go tanpa pustaka luar.
Satu berkas `.exe` (±6 MB) yang memasang dirinya sendiri; antarmukanya berupa dasbor di peramban
(`http://127.0.0.1:47110`, hanya bisa dibuka dari komputer itu sendiri).

> ⚠️ Ini proyek belajar/versi awal, **bukan pengganti Microsoft Defender**. Biarkan Defender tetap aktif;
> HanyaJasa Antivirus bisa berjalan berdampingan sebagai lapisan tambahan.

## Fitur

| Bagian | Fitur | Cara kerja |
|---|---|---|
| Antivirus | Pemindaian tanda (signature) | SHA-256 berkas dicocokkan dengan basis tanda |
| | Pola gaya YARA | potongan teks/byte khas malware (skrip pengunduh PowerShell/VBS, perusak cadangan ransomware, autorun.inf, …), juga dalam teks UTF-16 (berkas `.lnk`) |
| | Heuristik | ekstensi ganda `Faktur.pdf.exe`, karakter pembalik nama (RLO), program menyamar `.jpg/.pdf`, program terkemas (entropi tinggi), program di Temp/Startup |
| | Tanda Saya | pengguna menambah hash/pola sendiri dari dasbor (ambil hash berkas, buat pola, impor daftar); tersimpan di `tanda-saya.txt` di folder data. Tanda yang mengenai berkas Windows atau aplikasi ini ditolak |
| | Isi arsip ZIP | entri di dalam `.zip` ikut diperiksa (dengan batas ukuran, aman dari bom zip) |
| | Pindai cepat / penuh / jalur | cepat = Downloads, Desktop, Documents, Temp, AppData, Startup + program startup |
| | Perlindungan waktu-nyata | folder rawan dipantau tiap 3 detik; berkas baru dipindai setelah selesai diunduh |
| | Karantina | berkas diacak (XOR) lalu dihapus dari tempat asal; bisa dipulihkan atau dihapus permanen |
| | Perisai Ransomware | **bawaan mati**; dua berkas umpan (satu terlihat, satu tersembunyi) di Desktop, Documents, Pictures, dan Downloads diperiksa tiap detik. Bila isinya diubah, namanya ditambahi ekstensi, atau hilang di dua folder, muncul peringatan |
| | Pelacak pelaku | selama perisai aktif, audit Windows (event 4663) mencatat program yang mengubah umpan. Program itu langsung **dibekukan** dan ditampilkan beserta lokasi, PID, baris perintah, dan induknya; pengguna memilih **Matikan & karantina** atau **Lanjutkan**. Butuh Administrator. Berkas yang terkunci sebelum umpan tersentuh tidak bisa diselamatkan |
| | Laporan darurat | **otomatis hanya bila pengguna setuju**, atau lewat tombol: rincian pelaku, berkas programnya, ekstensi baru, catatan tebusan, dan kontak pengguna dikirim ke `www.hanyajasa.com/api/darurat.php`, lalu diteruskan ke tim HanyaJasa |
| | Data OS | laporan darurat dan sampel memuat versi Windows (rilis, build, x86/x64/ARM64), tagar seperti `#Windows11`, dan rekap 30 hari per versi. Server hanya menyimpan jumlahnya (`rekap-os.json`, 90 hari) |
| | Pindai terjadwal | **bawaan mati**; pindai cepat tiap hari atau tiap minggu, jadwal yang terlewat dijalankan setelah komputer menyala |
| Internet Security | Perlindungan web | domain malware & phishing (±18.000) diarahkan ke `0.0.0.0` lewat berkas `hosts` — berlaku untuk semua peramban & program |
| | Blokir IP berbahaya | server kendali botnet (Feodo Tracker) & jaringan jahat (Spamhaus DROP) diblokir lewat Windows Firewall (masuk & keluar) |
| | Firewall per program | blokir akses internet sebuah `.exe` |
| | Pemantau koneksi | daftar koneksi aktif per program; tujuan yang masuk daftar IP berbahaya ditandai merah |
| Sistem | Pemeriksaan Keamanan | antivirus utama, firewall, versi & pembaruan Windows, UAC, SmartScreen, Remote Desktop, SMB1, login otomatis, proxy, ekstensi berkas; hanya membaca |
| | Program startup | daftar program yang ikut jalan saat Windows menyala (registri Run/RunOnce + folder Startup), dipindai, bisa dimatikan |
| | Pembaruan otomatis | tanda, daftar domain, dan daftar IP diunduh ulang tiap 24 jam; tanda HanyaJasa diperiksa tiap 30 menit |
| | Program berjalan | hash program yang berjalan dicatat tiap menit di komputer itu dan ikut dipindai (dilaporkan, tidak dikarantina otomatis) |
| | Statistik program | **hanya bila pengguna setuju**: SHA-256, nama berkas, ukuran, hasil pindai, versi Windows, versi aplikasi, dan pengenal acak dikirim ke `www.hanyajasa.com/api/program.php`. Mencabut persetujuan menghapus datanya di server |
| | Autostart | jalan otomatis (tanpa jendela) saat login; aplikasi terpasang menyala dengan hak admin |
| | Ikon di dekat jam | hijau = terlindungi, kuning = ada perlindungan mati/dijeda, merah = ada ancaman; klik kanan untuk pindai, jeda, perbarui, keluar |
| | Pintasan Startup | program tujuan `.lnk` di folder Startup ikut dipindai, juga saat pintasannya baru muncul |
| | Flashdisk | dipindai saat dicolok; folder yang disembunyikan virus shortcut ditampilkan lagi |
| | Menu klik kanan Explorer | **Pindai dengan HanyaJasa Antivirus** pada berkas, folder, dan drive |
| | Kirim sampel | atas persetujuan pengguna, berkas dikirim sebagai ZIP bersandi (`infected`) ke server HanyaJasa, diteruskan ke tim HanyaJasa untuk diperiksa dan dapat disimpan sebagai sampel; salinan di server langsung dihapus |
| | Sampel buronan | daftar SHA-256 dari `www.hanyajasa.com/api/buronan.php` dicocokkan **di komputer pengguna** tiap jam dengan program yang pernah berjalan & isi karantina. Bila cocok, pengguna ditanya; pilihan lain: kirim otomatis (hanya berkas program) atau jangan pernah |
| | Satu proses | membuka aplikasi lagi, dari folder mana pun, hanya menampilkan dasbor yang sudah berjalan |

Tingkat hasil: skor ≥ 100 **Berbahaya** (dikarantina otomatis), skor ≥ 60 **Mencurigakan** (dilaporkan;
bisa diatur ikut dikarantina).

## Cara memakai

1. Unduh `HanyaJasaAV-<versi>-windows-amd64.zip` dari **Releases** (atau tab **Actions → Artifacts**), ekstrak.
2. Klik dua kali **HanyaJasaAV.exe**, pilih **Ya** untuk memasang, lalu setujui permintaan Administrator.
   Aplikasi dipasang di `C:\Program Files\HanyaJasa Antivirus`; folder unduhan boleh dihapus.
   (Pilih **Tidak** untuk menjalankannya tanpa dipasang.)
3. Dasbor terbuka di peramban. Klik **Perbarui**, lalu nyalakan saklar yang diinginkan. Selanjutnya buka
   dari ikon di dekat jam atau menu Start. Windows 11 menyembunyikan ikon baru di balik tanda **^**;
   seret ke dekat jam agar selalu terlihat.
4. Uji dengan berkas EICAR (berkas uji standar, bukan virus): https://www.eicar.org/download-anti-malware-testfile/

Windows SmartScreen mungkin memperingatkan karena `.exe` belum bertanda tangan digital:
pilih **More info → Run anyway**.

Baris perintah (`hjav.exe`):

```
hjav.exe pindai D:\ C:\Users\Nama\Downloads   (kode keluar 1 bila ada ancaman)
hjav.exe pindai D:\ --karantina
hjav.exe perbarui
hjav.exe sumber C:\...\wpscloudsvr.exe     (apa yang membuat program ini berjalan otomatis)
hjav.exe karantina daftar | pulihkan <id> | hapus <id>
hjav.exe periksa                            (pengaturan keamanan Windows)
hjav.exe autostart nyala | mati
HanyaJasaAV.exe pasang | copot
```

Mencopot: **Settings → Apps → HanyaJasa Antivirus → Uninstall**. Blokir hosts dan firewall ikut dilepas;
folder data (termasuk karantina) disimpan.

Data (konfigurasi, karantina, log, daftar unduhan) disimpan di `%APPDATA%\HanyaJasaAV`.
Mematikan Perlindungan Web mengembalikan berkas `hosts` seperti semula; mematikan Blokir IP
menghapus aturan firewall `HanyaJasaAV_*`.

## Cari sumber startup

Menu **Program Startup → Cari sumber startup** menelusuri apa yang membuat sebuah program terus berjalan:
Registry (Run, RunOnce, Policies, Winlogon, Active Setup, IFEO), Service, Task Scheduler, folder Startup,
ekstensi/COM, WMI, dan proses induknya bila sedang berjalan. Service & tugas hanya dinonaktifkan (bisa
dinyalakan lagi); entri Run & folder Startup dihapus. Daftar di bawahnya menampilkan semua program otomatis,
termasuk tugas terjadwal & service yang bukan bawaan Windows, beserta hasil pindainya (`hjav.exe startup`). Milik Windows tidak bisa dimatikan dari sini.

## Pembaruan aplikasi otomatis

Sejak v0.1.3 aplikasi memeriksa versi baru sesaat setelah menyala lalu tiap 6 jam, mengunduh, memasang,
dan memulai ulang dirinya. Bisa dimatikan lewat saklar **Perbarui aplikasi otomatis**, atau dipasang
manual lewat tombol **Cek versi baru** di Ringkasan. Pengaturan, karantina, dan autostart tidak berubah.

- Manifes `versi.json` ditandatangani Ed25519; manifes tanpa tanda tangan sah, ZIP dengan SHA-256 berbeda,
  dan versi yang lebih lama ditolak.
- Program baru dicoba dulu sebelum ditukar. Bila tidak menyala, versi lama dikembalikan otomatis.
- Kunci privat penerbit ada di `~/.config/hanyajasa/antivirus-pembaruan-privat.key` (tidak di repo).
  **Cadangkan**: bila hilang, pengguna harus memasang manual versi dengan kunci publik baru.

## Menambah tanda virus

Sunting `tanda/tanda.txt` (format dijelaskan di kepala berkas), jalankan `go generate ./tanda`, push ke `main`, lalu salin ke server:
`cp tanda/tanda.txt /var/www/html/web/www.hanyajasa.com/unduh/antivirus/tanda.txt`.
Komputer pengguna mengambilnya lewat **Perbarui** (dan otomatis tiap 24 jam) dari
`https://www.hanyajasa.com/unduh/antivirus/tanda.txt`. Konfigurasi v0.1.0 yang masih memakai
alamat GitHub lama dipindahkan otomatis ke alamat ini.

Basis hash besar seperti MalwareBazaar kini memerlukan **Auth-Key gratis** dari https://auth.abuse.ch/ —
isi `url` dan `header_nilai` pada sumber `malwarebazaar` di Pengaturan, lalu ubah `aktif` menjadi `true`.

## Mencocokkan statistik program

Penerima dan basis datanya dipasang oleh `sudo bash server/pasang.sh`. Pencocokan dijalankan di server, bukan di aplikasi:
otomatis tiap hari sekitar pukul 05.43 (maks. 400 hash) oleh `hanyajasa-antivirus-cocokkan.timer`
(temuan baru dan kegagalan dikabarkan ke tim HanyaJasa), atau manual:

```
sudo -u www-data php7.4 server/cocokkan.php 100       # cocokkan 100 hash
sudo -u www-data php7.4 server/cocokkan.php laporan   # hasil + baris siap tempel ke tanda/tanda.txt
journalctl -u hanyajasa-antivirus-cocokkan            # catatan jadwal harian
```

CIRCL hashlookup dipakai tanpa kunci. Kunci MalwareBazaar (`ABUSECH_KEY`) dan VirusTotal (`VIRUSTOTAL_KEY`) diisi di
`/etc/hanyajasa-notif/program.conf` (root:www-data 0640, komentar memakai `;`). **API gratis VirusTotal tidak boleh dipakai
dalam produk atau layanan komersial**; untuk itu perlu API Premium. Syarat pemakaian komersial abuse.ch juga perlu diperiksa.
Kiriman bersifat anonim dan bisa dipalsukan, jadi periksa dulu sebelum menambahkan tanda untuk semua pengguna.

## Meminta sampel buronan

```
sudo hanyajasa-antivirus-buronan tambah <sha256> [catatan]   # minta sampelnya
sudo hanyajasa-antivirus-buronan daftar                      # yang dicari & yang selesai
sudo hanyajasa-antivirus-buronan hapus <sha256>              # berhenti mencari
```

Dari HP atau komputer lain: https://www.hanyajasa.com/admin/buronan.php (menu **Buronan Antivirus**, perlu login admin).

Begitu satu sampel diterima, hash itu otomatis hilang dari daftar aplikasi. Kiriman lain yang telanjur
berjalan masih diterima sampai 3 sampel per hash; sisanya ditolak (HTTP 410). Server memastikan isi ZIP sesuai
SHA-256 yang diminta, lalu menghapus ZIP-nya. Berkas di atas 20 MB tidak bisa dikirim.

## Menambah database virus

Buka https://www.hanyajasa.com/admin/tanda.php (menu **Database Virus**). Hash diperiksa dulu di MalwareBazaar dan CIRCL;
berkas yang dikenal sah ditolak. Tambahannya disimpan di basis data server dan digabungkan dengan `tanda.txt` rilis saat
aplikasi mengunduh `/unduh/antivirus/tanda.txt`, jadi tidak hilang ketika versi baru diterbitkan. Pola tetap ditambahkan lewat `tanda/tanda.txt`.

## Kompilasi

GitHub Actions (`.github/workflows/build.yml`) otomatis menguji di Windows & Linux dan mengompilasi
`.exe` untuk amd64, 386, dan arm64 setiap push. Untuk rilis:

```
# naikkan const Versi di main.go, lalu
git tag v0.1.4 && git push origin v0.1.4
# setelah Actions selesai, salin ke halaman unduhan www.hanyajasa.com
bash terbitkan_hanyajasa_com.sh v0.1.4
```

Manual (Linux/macOS/Windows dengan Go 1.22+): `go test ./... && bash buat_rilis.sh`.

## Struktur

```
main.go          perintah CLI & server dasbor
layanan.go       penghubung semua fitur, pembaruan, Internet Security
api.go           API JSON dasbor (token + cek Host, hanya 127.0.0.1)
pasang.go        pasang/copot, menu Explorer, menghentikan versi yang berjalan
tray.go          warna & menu ikon tray, jeda, flashdisk
tandasaya.go     tanda buatan pengguna
program.go       catatan program berjalan & statistik dengan persetujuan
ransomware.go    perisai ransomware (berkas umpan: mesin/umpan.go)
pelaku.go        melacak, membekukan, dan menindak program yang mengubah umpan (sistem/pelacak*.go)
darurat.go       laporan darurat ke HanyaJasa
jadwal.go        pindai cepat terjadwal
sampel.go        kirim sampel virus atas permintaan pengguna
buronan.go       sampel yang diminta HanyaJasa: cocokkan lokal, tanya, kirim
server/          penerima sampel, statistik & daftar buronan di www.hanyajasa.com (PHP), pasang: sudo bash server/pasang.sh
klien.go         bicara dengan proses yang sedang berjalan
aplikasi.go      pembaruan aplikasi: pasang, mulai ulang, kembali bila gagal
pembaruan/       manifes bertanda tangan, unduh, tukar .exe
alat/manifes/    alat penerbit: kunci & versi.json
mesin/           pemindai, heuristik, ZIP, karantina, pemantau waktu-nyata
internet/        hosts, firewall (netsh), koneksi (netstat/tasklist), daftar domain & IP
sistem/          proses tanpa jendela, admin, startup, autostart, ikon tray, satu proses, pemasangan, flashdisk
dasbor/          antarmuka HTML
tanda/tanda.txt  basis tanda bawaan (tertanam di .exe sebagai tanda.gz)
tanda/aman.txt   SHA-256 rilis resmi lama yang tidak dianggap ancaman
```

## Batasan versi sederhana (rencana berikutnya)

- Waktu-nyata memakai polling, belum mencegat berkas **sebelum** dijalankan (antivirus komersial memakai
  driver kernel minifilter yang wajib bertanda tangan Microsoft).
- Belum ada pemindaian memori/proses, emulasi, atau kecerdasan mesin; deteksi bergantung pada tanda & pola.
- Belum ada penanda tangan kode (code signing).
- Terpasang untuk satu akun Windows (yang memasang); akun lain tidak punya ikon dan autostart sendiri.
- Folder data tetap di `%APPDATA%` milik pengguna walau aplikasi berhak admin, jadi program jahat yang sudah
  berjalan di akun yang sama masih bisa mengubah pengaturannya.
- Pemantau koneksi belum bisa memutus koneksi secara langsung (gunakan Firewall per program).
