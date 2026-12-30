package lyrics

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// A tuple is [startMS,endMS,text,optional ruby tuples]. Only the structured
// track carries the full precision and the harmony's own translated text.
type amllRow struct {
	Start       int64               `json:"t"`
	End         int64               `json:"e"`
	Words       [][]json.RawMessage `json:"w"`
	Duet        int                 `json:"du"`
	Translation string              `json:"tr"`
	Roman       string              `json:"rm"`
	Background  *amllRow            `json:"bg"`
}

func parseAMLLPayload(body, raw string, offset time.Duration) []Line {
	var payload struct {
		Version int       `json:"v"`
		Lines   []amllRow `json:"lines"`
	}
	if json.Unmarshal([]byte(raw), &payload) != nil || payload.Version != 1 {
		return nil
	}
	// Singer names only occur in the readable body, not the JSON data.
	var singers []string
	if strings.Contains(body, "[s:") {
		for line := range strings.SplitSeq(body, "\n") {
			if strings.Contains(line, "[bg]") || !enhWordTagRE.MatchString(line) {
				continue
			}
			var name string
			if _, tail, ok := strings.Cut(line, "[s:"); ok {
				name, _, _ = strings.Cut(tail, "]")
				if _, label, ok := strings.Cut(name, "|"); ok {
					name = label
				}
			}
			singers = append(singers, name)
		}
	}
	ms := func(n int64) time.Duration { return max(0, time.Duration(n)*time.Millisecond-offset) }
	out := make([]Line, 0, len(payload.Lines))
	for i := range payload.Lines {
		main := &payload.Lines[i]
		for _, row := range []*amllRow{main, main.Background} {
			if row == nil {
				continue
			}
			l := Line{At: ms(row.Start), End: ms(row.End), Background: row != main, Duet: main.Duet != 0, Translation: row.Translation, Romaji: row.Roman, Words: make([]Word, 0, len(row.Words))}
			if i < len(singers) {
				l.Singer = singers[i]
			}
			var text strings.Builder
			for _, tuple := range row.Words {
				var start, end int64
				var w Word
				if len(tuple) < 3 || json.Unmarshal(tuple[0], &start) != nil || json.Unmarshal(tuple[1], &end) != nil || json.Unmarshal(tuple[2], &w.Text) != nil {
					return nil
				}
				w.Start, w.End = ms(start), ms(max(start, end))
				if len(tuple) > 3 {
					var ruby [][]json.RawMessage
					if json.Unmarshal(tuple[3], &ruby) != nil {
						return nil
					}
					for _, part := range ruby {
						var reading string
						if len(part) < 3 || json.Unmarshal(part[2], &reading) != nil {
							return nil
						}
						w.Furigana += reading
					}
				}
				text.WriteString(w.Text)
				l.Words = append(l.Words, w)
			}
			l.Text = strings.TrimSpace(text.String())
			if l.Text == "" {
				return nil
			}
			if l.Background {
				l.At = l.Words[0].Start
			}
			l.Furigana = furiganaFromWords(l.Words)
			out = append(out, l)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	finishLines(out)
	return out
}

func furiganaFromWords(words []Word) string {
	var b strings.Builder
	for _, word := range words {
		if word.Furigana == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(word.Furigana)
	}
	return b.String()
}

var kanaRE = regexp.MustCompile(`(?im)^\s*\[kana:([^\]\r\n]*)\]`)
var kanaTimingRE = regexp.MustCompile(`\(\d+,\d+\)`)

// QQ kana units are prefixed with the number of consecutive base characters.
// Consume them before any UI filtering, including units on credit lines.
func applyKana(lines []Line, text string) {
	m := kanaRE.FindStringSubmatch(text)
	if m == nil {
		return
	}
	rest := kanaTimingRE.ReplaceAllString(m[1], "")
	remaining := 0
	for i := range lines {
		digit := false
		for j := range lines[i].Words {
			w := &lines[i].Words[j]
			for _, r := range w.Text {
				wasDigit := digit
				digit = unicode.IsDigit(r)
				if !unicode.Is(unicode.Han, r) && r != '々' && (!digit || wasDigit) {
					continue
				}
				if remaining == 0 {
					if len(rest) == 0 || rest[0] < '1' || rest[0] > '9' {
						break
					}
					remaining = int(rest[0] - '0')
					rest = rest[1:]
					end := strings.IndexAny(rest, "123456789")
					if end < 0 {
						end = len(rest)
					}
					w.Furigana += rest[:end]
					rest = rest[end:]
				}
				remaining--
			}
		}
		if lines[i].Furigana == "" {
			lines[i].Furigana = furiganaFromWords(lines[i].Words)
		}
		if rest == "" {
			return
		}
	}
}
