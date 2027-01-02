# Keputusan teknis

Satu catatan per keputusan (ADR). Nomornya permanen karena dirujuk dari kode dan file Compose. Jika keputusan berubah, tambahkan catatan baru dan tandai yang lama **Digantikan oleh ADR-NNN**.

## ADR-001. Aplikasi kecil tersendiri

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** pilihannya pesan Telegram saja, dashboard Grafana, atau aplikasi web kecil. Pesan saja tidak memberi gambaran menyeluruh. Grafana sudah terpasang, tetapi tetap butuh collector dan kurang cocok untuk daftar release dan pull request.

**Keputusan:** membuat aplikasi web kecil yang juga mengirim pesan Telegram.

**Konsekuensi:** halamannya sesuai dengan pertanyaan dan bisa ditampilkan di portofolio. Ada satu aplikasi tambahan yang harus dirawat, jadi hal yang sudah dikerjakan GitHub, Grafana, atau uptime-monitor tidak dimasukkan.

**Bukti:** `425b29f`.

## ADR-002. Go, htmx, dan SQLite dalam satu container

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** data berubah tiap beberapa menit dan hampir tidak ada input. Proyek `access-gate` sudah memakai stack ini dengan login dan one-time code.

**Keputusan:** satu binary Go dengan halaman server-rendered, htmx, dan driver `modernc.org/sqlite` (pure Go).

**Konsekuensi:** memori kecil, tanpa build frontend terpisah, dan kode login bisa dipakai lagi. Layar yang sangat interaktif akan lebih sulit ditambahkan.

**Bukti:** `go.mod`, `Dockerfile`.

## ADR-003. Read-only

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** tombol rerun, deploy, dan rollback menghemat satu klik, tetapi aplikasi jadi memegang izin mengubah production.

**Keputusan:** versi pertama tidak punya aksi. Masalah menaut ke GitHub.

**Konsekuensi:** session atau token yang dicuri tidak bisa mengubah apa pun. Menindaklanjuti masalah butuh satu langkah lagi.

**Bukti:** `internal/web/web.go`, `internal/github/client.go` (hanya `GET`).

## ADR-004. Server melaporkan keadaannya sendiri

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** Shipwatch perlu commit yang benar-benar dijalankan production.

**Pilihan:**

- **GitHub deployments.** Pada 24 Desember 2026, sebuah run `lrc-translate` hanya membaca status staging, tetapi GitHub tetap mencatat deployment staging (menurut catatan lama). Rollback juga berjalan dari `main`, sehingga entrinya membawa commit `main`, bukan commit yang dipulihkan.
- **Catatan deployment di `platform-infra`.** Benar, tetapi datang beberapa menit kemudian lewat pull request dan tidak memberi tahu apakah staging berjalan.
- **`active.json` di server.** Ditulis deployment runtime setelah memverifikasi release.

**Keputusan:** exporter kecil di server menulis file status dari `active.json` dan Docker. Shipwatch membacanya lewat mount read-only.

**Konsekuensi:** state tetap benar setelah rollback dan mencakup staging. Perlu perubahan di `platform-infra`, dan Shipwatch harus berjalan di server yang sama. Memberi container akses Docker socket ditolak karena setara akses root.

**Bukti:** `internal/sync/status.go`, `compose.production.yaml`.

## ADR-005. Webhook hanya memicu refresh

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** aplikasi sebaiknya terbarui hampir seketika, repository lain boleh tertinggal. Delivery bisa hilang, berulang, atau tidak berurutan.

**Keputusan:** polling semua repository tiap 2 menit. Lima aplikasi juga mengirim webhook yang hanya berarti "refresh repository ini sekarang".

**Konsekuensi:** hanya ada satu jalur data, dan webhook yang terlewat hanya membuang waktu. Tiap webhook memakan request API, sehingga refresh digabung.

**Bukti:** `7520040`, `internal/web/webhook.go`, `internal/sync/loop.go`.

## ADR-006. Database bisa dibangun ulang

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** deployment runtime menolak promotion jika schema SQLite staging dan production berbeda, dan production harus mempertahankan schema-nya selama release. Tiap perubahan schema akan butuh kerja manual operator.

**Keputusan:** database diperlakukan sebagai cache. Aplikasi didaftarkan dengan adapter `stateless`, dan versi schema menjadi bagian nama file.

**Konsekuensi:** release dan rollback tidak menunggu migrasi karena tiap versi membuka filenya sendiri. Runtime tidak membuat backup database, jadi tidak boleh ada data penting yang hanya ada di sana. Setelah perubahan schema, pemuatan pertama lebih lama.

**Bukti:** `internal/store/store.go`.

