# Fase 2 (Pengelolaan harian) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Sub-user dengan izin per server, log aktivitas, file manager, backup/restore, dan jadwal otomatis.

**Architecture:** Node mengurus file dan backup lewat `os.Root`. Panel mengurus pengguna, izin, log, dan jadwal. Semua pemeriksaan izin tetap di `guard`.

**Spec:** `docs/superpowers/specs/2026-12-27-falcon-panel-design.md`

## Global Constraints

Sama dengan Fase 1, ditambah:
- Izin: `console_view`, `console_send`, `power`, `files_read`, `files_write`, `backups`, `schedules`, `settings`. Punya satu izin berarti boleh melihat server itu.
- Hanya admin yang membuat/menghapus server, mengatur pengguna, dan memberi akses.
- File server dikirim ke browser sebagai unduhan (`attachment`, `octet-stream`, CSP `sandbox`), supaya HTML unggahan tidak bisa berjalan di alamat panel.
- Backup otomatis dibatasi jumlahnya; backup manual tidak pernah dihapus otomatis.
- Jadwal memakai zona waktu mesin panel.

## Review Focus

- Admin terakhir tidak bisa dihapus atau diturunkan.
- Izin dicabut saat konsol terbuka: konsol langsung ditutup.
- File yang diedit berubah di server sejak dibuka: simpan ditolak, bukan menimpa.
- Falcon mati di tengah restore: dunia lama kembali.
- File terkunci (Windows) saat backup: dicatat di backup itu, tidak diam-diam hilang.
- Mesin tidur melewati waktu jadwal: dicatat terlewat, tidak dijalankan menumpuk.

## Tasks

- [x] **Task 1: pengguna, izin, log.** `internal/store/{access,activity}.go`, `internal/panel/users.go`. Tes: tiap rute server dengan tiap izin; admin terakhir; soket diputus saat izin dicabut; log tercatat hanya bila berhasil.
- [x] **Task 2: file.** `internal/node/files.go`, `internal/archive/create.go`. Tes: `..`, symlink keluar, nama aneh Windows, konflik edit, zip lalu unzip, batas ukuran ekstrak.
- [x] **Task 3: backup.** `internal/node/backup.go`. Tes: server hidup memakai save-off/flush/on, batal, retensi hanya otomatis, restore, pulih dari restore terputus.
- [x] **Task 4: jadwal.** `internal/panel/schedule.go`, `internal/store/schedules.go`. Tes dengan jam palsu: tepat waktu, terlewat, nonaktif, hasil tercatat.
- [x] **Task 5: UI.** Tab File, Backup, Jadwal, Akses; halaman Pengguna dan Aktivitas; form `server.properties`.
- [x] **Task 6: uji nyata** Windows dan Alpine, termasuk Purpur yang belum diuji di Fase 1.

## Hasil

- RAM Falcon sekitar 20 MB di Windows, 18 MB di Alpine. Binary 14 MB.
- Unggah dan unduh lewat panel sekitar 200 MB/dtk di satu mesin.
- Uji nyata: Paper 1.21.11 dan Purpur 1.21.11 di Windows; backup dan restore Vanilla 26.4.1 di Alpine.
- Minecraft 26.4 mencetak `System chat: Saved the game`; versi sebelumnya tanpa awalan itu. Keduanya dikenali.
- `Request.FormValue` tidak boleh dipakai pada rute yang meneruskan badan permintaan, karena bisa menghabiskan isinya.
- Belum diuji: menyalakan server lagi setelah restore di Linux dengan server asli (hanya dengan server palsu), Debian/Ubuntu, arm64, `go test -race`.
