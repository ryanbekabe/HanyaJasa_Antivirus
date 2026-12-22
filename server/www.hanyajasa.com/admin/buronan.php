<?php
/** Admin: daftar buronan sampel HanyaJasa Antivirus. Sumber: repo HanyaJasa_Antivirus, dipasang server/pasang.sh. */
require dirname(__DIR__) . '/includes/bootstrap.php';
require __DIR__ . '/partials/layout.php';
require (getenv('HJ_ANTIVIRUS_INTI') ?: '/usr/local/lib/hanyajasa-antivirus') . '/buronan_inti.php';
require_login();
$self = url('admin/buronan.php');

if ($_SERVER['REQUEST_METHOD'] === 'POST') {
    csrf_check();
    $teks = is_string($_POST['sha'] ?? null) ? $_POST['sha'] : '';
    $catatan = is_string($_POST['catatan'] ?? null) ? $_POST['catatan'] : '';
    try {
        // Boleh menempel pesan Telegram atau tautan VirusTotal: hash-nya diambil sendiri
        if (!preg_match('/(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])/i', $teks, $m)) throw new DomainException('Tidak ada SHA-256 (64 karakter 0-9 dan a-f) di teks itu.');
        if (($_POST['op'] ?? '') === 'hapus') {
            buronan_hapus(buronan_db(), $m[0]);
            flash('ok', 'Dihapus dari daftar.');
        } elseif (($_POST['op'] ?? '') === 'tambah') {
            flash('ok', buronan_tambah(buronan_db(), $m[0], $catatan));
        }
    } catch (DomainException $e) {
        flash('err', $e->getMessage());
    } catch (PDOException $e) {
        error_log('admin buronan: ' . $e->getMessage());
        flash('err', 'Basis data sedang sibuk. Coba lagi.');
    }
    redirect($self);
}

$galat = $marak = '';
$virus = [];
$daftar = $temuan = [];
try {
    $db = buronan_db();
    $daftar = buronan_daftar($db);
    $virus = $db->query('SELECT sha, nama FROM tanda')->fetchAll(PDO::FETCH_KEY_PAIR);
    $temuan = $db->query("SELECT sha, nama, ukuran, hasil, rincian, tingkat, (SELECT COUNT(*) FROM terlihat t WHERE t.sha = program.sha) AS n FROM program
        WHERE (hasil IN ('berbahaya', 'mencurigakan') OR (hasil IN ('', 'tak-dikenal') AND tingkat IN ('Berbahaya', 'Mencurigakan')))
          AND sha NOT IN (SELECT sha FROM buronan) AND sha NOT IN (SELECT sha FROM tanda) ORDER BY n DESC, pertama DESC LIMIT 30")->fetchAll();
    foreach ($temuan as $i => $r) $temuan[$i]['os'] = buronan_os($db, 'sha = ?', [$r['sha']]);
    $marak = buronan_os($db, "hasil IN ('berbahaya', 'mencurigakan')");
} catch (Throwable $e) {
    error_log('admin buronan: ' . $e->getMessage());
    $galat = 'Daftar buronan sedang tidak bisa dibaca.';
}
$waktu = function ($t) { return tgl(date('Y-m-d H:i:s', (int) $t), true); };
admin_header('Buronan Antivirus', 'buronan');
?>
<style>
.br-kartu { padding: 14px 20px; border-top: 1px solid var(--border); display: flex; flex-wrap: wrap; gap: 10px; justify-content: space-between; align-items: center; }
.br-kartu > div { flex: 1 1 260px; min-width: 0; }
.br-kecil { font-size: .8rem; color: var(--muted); overflow-wrap: anywhere; }
.br-form textarea, .br-form input[type=text] { width: 100%; padding: 10px 12px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); color: var(--text); font: inherit; font-size: 16px; }
</style>
<?php if ($galat): ?><div class="alert err"><?= e($galat) ?></div><?php endif; ?>

