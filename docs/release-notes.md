**Yang baru**

- Falcon bisa dipasang di **Alpine Linux** sebagai service OpenRC (`rc-service falcon status`). Hanya butuh perintah bawaan BusyBox. Sebagai root:

```
wget -qO- https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sh
```

- Server Bedrock tidak bisa berjalan di Alpine; jenis server lainnya bisa.

**Memperbarui:** dari v1.3.1 atau lebih baru, jalankan `falcon update` (di Linux `sudo falcon update`). Dari versi yang lebih lama, jalankan installer lalu pilih **Perbarui**. Dunia dan akun tetap ada.

Windows: unduh `falcon-windows-amd64.exe` dan klik dua kali. Ubuntu, Debian, Fedora:

```
curl -fsSL https://github.com/IMALazy/Falcon-Panel/releases/latest/download/install.sh | sudo sh
```

---

**New:** Falcon installs on **Alpine Linux** as an OpenRC service, with nothing but BusyBox's own commands: as root, run the `wget` command above. Bedrock servers do not run on Alpine; the other kinds do.
