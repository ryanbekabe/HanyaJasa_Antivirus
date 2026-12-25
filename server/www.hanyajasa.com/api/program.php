<?php
/**
 * Penerima statistik hash program dari HanyaJasa Antivirus (hanya dikirim setelah pengguna setuju):
 *   POST /api/program.php  {"aksi":"kirim","id":"<32 heks>","versi":"0.5.1","os":"Windows 11 24H2 (build 26100) x64","simpan_ip":true,"program":[{sha256,nama,ukuran,tingkat}]}
 *   POST /api/program.php  {"aksi":"hapus","id":"<32 heks>","simpan_katalog":true}   persetujuan dicabut
 *   POST /api/program.php  {"aksi":"berhenti","id":"<32 heks>"}   dimatikan tanpa menghapus: datanya dihapus 90 hari lagi
 * Hapus selalu langsung membuang semua yang terkait komputer itu (pengenal, IP, versi Windows, daftar programnya).
 * Dengan "simpan_katalog", catatan program yang tidak dimiliki komputer lain (hash, nama, ukuran, hasil) disimpan
 * 90 hari tanpa hubungan ke komputer mana pun; dikirim aplikasi yang teksnya menyebutkan hal itu (sejak v0.12.2).
 * Tanpa itu (aplikasi lama, yang menjanjikan penghapusan) catatannya ikut dihapus saat itu juga.
 * Alamat IP hanya disimpan bila "simpan_ip" bernilai true, yaitu pengguna menyetujui teks persetujuan v0.6.1.
 * Isinya kiriman tak terverifikasi yang bisa dipalsukan: jangan dipakai untuk menyatakan berkas aman atau berbahaya
 * tanpa pencocokan (server/cocokkan.php). Basis data dibuat oleh server/pasang.sh. Mandiri, PHP 7.4 + pdo_sqlite.
 */
declare(strict_types=1);

const MAKS_BITA = 262144;
const MAKS_ITEM = 500;
const BATAS_IP_JAM = 30;
const MAKS_PER_PEMASANG = 20000;
const MAKS_PROGRAM = 1000000;

$dir = getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program';

header('Content-Type: application/json; charset=utf-8');
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');

function jawab(int $kode, string $pesan): void
{
    http_response_code($kode);
    echo json_encode($kode === 200 ? ['ok' => true, 'pesan' => $pesan] : ['ok' => false, 'galat' => $pesan], JSON_UNESCAPED_UNICODE);
    exit;
}

if (($_SERVER['REQUEST_METHOD'] ?? '') !== 'POST') jawab(405, 'Gunakan metode POST.');
if (($_SERVER['CONTENT_TYPE'] ?? '') !== 'application/json') jawab(415, 'Harus application/json.');
$b = (string) file_get_contents('php://input', false, null, 0, MAKS_BITA + 1);
if (strlen($b) > MAKS_BITA) jawab(413, 'Kiriman terlalu besar.');
$q = json_decode($b, true, 8);
$id = is_array($q) && is_string($q['id'] ?? null) ? $q['id'] : '';
$aksi = is_array($q) ? ($q['aksi'] ?? '') : '';
if (!preg_match('/^[0-9a-f]{32}$/D', $id) || !in_array($aksi, ['kirim', 'hapus', 'berhenti'], true)) jawab(400, 'Permintaan salah.');
if (!is_file("$dir/program.db")) jawab(503, 'Statistik sedang tidak diterima.');

