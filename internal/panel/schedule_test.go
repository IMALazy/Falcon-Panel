package panel

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"falcon-panel/internal/store"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func TestDue(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	ctx := context.Background()
	for _, v := range []store.Schedule{
		{Name: "malam", Cron: "0 4 * * *", Enabled: true},
		{Name: "tiap menit", Cron: "* * * * *", Enabled: true},
		{Name: "mati", Cron: "* * * * *"},
	} {
		v.ServerID, v.Action = id, "stop"
		if _, err := e.p.Store.CreateSchedule(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ last, now, run, missed string }{
		{"2026-12-27 03:58:00", "2026-12-27 03:59:00", "tiap menit", ""},
		{"2026-12-27 03:59:00", "2026-12-27 04:00:00", "malam,tiap menit", ""},
		{"2026-12-27 04:00:00", "2026-12-27 04:00:30", "", ""},
		{"2026-12-27 01:00:00", "2026-12-27 12:00:20", "tiap menit", "malam"},
		{"2026-01-01 00:00:00", "2026-12-27 04:01:00", "malam,tiap menit", ""},
	} {
		before, _ := e.p.Store.Activities(ctx, "", 0, 100)
		var run, missed []string
		start := time.Now()
		for _, v := range e.p.due(ctx, at(tc.last), at(tc.now)) {
			run = append(run, v.Name)
		}
		if time.Since(start) > time.Second {
			t.Errorf("%s: slow", tc.now)
		}
		after, _ := e.p.Store.Activities(ctx, "", 0, 100)
		for _, a := range after[:len(after)-len(before)] {
			missed = append(missed, a.Detail)
		}
		if strings.Join(run, ",") != tc.run || strings.Join(missed, ",") != tc.missed {
			t.Errorf("%s: ran %v, missed %v", tc.now, run, missed)
		}
	}
}

func TestScheduleInput(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	path := "/api/servers/" + e.newServer() + "/schedules"
	body := `{"name":"Backup","cron":"%s","action":"%s","command":"%s","keep":%d,"enabled":true}`
	for _, c := range []string{"", "* * * *", "@every 1s", "TZ=UTC 0 0 * * *", "0 0 30 2 *", "99 * * * *", "* * * * * *"} {
		e.want(400, "bad_cron", "POST", path, fmt.Sprintf(body, c, "backup", "", 5))
	}
	e.want(400, "bad_keep", "POST", path, fmt.Sprintf(body, "0 4 * * *", "backup", "", 0))
	e.want(400, "bad_command", "POST", path, fmt.Sprintf(body, "0 4 * * *", "command", "a\\nb", 0))
	e.want(400, "bad_request", "POST", path, fmt.Sprintf(body, "0 4 * * *", "hapus", "", 0))
	v := e.want(201, "", "POST", path, fmt.Sprintf(body, "0 4 * * *", "backup", "", 5))
	if v["next_run"].(float64) < float64(time.Now().UnixMilli()) {
		t.Fatalf("%v", v)
	}
	e.want(200, "", "PUT", path+"/1", fmt.Sprintf(body, "0 5 * * *", "restart", "", 0))
	e.want(404, "no_such_schedule", "PUT", path+"/9", fmt.Sprintf(body, "0 5 * * *", "restart", "", 0))
	e.want(204, "", "DELETE", path+"/1", "")
}

func TestScheduleNeedsThePermissionOfItsAction(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	c, uid := e.guest()
	path := "/api/servers/" + id + "/schedules"
	stop := `{"name":"x","cron":"0 4 * * *","action":"stop","enabled":true}`
	e.want(201, "", "POST", path, stop)
	e.want(204, "", "PUT", "/api/servers/"+id+"/access/"+uid, `{"perms":["schedules","backups"]}`)
	for _, r := range [][3]string{{"POST", path, stop}, {"PUT", path + "/1", strings.Replace(stop, "stop", "backup", 1)}, {"DELETE", path + "/1", ""}, {"POST", path + "/1/run", ""}} {
		if got, _ := e.do(c, r[0], r[1], r[2]); got != 403 {
			t.Errorf("%s %s: %d", r[0], r[1], got)
		}
	}
	if got, _ := e.do(c, "POST", path, `{"name":"b","cron":"0 4 * * *","action":"backup","keep":3,"enabled":true}`); got != 201 {
		t.Errorf("backup schedule: %d", got)
	}
}

func TestRunSchedule(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.admin()
	id := e.newServer()
	ctx := context.Background()
	for _, tc := range []struct{ state, action, code, call string }{
		{"offline", "restart", "server_off", ""},
		{"offline", "command", "server_off", ""},
		{"offline", "stop", "", ""},
		{"running", "start", "", ""},
		{"running", "restart", "", `/power {"action":"restart"}`},
		{"running", "command", "", `/command {"command":"say hi"}`},
		{"offline", "backup", "", `/backups {"auto":true,"keep":3,"wait":true}`},
	} {
		e.mu.Lock()
		e.state, e.calls = tc.state, nil
		e.mu.Unlock()
		v := store.Schedule{ServerID: id, Name: tc.action, Cron: "0 0 * * *", Action: tc.action, Command: "say hi", Keep: 3}
		v.ID, _ = e.p.Store.CreateSchedule(ctx, v)
		e.p.runSchedule(ctx, v, "")
		got, _ := e.p.Store.Schedule(ctx, id, v.ID)
		call := strings.Join(e.calls, "")
		if got.LastError != tc.code || got.LastRun.IsZero() || !strings.HasSuffix(call, tc.call) || (tc.call == "") != (call == "") {
			t.Errorf("%s while %s: code %q, node saw %q", tc.action, tc.state, got.LastError, call)
		}
	}
}
