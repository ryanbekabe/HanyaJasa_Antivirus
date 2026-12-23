#!/usr/bin/env bash
# Menandatangani .exe rilis (Authenticode). Dipanggil buat_rilis.sh untuk setiap .exe sebelum di-ZIP.
# Tanpa pengaturan di bawah ini, berkas dibiarkan apa adanya.
#
#   TTD_PERINTAH    perintah dari penerbit sertifikat (mis. alat tanda tangan awan); jalur .exe ditambahkan di akhir
#   atau
#   TTD_PFX         berkas sertifikat PKCS#12, TTD_SANDI_FILE berisi sandinya (hanya untuk uji: sejak Juni 2023
#                   penerbit tepercaya menyimpan kunci di token atau awan, tidak lagi memberi berkas .pfx)
#   TTD_WAKTU       server cap waktu (bawaan http://timestamp.digicert.com); "tidak" = tanpa cap waktu, hanya untuk uji
#   TTD_CA          sertifikat akar untuk memeriksa hasilnya (bawaan: akar sistem)
set -euo pipefail
F=${1:?pakai: $0 berkas.exe}
if [ -n "${TTD_PERINTAH:-}" ]; then
  read -ra P <<< "$TTD_PERINTAH"
  "${P[@]}" "$F"
elif [ -n "${TTD_PFX:-}" ]; then
  W=()
  [ "${TTD_WAKTU:-}" = tidak ] || W=(-ts "${TTD_WAKTU:-http://timestamp.digicert.com}")
  osslsigncode sign -pkcs12 "$TTD_PFX" -readpass "${TTD_SANDI_FILE:?isi TTD_SANDI_FILE}" -h sha256 \
    -n "HanyaJasa Antivirus" -i https://www.hanyajasa.com "${W[@]}" -in "$F" -out "$F.ttd"
  mv -f "$F.ttd" "$F"
else
  echo "Tanpa tanda tangan: $F"
  exit 0
fi
# Rilis tidak boleh terbit dengan tanda tangan yang tidak sah.
V=(osslsigncode verify -in "$F")
[ -z "${TTD_CA:-}" ] || V+=(-CAfile "$TTD_CA")
H=$("${V[@]}" 2>&1) || { echo "$H"; echo "GAGAL: tanda tangan $F tidak sah"; exit 1; }
if [ "${TTD_WAKTU:-}" != tidak ] && ! grep -qi 'timestamp' <<< "$H"; then
  echo "GAGAL: $F tanpa cap waktu; tanda tangannya akan mati bersama sertifikatnya"; exit 1
fi
echo "Ditandatangani: $F"
