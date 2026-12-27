<p align="center">
  <img src="docs/img/banner.png" alt="Falcon Panel" width="100%">
</p>

<p align="center">
  <b>Kelola server Minecraft dari browser, tanpa perlu menyiapkan Docker atau web server.</b><br>
  Satu program kecil untuk Windows dan Linux. RAM-nya sekitar 30 MB saat diam.
</p>

<p align="center">
  <a href="https://github.com/IMALazy/Falcon-Panel/releases/latest"><img src="https://img.shields.io/github/v/release/IMALazy/Falcon-Panel?style=flat-square&label=rilis&color=000000" alt="Rilis terbaru"></a>
  <a href="https://github.com/IMALazy/Falcon-Panel/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/IMALazy/Falcon-Panel/test.yml?branch=main&style=flat-square&label=tes" alt="Tes"></a>
  <img src="https://img.shields.io/badge/Windows%20%7C%20Linux%20%7C%20Alpine-000000?style=flat-square" alt="Windows, Linux, Alpine">
</p>

<p align="center">
  <a href="#pasang">Pasang</a> &nbsp;&nbsp; <a href="#fitur">Fitur</a> &nbsp;&nbsp; <a href="#perbarui">Perbarui</a> &nbsp;&nbsp; <a href="#keamanan">Keamanan</a> &nbsp;&nbsp; <a href="#referensi">Referensi</a> &nbsp;&nbsp; <a href="README.md">English</a>
</p>

<p align="center">
  <img src="site/img/console-id.webp" alt="Konsol server Paper yang sedang berjalan" width="92%">
</p>

## Pasang

### Windows

