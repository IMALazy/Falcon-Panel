package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/term"
)

// screen is the terminal the installer talks through. It draws in place with
// the few codes every terminal knows, and falls back to plain lines when
// nobody is watching.
type screen struct {
	once sync.Once
	in   *os.File // nil without a person at the keyboard
	keys *bufio.Reader

	mu   sync.Mutex
	text string        // the step going on, or ""
	more atomic.Value  // what is added to it, such as how far it is
	halt chan struct{} // ends its animation
	idle chan struct{} // closed when it has ended
}

var console screen

const (
	bold  = "\x1b[1m"
	dim   = "\x1b[2m"
	plain = "\x1b[0m"
	clear = "\r\x1b[2K"
)

// real says whether a person can see and answer. The input of this program
// may be a script that is piped into a shell, so it also looks for the
// terminal behind that.
func (s *screen) real() bool {
	s.once.Do(func() {
		if !term.IsTerminal(int(os.Stdout.Fd())) || !showsColours() {
			return
		}
		in := os.Stdin
		if !term.IsTerminal(int(in.Fd())) {
			var err error
			if in, err = os.OpenFile("/dev/tty", os.O_RDWR, 0); err != nil {
				return
			}
		}
		s.in, s.keys = in, bufio.NewReader(in)
	})
	return s.in != nil
}

func (s *screen) title(name, version string) {
	fmt.Printf("\n  %s%s%s %s%s%s\n", bold, name, plain, dim, version, plain)
}

// choose shows a list and returns which line the person took, or -1. Without
// a person it is the first.
func (s *screen) choose(question string, list []string) int { return s.chooseFrom(question, list, 0) }

// chooseFrom is choose, starting at a line other than the first.
func (s *screen) chooseFrom(question string, list []string, at int) int {
	if !s.real() {
		return at
	}
	if question != "" {
		fmt.Printf("\n  %s\n\n", strings.ReplaceAll(question, "\n", "\n  "))
	}
	old, err := term.MakeRaw(int(s.in.Fd()))
	if err != nil {
		return -1
	}
	fmt.Print("\x1b[?25l") // no cursor
	n := pick(s.keys, os.Stdout, list, at)
	fmt.Print("\x1b[?25h")
	term.Restore(int(s.in.Fd()), old)
	fmt.Println()
	return n
}

func pick(keys *bufio.Reader, out io.Writer, list []string, at int) int {
	draw := func() {
		for i, text := range list {
			if i == at {
				fmt.Fprintf(out, "%s  %s> %s%s\r\n", clear, bold, text, plain)
			} else {
				fmt.Fprintf(out, "%s    %s\r\n", clear, text)
			}
		}
		fmt.Fprintf(out, "%s\r\n%s  %s%s%s", clear, clear, dim, say("keys"), plain)
	}
	// Leave only the choice on the screen.
	end := func(n int) int {
		fmt.Fprintf(out, "%s\x1b[%dA", clear, len(list)+1)
		if n >= 0 {
			fmt.Fprintf(out, "%s  %s> %s%s\r\n", clear, bold, list[n], plain)
		}
		fmt.Fprint(out, "\r\x1b[J")
		return n
	}
	for draw(); ; {
		k, err := keys.ReadByte()
		if err != nil {
			return end(-1)
		}
		if k == 0x1b {
			// An arrow is Escape, a bracket and a letter, sent at once.
			if keys.Buffered() == 0 {
				return end(-1)
			}
			if b, _ := keys.ReadByte(); b != '[' && b != 'O' {
				continue
			}
			switch b, _ := keys.ReadByte(); b {
			case 'A':
				k = 'k'
			case 'B':
				k = 'j'
			}
		}
		switch {
		case k == 'k':
			at = (at + len(list) - 1) % len(list)
		case k == 'j' || k == '\t':
			at = (at + 1) % len(list)
		case k >= '1' && int(k-'0') <= len(list):
			at = int(k - '1')
		case k == '\r' || k == '\n':
			return end(at)
		case k == 3 || k == 'q': // Ctrl+C
			return end(-1)
		default:
			continue
		}
		fmt.Fprintf(out, "\x1b[%dA", len(list)+1)
		draw()
	}
}

// line reads what the person types.
func (s *screen) line(question string) string {
	if !s.real() {
		return ""
	}
	fmt.Print("  " + question)
	text, _ := s.keys.ReadString('\n')
	return strings.TrimSpace(text)
}

// step shows what is going on now; the step before it is done.
func (s *screen) step(text string) {
	s.stop(true)
	if !s.real() {
		fmt.Println("- " + text)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.more.Store("")
	s.text, s.halt, s.idle = text, make(chan struct{}), make(chan struct{})
	go func(halt, idle chan struct{}) {
		defer close(idle)
		for i := 0; ; i++ {
			fmt.Printf("%s  %c %s%s", clear, `|/-\`[i%4], text, s.more.Load())
			select {
			case <-halt:
				return
			case <-time.After(120 * time.Millisecond):
			}
		}
	}(s.halt, s.idle)
}

// note adds to the step going on.
func (s *screen) note(text string) { s.more.Store(text) }

// stop ends the step going on, if there is one.
func (s *screen) stop(ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.text == "" {
		return
	}
	close(s.halt)
	<-s.idle
	mark := bold + "+" + plain
	if !ok {
		mark = bold + "x" + plain
	}
	fmt.Printf("%s  %s %s\n", clear, mark, s.text)
	s.text = ""
}