try {
    $db = new PDO("sqlite:$dir/program.db", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 10]);
    $kini = time();
    $db->beginTransaction();
    // Batas per IP: hanya hash IP, dibuang setelah satu jam
    $ip = hash('sha256', 'hj-program|' . ($_SERVER['REMOTE_ADDR'] ?? ''));
    $db->prepare('DELETE FROM batas WHERE waktu < ?')->execute([$kini - 3600]);
    $s = $db->prepare('SELECT COUNT(*) FROM batas WHERE ip = ?');
    $s->execute([$ip]);
    if ((int) $s->fetchColumn() >= BATAS_IP_JAM) {
        $db->rollBack();
        jawab(429, 'Terlalu banyak kiriman. Coba lagi nanti.');
    }
    $db->prepare('INSERT INTO batas (ip, waktu) VALUES (?, ?)')->execute([$ip, $kini]);

    // Pengenal acak pun disimpan sebagai hash: hanya komputer asalnya yang bisa meminta penghapusan
    $pemasang = hash('sha256', $id);
    if ($aksi === 'berhenti') {
        $db->prepare('UPDATE komputer SET berhenti = ? WHERE pemasang = ? AND berhenti = 0')->execute([$kini, $pemasang]);
        $db->commit();
        jawab(200, 'Dicatat. Data dihapus 90 hari lagi.');
    }
    if ($aksi === 'hapus') {
        $db->prepare('DELETE FROM terlihat WHERE pemasang = ?')->execute([$pemasang]);
        $db->prepare('DELETE FROM komputer WHERE pemasang = ?')->execute([$pemasang]);
        $yatim = 'tanpa_pc = 0 AND NOT EXISTS (SELECT 1 FROM terlihat t WHERE t.sha = program.sha)';
        if (($q['simpan_katalog'] ?? false) === true) {
            $db->prepare("UPDATE program SET tanpa_pc = ? WHERE $yatim")->execute([$kini]);
        } else {
            $db->exec("DELETE FROM program WHERE $yatim");
        }
        $db->commit();
        jawab(200, 'Data dihapus.');
    }

    $item = $q['program'] ?? null;
    if (!is_array($item) || count($item) > MAKS_ITEM) {
        $db->rollBack();
        jawab(400, 'Daftar program salah.');
    }
    $s = $db->prepare('SELECT COUNT(*) FROM terlihat WHERE pemasang = ?');
    $s->execute([$pemasang]);
    $punya = (int) $s->fetchColumn();
    $semua = (int) $db->query('SELECT COUNT(*) FROM program')->fetchColumn();
    if ($punya + count($item) > MAKS_PER_PEMASANG || $semua + count($item) > MAKS_PROGRAM) {
        $db->rollBack();
        jawab(429, 'Batas statistik tercapai.');
    }
    $p = $db->prepare('INSERT INTO program (sha, nama, ukuran, tingkat, pertama) VALUES (?, ?, ?, ?, ?)
        ON CONFLICT (sha) DO UPDATE SET tanpa_pc = 0 WHERE tanpa_pc <> 0');
    // Kosong untuk aplikasi sebelum v0.5.1 atau yang persetujuannya belum mencakup versi Windows
    $os = is_string($q['os'] ?? null) && preg_match('/^[A-Za-z0-9 .()_-]{1,80}$/D', $q['os']) ? $q['os'] : '';
    $t = $db->prepare("INSERT INTO terlihat (sha, pemasang, waktu, os) VALUES (?, ?, ?, ?)
        ON CONFLICT (sha, pemasang) DO UPDATE SET os = excluded.os WHERE excluded.os <> ''");
    $versi = is_string($q['versi'] ?? null) && preg_match('/^[0-9A-Za-z.-]{1,20}$/D', $q['versi']) ? $q['versi'] : '';
    // Tanpa persetujuan IP, yang pernah tersimpan pun dikosongkan
    $alamat = ($q['simpan_ip'] ?? false) === true ? (string) ($_SERVER['REMOTE_ADDR'] ?? '') : '';
    $db->prepare("INSERT INTO komputer (pemasang, ip, versi, os, pertama, terakhir) VALUES (?, ?, ?, ?, ?, ?)
        ON CONFLICT (pemasang) DO UPDATE SET ip = excluded.ip, versi = excluded.versi, terakhir = excluded.terakhir, berhenti = 0,
        os = CASE excluded.os WHEN '' THEN os ELSE excluded.os END")->execute([$pemasang, $alamat, $versi, $os, $kini, $kini]);
    $n = 0;
    foreach ($item as $x) {
        if (!is_array($x) || !is_string($x['sha256'] ?? null) || !preg_match('/^[0-9a-f]{64}$/D', $x['sha256'])) continue;
        $nama = is_string($x['nama'] ?? null) && mb_check_encoding($x['nama'], 'UTF-8') ? $x['nama'] : '';
        // hanya nama berkas, tanpa folder dan karakter kendali
        $nama = (string) preg_replace('/^.*[\\\\\/]/su', '', (string) preg_replace('/\p{C}+/u', ' ', $nama));
        $tingkat = in_array($x['tingkat'] ?? '', ['Bersih', 'Mencurigakan', 'Berbahaya'], true) ? $x['tingkat'] : 'Dilewati';
        $p->execute([$x['sha256'], mb_substr(trim($nama), 0, 160), max(0, is_int($x['ukuran'] ?? null) ? $x['ukuran'] : 0), $tingkat, $kini]);
        $t->execute([$x['sha256'], $pemasang, $kini, $os]);
        $n++;
    }
    $db->commit();
} catch (Throwable $e) {
    error_log('program: ' . $e->getMessage());
    jawab(500, 'Statistik gagal disimpan.');
}
jawab(200, "$n program diterima.");
