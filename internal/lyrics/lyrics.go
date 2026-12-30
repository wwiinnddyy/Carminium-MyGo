// Package lyrics parses timed lyrics and fetches lyrics from configured sources.
package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Word is a timed word or character.
type Word struct {
	Text       string
	Furigana   string
	Start, End time.Duration
}

// Line is a timed line. End is inferred from the next line when absent.
type Line struct {
	Text, Translation string
	Romaji            string
	Furigana          string
	Singer            string
	Background        bool
	Duet              bool
	At, End           time.Duration
	Words             []Word
}

// Status distinguishes usable lyrics from a missing source or fetch failure.
type Status string

const (
	StatusOK      Status = "ok"
	StatusMissing Status = "missing"
	StatusError   Status = "error"
)

// Result is a source response with readable status.
type Result struct {
	Lines       []Line
	Raw         string
	Translation string
	Romaji      string
	Source      string
	Status      Status
	Err         error
}

var (
	timeRE       = regexp.MustCompile(`\[(\d+):(\d+)(?:[\.:](\d+))?\]`)
	offsetRE     = regexp.MustCompile(`(?i)\[offset:\s*(-?\d+)\s*\]`)
	singerTagRE  = regexp.MustCompile(`^\[s:([^\]]*)\]`)
	rubyTagRE    = regexp.MustCompile(`^\[(?:fu|furigana):([^\]]*)\]`)
	romanTagRE   = regexp.MustCompile(`^\[rm\]`)
	enhWordTagRE = regexp.MustCompile(`<(\d+):(\d+)(?:[\.:](\d+))?>`)
)

func parseTS(minS, secS, fracS string) time.Duration {
	m, _ := strconv.Atoi(minS)
	sec, _ := strconv.Atoi(secS)
	frac := 0
	if fracS != "" {
		switch len(fracS) {
		case 1:
			frac, _ = strconv.Atoi(fracS)
			frac *= 100
		case 2:
			frac, _ = strconv.Atoi(fracS)
			frac *= 10
		default:
			frac, _ = strconv.Atoi(fracS[:3])
		}
	}
	return time.Duration(m)*time.Minute + time.Duration(sec)*time.Second + time.Duration(frac)*time.Millisecond
}

func timestamp(s string, m []int) time.Duration {
	var frac string
	if m[6] >= 0 {
		frac = s[m[6]:m[7]]
	}
	return parseTS(s[m[2]:m[3]], s[m[4]:m[5]], frac)
}

func parseEnhancedInlineWords(content string, lineStart, shift time.Duration) (string, []Word, time.Duration) {
	idx := enhWordTagRE.FindAllStringSubmatchIndex(content, -1)
	if len(idx) == 0 {
		return content, nil, 0
	}
	var full strings.Builder
	words := make([]Word, 0, len(idx))
	start, end, prev := lineStart, time.Duration(0), 0
	for _, m := range idx {
		at := max(0, timestamp(content, m)+shift)
		if piece := content[prev:m[0]]; piece != "" {
			full.WriteString(piece)
			words = append(words, Word{Text: piece, Start: start, End: max(start, at)})
		}
		end, start, prev = max(end, at), at, m[1]
	}
	if tail := content[prev:]; tail != "" {
		full.WriteString(tail)
		words = append(words, Word{Text: tail, Start: start, End: start})
	}
	return strings.TrimSpace(full.String()), words, end
}

func lyricOffset(text string) time.Duration {
	if om := offsetRE.FindStringSubmatch(text); len(om) == 2 {
		ms, _ := strconv.Atoi(om[1])
		return time.Duration(ms) * time.Millisecond
	}
	return 0
}

