// Package frontmatter extracts Jekyll-style YAML front matter from
// documents (FR-3).
package frontmatter

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3" // YAML-org maintained successor to gopkg.in/yaml.v3 (archived 2024)
)

// Split separates leading front matter from the document body.
//
// Front matter is an opening line of exactly "---" (or "..."), followed by
// YAML, closed by a line of exactly "---" (or "..."). A document without a
// leading fence returns nil fields and the full body.
func Split(raw []byte) (map[string]any, string, error) {
	s := string(raw)
	line, s, ok := cutLine(s)
	if !ok || (line != "---" && line != "...") {
		return nil, string(raw), nil
	}

	var fm strings.Builder
	for {
		line, s, ok = cutLine(s)
		if !ok {
			return nil, "", errors.New("frontmatter: opening fence is not closed")
		}
		if line == "---" || line == "..." {
			break
		}
		fm.WriteString(line)
		fm.WriteByte('\n')
	}

	fields := map[string]any{}
	if t := strings.TrimSpace(fm.String()); t != "" {
		if err := yaml.Unmarshal([]byte(fm.String()), &fields); err != nil {
			return nil, "", fmt.Errorf("frontmatter: %w", err)
		}
	}
	return fields, s, nil
}

// cutLine splits s into its first line (without the newline) and the rest.
func cutLine(s string) (line, rest string, ok bool) {
	i := strings.IndexByte(s, '\n')
	if i < 0 {
		return "", "", false
	}
	line = s[:i]
	if strings.HasSuffix(line, "\r") {
		line = line[:len(line)-1]
	}
	return line, s[i+1:], true
}
