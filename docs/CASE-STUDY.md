# Studi kasus: Shipwatch

## Ringkasan

Dashboard read-only yang membandingkan commit di `main` dengan yang berjalan di production, menampilkan penyebab release berikutnya terhalang, dan mengirim notifikasi Telegram. Dibangun dengan Go, htmx, dan SQLite dalam satu container.

## Latar belakang

Satu release `lrc-translate` lolos staging tetapi tidak sampai production, dan baru ketahuan keesokan harinya. Informasinya tersebar di GitHub dan server, tanpa ada yang menggabungkannya.

## Peranku

Solo developer.

## Tantangan dan solusi

### Mengetahui apa yang benar-benar berjalan di production

**Masalah:** daftar deployment GitHub tidak bisa dipercaya untuk aplikasi di server. Workflow yang hanya membaca status juga membuat entri, dan entri rollback membawa commit `main`.

**Solusi:** server melaporkan sendiri lewat `status.json` yang dibaca melalui mount read-only, tanpa Docker socket. Data yang terlalu tua membuat state menjadi Unknown.

**Hasil:** state Rolled back dan Held bisa dibedakan, dan data lama tidak pernah tampil sebagai sehat.

**Bukti:** `58e93f5`, `internal/sync/status.go`, `internal/release/release_test.go`, [ADR-004](DECISIONS.md#adr-004-server-melaporkan-keadaannya-sendiri).

### Commit yang memang tidak perlu dirilis

**Masalah:** perubahan yang tidak memengaruhi aplikasi di-merge tanpa delivery, padahal aturan awal hanya menganggap sehat jika production menjalankan `main`.

**Solusi:** sync memeriksa job run release dan menandai run sukses yang job `Delivery`-nya di-skip. Rollback dan Held tetap didahulukan.

**Hasil:** commit seperti itu tampil Up to date dengan penjelasan, dan tidak masuk statistik durasi atau kegagalan.

**Bukti:** `4f40844`, `internal/sync/sync_test.go`, `internal/web/history_test.go`.

### Satu halaman untuk pemilik dan publik

**Masalah:** halaman publik tidak boleh membocorkan repository private, termasuk lewat total, urutan, atau pesan error.

**Solusi:** setiap pembacaan database wajib menyebut viewer, filternya ada di layer database, dan visibilitas yang tidak pasti dianggap private.

**Hasil:** repository private dijawab `404` seperti nama yang tidak dikenal. Tes meminta halaman publik dengan repository private di data.

**Bukti:** `445a343`, `internal/store/store.go`, `internal/web/web_test.go`.

## Hasil

Versi pertama berjalan di [shipwatch.nexlabs.cloud](https://shipwatch.nexlabs.cloud) dengan halaman status, history 90 hari, dan notifikasi. Apakah notifikasinya cukup akurat dan berguna belum dinilai.

## Langkah berikutnya

Memakainya selama dua minggu, memeriksa [kriteria keberhasilan](PRD.md#kriteria-keberhasilan), dan menutup [pemeriksaan terbuka](PRD.md#pemeriksaan-terbuka).
