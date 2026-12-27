package node

import (
	"strings"
	"time"
)

// Line is one console line. Kind "sys" marks a message from Falcon: its text
// is a code the interface translates. Kind "cmd" marks a command a user sent.
type Line struct {
	N    int64  `json:"n"`
	Time int64  `json:"t"`
	Text string `json:"s"`
	Kind string `json:"k,omitempty"`
}

const (
	keepLines   = 1000
	keepSamples = 200
)

type Sample struct {
	Time   int64   `json:"t"`
	CPU    float64 `json:"cpu"` // percent of the whole machine
	Memory uint64  `json:"mem"` // bytes
}

// Event is what a watching browser receives.
type Event struct {
	Status *Status  `json:"status,omitempty"`
	Lines  []Line   `json:"lines,omitempty"`
	Stats  []Sample `json:"stats,omitempty"`
}

// feed keeps recent output and passes new output on. The instance's lock
// guards it.
type feed struct {
	next  int64
	lines []Line
	stats []Sample
	subs  map[chan Event]struct{}
}

func (f *feed) line(kind, text string) {
	const most = 8 << 10
	if len(text) > most {
		text = strings.ToValidUTF8(text[:most], "") + "..."
	}
	f.next++
	l := Line{f.next, time.Now().UnixMilli(), text, kind}
	if len(f.lines) >= keepLines+keepLines/4 {
		f.lines = append(f.lines[:0], f.lines[len(f.lines)-keepLines+1:]...)
	}
	f.lines = append(f.lines, l)
	f.send(Event{Lines: []Line{l}})
}

func (f *feed) sample(s Sample) {
	if len(f.stats) >= keepSamples {
		f.stats = append(f.stats[:0], f.stats[1:]...)
	}
	f.stats = append(f.stats, s)
	f.send(Event{Stats: []Sample{s}})
}

// send drops a watcher that cannot keep up. Its browser reconnects and gets
// the recent lines again.
func (f *feed) send(e Event) {
	for ch := range f.subs {
		select {
		case ch <- e:
		default:
			delete(f.subs, ch)
			close(ch)
		}
	}
}

func (f *feed) subscribe() chan Event {
	ch := make(chan Event, 2048)
	if f.subs == nil {
		f.subs = map[chan Event]struct{}{}
	}
	f.subs[ch] = struct{}{}
	return ch
}

func (f *feed) unsubscribe(ch chan Event) {
	if _, ok := f.subs[ch]; ok {
		delete(f.subs, ch)
		close(ch)
	}
}

func (f *feed) closeAll() {
	for ch := range f.subs {
		f.unsubscribe(ch)
	}
}
