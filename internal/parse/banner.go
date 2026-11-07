package parse

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	htmlparser "golang.org/x/net/html"
)

func DangerText(body []byte) (string, error) {
	z := htmlparser.NewTokenizer(bytes.NewReader(body))
	var buf strings.Builder
	depth := 0
	for {
		tt := z.Next()
		switch tt {
		case htmlparser.ErrorToken:
			if z.Err() != io.EOF || depth > 0 {
				return "", fmt.Errorf("html")
			}
			return "", nil
		case htmlparser.TextToken:
			if depth > 0 {
				buf.Write(z.Text())
			}
		case htmlparser.StartTagToken, htmlparser.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := tagAttrs(z, hasAttr)
			tag := string(name)
			if depth > 0 {
				if opensScope(tt, tag) {
					depth++
				}
				continue
			}
			if tag == "div" && hasClass(attrs["class"], "alert-danger") {
				depth = 1
				buf.Reset()
			}
		case htmlparser.EndTagToken:
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 {
				return strings.TrimSpace(buf.String()), nil
			}
		}
	}
}
