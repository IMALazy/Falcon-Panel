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
	"strings"
	"sync"
	"syscall"
	"time"

	"falcon-panel/internal/fetch"
	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/store"
)

// Alerts tell someone outside Falcon that a server crashed, through a webhook
// they entered themselves. Nothing is sent for a server without one.

const alertEvery = 15 * time.Second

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
	Event  string `json:"event"` // "test" or "crash"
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
	test, crash, again, off string
	reasons                 map[string]string
}

var alertText = map[string]alertWords{
	"id": {
		"Pemberitahuan untuk server %s sudah aktif. Falcon mengirim pesan ke sini saat server berhenti mendadak.",
		"Server %s berhenti mendadak.", "Falcon sedang menyalakannya lagi.", "Server tetap mati sampai dinyalakan lagi.",
		map[string]string{
			"port_in_use": "Port sudah dipakai program lain.", "out_of_memory": "RAM tidak cukup.", "wrong_java": "Plugin atau server ini butuh versi Java lain.",
			"eula": "EULA belum disetujui.", "world_locked": "Dunia sedang dipakai server lain.", "java_failed": "Java tidak bisa diunduh.",
			"files_missing": "File server tidak bisa dibuka.", "start_failed": "Program server tidak bisa dijalankan.",
		},
	},
	"en": {
		"Alerts for the server %s are on. Falcon writes here when the server stops unexpectedly.",
		"The server %s stopped unexpectedly.", "Falcon is starting it again.", "It stays off until someone starts it.",
		map[string]string{
			"port_in_use": "Another program already uses the port.", "out_of_memory": "There is not enough memory.", "wrong_java": "A plugin or the server needs another version of Java.",
			"eula": "The EULA has not been accepted.", "world_locked": "Another server is using the world.", "java_failed": "Java could not be downloaded.",
			"files_missing": "The server's files could not be opened.", "start_failed": "The server program could not be started.",
		},
	},
	"es": {
		"Las alertas del servidor %s están activadas. Falcon escribe aquí cuando el servidor se detiene de forma inesperada.",
		"El servidor %s se detuvo de forma inesperada.", "Falcon lo está iniciando de nuevo.", "Seguirá apagado hasta que alguien lo inicie.",
		map[string]string{
			"port_in_use": "Otro programa ya usa el puerto.", "out_of_memory": "No hay suficiente RAM.", "wrong_java": "Un plugin o el servidor necesita otra versión de Java.",
			"eula": "No se ha aceptado el EULA.", "world_locked": "Otro servidor está usando el mundo.", "java_failed": "No se pudo descargar Java.",
			"files_missing": "No se pudieron abrir los archivos del servidor.", "start_failed": "No se pudo iniciar el programa del servidor.",
		},
	},
	"fr": {
		"Les alertes du serveur %s sont activées. Falcon écrit ici quand le serveur s’arrête de façon inattendue.",
		"Le serveur %s s’est arrêté de façon inattendue.", "Falcon le redémarre.", "Il reste éteint jusqu’à ce que quelqu’un le démarre.",
		map[string]string{
			"port_in_use": "Un autre programme utilise déjà le port.", "out_of_memory": "Il n’y a pas assez de RAM.", "wrong_java": "Un plugin ou le serveur a besoin d’une autre version de Java.",
			"eula": "Le CLUF n’a pas été accepté.", "world_locked": "Un autre serveur utilise le monde.", "java_failed": "Java n’a pas pu être téléchargé.",
			"files_missing": "Les fichiers du serveur n’ont pas pu être ouverts.", "start_failed": "Le programme du serveur n’a pas pu démarrer.",
		},
	},
	"ja": {
		"サーバー %s の通知がオンになりました。サーバーが予期せず停止すると、Falcon がここにお知らせします。",
		"サーバー %s が予期せず停止しました。", "Falcon がもう一度起動しています。", "誰かが起動するまで停止したままです。",
		map[string]string{
			"port_in_use": "別のプログラムがポートを使っています。", "out_of_memory": "メモリが足りません。", "wrong_java": "プラグインまたはサーバーに別のバージョンの Java が必要です。",
			"eula": "EULA に同意していません。", "world_locked": "別のサーバーがワールドを使っています。", "java_failed": "Java をダウンロードできませんでした。",
			"files_missing": "サーバーのファイルを開けませんでした。", "start_failed": "サーバープログラムを起動できませんでした。",
		},
	},
	"zh": {
		"服务器 %s 的通知已开启。服务器意外停止时，Falcon 会在这里发送消息。",
		"服务器 %s 意外停止。", "Falcon 正在重新启动它。", "在有人启动之前，它会保持关闭。",
		map[string]string{
			"port_in_use": "端口已被其他程序占用。", "out_of_memory": "内存不足。", "wrong_java": "某个插件或服务器需要其他版本的 Java。",
			"eula": "尚未接受 EULA。", "world_locked": "另一个服务器正在使用这个世界。", "java_failed": "无法下载 Java。",
			"files_missing": "无法打开服务器文件。", "start_failed": "服务器程序无法启动。",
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
	return httpx.OK(w, map[string]string{"host": host})
}

func (p *Panel) setAlert(w http.ResponseWriter, r *http.Request, q *request) error {
	var in struct {
		URL  string `json:"url"` // empty turns alerts off
		Lang string `json:"lang"`
	}
	if err := httpx.Read(w, r, &in); err != nil {
		return err
	}
	in.URL = strings.TrimSpace(in.URL)
	if _, ok := alertText[in.Lang]; !ok {
		in.Lang = "en"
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
	if err := p.Store.SetAlert(r.Context(), store.Alert{ServerID: q.server.ID, URL: in.URL, Lang: in.Lang, Seen: -1}); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// RunAlerts looks for new crashes until ctx is done.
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
			if _, err := p.transport(id); err != nil {
				return // the machine is off
			}
			var all []node.Status
			if p.call(ctx, id, "GET", "/servers", nil, &all) != nil {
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
				if mine && a.Seen >= 0 {
					wg.Go(func() { p.tell(ctx, a, crashMessage(a.Lang, names[a.ServerID], c)) })
				}
			}
		})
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
