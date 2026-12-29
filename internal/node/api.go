package node

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/software"
)

type Info struct {
	OS        string  `json:"os"`
	Arch      string  `json:"arch"`
	Hostname  string  `json:"hostname"`
	CPUs      int     `json:"cpus"`
	CPU       float64 `json:"cpu"`
	MemTotal  uint64  `json:"mem_total"`
	MemUsed   uint64  `json:"mem_used"`
	DiskTotal uint64  `json:"disk_total"`
	DiskFree  uint64  `json:"disk_free"`
	Bedrock   bool    `json:"bedrock"`   // whether Bedrock servers run here
	CPULimit  bool    `json:"cpu_limit"` // whether a limit on the CPU is more than advice
	MemLimit  bool    `json:"mem_limit"` // whether the system itself holds servers to a limit on the memory
}

type CreateRequest struct {
	Spec  Spec           `json:"spec"`
	Build software.Build `json:"build"`
	Start bool           `json:"start"`
	Pack  *PackInstall   `json:"pack,omitempty"`
	// Import waits for the files of another server instead of installing one.
	Import bool `json:"import,omitempty"`
	// Upload is an archive with the files to start from.
	Upload string `json:"upload,omitempty"`
}

type PowerRequest struct {
	Action string `json:"action"`
}

type CommandRequest struct {
	Command string `json:"command"`
}

type InstallRequest struct {
	Build software.Build `json:"build"`
	Pack  *PackInstall   `json:"pack,omitempty"`
}

// Handler serves the panel. Only the tunnel may reach it: it does no
// permission checks of its own.
func (m *Manager) Handler() http.Handler {
	mux := http.NewServeMux()
	h := func(pattern string, f httpx.Handler) { mux.Handle(pattern, f) }
	one := func(pattern string, f func(http.ResponseWriter, *http.Request, *instance) error) {
		h(pattern, func(w http.ResponseWriter, r *http.Request) error {
			i, err := m.get(r.PathValue("id"))
			if err != nil {
				return err
			}
			return f(w, r, i)
		})
	}
	h("GET /info", m.info)
	h("GET /ports/suggest", func(w http.ResponseWriter, r *http.Request) error {
		from, _ := strconv.Atoi(r.URL.Query().Get("from"))
		p, err := m.SuggestPort(r.URL.Query().Get("kind"), from)
		if err != nil {
			return err
		}
		return httpx.OK(w, map[string]int{"port": p})
	})
	h("GET /servers", func(w http.ResponseWriter, _ *http.Request) error {
		out := []Status{}
		for _, i := range m.all() {
			i.mu.Lock()
			i.findIcon()
			out = append(out, i.status())
			i.mu.Unlock()
		}
		return httpx.OK(w, out)
	})
	h("PUT /servers/{id}", func(w http.ResponseWriter, r *http.Request) error {
		var q CreateRequest
		if err := httpx.Read(w, r, &q); err != nil {
			return err
		}
		if q.Import {
			if err := m.expect(r.PathValue("id"), q.Spec, q.Build); err != nil {
				return err
			}
			return httpx.NoContent(w)
		}
		if q.Upload != "" {
			if err := m.Import(r.PathValue("id"), q.Spec, q.Build, q.Upload, q.Start); err != nil {
				return err
			}
			return httpx.NoContent(w)
		}
		if err := m.Create(r.PathValue("id"), q.Spec, q.Build, q.Pack, q.Start); err != nil {
			return err
		}
		return httpx.NoContent(w)
	})
	h("PATCH /servers/{id}", func(w http.ResponseWriter, r *http.Request) error {
		var s Spec
		if err := httpx.Read(w, r, &s); err != nil {
			return err
		}
		if err := m.Update(r.PathValue("id"), s); err != nil {
			return err
		}
		return httpx.NoContent(w)
	})
	h("DELETE /servers/{id}", func(w http.ResponseWriter, r *http.Request) error {
		if err := m.Delete(r.PathValue("id")); err != nil {
			return err
		}
		return httpx.NoContent(w)
	})
	h("POST /packs", m.inspectPack)
	h("POST /uploads", m.takeUpload)
	h("DELETE /uploads/{upload}", func(w http.ResponseWriter, r *http.Request) error {
		if id := r.PathValue("upload"); validUpload.MatchString(id) {
			m.dropUpload(id)
		}
		return httpx.NoContent(w)
	})
	one("GET /servers/{id}", func(w http.ResponseWriter, _ *http.Request, i *instance) error {
		i.mu.Lock()
		i.findIcon()
		s := i.status()
		i.mu.Unlock()
		return httpx.OK(w, s)
	})
	one("POST /servers/{id}/install", func(w http.ResponseWriter, r *http.Request, i *instance) error {
		var q InstallRequest
		if err := httpx.Read(w, r, &q); err != nil {
			return err
		}
		if err := i.install(q.Build, q.Pack, false); err != nil {
			return err
		}
		return httpx.NoContent(w)
	})
	one("POST /servers/{id}/power", func(w http.ResponseWriter, r *http.Request, i *instance) error {
		var q PowerRequest
		if err := httpx.Read(w, r, &q); err != nil {
			return err
		}
		var err error
		switch q.Action {
		case "start":
			err = i.start()
		case "stop":
			err = i.stop(false, false)
		case "restart":
			err = i.stop(true, false)
		case "kill":
			err = i.kill()
		default:
			err = httpx.Bad("bad_action")
		}
		if err != nil {
			return err
		}
		return httpx.NoContent(w)
	})
	one("POST /servers/{id}/command", func(w http.ResponseWriter, r *http.Request, i *instance) error {
		var q CommandRequest
		if err := httpx.Read(w, r, &q); err != nil {
			return err
		}
		if err := i.command(q.Command); err != nil {
			return err
		}
		return httpx.NoContent(w)
	})
	one("GET /servers/{id}/commands", func(w http.ResponseWriter, r *http.Request, i *instance) error {
		list, err := i.commands(r.Context(), r.URL.Query().Get("of"))
		if err != nil {
			return err
		}
		return httpx.OK(w, list)
	})
	one("GET /servers/{id}/players", func(w http.ResponseWriter, r *http.Request, i *instance) error {
		list, err := i.online(r.Context())
		if err != nil {
			return err
		}
		return httpx.OK(w, list)
	})
	one("GET /servers/{id}/ws", watchSocket)
	one("GET /servers/{id}/files", listFiles)
	one("POST /servers/{id}/files", changeFiles)
	one("GET /servers/{id}/search", searchFiles)
	one("GET /servers/{id}/file", readFile)
	one("PUT /servers/{id}/file", writeFile)
	one("GET /servers/{id}/zip", zipFolder)
	one("GET /servers/{id}/usage", usage)
	one("GET /servers/{id}/sftp", serveSFTP)
	one("GET /servers/{id}/backups", listBackups)
	one("POST /servers/{id}/backups", createBackup)
	one("POST /servers/{id}/backups/cancel", cancelBackup)
	one("GET /servers/{id}/backups/{backup}", downloadBackup)
	one("DELETE /servers/{id}/backups/{backup}", deleteBackup)
	one("POST /servers/{id}/backups/{backup}/restore", restoreBackup)
	one("GET /servers/{id}/addons", listAddons)
	one("GET /servers/{id}/addons/icon", addonIcon)
	one("POST /servers/{id}/addons", installAddons)
	one("POST /servers/{id}/addons/change", changeAddons)
	one("GET /servers/{id}/icon", getIcon)
	one("PUT /servers/{id}/icon", putIcon)
	one("DELETE /servers/{id}/icon", deleteIcon)
	one("GET /servers/{id}/export", exportServer)
	one("PUT /servers/{id}/import", importServer)
	one("POST /servers/{id}/arrive", arrive)
	one("PUT /servers/{id}/proxy", setProxied)
	one("PUT /servers/{id}/behind", setBehind)
	one("GET /servers/{id}/props", getProps)
	one("PATCH /servers/{id}/props", patchProps)
	return mux
}

