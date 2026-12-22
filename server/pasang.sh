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
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/sampel.php "$SITUS/api/sampel.php"
echo "Terpasang: https://www.hanyajasa.com/api/sampel.php"

# Statistik hash program (SQLite, hanya bisa dibaca www-data)
php7.4 -l www.hanyajasa.com/api/program.php
D=/var/lib/hanyajasa-program
install -d -o www-data -g www-data -m 700 "$D"
sudo -u www-data php7.4 -r 'umask(0077); $d = new PDO("sqlite:" . $argv[1]); $d->setAttribute(PDO::ATTR_ERRMODE, PDO::ERRMODE_EXCEPTION); $d->exec(stream_get_contents(STDIN));' "$D/program.db" < program.sql
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/program.php "$SITUS/api/program.php"
echo "Terpasang: https://www.hanyajasa.com/api/program.php"

# Pencocokan hash harian. Salinan di /usr/local/lib agar tidak ikut berubah saat repo berpindah cabang.
php7.4 -l cocokkan.php
install -D -o root -g root -m 644 cocokkan.php /usr/local/lib/hanyajasa-antivirus/cocokkan.php
install -o root -g root -m 644 hanyajasa-antivirus-cocokkan.service hanyajasa-antivirus-cocokkan.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now hanyajasa-antivirus-cocokkan.timer
echo "Jadwal aktif: hanyajasa-antivirus-cocokkan.timer"
