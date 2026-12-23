<?php
/** Admin: database virus HanyaJasa Antivirus. Sumber: repo HanyaJasa_Antivirus, dipasang server/pasang.sh. */
require dirname(__DIR__) . '/includes/bootstrap.php';
require __DIR__ . '/partials/layout.php';
$inti = getenv('HJ_ANTIVIRUS_INTI') ?: '/usr/local/lib/hanyajasa-antivirus';
require $inti . '/buronan_inti.php';
require $inti . '/tanda_inti.php';
require_login();
$self = url('admin/tanda.php');
$teks = function (string $k): string { $v = $_REQUEST[$k] ?? ''; return is_string($v) ? $v : ''; };
$ambil = function (string $t): string {
    if (!preg_match('/(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])/i', $t, $m)) throw new DomainException('Tidak ada SHA-256 (64 karakter 0-9 dan a-f) di teks itu.');
    return strtolower($m[0]);
};

$galat = '';
if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    csrf_check();
    try {
        $sha = $ambil($teks('sha'));
        if ($teks('op') === 'hapus') {
            tanda_hapus(buronan_db(), $sha);
            flash('ok', 'Dihapus. Aplikasi berhenti mendeteksinya setelah pembaruan berikutnya; berkas yang telanjur dikarantina bisa dipulihkan pengguna.');
        } elseif ($teks('op') === 'tambah') {
            if ($teks('yakin') !== '1') throw new DomainException('Centang dulu pernyataan bahwa berkasnya sudah diperiksa.');
            flash('ok', tanda_tambah(buronan_db(), $sha, $teks('nama'), $teks('vt'), $teks('tegas')));
        }
        redirect($self);
    } catch (DomainException $e) {
        flash('err', $e->getMessage());
        redirect($self . ($teks('op') === 'tambah' && isset($sha) ? '?' . http_build_query(['sha' => $sha, 'nama' => mb_substr($teks('nama'), 0, 80), 'vt' => $teks('vt')]) : ''));
    } catch (PDOException $e) {
        error_log('admin tanda: ' . $e->getMessage());
        flash('err', 'Basis data sedang sibuk. Coba lagi.');
        redirect($self);
    }
}

$daftar = [];
$sha = $nama = '';
$periksa = $info = $vtApi = null;
$peringatan = [];
$vt = isset(TANDA_VT[$teks('vt')]) ? $teks('vt') : '';
try {
    $db = buronan_db();
    $daftar = tanda_daftar($db);
    if ($teks('sha') !== '') {
        $sha = $ambil($teks('sha'));
        $s = $db->prepare('SELECT nama, ukuran, tingkat, (SELECT COUNT(*) FROM terlihat t WHERE t.sha = program.sha) AS n FROM program WHERE sha = ?');
        $s->execute([$sha]);
        $info = $s->fetch() ?: null;
        $periksa = tanda_periksa($sha);
        $nama = $teks('nama') !== '' ? tanda_nama($teks('nama')) : $periksa['nama'];
        if ($periksa['putusan'] !== 'sah') {
            $vtApi = tanda_vt($sha);
            $peringatan = tanda_peringatan($db, $sha, $periksa['putusan'], $vtApi ?? ($vt ?: null));
        }
    }
} catch (DomainException $e) {
    $galat = $e->getMessage();
} catch (Throwable $e) {
    error_log('admin tanda: ' . $e->getMessage());
    $galat = 'Database sedang tidak bisa dibaca.';
}
admin_header('Database Virus', 'tanda');
?>
<style>
.br-kartu { padding: 14px 20px; border-top: 1px solid var(--border); display: flex; flex-wrap: wrap; gap: 10px; justify-content: space-between; align-items: center; }
.br-kartu > div { flex: 1 1 260px; min-width: 0; }
.br-kecil { font-size: .8rem; color: var(--muted); overflow-wrap: anywhere; }
.br-form textarea, .br-form input[type=text], .br-form select { width: 100%; padding: 10px 12px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); color: var(--text); font: inherit; font-size: 16px; }
</style>
<?php if ($galat): ?><div class="alert err"><?= e($galat) ?></div><?php endif; ?>

<?php if (!$periksa): ?>
<form class="panel form br-form" method="get" style="margin-bottom:18px;max-width:none">
  <h2>Tambah virus</h2>
  <label>SHA-256<textarea name="sha" rows="3" required maxlength="2000" autocapitalize="off" spellcheck="false" placeholder="Tempel hash, tautan VirusTotal, atau pesan yang berisi hash"><?= e($sha) ?></textarea></label>
  <p style="margin:0"><button class="btn btn-primary" type="submit">Periksa dulu</button></p>
  <p class="br-kecil" style="margin:0">Belum ada yang berubah pada langkah ini. Hash dicari dulu di MalwareBazaar, daftar berkas sah CIRCL, dan statistik pengguna.</p>