// ParseLRC supports both the historic original/roman/translation triplet and
// explicit [rm] tags. A background voice never consumes a lead's translation.
func ParseLRC(text string) []Line {
	offset := lyricOffset(text)
	if body, payload, ok := strings.Cut(text, "[amll-ttml]"); ok {
		if lines := parseAMLLPayload(body, payload, offset); len(lines) != 0 {
			return lines
		}
		text = body
	}
	type entry struct {
		Line
		roman bool
	}
	var entries []entry
	for raw := range strings.SplitSeq(text, "\n") {
		matches := timeRE.FindAllStringSubmatchIndex(raw, -1)
		if len(matches) == 0 {
			continue
		}
		content := strings.TrimSpace(raw[matches[len(matches)-1][1]:])
		var e entry
		for strings.HasPrefix(content, "[") {
			switch {
			case strings.HasPrefix(content, "[bg]"):
				e.Background, content = true, strings.TrimSpace(content[4:])
			case romanTagRE.MatchString(content):
				e.roman, content = true, strings.TrimSpace(content[4:])
			default:
				if sm := singerTagRE.FindStringSubmatchIndex(content); sm != nil {
					e.Singer = strings.TrimSpace(content[sm[2]:sm[3]])
					if order, name, ok := strings.Cut(e.Singer, "|"); ok {
						n, _ := strconv.Atoi(order)
						e.Singer, e.Duet = name, n > 0 && n%2 == 0
					}
					content = strings.TrimSpace(content[sm[1]:])
				} else if fm := rubyTagRE.FindStringSubmatchIndex(content); fm != nil {
					e.Furigana = strings.TrimSpace(content[fm[2]:fm[3]])
					content = strings.TrimSpace(content[fm[1]:])
				} else {
					goto tagsDone
				}
			}
		}
	tagsDone:
		first := timestamp(raw, matches[0])
		for _, m := range matches {
			at := timestamp(raw, m) - offset
			e.At = max(0, at)
			e.Text, e.Words, e.End = parseEnhancedInlineWords(content, e.At, at-first)
			entries = append(entries, e)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].At == entries[j].At {
			return !entries[i].Background && entries[j].Background
		}
		return entries[i].At < entries[j].At
	})
	out := make([]Line, 0, len(entries))
	for i := 0; i < len(entries); {
		first := entries[i]
		j := i + 1
		for j < len(entries) && entries[j].At == first.At && entries[j].Background == first.Background && (entries[j].Singer == "" || entries[j].Singer == first.Singer) {
			j++
		}
		var line Line
		var roman string
		count := 0
		for _, e := range entries[i:j] {
			if e.roman {
				roman = e.Text
				continue
			}
			switch count {
			case 0:
				line = e.Line
			case 1:
				line.Translation = e.Text
			case 2:
				line.Romaji, line.Translation = line.Translation, e.Text
			}
			count++
		}
		if roman != "" {
			line.Romaji = roman
		}
		if line.Text != "" {
			out = append(out, line)
		}
		i = j
	}
	finishLines(out)
	applyKana(out, text)
	return out
}

func finishLines(lines []Line) {
	var next time.Duration
	for i := len(lines) - 1; i >= 0; i-- {
		l := &lines[i]
		if i+1 < len(lines) && lines[i+1].At > l.At {
			next = lines[i+1].At
		}
		if n := len(l.Words); n > 0 {
			last := &l.Words[n-1]
			if last.End <= last.Start {
				last.End = max(last.Start, l.End, next)
			}
			l.End = max(l.End, last.End)
		} else {
			if l.End <= l.At {
				l.End = max(l.At, next)
			}
			l.Words = spread(l.Text, l.At, l.End)
		}
	}
}

// Build aligns a separately timed translation to the original within one second.
func Build(lrc, translation string) []Line {
	base := ParseWordLyrics(lrc)
	if len(base) == 0 && strings.TrimSpace(lrc) != "" && !strings.HasPrefix(strings.TrimSpace(lrc), "<") && !timeRE.MatchString(lrc) {
		return parsePlainLines(lrc)
	}
	alignLines(base, translation, false)
	return base
}

func alignLines(lines []Line, text string, roman bool) {
	if len(lines) == 0 || strings.TrimSpace(text) == "" {
		return
	}
	other := ParseWordLyrics(text)
	j := 0
	for i := range lines {
		l := &lines[i]
		if l.Background {
			continue
		}
		for j < len(other) && other[j].At < l.At {
			j++
		}
		best, diff := "", time.Second+1
		for k := max(0, j-1); k <= j && k < len(other); k++ {
			d := other[k].At - l.At
			if d < 0 {
				d = -d
			}
			if d < diff {
				best, diff = other[k].Text, d
			}
		}
		if best == l.Text || strings.Contains(best, "QQ音乐享有本翻译作品") {
			continue
		}
		if roman {
			if l.Romaji == "" {
				l.Romaji = best
			}
		} else if l.Translation == "" {
			l.Translation = best
		}
	}
}

