# HanyaJasa Antivirus (versi sederhana)

Antivirus + **Internet Security** + **LAN Security** ringan untuk Windows, ditulis dalam Go tanpa pustaka luar.
Unduhan ZIP ±6 MB; aplikasinya memasang dirinya sendiri dan antarmukanya berupa dasbor di peramban
(`http://127.0.0.1:47110`, hanya bisa dibuka dari komputer itu sendiri).
Untuk Windows 10/11 64-bit, 32-bit, dan ARM64. Dokumen ini menjelaskan **v0.14.0**
([riwayat versi](#riwayat-versi)).

> ⚠️ Ini proyek belajar/versi awal, **bukan pengganti Microsoft Defender**. Biarkan Defender tetap aktif;
> HanyaJasa Antivirus bisa berjalan berdampingan sebagai lapisan tambahan.

## Mulai dari sini

| Dipakai untuk | Ikuti |
|---|---|
| Satu komputer milik sendiri | [Panduan komputer pribadi](#panduan-komputer-pribadi) |
| Banyak komputer di kantor, sekolah, atau klinik | [Panduan jaringan LAN kantor](#panduan-jaringan-lan-kantor) |

### Panduan komputer pribadi

1. **Pasang** aplikasinya: langkah 1-3 di [Cara memakai](#cara-memakai).
2. Di dasbor, buka **Ringkasan**. Perlindungan waktu-nyata sudah menyala; tiga saklar ini **bawaannya mati** dan disarankan dinyalakan:
   - **Perlindungan web** dan **Blokir IP**: memblokir alamat berbahaya;
   - **Perisai Ransomware**: menaruh berkas umpan di Desktop, Documents, Pictures, dan Downloads. Jangan menghapus berkas itu.
3. Klik **Periksa** di **Pemeriksaan Keamanan**, lalu perbaiki yang ditandai. Biarkan Microsoft Defender dan Firewall menyala.
4. Jalankan satu kali pindai penuh. Selanjutnya cukup perhatikan ikon di dekat jam: **hijau** aman, **kuning** ada perlindungan yang mati, **merah** ada ancaman yang perlu diperiksa.
5. Tetap simpan cadangan dokumen di luar komputer. Antivirus apa pun bisa terlambat.

Service Windows dan HanyaJasa Pusat tidak diperlukan untuk satu komputer dengan satu pemakai.

### Panduan jaringan LAN kantor

Langkah 1-3 bisa dipakai sejak v0.13.0. Langkah 4-6 memakai **HanyaJasa Pusat (mulai v0.14.0)** dan boleh dilewati: tanpa Pusat, setiap komputer tetap terlindungi tetapi harus diperiksa satu per satu.

1. **Siapkan akun.** Beri pegawai akun Windows biasa, bukan Administrator, supaya pengaturan tidak bisa mereka ubah.
2. **Pasang di setiap komputer** (Windows 64-bit), dari Command Prompt sebagai Administrator. Mulailah dari 5-10 komputer yang tidak kritis dengan Mode Pantau Saja selama 2-4 minggu. Untuk mencoba di 2-3 komputer lebih dulu, tersedia [panduan uji satu halaman](https://github.com/ryanbekabe/HanyaJasa_Antivirus/blob/main/docs/panduan-uji-awal.pdf):

   ```
   HanyaJasaAV-X.Y.Z-setup-x64.exe /S /SERVICE /PANTAU-SAJA /LENGKAP
   ```

   Selama mode ini ancaman hanya dilaporkan, jadi Microsoft Defender harus tetap menyala. Untuk Windows 32-bit dan ARM64, ekstrak ZIP lalu jalankan `HanyaJasaAV.exe pasang --service --pantau-saja --lengkap`.
3. **Pastikan perlindungan yang bawaannya mati sudah menyala.** `/LENGKAP` (mulai v0.14.0) menyalakan Perisai Ransomware, Perlindungan web, dan Blokir IP; dua yang terakhir menyusul setelah daftarnya selesai diunduh. Dengan v0.13.0, hilangkan `/LENGKAP` dan nyalakan sendiri di setiap komputer: klik kanan ikon di dekat jam → **Buka sebagai Administrator**, lalu nyalakan ketiga saklarnya di Ringkasan. Bila ada aplikasi kantor yang salah terdeteksi, masukkan ke pengecualian.
4. **Siapkan server Pusat** di satu komputer Windows atau Linux yang selalu menyala dan ber-IP tetap: [panduan server](https://github.com/ryanbekabe/HanyaJasa_Antivirus/blob/main/pusat/README.md). Tetapkan IP-nya lebih dulu, karena alamat itu tertanam di setiap komputer yang mendaftar.
5. **Daftarkan setiap komputer.** Di dasbor Pusat, buat kode di **Tambah komputer** (satu kode bisa untuk banyak komputer), lalu di setiap komputer sebagai Administrator:

   ```
   cd "C:\Program Files\HanyaJasa Antivirus"
   hjav.exe pusat daftar HJP1-...
   ```

6. **Periksa hasilnya.** Dalam satu sampai dua menit komputer tampil **Daring** di dasbor Pusat. Yang bertanda "Tanpa Service Windows" pengaturannya belum terkunci.
7. **Setelah masa uji coba**, bila tidak ada salah deteksi, matikan Mode Pantau Saja di setiap komputer sebagai Administrator: `hjav.exe pantau-saja mati`. Baru kemudian pasang di komputer lainnya.

## Fitur

### Antivirus

| Fitur | Cara kerja |
|---|---|
| Pemindaian tanda (signature) | SHA-256 berkas dicocokkan dengan basis tanda |
| Pola gaya YARA | potongan teks/byte khas malware (skrip pengunduh PowerShell/VBS, perusak cadangan ransomware, autorun.inf, …), juga dalam teks UTF-16 (berkas `.lnk`) |
| Heuristik | ekstensi ganda `Faktur.pdf.exe` (diperingatkan walau tanpa tanda lain, kecuali pintasan `.lnk` dan pustaka di `node_modules`), karakter pembalik nama (RLO), program menyamar `.jpg/.pdf`, program terkemas (entropi tinggi), program di Temp/Startup |
| Tanda Saya | pengguna menambah hash/pola sendiri dari dasbor (ambil hash berkas, buat pola, impor daftar); tersimpan di `tanda-saya.txt` di folder data. Tanda yang mengenai berkas Windows atau aplikasi ini ditolak |
| Tanda tangan digital | program Windows yang tampak mencurigakan diperiksa tanda tangannya (Authenticode dan katalog Windows). **Sah**: tanda-tanda lemah dikurangi 30 dan tidak lagi memicu karantina otomatis. **Rusak** (isi berubah setelah ditandatangani) atau **sertifikat dilarang**: skor bertambah. Tidak pernah membatalkan kecocokan hash, pola berbobot 100, Tanda Saya, atau nama yang menyamar. Tanpa tanda tangan tidak dihukum. Penanda tangan tampil di Program Berjalan → Pernah berjalan; `hjav.exe tandatangan <berkas>` memeriksa satu berkas |
| Isi arsip ZIP | entri di dalam `.zip` ikut diperiksa (dengan batas ukuran, aman dari bom zip) |
| Pindai cepat / penuh / jalur | cepat = Downloads, Desktop, Documents, Temp, AppData, Startup + program startup |
| Pindai terjadwal | **bawaan mati**; pindai cepat tiap hari atau tiap minggu, jadwal yang terlewat dijalankan setelah komputer menyala |
| Perlindungan waktu-nyata | Windows mengabarkan perubahan di folder rawan seketika (`ReadDirectoryChangesW`): program dan skrip dipindai ±0,3 detik setelah selesai ditulis, berkas lain ±2 detik. Program di subfolder yang dalam ikut diperiksa. Pemotretan folder tetap berjalan sebagai cadangan (tiap 30 detik; tiap 3 detik bila kabar seketika tidak tersedia). Desktop, Dokumen, dan Unduhan yang dipindahkan ke OneDrive atau drive lain ikut dipantau. Berkas OneDrive yang hanya ada di awan tidak diunduh untuk dipindai; berkas itu diperiksa setelah diunduh, atau saat programnya dijalankan |
| Asal unduhan | bila peramban mencatatnya (`Zone.Identifier`), situs asal ancaman ditampilkan di notifikasi, hasil pindai, dan karantina. Parameter alamat dibuang; hanya dipakai di komputer itu |
| Flashdisk | dipindai saat dicolok; folder yang disembunyikan virus shortcut ditampilkan lagi |
| Program berjalan | Windows mengabarkan setiap program yang mulai berjalan (ETW), lalu hashnya dicatat di komputer itu dan programnya dipindai saat itu juga. Butuh Administrator dan Windows 8 ke atas; selain itu diperiksa tiap 15 detik, yang juga tetap berjalan sebagai cadangan |
| Deteksi perilaku | menilai baris perintah dan siapa yang menjalankannya: dokumen Office yang menjalankan skrip, penghapusan shadow copy, pemulihan atau Defender yang dimatikan, PowerShell yang mengunduh lalu menjalankan (termasuk yang disandikan), mshta/regsvr32 jarak jauh, program yang meniru nama proses Windows, dan lainnya. Bawaannya memperingatkan; **Bekukan perilaku berbahaya** (**bawaan mati**) membekukan yang paling jelas sampai pengguna memutuskan. Berkasnya tidak dikarantina. Baris perintah hanya disimpan di komputer itu, tidak dikirim |
| Pohon proses | semua proses yang berjalan dari induk ke anak beserta CPU, memori, PID, keterangan, perusahaan, dan baris perintah. Hanya dibaca selama halamannya dibuka, tidak disimpan atau dikirim. Proses bisa diakhiri (beserta anaknya bila dipilih); proses inti Windows dan aplikasi ini dilindungi |
| Hentikan virus aktif | **Berbahaya**: semua proses dari berkas itu dan proses yang dijalankannya dibekukan bersamaan, dimatikan, lalu berkasnya dikarantina (bila terkunci: dihapus saat komputer dinyalakan ulang) dan entri startup-nya ditawarkan untuk dimatikan. **Mencurigakan**: dibekukan, pengguna memilih Matikan atau Lanjutkan. Program di folder Windows hanya dilaporkan; proses inti Windows tidak pernah dihentikan. Skrip dan kode yang menumpang di proses lain belum ditangani |
| Mode Pantau Saja | **bawaan mati**; ancaman tetap dicari dan dilaporkan, tetapi tidak dimatikan, dibekukan, atau dikarantina sampai pengguna memilih tindakannya. Lihat [Mode Pantau Saja](#mode-pantau-saja) |
| Service Windows | **pilihan**; melindungi semua akun sejak komputer menyala dan mengunci pengaturan dari akun biasa. Lihat [Service Windows](#service-windows-dan-pengaturan-terkunci) |
| Pintasan Startup | program tujuan `.lnk` di folder Startup ikut dipindai, juga saat pintasannya baru muncul |
| Menu klik kanan Explorer | **Pindai dengan HanyaJasa Antivirus** pada berkas, folder, dan drive |
| Karantina | berkas diacak (XOR) lalu dihapus dari tempat asal; bisa dipulihkan atau dihapus permanen |

Tingkat hasil: skor ≥ 100 **Berbahaya** (dikarantina otomatis), skor ≥ 60 **Mencurigakan** (dilaporkan;
bisa diatur ikut dikarantina).

### Perisai Ransomware

| Fitur | Cara kerja |
|---|---|
| Perisai Ransomware | **bawaan mati**; dua berkas umpan (satu terlihat, satu tersembunyi) di Desktop, Documents, Pictures, dan Downloads diperiksa tiap detik. Bila isinya diubah, namanya ditambahi ekstensi, atau hilang di dua folder, muncul peringatan. Umpan ini berkas buatan aplikasi, bukan dokumen Anda |
| Pelacak pelaku | selama perisai aktif, audit Windows (event 4663) mencatat program yang mengubah umpan. Program itu langsung **dibekukan** dan ditampilkan beserta lokasi, PID, baris perintah, dan induknya; pengguna memilih **Matikan & karantina** atau **Lanjutkan**. Program yang dilanjutkan tidak dibekukan lagi selama berkasnya tidak berubah; berkas program bawaan Windows tidak dikarantina, dan proses intinya tidak dibekukan. Butuh Administrator. Berkas yang terkunci sebelum umpan tersentuh tidak bisa diselamatkan |
| Laporan darurat | **otomatis hanya bila pengguna setuju**, atau lewat tombol: rincian pelaku, berkas programnya, ekstensi baru, catatan tebusan, dan kontak pengguna dikirim ke `www.hanyajasa.com/api/darurat.php`, lalu diteruskan ke tim HanyaJasa. Nama pengguna dan nama komputer disamarkan |

### Internet Security

| Fitur | Cara kerja |
|---|---|
| Perlindungan web | domain malware & phishing (±18.000) diarahkan ke `0.0.0.0` lewat berkas `hosts` — berlaku untuk semua peramban & program |
| Blokir IP berbahaya | server kendali botnet (Feodo Tracker) & jaringan jahat (Spamhaus DROP) diblokir lewat Windows Firewall (masuk & keluar) |
| Firewall per program | blokir akses internet sebuah `.exe` |
| Pemantau koneksi | daftar koneksi aktif per program; tujuan yang masuk daftar IP berbahaya ditandai merah |

### LAN Security

Menjaga komputer dari perangkat lain di Wi-Fi atau kabel yang sama. Data jaringan (`lan.json`) hanya disimpan di komputer itu.

| Fitur | Cara kerja |
|---|---|
| Penjaga LAN | **bawaan mati**; tiap 5 detik membaca tabel ARP dan TCP Windows. Memperingatkan bila alamat fisik router berubah (**ARP spoofing**), satu perangkat membuka ≥ 20 sambungan baru ke Remote Desktop/SMB/SSH/WinRM atau menyentuh ≥ 6 layanan dalam 2 menit, atau satu program menghubungi ≥ 15 perangkat lewat port itu (ciri worm). Hanya memperingatkan; pengguna memilih kunci router, blokir, izinkan, atau tutup |
| Perangkap LAN (honeypot) | **bawaan mati**; membuka port umpan (23, 111, 1433, 5900; bisa diubah) untuk perangkat di jaringan yang sama. Siapa pun yang menyentuhnya dilaporkan. Sambungannya langsung ditutup tanpa dibaca; port yang sudah dipakai program lain dilewati |
| Awasi login gagal | **bawaan mati**; menyalakan pencatatan login gagal Windows (event 4625, dikembalikan seperti semula saat dimatikan) dan memperingatkan bila satu alamat gagal 8 kali dalam 10 menit, termasuk dari internet ke Remote Desktop |
| Kunci router | memasang alamat fisik router yang asli secara tetap selama 1 jam agar balasan ARP palsu diabaikan; dilepas otomatis, lewat tombol, atau saat Windows dimulai ulang |
| Perisai LAN | **bawaan mati**; menutup berbagi berkas & printer, Remote Desktop (mengikuti port yang dipakai), dan RPC/WinRM/SSH dari semua alamat selain yang diizinkan |
| Perangkat di jaringan | daftar perangkat, nama, kapan terlihat, beri nama sendiri, blokir dari komputer ini, dan (opsional) kabari perangkat baru |
| Pemeriksaan LAN | folder berbagi yang terbuka untuk siapa saja (bisa langsung dihentikan), jenis jaringan, akun tanpa kata sandi, akses anonim, login tamu, tanda tangan SMB, LLMNR, dan program yang menunggu sambungan |

### Sistem

| Fitur | Cara kerja |
|---|---|
| Pemeriksaan Keamanan | antivirus utama, firewall, versi & pembaruan Windows, UAC, SmartScreen, Remote Desktop, SMB1, login otomatis, proxy, ekstensi berkas; hanya membaca |
| Peringatan perlindungan mati | antivirus dan firewall Windows diperiksa tiap 5 menit; bila mati, ikon di dekat jam menjadi kuning dan satu notifikasi muncul |
| Program startup | daftar program yang ikut jalan saat Windows menyala (registri Run/RunOnce + folder Startup), dipindai, bisa dimatikan |
| Pembaruan otomatis | tanda, daftar domain, dan daftar IP diunduh ulang tiap 24 jam; tanda HanyaJasa diperiksa tiap 30 menit |
| Autostart | jalan otomatis (tanpa jendela) saat login; aplikasi terpasang menyala dengan hak admin |
| Ikon di dekat jam | hijau = terlindungi, kuning = ada perlindungan mati/dijeda (termasuk antivirus atau firewall Windows), merah = ada ancaman; klik kanan untuk pindai, jeda, perbarui, **Tentang** (versi, tanda virus, nama komputer, dan situs penyedia), keluar |
| Satu proses | membuka aplikasi lagi, dari folder mana pun, hanya menampilkan dasbor yang sudah berjalan |

### Kerja sama dengan HanyaJasa (hanya dengan izin)

| Fitur | Cara kerja |
|---|---|
| Kirim sampel | atas persetujuan pengguna, berkas dikirim sebagai ZIP bersandi (`infected`) ke server HanyaJasa, diteruskan ke tim HanyaJasa untuk diperiksa dan dapat disimpan sebagai sampel; salinan di server langsung dihapus |
| Sampel buronan | daftar SHA-256 dari `www.hanyajasa.com/api/buronan.php` dicocokkan **di komputer pengguna** tiap jam dengan program yang pernah berjalan & isi karantina. Bila cocok, pengguna ditanya; pilihan lain: kirim otomatis (hanya berkas program) atau jangan pernah |
| Statistik program | **hanya bila pengguna setuju**: SHA-256, nama berkas, ukuran, hasil pindai, versi Windows, versi aplikasi, dan pengenal acak dikirim ke `www.hanyajasa.com/api/program.php`; sejak v0.6.1 server juga menyimpan alamat IP pengirim, hanya bila pengguna menyetujui teks persetujuan yang baru. Sejak v0.12.2, mematikannya langsung menghentikan pengiriman dan data di server dihapus otomatis 90 hari kemudian; pengguna juga bisa meminta penghapusan saat itu juga dengan mengetik ulang pernyataan. Saat itu data komputernya langsung dihapus, dan catatan programnya (hash, nama, ukuran, hasil) disimpan paling lama 90 hari lagi tanpa hubungan ke komputer mana pun |
| Data OS | laporan darurat dan sampel memuat versi Windows (rilis, build, x86/x64/ARM64), tagar seperti `#Windows11`, dan rekap 30 hari per versi. Server hanya menyimpan jumlahnya (`rekap-os.json`, 90 hari) |

## Data yang dikirim ke HanyaJasa

Isi berkas dan catatan program tidak pernah dikirim tanpa persetujuan. Semua pilihan ini bisa diubah lagi di dasbor.

| Kiriman | Kapan | Isinya |
|---|---|---|
| Sampel virus | tiap kali pengguna menekan kirim | isi berkas (maks. 20 MB), nama tanpa folder, hasil deteksi, catatan, versi aplikasi & Windows |
| Sampel buronan | bawaan: ditanya per berkas | sama seperti di atas; bila tidak cocok atau ditolak, server tidak diberi tahu |
| Laporan darurat | otomatis bila disetujui, atau lewat tombol | rincian pelaku & berkas programnya, daftar umpan yang kena, catatan tebusan, kontak yang diisi pengguna |
| Statistik program | tiap jam bila disetujui | SHA-256, nama berkas, ukuran, hasil pindai, versi aplikasi & Windows, pengenal acak, alamat IP (sejak v0.6.1, dihapus 90 hari setelah kiriman terakhir); tanpa isi berkas atau foldernya |

Selain itu aplikasi hanya **mengunduh**: tanda virus, daftar domain & IP, daftar buronan, dan versi baru.

## Cara memakai

1. Unduh lalu ekstrak [ZIP Windows 64-bit](https://www.hanyajasa.com/unduh/antivirus/HanyaJasaAV-windows-amd64.zip)
   ([32-bit](https://www.hanyajasa.com/unduh/antivirus/HanyaJasaAV-windows-386.zip),
   [ARM64](https://www.hanyajasa.com/unduh/antivirus/HanyaJasaAV-windows-arm64.zip),
   [SHA-256](https://www.hanyajasa.com/unduh/antivirus/SHA256SUMS)). Isinya versi rilis terakhir; hasil kompilasi
   lain ada di **Releases** dan **Actions → Artifacts** (perlu akses ke repo).
2. Klik dua kali **HanyaJasaAV.exe**, pilih **Ya** untuk memasang, lalu setujui permintaan Administrator.
   Aplikasi dipasang di `C:\Program Files\HanyaJasa Antivirus`; folder unduhan boleh dihapus.
   (Pilih **Tidak** untuk menjalankannya tanpa dipasang.)
   Bila sudah terpasang, versi baru langsung menggantikannya setelah izin Administrator disetujui; tidak perlu menyalin
   berkas ke Program Files, karena Windows mengunci program yang sedang berjalan.
3. Dasbor terbuka di peramban. Klik **Perbarui**, lalu nyalakan saklar yang diinginkan. Selanjutnya buka
   dari ikon di dekat jam atau menu Start. Windows 11 menyembunyikan ikon baru di balik tanda **^**;
   seret ke dekat jam agar selalu terlihat.
4. Uji dengan berkas EICAR (berkas uji standar, bukan virus): https://www.eicar.org/download-anti-malware-testfile/

Tersedia juga pemasang satu berkas untuk Windows 64-bit, `HanyaJasaAV-X.Y.Z-setup-x64.exe`: klik dua kali, pilih **Ya**,
tanpa perlu mengekstrak. Lihat [setup.exe](#setupexe).

Windows SmartScreen mungkin memperingatkan karena `.exe` belum bertanda tangan digital:
pilih **More info → Run anyway**.

Baris perintah (`hjav.exe`):

```
hjav.exe pindai D:\ C:\Users\Nama\Downloads   (kode keluar 1 bila ada ancaman)
hjav.exe pindai D:\ --karantina
hjav.exe perbarui
hjav.exe sumber C:\...\wpscloudsvr.exe     (apa yang membuat program ini berjalan otomatis)
hjav.exe startup                            (semua program yang berjalan otomatis)
hjav.exe karantina daftar | pulihkan <id> | hapus <id>
hjav.exe periksa                            (pengaturan keamanan Windows)
hjav.exe lan                                (perangkat di jaringan, layanan terbuka, folder berbagi)
hjav.exe autostart nyala | mati
hjav.exe versi
HanyaJasaAV.exe latar                       (jalankan perlindungan tanpa membuka dasbor)
HanyaJasaAV.exe pasang | copot
```

Mencopot: **Settings → Apps → HanyaJasa Antivirus → Uninstall**. Blokir hosts dan firewall ikut dilepas,
berkas umpan dihapus, dan kebijakan audit Windows dikembalikan; folder data (termasuk karantina) disimpan.

Data (konfigurasi, karantina, log, daftar unduhan) disimpan di `%APPDATA%\HanyaJasaAV`.
Mematikan Perlindungan Web mengembalikan berkas `hosts` seperti semula; mematikan Blokir IP
menghapus aturan firewall `HanyaJasaAV_*`.

## Mode Pantau Saja

Untuk komputer yang tidak boleh terganggu salah deteksi, misalnya komputer pelayanan rumah sakit, dan untuk masa uji
coba sebelum tindakan otomatis dinyalakan. Nyalakan di Ringkasan, atau lewat baris perintah:

```
hjav.exe pantau-saja nyala      (juga bisa sebelum aplikasi dipasang, dari akun Windows yang sama)
hjav.exe pantau-saja mati
```

- **Tidak dilakukan sendiri:** karantina, mematikan atau membekukan program (termasuk pelaku ransomware dan perilaku
  berbahaya), dan menampilkan lagi folder flashdisk yang disembunyikan virus.
- **Tetap berjalan:** pemindaian, peringatan, dan pilihan pengguna di dasbor (**Matikan & karantina** atau **Izinkan**).
  Fitur yang dinyalakan sendiri tetap berlaku: Perlindungan Web, Blokir IP, Firewall, Perisai LAN, dan pembaruan aplikasi.
- Pengaturan tindakan otomatis tidak diubah, jadi berlaku lagi setelah mode ini dimatikan. Ikon di dekat jam kuning
  selama mode ini aktif.
- **Virus dan ransomware tidak dihentikan** selama mode ini aktif. Pakai hanya bila peringatannya dipantau dan komputer
  itu juga dilindungi antivirus lain, misalnya Microsoft Defender.

## HanyaJasa Pusat

Satu dasbor untuk melihat keadaan banyak komputer di jaringan kantor sendiri. Servernya milik Anda; tidak ada data yang lewat HanyaJasa.

- **Hanya membaca.** Komputer melapor tiap menit dan Pusat mencatat. Pusat tidak bisa menyuruh komputer melakukan apa pun.
- **Yang dilaporkan:** nama komputer, alamat IP lokal, versi Windows dan aplikasi, keadaan perlindungan, umur tanda virus, serta nama, tingkat, dan tindakan atas ancaman. **Nama berkas, lokasi berkas, nama akun, dan alamat web tidak dikirim**, karena nama berkas pun bisa memuat data pelanggan.
- **Sambungan** memakai TLS 1.3. Sidik sertifikat Pusat ada di dalam kode pendaftaran, jadi komputer tidak bisa diarahkan ke Pusat palsu.
- Saat Pusat mati, komputer tetap terlindungi; ancaman dikirim setelah Pusat hidup lagi (paling banyak 100 jenis per komputer).

Memasang server, dasbor, dan kabar ke tim IT: lihat [panduan server](https://github.com/ryanbekabe/HanyaJasa_Antivirus/blob/main/pusat/README.md).

Di setiap komputer, dari Command Prompt sebagai Administrator, dengan kode dari menu **Tambah komputer**:

```
hjav.exe pusat daftar HJP1-...
hjav.exe pusat status
hjav.exe pusat lepas
```

## Service Windows dan pengaturan terkunci

Untuk komputer kantor atau rumah sakit yang dipakai bergantian. Perlindungan berjalan sebelum siapa pun masuk, melindungi
folder semua akun, dan pengaturannya hanya bisa diubah Administrator. **Pilihan**: bawaannya aplikasi tetap berjalan di akun
yang memasangnya.

```
HanyaJasaAV-X.Y.Z-setup-x64.exe /S /SERVICE                  (pasang di komputer baru)
HanyaJasaAV-X.Y.Z-setup-x64.exe /S /SERVICE /PANTAU-SAJA     (sekaligus mulai dengan Mode Pantau Saja)
hjav.exe service nyala                                       (pindahkan aplikasi yang sudah terpasang)
hjav.exe service mati                                        (kembali seperti semula, pengaturan dan karantina ikut)
hjav.exe service                                             (lihat keadaannya)
```

| | Akun biasa | Administrator |
|---|---|---|
| Melihat keadaan, pemberitahuan, dan hasil pindai | ya | ya |
| Pindai cepat, penuh, atau folder tertentu di komputer ini | ya | ya |
| Mengubah pengaturan, karantina, tanda, dan riwayat | tidak | ya |
| Menghentikan perlindungan atau mencopot aplikasi | tidak | ya |

- **Mengubah pengaturan:** klik kanan ikon di dekat jam → **Buka sebagai Administrator**, lalu isi akun admin. Dasbor terkunci
  lagi 30 menit kemudian, saat **Kunci sekarang** ditekan, atau saat service dimulai ulang.
- **Data** pindah ke `C:\ProgramData\HanyaJasaAV`, yang hanya bisa dibuka Administrator dan SYSTEM. Folder `umum` di dalamnya
  bisa dibaca semua akun dan hanya berisi alamat dasbor serta token pegawai.
- **Service** menyala lagi sendiri bila berakhir tidak wajar. Pembaruan yang gagal menyala dikembalikan ke versi sebelumnya.
- Kunci ini **tidak berlaku bagi pemakai yang akunnya Administrator**. Agar berguna, beri pegawai akun Windows biasa.
- Program startup milik akun yang sedang tidak masuk tidak terlihat, dan drive jaringan (mis. `Z:`) tidak bisa dipindai service.

## Kenapa program ini hidup?

Tombol **Pemicu** (Sedang berjalan), **Kenapa hidup?** (Pernah berjalan), dan **Kenapa program ini hidup?** (kartu virus
yang dihentikan) membuka menu **Program Startup** dan menelusuri apa yang membuat program itu berjalan: Registry (Run,
RunOnce, Policies, Winlogon, Active Setup, IFEO), Service, Task Scheduler, folder Startup, ekstensi/COM, dan WMI.
Nama program juga bisa diketik langsung, atau lewat `hjav.exe sumber`.

- **Penyala yang sebenarnya** dikenali bila baris perintah prosesnya sama dengan milik pemicu itu dan induknya memang
  pelaksananya (misalnya Task Scheduler). Bila tidak pasti, tertulis "Kemungkinan": program yang diklik di Explorer
  tampak sama dengan yang dinyalakan Registry Run.
- Lima penyalaan terakhir tiap program diingat di memori selama aplikasi berjalan (butuh Administrator), jadi pemicunya
  tetap diketahui walau prosesnya sudah dimatikan. Catatan ini tidak disimpan ke berkas atau dikirim.
- Setiap pemicu disertai cara mengatasinya. Service & tugas hanya dinonaktifkan (bisa dinyalakan lagi); entri Run &
  folder Startup dihapus. Milik Windows tidak bisa dimatikan dari sini.

Daftar di bawahnya menampilkan semua program otomatis, termasuk tugas terjadwal & service yang bukan bawaan Windows,
beserta hasil pindainya (`hjav.exe startup`).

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

**Hash** paling cepat lewat https://www.hanyajasa.com/admin/tanda.php (menu **Database Virus**, perlu login admin).
Hash diperiksa dulu di MalwareBazaar dan CIRCL; berkas yang dikenal sah ditolak. Bila berkasnya terlihat di 3 komputer
atau lebih, bernama sama dengan program Windows, dinilai sah oleh pencocokan harian, atau dideteksi kurang dari 5 mesin VirusTotal, admin harus mengetik
`TETAP MASUKKAN`. Tambahannya disimpan di basis data
server, jadi tidak hilang ketika versi baru diterbitkan.

**Pola** ditambahkan lewat `tanda/tanda.txt` (format dijelaskan di kepala berkas): jalankan `go generate ./tanda`,
push ke `main`, lalu salin ke server:
`cp tanda/tanda.txt /var/www/html/web/www.hanyajasa.com/unduh/antivirus/tanda.txt`.

Keduanya digabungkan server di `https://www.hanyajasa.com/unduh/antivirus/tanda.txt`. Komputer pengguna memeriksanya
tiap 30 menit (sejak v0.6.0; versi sebelumnya tiap 24 jam) atau lewat tombol **Perbarui**.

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
Kiriman tidak diverifikasi dan bisa dipalsukan, jadi periksa dulu sebelum menambahkan tanda untuk semua pengguna.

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

## Kompilasi

GitHub Actions (`.github/workflows/build.yml`) otomatis menguji di Windows & Linux dan mengompilasi
`.exe` untuk amd64, 386, dan arm64 pada push ke `main`, pull request, dan tag. Untuk rilis:

```
# naikkan var Versi di main.go (harus sama dengan tag) dan versi di promosi/layanan-hanyajasa-com.json, lalu
git tag vX.Y.Z && git push origin vX.Y.Z
# setelah Actions selesai, di VPS: salin unduhannya dan perbarui halaman layanan www.hanyajasa.com
bash terbitkan_hanyajasa_com.sh vX.Y.Z
```

Skrip itu mengambil teks halaman dari tag, dan berhenti sebelum menerbitkan apa pun bila teksnya belum menyebut versi tersebut.

### setup.exe

`setup/buat.sh` (dipanggil `buat_rilis.sh`) membungkus kedua `.exe` 64-bit menjadi satu pemasang yang tidak mengunduh apa pun.
Alamatnya selalu memuat versi dan isinya tidak boleh berubah setelah terbit, karena Microsoft Store memeriksanya.

```
HanyaJasaAV-X.Y.Z-setup-x64.exe /S     (tanpa tampilan; izin Administrator Windows tetap bisa muncul)
                                /S /SERVICE /PANTAU-SAJA     (lihat Service Windows)
                                /S /LENGKAP     (nyalakan juga Perisai Ransomware, Perlindungan Web, dan Blokir IP)
"C:\Program Files\HanyaJasa Antivirus\HanyaJasaAV.exe" copot --yakin     (copot tanpa tampilan)
```

| Kode keluar | Arti |
|---|---|
| 0 | terpasang dan menyala |
| 112 | ruang disk tidak cukup |
| 1602 | dibatalkan pengguna, atau izin Administrator ditolak |
| 1603 | gagal |
| 1618 | pemasangan lain masih berjalan |
| 1638 | versi yang lebih baru sudah terpasang |
| 1639 | parameter tidak dikenal |
| 3010 | terpasang, perlu mulai ulang komputer |

Microsoft Store mewajibkan setup.exe **dan** kedua `.exe` di dalamnya bertanda tangan dari penerbit sertifikat tepercaya.

### Tanda tangan aplikasi (code signing)

`buat_rilis.sh` menandatangani kedua `.exe` lewat `tandatangani.sh` sebelum di-ZIP, lalu setup.exe, **bila sertifikatnya sudah ada**; tanpa itu
rilis tetap dibuat tanpa tanda tangan. Setelah membeli sertifikat dengan kunci di awan, isi `TTD_PERINTAH` dengan perintah
dari penerbitnya di langkah Kompilasi `build.yml` (rahasianya di GitHub Actions Secrets, jangan di repo). Hasil tanpa tanda
tangan sah atau tanpa cap waktu menggagalkan rilis. Jangan memakai sertifikat buatan sendiri untuk rilis: Windows tetap
menganggapnya tidak dikenal, dan meminta pengguna memasang sertifikat akar kita membahayakan mereka.

Manual (Linux/macOS/Windows dengan Go 1.22+): `go test ./... && bash buat_rilis.sh`.

## Bekerja di Windows dan Linux

GitHub menjadi penghubung kedua komputer. `main` hanya diubah lewat pull request. Semua perintah di bawah sama di
Linux (terminal) dan Windows (PowerShell atau Git Bash); jalankan dari folder repo di komputer itu.

### Memperbarui secara manual

```
git status                              # pastikan "working tree clean"
git switch main
git pull --ff-only
```

Hasilnya `Already up to date.` atau daftar berkas yang berubah. Untuk melihat yang baru tanpa mengubah berkas:

```
git fetch
git log --oneline main..origin/main     # kosong = sudah terbaru
```

### Mengerjakan dan berpindah komputer

```
git switch -c nama-fitur                # dari main terbaru, satu cabang per pekerjaan
git add nama-berkas
git commit -m "keterangan"
git push -u origin nama-fitur           # sebelum pindah komputer
```

Di komputer lain:

```
git fetch
git switch nama-fitur
git pull --ff-only
```

Pekerjaan yang belum di-push tidak terlihat di komputer lain. Untuk membawa `main` terbaru ke cabang yang sedang
dikerjakan, commit dulu, lalu `git fetch` dan `git merge origin/main`.

### Bila pembaruan gagal

- **Ada perubahan yang belum di-commit:** `git stash -u`, `git pull --ff-only`, lalu `git stash pop`. Bila muncul
  `CONFLICT`, rapikan berkas yang disebut; simpanannya tidak hilang.
- **`Not possible to fast-forward`:** ada commit lokal yang belum ada di GitHub. Lihat dengan
  `git log --oneline '@{u}..'`. Jangan memakai `git reset --hard`, karena pekerjaan lokal bisa hilang.

`.gitattributes` menjaga akhir baris tetap LF di Windows. VS Code mengambil kabar terbaru dari GitHub secara berkala,
tetapi `git pull` tetap dijalankan sendiri.

## Struktur

```
main.go          perintah CLI & server dasbor
konfigurasi.go   pengaturan yang disimpan & nilai bawaannya
layanan.go       penghubung semua fitur, pembaruan, Internet Security
api.go           API JSON dasbor (token + cek Host, hanya 127.0.0.1)
pasang.go        pasang/copot, menu Explorer, menghentikan versi yang berjalan
service.go       Service Windows: nyala, mati, pergantian versi (Windows: sistem/service*.go)
akses.go         hak akun biasa & sesi administrator saat memakai service
baki.go          ikon di dekat jam untuk setiap akun saat memakai service
tray.go          warna & menu ikon tray, jeda, flashdisk
tandasaya.go     tanda buatan pengguna
program.go       catatan program berjalan & statistik dengan persetujuan
ransomware.go    perisai ransomware (berkas umpan: mesin/umpan.go)
pelaku.go        melacak, membekukan, dan menindak program yang mengubah umpan (sistem/pelacak*.go)
darurat.go       laporan darurat ke HanyaJasa
lan.go           LAN Security: peringatan, perisai, daftar perangkat
perangkap.go     port umpan & pengawas login gagal
jadwal.go        pindai cepat terjadwal
sampel.go        kirim sampel virus atas permintaan pengguna
buronan.go       sampel yang diminta HanyaJasa: cocokkan lokal, tanya, kirim
server/          penerima sampel, statistik & laporan darurat, daftar buronan, database virus (PHP), pasang: sudo bash server/pasang.sh
lengkap.go       pilihan pemasangan /LENGKAP
pusat.go         pelapor ke HanyaJasa Pusat dan perintah pendaftarannya
pusat/           server HanyaJasa Pusat dan dasbornya (protokol bersama: pusat/protokol)
klien.go         bicara dengan proses yang sedang berjalan
awasi.go         program baru seketika & penindakan perilaku (aturan: mesin/perilaku.go, ETW: sistem/kejadian*.go)
aplikasi.go      pembaruan aplikasi: pasang, mulai ulang, kembali bila gagal
pembaruan/       manifes bertanda tangan, unduh, tukar .exe
setup/           pemasang satu berkas 64-bit (setup.exe) dan ujinya di Windows
alat/manifes/    alat penerbit: kunci & versi.json
mesin/           pemindai, heuristik, ZIP, karantina, pemantau waktu-nyata
internet/        hosts, firewall (netsh), koneksi (netstat/tasklist), daftar domain & IP
lan/             tabel ARP/TCP Windows, pengenal serangan LAN, kunci router
sistem/          proses tanpa jendela, admin, startup, autostart, ikon tray, satu proses, pemasangan, flashdisk
dasbor/          antarmuka HTML
tanda/tanda.txt  basis tanda bawaan (tertanam di .exe sebagai tanda.gz)
tanda/aman.txt   SHA-256 rilis resmi lama yang tidak dianggap ancaman
promosi/         gambar promosi & entri layanan di www.hanyajasa.com
docs/            arsip percakapan pengembangan
```

## Riwayat versi

| Versi | Yang baru |
|---|---|
| 0.14.0 | **HanyaJasa Pusat**: satu dasbor di jaringan kantor sendiri untuk melihat keadaan banyak komputer, dengan kabar ke tim IT (pilihan). Hanya membaca: Pusat tidak bisa memerintah komputer, dan nama berkas tidak dikirim. Servernya berjalan di Windows atau Linux. **Pilihan pemasangan `/LENGKAP`**: menyalakan juga Perisai Ransomware, Perlindungan Web, dan Blokir IP. **Copot senyap** tidak lagi berhenti menunggu klik bila ada galat, dan menunggu sebentar bila berkas `hosts` sedang dibuka program lain. **Menu Tentang** di ikon dekat jam |
| 0.13.1 | Berkas bernama menyamar seperti `Faktur.pdf.exe` diperingatkan walau tidak ada tanda bahaya lain. Pintasan dokumen (`.lnk`) dan pustaka di `node_modules` tidak ikut terkena |
| 0.13.0 | **Mode Pantau Saja**: ancaman hanya dilaporkan, tidak ditindak sendiri. **Service Windows dan pengaturan terkunci** (pilihan, `setup.exe /SERVICE`): melindungi semua akun di komputer yang dipakai bergantian, dan pengaturannya hanya bisa diubah Administrator. Desktop, Dokumen, dan Unduhan yang dipindahkan ke OneDrive ikut dipantau tanpa mengunduh berkas yang hanya ada di awan. Perbaikan: pesan "GAGAL dikarantina" yang keliru untuk berkas yang sudah dikarantina |
| 0.12.2 | **Kenapa program ini hidup?** Tombol di Program Berjalan dan kartu virus menunjukkan apa yang menyalakan program (Task Scheduler, Registry, Service, dan lainnya) beserta cara mengatasinya, juga setelah prosesnya dimatikan. Mematikan statistik tidak lagi langsung menghapus data di server: dihapus otomatis 90 hari kemudian, atau segera bila diminta |
| 0.12.1 | Ringkasan di dasbor ikut memperingatkan bila antivirus atau firewall Windows mati, dan Blokir IP ditandai tidak efektif selama Windows Firewall mati. Membuka Pemeriksaan Keamanan langsung memperbarui ikon dan Ringkasan |
| 0.12.0 | **Peringatan perlindungan mati**: ikon di dekat jam menjadi kuning dan notifikasi muncul bila antivirus atau firewall Windows mati. Ancaman di dalam ZIP selalu menyebut nama berkasnya, juga pada ZIP tanpa kompresi. Perbaikan: teks panjang di Ringkasan tidak lagi menimpa kartu sebelahnya |
| 0.11.1 | Pemasang satu berkas `setup.exe` untuk Windows 64-bit, dengan mode senyap `/S` dan copot senyap |
| 0.11.0 | **Deteksi perilaku** (peringatan; membekukan bawaan mati), program baru diperiksa seketika saat mulai berjalan, folder dipantau seketika, cek tanda tangan digital program untuk mengurangi salah deteksi, dan asal unduhan ancaman |
| 0.10.0 | Tombol **Akhiri** di pohon proses, bisa beserta program anaknya. Perbaikan: klik berulang pada tombol Nyalakan mematikan lagi pencatatan program |
| 0.9.0 | Pohon proses di Program Berjalan: induk ke anak, CPU, memori, PID, keterangan, perusahaan, dan baris perintah. Daftar panjang (Pernah berjalan, Karantina, Tanda Saya, Riwayat) memakai halaman |
| 0.8.1 | Tombol **Batalkan tanda** di Program Berjalan: tanda dicabut, berkas yang dikarantina karenanya dipulihkan |
| 0.8.0 | LAN Security: Penjaga LAN, Perangkap LAN, pengawas login gagal, Perisai LAN, daftar & blokir perangkat, Pemeriksaan LAN |
| 0.7.1 | Berkas di folder Windows (kecuali `Windows\Temp`) tidak pernah dikarantina otomatis, hanya dilaporkan |
| 0.7.0 | Virus yang sedang berjalan dihentikan beserta proses anaknya; yang mencurigakan dibekukan lalu ditanyakan |
| 0.6.1 | Statistik: alamat IP pengirim disimpan dengan persetujuan baru; halaman admin Komputer Pengirim dengan asal IP (negara & provider dari basis data offline [DB-IP Lite](https://db-ip.com), CC BY 4.0) |
| 0.6.0 | Pelacak pelaku ransomware (bekukan, matikan & karantina), laporan darurat, sampel buronan, database virus lewat halaman admin, versi Windows pada sampel & statistik |
| 0.5.0 | Perisai Ransomware, Pemeriksaan Keamanan, pindai terjadwal |
| 0.4.0 | Tanda Saya, catatan program berjalan, statistik dengan persetujuan |
| 0.3.0 | Kirim sampel virus |
| 0.2.0 | Ikon di dekat jam, satu proses, pemasangan ke Program Files, pindai flashdisk, menu klik kanan Explorer |
| 0.1.3 | Pembaruan aplikasi otomatis, cari sumber startup |
| 0.1.0 | Versi pertama |

Perubahan yang disiapkan sebagai v0.5.1 dirilis bersama v0.6.0.

## Batasan versi sederhana (rencana berikutnya)

- Perisai Ransomware baru bereaksi setelah berkas umpan tersentuh, jadi tetap simpan cadangan di luar komputer.
- Waktu-nyata bereaksi setelah berkas selesai ditulis, belum mencegat berkas **sebelum** dijalankan (antivirus komersial memakai
  driver kernel minifilter yang wajib bertanda tangan Microsoft).
- Deteksi perilaku bereaksi sesaat **setelah** proses mulai (kabar ETW ±0,1 detik), jadi perintah yang sangat singkat bisa sudah
  selesai. Yang dinilai hanya baris perintah dan rantai prosesnya, dan aturannya bisa dihindari dengan penyamaran yang tidak dikenali.
- Berkas program yang berjalan sudah dipindai, tetapi isi memorinya belum; belum ada emulasi atau
  kecerdasan mesin; deteksi bergantung pada tanda & pola.
- Penjaga LAN memotret jaringan tiap 5 detik: sambungan yang lebih singkat, dan port tertutup yang dipindai
  tidak terlihat; tebakan sandi di dalam satu sambungan SMB hanya terlihat bila Awasi login gagal dinyalakan. Port umpan tidak melihat
  pemindaian setengah terbuka (SYN scan). Router yang sudah dipalsukan sebelum penjaga menyala dianggap asli, dan bila tidak
  ada perangkat lain yang dikenali di jaringan itu, perubahan router dianggap pindah jaringan. Penyamaran lewat IPv6 atau DHCP belum dikenali.
- Isi paket jaringan tidak direkam atau dicocokkan (sniffing, Suricata/Snort): itu perlu driver, dan untuk melihat lalu lintas
  perangkat lain perlu port mirroring di switch atau router.
- Blokir perangkat berlaku per alamat IP; perangkat yang mendapat alamat baru perlu diblokir lagi.
- Pemeriksaan tanda tangan tidak memakai jaringan: sertifikat yang baru dicabut masih tampak sah, dan penerbit yang sertifikat
  akarnya belum ada di komputer itu tampak tidak tepercaya. Hanya program Windows (`.exe`, `.dll`, `.scr`, …) yang dinilai, bukan skrip atau MSI.
- Aplikasi ini sendiri belum bertanda tangan (code signing): alurnya siap, sertifikatnya belum ada.
- Tanpa [Service Windows](#service-windows-dan-pengaturan-terkunci), aplikasi hanya terpasang untuk satu akun Windows (yang memasang); akun lain tidak punya ikon dan autostart sendiri.
- Tanpa Service Windows, folder data tetap di `%APPDATA%` milik pengguna walau aplikasi berhak admin, jadi program jahat yang sudah
  berjalan di akun yang sama masih bisa mengubah pengaturannya.
- Pemantau koneksi belum bisa memutus koneksi secara langsung (gunakan Firewall per program).