Unduh [**falcon-windows-amd64.exe**](https://github.com/IMALazy/Falcon-Panel/releases/latest/download/falcon-windows-amd64.exe), klik dua kali, pilih **Pasang Falcon**, lalu setujui izin administrator. Browser terbuka sendiri.

<details>
<summary>Windows menampilkan peringatan</summary>

Programnya belum ditandatangani secara digital, jadi SmartScreen mungkin menahannya. Pilih *More info*, lalu *Run anyway*.

Bisa juga dipasang lewat PowerShell:

```powershell
irm https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.ps1 | iex
```

</details>

### Ubuntu, Debian, Fedora

```bash
curl -fsSL https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sudo sh
```

### Alpine

Sebagai root. Hanya butuh BusyBox dan OpenRC.

```bash
wget -qO- https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sh
```

Installer menampilkan alamat panel dan kode setup. Buka alamatnya, buat akun, lalu buat server pertama Anda.

## Fitur

Server Vanilla, Paper, Purpur, Fabric, Forge, NeoForge, dan Bedrock, dalam bahasa Indonesia, Inggris, Spanyol, Prancis, Jepang, dan Mandarin sederhana.

<table>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/console.svg" width="28" alt=""><br><b>Konsol langsung</b><br>Perintah disarankan saat Anda mengetik, termasuk dari mod dan plugin. Keluarannya bisa dicari dan disaring, lengkap dengan pemain, CPU, dan RAM.</td>
<td width="50%" valign="top"><img src="docs/img/icons/mods.svg" width="28" alt=""><br><b>Mod, plugin, dan modpack</b><br>Dari Modrinth dan CurseForge, sudah disaring sesuai versi server, lengkap dengan mod yang dibutuhkan.</td>
</tr>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/files.svg" width="28" alt=""><br><b>File</b><br>Cari menurut nama atau isi, edit di browser, unggah dalam antrean, ekstrak zip dan tar, buka file data Minecraft, atau sambungkan lewat SFTP.</td>
<td width="50%" valign="top"><img src="docs/img/icons/backups.svg" width="28" alt=""><br><b>Backup</b><br>Seluruh server, dibuat saat pemain masih di dalam dan dipulihkan dengan satu tombol.</td>
</tr>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/schedules.svg" width="28" alt=""><br><b>Jadwal</b><br>Restart, backup, atau kirim perintah pada jam yang Anda pilih.</td>
<td width="50%" valign="top"><img src="docs/img/icons/people.svg" width="28" alt=""><br><b>Teman dan staf</b><br>Akun untuk setiap orang, dengan izin per server dan catatan aktivitas.</td>
</tr>
<tr>
<td width="50%" valign="top"><img src="docs/img/icons/machines.svg" width="28" alt=""><br><b>Banyak mesin</b><br>Server di komputer lain atau VPS, semuanya dalam satu panel.</td>
<td width="50%" valign="top"><img src="docs/img/icons/update.svg" width="28" alt=""><br><b>Perawatan mudah</b><br>Java diunduh otomatis, HTTPS terpasang sendiri dengan domain Anda, dan <code>falcon update</code> menjaga Falcon tetap baru.</td>
</tr>
</table>

<table>
<tr>
<td width="50%"><img src="site/img/addons-id.webp" alt="Mencari plugin"></td>
<td width="50%"><img src="site/img/files-id.webp" alt="File manager"></td>
</tr>
<tr>
<td align="center">Cari plugin dan mod</td>
<td align="center">Kelola file</td>
</tr>
<tr>
<td><img src="site/img/backups-id.webp" alt="Daftar backup"></td>
<td><img src="site/img/access-id.webp" alt="Izin untuk satu pengguna"></td>
</tr>
<tr>
<td align="center">Backup dan pulihkan</td>
<td align="center">Atur yang boleh dilakukan teman</td>
</tr>
</table>

## Perbarui

| Perintah | Kegunaan |
|---|---|
| `falcon update` | Memasang versi terbaru, kalau ada |
| `falcon update --check` | Hanya mengecek apakah ada versi baru |
| `falcon reset-password USERNAME` | Memberi pengguna password baru |
| `falcon uninstall` | Menghapus Falcon. Dunia tetap disimpan kecuali Anda meminta dihapus |

Di Linux, tambahkan `sudo` di depan. Dunia disimpan sebelum Falcon berhenti, dan database panel disalin sebelum diubah. Versi sebelum 1.3.1 belum mengenal `falcon update`: jalankan installer sekali dan pilih **Perbarui**.

## Keamanan

> [!WARNING]
> Mod dan plugin adalah program. Siapa pun yang boleh memasangnya, mengubah file, atau mengubah pengaturan bisa mengendalikan akun Falcon di mesin itu, termasuk data panel. Berikan izin itu hanya kepada orang yang Anda percaya. **Falcon tidak cocok untuk menyewakan server kepada orang asing.**

- Falcon berjalan dengan akun khusus, tanpa hak administrator.
- Tanpa domain, password terkirim tanpa enkripsi. Sebelum membuka panel ke internet, isi domain yang mengarah ke mesin itu di halaman **Mesin**. Falcon lalu mengambil sertifikat dari Let's Encrypt dan memperbaruinya sendiri.

## Referensi

<details>
<summary><b>Port</b></summary>

| Port | Untuk |
|---|---|
| 8080 | Panel, dan mesin lain yang bergabung |
| 80, 443 | HTTPS, bila memakai domain |
| 2022 | SFTP |
| 25565-25665 TCP | Server Java |
| 19132-19232 TCP dan UDP | Server Bedrock |

Kalau 8080 atau 2022 sudah dipakai program lain, installer memilih port berikutnya yang bebas. Installer menawarkan membuka semuanya di firewall komputer. Di jaringan rumah, teruskan port yang dipakai di router; di VPS, buka di penyedia Anda.

</details>

<details>
<summary><b>Letak file</b></summary>

| | Windows | Linux |
|---|---|---|
| Program | `C:\Program Files\Falcon` | `/usr/local/bin/falcon` |
| Dunia, backup, akun | `C:\ProgramData\Falcon` | `/var/lib/falcon` |
| Log | `C:\ProgramData\Falcon\falcon.log` | `journalctl -u falcon` |

Di Alpine, log ada di `/var/lib/falcon/falcon.log`.

</details>

<details>
<summary><b>Service di Linux</b></summary>

| | systemd | Alpine (OpenRC) |
|---|---|---|
| Status | `systemctl status falcon` | `rc-service falcon status` |
| Restart | `systemctl restart falcon` | `rc-service falcon restart` |
| Jangan menyala otomatis | `systemctl disable falcon` | `rc-update del falcon` |

</details>

<details>
<summary><b>Banyak mesin</b></summary>

Di halaman **Mesin**, buat kode gabung lalu jalankan perintahnya di mesin baru. Mesin itu yang menghubungi panel lewat sambungan terenkripsi, jadi tidak perlu membuka port untuk panel di sana. Kalau panel mati, server di mesin lain tetap berjalan. Pemain terhubung langsung ke mesin tempat server berjalan.

</details>

<details>
<summary><b>Mod dan plugin</b></summary>

Nama mod membuka halamannya di dalam Falcon: deskripsi, gambar, dan versi yang cocok dengan server. Tombol **Versi** pada mod yang terpasang menampilkan semua versi beserta catatan perubahannya, dan bisa menahan mod itu supaya **Update semua** melewatinya.

</details>

<details>
<summary><b>CurseForge</b></summary>

Modrinth langsung bisa dipakai. CurseForge butuh API key gratis dari https://console.curseforge.com, yang dimasukkan admin di tab Mod. Sebagian pembuat mod melarang unduhan dari luar CurseForge; Falcon menampilkan tautannya supaya Anda bisa mengunduh sendiri.

</details>

<details>
<summary><b>Bedrock</b></summary>

Butuh prosesor Intel atau AMD, dan tidak jalan di Alpine. Bila server ada di balik router, isi **Alamat IP publik** di pengaturannya, dan teruskan portnya untuk TCP dan UDP.

</details>

<details>
<summary><b>Berbagi log</b></summary>

**Bagikan** di atas konsol menaruh log di [mclo.gs](https://mclo.gs), supaya orang lain bisa membantu. Isinya terlihat dulu sebelum dikirim, dan alamat IP disembunyikan. Nama pemain dan obrolan tidak disembunyikan. Log bisa dihapus lagi dari jendela yang sama.

</details>

<details>
<summary><b>Pemberitahuan crash</b></summary>

Opsional dan mati sampai Anda mengisi alamat webhook di pengaturan server. Falcon lalu mengirim pesan ke sana saat server itu berhenti mendadak. Webhook Discord langsung bisa dipakai; layanan lain menerima JSON dengan kolom `event`, `server`, `text`, `reason`, `detail`, `restarting`, dan `at`. Alamatnya harus https dan berada di internet umum.

</details>

<details>
<summary><b>Backup</b></summary>

Backup berisi seluruh folder server. Letaknya di disk yang sama dengan server, jadi unduh sesekali ke tempat lain. Isi database MySQL tidak ikut. Menghapus server ikut menghapus backup dan database-nya.

</details>

<details>
<summary><b>Menjalankan tanpa memasang</b></summary>

```bash
falcon                              # panel di port 8080, data di ./falcon-data
falcon --data DIR --listen :9000
falcon --sftp off
falcon node join KODE               # jadikan mesin ini bagian dari panel lain
```

Hentikan dengan Ctrl+C. Semua dunia disimpan dulu.

</details>

## Pengembangan

Butuh Go 1.27 dan Node.js 22 atau lebih baru.

```bash
cd web && npm ci && npm run build && cd ..
go test ./...
go build -o bin/ ./cmd/falcon
```

| Folder | Isi |
|---|---|
| `cmd/falcon` | Program utama, installer, dan pembaruan |
| `internal/panel` | API, login, izin, jadwal, SFTP, database |
| `internal/node` | Proses server, file, backup |
| `internal/software`, `internal/addons` | Versi server; mod, plugin, modpack |
| `internal/tunnel` | Sambungan panel ke mesin lain |
| `internal/service`, `internal/https` | Service Windows, systemd, dan OpenRC; sertifikat |
| `web` | Tampilan (Svelte). Aturannya ada di [docs/design.md](docs/design.md) |
| `site` | Web perkenalan, HTML biasa tanpa build |

Menemukan masalah atau punya ide? [Buat issue](https://github.com/IMALazy/Falcon-Panel/issues). Pull request dipersilakan.

Lihat [CONTRIBUTING.md](CONTRIBUTING.md) untuk orang-orang yang membuat Falcon dan cara ikut membantu (dalam bahasa Inggris).

---

<sub>Falcon tidak berafiliasi dengan Mojang atau Microsoft. Membuat server berarti menyetujui <a href="https://aka.ms/MinecraftEULA">EULA Minecraft</a>.</sub>
