<?php
/**
 * Database virus yang ditambahkan lewat halaman admin (tabel tanda). Disajikan api/tanda.php bersama tanda.txt rilis.
 * Setiap baris membuat berkasnya dikarantina otomatis di komputer SEMUA pengguna, jadi berkas yang dikenal sah ditolak.
 * Perlu buronan_inti.php. PHP 7.4.
 */
declare(strict_types=1);

const TANDA_MAKS = 5000;

/** Mengembalikan [kode HTTP, isi JSON]; kode 0 = gagal terhubung. */
function tanda_ambil(string $url, array $kepala = [], ?array $isian = null): array
{
    $ch = curl_init($url);
    curl_setopt_array($ch, [CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 15, CURLOPT_CONNECTTIMEOUT => 8,
        CURLOPT_HTTPHEADER => $kepala, CURLOPT_USERAGENT => 'hash-lookup/1.0']);
    if ($isian !== null) curl_setopt($ch, CURLOPT_POSTFIELDS, http_build_query($isian));
    $b = curl_exec($ch);
    $kode = $b === false ? 0 : (int) curl_getinfo($ch, CURLINFO_HTTP_CODE);
    curl_close($ch);
    return [$kode, json_decode((string) $b, true) ?: []];
}

/** Mencari hash di MalwareBazaar dan CIRCL: ['putusan' => berbahaya|sah|tak-dikenal, 'nama' => usul nama, 'ket' => penjelasan]. */
function tanda_periksa(string $sha): array
{
    $sha = buronan_sha($sha);
    $ket = [];
    $k = @parse_ini_string((string) @file_get_contents(getenv('HJ_PROGRAM_KONF') ?: '/etc/hanyajasa-notif/program.conf'), false, INI_SCANNER_RAW) ?: [];
    if (!empty($k['ABUSECH_KEY'])) {
        [$kode, $j] = tanda_ambil(getenv('HJ_BAZAAR') ?: 'https://mb-api.abuse.ch/api/v1/', ['Auth-Key: ' . $k['ABUSECH_KEY']], ['query' => 'get_info', 'hash' => $sha]);
        if ($kode === 200 && ($j['query_status'] ?? '') === 'ok') {
            $n = (string) ($j['data'][0]['signature'] ?? '');
            return ['putusan' => 'berbahaya', 'nama' => tanda_nama($n ?: 'MalwareBazaar'), 'ket' => 'Tercatat sebagai malware di MalwareBazaar' . ($n ? " ($n)" : '') . '.'];
        }
        $ket[] = ($j['query_status'] ?? '') === 'hash_not_found' ? 'Tidak ada di MalwareBazaar.' : 'MalwareBazaar tidak bisa diperiksa.';
    }
    [$kode, $j] = tanda_ambil((getenv('HJ_CIRCL') ?: 'https://hashlookup.circl.lu/lookup/sha256/') . $sha);
    if ($kode === 200 && !empty($j['KnownMalicious'])) return ['putusan' => 'berbahaya', 'nama' => '', 'ket' => 'Ditandai berbahaya oleh CIRCL.'];
    if ($kode === 200) return ['putusan' => 'sah', 'nama' => '', 'ket' => 'Dikenal sebagai berkas sah (CIRCL): ' . mb_substr((string) ($j['ProductCode']['ProductName'] ?? $j['FileName'] ?? '-'), 0, 100)];
    // Tanpa jawaban CIRCL tidak bisa dipastikan bukan berkas bawaan Windows
    if ($kode !== 404) throw new DomainException('Pemeriksaan berkas sah (CIRCL) sedang tidak bisa dihubungi. Coba lagi beberapa menit lagi.');
    $ket[] = 'Tidak dikenal CIRCL. Ini bukan bukti berbahaya: program sah yang jarang dipakai juga tidak dikenal.';
    return ['putusan' => 'tak-dikenal', 'nama' => '', 'ket' => implode(' ', $ket)];
}

function tanda_nama(string $s): string
{
    return mb_substr(trim((string) preg_replace('/[^A-Za-z0-9._-]+/', '.', $s), '.'), 0, 80);
}

function tanda_daftar(PDO $db): array
{
    return $db->query('SELECT * FROM tanda ORDER BY dibuat DESC')->fetchAll();
}

function tanda_tambah(PDO $db, string $sha, string $nama): string
{
    $sha = buronan_sha($sha);
    $nama = tanda_nama($nama);
    if (strlen($nama) < 3) throw new DomainException('Isi nama ancaman, mis. Trojan.AgentTesla.');
    $s = $db->prepare('SELECT 1 FROM tanda WHERE sha = ?');
    $s->execute([$sha]);
    if ($s->fetchColumn()) throw new DomainException('Hash itu sudah ada di database virus.');
    if ((int) $db->query('SELECT COUNT(*) FROM tanda')->fetchColumn() >= TANDA_MAKS) throw new DomainException('Database penuh (' . TANDA_MAKS . ').');
    $p = tanda_periksa($sha);
    if ($p['putusan'] === 'sah') throw new DomainException('Ditolak. ' . $p['ket']);
    $db->prepare('INSERT INTO tanda (sha, nama, dibuat) VALUES (?, ?, ?)')->execute([$sha, $nama, time()]);
    return "$nama masuk ke database virus. " . $p['ket'];
}

function tanda_hapus(PDO $db, string $sha): void
{
    $s = $db->prepare('DELETE FROM tanda WHERE sha = ?');
    $s->execute([buronan_sha($sha)]);
    if (!$s->rowCount()) throw new DomainException('Hash itu tidak ada di database.');
}
