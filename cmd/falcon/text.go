package main

import "fmt"

// The installer talks to people who may never have used a terminal, so it
// does so in their language.
var texts = map[string][2]string{
	"enter":     {"Tekan Enter untuk menutup.", "Press Enter to close."},
	"stopping":  {"Menghentikan Falcon. Dunia disimpan dulu, mohon tunggu.", "Stopping Falcon. Worlds are saved first, please wait."},
	"copying":   {"Menyalin program.", "Copying the program."},
	"starting":  {"Menyalakan Falcon.", "Starting Falcon."},
	"welcome":   {"Falcon Panel\n\nProgram ini akan dipasang di komputer ini dan menyala sendiri setiap kali komputer hidup.", "Falcon Panel\n\nThis installs Falcon on this computer. It will start by itself whenever the computer does."},
	"go":        {"Pasang sekarang?", "Install now?"},
	"update":    {"Falcon sudah terpasang di komputer ini. Perbarui ke versi %s?", "Falcon is installed on this computer already. Update it to version %s?"},
	"rights":    {"Windows akan meminta izin administrator.", "Windows will ask for administrator permission."},
	"sudo":      {"Jalankan dengan sudo: sudo falcon install", "Run it with sudo: sudo falcon install"},
	"firewall":  {"Buka firewall supaya panel dan server Minecraft bisa dijangkau dari komputer lain?", "Open the firewall so that other computers can reach the panel and the Minecraft servers?"},
	"fw_failed": {"Firewall tidak bisa diubah:", "The firewall could not be changed:"},
	"done":      {"Falcon terpasang. Buka salah satu alamat ini di browser:", "Falcon is installed. Open one of these in your browser:"},
	"done_node": {"Mesin ini sudah tergabung. Lihat halaman Mesin di panel Anda.", "This machine has joined. See the Machines page of your panel."},
	"code":      {"Kode setup:", "Setup code:"},
	"silent":    {"Falcon terpasang tetapi belum menjawab. Lihat log:", "Falcon is installed but does not answer yet. See the log:"},
	"is_panel":  {"mesin ini sudah menjadi panel; hapus dulu dengan: falcon uninstall", "this machine is a panel already; remove it first with: falcon uninstall"},
	"gone":      {"Falcon dihapus.", "Falcon was removed."},
	"not_there": {"Falcon tidak terpasang sebagai service di komputer ini.", "Falcon is not installed as a service on this computer."},
	"remove":    {"Hapus Falcon dari komputer ini? Server Minecraft akan dihentikan.", "Remove Falcon from this computer? The Minecraft servers will be stopped."},
	"data_kept": {"Dunia, backup, dan akun tetap ada di %s", "Worlds, backups and accounts are still in %s"},
	"data_ask":  {"Hapus juga semua dunia, backup, dan akun? Ini tidak bisa dibatalkan.\nKetik HAPUS untuk menghapus, atau tekan Enter untuk menyimpannya: ", "Delete all worlds, backups and accounts too? This cannot be undone.\nType DELETE to delete them, or press Enter to keep them: "},
	"data_word": {"HAPUS", "DELETE"},
	"data_gone": {"Semua data dihapus.", "All data was deleted."},
	"yes_no":    {" [Y/t] ", " [Y/n] "},
	"cancelled": {"Dibatalkan. Tidak ada yang berubah.", "Cancelled. Nothing was changed."},
}

func say(key string, args ...any) string {
	i := 1
	if indonesian() {
		i = 0
	}
	if len(args) == 0 {
		return texts[key][i]
	}
	return fmt.Sprintf(texts[key][i], args...)
}
