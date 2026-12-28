package node

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"falcon-panel/internal/httpx"
	"falcon-panel/internal/software"
)

var (
	// "There are 2 of a max of 20 players online: a, b", or "There are 2/20
	// players online:" with the names on the next line.
	listHead = regexp.MustCompile(`^There are \d+(?: ?/ ?| of a max(?: of)? )\d+ players online:(.*)$`)
	// "Budi (069a79f4-44e9-4726-a5be-fca90e38aaf5)", without a team's prefix.
	listUUID = regexp.MustCompile(`^(.+?) \([0-9a-fA-F-]{32,36}\)$`)
)

// readList returns a filter that takes the answer to "list", and the place
// where the names end up. known says whether there was an answer.
func readList() (take func(string) bool, names func() (out []string, known bool)) {
	var text string
	heard, next := false, false
	take = func(s string) bool {
		if m := listHead.FindStringSubmatch(s); m != nil && !heard {
			heard, text = true, strings.TrimSpace(m[1])
			next = text == "" && !strings.HasPrefix(s, "There are 0")
			return true
		}
		if next {
			next, text = false, s
			return true
		}
		return false
	}
	names = func() ([]string, bool) {
		out := []string{}
		for _, n := range strings.Split(text, ",") {
			n = strings.TrimSpace(n)
			if m := listUUID.FindStringSubmatch(n); m != nil {
				n = m[1]
			}
			if n != "" {
				out = append(out, n)
			}
		}
		slices.SortFunc(out, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
		return out, heard
	}
	return take, names
}

// online asks the running server who is playing. Names seen in the console
// would miss everyone who joined before the lines that are kept.
func (i *instance) online(ctx context.Context) ([]string, error) {
	i.help.mu.Lock()
	defer i.help.mu.Unlock()
	i.mu.Lock()
	p, state, kind := i.proc, i.state, i.kind
	i.mu.Unlock()
	if p == nil || state != Running {
		return nil, busy(state)
	}
	// Plugins replace the plain "list" with one of their own.
	questions := []string{"list uuids", "list"}
	switch kind {
	case software.Paper, software.Purpur:
		questions = []string{"minecraft:list uuids", "minecraft:list"}
	case software.Bedrock:
		questions = questions[1:]
	case software.Velocity:
		return nil, httpx.Err(http.StatusConflict, "no_player_list")
	}
	for _, q := range questions {
		take, names := readList()
		if _, err := i.ask(ctx, p, take, q); err != nil {
			return nil, err
		}
		i.mu.Lock()
		out, known := names()
		i.mu.Unlock()
		if known {
			return out, nil
		}
	}
	return nil, httpx.Err(http.StatusBadGateway, "no_player_list")
}
