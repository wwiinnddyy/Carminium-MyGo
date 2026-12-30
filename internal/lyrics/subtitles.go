package lyrics

import (
	"html"
	"regexp"
	"sort"
	"strings"
)

var subtitleTags = regexp.MustCompile(`<[^>]*>|\{[^}]*\}`)
var subtitleBreaks = strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ")

func parseSubtitles(text string) []Line {
	var out []Line
	add := func(start, end, body string) {
		var l Line
		for raw := range strings.SplitSeq(subtitleBreaks.Replace(body), "\n") {
			part := strings.TrimSpace(html.UnescapeString(subtitleTags.ReplaceAllString(raw, "")))
			if part == "" {
				continue
			}
			if l.Text == "" {
				l.Text = part
			} else if l.Translation == "" {
				l.Translation = part
			} else {
				l.Romaji, l.Translation = l.Translation, part
			}
		}
		if l.Text == "" {
			return
		}
		l.At = parseTTMLTime(strings.Replace(start, ",", ".", 1))
		l.End = parseTTMLTime(strings.Replace(end, ",", ".", 1))
		out = append(out, l)
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if strings.Contains(text, "-->") {
		for block := range strings.SplitSeq(text, "\n\n") {
			for block != "" {
				line, body, _ := strings.Cut(block, "\n")
				start, end, ok := strings.Cut(line, "-->")
				if ok {
					end, _, _ = strings.Cut(strings.TrimSpace(end), " ")
					add(start, end, body)
					break
				}
				block = body
			}
		}
	} else {
		for raw := range strings.SplitSeq(text, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(raw), "Dialogue:") {
				continue
			}
			parts := strings.SplitN(raw, ",", 10)
			if len(parts) == 10 {
				add(parts[1], parts[2], parts[9])
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	finishLines(out)
	return out
}