</form>
<?php else: ?>
<div class="panel form br-form" style="margin-bottom:18px;max-width:none">
  <h2>Hasil pemeriksaan</h2>
  <div class="br-kecil"><?= e($sha) ?></div>
  <div class="alert <?= $periksa['putusan'] === 'berbahaya' ? 'ok' : 'err' ?>" style="margin:0"><?= e($periksa['ket']) ?></div>
  <p style="margin:0"><?= $info ? 'Di statistik: <b>' . e($info['nama']) . '</b>, ' . (int) $info['n'] . ' komputer (' . e(buronan_os($db, 'sha = ?', [$sha])) . '), dinilai ' . e($info['tingkat']) . ' oleh aplikasi.' : 'Belum pernah terlihat di statistik pengguna.' ?>
    <a href="https://www.virustotal.com/gui/file/<?= e($sha) ?>" target="_blank" rel="noopener noreferrer" style="color:var(--primary)">Lihat di VirusTotal</a></p>
  <?php if ($peringatan): ?><div class="alert err" style="margin:0"><b>Kemungkinan program sah</b><ul style="margin:6px 0 0;padding-left:20px"><?php foreach ($peringatan as $x): ?><li><?= e($x) ?></li><?php endforeach; ?></ul></div><?php endif; ?>
  <?php if ($periksa['putusan'] !== 'sah'): ?>
  <form method="post" style="display:grid;gap:14px"><?= csrf_field() ?><input type="hidden" name="op" value="tambah"><input type="hidden" name="sha" value="<?= e($sha) ?>">
    <label>Nama ancaman<input type="text" name="nama" required minlength="3" maxlength="80" value="<?= e($nama) ?>" placeholder="mis. Trojan.AgentTesla"></label>
    <?php if ($vtApi !== null): ?><p style="margin:0">VirusTotal: <b><?= e(TANDA_VT[$vtApi]) ?></b></p>
    <?php elseif ($periksa['putusan'] !== 'berbahaya'): ?>
    <label>Berapa mesin VirusTotal yang mendeteksinya? Buka tautan di atas, lalu pilih.<select name="vt" required><option value="">Pilih hasil VirusTotal</option><?php foreach (TANDA_VT as $k => $v): ?><option value="<?= e($k) ?>"<?= $vt === $k ? ' selected' : '' ?>><?= e($v) ?></option><?php endforeach; ?></select></label>
    <?php endif; ?>
    <?php if ($peringatan || $vtApi === null && $periksa['putusan'] !== 'berbahaya'): ?>
    <label>Ketik <?= e(TANDA_TEGAS) ?><?= $peringatan ? '' : ' (hanya bila VirusTotal di bawah 5 mesin atau berkasnya tidak ada di sana)' ?><input type="text" name="tegas" maxlength="30" autocomplete="off"<?= $peringatan ? ' required' : '' ?>></label>
    <?php endif; ?>
    <label style="display:flex;gap:8px;align-items:flex-start"><input type="checkbox" name="yakin" value="1" required style="margin-top:4px"> <span>Saya sudah memeriksa berkas ini dan yakin berbahaya. Program dengan hash ini akan <b>dimatikan dan dikarantina otomatis di komputer semua pengguna</b>; pekerjaan yang belum disimpan di program itu hilang.</span></label>
    <p style="margin:0"><button class="btn btn-primary" type="submit">Masukkan ke database virus</button> <a class="btn" href="<?= e($self) ?>">Batal</a></p>
  </form>
  <?php else: ?><p style="margin:0"><a class="btn" href="<?= e($self) ?>">Kembali</a></p><?php endif; ?>
</div>
<?php endif; ?>

<div class="panel">
  <div class="panel-head"><h2>Ditambahkan lewat halaman ini (<?= count($daftar) ?>)</h2></div>
  <?php foreach ($daftar as $r): ?>
    <div class="br-kartu"><div><b><?= e($r['nama']) ?></b><div class="br-kecil"><?= e($r['sha']) ?><br>Ditambahkan <?= e(tgl(date('Y-m-d H:i:s', (int) $r['dibuat']), true)) ?></div></div>
      <form method="post" data-confirm="Hapus dari database virus? Aplikasi berhenti mendeteksinya setelah pembaruan berikutnya."><?= csrf_field() ?><input type="hidden" name="op" value="hapus"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>"><button class="btn btn-danger" type="submit">Hapus</button></form>
    </div>
  <?php endforeach; ?>
  <?php if (!$daftar): ?><div class="br-kartu muted">Belum ada.</div><?php endif; ?>
</div>
<p class="muted small" style="margin-top:12px">Berlaku langsung: pengguna menerimanya saat menekan <b>Perbarui</b>. Tanpa menekan apa pun, v0.6.0 mengambilnya dalam sekitar 30 menit; versi lama tiap 24 jam.</p>
<?php admin_footer(); ?>
