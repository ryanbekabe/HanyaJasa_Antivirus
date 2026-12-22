#!/usr/bin/env bash
# Memasang penerima sampel di www.hanyajasa.com (dijalankan di VPS: sudo bash server/pasang.sh).
set -euo pipefail
cd "$(dirname "$0")"
SITUS=/var/www/html/web/www.hanyajasa.com
php7.4 -l www.hanyajasa.com/api/sampel.php
[ -r /etc/hanyajasa-notif/telegram.conf ] || { echo "Konfigurasi Telegram belum ada"; exit 1; }
install -d -o www-data -g www-data -m 700 /var/lib/hanyajasa-sampel
install -o ubuntu -g www-data -m 644 www.hanyajasa.com/api/sampel.php "$SITUS/api/sampel.php"
echo "Terpasang: https://www.hanyajasa.com/api/sampel.php"
