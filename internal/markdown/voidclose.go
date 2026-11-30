package markdown

import "strings"

// kramdown re-serializes parsed HTML elements and emits body-less void
// elements self-closed: "<br>" → "<br />", "<input ...>" → "<input ... />".
// (kramdown/converter/html.rb convert_html_element + HTML_ELEMENTS_WITHOUT_BODY.)
// goldmark passes raw HTML through verbatim, so this post-pass reproduces the
// oracle's serialization. It is quote-aware when locating a tag's closing ">"
// and leaves comments, declarations, already-self-closed tags, and non-void
// elements untouched. Code content never reaches it: goldmark escapes "<" in
// code spans/blocks before rendering.

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "command": true,
	"embed": true, "hr": true, "img": true, "input": true, "keygen": true,
	"link": true, "meta": true, "param": true, "source": true, "track": true,
	"wbr": true,
}

func selfCloseVoid(html string) string {
	var out strings.Builder
	i := 0
	for i < len(html) {
		c := html[i]

		if c == '<' && strings.HasPrefix(html[i:], "<!--") {
			if end := strings.Index(html[i+4:], "-->"); end >= 0 {
				out.WriteString(html[i : i+4+end+3])
				i += 4 + end + 3
				continue
			}
		}

		if c == '<' && i+1 < len(html) && isLetter(html[i+1]) {
			j := i + 1
			for j < len(html) && isLetter(html[j]) {
				j++
			}
			name := strings.ToLower(html[i+1 : j])
			if voidElements[name] {
				k, quote, closed := j, byte(0), false
				for k < len(html) {
					ch := html[k]
					switch {
					case quote != 0:
						if ch == quote {
							quote = 0
						}
					case ch == '"' || ch == '\'':
						quote = ch
					case ch == '>':
						closed = true
						k++ // position just past '>'
						goto done
					}
					k++
				}
			done:
				if closed && html[k-2] != '/' {
					out.WriteString(html[i : k-1])
					out.WriteString(" /")
					i = k - 1 // the loop re-emits '>'
					continue
				}
			}
		}

		out.WriteByte(c)
		i++
	}
	return out.String()
}

func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
