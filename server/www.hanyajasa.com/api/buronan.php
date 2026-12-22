<?php
/**
 * Daftar SHA-256 berkas yang sedang dicari:  GET /api/buronan.php → {"ok":true,"buronan":["<64 heks>", ...]}
 * Aplikasi mencocokkannya sendiri di komputer pengguna, jadi server tidak tahu berkas apa saja yang ada di sana.
 * Hash hilang dari daftar begitu satu sampelnya diterima sampel.php. Diatur lewat server/buronan.php. PHP 7.4.
 */
declare(strict_types=1);

header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');

if (($_SERVER['REQUEST_METHOD'] ?? '') !== 'GET') {
    http_response_code(405);
    exit('{"ok":false,"galat":"Gunakan metode GET."}');
}
try {
    $f = (getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program') . '/program.db';
    if (!is_file($f)) throw new RuntimeException('basis data belum ada');
    $db = new PDO("sqlite:$f", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 5]);
    $d = $db->query('SELECT sha FROM buronan WHERE terkirim = 0 ORDER BY dibuat LIMIT 200')->fetchAll(PDO::FETCH_COLUMN);
    echo json_encode(['ok' => true, 'buronan' => $d]);
} catch (Throwable $e) {
    error_log('buronan: ' . $e->getMessage());
    http_response_code(503);
    echo '{"ok":false,"galat":"Daftar buronan sedang tidak tersedia."}';
}
