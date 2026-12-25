PRAGMA journal_mode = WAL;
-- tanpa_pc: sejak kapan tidak ada lagi komputer yang tercatat memilikinya (0 = masih ada); dihapus cocokkan.php setelah 90 hari
CREATE TABLE IF NOT EXISTS program (
  sha TEXT PRIMARY KEY, nama TEXT NOT NULL, ukuran INTEGER NOT NULL, tingkat TEXT NOT NULL, pertama INTEGER NOT NULL,
  hasil TEXT NOT NULL DEFAULT '', rincian TEXT NOT NULL DEFAULT '', dicek INTEGER NOT NULL DEFAULT 0,
  tanpa_pc INTEGER NOT NULL DEFAULT 0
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
-- berhenti: kapan pengguna mematikan statistik tanpa meminta penghapusan; semua datanya dihapus cocokkan.php 90 hari kemudian
-- Satu baris per komputer pengirim. ip kosong = pengguna belum menyetujui penyimpanannya (aplikasi sebelum v0.6.1) atau sudah 90 hari
CREATE TABLE IF NOT EXISTS komputer (
  pemasang TEXT PRIMARY KEY, ip TEXT NOT NULL DEFAULT '', versi TEXT NOT NULL DEFAULT '', os TEXT NOT NULL DEFAULT '',
  pertama INTEGER NOT NULL, terakhir INTEGER NOT NULL,
  berhenti INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
INSERT OR IGNORE INTO komputer (pemasang, os, pertama, terakhir) SELECT pemasang, MAX(os), MIN(waktu), MAX(waktu) FROM terlihat GROUP BY pemasang;
