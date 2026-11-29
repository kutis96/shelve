package liquid

import (
	"fmt"
	"strings"
)

type tokenKind int

const (
	tkText tokenKind = iota
	tkOutput
	tkAction
)

type token struct {
	kind tokenKind
	text string // tkText: literal text; otherwise the inner {{...}} / {%...%} content, trimmed
	pos  int    // offset in source, for error messages
}

// lex splits a template into tokens. Comments ({# ... #}) are dropped.
func lex(src string) ([]token, error) {
	var out []token
	i, start := 0, 0
	for i < len(src) {
		switch {
		case strings.HasPrefix(src[i:], "{{"):
			end := strings.Index(src[i+2:], "}}")
			if end < 0 {
				return nil, fmt.Errorf("liquid: unclosed output tag at offset %d", i)
			}
			flushText(&out, src, start, i)
			out = append(out, token{tkOutput, strings.TrimSpace(src[i+2 : i+2+end]), i})
			i += 2 + end + 2
			start = i
		case strings.HasPrefix(src[i:], "{%"):
			end := strings.Index(src[i+2:], "%}")
			if end < 0 {
				return nil, fmt.Errorf("liquid: unclosed action tag at offset %d", i)
			}
			flushText(&out, src, start, i)
			out = append(out, token{tkAction, strings.TrimSpace(src[i+2 : i+2+end]), i})
			i += 2 + end + 2
			start = i
		case strings.HasPrefix(src[i:], "{#"):
			end := strings.Index(src[i+2:], "#}")
			if end < 0 {
				return nil, fmt.Errorf("liquid: unclosed comment at offset %d", i)
			}
			i += 2 + end + 2
			start = i
		default:
			i++
		}
	}
	flushText(&out, src, start, len(src))
	return out, nil
}

func flushText(out *[]token, src string, start, end int) {
	if end > start {
		*out = append(*out, token{tkText, src[start:end], start})
	}
}