<form class="panel form br-form" method="post" style="margin-bottom:18px;max-width:none">
  <?= csrf_field() ?><input type="hidden" name="op" value="tambah">
  <h2>Minta sampel</h2>
  <label>SHA-256<textarea name="sha" rows="3" required maxlength="5000" autocapitalize="off" spellcheck="false" placeholder="Tempel hash, tautan VirusTotal, atau pesan Telegram yang berisi hash"></textarea></label>
  <label>Catatan (boleh kosong)<input type="text" name="catatan" maxlength="160" placeholder="mis. laporan pelanggan, diduga trojan"></label>
  <p style="margin:0"><button class="btn btn-primary" type="submit">Tambah ke buronan</button></p>
  <p class="br-kecil" style="margin:0">Bila teks berisi beberapa hash, hanya yang pertama diambil. Pengguna ditanya dulu sebelum berkasnya dikirim, kecuali yang memilih kirim otomatis. Sampel tiba di grup Telegram.</p>
</form>

<div class="panel" style="margin-bottom:18px">
  <div class="panel-head"><h2>Daftar buronan</h2></div>
  <?php foreach ($daftar as $r): $selesai = $r['terkirim'] > 0; $kendala = buronan_kendala($r['ukuran']); ?>
    <div class="br-kartu"><div>
      <b><?= e($r['catatan'] ?: '(tanpa catatan)') ?></b> · <?= $selesai ? '<span style="color:var(--ok)">selesai, ' . (int) $r['terkirim'] . ' sampel</span>' : ($kendala ? '<b>tidak bisa dikirim:</b> ' . e($kendala) : 'dicari') ?>
      <div class="br-kecil"><?= e($r['sha']) ?><br>Ditambahkan <?= e($waktu($r['dibuat'])) ?><?= $selesai ? ' · sampel terakhir ' . e($waktu($r['terakhir'])) : '' ?></div></div>
      <?php if (isset($virus[$r['sha']])): ?><span class="br-kecil">Di database virus: <?= e($virus[$r['sha']]) ?></span>
      <?php elseif ($selesai): ?><a class="btn" href="<?= e(url('admin/tanda.php') . '?sha=' . $r['sha']) ?>">Masukkan ke database virus</a><?php endif; ?>
      <form method="post" data-confirm="<?= $selesai ? 'Hapus riwayat ini? Hash-nya bisa dicari lagi setelahnya.' : 'Berhenti mencari berkas ini?' ?>"><?= csrf_field() ?><input type="hidden" name="op" value="hapus"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>"><button class="btn btn-danger" type="submit">Hapus</button></form>
    </div>
  <?php endforeach; ?>
  <?php if (!$daftar): ?><div class="br-kartu muted">Belum ada buronan.</div><?php endif; ?>
</div>

<div class="panel">
  <div class="panel-head"><h2>Temuan dari statistik pengguna</h2></div>
  <div class="br-kartu"><div><b>Komputer terdampak per OS</b><div class="br-kecil"><?= e($marak ?: 'Belum ada temuan berbahaya atau mencurigakan.') ?></div></div></div>
  <?php foreach ($temuan as $r): $besar = buronan_kendala($r['ukuran']) !== ''; ?>
    <div class="br-kartu"><div>
      <b><?= e($r['nama'] ?: '(tanpa nama)') ?></b> · <?= e(in_array($r['hasil'], ['berbahaya', 'mencurigakan'], true) ? $r['hasil'] . ': ' . $r['rincian'] : 'dinilai ' . $r['tingkat'] . ' oleh aplikasi') ?>
      <div class="br-kecil"><?= e($r['sha']) ?><br><?= (int) $r['n'] ?> komputer (<?= e($r['os']) ?>) · <?= number_format(ceil($r['ukuran'] / 1024), 0, ',', '.') ?> KB</div></div>
      <a class="btn" href="<?= e(url('admin/tanda.php') . '?sha=' . $r['sha']) ?>">Masukkan ke database virus</a>
      <?php if ($besar): ?><span class="br-kecil">Lebih dari 20 MB, tidak bisa diminta</span><?php else: ?>
      <form method="post"><?= csrf_field() ?><input type="hidden" name="op" value="tambah"><input type="hidden" name="sha" value="<?= e($r['sha']) ?>"><button class="btn" type="submit">Minta sampel</button></form><?php endif; ?>
    </div>
  <?php endforeach; ?>
  <?php if (!$temuan): ?><div class="br-kartu muted">Belum ada program mencurigakan di statistik.</div><?php endif; ?>
</div>
<?php admin_footer(); ?>
