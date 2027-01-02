# Operasional

Konfigurasi, monitoring, dan pemulihan Shipwatch. Rilis ada di [DEPLOYMENT](DEPLOYMENT.md).

## Konfigurasi

Secret hanya disimpan di env file server, tidak pernah di Git.

| Variable | Rahasia | Kegunaan |
|---|---|---|
| `SHIPWATCH_ADDR` | | Alamat listen |
| `SHIPWATCH_DATA_DIR` | | Folder database |
| `SHIPWATCH_STATUS_FILE` | | Path ke `status.json` |
| `SHIPWATCH_TRUSTED_PROXIES` | | Alamat yang boleh mengisi IP client |
| `SHIPWATCH_GITHUB_TOKEN` | Ya | Token read-only |
| `SHIPWATCH_WEBHOOK_SECRET` | Ya | Signature webhook |
| `SHIPWATCH_ADMIN_HASH` | Ya | bcrypt hash password |
| `SHIPWATCH_TOTP_SECRET` | Ya | One-time code |
| `SHIPWATCH_TELEGRAM_TOKEN`, `SHIPWATCH_TELEGRAM_CHAT_ID` | Ya | Notifikasi. Kosong berarti mati |
| `SHIPWATCH_NOTIFY` | | `release`, `ci`, `alert`, `success`. Kosong berarti semua, `none` berarti tanpa pesan |
| `SHIPWATCH_PUBLIC_URL` | | Alamat yang dipakai di pesan |

Default tiap variabel ada di [.env.example](../.env.example). Tanpa token GitHub, aplikasi tetap menjawab `/healthz` dan menampilkan bahwa tidak ada sumber data. Tanpa password hash atau secret one-time code, login mati.

## Token GitHub

Buat fine-grained token hanya untuk [repository yang dipantau](PRD.md#repository-yang-dipantau), dengan tanggal kedaluwarsa dan izin **read-only** berikut:

| Permission | Dipakai untuk |
|---|---|
| Metadata | Diwajibkan GitHub |
| Actions | Run dan job |
| Commit statuses | Hasil Vercel di pull request |
| Contents | Commit, perbandingan, file workflow, tag |
| Dependabot alerts | Alerts |
| Deployments | Versi production Vercel |
| Pull requests | Pull request dan merge state |

Pasang pengingat sebelum token kedaluwarsa.

## Webhooks

Setiap aplikasi ber-webhook punya satu, dibuat dengan login GitHub pemilik karena token Shipwatch tidak bisa membuatnya.

| Setting | Nilai |
|---|---|
| Payload URL | `https://<domain>/webhooks/github` |
| Content type | `application/json` |
| Secret | Sama dengan `SHIPWATCH_WEBHOOK_SECRET` |
| SSL verification | On |
| Events | Pushes, pull requests, workflow runs, workflow jobs |

## Monitoring

- uptime-monitor memeriksa `https://<domain>/healthz/data` tiap menit.
- Timer exporter harus aktif, dengan `generated_at` baru tiap menit.
- Log container dirotasi (3 file, masing-masing 10 MB).

## Backup dan pemulihan

Database tidak di-backup karena bisa dimuat ulang dari GitHub dan server ([ADR-006](DECISIONS.md#adr-006-database-bisa-dibangun-ulang)).

## Penanganan gangguan

| Gejala | Periksa |
|---|---|
| Aplikasi server Unknown | Timer exporter, umur `status.json`, dan mount |
| Semua data GitHub out of date | Kedaluwarsa dan izin token, lalu rate limit |
| Pembaruan butuh menit, bukan detik | Recent deliveries di setting webhook GitHub, lalu Cloudflare |
| Tidak ada pesan | Log container. `chat not found` berarti pemilik belum menekan **Start** di chat bot, atau chat ID salah. Lalu periksa `SHIPWATCH_NOTIFY`, baris menunggu di outbox, dan token bot |
| Repository tidak muncul di halaman publik | Visibilitasnya. Visibilitas yang tidak pasti dianggap private |
| Pemilik ter-logout | Session ada di memori, jadi hilang setiap restart |

| Kejadian | Tindakan |
|---|---|
| Database rusak | Hentikan container, hapus file database, jalankan lagi |
| Token GitHub atau webhook secret bocor | Revoke di GitHub lebih dulu, lalu ganti di server dan restart |
| Release bermasalah | Jalankan **Rollback production** |
