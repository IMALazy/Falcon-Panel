# Falcon Panel

Panel server Minecraft yang ringan untuk Windows dan Linux. Satu file program, tanpa Docker, database, atau web server terpisah.

Status: **Fase 3 selesai** (satu mesin; Vanilla, Paper, Purpur, Fabric, Forge, NeoForge; mod, plugin, dan modpack; file manager, backup, jadwal, sub-user). Multi-mesin, Bedrock, SFTP, dan installer menyusul. Lihat [rencana lengkap](docs/superpowers/specs/2026-12-27-falcon-panel-design.md).

## Menjalankan

```
falcon                              # panel di port 8080, data di ./falcon-data
falcon --data DIR --listen :9000
falcon reset-password USERNAME      # jika lupa password
```

Saat pertama dijalankan, Falcon mencetak tautan dan kode setup. Buka tautannya untuk membuat akun admin. Java diunduh otomatis sesuai versi Minecraft.

Hentikan Falcon dengan Ctrl+C. Semua server disimpan dan dihentikan dulu, lalu dinyalakan lagi saat Falcon berjalan kembali.

## Mod, plugin, dan modpack

Tab **Mod** (atau **Plugin** untuk Paper dan Purpur) mencari di Modrinth dan CurseForge, hanya menampilkan yang cocok dengan server, dan memasang mod lain yang dibutuhkan. Modpack bisa dipilih saat membuat server, atau dari Pengaturan untuk server yang sudah ada.

Modrinth langsung bisa dipakai. CurseForge butuh API key gratis dari https://console.curseforge.com, yang dimasukkan admin di tab Mod. Key disimpan di `falcon-data/falcon.db` dan hanya dikirim ke CurseForge.

## Backup

Backup berisi seluruh folder server dan bisa dibuat saat server berjalan. Letaknya di `falcon-data/backups`, di disk yang sama dengan server, jadi unduh sesekali ke tempat lain. Menghapus server ikut menghapus backup-nya.

## Keamanan

- Tanpa HTTPS, password terkirim tanpa enkripsi. Jangan buka port panel ke internet sebelum memakai HTTPS.
- Plugin dan mod adalah program. Beri izin "Pasang mod dan plugin", "Ubah file", dan "Ubah pengaturan" hanya kepada orang yang Anda percaya.

## Membangun dari sumber

Butuh Go 1.27+ dan Node.js 22+.

```
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/ ./cmd/falcon
go test ./...
```

Kode: `cmd/falcon` program utama, `internal/panel` API, izin, dan jadwal, `internal/node` proses server, file, dan backup, `internal/software` daftar versi dan mod loader, `internal/addons` Modrinth, CurseForge, dan modpack, `internal/tunnel` hubungan panel ke node, `web` tampilan.
