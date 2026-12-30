package lyrics

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const amllResults = 20
const amllMaxIndex = 96 << 20

var errAMLLUnavailable = errors.New("AMLL TTML DB index unavailable")

type amllSource struct {
	client   *http.Client
	mu       sync.Mutex
	cache    []amllCachedSearch
	failedAt time.Time
}

type amllCachedSearch struct {
	query string
	hits  []SearchHit
}

type amllCandidate struct {
	hit   SearchHit
	score float64
}

func (s *amllSource) Name() string { return "amll" }

func normAMLL(s string) string {
	s = strings.ToLower(s)
	s = amllNormRE.ReplaceAllString(s, " ")
	return strings.TrimSpace(amllSpaceRE.ReplaceAllString(s, " "))
}

type amllQuery struct {
	text   string
	tokens map[string]bool
}

func (q amllQuery) tokenScore(s string) float64 {
	var count, hit int
	for t := range strings.FieldsSeq(s) {
		if utf8.RuneCountInString(t) < 2 {
			continue
		}
		count++
		if q.tokens[t] {
			hit++
		}
	}
	if count == 0 {
		return 0
	}
	return float64(hit) / float64(count)
}

func (q amllQuery) candidate(raw []byte, platform string, line int) amllCandidate {
	var row struct {
		ID       json.RawMessage      `json:"id"`
		Metadata [][2]json.RawMessage `json:"metadata"`
	}
	if json.Unmarshal(raw, &row) != nil {
		return amllCandidate{}
	}
	var id, title, album string
	var artists []string
	if len(row.ID) > 0 && !bytes.Equal(row.ID, []byte("null")) {
		if row.ID[0] == '"' {
			_ = json.Unmarshal(row.ID, &id)
		} else {
			id = string(row.ID)
		}
	}
	for _, pair := range row.Metadata {
		var key string
		if json.Unmarshal(pair[0], &key) != nil {
			continue
		}
		if key == "artists" {
			_ = json.Unmarshal(pair[1], &artists)
			continue
		}
		if key != "musicName" && key != "album" && key != platform+"MusicId" {
			continue
		}
		var val []string
		if json.Unmarshal(pair[1], &val) != nil || len(val) == 0 {
			continue
		}
		switch key {
		case "musicName":
			title = val[0]
		case "album":
			album = val[0]
		default:
			if id == "" {
				id = val[0]
			}
		}
	}
	name := normAMLL(title)
	if id == "" || name == "" {
		return amllCandidate{}
	}
	var score float64
	switch {
	case name == q.text:
		score = 120
	case strings.Contains(q.text, name):
		score = 80
	case strings.Contains(name, q.text):
		score = 40
	default:
		score = q.tokenScore(name) * 60
	}
	if score == 0 {
		return amllCandidate{}
	}
	if artist := normAMLL(strings.Join(artists, " ")); artist != "" {
		if strings.Contains(q.text, artist) {
			score += 50
		} else {
			score += q.tokenScore(artist) * 30
		}
	}
	if alb := normAMLL(album); alb != "" && strings.Contains(q.text, alb) {
		score += 10
	}
	score += amllBonus[platform] - float64(line)*0.000001
	return amllCandidate{SearchHit{ID: platform + ":" + id, Title: title, Artist: strings.Join(artists, ", "), Album: album}, score}
}

// Keep only the best rows while reading; a failed mirror must not leak a
// partially ranked result into the next attempt.
func readAMLLIndex(ctx context.Context, r io.Reader, platform string, q amllQuery) ([]amllCandidate, error) {
	reader := &io.LimitedReader{R: r, N: amllMaxIndex + 1}
	sc := bufio.NewScanner(reader)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	best := make([]amllCandidate, 0, amllResults)
	line := 0
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line++
		candidate := q.candidate(sc.Bytes(), platform, line)
		if candidate.score <= 0 {
			continue
		}
		at := sort.Search(len(best), func(i int) bool { return best[i].score < candidate.score })
		if at >= amllResults {
			continue
		}
		if len(best) < amllResults {
			best = append(best, amllCandidate{})
		}
		copy(best[at+1:], best[at:])
		best[at] = candidate
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if reader.N == 0 || line == 0 {
		return nil, errAMLLUnavailable
	}
	return best, nil
}

func (s *amllSource) searchPlatform(ctx context.Context, platform string, q amllQuery) ([]amllCandidate, error) {
	client := s.client
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	for _, base := range []string{amllJSDelivr, amllRawBase} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+platform+"-lyrics/index.jsonl", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Carminium/1.0 (https://github.com/ProjectCarminium)")
		req.Header.Set("Accept", "application/x-ndjson, */*")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode != http.StatusOK || resp.ContentLength > amllMaxIndex {
			resp.Body.Close()
			continue
		}
		hits, err := readAMLLIndex(ctx, resp.Body, platform, q)
		resp.Body.Close()
		if err == nil {
			return hits, nil
		}
	}
	return nil, errAMLLUnavailable
}

func (s *amllSource) Search(ctx context.Context, query string) ([]SearchHit, error) {
	q := amllQuery{text: normAMLL(query)}
	if q.text == "" {
		return nil, nil
	}
	s.mu.Lock()
	for i, c := range s.cache {
		if c.query != q.text {
			continue
		}
		copy(s.cache[i:], s.cache[i+1:])
		s.cache[len(s.cache)-1] = c
		s.mu.Unlock()
		// SelectBest reorders its input, never expose the shared cache slice.
		return slices.Clone(c.hits), nil
	}
	failed := time.Since(s.failedAt) < 10*time.Minute
	s.mu.Unlock()
	if failed {
		return nil, errAMLLUnavailable
	}
	q.tokens = make(map[string]bool)
	for t := range strings.FieldsSeq(q.text) {
		q.tokens[t] = true
	}
	parts := make([][]amllCandidate, len(amllPlatforms))
	var wg sync.WaitGroup
	for i, platform := range amllPlatforms {
		wg.Go(func() { parts[i], _ = s.searchPlatform(ctx, platform, q) })
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var merged []amllCandidate
	ok := false
	for _, part := range parts {
		if part != nil {
			ok = true
			merged = append(merged, part...)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ok {
		s.failedAt = time.Now()
		return nil, errAMLLUnavailable
	}
	s.failedAt = time.Time{}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].score > merged[j].score })
	hits := make([]SearchHit, min(len(merged), amllResults))
	for i := range hits {
		hits[i] = merged[i].hit
	}
	if len(s.cache) == 24 {
		s.cache = slices.Delete(s.cache, 0, 1)
	}
	s.cache = append(s.cache, amllCachedSearch{q.text, slices.Clone(hits)})
	return hits, nil
}
