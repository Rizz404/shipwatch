# Product Requirements Document

Persyaratan versi pertama dan statusnya. Pengguna dan prinsip produk ada di [PRODUCT.md](../PRODUCT.md).

## Status fitur

"Selesai" berarti kodenya ada di branch utama pada tanggal tersebut.

| ID | Fitur | Prioritas | Status | Selesai | Catatan |
|---|---|---|---|---|---|
| F1 | Pengumpulan data dan release state | Wajib | Selesai | 2026-12-24 | |
| F2 | Overview dan halaman repository | Wajib | Selesai | 2026-12-24 | |
| F3 | Pull requests | Wajib | Selesai | 2026-12-24 | |
| F4 | Alerts dan staging | Wajib | Selesai | 2026-12-24 | |
| F5 | Versi `platform-workflows` | Wajib | Selesai | 2026-12-24 | |
| F6 | History | Wajib | Selesai | 2026-12-24 | |
| F7 | Notifikasi dan bot Telegram | Wajib | Selesai | 2026-12-24 | |
| F8 | Login dan privasi | Wajib | Selesai | 2026-12-24 | |
| F9 | Deployment dan health check | Wajib | Selesai | 2026-12-24 | |
| F10 | Desain visual | Wajib | Selesai | 2026-12-24 | |
| F11 | Memantau Shipwatch sendiri | Wajib | Dikerjakan | | Kode sudah ada, akses token belum dikonfirmasi |
| F12 | Masa pakai dua minggu dan pemeriksaan keberhasilan | Wajib | Rencana | | |

## Masalah

Kejadian pada 23 dan 24 Desember 2026, menurut catatan awal proyek:

- `lrc-translate` #66 lolos staging tetapi tidak sampai production. Baru ketahuan keesokan harinya.
- Staging-nya tetap menyala sekitar tujuh jam.
- Pull request terhalang CVE baru di base image, bukan oleh perubahannya sendiri.
- Repository memakai versi `platform-workflows` yang berbeda-beda.

Setiap fakta terlihat di suatu tempat, tetapi tidak ada yang menggabungkannya atau mengirim pesan.

## Target pengguna

