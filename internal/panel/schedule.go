package panel

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node"
	"falcon-panel/internal/store"
)

type scheduleView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Cron      string `json:"cron"`
	Action    string `json:"action"`
	Command   string `json:"command"`
	Keep      int    `json:"keep"`
	Enabled   bool   `json:"enabled"`
	LastRun   int64  `json:"last_run"`
	LastError string `json:"last_error"`
	NextRun   int64  `json:"next_run"`
}

type scheduleInput struct {
	Name    string `json:"name"`
	Cron    string `json:"cron"`
	Action  string `json:"action"`
	Command string `json:"command"`
	Keep    int    `json:"keep"`
	Enabled bool   `json:"enabled"`
}

// needs is the permission behind each action: a schedule must not let someone
// do through Falcon what they may not do themselves.
var needs = map[string]string{
	"command": sendCommands,
	"start":   usePower,
	"stop":    usePower,
	"restart": usePower,
	"backup":  useBackups,
}

var cronChars = regexp.MustCompile(`^[0-9A-Za-z*/,\- ]+$`)

func parseCron(s string) (cron.Schedule, error) {
	bad := httpx.Bad("bad_cron")
	if !cronChars.MatchString(s) || len(strings.Fields(s)) != 5 {
		return nil, bad
	}
	c, err := cron.ParseStandard(s)
	if err != nil || c.Next(time.Now()).IsZero() { // such as 30 February
		return nil, bad
	}
	return c, nil
}

func showSchedule(v store.Schedule) scheduleView {
	out := scheduleView{ID: v.ID, Name: v.Name, Cron: v.Cron, Action: v.Action, Command: v.Command, Keep: v.Keep, Enabled: v.Enabled, LastError: v.LastError}
	if !v.LastRun.IsZero() {
		out.LastRun = v.LastRun.UnixMilli()
	}
	if c, err := parseCron(v.Cron); err == nil && v.Enabled {
		out.NextRun = c.Next(time.Now()).UnixMilli()
	}
	return out
}

func (p *Panel) listSchedules(w http.ResponseWriter, r *http.Request, q *request) error {
	list, err := p.Store.Schedules(r.Context(), q.server.ID)
	if err != nil {
		return err
	}
	_, offset := time.Now().Zone()
	out := struct {
		Offset    int            `json:"utc_offset"` // minutes, of the panel's clock
		Schedules []scheduleView `json:"schedules"`
	}{offset / 60, []scheduleView{}}
	for _, v := range list {
		out.Schedules = append(out.Schedules, showSchedule(v))
	}
	return httpx.OK(w, out)
}

func mayRun(q *request, action string) error {
	if !slices.Contains(q.perms, needs[action]) {
		return httpx.Err(http.StatusForbidden, "forbidden")
	}
	return nil
}

func readSchedule(w http.ResponseWriter, r *http.Request, q *request) (store.Schedule, error) {
	var in scheduleInput
	var v store.Schedule
	if err := httpx.Read(w, r, &in); err != nil {
		return v, err
	}
	name, err := checkName(in.Name)
	if err != nil {
		return v, err
	}
	if needs[in.Action] == "" {
		return v, httpx.Bad("bad_request")
	}
	if err := mayRun(q, in.Action); err != nil {
		return v, err
	}
	if _, err := parseCron(in.Cron); err != nil {
		return v, err
	}
	v = store.Schedule{ServerID: q.server.ID, Name: name, Cron: strings.Join(strings.Fields(in.Cron), " "), Action: in.Action, Enabled: in.Enabled}
	switch in.Action {
	case "command":
		v.Command = strings.TrimSpace(in.Command)
		if v.Command == "" || len(v.Command) > 1000 || strings.ContainsAny(v.Command, "\r\n\x00") {
			return v, httpx.Bad("bad_command")
		}
	case "backup":
		if v.Keep = in.Keep; v.Keep < 1 || v.Keep > 100 {
			return v, httpx.Bad("bad_keep")
		}
	}
	q.note = v.Name
	return v, nil
}

func (p *Panel) createSchedule(w http.ResponseWriter, r *http.Request, q *request) error {
	v, err := readSchedule(w, r, q)
	if err != nil {
		return err
	}
	if v.ID, err = p.Store.CreateSchedule(r.Context(), v); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, showSchedule(v))
}

// oneSchedule loads the schedule in the path and checks that the user may
// handle its action.
func (p *Panel) oneSchedule(r *http.Request, q *request) (store.Schedule, error) {
	id, _ := strconv.ParseInt(r.PathValue("schedule"), 10, 64)
	v, err := p.Store.Schedule(r.Context(), q.server.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return v, httpx.Err(http.StatusNotFound, "no_such_schedule")
	}
	if err != nil {
		return v, err
	}
	q.note = v.Name
	return v, mayRun(q, v.Action)
}

func (p *Panel) updateSchedule(w http.ResponseWriter, r *http.Request, q *request) error {
	old, err := p.oneSchedule(r, q)
	if err != nil {
		return err
	}
	v, err := readSchedule(w, r, q)
	if err != nil {
		return err
	}
	v.ID = old.ID
	if err := p.Store.UpdateSchedule(r.Context(), v); err != nil {
		return err
	}
	v.LastRun, v.LastError = old.LastRun, old.LastError
	return httpx.OK(w, showSchedule(v))
}