// SpreadWords assigns approximate timings when a source has no word timing.
func SpreadWords(text string, start, end time.Duration) []Word { return spread(text, start, end) }

func spread(text string, start, end time.Duration) []Word {
	rs := []rune(text)
	if len(rs) == 0 {
		return nil
	}
	if end <= start {
		end = start
	}
	span := end - start
	out := make([]Word, 0, len(rs))
	for i, r := range rs {
		a := start + time.Duration(int64(span)*int64(i)/int64(len(rs)))
		b := start + time.Duration(int64(span)*int64(i+1)/int64(len(rs)))
		out = append(out, Word{Text: string(r), Start: a, End: b})
	}
	return out
}

// Index returns the active line or -1 before the first line.
func Index(lines []Line, pos time.Duration) int {
	i := sort.Search(len(lines), func(i int) bool { return lines[i].At > pos }) - 1
	// A concurrent harmony should not replace the lead in a single-line view.
	if i > 0 && lines[i].Background && !lines[i-1].Background && (lines[i-1].At == lines[i].At || lines[i-1].End > pos) {
		return i - 1
	}
	return i
}

// IsCredit reports common non-sung credits.
func IsCredit(s string) bool {
	return defaultCreditFilter.Matches(s)
}

var defaultCreditFilter = CompileCreditFilter("作词,作曲,编曲,制作,监制,混音,lyrics,composer,producer")

type CreditFilter map[string]struct{}

// CompileCreditFilter normalizes the user dictionary once for all lines.
func CompileCreditFilter(raw string) CreditFilter {
	fields := strings.FieldsFunc(strings.ToLower(raw), func(r rune) bool { return r == ',' || r == '，' || r == '\n' })
	f := make(CreditFilter, len(fields))
	for _, part := range fields {
		if k := strings.TrimSpace(part); k != "" {
			f[k] = struct{}{}
		}
	}
	return f
}

func (f CreditFilter) Matches(text string) bool {
	line := strings.ToLower(strings.TrimSpace(text))
	if _, ok := f[line]; ok {
		return true
	}
	for i, r := range line {
		switch r {
		case ':', '：', ' ', '-', '/':
			if _, ok := f[line[:i]]; ok {
				return true
			}
		}
	}
	return false
}

// IsCreditWithFilters matches credit prefixes using comma- or newline-delimited filters.
func IsCreditWithFilters(s, customFilters string) bool {
	if strings.TrimSpace(customFilters) == "" {
		return IsCredit(s)
	}
	return CompileCreditFilter(customFilters).Matches(s)
}

// Lang identifies Japanese kana lyrics.
func Lang(lines []Line) string {
	for _, l := range lines {
		for _, r := range l.Text {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
				return "ja"
			}
		}
	}
	return ""
}

// Source is a lyric provider. Fetch must return a human-readable missing/error status.
type Source interface {
	Name() string
	Search(context.Context, string) ([]SearchHit, error)
	Fetch(context.Context, SearchHit) (Result, error)
}

// SearchHit identifies a source result.
type SearchHit struct {
	ID, Title, Artist, Album string
	Duration                 time.Duration
}

// ScoreHit ranks a SearchHit against query title/artist/duration.
func ScoreHit(h SearchHit, title, artist string, dur time.Duration) float64 {
	score := 0.0
	lt, la := strings.ToLower(strings.TrimSpace(title)), strings.ToLower(strings.TrimSpace(artist))
	ht, ha := strings.ToLower(strings.TrimSpace(h.Title)), strings.ToLower(strings.TrimSpace(h.Artist))
	if lt != "" && ht != "" {
		switch {
		case ht == lt:
			score += 100
		case strings.Contains(ht, lt) || strings.Contains(lt, ht):
			score += 50
		}
	}
	if la != "" && ha != "" {
		switch {
		case ha == la:
			score += 60
		case strings.Contains(ha, la) || strings.Contains(la, ha):
			score += 30
		}
	}
	if dur > 0 && h.Duration > 0 {
		diffSec := math.Abs((dur - h.Duration).Seconds())
		if diffSec < 2 {
			score += 40
		} else if diffSec < 5 {
			score += 20
		} else if diffSec > 20 {
			score -= 30
		}
	}
	return score
}

