#!/usr/bin/env bash
# Uji pemasangan HanyaJasa Pusat sungguhan lewat systemd. Hanya untuk GitHub Actions: membuat akun dan layanan.
# Pemakaian: bash pusat/uji_linux.sh <hanyajasa-pusat> <hjav>
set -euo pipefail
[ "${GITHUB_ACTIONS:-}" = true ] || { echo "hanya untuk GitHub Actions"; exit 1; }
P=$(realpath "$1"); export HJAV=$(realpath "$2")
T=$(mktemp -d); export HJAV_DATA=$T/hj; mkdir -p "$HJAV_DATA"
D=/var/lib/hanyajasa-pusat; U=https://127.0.0.1:47120
trap 'k=$?; [ $k = 0 ] || sudo journalctl -u hanyajasa-pusat -n 40 --no-pager; exit $k' EXIT
ok() { echo "OK: $1"; }
gagal() { echo "GAGAL: $1"; exit 1; }
harus() { local n=$1; shift; "$@" > "$T/keluaran" 2>&1 || { cat "$T/keluaran"; gagal "$n"; }; ok "$n"; }
tolak() { local n=$1; shift; ! "$@" > "$T/keluaran" 2>&1 || gagal "$n"; ok "$n"; }
masuk() { rm -f "$T/kuki"; curl -sk --fail -c "$T/kuki" -H 'Content-Type: application/json' -d "{\"sandi\":\"$1\"}" $U/api/masuk > /dev/null; }
sandi() { grep -E '^  [a-z0-9-]{23}$' "$T/keluaran" | tr -d ' '; }

tolak "tanpa root ditolak" "$P" pasang --alamat 127.0.0.1
tolak "tanpa alamat ditolak" sudo "$P" pasang
harus "pasang" sudo "$P" pasang --alamat 127.0.0.1
S=$(sandi)
[ "$(ps -o user:32= -p "$(systemctl show -P MainPID hanyajasa-pusat)")" = hanyajasa-pusat ] || gagal "tidak berjalan sebagai akun khusus"
ok "berjalan sebagai akun khusus"
harus "menyala saat komputer dinyalakan" systemctl is-enabled hanyajasa-pusat
[ "$(sudo find $D ! -user hanyajasa-pusat -o -type f ! -perm 600 | wc -l)" = 0 ] || { sudo ls -la $D; gagal "hak berkas data"; }
ok "hak berkas data"
tolak "akun lain tidak bisa membaca data" ls $D
sudo journalctl -u hanyajasa-pusat --no-pager | grep -q -- "$S" && gagal "sandi tertulis di log"
harus "masuk dasbor" masuk "$S"

K=$(curl -sk --fail -b "$T/kuki" -H 'Content-Type: application/json' -d '{"jumlah":1,"jam":1}' $U/api/kode | sed 's/.*"kode":"\([^"]*\)".*/\1/')
harus "komputer mendaftar" "$HJAV" pusat daftar "$K"
sudo kill -9 "$(systemctl show -P MainPID hanyajasa-pusat)"; sleep 8
harus "dimatikan paksa: menyala lagi" sudo "$P" status
harus "sandi baru" sudo hanyajasa-pusat sandi
S2=$(sandi)
tolak "sandi lama tidak berlaku" masuk "$S"
harus "sandi baru berlaku tanpa menyalakan ulang" masuk "$S2"
harus "pasang ulang" sudo "$P" pasang
grep -q 'Sandi dasbor' "$T/keluaran" && gagal "sandi berganti saat pasang ulang"
masuk "$S2"
curl -sk --fail -b "$T/kuki" $U/api/data | grep -q '"komputer":\[{' || gagal "komputer terdaftar hilang setelah pasang ulang"
ok "data bertahan setelah pasang ulang"
harus "komputer masih dikenal" "$HJAV" pusat lepas
grep -q 'tidak bisa dihubungi' "$T/keluaran" && gagal "Pusat tidak dikenali lagi"
harus "copot" sudo hanyajasa-pusat copot
tolak "layanan hilang" systemctl cat hanyajasa-pusat
sudo test -f $D/data.json || gagal "data ikut terhapus"
ok "data disimpan setelah dicopot"
