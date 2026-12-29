package node

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// What servers answer. The manager's test servers are of the kind Paper.
var fakeHelp = map[string]string{
	"spigot:tps":                 "TPS from last 1m, 5m, 15m: 19,4, 19,4, 19,4",
	"paper:mspt":                 "Server tick times (avg/min/max) from last 5s, 10s, 1m:\n◴ 2,9/1,3/35,6, 4,9/0,8/205,4, 4,9/0,8/205,4",
	"minecraft:list uuids":       "There are 2 of a max of 20 players online: [Admin] Siti (069a79f4-44e9-4726-a5be-fca90e38aaf5), Budi (8667ba71-b85a-4004-af54-457a9734eed7)",
	"minecraft:help":             "/ban <targets> [<reason>]\n/gamemode <gamemode> [<target>]\n/tp -> teleport\nSteve joined the game",
	"bukkit:help":                "--------- Help: Index ---------------------------\nAliases: Lists command aliases\nEssentials: All commands for Essentials\n/ban: A Mojang provided command.\n/minecraft:ban: A Mojang provided command.\n/home: §6Go to your home",
	"minecraft:help home":        "Unknown command or insufficient permissions",
	"bukkit:help home":           "--------- Help: /home ----\nDescription: Go to your home\nUsage: /home [name]",
	"minecraft:help ban Steve x": "/ban Steve x <reason>",
}

func TestCommandsComeFromTheServer(t *testing.T) {
	t.Parallel()
	m := manager(t, t.TempDir())
	i := create(t, m, "ok")
	ctx := context.Background()
	if _, err := i.commands(ctx, ""); code(err) != "wrong_state" {
		t.Fatalf("asked a server that is off: %v", err)
	}
	must(t, i.start())
	waitFor(t, i, Running)
	for _, x := range []struct {
		of   string
		want []Command
	}{
		{"", []Command{{"ban <targets> [<reason>]", ""}, {"gamemode <gamemode> [<target>]", ""}, {"home", "Go to your home"}, {"tp -> teleport", ""}}},
		{"home", []Command{{"home [name]", ""}}},
		{"ban Steve x", []Command{{"ban Steve x <reason>", ""}}},
	} {
		for range 2 { // the second answer is remembered
			got, err := i.commands(ctx, x.of)
			must(t, err)
			if !reflect.DeepEqual(got, x.want) {
				t.Errorf("%q: got %v, want %v", x.of, got, x.want)
			}
		}
	}
	if _, err := i.commands(ctx, "ban\nstop"); code(err) != "bad_command" {
		t.Errorf("a second line was let through: %v", err)
	}
	out := console(i)
	if strings.Contains(out, "/ban") || strings.Contains(out, "Essentials") || !strings.Contains(out, "Steve joined the game") {
		t.Errorf("console:\n%s", out)
	}
	must(t, i.stop(false, false))
	waitFor(t, i, Offline)
}

func TestReadHelp(t *testing.T) {
	for head, text := range map[string]string{
		"[12:00:00] [Server thread/INFO]: ": "/a", "[12:00:00 INFO]: ": "/a", "[27Dec2026 12:00:00.000] [Server thread/INFO] [net.minecraft.server.MinecraftServer/]: ": "/a",
		"[2026-12-27 12:00:00:000 INFO] ": "/a", "": "/a",
	} {
		i := &instance{}
		i.help.asking = true
		if !i.hear(head+text) || i.help.lines[0] != text {
			t.Errorf("%q: %q", head, i.help.lines)
		}
		if i.hear(head + "Steve issued server command: /a") {
			t.Errorf("%q: took a line that is no answer", head)
		}
	}
}

// Lines that real servers wrote when they were asked for help.
func TestHelpStaysOutOfTheConsole(t *testing.T) {
	i := &instance{}
	i.help.asking = true
	for _, l := range []string{
		"[19:40:25 INFO]: Use /help [n] to get page n of help.",
		"[2026-12-27 19:42:53:809 INFO] §2--- Showing help page 1 of 4 (/help <page>) ---",
		"/kick <name: target> <reason: message>",
		"§2Tip: Use the <tab> key while typing a command to auto-complete the command or its arguments",
		`[2026-12-27 19:41:23:340 ERROR] Syntax error: Unexpected "lp": at "/help >>lp<< user"`,
		"[2026-12-27 19:42:56:751 ERROR] Unknown command: gamemode. Please check that the command exists and that you have permission to use it.",
	} {
		if !i.hear(l) {
			t.Errorf("shown in the console: %s", l)
		}
	}
	for _, l := range []string{
		"[19:40:31 INFO]: [Not Secure] [Server] tes konsol",
		"[19:40:31 INFO]: <Budi> Use /help if you are lost",
		`[2026-12-27 19:41:23:340 ERROR] Syntax error: Unexpected "x": at "/time set >>x<<"`,
		"[2026-12-27 19:43:00:062 INFO] Player connected: Budi, xuid: 1",
	} {
		if i.hear(l) {
			t.Errorf("hidden from the console: %s", l)
		}
	}
}
