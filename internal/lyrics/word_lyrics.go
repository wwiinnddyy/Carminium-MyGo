package lyrics

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	yrcLineRE = regexp.MustCompile(`^\[(\d+),(\d+)\](.*)$`)
	yrcWordRE = regexp.MustCompile(`\((\d+),(\d+),\d*\)([^(]*)`)
	krcWordRE = regexp.MustCompile(`<(\d+),(\d+),\d*>([^<]*)`)
	qrcWordRE = regexp.MustCompile(`([^\r\n]*?)\((\d+),(\d+)(?:,\d+)?\)`)
	ttmlNumRE = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(ms|s|m|h)?$`)
)

// ParseWordLyrics parses word-level timed lyrics (TTML, NetEase YRC, Kugou KRC, QQ QRC)
// and falls back to standard/enhanced LRC when no word-level markers are present.
func ParseWordLyrics(text string) []Line {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	trimmed = strings.TrimPrefix(trimmed, "\ufeff")
	if strings.HasPrefix(trimmed, "<") {
		if lines := parseTTML(trimmed); len(lines) > 0 {
			return lines
		}
	}
	if strings.Contains(trimmed, "-->") || strings.Contains(trimmed, "Dialogue:") {
		if lines := parseSubtitles(trimmed); len(lines) > 0 {
			return lines
		}
	}
	if strings.Contains(trimmed, ",") && !strings.Contains(trimmed, "[amll-ttml]") {
		if lines := parseYRCOrKRCOrQRC(trimmed); len(lines) > 0 {
			applyKana(lines, trimmed)
			return lines
		}
	}
	return ParseLRC(trimmed)
}

func parseYRCOrKRCOrQRC(text string) []Line {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var offsetMS int64
	if om := offsetRE.FindStringSubmatch(text); len(om) == 2 {
		offsetMS, _ = strconv.ParseInt(om[1], 10, 64)
	}
	rawLines := strings.Split(text, "\n")
	timedLines := make([]string, 0, len(rawLines))
	for _, r := range rawLines {
		r = strings.TrimSpace(r)
		if yrcLineRE.MatchString(r) {
			timedLines = append(timedLines, r)
		}
	}
	if len(timedLines) == 0 {
		return nil
	}
	krcTrans, krcRoman := ParseKRCLanguage(text, len(timedLines))

	var out []Line
	for li, raw := range timedLines {
		m := yrcLineRE.FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		lineStart, _ := strconv.ParseInt(m[1], 10, 64)
		lineDur, _ := strconv.ParseInt(m[2], 10, 64)
		lineStart -= offsetMS
		if lineStart < 0 {
			lineStart = 0
		}
		body := m[3]

		var words []Word
		var full strings.Builder
		vocalEnd := lineStart

		if wm := yrcWordRE.FindAllStringSubmatch(body, -1); len(wm) > 0 && strings.HasPrefix(body, "(") {
			for _, w := range wm {
				st, _ := strconv.ParseInt(w[1], 10, 64)
				du, _ := strconv.ParseInt(w[2], 10, 64)
				st -= offsetMS
				if st < 0 {
					st = 0
				}
				txt := w[3]
				full.WriteString(txt)
				words = append(words, Word{
					Text:  txt,
					Start: time.Duration(st) * time.Millisecond,
					End:   time.Duration(st+du) * time.Millisecond,
				})
				if st+du > vocalEnd {
					vocalEnd = st + du
				}
			}
		} else if wm := krcWordRE.FindAllStringSubmatch(body, -1); len(wm) > 0 {
			for _, w := range wm {
				off, _ := strconv.ParseInt(w[1], 10, 64)
				du, _ := strconv.ParseInt(w[2], 10, 64)
				txt := w[3]
				st := lineStart + off
				full.WriteString(txt)
				words = append(words, Word{
					Text:  txt,
					Start: time.Duration(st) * time.Millisecond,
					End:   time.Duration(st+du) * time.Millisecond,
				})
				if st+du > vocalEnd {
					vocalEnd = st + du
				}
			}
		} else if wm := qrcWordRE.FindAllStringSubmatch(body, -1); len(wm) > 0 {
			for _, w := range wm {
				txt := w[1]
				st, _ := strconv.ParseInt(w[2], 10, 64)
				du, _ := strconv.ParseInt(w[3], 10, 64)
				st -= offsetMS
				if st < 0 {
					st = 0
				}
				full.WriteString(txt)
				words = append(words, Word{
					Text:  txt,
					Start: time.Duration(st) * time.Millisecond,
					End:   time.Duration(st+du) * time.Millisecond,
				})
				if st+du > vocalEnd {
					vocalEnd = st + du
				}
			}
		} else {
			continue
		}
		lineEnd := lineStart + lineDur
		if vocalEnd > lineStart {
			lineEnd = vocalEnd
		}
		line := Line{
			Text:  strings.TrimSpace(full.String()),
			At:    time.Duration(lineStart) * time.Millisecond,
			End:   time.Duration(lineEnd) * time.Millisecond,
			Words: words,
		}
		if li < len(krcTrans) && krcTrans[li] != line.Text {
			line.Translation = krcTrans[li]
		}
		if li < len(krcRoman) && krcRoman[li] != line.Text {
			line.Romaji = krcRoman[li]
		}
		out = append(out, line)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

func parseTTMLTime(s string) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		sec := 0.0
		for _, p := range parts {
			v, _ := strconv.ParseFloat(strings.TrimSpace(p), 64)
			sec = sec*60 + v
		}
		return time.Duration(sec * float64(time.Second))
	}
	if m := ttmlNumRE.FindStringSubmatch(s); len(m) >= 2 {
		v, _ := strconv.ParseFloat(m[1], 64)
		unit := strings.ToLower(m[2])
		switch unit {
		case "ms":
			return time.Duration(v * float64(time.Millisecond))
		case "m":
			return time.Duration(v * float64(time.Minute))
		case "h":
			return time.Duration(v * float64(time.Hour))
		default:
			return time.Duration(v * float64(time.Second))
		}
	}
	return 0
}

// ── Pure-Go Japanese Kana -> Hepburn Romaji Transliterator ───────────────────

var kanaDigraphs = map[string]string{
	"きゃ": "kya", "きゅ": "kyu", "きょ": "kyo",
	"しゃ": "sha", "しゅ": "shu", "しょ": "sho",
	"ちゃ": "cha", "ちゅ": "chu", "ちょ": "cho",
	"にゃ": "nya", "にゅ": "nyu", "にょ": "nyo",
	"ひゃ": "hya", "ひゅ": "hyu", "ひょ": "hyo",
	"みゃ": "mya", "みゅ": "myu", "みょ": "myo",
	"りゃ": "rya", "りゅ": "ryu", "りょ": "ryo",
	"ぎゃ": "gya", "ぎゅ": "gyu", "ぎょ": "gyo",
	"じゃ": "ja", "じゅ": "ju", "じょ": "jo",
	"びゃ": "bya", "びゅ": "byu", "びょ": "byo",
	"ぴゃ": "pya", "ぴゅ": "pyu", "ぴょ": "pyo",
	"ふぁ": "fa", "ふぃ": "fi", "ふぇ": "fe", "ふぉ": "fo",
	"てぃ": "ti", "でぃ": "di", "とぅ": "tu", "どぅ": "du",
	"うぃ": "wi", "うぇ": "we", "うぉ": "wo",
	"つぁ": "tsa", "つぃ": "tsi", "つぇ": "tse", "つぉ": "tso",
	"じぇ": "je", "ちぇ": "che", "しぇ": "she",
}

var kanaSingles = map[rune]string{
	'あ': "a", 'い': "i", 'う': "u", 'え': "e", 'お': "o",
	'か': "ka", 'き': "ki", 'く': "ku", 'け': "ke", 'こ': "ko",
	'さ': "sa", 'し': "shi", 'す': "su", 'せ': "se", 'そ': "so",
	'た': "ta", 'ち': "chi", 'つ': "tsu", 'て': "te", 'と': "to",
	'な': "na", 'に': "ni", 'ぬ': "nu", 'ね': "ne", 'の': "no",
	'は': "ha", 'ひ': "hi", 'ふ': "fu", 'へ': "he", 'ほ': "ho",
	'ま': "ma", 'み': "mi", 'む': "mu", 'め': "me", 'も': "mo",
	'や': "ya", 'ゆ': "yu", 'よ': "yo",
	'ら': "ra", 'り': "ri", 'る': "ru", 'れ': "re", 'ろ': "ro",
	'わ': "wa", 'ゐ': "wi", 'ゑ': "we", 'を': "wo", 'ん': "n",
	'が': "ga", 'ぎ': "gi", 'ぐ': "gu", 'げ': "ge", 'ご': "go",
	'ざ': "za", 'じ': "ji", 'ず': "zu", 'ぜ': "ze", 'ぞ': "zo",
	'だ': "da", 'ぢ': "ji", 'づ': "zu", 'で': "de", 'ど': "do",
	'ば': "ba", 'び': "bi", 'ぶ': "bu", 'べ': "be", 'ぼ': "bo",
	'ぱ': "pa", 'ぴ': "pi", 'ぷ': "pu", 'ぺ': "pe", 'ぽ': "po",
	'ぁ': "a", 'ぃ': "i", 'ぅ': "u", 'ぇ': "e", 'ぉ': "o",
	'ゃ': "ya", 'ゅ': "yu", 'ょ': "yo", 'ゎ': "wa",
	'ゔ': "vu", 'ヵ': "ka", 'ヶ': "ke",
}

func toHiragana(r rune) rune {
	if r >= 'ァ' && r <= 'ヶ' {
		return r - ('ァ' - 'ぁ')
	}
	return r
}

// ToRomaji transliterates Japanese Kana inside s into Hepburn Romaji.
// Returns empty string when s contains no Hiragana or Katakana.
func ToRomaji(s string) string {
	hasKana := false
	for _, r := range s {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
			hasKana = true
			break
		}
	}
	if !hasKana {
		return ""
	}
	rs := []rune(s)
	var b strings.Builder
	geminate := false
	lastVowel := byte(0)

	for i := 0; i < len(rs); i++ {
		r := toHiragana(rs[i])
		if r == 'っ' {
			geminate = true
			continue
		}
		if r == 'ー' && lastVowel != 0 {
			b.WriteByte(lastVowel)
			continue
		}
		var rom string
		if i+1 < len(rs) {
			pair := string([]rune{r, toHiragana(rs[i+1])})
			if v, ok := kanaDigraphs[pair]; ok {
				rom = v
				i++
			}
		}
		if rom == "" {
			if v, ok := kanaSingles[r]; ok {
				rom = v
			}
		}
		if rom != "" {
			if geminate && len(rom) > 0 {
				b.WriteByte(rom[0])
				geminate = false
			}
			b.WriteString(rom)
			last := rom[len(rom)-1]
			if last == 'a' || last == 'i' || last == 'u' || last == 'e' || last == 'o' {
				lastVowel = last
			} else {
				lastVowel = 0
			}
		} else {
			geminate = false
			lastVowel = 0
			b.WriteRune(rs[i])
		}
	}
	return strings.TrimSpace(b.String())
}
