PRAGMA journal_mode = WAL;
CREATE TABLE IF NOT EXISTS program (
  sha TEXT PRIMARY KEY, nama TEXT NOT NULL, ukuran INTEGER NOT NULL, tingkat TEXT NOT NULL, pertama INTEGER NOT NULL,
  hasil TEXT NOT NULL DEFAULT '', rincian TEXT NOT NULL DEFAULT '', dicek INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS terlihat (
  sha TEXT NOT NULL, pemasang TEXT NOT NULL, waktu INTEGER NOT NULL, os TEXT NOT NULL DEFAULT '', PRIMARY KEY (sha, pemasang)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS terlihat_pemasang ON terlihat (pemasang);
CREATE TABLE IF NOT EXISTS batas (ip TEXT NOT NULL, waktu INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS buronan (
  sha TEXT PRIMARY KEY, catatan TEXT NOT NULL DEFAULT '', dibuat INTEGER NOT NULL,
  terkirim INTEGER NOT NULL DEFAULT 0, terakhir INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tanda (sha TEXT PRIMARY KEY, nama TEXT NOT NULL, dibuat INTEGER NOT NULL) WITHOUT ROWID;
-- Satu baris per komputer pengirim. ip kosong = pengguna belum menyetujui penyimpanannya (aplikasi sebelum v0.6.1) atau sudah 90 hari
CREATE TABLE IF NOT EXISTS komputer (
  pemasang TEXT PRIMARY KEY, ip TEXT NOT NULL DEFAULT '', versi TEXT NOT NULL DEFAULT '', os TEXT NOT NULL DEFAULT '',
  pertama INTEGER NOT NULL, terakhir INTEGER NOT NULL
) WITHOUT ROWID;
INSERT OR IGNORE INTO komputer (pemasang, os, pertama, terakhir) SELECT pemasang, MAX(os), MIN(waktu), MAX(waktu) FROM terlihat GROUP BY pemasang;
