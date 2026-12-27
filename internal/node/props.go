package node

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"unicode/utf16"
)

const propsFile = "server.properties"

// setProps changes the given keys in server.properties and leaves every other
// line as it is.
func setProps(root *os.Root, set map[string]string) error {
	b, err := root.ReadFile(propsFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	left := map[string]string{}
	for k, v := range set {
		left[k] = v
	}
	var out []string
	if len(b) > 0 {
		for l := range strings.SplitSeq(strings.TrimRight(string(b), "\r\n"), "\n") {
			l = strings.TrimRight(l, "\r")
			k, _, _ := strings.Cut(l, "=")
			if v, ok := left[strings.TrimSpace(k)]; ok {
				l = strings.TrimSpace(k) + "=" + escapeProp(v)
				delete(left, strings.TrimSpace(k))
			}
			out = append(out, l)
		}
	}
	for k, v := range left {
		out = append(out, k+"="+escapeProp(v))
	}
	return root.WriteFile(propsFile, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}

func escapeProp(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == ' ' && i == 0:
			b.WriteString(`\ `)
		case r < 0x20:
			b.WriteByte(' ')
		case r > 0x7e:
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&b, `\u%04X`, u)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
