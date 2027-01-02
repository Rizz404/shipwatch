# Deployment

Shipwatch memakai jalur yang sama dengan aplikasi server lain: CI, image, staging, production, lalu catatan deployment. Workflow bersama berasal dari [platform-workflows](https://github.com/Rizz404/platform-workflows), dikunci ke commit tertentu.

## Environment

| Item | Staging | Production |
|---|---|---|
| Compose file | `compose.staging.yaml` | `compose.production.yaml` |
| Database adapter | `stateless` | `stateless` |
| Setelah promotion | Berhenti | Tetap berjalan |
| Telegram dan webhook | Mati | Aktif |
| Domain | Tidak ada | Domain publik |

Adapter, perilaku setelah promotion, dan isi env file diatur di konfigurasi server, di luar repository ini.

Container mendengarkan di port 8080, dipublikasikan hanya ke `127.0.0.1:<APP_PORT>`, memakai volume untuk database dan mount read-only untuk file status. Ia berjalan read-only tanpa capability, dengan batas memori 128 MB.

## Prasyarat

- Secret repository: `DOCKERHUB_TOKEN`, `CD_SSH_KEY`, `CD_KNOWN_HOSTS`, `CD_APP_PRIVATE_KEY`, dan variable `DOCKERHUB_USERNAME`.
- Di server: env file dengan [variabel aplikasi](../.env.example), konfigurasi deployment runtime, reverse proxy, dan status exporter dari `platform-infra`.
- Executor tidak menyalin file Compose. Perubahan pada file itu harus disalin juga ke server.

## Langkah rilis

1. Kerjakan di branch dan buka pull request. `main` dilindungi dan merilis otomatis.
2. Commit memakai satu baris `type(scope): description`.
3. Setelah merge, `ci.yaml` menjalankan tes Go, source security, build image, gate, lalu delivery ke staging dan production.

Perubahan yang hanya menyentuh file `*.md` di root, `docs/`, `.impeccable/`, atau `.github/dependabot.yaml` hanya menjalankan secret scan dan tidak dirilis. **Re-run all jobs** pada run `main` terbaru tetap merilisnya.

Versi Go di `Dockerfile` harus sama dengan `go-version` di `ci.yaml`, karena binary rilis dikompilasi di runner.

| Workflow manual | Kegunaan |
|---|---|
| **Deploy production** | Mempromosikan release yang ada di staging ke production |
| **Rollback production** | Mengembalikan production ke release sebelumnya |
| **Synchronize deployment record** | Menulis ulang catatan deployment staging atau production |

## Flash release

Untuk perubahan yang benar-benar sudah pasti, beri label pull request lalu merge tanpa menunggu check:

```sh
gh pr edit <number> --add-label flash
gh pr merge <number> --squash --admin
```

Jalur ini melewati smoke test dan staging. Image scan berjalan di samping deployment: jika gagal, release sudah terlanjur live, jadi perbaiki atau jalankan **Rollback production**. Tes dan secret scan tetap berjalan.

Perilaku berikut diatur shared workflow dan server, dicatat dari dokumen lama: backup dan health check di server tetap berjalan, server memulihkan image sebelumnya jika versi baru tidak sehat (production bisa mati beberapa menit), dan jalur normal dipakai otomatis jika perubahan menyentuh migrasi, schema, atau file SQL, ada perubahan sebelumnya yang belum sampai production, atau run-nya re-run. Staging tetap di versi lama sampai release normal berikutnya.

Jangan pakai flash untuk perubahan authentication. Schema cache ada di `internal/store/store.go` yang tidak dikenali pemeriksaan itu, jadi pakai jalur normal saat mengubahnya.

## Verifikasi

| Check | Yang diharapkan |
|---|---|
| `GET /healthz` | `200` |
| `GET /healthz/data` | `200`, atau `503` jika sumber utama out of date |
| Halaman Overview | Commit production `shipwatch` sama dengan release terbaru |

## Rollback

Jalankan workflow **Rollback production**. Tidak ada migrasi database yang perlu dibalik, karena tiap versi schema memakai file sendiri ([DATABASE](DATABASE.md#migrasi)).
