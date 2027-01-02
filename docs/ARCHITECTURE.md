# Arsitektur

Cara bagian-bagiannya tersambung. Alasannya ada di [keputusan teknis](DECISIONS.md).

## Gambaran umum

```mermaid
flowchart LR
    GH[GitHub API] -- "polling" --> S[Sync]
    WH[GitHub webhooks] -- "refresh repository ini" --> S
    EX[Status exporter di server] -- "status.json, read-only" --> S
    S --> DB[(SQLite)]
    DB --> R[Aturan release]
    R --> W[Halaman web]
    R --> N[Telegram]
    W --> V[Pengunjung]
    W --> O[Pemilik]
```

Semua berjalan dalam satu proses Go, kecuali exporter: script kecil di server yang menjadi bagian repository `platform-infra`.

## Komponen

| Komponen | Tanggung jawab | Lokasi |
|---|---|---|
| Entry point | Konfigurasi, start, dan subcommand | `main.go`, `serve.go` |
| GitHub client | ETag, pagination, rate limit | `internal/github/` |
| Sync | Apa dimuat dari mana dan kapan, antrean refresh, file status | `internal/sync/` |
| Store | Schema, query, dan filter visibilitas | `internal/store/` |
| Release rules | Aturan release tanpa input atau output | `internal/release/` |
| Notify | Event, outbox, dan Telegram | `internal/notify/` |
| Web | Route, login, webhook, balasan bot, template, file statis | `internal/web/` |

## Alur utama

### Sumber data

| Data | Sumber | Kapan |
|---|---|---|
| Commit `main` terbaru, run, pull request | GitHub REST API | Tiap 2 menit, dan setelah webhook |
| Job dan step | GitHub REST API | Untuk run yang berjalan, sekali untuk yang gagal, dan untuk mengenali release tanpa delivery |
| Merge state pull request | GitHub REST API | Saat pull request, run-nya, atau `main` berubah |
| Dependabot alerts | GitHub REST API | Tiap 15 menit |
| Versi workflow | File workflow dan tag di GitHub | Saat `main` berubah, tag tiap jam |
| Production dan staging di server | `status.json`, ditulis tiap menit | Dibaca tiap 10 detik |
| Production di Vercel | GitHub deployment dari `vercel[bot]` berstatus `success` | Bersama pemuatan repository |

