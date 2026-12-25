<?php
/**
 * Mencocokkan hash statistik program dengan basis data malware. Hanya hash yang dikirim keluar.
 * Berjalan tiap hari lewat hanyajasa-antivirus-cocokkan.timer (dipasang server/pasang.sh). Manual:
 *   sudo -u www-data php7.4 server/cocokkan.php [jumlah]   cocokkan (bawaan 100 hash)
 *   ... cocokkan.php [jumlah] --kabari                      kirim temuan & kegagalan ke grup Telegram sampel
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
require __DIR__ . '/buronan_inti.php';

$dir = getenv('HJ_PROGRAM_DIR') ?: '/var/lib/hanyajasa-program';
$k = @parse_ini_string((string) @file_get_contents(getenv('HJ_PROGRAM_KONF') ?: '/etc/hanyajasa-notif/program.conf'), false, INI_SCANNER_RAW) ?: [];
$alamat = [
    'bazaar' => getenv('HJ_BAZAAR') ?: 'https://mb-api.abuse.ch/api/v1/',
    'circl' => getenv('HJ_CIRCL') ?: 'https://hashlookup.circl.lu/lookup/sha256/',
    'vt' => getenv('HJ_VT') ?: 'https://www.virustotal.com/api/v3/files/',
];
$kabari = in_array('--kabari', $argv, true);
$argv = array_values(array_diff($argv, ['--kabari']));
$temuan = [];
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
    kabarkan($pesan);
    exit(1);
}

/** Satu pesan berisi temuan baru dan/atau kegagalan, ke grup khusus sampel. Tidak pernah ke grup lain. */
function kabarkan(string $galat = ''): bool
{
    global $kabari, $temuan;
    if (!$kabari || (!$temuan && $galat === '')) return true;
    $baca = function (string $env, string $j): array {
        return @parse_ini_string((string) @file_get_contents(getenv($env) ?: $j), false, INI_SCANNER_RAW) ?: [];
    };
    $token = $baca('HJ_TG_KONF', '/etc/hanyajasa-notif/telegram.conf')['TELEGRAM_BOT_TOKEN'] ?? '';
    $grup = $baca('HJ_TG_GRUP', '/etc/hanyajasa-notif/sampel.conf')['SAMPEL_CHAT_ID'] ?? '';
    $teks = "🔎 Pencocokan hash HanyaJasa Antivirus\n";
    if ($temuan) {
        $teks .= count($temuan) . " temuan baru:\n\n" . implode("\n\n", array_slice($temuan, 0, 8));
        if (count($temuan) > 8) $teks .= "\n\n… dan " . (count($temuan) - 8) . ' lagi, lihat laporan di server.';
        $teks .= "\n\nBila sudah dipastikan berbahaya, masukkan ke database virus: https://www.hanyajasa.com/admin/tanda.php";
    }
    if ($galat !== '') $teks .= ($temuan ? "\n\n" : '') . "⚠️ Jadwal gagal: $galat";
    $temuan = [];
    if ($token === '' || $grup === '') {
        fwrite(STDERR, "Pemberitahuan tidak terkirim: pengaturan Telegram belum lengkap.\n");
        return false;
    }
    [$kode, $j] = ambil((getenv('HJ_TG') ?: 'https://api.telegram.org') . "/bot$token/sendMessage", [],
        ['chat_id' => $grup, 'text' => mb_substr($teks, 0, 4000), 'disable_web_page_preview' => 'true']);
    if ($kode === 200 && !empty($j['ok'])) return true;
    fwrite(STDERR, "Pemberitahuan ditolak Telegram (HTTP $kode).\n"); // tanpa URL (berisi token)
    return false;
}
set_exception_handler(function (Throwable $e): void {
    gagal(get_class($e) . ': ' . $e->getMessage());
});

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
            echo "# {$r['n']} komputer (" . buronan_os($db, 'sha = ?', [$r['sha']]) . ") | {$r['nama']} | {$r['rincian']}\n";
            echo $di === "hasil = 'berbahaya'" ? "sha256|{$r['sha']}|" . $namaAman($r['rincian']) . "\n" : "#   {$r['sha']}\n";
        }
    }
    exit;
}

// Janji di teks persetujuan aplikasi: alamat IP dihapus 90 hari setelah kiriman terakhir
$db->prepare("UPDATE komputer SET ip = '' WHERE ip <> '' AND terakhir < ?")->execute([time() - 90 * 86400]);
// Pengguna yang mematikan statistik tanpa meminta penghapusan: semua datanya dihapus 90 hari kemudian, termasuk
// catatan program yang hanya ada di komputer itu
$lewat = 'SELECT pemasang FROM komputer WHERE berhenti > 0 AND berhenti < ' . (time() - 90 * 86400);
$db->beginTransaction();
if ($db->query("SELECT COUNT(*) FROM ($lewat)")->fetchColumn() > 0) {
    $db->exec("DELETE FROM program WHERE tanpa_pc = 0 AND sha IN (SELECT sha FROM terlihat WHERE pemasang IN ($lewat))
        AND NOT EXISTS (SELECT 1 FROM terlihat t WHERE t.sha = program.sha AND t.pemasang NOT IN ($lewat))");
    $db->exec("DELETE FROM terlihat WHERE pemasang IN ($lewat)");
    $db->exec("DELETE FROM komputer WHERE pemasang IN ($lewat)");
}
$db->commit();
// Begitu juga catatan program yang tidak dimiliki komputer mana pun lagi: dihapus 90 hari setelah persetujuan dicabut
$db->prepare('DELETE FROM program WHERE tanpa_pc > 0 AND tanpa_pc < ? AND NOT EXISTS (SELECT 1 FROM terlihat t WHERE t.sha = program.sha)')->execute([time() - 90 * 86400]);

$maks = max(1, min(5000, (int) ($argv[1] ?? 100)));
$s = $db->prepare("SELECT sha, nama FROM program WHERE dicek = 0 OR (hasil = 'tak-dikenal' AND dicek < ?) ORDER BY dicek, pertama LIMIT $maks");
$s->execute([time() - 7 * 86400]);
$simpan = $db->prepare('UPDATE program SET hasil = ?, rincian = ?, dicek = ? WHERE sha = ?');
$hitung = $db->prepare('SELECT COUNT(*) FROM terlihat WHERE sha = ?');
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
    if ($hasil[0] === 'berbahaya' || $hasil[0] === 'mencurigakan') {
        echo "[{$hasil[0]}] {$r['nama']} {$r['sha']} {$hasil[1]}\n";
        $hitung->execute([$r['sha']]);
        $terlihat = (int) $hitung->fetchColumn();
        $hitung->closeCursor(); // bila dibiarkan terbuka, UPDATE berikutnya bisa gagal "database is locked"
        $temuan[] = ($hasil[0] === 'berbahaya' ? '🔴 Berbahaya' : '🟠 Mencurigakan') . ': ' . mb_substr($r['nama'], 0, 80) . "\n"
            . mb_substr($hasil[1], 0, 120) . "\nTerlihat di " . $terlihat . ' komputer (' . buronan_os($db, 'sha = ?', [$r['sha']]) . ")\n{$r['sha']}";
    }
}
foreach ($n as $h => $x) echo "$h: $x\n";
if (!$n) echo "Tidak ada hash yang perlu dicek.\n";
if (!kabarkan()) exit(1);
