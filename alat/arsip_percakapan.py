#!/usr/bin/env python3
"""Mengarsipkan percakapan Claude Code untuk repo ini ke docs/arsip-percakapan-YYYY-MM-DD.md.

Pemakaian: python alat/arsip_percakapan.py [transkrip.jsonl]     (bawaan: transkrip terbaru untuk folder ini)

Yang disimpan: pesan pengguna dan jawaban asisten; langkah kerja hanya judulnya. Keluaran perintah, isi berkas,
dan gambar tidak ikut. Email, alamat IP, dan token disamarkan, tetapi TETAP baca hasilnya sebelum commit.
Menjalankannya lagi untuk percakapan yang sama memperbarui isinya; ringkasan di atas garis --- dipertahankan.
"""
import json
import re
import sys
from datetime import datetime
from pathlib import Path

AKAR = Path(__file__).resolve().parent.parent
SAMARAN = [
    (re.compile(r"[\w.+-]+@(?!v?\d)[\w-]+(?:\.[\w-]+)+"), "[email]"),
    (re.compile(r"\b(?!127\.0\.0\.1\b|0\.0\.0\.0\b)(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)\b"), "[alamat IP]"),
    (re.compile(r"\b(?:gh[opsur]_|github_pat_|sk-)[\w-]{10,}"), "[token]"),
]
SISIPAN = re.compile(r"<(ide_opened_file|ide_selection|browser_instruction|system-reminder)>.*?</\1>", re.S)
TEMPELAN = re.compile(r"</?pasted_content[^>]*>\n?")  # isinya tetap disimpan


def samarkan(t):
    for pola, ganti in SAMARAN:
        t = pola.sub(ganti, t)
    return t


def teks(isi):
    if isinstance(isi, str):
        isi = [{"type": "text", "text": isi}]
    o = []
    for x in isi or []:
        if x.get("type") == "text":
            o.append(TEMPELAN.sub("", SISIPAN.sub("", x["text"])).strip())
        elif x.get("type") == "image":
            o.append("*(gambar tidak diarsipkan)*")
    return samarkan("\n\n".join(x for x in o if x))


def transkrip_terbaru():
    nama = re.sub(r"[^A-Za-z0-9]", "-", str(AKAR)).lower()
    semua = [f for d in (Path.home() / ".claude" / "projects").iterdir() if d.name.lower() == nama for f in d.glob("*.jsonl")]
    if not semua:
        sys.exit("Transkrip untuk folder ini tidak ditemukan; sebutkan jalurnya.")
    return max(semua, key=lambda f: f.stat().st_mtime)


def susun(sumber):
    bagian, langkah, awal = [], [], None

    def tutup():
        if langkah:
            bagian.append("<details><summary>🔧 %d langkah kerja</summary>\n\n%s\n\n</details>" % (len(langkah), "\n".join("- " + x for x in langkah)))
            langkah.clear()

    for baris in sumber.read_text(encoding="utf-8").splitlines():
        try:
            d = json.loads(baris)
        except ValueError:
            continue  # baris terakhir bisa sedang ditulis
        if d.get("isMeta") or d.get("isSidechain"):
            continue
        isi, pesan = (d.get("message") or {}).get("content"), ""
        if d.get("type") == "user" and (d.get("origin") or {}).get("kind") == "human":
            pesan = teks(isi)
        elif d.get("type") == "attachment" and d["attachment"].get("type") == "queued_command":
            pesan = teks(d["attachment"].get("prompt"))
            if pesan.startswith("<task-notification>"):
                continue
        elif d.get("type") == "assistant":
            for x in isi or []:
                if x.get("type") == "text" and x["text"].strip():
                    tutup()
                    bagian.append("### 🤖 Asisten\n\n" + samarkan(x["text"].strip()))
                elif x.get("type") == "tool_use":
                    m = x.get("input") or {}
                    ket = m.get("description") or " ".join([x["name"], Path(m.get("file_path", "")).name]).strip()
                    langkah.append(samarkan(ket))
            continue
        if pesan:
            tutup()
            w = datetime.fromisoformat(d["timestamp"].replace("Z", "+00:00"))
            awal = awal or w.astimezone()
            bagian.append("## 🧑 Pengguna (%s UTC)\n\n%s" % (w.strftime("%Y-%m-%d %H:%M"), pesan))
    tutup()
    return bagian, awal


def main():
    sumber = Path(sys.argv[1]) if len(sys.argv) > 1 else transkrip_terbaru()
    bagian, awal = susun(sumber)
    if not bagian or not awal:
        sys.exit("Tidak ada percakapan di " + str(sumber))
    tanda, n = "<!-- sesi: %s -->" % sumber.stem, 1
    while True:  # percakapan lain di hari yang sama mendapat berkas sendiri
        tuju = AKAR / "docs" / ("arsip-percakapan-%s%s.md" % (awal.strftime("%Y-%m-%d"), "" if n == 1 else "-%d" % n))
        lama = tuju.read_text(encoding="utf-8") if tuju.exists() else ""
        if not lama or tanda in lama:
            break
        n += 1
    kepala = lama.split("\n---\n")[0].rstrip() if lama else "# Arsip percakapan %s\n\n%s" % (awal.strftime("%Y-%m-%d"), tanda)
    with open(tuju, "w", encoding="utf-8", newline="\n") as f:
        f.write(kepala + "\n\n---\n\n" + "\n\n".join(bagian) + "\n")
    print("Tersimpan: %s (%d bagian)" % (tuju, len(bagian)))


if __name__ == "__main__":
    main()
