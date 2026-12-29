// Package proc runs one server program together with everything it starts.
package proc

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Limits are what a server and everything it starts may use at most. 0 means
// no limit.
type Limits struct {
	CPU      int // percent of one processor core
	MemoryMB int
}

type Process struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	group group
	over  bool
	done  chan struct{}
	code  int
	mu    sync.Mutex // serialises writes to stdin
}

// Start runs the program. Each line it prints goes to onLine, in order.
// env is added to Falcon's own environment.
func Start(path string, args []string, dir string, env []string, limit Limits, onLine func(string)) (*Process, error) {
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	// A child that outlives the server must not keep Wait blocked.
	cmd.WaitDelay = 2 * time.Second
	out := &lines{emit: onLine}
	cmd.Stdout, cmd.Stderr = out, out
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	p := &Process{cmd: cmd, stdin: stdin, done: make(chan struct{})}
	if err := p.group.start(cmd, limit); err != nil {
		return nil, err
	}
	go func() {
		err := cmd.Wait()
		p.over = p.group.close()
		out.flush()
		p.code = cmd.ProcessState.ExitCode()
		if err != nil && p.code == 0 && !errors.Is(err, exec.ErrWaitDelay) {
			p.code = -1
		}
		close(p.done)
	}()
	return p, nil
}

func (p *Process) PID() int              { return p.cmd.Process.Pid }
func (p *Process) Done() <-chan struct{} { return p.done }

// ExitCode is valid once Done is closed.
func (p *Process) ExitCode() int { return p.code }

// OutOfMemory says whether it ran into its limit on the memory. It is valid
// once Done is closed.
func (p *Process) OutOfMemory() bool { return p.over }

func (p *Process) Send(line string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, err := io.WriteString(p.stdin, line+"\n")
	return err
}

func (p *Process) Kill() { p.group.kill(p.cmd) }

// Bedrock lists all files of a world in one line.
const maxLine = 512 << 10

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

// lines splits output into lines. A line that never ends is cut at maxLine.
type lines struct {
	buf  []byte
	emit func(string)
}

func (l *lines) Write(b []byte) (int, error) {
	n := len(b)
	for _, c := range b {
		if c == '\n' || len(l.buf) >= maxLine {
			l.flush()
			if c == '\n' {
				continue
			}
		}
		l.buf = append(l.buf, c)
	}
	return n, nil
}

func (l *lines) flush() {
	if len(l.buf) == 0 {
		return
	}
	s := strings.ToValidUTF8(string(l.buf), "\uFFFD")
	l.buf = l.buf[:0]
	if s = strings.TrimRight(ansi.ReplaceAllString(s, ""), "\r \t"); s != "" {
		l.emit(s)
	}
}
