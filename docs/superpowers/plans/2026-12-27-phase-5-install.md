# Fase 5 (Pemasangan untuk orang awam) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Satu langkah untuk memasang Falcon sebagai service di Windows dan Linux, HTTPS otomatis lewat domain, dan paket rilis.

**Architecture:** Installer adalah bagian dari `falcon` sendiri (`install`, `uninstall`), jadi skrip unduh hanya mengunduh, memeriksa checksum, lalu memanggilnya. HTTPS memakai certmagic di port 80/443, di samping port 8080 yang tetap ada.

**Spec:** `docs/superpowers/specs/2026-12-27-falcon-panel-design.md`

## Global Constraints

Sama dengan fase sebelumnya, ditambah:
- Service tidak berjalan sebagai root atau SYSTEM: user `falcon` di Linux, `NT SERVICE\FalconPanel` di Windows. Folder data tidak bisa dibaca pengguna lain.
- Menghentikan service menunggu dunia tersimpan (sampai 5 menit).
- Memasang ulang = memperbarui. Database disalin sebelum migrasi.
- Uninstall menyimpan data kecuali pengguna mengetik persetujuan.
- Firewall hanya diubah setelah pengguna menyetujui.
- Tidak ada publikasi tanpa repo dan izin pemilik.

## Review Focus

- Port 80/443 dipakai program lain: panel tetap jalan di 8080, alasannya terlihat.
- Domain salah atau belum mengarah ke mesin ini: pesan jelas, tidak mencoba terus-menerus sampai dibatasi Let's Encrypt.
- Memasang ulang saat server Minecraft sedang berjalan: dunia tersimpan dulu.
- `reset-password` dari terminal menemukan data service, bukan folder kosong.
- Installer dibatalkan di tengah: bisa diulang.

## Tasks

- [ ] **Task 1: HTTPS.** `internal/https/`, rute `/api/https`. Uji dengan server ACME lokal (Pebble).
- [ ] **Task 2: Linux.** `internal/service/linux.go`, unit systemd.
- [ ] **Task 3: Windows.** `internal/service/windows.go`, klik dua kali.
- [ ] **Task 4: rilis.** `scripts/`, `.github/workflows/`, README dua bahasa.
- [ ] **Task 5: UI.** Domain, perintah gabung satu baris.
- [ ] **Task 6: uji nyata** service di Windows dan distro ber-systemd, setelah ada izin.
