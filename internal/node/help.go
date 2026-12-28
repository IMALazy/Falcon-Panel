package node

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/software"
)

// Command is something the running server understands, in the server's own
// words: "gamemode <gamemode> [<target>]".
type Command struct {
	Text  string `json:"text"`
	About string `json:"about,omitempty"`
}

// help is what a running server said about its commands. Mods and plugins add
// their own, so only the server itself knows them all.
type help struct {
	mu    sync.Mutex // one question at a time
	proc  *proc.Process
	known map[string][]Command

	// The instance's lock guards these.
	asking bool
	take   func(text string) bool // whether a line is part of the answer; nil for help
	lines  []string
	heard  time.Time
}

var (
	helpPath = regexp.MustCompile(`^[^\s/<>\x00-\x1f]+( [^\s<>\x00-\x1f]+)*$`)
	// What stands in front of a message: "[12:00:00] [Server thread/INFO]: ".
	logHead = regexp.MustCompile(`^\[[^\]]*\](?: ?\[[^\]]*\])*:? `)
	colours = regexp.MustCompile(`§.`)
	answer  = regexp.MustCompile(`^(?:/\S|- /\S|-{3,}|Usage: |Description: |Aliases: |Alias for |Bukkit: |[^:]+: All commands for |Below is a list of |No help for |Use /help |Tip: Use the <tab> key |Syntax error: Unexpected .* at "/help |Unknown (?:or incomplete )?command|.*<--\[HERE\])`)
	page    = regexp.MustCompile(`page 1 of (\d+)`)
	about   = regexp.MustCompile(`^/([^\s]+): (.+)$`)
)

// hear keeps a line that answers our question. The caller holds the lock.
func (i *instance) hear(line string) bool {
	if !i.help.asking || len(i.help.lines) >= 10000 {
		return false
	}
	text := strings.TrimSpace(colours.ReplaceAllString(line[len(logHead.FindString(line)):], ""))
	take := i.help.take
	if take == nil {
		take = answer.MatchString
	}
	if !take(text) {
		return false
	}
	i.help.lines = append(i.help.lines, text)
	i.help.heard = time.Now()
	return true
}

// ask sends commands and collects the answer, which stays out of the console.
// Nothing marks its end, so it is over once the server has gone quiet.
func (i *instance) ask(ctx context.Context, p *proc.Process, take func(string) bool, commands ...string) ([]string, error) {
	i.mu.Lock()
	i.help.asking, i.help.take, i.help.lines, i.help.heard = true, take, nil, time.Time{}
	i.mu.Unlock()
	defer func() {
		i.mu.Lock()
		i.help.asking, i.help.take, i.help.lines = false, nil, nil
		i.mu.Unlock()
	}()
	for _, c := range commands {
		if err := p.Send(c); err != nil {
			return nil, err
		}
	}
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for end := time.Now().Add(4 * time.Second); ; {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-p.Done():
			return nil, busy(Offline)
		case <-tick.C:
		}
		i.mu.Lock()
		lines, heard := i.help.lines, i.help.heard
		i.mu.Unlock()
		if time.Now().After(end) || !heard.IsZero() && time.Since(heard) > 300*time.Millisecond {
			return lines, nil
		}
	}
}

// commands lists what can be typed: every command, or how the one that starts
// with these words goes on.
func (i *instance) commands(ctx context.Context, of string) ([]Command, error) {
	if of != "" && (len(of) > 200 || !helpPath.MatchString(of)) {
		return nil, httpx.Bad("bad_command")
	}
	i.help.mu.Lock()
	defer i.help.mu.Unlock()
	i.mu.Lock()
	p, state, kind := i.proc, i.state, i.kind
	i.mu.Unlock()
	if p == nil || state != Running {
		return nil, busy(state)
	}
	if i.help.proc != p || len(i.help.known) > 500 {
		i.help.proc, i.help.known = p, map[string][]Command{}
	}
	if got, ok := i.help.known[of]; ok {
		return got, nil
	}

	if kind == software.Velocity {
		return proxyCommands(of), nil
	}
	question := []string{"help"}
	if kind == software.Paper || kind == software.Purpur {
		// Plugins may replace the plain one. Only the first knows the details of
		// Minecraft's own commands, and only the second knows the plugins'.
		question = []string{"minecraft:help", "bukkit:help"}
		if strings.Contains(of, " ") {
			question = question[:1]
		}
	}
	for n := range question {
		question[n] = strings.TrimSpace(question[n] + " " + of)
	}
	lines, err := i.ask(ctx, p, nil, question...)
	if err != nil {
		return nil, err
	}
	// Bedrock and old versions answer page by page.
	if of == "" {
		for _, l := range lines {
			if m := page.FindStringSubmatch(l); m != nil {
				var rest []string
				for n, _ := strconv.Atoi(m[1]); n > 1 && len(rest) < 50; n-- {
					rest = append(rest, "help "+strconv.Itoa(n))
				}
				if len(rest) > 0 {
					more, err := i.ask(ctx, p, nil, rest...)
					if err != nil {
						return nil, err
					}
					lines = append(lines, more...)
				}
				break
			}
		}
	}
	out := readHelp(lines, of == "")
	if len(lines) > 0 {
		i.help.known[of] = out // silence may only mean that it was too busy
	}
	return out, nil
}

// readHelp finds the commands in an answer. The whole list has every command
// once, with the most that was said about it.
func readHelp(lines []string, whole bool) []Command {
	out := []Command{}
	at := map[string]int{}
	for _, l := range lines {
		l = strings.TrimPrefix(strings.TrimPrefix(l, "- "), "Usage: ")
		if !strings.HasPrefix(l, "/") {
			continue
		}
		c := Command{Text: l[1:]}
		if m := about.FindStringSubmatch(l); m != nil {
			c = Command{m[1], m[2]}
			if c.About == "A Mojang provided command." {
				c.About = ""
			}
		}
		key := c.Text
		if whole {
			key, _, _ = strings.Cut(key, " ")
		}
		if n, ok := at[key]; !ok {
			at[key] = len(out)
			out = append(out, c)
		} else {
			if len(c.Text) > len(out[n].Text) {
				out[n].Text = c.Text
			}
			if out[n].About == "" {
				out[n].About = c.About
			}
		}
	}
	if whole {
		// "minecraft:ban" is only another name of "ban".
		out = slices.DeleteFunc(out, func(c Command) bool {
			name, _, _ := strings.Cut(c.Text, " ")
			_, short, long := strings.Cut(name, ":")
			_, ok := at[short]
			return long && ok
		})
		slices.SortFunc(out, func(a, b Command) int { return strings.Compare(a.Text, b.Text) })
	}
	return out
}
