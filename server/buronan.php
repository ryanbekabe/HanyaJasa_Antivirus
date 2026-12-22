<?php
/**
 * Mengatur daftar buronan sampel. Di server: sudo hanyajasa-antivirus-buronan <perintah>
 *   daftar                      semua buronan dan jumlah sampel yang sudah diterima
 *   tambah <sha256> [catatan]   minta sampelnya dari komputer pengguna
 *   hapus <sha256>              berhenti mencari / hapus riwayatnya (agar bisa dicari lagi)
 */
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit;

const MAKS_DICARI = 200; // sama dengan LIMIT di api/buronan.php

function gagal(string $pesan): void
{
    fwrite(STDERR, $pesan . "\n");
    exit(1);
}

$f = (getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program') . '/program.db';
if (!is_file($f)) gagal('Basis data belum ada. Jalankan: sudo bash server/pasang.sh');
$db = new PDO("sqlite:$f", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 10, PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC]);
$aksi = $argv[1] ?? 'daftar';
if ($aksi === 'daftar') {
    $n = 0;
    foreach ($db->query('SELECT * FROM buronan ORDER BY terkirim > 0, dibuat DESC') as $r) {
        $n++;
        printf("%s  %s  %s  %s\n", $r['sha'], date('Y-m-d H:i', (int) $r['dibuat']),
            $r['terkirim'] > 0 ? "SELESAI ({$r['terkirim']} sampel, terakhir " . date('Y-m-d H:i', (int) $r['terakhir']) . ')' : 'dicari', $r['catatan']);
    }
    if (!$n) echo "Daftar buronan kosong.\n";
    exit;
}
$sha = strtolower(trim($argv[2] ?? ''));
if (!in_array($aksi, ['tambah', 'hapus'], true)) gagal('Perintah: daftar | tambah <sha256> [catatan] | hapus <sha256>');
if (!preg_match('/^[0-9a-f]{64}$/D', $sha)) gagal('SHA-256 harus 64 karakter heksadesimal.');
if ($aksi === 'hapus') {
    $s = $db->prepare('DELETE FROM buronan WHERE sha = ?');
    $s->execute([$sha]);
    if (!$s->rowCount()) gagal('Hash itu tidak ada di daftar.');
    echo "Dihapus dari daftar.\n";
    exit;
}
$s = $db->prepare('SELECT terkirim FROM buronan WHERE sha = ?');
$s->execute([$sha]);
$ada = $s->fetchColumn();
if ($ada !== false) gagal((int) $ada > 0 ? 'Sampelnya sudah diterima (lihat grup Telegram). Untuk mencari lagi: hapus dulu, lalu tambah.' : 'Hash itu sudah dicari.');
if ((int) $db->query('SELECT COUNT(*) FROM buronan WHERE terkirim = 0')->fetchColumn() >= MAKS_DICARI) gagal('Daftar penuh (' . MAKS_DICARI . ' hash).');
$s = $db->prepare('SELECT nama, ukuran, (SELECT COUNT(*) FROM terlihat t WHERE t.sha = program.sha) AS n FROM program WHERE sha = ?');
$s->execute([$sha]);
$p = $s->fetch();
$catatan = trim(implode(' ', array_slice($argv, 3))) ?: ($p['nama'] ?? '');
$db->prepare('INSERT INTO buronan (sha, catatan, dibuat) VALUES (?, ?, ?)')->execute([$sha, mb_substr((string) preg_replace('/\p{C}+/u', ' ', $catatan), 0, 160), time()]);
echo "Ditambahkan. Aplikasi pengguna memeriksa daftar ini tiap jam.\n";
echo $p ? "Statistik: {$p['nama']}, terlihat di {$p['n']} komputer.\n" : "Catatan: hash ini belum pernah muncul di statistik program.\n";
if ($p && $p['ukuran'] > 20 * 1024 * 1024) echo "Peringatan: berkasnya lebih dari 20 MB, sampelnya tidak akan bisa dikirim.\n";
