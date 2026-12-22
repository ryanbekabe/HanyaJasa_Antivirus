<?php
/**
 * Isi daftar buronan sampel, dipakai bersama oleh buronan.php (perintah) dan admin/buronan.php (halaman web).
 * Kesalahan yang perlu dibaca pengguna dilempar sebagai DomainException. PHP 7.4.
 */
declare(strict_types=1);

const BURONAN_MAKS = 200; // sama dengan LIMIT di api/buronan.php

function buronan_db(): PDO
{
    $f = (getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program') . '/program.db';
    if (!is_file($f)) throw new DomainException('Basis data belum ada. Jalankan di server: sudo bash server/pasang.sh');
    return new PDO("sqlite:$f", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 10, PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC]);
}

/** Yang masih dicari lebih dulu. */
function buronan_daftar(PDO $db): array
{
    return $db->query('SELECT * FROM buronan ORDER BY terkirim > 0, dibuat DESC')->fetchAll();
}

function buronan_sha(string $sha): string
{
    $sha = strtolower(trim($sha));
    if (!preg_match('/^[0-9a-f]{64}$/D', $sha)) throw new DomainException('SHA-256 harus 64 karakter heksadesimal.');
    return $sha;
}

/** Mengembalikan keterangan untuk ditampilkan. */
function buronan_tambah(PDO $db, string $sha, string $catatan = ''): string
{
    $sha = buronan_sha($sha);
    $s = $db->prepare('SELECT terkirim FROM buronan WHERE sha = ?');
    $s->execute([$sha]);
    $ada = $s->fetchColumn();
    if ($ada !== false) throw new DomainException((int) $ada > 0 ? 'Sampelnya sudah diterima (lihat grup Telegram). Untuk mencari lagi: hapus dulu, lalu tambah.' : 'Hash itu sudah dicari.');
    if ((int) $db->query('SELECT COUNT(*) FROM buronan WHERE terkirim = 0')->fetchColumn() >= BURONAN_MAKS) throw new DomainException('Daftar penuh (' . BURONAN_MAKS . ' hash).');
    $s = $db->prepare('SELECT nama, ukuran, (SELECT COUNT(*) FROM terlihat t WHERE t.sha = program.sha) AS n FROM program WHERE sha = ?');
    $s->execute([$sha]);
    $p = $s->fetch();
    $catatan = trim((string) preg_replace('/\p{C}+/u', ' ', $catatan)) ?: ($p['nama'] ?? '');
    $db->prepare('INSERT INTO buronan (sha, catatan, dibuat) VALUES (?, ?, ?)')->execute([$sha, mb_substr($catatan, 0, 160), time()]);
    return "Ditambahkan. Aplikasi pengguna memeriksa daftar ini tiap jam.\n"
        . ($p ? "Statistik: {$p['nama']}, terlihat di {$p['n']} komputer.\n" : "Catatan: hash ini belum pernah muncul di statistik program.\n")
        . ($p && $p['ukuran'] > 20 * 1024 * 1024 ? "Peringatan: berkasnya lebih dari 20 MB, sampelnya tidak akan bisa dikirim.\n" : '');
}

function buronan_hapus(PDO $db, string $sha): void
{
    $s = $db->prepare('DELETE FROM buronan WHERE sha = ?');
    $s->execute([buronan_sha($sha)]);
    if (!$s->rowCount()) throw new DomainException('Hash itu tidak ada di daftar.');
}