Daftar deployment GitHub **tidak** dipakai untuk aplikasi di server. Workflow yang hanya membaca status staging juga membuat deployment di sana, sehingga entri terbaru tidak membuktikan apa yang berjalan ([ADR-004](DECISIONS.md#adr-004-server-melaporkan-keadaannya-sendiri)).

### Request ke GitHub

- Request berjalan satu per satu dan mengirim `ETag` tersimpan. Jawaban `304` tidak mengurangi rate limit.
- Tiap pemuatan repository mengirim sedikitnya empat request (repository, ref `main`, run, daftar pull request). Tiap pull request terbuka menambah sedikitnya dua.
- Saat terkena rate limit, client menunggu sesuai `Retry-After` atau `X-RateLimit-Reset`. Tanpa keduanya, tunggu satu menit dan gandakan sampai maksimal satu jam.
- `404` bisa berarti izin kurang, sehingga ditampilkan sebagai error sumber, bukan "tidak ada data".

Permission list fine-grained token tidak memuat checks endpoint, jadi hasil pull request diambil dari workflow run pada head commit yang sama, ditambah commit status untuk Vercel.

### Webhooks

`POST /webhooks/github` menerima `push`, `pull_request`, `workflow_run`, dan `workflow_job`. Route ini hanya ada jika `SHIPWATCH_WEBHOOK_SECRET` terisi.

1. Ukuran body dibatasi 5 MiB.
2. `X-Hub-Signature-256` diperiksa terhadap body mentah dengan constant-time compare.
3. `ping` dijawab `204`. Repository harus ada di daftar webhook.
4. Repository ditandai untuk refresh, lalu dijawab `202`.

Payload tidak disimpan sebagai data. Sync membaca keadaan terbaru dari API, sehingga delivery yang hilang, berulang, atau tertukar urutannya tidak menghasilkan state yang salah. Refresh satu repository digabung menjadi paling banyak satu tiap 5 detik.

### File status server

Exporter menulis file sementara lalu me-rename, sehingga pembaca tidak pernah melihat file setengah jadi. Container me-mount **direktorinya** secara read-only, karena mount file akan tetap menunjuk file lama setelah rename.

```json
{
  "schema_version": 1,
  "generated_at": "2026-12-24T02:23:00Z",
  "targets": [
    {
      "repository": "<owner>/<repository>",
      "environment": "production",
      "source_sha": "<commit>",
      "sequence": 25,
      "pending": false,
      "running": true,
      "started_at": "2026-12-24T02:21:45Z"
    }
  ]
}
```

`pending` bernilai true saat ada transaksi yang belum selesai. Pembaca menolak `schema_version` lain, file lebih besar dari 1 MiB, dan `generated_at` yang kosong atau di masa depan.

### Aturan release

Satu fungsi murni menerima fakta tersimpan dan waktu sekarang, lalu mengembalikan satu [release state](PRD.md#release-states). Halaman, notifikasi, dan bot memakai fungsi yang sama.

### Notifikasi

Event baru ditulis ke `outbox` dengan key unik seperti `held:lrc-translate:<commit>`. Sender mengirim baris yang menunggu dan mengulang dengan jeda yang makin panjang. Crash di antara kirim dan simpan bisa mengulang satu pesan, dan itu lebih baik daripada kehilangannya.

Bot membaca perintah dengan long polling, jadi tidak perlu route publik. Tanpa token dan chat ID, tidak ada event yang dicatat.

### Web

Halaman dirender di server. htmx memuat ulang bagian yang berubah tiap 15 detik, dan sebuah link bisa menjedanya. Grafik adalah SVG buatan server. Semua aset di-embed di binary, dan alamat stylesheet berubah mengikuti isinya.

| Route | Pengunjung | Pemilik |
|---|---|---|
| `GET /` | Repository publik dan total | Semua repository |
| `GET /repos/{name}` | Repository publik, selain itu `404` | Semua repository |
| `GET /pulls`, `GET /history` | Repository publik | Semua repository |
| `GET /alerts`, `GET /staging` | Redirect ke login | Detail |
| `GET /login`, `POST /login`, `POST /logout` | Ya | Ya |
| `POST /webhooks/github` | GitHub, dengan signature | |
| `GET /healthz` | Proses hidup | |
| `GET /healthz/data` | `503` jika sumber utama out of date | |

`/healthz` harus berfungsi tanpa token GitHub karena CI menyalakan container tanpa secret.

## Struktur folder

```text
main.go, serve.go     Start-up, konfigurasi, dan command
internal/             Paket aplikasi (lihat tabel Komponen)
.github/workflows/    CI, promote, rollback, dan sinkronisasi catatan deployment
compose.*.yaml        Runtime staging dan production
docs/                 Dokumentasi
```

Paket dipecah lagi hanya jika sulit dibaca.

## Data dan penyimpanan

SQLite dalam mode WAL, satu proses yang menulis. Semua data bisa dimuat ulang dari sumbernya. Rinciannya di [DATABASE](DATABASE.md).

## Layanan eksternal

| Layanan | Kegunaan | Saat gagal |
|---|---|---|
| GitHub | Sumber data dan webhook | Data terakhir tampil beserta umurnya, tanpa notifikasi baru |
| Webhook GitHub | Mempercepat refresh | Polling tetap berjalan tiap 2 menit |
| Status exporter | Versi production dan staging | Aplikasi server menjadi Unknown setelah 5 menit |
| Telegram | Notifikasi dan bot | Pesan menunggu di outbox |
| uptime-monitor | Mengawasi Shipwatch | Aplikasi dan deployment lain tidak terpengaruh jika Shipwatch mati |

### Kesegaran data

| Sumber | Out of date setelah |
|---|---|
| Run, commit, pull request | 10 menit |
| File status server | 5 menit |
| Alerts | 1 jam |

Data out of date tetap tampil beserta umurnya. State menjadi **Unknown** saat commit production atau `main` out of date, dan tidak ada notifikasi dari data seperti itu.

## Keamanan

| Risiko | Perlindungan |
|---|---|
| Data private di halaman publik | Viewer wajib diisi di setiap query dan baris private difilter di layer database. Visibilitas yang tidak pasti dianggap private. Ada tes dengan repository private di data |
| Token GitHub dicuri | Read-only, dibatasi pada repository yang dipantau, punya tanggal kedaluwarsa. Token tetap bisa membaca kode repository private, jadi hanya disimpan di env file server |
| Server diambil alih lewat aplikasi | Tanpa Docker socket, SSH key, atau mount yang bisa ditulis |
| Webhook palsu | Pemeriksaan signature. Replay yang valid hanya memicu refresh |
| Tebakan password | bcrypt, one-time code sekali pakai, dan kunci 15 menit setelah 5 kegagalan per IP |
| Cross-site request | Cross-origin protection dari `net/http`, cookie `__Host-` dengan `SameSite=Strict`, `HttpOnly`, `Secure`, dan token CSRF saat logout |
| Teks disisipkan lewat judul pull request | Di-escape `html/template` (dan `Escape` di pesan Telegram), ditambah CSP tanpa inline script |

Menampilkan total alerts ke publik adalah pilihan pemilik. Totalnya tidak dipecah per repository.

## Batasan yang diketahui

- Daftar repository dan akun ditulis di kode.
- Session dan hitungan kegagalan login ada di memori.
- Pengenalan commit tanpa release bergantung pada job bernama `Delivery`.

## Menjaga dokumen tetap sinkron

| Perubahan | Dokumen yang diperbarui |
|---|---|
| Perilaku, route, atau release state | [PRD](PRD.md), dokumen ini |
| Schema atau retensi | [DATABASE](DATABASE.md) |
| Environment variable | [.env.example](../.env.example), [OPERATIONS](OPERATIONS.md) |
| Workflow, Dockerfile, atau Compose | [DEPLOYMENT](DEPLOYMENT.md) |
| Token atau CSS | [DESIGN.md](../DESIGN.md) |
| Hasil yang terlihat pengguna | [CHANGELOG](../CHANGELOG.md) |
