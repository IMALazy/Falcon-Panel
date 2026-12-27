# Falcon Panel

[English](README.en.md)

Panel server Minecraft yang ringan untuk Windows dan Linux. Satu program, tanpa Docker atau web server terpisah, dengan pemakaian RAM sekitar 30 MB saat diam.

- **Server:** Vanilla, Paper, Purpur, Fabric, Forge, NeoForge, dan Bedrock. Java diunduh otomatis.
- **Mod, plugin, modpack** dari Modrinth dan CurseForge, lengkap dengan mod yang dibutuhkan dan pembaruannya.
- **Harian:** konsol, file manager, backup, jadwal, SFTP, database MySQL.
- **Tim:** sub-user dengan izin per server dan catatan aktivitas.
- **Banyak mesin** dikelola dari satu panel.
- Bahasa Indonesia dan Inggris.

## Memasang

**Windows** (64-bit): unduh `falcon-windows-amd64.exe` dari [halaman rilis](https://github.com/IMALazy/Falcon-Panel/releases/latest), klik dua kali, lalu setujui izin administrator. Browser terbuka sendiri untuk membuat akun admin.

Windows mungkin menampilkan peringatan SmartScreen karena programnya belum ditandatangani. Pilih *More info*, lalu *Run anyway*.

**Linux** (dengan systemd: Ubuntu, Debian, Fedora, dan sejenisnya):

```
curl -fsSL https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sudo sh
```

**Alpine Linux** (dengan OpenRC), sebagai root:

```
wget -qO- https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sh
```

Di Alpine, Falcon berjalan sebagai service OpenRC:

```
rc-service falcon status      # juga: start, stop, restart
rc-update del falcon          # jangan menyala otomatis; add untuk mengembalikan
```

Installer mencetak alamat panel dan kode setup. Cocok untuk prosesor x64 dan ARM64.

Windows juga bisa lewat PowerShell: 

```
irm https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.ps1 | iex
```

**Memperbarui:** jalankan `falcon update` (di Linux dengan `sudo`). `falcon update --check` hanya mengecek apakah ada versi baru. Bisa juga jalankan installer versi baru dengan cara yang sama, lalu pilih **Perbarui** di menunya. Dunia disimpan dulu, dan database panel disalin sebelum diubah.

**Menghapus:** pilih **Hapus Falcon** di menu yang sama, jalankan `falcon uninstall` (di Linux dengan `sudo`), atau lewat Pengaturan Windows. Dunia dan backup tetap disimpan kecuali Anda memintanya dihapus.

| | Windows | Linux |
|---|---|---|
| Program | `C:\Program Files\Falcon` | `/usr/local/bin/falcon` |
| Dunia, backup, akun | `C:\ProgramData\Falcon` | `/var/lib/falcon` |
| Log | `C:\ProgramData\Falcon\falcon.log` | `journalctl -u falcon`; Alpine: `/var/lib/falcon/falcon.log` |

Lupa password: `falcon reset-password USERNAME` (Linux: `sudo`; Windows: terminal sebagai administrator).

## Port

| Port | Untuk |
|---|---|
| 8080 | Panel, dan mesin lain yang bergabung |
| 80, 443 | HTTPS, bila memakai domain |
| 2022 | SFTP |
| 25565-25665 TCP | Server Java |
| 19132-19232 TCP dan UDP | Server Bedrock |

Kalau 8080 atau 2022 sudah dipakai program lain, installer memilih port berikutnya yang bebas. Installer juga menawarkan membuka semuanya di firewall komputer. Di jaringan rumah, port yang dipakai juga perlu diteruskan di router.

## HTTPS

Di halaman **Mesin**, isi domain yang sudah mengarah ke mesin panel. Sertifikat dari Let's Encrypt dipasang dan diperbarui otomatis. Tanpa ini, password terkirim tanpa enkripsi, jadi jangan buka panel ke internet dulu.

## Banyak mesin

Di halaman **Mesin**, buat kode gabung lalu jalankan perintahnya di mesin baru. Mesin itu yang menghubungi panel lewat sambungan terenkripsi, jadi tidak perlu membuka port untuk panel di sana. Kalau panel mati, server di mesin lain tetap berjalan. Pemain terhubung langsung ke mesin tempat server berjalan.

## Mod, plugin, dan CurseForge

Modrinth langsung bisa dipakai. CurseForge butuh API key gratis dari https://console.curseforge.com, yang dimasukkan admin di tab Mod. Nama mod membuka halamannya di dalam Falcon: deskripsi, galeri, dan versi yang cocok dengan server. Tombol **Versi** membuka semua versi beserta catatan perubahannya, dan bisa menahan satu mod supaya **Update semua** melewatinya. Sebagian pembuat mod melarang unduhan dari luar CurseForge; Falcon menampilkan tautannya supaya Anda bisa mengunduh sendiri.

## Bedrock

Butuh prosesor Intel atau AMD; di Linux tidak jalan di Alpine. Bila server ada di balik router, isi **Alamat IP publik** di Pengaturan, dan teruskan portnya untuk TCP dan UDP.

## Pemberitahuan

Opsional dan mati sejak awal. Isi alamat webhook di Pengaturan server, lalu Falcon mengirim pesan ke sana saat server itu berhenti mendadak. Webhook Discord langsung bisa dipakai; layanan lain menerima JSON dengan kolom `event`, `server`, `text`, `reason`, `detail`, `restarting`, dan `at`. Alamatnya harus https dan berada di internet umum.

## Backup

Backup berisi seluruh folder server dan bisa dibuat saat server berjalan. Letaknya di disk yang sama dengan server, jadi unduh sesekali ke tempat lain. Isi database MySQL tidak ikut. Menghapus server ikut menghapus backup dan database-nya.

## Keamanan

- Mod dan plugin adalah program. Izin "Pasang mod dan plugin", "Ubah file", dan "Ubah pengaturan" praktis memberi kendali atas akun service Falcon di mesin itu, termasuk data panel. Berikan hanya kepada orang yang Anda percaya. **Falcon tidak cocok untuk menyewakan server kepada orang asing.**
- Service berjalan dengan akun khusus tanpa hak administrator.

## Menjalankan tanpa memasang

```
falcon                              # panel di port 8080, data di ./falcon-data
falcon --data DIR --listen :9000
falcon --sftp off
falcon node join KODE               # jadikan mesin ini node, tanpa service
```

Hentikan dengan Ctrl+C. Semua dunia disimpan dulu.

## Mengembangkan

Butuh Go 1.27+ dan Node.js 22+.

```
cd web && npm ci && npm run build && cd ..
go test ./...
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/ ./cmd/falcon
sh scripts/release.sh 1.0.0 IMALazy/Falcon-Panel      # semua paket rilis ke dist/, tanpa mengunggah
```

| Folder | Isi |
|---|---|
| `cmd/falcon` | Program utama dan installer |
| `internal/panel` | API, login, izin, jadwal, SFTP, database |
| `internal/node` | Proses server, file, backup |
| `internal/software`, `internal/addons` | Versi server; mod, plugin, modpack |
| `internal/tunnel` | Sambungan panel ke mesin lain |
| `internal/service`, `internal/https` | Service Windows, systemd, dan OpenRC; sertifikat |
| `web` | Tampilan (Svelte) |
| `site` | Web perkenalan, HTML biasa tanpa build |

Rancangan dan hasil uji tiap fase ada di [docs/superpowers](docs/superpowers).

Falcon tidak berafiliasi dengan Mojang atau Microsoft. Membuat server berarti menyetujui [EULA Minecraft](https://aka.ms/MinecraftEULA).
