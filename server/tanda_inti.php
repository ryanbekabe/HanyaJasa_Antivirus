<?php
/**
 * Database virus yang ditambahkan lewat halaman admin (tabel tanda). Disajikan api/tanda.php bersama tanda.txt rilis.
 * Setiap baris membuat programnya dimatikan (sejak v0.7.0) dan berkasnya dikarantina di komputer SEMUA pengguna, jadi
 * berkas yang dikenal sah ditolak dan yang meragukan harus ditegaskan dengan mengetik TANDA_TEGAS.
 * Perlu buronan_inti.php. PHP 7.4.
 */
declare(strict_types=1);

const TANDA_MAKS = 5000;
const TANDA_BANYAK = 3; // terlihat di sekian komputer = kemungkinan program yang umum dipakai
// Berkas Windows versi terbaru sering belum dikenal CIRCL, jadi namanya ikut diperiksa. Malware juga suka meniru nama ini.
const TANDA_WINDOWS = '/^(lsass|lsaiso|csrss|smss|wininit|winlogon|services|svchost|explorer|dwm|dllhost|conhost|sihost|taskhostw|taskmgr|ctfmon|fontdrvhost|runtimebroker|logonui|userinit|spoolsv|searchindexer|searchhost|startmenuexperiencehost|shellexperiencehost|applicationframehost|textinputhost|systemsettings|securityhealth\w*|msmpeng|nissrv|mpdefendercoreservice|defendersessionhelper|audiodg|wudfhost|wmiprvse|rundll32|regsvr32|msiexec|cmd|powershell|pwsh|wscript|cscript|mshta|notepad|regedit|mmc|trustedinstaller|tiworker|ntoskrnl|backgroundtaskhost|smartscreen|openconsole|windowsterminal|msedge|msedgewebview2|onedrive)\.exe$/i';
const TANDA_TEGAS = 'TETAP MASUKKAN';
/** Hasil VirusTotal: dari API bila VIRUSTOTAL_KEY (wajib Premium) diisi, selain itu diisi admin setelah membuka situsnya. */
const TANDA_VT = ['banyak' => '5 mesin atau lebih', 'sedikit' => '1 sampai 4 mesin', 'nol' => '0 mesin (bersih)', 'tidak-ada' => 'Berkasnya tidak ada di VirusTotal'];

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

/** Kunci TANDA_VT dari API, atau null bila kuncinya tidak diisi atau VirusTotal tidak menjawab. */
function tanda_vt(string $sha): ?string
{
    $k = @parse_ini_string((string) @file_get_contents(getenv('HJ_PROGRAM_KONF') ?: '/etc/hanyajasa-notif/program.conf'), false, INI_SCANNER_RAW) ?: [];
    if (empty($k['VIRUSTOTAL_KEY'])) return null;
    [$kode, $j] = tanda_ambil((getenv('HJ_VT') ?: 'https://www.virustotal.com/api/v3/files/') . buronan_sha($sha), ['x-apikey: ' . $k['VIRUSTOTAL_KEY']]);
    if ($kode === 404) return 'tidak-ada';
    $m = $j['data']['attributes']['last_analysis_stats']['malicious'] ?? null;
    if ($kode !== 200 || !is_int($m)) return null;
    return $m >= 5 ? 'banyak' : ($m > 0 ? 'sedikit' : 'nol');
}

/** Alasan hash ini mungkin program sah. Kosong bila sudah tercatat sebagai malware atau tidak ada tanda bahaya. */
function tanda_peringatan(PDO $db, string $sha, string $putusan, ?string $vt): array
{
    $s = $db->prepare('SELECT nama, hasil, rincian, (SELECT COUNT(*) FROM terlihat t WHERE t.sha = program.sha) AS n FROM program WHERE sha = ?');
    $s->execute([$sha]);
    $p = $s->fetch();
    $s->closeCursor();
    $o = [];
    if ($p && $p['n'] >= TANDA_BANYAK) {
        $semua = (int) $db->query('SELECT COUNT(DISTINCT pemasang) FROM terlihat')->fetchColumn();
        $o[] = "Terlihat di {$p['n']} dari $semua komputer. Program yang dipakai banyak orang biasanya sah; bila ini salah, programnya mati di semua komputer itu.";
    }
    if ($putusan === 'berbahaya') return $o; // tetap diperingatkan bila banyak dipakai
    if ($p && in_array($p['hasil'], ['bersih', 'dikenal'], true)) $o[] = 'Pencocokan harian menilai berkas ini sah: ' . $p['rincian'] . '.';
    if ($p && preg_match(TANDA_WINDOWS, $p['nama'])) $o[] = "Namanya ({$p['nama']}) sama dengan program bawaan Windows. Berkas Windows versi terbaru sering belum dikenal CIRCL; pastikan ini bukan yang asli, sebab Windows pengguna bisa rusak.";
    if ($vt === 'nol') $o[] = 'Tidak satu pun mesin VirusTotal menganggapnya berbahaya.';
    if ($vt === 'sedikit') $o[] = 'Hanya 1 sampai 4 mesin VirusTotal yang mendeteksinya; ini sering salah deteksi.';
    if ($vt === 'tidak-ada') $o[] = 'VirusTotal belum pernah melihat berkas ini, jadi belum ada pembanding.';
    return $o;
}

function tanda_nama(string $s): string
{
    return mb_substr(trim((string) preg_replace('/[^A-Za-z0-9._-]+/', '.', $s), '.'), 0, 80);
}

function tanda_daftar(PDO $db): array
{
    return $db->query('SELECT * FROM tanda ORDER BY dibuat DESC')->fetchAll();
}

/** $vt = kunci TANDA_VT yang diisi admin (diabaikan bila API menjawab); $tegas = ketikan TANDA_TEGAS bila ada peringatan. */
function tanda_tambah(PDO $db, string $sha, string $nama, string $vt = '', string $tegas = ''): string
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
    $vt = tanda_vt($sha) ?? (isset(TANDA_VT[$vt]) ? $vt : null);
    if ($p['putusan'] !== 'berbahaya' && $vt === null) throw new DomainException('Buka VirusTotal lewat tautan di halaman ini, lalu pilih hasilnya.');
    $w = tanda_peringatan($db, $sha, $p['putusan'], $vt);
    if ($w && trim($tegas) !== TANDA_TEGAS) throw new DomainException('Belum dimasukkan. ' . implode(' ', $w) . ' Bila tetap yakin, ketik ' . TANDA_TEGAS . '.');
    $db->prepare('INSERT INTO tanda (sha, nama, dibuat) VALUES (?, ?, ?)')->execute([$sha, $nama, time()]);
    return "$nama masuk ke database virus. " . $p['ket'];
}

function tanda_hapus(PDO $db, string $sha): void
{
    $s = $db->prepare('DELETE FROM tanda WHERE sha = ?');
    $s->execute([buronan_sha($sha)]);
    if (!$s->rowCount()) throw new DomainException('Hash itu tidak ada di database.');
}
