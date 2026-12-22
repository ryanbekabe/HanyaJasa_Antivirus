<?php
/**
 * Mencocokkan hash statistik program dengan basis data malware. Hanya hash yang dikirim keluar.
 * Berjalan tiap hari lewat hanyajasa-antivirus-cocokkan.timer (dipasang server/pasang.sh). Manual:
 *   sudo -u www-data php7.4 server/cocokkan.php [jumlah]   cocokkan (bawaan 100 hash)
 *   sudo -u www-data php7.4 server/cocokkan.php laporan    hasil + baris siap tempel ke tanda/tanda.txt
 *
 * Kunci di /etc/hanyajasa-notif/program.conf (komentar memakai ";"), semuanya boleh kosong:
 *   ABUSECH_KEY=...      MalwareBazaar, gratis dari https://auth.abuse.ch/
 *   VIRUSTOTAL_KEY=...   API gratis VirusTotal TIDAK BOLEH dipakai dalam produk/layanan komersial;
 *                        untuk itu perlu API Premium. Batas gratis: 4/menit, 500/hari.
 * CIRCL hashlookup (berkas yang dikenal, mis. bawaan Windows) tidak memerlukan kunci.
 */
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit;

$dir = getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program';
$k = @parse_ini_string((string) @file_get_contents(getenv('HJ_PROGRAM_KONF') ?: '/etc/hanyajasa-notif/program.conf'), false, INI_SCANNER_RAW) ?: [];
$alamat = [
    'bazaar' => getenv('HJ_BAZAAR') ?: 'https://mb-api.abuse.ch/api/v1/',
    'circl' => getenv('HJ_CIRCL') ?: 'https://hashlookup.circl.lu/lookup/sha256/',
    'vt' => getenv('HJ_VT') ?: 'https://www.virustotal.com/api/v3/files/',
];
$jedaVT = (int) (getenv('HJ_VT_JEDA') !== false ? getenv('HJ_VT_JEDA') : 16);
if (!is_file("$dir/program.db")) exit("Belum ada statistik.\n");
$db = new PDO("sqlite:$dir/program.db", null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_TIMEOUT => 10, PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC]);

/** Mengembalikan [kode HTTP, isi JSON]; kode 0 = gagal terhubung. */
function ambil(string $url, array $kepala = [], ?array $isian = null): array
{
    $ch = curl_init($url);
    curl_setopt_array($ch, [CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 30, CURLOPT_CONNECTTIMEOUT => 10,
        CURLOPT_HTTPHEADER => $kepala, CURLOPT_USERAGENT => 'hash-lookup/1.0']);
    if ($isian !== null) curl_setopt($ch, CURLOPT_POSTFIELDS, http_build_query($isian));
    $b = curl_exec($ch);
    $kode = $b === false ? 0 : (int) curl_getinfo($ch, CURLINFO_HTTP_CODE);
    curl_close($ch);
    return [$kode, json_decode((string) $b, true) ?: []];
}

/** Berhenti dengan kode 1 agar jadwal harian tercatat gagal. Hash yang sudah dicek tetap tersimpan. */
function gagal(string $pesan): void
{
    fwrite(STDERR, $pesan . "\n");
    exit(1);
}

$namaAman = function (string $s): string {
    return trim((string) preg_replace('/[^A-Za-z0-9._-]+/', '.', $s), '.') ?: 'Tanpa.Nama';
};

if (($argv[1] ?? '') === 'laporan') {
    foreach ($db->query("SELECT CASE hasil WHEN '' THEN 'belum dicek' ELSE hasil END AS hasil, COUNT(*) AS n FROM program GROUP BY 1 ORDER BY 2 DESC") as $r)
        printf("%-14s %d\n", $r['hasil'], $r['n']);
    $komputer = '(SELECT COUNT(*) FROM terlihat t WHERE t.sha = program.sha)';
    foreach (["hasil = 'berbahaya'" => 'Berbahaya (siap tempel ke tanda/tanda.txt setelah diperiksa)', "hasil = 'mencurigakan'" => 'Mencurigakan (periksa manual)',
        "hasil = 'tak-dikenal'" => 'Tidak dikenal, paling banyak terlihat'] as $di => $judul) {
        echo "\n# $judul\n";
        foreach ($db->query("SELECT *, $komputer AS n FROM program WHERE $di ORDER BY n DESC, sha LIMIT 50") as $r) {
            echo "# {$r['n']} komputer | {$r['nama']} | {$r['rincian']}\n";
            echo $di === "hasil = 'berbahaya'" ? "sha256|{$r['sha']}|" . $namaAman($r['rincian']) . "\n" : "#   {$r['sha']}\n";
        }
    }
    exit;
}

