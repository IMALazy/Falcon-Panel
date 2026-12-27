**Yang baru**

- `falcon update` memperbarui Falcon langsung dari terminal, tanpa mengunduh installer. Di Linux: `sudo falcon update`.
- `falcon update --check` hanya mengecek apakah ada versi baru.
- Bila pembaruan gagal saat menyalin program, versi lama menyala lagi.

**Memperbarui ke versi ini** masih lewat installer: jalankan lalu pilih **Perbarui**. Setelah itu cukup `falcon update`. Dunia dan akun tetap ada.

Windows: unduh `falcon-windows-amd64.exe` dan klik dua kali. Linux:

```
curl -fsSL https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sudo sh
```

---

**New:** `falcon update` installs the newest version from a terminal, and `falcon update --check` only looks for one. To get this version, run the installer once and choose **Update**.
