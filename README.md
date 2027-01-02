# Shipwatch

Dashboard read-only yang menunjukkan apa yang berjalan di production, apakah sudah tertinggal dari `main`, dan apa yang menghalangi release berikutnya. Dibuat untuk pemilik yang mengurus semua repository sendirian, dengan halaman publik untuk pengunjung.

Berjalan di [shipwatch.nexlabs.cloud](https://shipwatch.nexlabs.cloud).

![Halaman Overview: tiap aplikasi dengan rutenya dari main ke production](docs/assets/overview.png)

<img src="docs/assets/overview-phone.png" alt="Halaman Overview di ponsel dengan dark mode" width="320">

## Latar belakang

Sebuah release bisa lolos staging tetapi tidak pernah sampai production, tanpa ada yang memberi tahu. GitHub menampilkan run, Grafana menampilkan server, dan uptime monitor menampilkan apakah situs menjawab. Tidak satu pun membandingkan commit di `main` dengan commit di production.

## Fitur utama

- Versi production tiap aplikasi, dibandingkan dengan `main`
- Pipeline yang sedang berjalan atau gagal, sampai job dan step yang gagal
- Pull request terbuka beserta statusnya, misalnya ready, failing, behind, atau conflict
- Untuk pemilik: Dependabot alerts dan staging yang sedang berjalan
- Versi `platform-workflows` yang dipakai tiap repository
- Durasi pipeline dan failure rate selama 90 hari
- Notifikasi Telegram, dengan perintah `/status`, `/prs`, dan `/alerts` untuk pemilik

Pengunjung hanya melihat repository publik. Repository private dan detail keamanan memerlukan login.

## Tech stack

| Bagian | Teknologi |
|---|---|
| Aplikasi | Go (versi di `go.mod`) |
| Halaman | `html/template`, htmx, CSS tulis tangan tanpa build step |
| Penyimpanan | SQLite (`modernc.org/sqlite`, tanpa CGO) |
| Rilis | Satu container, GitHub Actions dengan `platform-workflows` |

## Cara kerja

```mermaid
flowchart LR
    GH[GitHub API dan webhooks] --> S[Sync]
    EX[status.json dari server] --> S
    S --> DB[(SQLite)]
    DB --> R[Aturan release]
    R --> W[Halaman web]
    R --> T[Telegram]
```

Penjelasan lengkap ada di [arsitektur](docs/ARCHITECTURE.md).

## Memulai

### Prasyarat

- Go sesuai versi di `go.mod`
- Token GitHub read-only untuk memuat data asli ([izin yang dibutuhkan](docs/OPERATIONS.md#token-github))

### Instalasi

```sh
git clone https://github.com/Rizz404/shipwatch.git
cd shipwatch
go mod download
```

### Menjalankan

Aplikasi membaca environment variable dan tidak memuat file `.env` sendiri. Daftarnya ada di [.env.example](.env.example).

```sh
SHIPWATCH_GITHUB_TOKEN=... go run . serve
```

```powershell
$env:SHIPWATCH_GITHUB_TOKEN = "..."
go run . serve
```

Server mendengarkan di `127.0.0.1:8080`. Tanpa token, aplikasi tetap menyala dan menampilkan bahwa tidak ada sumber data. Login mati sampai `SHIPWATCH_ADMIN_HASH` dan `SHIPWATCH_TOTP_SECRET` diisi.

| Perintah | Kegunaan |
|---|---|
| `go run . serve` | Menjalankan web server dan sync |
| `go run . status` | Memuat sekali lalu mencetak release state |
| `go run . hash` | Membuat password hash dari stdin (minimal 12 karakter) |
| `go run . totp` | Membuat secret one-time code |

Daftar repository yang dipantau ditulis di `internal/sync/config.go` beserta nama akun GitHub, sehingga pemakaian untuk akun lain perlu mengubah kode.

## Pengujian

```sh
go test ./...
```

Tes tidak menghubungi GitHub atau Telegram. Server tes lokal menjawab dengan data rekaan. Cakupannya: aturan release, GitHub client (`304`, pagination, rate limit, error), sync dan file status, signature webhook, privasi halaman publik, notifikasi, login, dan history. Data tes tidak boleh berisi nama atau isi dari repository private.

## Dokumentasi

| Dokumen | Dibaca saat |
|---|---|
| [PRODUCT.md](PRODUCT.md) | Ingin tahu pengguna, prinsip, dan gaya bahasa produk |
| [docs/PRD.md](docs/PRD.md) | Memeriksa persyaratan, release state, dan status fitur |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Memahami komponen dan alur data |
| [docs/DATABASE.md](docs/DATABASE.md) | Mengubah penyimpanan |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Ingin tahu alasan di balik desain |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | Merilis atau melakukan rollback |
| [docs/OPERATIONS.md](docs/OPERATIONS.md) | Mengatur konfigurasi dan menangani gangguan |
| [docs/CASE-STUDY.md](docs/CASE-STUDY.md) | Membaca cerita singkat proyek ini |
| [DESIGN.md](DESIGN.md) | Mengubah tampilan |
| [SECURITY.md](SECURITY.md) | Melaporkan celah keamanan |
| [CHANGELOG.md](CHANGELOG.md) | Melihat perubahan |

## Status

Aktif. Versi pertama sudah berjalan. Yang masih terbuka: masa pakai dua minggu dan pemeriksaan keberhasilannya, serta akses token ke repository `shipwatch` sendiri ([pemeriksaan terbuka](docs/PRD.md#pemeriksaan-terbuka)). Antarmuka hanya tersedia dalam bahasa Inggris.

Font Overpass berlisensi [SIL Open Font License](internal/web/static/fonts/OFL-overpass.txt).
