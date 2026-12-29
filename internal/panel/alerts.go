package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/store"
)

// Alerts tell someone outside Falcon what happens to a server, through a webhook
// they entered themselves. Nothing is sent for a server without one.

const alertEvery = 15 * time.Second

// A machine that does not answer once may only be busy, or its network is.
const lostAfter = 4

// alertEvents are what someone can be told about.
var alertEvents = []string{"crash", "state", "schedule"}

var errPrivateAddress = errors.New("the address is not on the public internet")

// shared is not reachable from outside, though Go does not count it as private.
var shared = netip.MustParsePrefix("100.64.0.0/10")

// publicOnly keeps webhooks out of the panel's own network. It sees the address
// that is really connected to, so a name cannot hide a private one.
func publicOnly(_, address string, _ syscall.RawConn) error {
	a, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := a.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || shared.Contains(ip) {
		return errPrivateAddress
	}
	return nil
}

func alertClient() *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}
	return &http.Client{
		Timeout: 15 * time.Second,
		// No proxy: it would make the connection in our place, unchecked.
		Transport:     &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, MaxIdleConns: 4, IdleConnTimeout: time.Minute},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func webhook(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(s) > 1000 {
		return nil, httpx.Bad("bad_webhook")
	}
	return u, nil
}

func isDiscord(host string) bool {
	host = strings.ToLower(host)
	return host == "discord.com" || host == "discordapp.com" || strings.HasSuffix(host, ".discord.com")
}

// alertMessage is what other services than Discord get.
type alertMessage struct {
	Event  string `json:"event"` // "test", "crash", "up", "down", "lost" or "schedule"
	Server string `json:"server"`
	Text   string `json:"text"`
	Reason string `json:"reason,omitempty"`
	Detail string `json:"detail,omitempty"`
	Again  bool   `json:"restarting"`
	At     int64  `json:"at"`
}

