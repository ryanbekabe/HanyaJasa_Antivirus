#!/usr/bin/env bash
# Menyalin rilis GitHub ke halaman unduhan www.hanyajasa.com/unduh/antivirus/ (dijalankan di VPS),
# lalu memperbarui halaman layanannya (teks halaman itu ada di database situs, bukan di berkas unduhan).
# Pemakaian: bash terbitkan_hanyajasa_com.sh v0.1.1
set -euo pipefail
TAG=${1:?pakai: $0 vX.Y.Z}
V=${TAG#v}
D=/var/www/html/web/www.hanyajasa.com/unduh/antivirus
HALAMAN='https://www.hanyajasa.com/layanan.php?s=hanyajasa-antivirus'
TAMBAH=${TAMBAH_LAYANAN:-$HOME/git/HanyaJasa_Skill/scripts/hanyajasa-com/tambah_layanan.php}
cd "$(dirname "$0")"
SEM=$(mktemp -d); trap 'rm -rf "$SEM"' EXIT
# Teks halaman diambil dari tag, bukan dari main: main bisa sudah menjelaskan fitur yang belum dirilis.
# Diperiksa sebelum ada yang terbit, supaya unduhan dan halaman tidak berbeda versi.
[ -f "$TAMBAH" ] || { echo "GAGAL: $TAMBAH tidak ada (repo HanyaJasa_Skill), belum ada yang diterbitkan"; exit 1; }
git fetch -q origin "refs/tags/$TAG:refs/tags/$TAG"
git show "$TAG:promosi/layanan-hanyajasa-com.json" > "$SEM/layanan.json"
grep -qF "Unduhan versi $V:" "$SEM/layanan.json" && grep -qF "/HanyaJasaAV-$V-setup-x64.exe" "$SEM/layanan.json" ||
  { echo "GAGAL: promosi/layanan-hanyajasa-com.json di $TAG belum menyebut versi $V, belum ada yang diterbitkan"; exit 1; }
gh release download "$TAG" -R ryanbekabe/HanyaJasa_Antivirus -D "$SEM"
(cd "$SEM" && sha256sum -c SHA256SUMS)
for A in amd64 386 arm64; do
  install -m 644 "$SEM/HanyaJasaAV-$V-windows-$A.zip" "$D/HanyaJasaAV-$V-windows-$A.zip"
  install -m 644 "$SEM/HanyaJasaAV-$V-windows-$A.zip" "$D/HanyaJasaAV-windows-$A.zip.baru"
  mv -f "$D/HanyaJasaAV-windows-$A.zip.baru" "$D/HanyaJasaAV-windows-$A.zip"   # ganti sekaligus, unduhan berjalan aman
done
# setup.exe hanya bernama versi. Isinya tidak boleh berubah setelah alamatnya didaftarkan di Microsoft Store.
S="HanyaJasaAV-$V-setup-x64.exe"
if [ -f "$SEM/$S" ]; then
  if [ -f "$D/$S" ]; then
    cmp "$SEM/$S" "$D/$S" || { echo "GAGAL: $S sudah terbit dengan isi berbeda; naikkan versinya"; exit 1; }
  else
    install -m 644 "$SEM/$S" "$D/$S"
  fi
fi
install -m 644 tanda/tanda.txt "$D/tanda.txt"
(cd "$D" && sha256sum HanyaJasaAV-*.zip $(ls HanyaJasaAV-*-setup-x64.exe 2>/dev/null) > SHA256SUMS && chmod 644 SHA256SUMS)
# Manifes pembaruan otomatis, terakhir agar ZIP-nya pasti sudah tersedia. Ditandatangani kunci penerbit.
go run ./alat/manifes buat "${KUNCI_AV:-$HOME/.config/hanyajasa/antivirus-pembaruan-privat.key}" "$V" "$SEM" https://www.hanyajasa.com/unduh/antivirus > "$SEM/versi.json"
install -m 644 "$SEM/versi.json" "$D/versi.json.baru"
mv -f "$D/versi.json.baru" "$D/versi.json"
# Halaman layanan, setelah semua unduhannya tersedia. Suntingan langsung di panel admin akan tertimpa.
sudo php8.3 "$TAMBAH" "$SEM/layanan.json" --perbarui --sorot=tidak
curl -fsS "$HALAMAN" -o "$SEM/halaman.html" && grep -qF "Unduhan versi $V:" "$SEM/halaman.html" ||
  { echo "GAGAL: unduhan $TAG sudah terbit, tetapi $HALAMAN belum menampilkan versi $V"; exit 1; }
echo "Terbit: $TAG → https://www.hanyajasa.com/unduh/antivirus/"
ls -l "$D"