Pemilik yang mengurus semua repository sendirian, lalu pengunjung seperti recruiter atau developer lain. Rinciannya di [PRODUCT.md](../PRODUCT.md#users).

## Tujuan

Pemilik tahu ada release yang macet dalam 10 menit tanpa membuka apa pun, dan bisa melihat keadaan semua repository di satu halaman.

## Repository yang dipantau

Daftarnya ada di `internal/sync/config.go`: sebelas repository milik satu akun.

| Kelompok | Isi | Pembaruan |
|---|---|---|
| Aplikasi di server | `lrc-translate`, `portfolio-api`, `inventory-api`, `inventory-web` | Webhook |
| Aplikasi di Vercel | `my-own-portfolio` | Webhook |
| Aplikasi di server | `shipwatch` | Polling |
| Platform dan referensi CI | Lima repository, sebagian private | Polling |

Hanya aplikasi yang punya versi production. Yang lain menampilkan CI, pull request, alerts, dan versi workflow.

## Release states

Setiap aplikasi punya tepat satu state. `main` adalah commit terbaru di branch utama. Aturan diperiksa dari atas ke bawah dan yang pertama cocok menang (`internal/release/release.go`).

| State | Aturan | Perlu tindakan |
|---|---|---|
| **Unknown** | Versi `main` atau production tidak ada atau sumbernya out of date | Ya |
| **Up to date** | Production menjalankan `main`, atau commit terbaru tidak perlu release (lihat di bawah) | Tidak |
| **Releasing** | Run release atau promotion untuk `main` sedang antre atau berjalan | Tidak |
| **Rolled back** | Perubahan production terakhir yang berhasil adalah rollback | Ya |
| **Held** | Staging menjalankan `main`, production tidak | Ya |
| **Failed** | Run release untuk `main` selesai tanpa sukses | Ya |
| **Behind** | Tidak ada di atas | Ya |

Commit yang tidak memengaruhi aplikasi di-merge tanpa release: run CI di `main` sukses dengan job `Delivery` di-skip. State-nya **Up to date** dengan catatan, walaupun production tidak menjalankan `main`. Run itu bukan perubahan production, jadi **Rolled back** dan **Held** tetap didahulukan.

`lrc-translate` #66 akan berstatus **Held**. Aplikasi Vercel tidak punya staging, jadi `my-own-portfolio` tidak bisa Held atau Rolled back.

## Kebutuhan non-fungsional

| ID | Persyaratan | Keadaan |
|---|---|---|
| X1 | Perubahan muncul dalam 30 detik untuk repository ber-webhook dan 3 menit untuk yang lain | Jadwal di `internal/sync/loop.go`, waktu nyata belum diukur |
| X2 | Jika webhook berhenti, repository itu tetap diperbarui dalam 3 menit | Polling tiap 2 menit |
| X3 | Jika GitHub atau data server tidak tersedia, halaman tetap terbuka dan menampilkan data terakhir beserta umurnya | Ada tes |
| X4 | Memori di bawah 128 MB | Dibatasi `mem_limit: 128m`, pemakaian nyata belum diukur |
| X5 | Halaman berfungsi mulai lebar 360 px dan memenuhi WCAG 2.2 AA | Catatan lama menyatakan accessibility review selesai, hasilnya tidak disimpan |

## Di luar cakupan

- Deploy, rollback, merge, atau rerun dari halaman
- Menyimpan atau mencari log
- Metrik server dan uptime check
- Banyak user atau role
- Repository di luar daftar

## Kriteria keberhasilan

Setelah dua minggu dipakai:

- Tidak ada release held atau failed yang ditemukan secara kebetulan sebelum pesan datang.
- Tidak ada pesan yang salah, dan tidak ada yang dibisukan karena terlalu bising.

## Pemeriksaan terbuka

- Token GitHub di server mencakup repository `shipwatch` (menurut catatan 24 Desember 2026, belum).
- Masa pakai dua minggu dan kriteria keberhasilan di atas.
- `go run . status` cocok dengan GitHub untuk semua repository, dan pemuatan kedua sebagian besar menerima `304`.
- Versi production semua aplikasi server cocok dengan catatan deployment di server, dan mematikan exporter membuatnya Unknown dalam 6 menit.
- Release nyata muncul dalam 30 detik, restart tidak mengulang pesan, dan simulasi held mengirim tepat satu pesan di server.

## Keputusan yang masih terbuka

Ide berikut belum direncanakan dan baru dikerjakan jika ada alasan nyata: rerun dari halaman (bertentangan dengan prinsip read-only), GitHub App sebagai pengganti token, antarmuka bahasa Indonesia, ringkasan mingguan, serta biaya dan menit GitHub Actions.

Risiko yang perlu diingat: nama job di `platform-workflows` bisa berubah, termasuk `Delivery` yang dipakai untuk mengenali commit tanpa release. Proyek ini juga bisa tumbuh menjadi Grafana kedua. Bandingkan setiap ide dengan tabel di [PRODUCT.md](../PRODUCT.md#positioning).

## Detail fitur

### F1. Pengumpulan data dan release state

- **Masalah:** tidak ada yang membandingkan `main` dengan production.
- **Hasil:** sync dari GitHub, Vercel, dan `status.json`, aturan release sebagai fungsi murni, dan perintah `status`.
- **Batasan:** riwayat run hanya 90 hari.
- **Bukti:** `58e93f5`, `4f40844`, `internal/release/release_test.go`, `internal/sync/sync_test.go`.

### F2. Overview dan halaman repository

- **Masalah:** keadaan repository tersebar.
- **Hasil:**
  - O1: semua repository yang boleh dilihat ada di satu halaman, yang perlu tindakan di atas.
  - O2: tiap aplikasi menampilkan state, commit production, dan jumlah commit tertinggal.
  - O3: umur data tiap sumber tampil dan ditandai out of date sesuai [batasnya](ARCHITECTURE.md#kesegaran-data).
  - O4: state, run, dan pull request menaut ke GitHub.
  - P1: pipeline yang berjalan beserta job saat ini, dan run terbaru per repository.
  - P2: run yang gagal menampilkan nama job dan step.
- **Batasan:** job dan step hanya dimuat untuk 30 run terbaru.
- **Bukti:** `445a343`, `internal/web/view.go`, `internal/web/web_test.go`.

### F3. Pull requests

- **Masalah:** pull request yang terhalang baru terlihat jika dibuka satu per satu.
- **Hasil:**
  - Q1: tiap pull request punya satu status: draft, conflict, failing, running, behind, ready, blocked, atau unknown.
  - Q2: pull request Dependabot ditandai dan bisa difilter.
- **Batasan:** Vercel diperiksa lewat commit status, bukan checks API.
- **Bukti:** `445a343`, `internal/release/release.go` (`PullStatus`).

### F4. Alerts dan staging

- **Masalah:** celah yang terbuka dan staging yang lupa dimatikan tidak terlihat.
- **Hasil:**
  - S1: pemilik melihat alerts per severity dengan package, CVE atau GHSA, dan versi perbaikan.
  - S2: repository dengan alerts nonaktif dinyatakan demikian, bukan ditampilkan nol.
  - G1: pemilik melihat staging yang berjalan dan sejak kapan.
  - G2: staging yang berjalan lebih dari 90 menit ditandai.
  - G3: transaksi yang belum selesai ditandai karena menghalangi deployment.
- **Batasan:** staging hanya untuk aplikasi di server.
- **Bukti:** `445a343`, `internal/web/view.go`.

### F5. Versi `platform-workflows`

- **Masalah:** repository tertinggal versi tanpa disadari.
- **Hasil:** W1: versi yang dipakai tiap repository dan apakah ada tag lebih baru. W2: repository yang mencampur versi ditandai.
- **Batasan:** suffix pre-release tidak diurutkan, `v0.10.0-rc.1` dianggap `v0.10.0`.
- **Bukti:** `58e93f5`, `445a343`, `internal/sync/sync.go` (`pins`).

### F6. History

- **Masalah:** tren durasi dan kegagalan pipeline tidak terlihat.
- **Hasil:** H1: run `main` 90 hari disimpan dan riwayat dimuat saat pertama kali. H2: grafik mingguan median durasi dan failure rate. H3: tiap grafik punya padanan teks atau tabel.
- **Batasan:** failure rate adalah porsi run `main` selesai yang failure atau timeout. Run cancelled, skipped, dan yang sengaja tanpa delivery tidak dihitung. GitHub hanya memberi attempt terakhir, jadi run yang lolos setelah rerun dihitung sukses dan dicatat terpisah.
- **Bukti:** `35a2310`, `internal/web/history_test.go`.

### F7. Notifikasi dan bot Telegram

- **Masalah:** release yang macet tidak memberi tahu siapa pun.
- **Hasil:**

| ID | Perilaku |
|---|---|
| N1 | Release held atau failed yang bertahan 5 menit |
| N2 | CI `main` gagal di repository tanpa versi production |
| N3 | Alert HIGH atau CRITICAL baru |
| N4 | Production mulai menjalankan commit baru |
| N5 | Tiap kejadian dikirim sekali, juga setelah restart. Satu kegagalan tidak menghasilkan N1 dan N2 sekaligus |
| N6 | Tiap jenis bisa dimatikan lewat konfigurasi |
| N7 | Start pertama dengan database kosong tidak mengirim kejadian lama |
| N8 | Bot menjawab `/status`, `/prs`, dan `/alerts`, menyarankannya setelah `/`, dan hanya menjawab chat yang dikonfigurasi |

- **Batasan:** crash di antara kirim dan simpan bisa mengulang satu pesan.
- **Bukti:** `7520040`, `371f5bc`, `internal/notify/notify_test.go`.

### F8. Login dan privasi

- **Masalah:** halaman publik tidak boleh membocorkan repository private.
- **Hasil:**
  - A1: pengunjung hanya melihat repository publik, dan nama, jumlah, serta total di halaman tidak mengungkap yang private.
  - A2: pengunjung melihat total alerts per severity dan jumlah staging, hanya dari repository publik.
  - A3: pemilik masuk dengan password dan one-time code.
  - A4: tidak ada aksi yang mengubah GitHub atau server.
- **Batasan:** session disimpan di memori, sehingga restart mengeluarkan pemilik. A1 berlaku untuk halaman, bukan source code: repository ini publik dan `internal/sync/config.go` memuat nama repository yang dipantau.
- **Bukti:** `445a343`, `internal/store/store.go`, `internal/web/web_test.go`.

### F9. Deployment dan health check

- **Masalah:** dashboard harus dirilis seperti aplikasi lain dan bisa dipantau.
- **Hasil:** image, Compose staging dan production, rilis otomatis, `/healthz`, dan `/healthz/data`.
- **Batasan:** status exporter dan konfigurasi server berada di luar repository ini.
- **Bukti:** `96df899`, `18e4f9a`, `64d0c2c`, [DEPLOYMENT](DEPLOYMENT.md).

### F10. Desain visual

- **Masalah:** keadaan harus terbaca cepat di ponsel dan laptop.
- **Hasil:** rute release, tata letak ponsel dan laptop, dark mode, dan sistem desain di [DESIGN.md](../DESIGN.md).
- **Batasan:** lihat X5.
- **Bukti:** `35a2310`, `internal/web/static/app.css`, `internal/web/route_test.go`.

### F11. Memantau Shipwatch sendiri

- **Masalah:** dashboard juga bisa tertinggal dari `main`.
- **Hasil:** `shipwatch` ada di daftar target dan diperbarui lewat polling.
- **Batasan:** akses token ke repository ini belum dikonfirmasi. Gangguan Shipwatch sendiri diawasi uptime-monitor.
- **Bukti:** `0acf311`, `internal/sync/config.go`.

### F12. Masa pakai dan pemeriksaan keberhasilan

- **Masalah:** manfaat notifikasi belum terbukti.
- **Hasil:** selesai jika kedua [kriteria keberhasilan](#kriteria-keberhasilan) terpenuhi setelah dua minggu.
- **Batasan:** belum ada hasil yang dicatat.
- **Bukti:** tidak ada.