// post sends one message. Its errors never contain the address, which is as
// good as a password.
func (p *Panel) post(ctx context.Context, address string, m alertMessage) error {
	u, err := webhook(address)
	if err != nil {
		return err
	}
	var body any = m
	if isDiscord(u.Hostname()) {
		text := []rune(m.Text)
		body = map[string]any{"username": "Falcon", "content": string(text[:min(len(text), 1900)]), "allowed_mentions": map[string]any{"parse": []string{}}}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", address, bytes.NewReader(b))
	if err != nil {
		return httpx.Bad("bad_webhook")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", fetch.UserAgent)
	res, err := p.alerts.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if errors.Is(err, errPrivateAddress) {
			return httpx.Bad("bad_webhook")
		}
		return &httpx.Error{Status: http.StatusBadGateway, Code: "webhook_failed", Detail: err.Error()}
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode >= 300 {
		return &httpx.Error{Status: http.StatusBadGateway, Code: "webhook_failed", Detail: fmt.Sprintf("HTTP %d", res.StatusCode)}
	}
	return nil
}

type alertWords struct {
	test, crash, again, off  string
	up, down, lost           string
	schedule, backup, reason string // the last one is for a code without a text
	reasons                  map[string]string
}

var alertText = map[string]alertWords{
	"id": {
		"Pemberitahuan untuk server %s sudah aktif. Falcon mengirim pesan ke sini saat ada kejadian yang Anda pilih.",
		"Server %s berhenti mendadak.", "Falcon sedang menyalakannya lagi.", "Server tetap mati sampai dinyalakan lagi.",
		"Server %s sudah menyala.", "Server %s sudah mati.", "Mesin tempat server %s berjalan tidak bisa dihubungi.",
		"Jadwal \"%s\" di server %s gagal.", "Jadwal backup \"%s\" di server %s gagal.", "Kode kesalahan: %s.",
		map[string]string{
			"port_in_use": "Port sudah dipakai program lain.", "out_of_memory": "RAM tidak cukup.", "wrong_java": "Plugin atau server ini butuh versi Java lain.",
			"eula": "EULA belum disetujui.", "world_locked": "Dunia sedang dipakai server lain.", "java_failed": "Java tidak bisa diunduh.",
			"files_missing": "File server tidak bisa dibuka.", "start_failed": "Program server tidak bisa dijalankan.",
			"disk_limit":     "Server melewati batas disk miliknya.",
			"memory_limit":   "Server melewati batas RAM miliknya.",
			"disk_full":      "Disk mesin sudah penuh.",
			"upload_failed":  "Salinan tidak bisa dikirim ke penyimpanan luar.",
			"storage_failed": "Penyimpanan luar tidak bisa dihubungi.",
			"node_offline":   "Mesinnya tidak bisa dihubungi.",
			"save_failed":    "Server tidak memastikan dunianya sudah tersimpan.",
			"backup_running": "Backup lain masih berjalan.",
		},
	},
	"en": {
		"Alerts for the server %s are on. Falcon writes here when something you chose happens.",
		"The server %s stopped unexpectedly.", "Falcon is starting it again.", "It stays off until someone starts it.",
		"The server %s is on.", "The server %s is off.", "The machine that runs the server %s cannot be reached.",
		"The schedule \"%s\" of the server %s failed.", "The scheduled backup \"%s\" of the server %s failed.", "Error code: %s.",
		map[string]string{
			"port_in_use": "Another program already uses the port.", "out_of_memory": "There is not enough memory.", "wrong_java": "A plugin or the server needs another version of Java.",
			"eula": "The EULA has not been accepted.", "world_locked": "Another server is using the world.", "java_failed": "Java could not be downloaded.",
			"files_missing": "The server's files could not be opened.", "start_failed": "The server program could not be started.",
			"disk_limit":     "The server went over its disk limit.",
			"memory_limit":   "The server went over its RAM limit.",
			"disk_full":      "The machine's disk is full.",
			"upload_failed":  "The copy could not be sent to the outside storage.",
			"storage_failed": "The outside storage could not be reached.",
			"node_offline":   "Its machine cannot be reached.",
			"save_failed":    "The server did not confirm that it saved the world.",
			"backup_running": "Another backup was still running.",
		},
	},
	"es": {
		"Las alertas del servidor %s están activadas. Falcon escribe aquí cuando ocurre algo que elegiste.",
		"El servidor %s se detuvo de forma inesperada.", "Falcon lo está iniciando de nuevo.", "Seguirá apagado hasta que alguien lo inicie.",
		"El servidor %s está encendido.", "El servidor %s está apagado.", "No se puede contactar con la máquina del servidor %s.",
		"La tarea programada \"%s\" del servidor %s falló.", "La copia de seguridad programada \"%s\" del servidor %s falló.", "Código de error: %s.",
		map[string]string{
			"port_in_use": "Otro programa ya usa el puerto.", "out_of_memory": "No hay suficiente RAM.", "wrong_java": "Un plugin o el servidor necesita otra versión de Java.",
			"eula": "No se ha aceptado el EULA.", "world_locked": "Otro servidor está usando el mundo.", "java_failed": "No se pudo descargar Java.",
			"files_missing": "No se pudieron abrir los archivos del servidor.", "start_failed": "No se pudo iniciar el programa del servidor.",
			"disk_limit":     "El servidor superó su límite de disco.",
			"memory_limit":   "El servidor superó su límite de RAM.",
			"disk_full":      "El disco de la máquina está lleno.",
			"upload_failed":  "No se pudo enviar la copia al almacenamiento externo.",
			"storage_failed": "No se pudo contactar con el almacenamiento externo.",
			"node_offline":   "No se puede contactar con su máquina.",
			"save_failed":    "El servidor no confirmó que guardó el mundo.",
			"backup_running": "Otra copia de seguridad seguía en curso.",
		},
	},
	"fr": {
		"Les alertes du serveur %s sont activées. Falcon écrit ici quand un événement que vous avez choisi se produit.",
		"Le serveur %s s’est arrêté de façon inattendue.", "Falcon le redémarre.", "Il reste éteint jusqu’à ce que quelqu’un le démarre.",
		"Le serveur %s est allumé.", "Le serveur %s est éteint.", "La machine du serveur %s est injoignable.",
		"La tâche planifiée « %s » du serveur %s a échoué.", "La sauvegarde planifiée « %s » du serveur %s a échoué.", "Code d’erreur : %s.",
		map[string]string{
			"port_in_use": "Un autre programme utilise déjà le port.", "out_of_memory": "Il n’y a pas assez de RAM.", "wrong_java": "Un plugin ou le serveur a besoin d’une autre version de Java.",
			"eula": "Le CLUF n’a pas été accepté.", "world_locked": "Un autre serveur utilise le monde.", "java_failed": "Java n’a pas pu être téléchargé.",
			"files_missing": "Les fichiers du serveur n’ont pas pu être ouverts.", "start_failed": "Le programme du serveur n’a pas pu démarrer.",
			"disk_limit":     "Le serveur a dépassé sa limite de disque.",
			"memory_limit":   "Le serveur a dépassé sa limite de RAM.",
			"disk_full":      "Le disque de la machine est plein.",
			"upload_failed":  "La copie n’a pas pu être envoyée au stockage externe.",
			"storage_failed": "Le stockage externe est injoignable.",
			"node_offline":   "Sa machine est injoignable.",
			"save_failed":    "Le serveur n’a pas confirmé l’enregistrement du monde.",
			"backup_running": "Une autre sauvegarde était encore en cours.",
		},
	},
	"ja": {
		"サーバー %s の通知がオンになりました。選んだ出来事が起きると、Falcon がここにお知らせします。",
		"サーバー %s が予期せず停止しました。", "Falcon がもう一度起動しています。", "誰かが起動するまで停止したままです。",
		"サーバー %s が起動しました。", "サーバー %s が停止しました。", "サーバー %s を動かしているマシンに接続できません。",
		"スケジュール「%s」（サーバー %s）が失敗しました。", "スケジュールされたバックアップ「%s」（サーバー %s）が失敗しました。", "エラーコード: %s。",
		map[string]string{
			"port_in_use": "別のプログラムがポートを使っています。", "out_of_memory": "メモリが足りません。", "wrong_java": "プラグインまたはサーバーに別のバージョンの Java が必要です。",
			"eula": "EULA に同意していません。", "world_locked": "別のサーバーがワールドを使っています。", "java_failed": "Java をダウンロードできませんでした。",
			"files_missing": "サーバーのファイルを開けませんでした。", "start_failed": "サーバープログラムを起動できませんでした。",
			"disk_limit":     "サーバーがディスクの上限を超えました。",
			"memory_limit":   "サーバーが RAM の上限を超えました。",
			"disk_full":      "マシンのディスクがいっぱいです。",
			"upload_failed":  "外部ストレージにコピーを送れませんでした。",
			"storage_failed": "外部ストレージに接続できませんでした。",
			"node_offline":   "マシンに接続できません。",
			"save_failed":    "サーバーがワールドの保存を確認しませんでした。",
			"backup_running": "別のバックアップがまだ実行中でした。",
		},
	},
	"zh": {
		"服务器 %s 的通知已开启。您选择的事件发生时，Falcon 会在这里发送消息。",
		"服务器 %s 意外停止。", "Falcon 正在重新启动它。", "在有人启动之前，它会保持关闭。",
		"服务器 %s 已启动。", "服务器 %s 已关闭。", "无法连接到运行服务器 %s 的机器。",
		"计划任务“%s”（服务器 %s）失败。", "计划备份“%s”（服务器 %s）失败。", "错误代码：%s。",
		map[string]string{
			"port_in_use": "端口已被其他程序占用。", "out_of_memory": "内存不足。", "wrong_java": "某个插件或服务器需要其他版本的 Java。",
			"eula": "尚未接受 EULA。", "world_locked": "另一个服务器正在使用这个世界。", "java_failed": "无法下载 Java。",
			"files_missing": "无法打开服务器文件。", "start_failed": "服务器程序无法启动。",
			"disk_limit":     "服务器超出了磁盘限制。",
			"memory_limit":   "服务器超出了内存限制。",
			"disk_full":      "机器的磁盘已满。",
			"upload_failed":  "无法将副本发送到外部存储。",
			"storage_failed": "无法连接到外部存储。",
			"node_offline":   "无法连接到它所在的机器。",
			"save_failed":    "服务器没有确认世界已保存。",
			"backup_running": "另一个备份仍在进行。",
		},
	},
}

func crashMessage(lang, name string, c node.Crash) alertMessage {
	w := alertText[lang]
	text := []string{fmt.Sprintf(w.crash, name)}
	if r := w.reasons[c.Reason]; r != "" {
		text = append(text, r)
	}
	if c.Again {
		text = append(text, w.again)
	} else {
		text = append(text, w.off)
	}
	return alertMessage{Event: "crash", Server: name, Text: strings.Join(text, " "), Reason: c.Reason, Detail: c.Detail, Again: c.Again, At: c.At}
}

func stateMessage(lang, name, state, reason string) alertMessage {
	w := alertText[lang]
	text := map[string]string{"up": w.up, "down": w.down, "lost": w.lost}[state]
	m := alertMessage{Event: state, Server: name, Text: fmt.Sprintf(text, name), At: time.Now().UnixMilli()}
	if r := w.reasons[reason]; r != "" && state == "down" {
		m.Text, m.Reason = m.Text+" "+r, reason
	}
	return m
}

func scheduleMessage(lang, name string, v store.Schedule, code string) alertMessage {
	w := alertText[lang]
	text := w.schedule
	if v.Action == "backup" {
		text = w.backup
	}
	why := w.reasons[code]
	if why == "" {
		why = fmt.Sprintf(w.reason, code)
	}
	return alertMessage{Event: "schedule", Server: name, Text: fmt.Sprintf(text, v.Name, name) + " " + why, Reason: code, At: time.Now().UnixMilli()}
}

// tellSchedule reports a schedule that failed to whoever wants to know.
func (p *Panel) tellSchedule(ctx context.Context, s store.Server, v store.Schedule, code string) {
	a, err := p.Store.Alert(ctx, s.ID)
	if err != nil || !a.Wants("schedule") {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	p.tell(ctx, a, scheduleMessage(a.Lang, s.Name, v, code))
}

func (p *Panel) alertStatus(w http.ResponseWriter, r *http.Request, q *request) error {
	a, err := p.Store.Alert(r.Context(), q.server.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	// Only whose it is, never the address itself.
	host := ""
	if u, err := url.Parse(a.URL); err == nil {
		host = u.Hostname()
	}
	events := []string{"crash", "schedule"} // a good start for a new one
	if host != "" {
		events = strings.Split(a.Events, ",")
	}
	return httpx.OK(w, map[string]any{"host": host, "events": events})
}

func (p *Panel) setAlert(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		URL  string `json:"url"` // empty turns alerts off, or keeps the address when there are events
		Lang string `json:"lang"`
		// Events is what to tell about. Without it: crashes, as it used to be.
		Events []string `json:"events"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	in.URL = strings.TrimSpace(in.URL)
	if _, ok := alertText[in.Lang]; !ok {
		in.Lang = "en"
	}
	if len(in.Events) > len(alertEvents) || slices.ContainsFunc(in.Events, func(e string) bool { return !slices.Contains(alertEvents, e) }) {
		return httpx.Bad("bad_request")
	}
	if in.URL == "" && len(in.Events) > 0 {
		old, err := p.Store.Alert(r.Context(), q.server.ID)
		if errors.Is(err, store.ErrNotFound) {
			return httpx.Bad("bad_webhook")
		}
		if err != nil {
			return err
		}
		in.URL = old.URL
	}
	if len(in.Events) == 0 {
		in.Events = []string{"crash"}
	}
	if in.URL != "" {
		u, err := webhook(in.URL)
		if err != nil {
			return err
		}
		// Better to learn of a wrong address now than after a crash.
		if err := p.post(r.Context(), in.URL, alertMessage{Event: "test", Server: q.server.Name, Text: fmt.Sprintf(alertText[in.Lang].test, q.server.Name), At: time.Now().UnixMilli()}); err != nil {
			return err
		}
		q.note = u.Hostname()
	}
	if err := p.Store.SetAlert(r.Context(), store.Alert{ServerID: q.server.ID, URL: in.URL, Lang: in.Lang, Seen: -1, Events: strings.Join(in.Events, ",")}); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// RunAlerts looks at the servers with alerts until ctx is done.
func (p *Panel) RunAlerts(ctx context.Context) {
	for {
		p.lookForCrashes(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(alertEvery):
		}
	}
}

func (p *Panel) lookForCrashes(ctx context.Context) {
	list, err := p.Store.Alerts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("cannot read alerts", "err", err)
		}
		return
	}
	byNode := map[string][]store.Alert{}
	names := map[string]string{}
	for _, a := range list {
		if v, err := p.Store.Server(ctx, a.ServerID); err == nil {
			names[v.ID] = v.Name
			byNode[v.NodeID] = append(byNode[v.NodeID], a)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var wg sync.WaitGroup
	defer wg.Wait()
	for id, alerts := range byNode {
		wg.Go(func() {
			var all []node.Status
			err := p.call(ctx, id, "GET", "/servers", nil, &all)
			p.mu.Lock()
			p.quiet[id]++
			if err == nil {
				p.quiet[id] = 0
			}
			quiet := p.quiet[id]
			p.mu.Unlock()
			if err != nil {
				for _, a := range alerts {
					if quiet >= lostAfter && a.State != "" {
						p.stateNow(ctx, &wg, a, names[a.ServerID], "lost", "")
					}
				}
				return
			}
			status := map[string]node.Status{}
			for _, s := range all {
				status[s.ID] = s
			}
			for _, a := range alerts {
				s, ok := status[a.ServerID]
				if !ok {
					continue
				}
				switch s.State {
				case node.Running:
					p.stateNow(ctx, &wg, a, names[a.ServerID], "up", "")
				case node.Offline:
					p.stateNow(ctx, &wg, a, names[a.ServerID], "down", s.Reason)
				case node.Crashed:
					reason := s.Reason
					if a.Wants("crash") {
						reason = "crashed" // it has a message of its own
					}
					p.stateNow(ctx, &wg, a, names[a.ServerID], "down", reason)
				}
				var c node.Crash
				if s.Crash != nil {
					c = *s.Crash
				}
				if c.At == a.Seen || c.At == 0 && a.Seen > 0 {
					continue
				}
				mine, err := p.Store.AlertSeen(ctx, a.ServerID, a.Seen, c.At)
				if err != nil {
					slog.Error("cannot save the last crash", "err", err)
				}
				// What happened before alerts were turned on is old news.
				if mine && a.Seen >= 0 && a.Wants("crash") {
					wg.Go(func() { p.tell(ctx, a, crashMessage(a.Lang, names[a.ServerID], c)) })
				}
			}
		})
	}
}

// stateNow notes how a server is, and tells about it when that is news.
func (p *Panel) stateNow(ctx context.Context, wg *sync.WaitGroup, a store.Alert, name, state, reason string) {
	if a.State == state {
		return
	}
	mine, err := p.Store.AlertState(ctx, a.ServerID, a.State, state)
	if err != nil {
		slog.Error("cannot save how a server is", "err", err)
	}
	if mine && a.State != "" && a.Wants("state") && reason != "crashed" {
		wg.Go(func() { p.tell(ctx, a, stateMessage(a.Lang, name, state, reason)) })
	}
}

// tell tries a few times, since a crash is when a message matters.
func (p *Panel) tell(ctx context.Context, a store.Alert, m alertMessage) {
	for wait := p.alertRetry; ; wait *= 3 {
		err := p.post(ctx, a.URL, m)
		if err == nil {
			return
		}
		if wait > 9*p.alertRetry || ctx.Err() != nil {
			slog.Warn("cannot send an alert", "server", a.ServerID, "err", err)
			v, _ := p.Store.Server(context.WithoutCancel(ctx), a.ServerID)
			p.record(ctx, "", v, "alert_failed", "")
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}