func (m *Manager) info(w http.ResponseWriter, _ *http.Request) error {
	n := Info{OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), Bedrock: runsBedrock(), CPULimit: proc.CanLimit(), MemLimit: proc.CanLimitMemory()}
	n.Hostname, _ = os.Hostname()
	if c, err := cpu.Percent(0, false); err == nil && len(c) == 1 {
		n.CPU = c[0]
	}
	if v, err := mem.VirtualMemory(); err == nil {
		n.MemTotal, n.MemUsed = v.Total, v.Total-v.Available
	}
	if d, err := disk.Usage(m.files); err == nil {
		n.DiskTotal, n.DiskFree = d.Total, d.Free
	}
	return httpx.OK(w, n)
}

// watchSocket sends the recent past, then everything new. It sends at most
// ten messages a second, however fast the server logs. With lines=0 the
// console output is left out, for users who may only see the server's state.
func watchSocket(w http.ResponseWriter, r *http.Request, i *instance) error {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil // Accept has answered already
	}
	defer ws.CloseNow()
	ctx := ws.CloseRead(r.Context())

	i.mu.Lock()
	s := i.status()
	first := Event{Status: &s, Lines: append([]Line{}, i.feed.lines...), Stats: append([]Sample{}, i.feed.stats...)}
	ch := i.feed.subscribe()
	i.mu.Unlock()
	defer func() {
		i.mu.Lock()
		i.feed.unsubscribe(ch)
		i.mu.Unlock()
	}()

	quiet := r.URL.Query().Get("lines") == "0"
	send := func(e Event) error {
		if quiet {
			e.Lines = nil
		}
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return ws.Write(ctx, websocket.MessageText, b)
	}
	if send(first) != nil {
		return nil
	}
	beat := time.NewTicker(30 * time.Second)
	defer beat.Stop()
	for {
		var e Event
		select {
		case <-ctx.Done():
			return nil
		case <-beat.C:
			if send(Event{}) != nil {
				return nil
			}
			continue
		case v, ok := <-ch:
			if !ok {
				ws.Close(websocket.StatusTryAgainLater, "")
				return nil
			}
			e = v
		}
		time.Sleep(100 * time.Millisecond)
		for more := true; more; {
			select {
			case v, ok := <-ch:
				if !ok {
					more = false
					break
				}
				if v.Status != nil {
					e.Status = v.Status
				}
				e.Lines = append(e.Lines, v.Lines...)
				e.Stats = append(e.Stats, v.Stats...)
			default:
				more = false
			}
		}
		if send(e) != nil {
			return nil
		}
	}
}