$maks = max(1, min(5000, (int) ($argv[1] ?? 100)));
$s = $db->prepare("SELECT sha, nama FROM program WHERE dicek = 0 OR (hasil = 'tak-dikenal' AND dicek < ?) ORDER BY dicek, pertama LIMIT $maks");
$s->execute([time() - 7 * 86400]);
$simpan = $db->prepare('UPDATE program SET hasil = ?, rincian = ?, dicek = ? WHERE sha = ?');
$n = [];
$vtHabis = false;
$pertamaVT = true;
foreach ($s->fetchAll() as $r) {
    $hasil = $dugaan = null;
    if (!empty($k['ABUSECH_KEY'])) {
        [$kode, $j] = ambil($alamat['bazaar'], ['Auth-Key: ' . $k['ABUSECH_KEY']], ['query' => 'get_info', 'hash' => $r['sha']]);
        $st = $j['query_status'] ?? '';
        if ($kode === 200 && $st === 'ok') $hasil = ['berbahaya', (string) ($j['data'][0]['signature'] ?? '') ?: 'MalwareBazaar'];
        elseif ($kode !== 200 || $st !== 'hash_not_found') gagal("MalwareBazaar menolak (HTTP $kode, $st). Periksa ABUSECH_KEY.");
    }
    if (!$hasil) {
        [$kode, $j] = ambil($alamat['circl'] . $r['sha']);
        // "Dikenal" bukan berarti aman: basis ini juga memuat malware, ditandai KnownMalicious
        if ($kode === 200 && !empty($j['KnownMalicious'])) $dugaan = ['mencurigakan', 'CIRCL: KnownMalicious ' . (is_string($j['KnownMalicious']) ? mb_substr($j['KnownMalicious'], 0, 60) : '')];
        elseif ($kode === 200) $hasil = ['dikenal', 'CIRCL: ' . mb_substr((string) ($j['ProductCode']['ProductName'] ?? $j['FileName'] ?? $j['source'] ?? '-'), 0, 100)];
        elseif ($kode !== 404) gagal("CIRCL hashlookup tidak bisa dipakai (HTTP $kode). Coba lagi nanti.");
    }
    if (!$hasil && !empty($k['VIRUSTOTAL_KEY']) && !$vtHabis) {
        if (!$pertamaVT) sleep($jedaVT);
        $pertamaVT = false;
        [$kode, $j] = ambil($alamat['vt'] . $r['sha'], ['x-apikey: ' . $k['VIRUSTOTAL_KEY']]);
        if ($kode === 200 && isset($j['data']['attributes']['last_analysis_stats'])) {
            $a = $j['data']['attributes'];
            $m = (int) ($a['last_analysis_stats']['malicious'] ?? 0);
            $label = $a['popular_threat_classification']['suggested_threat_label'] ?? 'VirusTotal';
            $hasil = [$m >= 5 ? 'berbahaya' : ($m > 0 ? 'mencurigakan' : 'bersih'), $m > 0 ? "$label ($m mesin)" : 'VirusTotal: 0 mesin'];
        } elseif ($kode !== 404) {
            $vtHabis = true;
            echo "VirusTotal berhenti menjawab (HTTP $kode); sisanya tanpa VirusTotal.\n";
        }
    }
    if (!$hasil && !$dugaan && $vtHabis) continue; // jangan dianggap tak dikenal; dicek lagi nanti
    if ($dugaan && (!$hasil || $hasil[0] === 'bersih')) $hasil = $dugaan;
    $hasil = $hasil ?: ['tak-dikenal', ''];
    $simpan->execute([$hasil[0], $hasil[1], time(), $r['sha']]);
    $n[$hasil[0]] = ($n[$hasil[0]] ?? 0) + 1;
    if ($hasil[0] === 'berbahaya' || $hasil[0] === 'mencurigakan') echo "[{$hasil[0]}] {$r['nama']} {$r['sha']} {$hasil[1]}\n";
}
foreach ($n as $h => $x) echo "$h: $x\n";
if (!$n) echo "Tidak ada hash yang perlu dicek.\n";