func (p *Panel) deleteSchedule(w http.ResponseWriter, r *http.Request, q *request) error {
	v, err := p.oneSchedule(r, q)
	if err != nil {
		return err
	}
	if err := p.Store.DeleteSchedule(r.Context(), q.server.ID, v.ID); err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (p *Panel) runScheduleNow(w http.ResponseWriter, r *http.Request, q *request) error {
	v, err := p.oneSchedule(r, q)
	if err != nil {
		return err
	}
	go p.runSchedule(context.WithoutCancel(r.Context()), v, q.user.Username)
	return httpx.NoContent(w)
}

// ---- running ----

const (
	seenKey = "schedules_seen" // when the clock was last looked at
	tooLate = 90 * time.Second
)

// RunSchedules looks at the clock every minute until ctx is done.
func (p *Panel) RunSchedules(ctx context.Context) {
	last := time.Now()
	if s, err := p.Store.Setting(ctx, seenKey); err == nil {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n < last.Unix() {
			last = time.Unix(n, 0)
		}
	}
	saved := time.Time{}
	for {
		now := time.Now()
		for _, v := range p.due(ctx, last, now) {
			go p.runSchedule(ctx, v, "")
		}
		last = now
		if now.Sub(saved) > 5*time.Minute || ctx.Err() != nil {
			saved = now
			if err := p.Store.SetSetting(context.WithoutCancel(ctx), seenKey, strconv.FormatInt(now.Unix(), 10)); err != nil {
				slog.Error("cannot save the schedule clock", "err", err)
			}
		}
		if ctx.Err() != nil {
			return
		}
		// Round drops the monotonic clock, which stands still while a laptop sleeps.
		next := now.Round(0).Truncate(time.Minute).Add(time.Minute)
		select {
		case <-ctx.Done():
		case <-time.After(time.Until(next)):
		}
	}
}

// due returns the schedules to run for the time since last. One whose moment
// is long past, because Falcon was off or the machine slept, is only noted:
// a restart planned for the night must not hit players at noon.
func (p *Panel) due(ctx context.Context, last, now time.Time) (run []store.Schedule) {
	list, err := p.Store.Schedules(ctx, "")
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("cannot read schedules", "err", err)
		}
		return nil
	}
	for _, v := range list {
		if !v.Enabled {
			continue
		}
		c, err := parseCron(v.Cron)
		if err != nil {
			continue
		}
		missed := false
		for at := c.Next(last); !at.IsZero() && !at.After(now); at = c.Next(at) {
			if now.Sub(at) <= tooLate {
				run = append(run, v)
				missed = false
				break
			}
			missed = true
			// Skip ahead instead of walking through weeks of minutes.
			if late := now.Add(-tooLate); at.Before(late) {
				at = late.Add(-time.Second)
			}
		}
		if missed {
			s, _ := p.Store.Server(ctx, v.ServerID)
			p.record(ctx, "", s, "schedule_missed", v.Name)
		}
	}
	return run
}

func (p *Panel) runSchedule(ctx context.Context, v store.Schedule, user string) {
	ctx, cancel := context.WithTimeout(ctx, longJob)
	defer cancel()
	s, err := p.Store.Server(ctx, v.ServerID)
	if err != nil {
		return // deleted in the meantime
	}
	started := time.Now()
	code := ""
	if err := p.perform(ctx, s, v); err != nil {
		code = "internal"
		var h *httpx.Error
		if errors.As(err, &h) {
			code = h.Code
		}
		slog.Warn("schedule failed", "server", s.ID, "schedule", v.Name, "err", err)
	}
	done := context.WithoutCancel(ctx)
	if err := p.Store.ScheduleRan(done, v.ID, started, code); err != nil {
		slog.Error("cannot save the schedule's result", "err", err)
	}
	action := "schedule_run"
	if code != "" {
		action = "schedule_failed"
	}
	p.record(done, user, s, action, v.Name)
	if code != "" && code != "server_off" && code != "cancelled" {
		p.tellSchedule(done, s, v, code)
	}
}

func (p *Panel) perform(ctx context.Context, s store.Server, v store.Schedule) error {
	base := "/servers/" + s.ID
	if m := p.moveOf(s.ID); m != nil && m.Error == "" {
		return errMoving
	}
	if v.Action == "backup" {
		return p.call(ctx, s.NodeID, "POST", base+"/backups", node.BackupRequest{Auto: true, Keep: v.Keep, Wait: true}, nil)
	}
	var st node.Status
	if err := p.call(ctx, s.NodeID, "GET", base, nil, &st); err != nil {
		return err
	}
	on := st.State == node.Running || st.State == node.Starting
	switch {
	case st.State == node.Asleep && v.Action == "restart":
		return nil // it starts afresh when it wakes
	case st.State == node.Asleep && v.Action == "stop":
		on = true // or it would still wake
	}
	switch {
	case v.Action == "start" && on, v.Action == "stop" && !on:
		return nil // already as it should be
	case v.Action != "start" && !on:
		// Someone turned it off on purpose; a restart must not turn it on.
		return httpx.Err(http.StatusConflict, "server_off")
	case v.Action == "command":
		return p.call(ctx, s.NodeID, "POST", base+"/command", node.CommandRequest{Command: v.Command}, nil)
	}
	return p.call(ctx, s.NodeID, "POST", base+"/power", node.PowerRequest{Action: v.Action}, nil)
}
