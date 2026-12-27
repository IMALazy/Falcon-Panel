package main

import "fmt"

// The installer talks to people who may never have used a terminal, so it
// does so in their language.
var texts = map[string][2]string{
	"keys":       {"Panah atas dan bawah untuk memilih, Enter untuk lanjut, Esc untuk batal", "Up and down to choose, Enter to go on, Esc to cancel"},
	"m_new":      {"Falcon akan dipasang di komputer ini dan menyala sendiri\nsetiap kali komputer hidup.", "Falcon will be installed on this computer, and starts by\nitself whenever the computer does."},
	"m_have":     {"Falcon %s sudah terpasang di komputer ini.", "Falcon %s is installed on this computer."},
	"m_install":  {"Pasang Falcon", "Install Falcon"},
	"m_join":     {"Gabungkan komputer ini ke panel yang sudah ada", "Add this computer to a panel you already have"},
	"m_update":   {"Perbarui dari %s ke %s", "Update from %s to %s"},
	"m_again":    {"Pasang ulang dengan versi %s", "Install again with version %s"},
	"m_remove":   {"Hapus Falcon", "Remove Falcon"},
	"m_quit":     {"Keluar", "Quit"},
	"m_code":     {"Kode gabung dari halaman Mesin:", "Join code from the Machines page:"},
	"u_checking": {"Mencari versi terbaru.", "Looking for a new version."},
	"u_failed":   {"versi terbaru tidak bisa dicari", "could not look for a new version"},
	"u_newest":   {"Falcon sudah versi terbaru (%s).", "Falcon is up to date (%s)."},
	"u_ready":    {"Falcon %s sudah tersedia. Yang terpasang versi %s.\nPerbarui dengan: falcon update", "Falcon %s is available. Version %s is installed.\nUpdate with: falcon update"},
	"u_ask":      {"Perbarui Falcon dari %s ke %s?\nServer Minecraft berhenti sebentar, dan dunianya disimpan dulu.", "Update Falcon from %s to %s?\nThe Minecraft servers stop for a moment; their worlds are saved first."},
	"u_load":     {"Mengunduh Falcon %s.", "Downloading Falcon %s."},
	"u_none":     {"rilis terbaru tidak punya %s", "the newest release has no %s"},
	"u_dev":      {"versi ini tidak tahu tempat mencari pembaruan; pakai installer dari halaman rilis", "this build does not know where to look for updates; use the installer from the releases page"},
	"yes":        {"Ya", "Yes"},
	"no":         {"Tidak", "No"},
	"opening":    {"Membuka firewall.", "Opening the firewall."},
	"waiting":    {"Menunggu panel siap.", "Waiting for the panel."},
	"updated":    {"Falcon diperbarui ke versi %s. Buka salah satu alamat ini di browser:", "Falcon was updated to version %s. Open one of these in your browser:"},
	"need_yes":   {"tambahkan --yes untuk menghapus tanpa bertanya", "add --yes to remove without asking"},
	"data_ask":   {"Dunia, backup, dan akun mau diapakan?", "What about the worlds, backups and accounts?"},
	"data_keep":  {"Simpan", "Keep them"},
	"data_drop":  {"Hapus semuanya. Ini tidak bisa dibatalkan", "Delete everything. This cannot be undone"},
	"data_type":  {"Ketik HAPUS untuk menghapus:", "Type DELETE to delete them:"},
	"enter":      {"Tekan Enter untuk menutup.", "Press Enter to close."},
	"stopping":   {"Menghentikan Falcon. Dunia disimpan dulu, mohon tunggu.", "Stopping Falcon. Worlds are saved first, please wait."},
	"copying":    {"Menyalin program.", "Copying the program."},
	"starting":   {"Menyalakan Falcon.", "Starting Falcon."},
	"rights":     {"Windows akan meminta izin administrator.", "Windows will ask for administrator permission."},
	"root":       {"Perintah ini perlu dijalankan sebagai root: %s", "This has to be run as root: %s"},
	"firewall":   {"Buka firewall supaya panel dan server Minecraft bisa dijangkau dari komputer lain?", "Open the firewall so that other computers can reach the panel and the Minecraft servers?"},
	"fw_failed":  {"Firewall tidak bisa diubah:", "The firewall could not be changed:"},
	"done":       {"Falcon %s terpasang. Buka salah satu alamat ini di browser:", "Falcon %s is installed. Open one of these in your browser:"},
	"done_node":  {"Mesin ini sudah tergabung. Lihat halaman Mesin di panel Anda.", "This machine has joined. See the Machines page of your panel."},
	"code":       {"Kode setup:", "Setup code:"},
	"silent":     {"Falcon terpasang tetapi belum menjawab. Lihat log:", "Falcon is installed but does not answer yet. See the log:"},
	"is_panel":   {"mesin ini sudah menjadi panel; hapus dulu dengan: falcon uninstall", "this machine is a panel already; remove it first with: falcon uninstall"},
	"gone":       {"Falcon dihapus.", "Falcon was removed."},
	"not_there":  {"Falcon tidak terpasang sebagai service di komputer ini.", "Falcon is not installed as a service on this computer."},
	"remove":     {"Hapus Falcon dari komputer ini? Server Minecraft akan dihentikan.", "Remove Falcon from this computer? The Minecraft servers will be stopped."},
	"data_kept":  {"Dunia, backup, dan akun tetap ada di %s", "Worlds, backups and accounts are still in %s"},
	"data_word":  {"HAPUS", "DELETE"},
	"data_gone":  {"Semua data dihapus.", "All data was deleted."},
	"cancelled":  {"Dibatalkan. Tidak ada yang berubah.", "Cancelled. Nothing was changed."},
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