## ADR-007. Halaman publik tanpa jejak private

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** halaman ini juga bagian portofolio, tetapi sebagian repository yang dipantau private dan alerts menggambarkan kelemahan yang masih terbuka.

**Keputusan:** pengunjung melihat repository publik secara penuh, ditambah satu total per severity alert dan satu angka staging yang berjalan, hanya dari repository publik. Request ke repository private dijawab `404`, sama seperti nama yang tidak dikenal.

**Konsekuensi:** satu halaman melayani dua audiens. Tiap query harus tahu siapa yang bertanya dan itu butuh tes sendiri. Total tetap memberi tahu bahwa ada alert terbuka, dan pemilik menerimanya.

**Bukti:** `445a343`, `internal/store/store.go`, `internal/web/web_test.go`.

## ADR-008. Runtime image Alpine

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** `access-gate` memakai distroless. Shared container workflow menjalankan `id -u` di dalam container, dan deployment runtime mewajibkan Docker health check.

**Keputusan:** Alpine dengan non-root user.

**Konsekuensi:** pipeline bersama berjalan tanpa perubahan. Image punya lebih banyak package yang bisa terkena CVE, sehingga `apk upgrade` dijalankan setelah file aplikasi disalin.

**Bukti:** `96df899`, `64d0c2c`, `Dockerfile`.

## ADR-009. Fine-grained personal access token

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** GitHub App punya token berumur pendek dan webhook sendiri, tetapi butuh private key dan setup lebih banyak. Pemiliknya satu dan daftar repository tetap (saat itu sepuluh, kini sebelas).

**Keputusan:** fine-grained token dengan izin read-only untuk repository yang dipantau. Webhook dibuat sekali per aplikasi oleh pemilik.

**Konsekuensi:** setup sederhana. Token kedaluwarsa dan harus diperbarui manual, dan repository baru harus ditambahkan. Pindah ke GitHub App jika salah satunya menjadi beban.

**Bukti:** `serve.go`, `main.go`.

## ADR-010. CSS tulis tangan tanpa build step

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** `access-gate` membuat CSS dengan Tailwind, yang butuh Node.js dan file output yang di-commit. Shipwatch hanya punya sedikit template.

**Keputusan:** satu file CSS biasa yang di-embed. Tidak ada Node.js di build.

**Konsekuensi:** satu toolchain, tanpa file hasil generate yang harus disinkronkan, dan image lebih kecil untuk discan. Pemakaian ulang style lewat nama class dijaga manual.

**Bukti:** `445a343`, `internal/web/static/app.css`.

## ADR-011. Satu dokumen per repository di cache

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** rencana awal memakai satu tabel per jenis data. Semuanya kecuali run dibaca dan diganti per repository, tidak pernah di-query lintas repository.

**Keputusan:** run, cache ETag, outbox, dan nilai kecil punya tabel sendiri. Data lain sebuah repository disimpan sebagai satu dokumen JSON di `repositories`, di sebelah kolom visibilitas.

**Konsekuensi:** SQL jauh lebih sedikit dan filter visibilitas ada di satu tempat. Query lintas alerts atau pull request dilakukan di Go.

**Bukti:** `445a343`, `internal/store/store.go`.

## ADR-012. Subnet kecil dan tetap untuk project Compose

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** default address pool Docker di server sudah habis, sehingga Compose tidak bisa membuat network. Memperlebar pool butuh restart daemon yang menghentikan semua container di host.

**Keputusan:** staging dan production memakai subnet `/28` tetap yang berbeda, ditulis di `compose.staging.yaml` dan `compose.production.yaml`. Di production, hanya gateway subnet itu yang dijadikan trusted proxy.

**Konsekuensi:** container lain tidak tersentuh, dan alamat yang boleh mengisi IP client tetap sama antar release. Project baru di host itu harus memilih range sendiri.

**Bukti:** `18e4f9a`.

## ADR-013. Rambu jalan bertema charcoal

- Tanggal: 2026-12-24
- Status: Diterima

**Konteks:** pemilik membandingkan tiga arah: rambu jalan, papan keberangkatan, dan dashboard putih yang umum. Rambu jalan dibuat lebih dulu dengan hijau rambu penunjuk, lalu pemilik membandingkan empat warna tema.

**Keputusan:** arah rambu jalan dengan tema charcoal. Hijau berarti sehat dan tidak yang lain. Rinciannya di [DESIGN.md](../DESIGN.md).

**Konsekuensi:** warna state menonjol di bingkai netral. Font Overpass di-embed di binary, sekitar 120 KB.

**Bukti:** `35a2310`, `internal/web/static/`.