// Select searches providers in order, ranks hits by relevance, and returns the best usable lyric result.
func Select(ctx context.Context, providers []Source, query string) (Result, error) {
	return SelectBest(ctx, providers, query, "", "", 0)
}

// SelectBest searches providers using explicit title/artist/duration scoring.
func SelectBest(ctx context.Context, providers []Source, query, title, artist string, dur time.Duration) (Result, error) {
	if len(providers) == 0 {
		return Result{Status: StatusMissing}, nil
	}
	if title == "" {
		title = query
	}
	var errs []string
	for _, p := range providers {
		hits, e := p.Search(ctx, query)
		if e != nil {
			errs = append(errs, p.Name()+": "+e.Error())
			continue
		}
		sort.SliceStable(hits, func(i, j int) bool {
			return ScoreHit(hits[i], title, artist, dur) > ScoreHit(hits[j], title, artist, dur)
		})
		for _, h := range hits {
			r, e := p.Fetch(ctx, h)
			if e == nil && r.Status == StatusOK && len(r.Lines) > 0 {
				return r, nil
			}
			if e != nil {
				errs = append(errs, p.Name()+": "+e.Error())
			}
		}
	}
	if len(errs) > 0 {
		return Result{Status: StatusError, Err: errors.New(strings.Join(errs, "; "))}, errors.New(strings.Join(errs, "; "))
	}
	return Result{Status: StatusMissing}, nil
}

// CombineLRC merges original, optional romaji, and optional translation into
// Project-Carminium's same-timestamp multi-line LRC format.
func CombineLRC(orig, romaji, trans string) string {
	_, combined := combineLyrics(orig, romaji, trans)
	return combined
}

func combineLyrics(orig, romaji, trans string) ([]Line, string) {
	lines := Build(orig, trans)
	alignLines(lines, romaji, true)
	if len(lines) == 0 || (romaji == "" && trans == "") || strings.HasPrefix(strings.TrimSpace(orig), "<") || strings.Contains(orig, "[amll-ttml]") {
		return lines, orig
	}
	var b strings.Builder
	for raw := range strings.SplitSeq(orig, "\n") {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "[kana:") {
			b.WriteString(strings.TrimSpace(raw))
			b.WriteByte('\n')
			break
		}
	}
	for _, l := range lines {
		ts := FormatEnhancedLRC(l.At.Milliseconds())
		prefix := ts
		if l.Background {
			prefix += "[bg]"
		}
		if l.Singer != "" {
			prefix += "[s:" + l.Singer + "]"
		}
		b.WriteString(prefix)
		for i, w := range l.Words {
			if i > 0 && l.Words[i-1].End < w.Start {
				writeWordTime(&b, l.Words[i-1].End)
			}
			writeWordTime(&b, w.Start)
			b.WriteString(w.Text)
		}
		if len(l.Words) == 0 {
			b.WriteString(l.Text)
		} else {
			writeWordTime(&b, l.End)
		}
		b.WriteByte('\n')
		if l.Romaji != "" {
			b.WriteString(prefix + "[rm]" + l.Romaji + "\n")
		}
		if l.Translation != "" {
			b.WriteString(prefix + l.Translation + "\n")
		}
	}
	return lines, strings.TrimSpace(b.String())
}

func writeWordTime(b *strings.Builder, t time.Duration) {
	ts := FormatEnhancedLRC(t.Milliseconds())
	b.WriteByte('<')
	b.WriteString(ts[1 : len(ts)-1])
	b.WriteByte('>')
}

// HTTPGet performs a context-aware bounded GET and JSON-decoding helper.
func HTTPGet(ctx context.Context, client *http.Client, rawURL string, headers http.Header) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if e != nil {
		return nil, e
	}
	for k, v := range headers {
		req.Header[k] = append([]string(nil), v...)
	}
	resp, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("lyrics not found (HTTP 404)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("lyrics request failed (HTTP %d)", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// DecodeJSON is a small context-independent response helper.
func DecodeJSON(data []byte, v any) error {
	if len(strings.TrimSpace(string(data))) == 0 {
		return errors.New("empty lyrics response")
	}
	return json.Unmarshal(data, v)
}

// QueryURL appends URL query values safely.
func QueryURL(raw string, v url.Values) string {
	u, e := url.Parse(raw)
	if e != nil {
		return raw
	}
	q := u.Query()
	for k, x := range v {
		for _, z := range x {
			q.Add(k, z)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}
