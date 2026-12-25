#!/usr/bin/env bash
# Memasang penerima sampel dan statistik program di www.hanyajasa.com (dijalankan di VPS: sudo bash server/pasang.sh).
set -euo pipefail
cd "$(dirname "$0")"
SITUS=/var/www/html/web/www.hanyajasa.com
php7.4 -l www.hanyajasa.com/api/sampel.php
[ -r /etc/hanyajasa-notif/telegram.conf ] || { echo "Konfigurasi Telegram belum ada"; exit 1; }
# Dibaca dengan cara yang sama seperti sampel.php (komentar INI memakai ";", bukan "#")
php7.4 -r '$g = @parse_ini_file("/etc/hanyajasa-notif/sampel.conf", false, INI_SCANNER_RAW); exit(preg_match("/^-?[0-9]+$/", $g["SAMPEL_CHAT_ID"] ?? "") ? 0 : 1);' \
  || { echo "Isi SAMPEL_CHAT_ID=<id grup khusus sampel> di /etc/hanyajasa-notif/sampel.conf"; exit 1; }
install -d -o www-data -g www-data -m 700 /var/lib/hanyajasa-sampel

# Statistik hash program (SQLite, hanya bisa dibaca www-data)
php7.4 -l www.hanyajasa.com/api/program.php
D=/var/lib/hanyajasa-program
install -d -o www-data -g www-data -m 700 "$D"
sudo -u www-data php7.4 -r 'umask(0077); $d = new PDO("sqlite:" . $argv[1]); $d->setAttribute(PDO::ATTR_ERRMODE, PDO::ERRMODE_EXCEPTION); $d->exec(stream_get_contents(STDIN));' "$D/program.db" < program.sql
# Dipakai sampel.php dan darurat.php, jadi dipasang lebih dulu
php7.4 -l www.hanyajasa.com/api/os_inti.php
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/os_inti.php "$SITUS/api/os_inti.php"
# Basis data lama belum punya kolom versi Windows (sebelum v0.5.1) serta tanpa_pc dan berhenti (sebelum v0.12.2)
sudo -u www-data php7.4 -r '$d = new PDO("sqlite:" . $argv[1]); $d->setAttribute(PDO::ATTR_ERRMODE, PDO::ERRMODE_EXCEPTION);
  $k = array_column($d->query("PRAGMA table_info(terlihat)")->fetchAll(PDO::FETCH_ASSOC), "name");
  if (!in_array("os", $k, true)) $d->exec("ALTER TABLE terlihat ADD COLUMN os TEXT NOT NULL DEFAULT " . $d->quote(""));
  $k = array_column($d->query("PRAGMA table_info(program)")->fetchAll(PDO::FETCH_ASSOC), "name");
  if (!in_array("tanpa_pc", $k, true)) $d->exec("ALTER TABLE program ADD COLUMN tanpa_pc INTEGER NOT NULL DEFAULT 0");
  $k = array_column($d->query("PRAGMA table_info(komputer)")->fetchAll(PDO::FETCH_ASSOC), "name");
  if (!in_array("berhenti", $k, true)) $d->exec("ALTER TABLE komputer ADD COLUMN berhenti INTEGER NOT NULL DEFAULT 0");' "$D/program.db"
# sampel.php memakai tabel buronan, jadi dipasang setelah basis datanya siap
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/sampel.php "$SITUS/api/sampel.php"
echo "Terpasang: https://www.hanyajasa.com/api/sampel.php"
php7.4 -l www.hanyajasa.com/api/darurat.php
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/darurat.php "$SITUS/api/darurat.php"
echo "Terpasang: https://www.hanyajasa.com/api/darurat.php"
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/program.php "$SITUS/api/program.php"
echo "Terpasang: https://www.hanyajasa.com/api/program.php"

# Daftar buronan sampel: dibaca aplikasi lewat api/buronan.php, diatur lewat perintah hanyajasa-antivirus-buronan
php7.4 -l www.hanyajasa.com/api/buronan.php
php7.4 -l buronan.php
php7.4 -l buronan_inti.php
php7.4 -l www.hanyajasa.com/admin/buronan.php
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/buronan.php "$SITUS/api/buronan.php"
install -D -o root -g root -m 644 buronan_inti.php /usr/local/lib/hanyajasa-antivirus/buronan_inti.php
install -o root -g root -m 644 buronan.php /usr/local/lib/hanyajasa-antivirus/buronan.php
# Menunya ada di admin/partials/layout.php (repo situs)
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/admin/buronan.php "$SITUS/admin/buronan.php"
printf '#!/bin/sh\nexec sudo -u www-data php7.4 /usr/local/lib/hanyajasa-antivirus/buronan.php "$@"\n' > /usr/local/sbin/hanyajasa-antivirus-buronan
chmod 755 /usr/local/sbin/hanyajasa-antivirus-buronan
echo "Terpasang: https://www.hanyajasa.com/api/buronan.php dan perintah hanyajasa-antivirus-buronan"

# Database virus: tanda.txt rilis + tambahan dari admin/tanda.php. Menunya ada di admin/partials/layout.php (repo situs)
for f in tanda_inti.php www.hanyajasa.com/api/tanda.php www.hanyajasa.com/admin/tanda.php; do php7.4 -l "$f"; done
install -o root -g root -m 644 tanda_inti.php /usr/local/lib/hanyajasa-antivirus/tanda_inti.php
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/admin/tanda.php "$SITUS/admin/tanda.php"
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/tanda.php "$SITUS/api/tanda.php"
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/unduh/antivirus/.htaccess "$SITUS/unduh/antivirus/.htaccess"
echo "Terpasang: https://www.hanyajasa.com/admin/tanda.php"

# Asal IP (negara & provider) dari basis data offline, dipakai kedua halaman statistik di bawah
for f in asal_inti.php asal_perbarui.php; do php7.4 -l "$f"; install -o root -g root -m 644 "$f" "/usr/local/lib/hanyajasa-antivirus/$f"; done
install -o root -g root -m 644 hanyajasa-antivirus-asal.service hanyajasa-antivirus-asal.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now hanyajasa-antivirus-asal.timer
[ -f "$D/asal-ip.db" ] || systemctl start hanyajasa-antivirus-asal.service || echo "Basis asal IP belum terunduh; kolom Asal kosong sampai jadwal berikutnya"

# Statistik program (isi api/program.php) dengan saringan & halaman. Menunya ada di admin/partials/layout.php (repo situs)
php7.4 -l www.hanyajasa.com/admin/program.php
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/admin/program.php "$SITUS/admin/program.php"
php7.4 -l www.hanyajasa.com/admin/program-komputer.php
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/admin/program-komputer.php "$SITUS/admin/program-komputer.php"
echo "Terpasang: https://www.hanyajasa.com/admin/program.php dan program-komputer.php"

# Pencocokan hash harian. Salinan di /usr/local/lib agar tidak ikut berubah saat repo berpindah cabang.
php7.4 -l cocokkan.php
install -D -o root -g root -m 644 cocokkan.php /usr/local/lib/hanyajasa-antivirus/cocokkan.php
install -o root -g root -m 644 hanyajasa-antivirus-cocokkan.service hanyajasa-antivirus-cocokkan.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now hanyajasa-antivirus-cocokkan.timer
echo "Jadwal aktif: hanyajasa-antivirus-cocokkan.timer"
