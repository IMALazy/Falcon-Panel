package panel

import (
	"context"
	"net/http"
	"strings"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/service"
	"falcon-panel/internal/updates"
)

// findUpdate says whether a newer Falcon has been published. The panel cannot
// install it: its account may not change programs, and that should stay so.
func (p *Panel) findUpdate(w http.ResponseWriter, r *http.Request, _ *request) error {
	if p.Release == "" {
		return httpx.Err(http.StatusConflict, "no_release")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	next, err := updates.Latest(ctx, p.HTTP, p.Release)
	if err != nil {
		return &httpx.Error{Status: http.StatusBadGateway, Code: "update_check_failed", Detail: err.Error()}
	}
	out := struct {
		Latest  string `json:"latest"`
		Newer   bool   `json:"newer"`
		Page    string `json:"page"`    // what is new in it, or ""
		Command string `json:"command"` // installs it, or "" if this is no installed service
	}{Latest: next.Version, Newer: updates.Older(p.Version, next.Version)}
	if site, ok := strings.CutSuffix(p.Release, "/latest/download"); ok {
		out.Page = site + "/tag/v" + next.Version
	}
	if service.Installed() {
		out.Command = service.AsRoot("falcon update")
	}
	return httpx.OK(w, out)
}
