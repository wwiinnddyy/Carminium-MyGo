package lyrics

import (
	"encoding/xml"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Decode mixed content in document order. Local names work with Apple, AMLL
// and unprefixed exports, without compiling a regexp for each attribute.
type ttNode struct {
	name, text string
	attrs      []xml.Attr
	children   []*ttNode
}

func (n *ttNode) attr(key string) string {
	for _, a := range n.attrs {
		if a.Name.Local == key {
			return a.Value
		}
	}
	return ""
}

func (n *ttNode) value() string {
	if n.name == "" {
		return n.text
	}
	if len(n.children) == 1 {
		return n.children[0].value()
	}
	var b strings.Builder
	for _, c := range n.children {
		b.WriteString(c.value())
	}
	return b.String()
}

func decodeTTML(raw string) *ttNode {
	d := xml.NewDecoder(strings.NewReader(raw))
	d.Entity = map[string]string{"nbsp": " "}
	root := &ttNode{}
	stack := []*ttNode{root}
	for {
		token, err := d.Token()
		if err != nil {
			return nil
		}
		parent := stack[len(stack)-1]
		switch tok := token.(type) {
		case xml.StartElement:
			if len(stack) > 128 {
				return nil
			}
			n := &ttNode{name: tok.Name.Local, attrs: tok.Attr}
			parent.children = append(parent.children, n)
			stack = append(stack, n)
		case xml.CharData:
			text := string(tok)
			if strings.Contains(text, "\n") && strings.TrimSpace(text) == "" {
				continue
			}
			parent.children = append(parent.children, &ttNode{text: text})
		case xml.EndElement:
			if len(stack) == 2 {
				return parent
			}
			stack = stack[:len(stack)-1]
		}
	}
}

type ttAgent struct{ name, kind string }

type ttNotes struct {
	translation, roman           string
	translationScore, romanScore int
}

func (a *ttNotes) add(text, lang string, roman bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	lang = strings.ToLower(lang)
	score := 1
	if strings.HasPrefix(lang, "zh") {
		score += 4
	} else if strings.HasPrefix(lang, "en") {
		score++
	}
	if roman {
		if strings.Contains(lang, "latn") {
			score += 6
		}
		if score > a.romanScore {
			a.roman, a.romanScore = text, score
		}
	} else if score > a.translationScore {
		a.translation, a.translationScore = text, score
	}
}

func (n *ttNode) notes(dst *[2]ttNotes, roman bool, lang string) {
	var lead, harmony strings.Builder
	var walk func(*ttNode, bool)
	walk = func(c *ttNode, bg bool) {
		if c.attr("role") == "x-bg" {
			bg = true
		}
		b := &lead
		if bg {
			b = &harmony
		}
		if c.name == "" {
			b.WriteString(c.text)
			return
		}
		if c != n && roman && c.attr("begin") != "" && b.Len() > 0 {
			b.WriteByte(' ')
		}
		for _, sub := range c.children {
			walk(sub, bg)
		}
	}
	walk(n, false)
	dst[0].add(strings.Join(strings.Fields(lead.String()), " "), lang, roman)
	dst[1].add(strings.Join(strings.Fields(harmony.String()), " "), lang, roman)
}

func ttTimes(n *ttNode) (time.Duration, time.Duration) {
	a, b := parseTTMLTime(n.attr("begin")), parseTTMLTime(n.attr("end"))
	if b == 0 {
		b = a + parseTTMLTime(n.attr("dur"))
	}
	return a, b
}

func rubyWord(n *ttNode) Word {
	var w Word
	var timed bool
	var visit func(*ttNode)
	visit = func(c *ttNode) {
		switch c.attr("ruby") {
		case "base":
			w.Text += c.value()
		case "text":
			w.Furigana += strings.TrimSpace(c.value())
			if c.attr("begin") != "" {
				a, b := ttTimes(c)
				if !timed || a < w.Start {
					w.Start = a
				}
				w.End = max(w.End, b)
				timed = true
			}
		default:
			for _, sub := range c.children {
				visit(sub)
			}
		}
	}
	visit(n)
	if !timed {
		w.Start, w.End = ttTimes(n)
	}
	return w
}

func parseTTML(raw string) []Line {
	root := decodeTTML(raw)
	if root == nil || root.name != "tt" {
		return nil
	}
	agents := make(map[string]ttAgent)
	side := make(map[string]*[2]ttNotes)
	var paragraphs []*ttNode
	var collect func(*ttNode)
	collect = func(n *ttNode) {
		switch n.name {
		case "agent":
			id := n.attr("id")
			agent := ttAgent{id, n.attr("type")}
			best := 0
			for _, c := range n.children {
				if c.name != "name" {
					continue
				}
				rank := 1
				switch c.attr("type") {
				case "full":
					rank = 4
				case "abbreviated":
					rank = 3
				case "role":
					rank = 2
				}
				if name := strings.TrimSpace(c.value()); name != "" && rank > best {
					agent.name, best = name, rank
				}
			}
			agents[id] = agent
		case "translation", "transliteration":
			for _, c := range n.children {
				key := strings.TrimPrefix(c.attr("for"), "#")
				if key == "" {
					continue
				}
				if side[key] == nil {
					side[key] = new([2]ttNotes)
				}
				c.notes(side[key], n.name == "transliteration", n.attr("lang"))
			}
		case "p":
			paragraphs = append(paragraphs, n)
		default:
			for _, c := range n.children {
				collect(c)
			}
		}
	}
	collect(root)
	var lastAgent string
	var lastSide bool
	out := make([]Line, 0, len(paragraphs))
	for _, p := range paragraphs {
		id := p.attr("agent")
		if id == "" {
			id = "v1"
		}
		agent := agents[id]
		duet := false
		if agent.kind != "group" {
			switch {
			case lastAgent == "":
				duet = agent.kind == "other"
			case id == lastAgent:
				duet = lastSide
			default:
				duet = !lastSide
			}
			lastAgent, lastSide = id, duet
		}
		var vocals [2]Line
		var notes [2]ttNotes
		var pendingSpace [2]bool
		var timed [2]bool
		vocals[0].At, vocals[0].End = ttTimes(p)
		vocals[1].At, vocals[1].End = vocals[0].At, vocals[0].End
		var walk func(*ttNode, int)
		walk = func(n *ttNode, v int) {
			role := n.attr("role")
			switch role {
			case "x-bg":
				v = 1
				if n.attr("begin") != "" {
					vocals[v].At, vocals[v].End = ttTimes(n)
				}
			case "x-translation", "translation", "x-roman", "roman", "x-romanization", "x-transliteration":
				roman := !strings.Contains(role, "translation")
				if v == 0 {
					n.notes(&notes, roman, n.attr("lang"))
				} else {
					notes[1].add(n.value(), n.attr("lang"), roman)
				}
				return
			}
			l := &vocals[v]
			var word Word
			hasTime := n.attr("begin") != ""
			switch {
			case n.attr("ruby") == "container":
				word = rubyWord(n)
				hasTime = hasTime || word.End > 0
			case n.name == "":
				word.Text = n.text
			case n.name == "br":
				pendingSpace[v] = true
				return
			case role != "x-bg" && hasTime && len(n.children) == 1 && n.children[0].name == "":
				word.Text = n.children[0].text
				word.Start, word.End = ttTimes(n)
			default:
				for _, c := range n.children {
					walk(c, v)
				}
				return
			}
			if strings.TrimSpace(word.Text) == "" {
				pendingSpace[v] = true
				return
			}
			if len(l.Words) > 0 && (pendingSpace[v] || strings.TrimLeftFunc(word.Text, unicode.IsSpace) != word.Text) {
				l.Words[len(l.Words)-1].Text += " "
			}
			pendingSpace[v] = strings.TrimRightFunc(word.Text, unicode.IsSpace) != word.Text
			word.Text = strings.Join(strings.Fields(word.Text), " ")
			if hasTime {
				if !timed[v] && len(l.Words) == 0 {
					l.At = word.Start
				}
				timed[v] = true
			} else {
				word.Start = l.At
				if len(l.Words) > 0 {
					word.Start = l.Words[len(l.Words)-1].End
				}
			}
			if len(l.Words) > 0 {
				prev := &l.Words[len(l.Words)-1]
				if prev.End <= prev.Start {
					prev.End = max(prev.Start, word.Start)
				}
			}
			l.Words = append(l.Words, word)
		}
		for _, c := range p.children {
			walk(c, 0)
		}
		key := p.attr("key")
		if key == "" {
			key = p.attr("id")
		}
		for v, l := range vocals {
			if len(l.Words) == 0 {
				continue
			}
			l.Duet, l.Background = duet, v == 1 || p.attr("role") == "x-bg"
			if len(agents) > 1 {
				l.Singer = agent.name
			}
			l.Translation, l.Romaji = notes[v].translation, notes[v].roman
			if extra := side[key]; extra != nil {
				if l.Translation == "" {
					l.Translation = extra[v].translation
				}
				if l.Romaji == "" {
					l.Romaji = extra[v].roman
				}
			}
			var b strings.Builder
			for _, w := range l.Words {
				b.WriteString(w.Text)
			}
			l.Text = b.String()
			l.Furigana = furiganaFromWords(l.Words)
			if timed[v] && l.Words[len(l.Words)-1].End > l.At {
				l.End = l.Words[len(l.Words)-1].End
			}
			if !timed[v] && l.Furigana == "" {
				l.Words = nil
			}
			out = append(out, l)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	finishLines(out)
	return out
}
