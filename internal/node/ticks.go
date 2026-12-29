package node

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"falcon-panel/internal/node/proc"
	"falcon-panel/internal/software"
)

// Tick is how well a server keeps up. The game wants to do 20 steps a second,
// so each may take 50 milliseconds.
type Tick struct {
	TPS  float64  `json:"tps"`
	MSPT *float64 `json:"mspt,omitempty"` // old versions of Paper do not say
}

// tickQuestions are the commands that tell, best first. The long names cannot
// be taken over by a plugin.
func tickQuestions(kind string) [][]string {
	query := []string{"tick query"} // since Minecraft 1.20.3
	switch kind {
	case software.Paper, software.Purpur:
		return [][]string{{"spigot:tps", "paper:mspt"}, {"tps", "mspt"}, query}
	case software.Forge:
		return [][]string{query, {"forge tps"}}
	case software.NeoForge:
		return [][]string{query, {"neoforge tps"}}
	case software.Vanilla, software.Fabric:
		return [][]string{query}
	}
	return nil
}

// Numbers may have a comma: Java writes them the way the system does.
const number = `(\d+(?:[.,]\d+)?)`

var (
	paperTPS    = regexp.MustCompile(`^TPS from last [^:]*: \*?` + number)
	paperMSPT   = regexp.MustCompile(`^\W*` + number + `/` + number + `/` + number + `, `)
	queryTarget = regexp.MustCompile(`^Target tick rate: ` + number)
	queryMSPT   = regexp.MustCompile(`^Average time per tick: ` + number + ` ?ms`)
	forgeOld    = regexp.MustCompile(`^Overall ?: Mean tick time: ` + number + ` ms\. Mean TPS: ` + number)
	forgeNew    = regexp.MustCompile(`^Overall ?: ` + number + ` TPS \(` + number + ` ms/tick\)`)
	tickAnswer  = regexp.MustCompile(`^(?:TPS from last |Server tick times |The game is (?:running|frozen|sprinting)|Target tick rate: |Average time per tick: |Percentiles: |Unknown (?:or incomplete )?command)|Mean tick time: | TPS \([\d.,]+ ms/tick\)|<--\[HERE\]`)
)

func isTickAnswer(s string) bool { return tickAnswer.MatchString(s) || paperMSPT.MatchString(s) }

// readTicks finds the numbers in an answer, or returns nil.
func readTicks(lines []string) *Tick {
	var tps, target, mspt float64
	num := func(s string) float64 {
		f, _ := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
		return f
	}
	for _, l := range lines {
		if m := paperTPS.FindStringSubmatch(l); m != nil {
			tps = num(m[1])
		} else if m := paperMSPT.FindStringSubmatch(l); m != nil {
			mspt = num(m[1])
		} else if m := queryTarget.FindStringSubmatch(l); m != nil {
			target = num(m[1])
		} else if m := queryMSPT.FindStringSubmatch(l); m != nil {
			mspt = num(m[1])
		} else if m := forgeOld.FindStringSubmatch(l); m != nil {
			mspt, tps = num(m[1]), num(m[2])
		} else if m := forgeNew.FindStringSubmatch(l); m != nil {
			tps, mspt = num(m[1]), num(m[2])
		}
	}
	if tps == 0 && target > 0 {
		// Minecraft itself only says how long a step takes.
		if tps = target; mspt > 0 {
			tps = min(target, 1000/mspt)
		}
	}
	if tps == 0 {
		return nil
	}
	round := func(f float64) float64 { return math.Round(f*10) / 10 }
	out := &Tick{TPS: round(tps)}
	if mspt > 0 {
		mspt = round(mspt)
		out.MSPT = &mspt
	}
	return out
}

// pace remembers, for one run of a server, how to ask it.
type pace struct {
	busy  atomic.Bool
	asked time.Time
	tried atomic.Int32 // questions it did not understand
}

// measureTicks asks a running server for its TPS while somebody looks at it.
// The answer stays out of the console, but not out of the server's log file:
// that is why nobody asks the rest of the time.
func (i *instance) measureTicks(p *proc.Process, a *pace) {
	i.mu.Lock()
	seen, state, kind := len(i.feed.subs) > 0, i.state, i.kind
	if !seen {
		i.tick, a.asked = nil, time.Time{}
	}
	i.mu.Unlock()
	all := tickQuestions(kind)
	n := int(a.tried.Load())
	if !seen || state != Running || n >= len(all) || time.Since(a.asked) < i.m.TickEvery || !a.busy.CompareAndSwap(false, true) {
		return
	}
	a.asked = time.Now()
	go func() {
		defer a.busy.Store(false)
		if !i.help.mu.TryLock() {
			return // it is answering something else
		}
		defer i.help.mu.Unlock()
		lines, err := i.ask(context.Background(), p, isTickAnswer, all[n]...)
		if err != nil || len(lines) == 0 {
			return // silence may only mean that it was too busy
		}
		t := readTicks(lines)
		if t == nil {
			a.tried.Add(1)
		}
		i.mu.Lock()
		defer i.mu.Unlock()
		if i.proc == p {
			i.tick = t
			i.publish()
		}
	}()
}
