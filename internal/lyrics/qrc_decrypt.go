package lyrics

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Exact port of Project-Carminium/electron/qrc_decrypt.js (QQ Music QRC cipher).
var qrcSbox = [8][64]byte{
	{14, 4, 13, 1, 2, 15, 11, 8, 3, 10, 6, 12, 5, 9, 0, 7,
		0, 15, 7, 4, 14, 2, 13, 1, 10, 6, 12, 11, 9, 5, 3, 8,
		4, 1, 14, 8, 13, 6, 2, 11, 15, 12, 9, 7, 3, 10, 5, 0,
		15, 12, 8, 2, 4, 9, 1, 7, 5, 11, 3, 14, 10, 0, 6, 13},
	{15, 1, 8, 14, 6, 11, 3, 4, 9, 7, 2, 13, 12, 0, 5, 10,
		3, 13, 4, 7, 15, 2, 8, 15, 12, 0, 1, 10, 6, 9, 11, 5,
		0, 14, 7, 11, 10, 4, 13, 1, 5, 8, 12, 6, 9, 3, 2, 15,
		13, 8, 10, 1, 3, 15, 4, 2, 11, 6, 7, 12, 0, 5, 14, 9},
	{10, 0, 9, 14, 6, 3, 15, 5, 1, 13, 12, 7, 11, 4, 2, 8,
		13, 7, 0, 9, 3, 4, 6, 10, 2, 8, 5, 14, 12, 11, 15, 1,
		13, 6, 4, 9, 8, 15, 3, 0, 11, 1, 2, 12, 5, 10, 14, 7,
		1, 10, 13, 0, 6, 9, 8, 7, 4, 15, 14, 3, 11, 5, 2, 12},
	{7, 13, 14, 3, 0, 6, 9, 10, 1, 2, 8, 5, 11, 12, 4, 15,
		13, 8, 11, 5, 6, 15, 0, 3, 4, 7, 2, 12, 1, 10, 14, 9,
		10, 6, 9, 0, 12, 11, 7, 13, 15, 1, 3, 14, 5, 2, 8, 4,
		3, 15, 0, 6, 10, 10, 13, 8, 9, 4, 5, 11, 12, 7, 2, 14},
	{2, 12, 4, 1, 7, 10, 11, 6, 8, 5, 3, 15, 13, 0, 14, 9,
		14, 11, 2, 12, 4, 7, 13, 1, 5, 0, 15, 10, 3, 9, 8, 6,
		4, 2, 1, 11, 10, 13, 7, 8, 15, 9, 12, 5, 6, 3, 0, 14,
		11, 8, 12, 7, 1, 14, 2, 13, 6, 15, 0, 9, 10, 4, 5, 3},
	{12, 1, 10, 15, 9, 2, 6, 8, 0, 13, 3, 4, 14, 7, 5, 11,
		10, 15, 4, 2, 7, 12, 9, 5, 6, 1, 13, 14, 0, 11, 3, 8,
		9, 14, 15, 5, 2, 8, 12, 3, 7, 0, 4, 10, 1, 13, 11, 6,
		4, 3, 2, 12, 9, 5, 15, 10, 11, 14, 1, 7, 6, 0, 8, 13},
	{4, 11, 2, 14, 15, 0, 8, 13, 3, 12, 9, 7, 5, 10, 6, 1,
		13, 0, 11, 7, 4, 9, 1, 10, 14, 3, 5, 12, 2, 15, 8, 6,
		1, 4, 11, 13, 12, 3, 7, 14, 10, 15, 6, 8, 0, 5, 9, 2,
		6, 11, 13, 8, 1, 4, 10, 7, 9, 5, 0, 15, 14, 2, 3, 12},
	{13, 2, 8, 4, 6, 15, 11, 1, 10, 9, 3, 14, 5, 0, 12, 7,
		1, 15, 13, 8, 10, 3, 7, 4, 12, 5, 6, 11, 0, 14, 9, 2,
		7, 11, 4, 1, 9, 12, 14, 2, 0, 6, 10, 13, 15, 3, 5, 8,
		2, 1, 14, 7, 4, 10, 8, 13, 15, 12, 9, 0, 3, 5, 6, 11},
}

var (
	qrcKey       = []byte("!@#)(*$%123ZXC!@!@#)(NHL")
	qrcSchedule  = qrcTripleDESKeySetup(qrcKey)
	krcXORKey    = [16]byte{0x40, 0x47, 0x61, 0x77, 0x5e, 0x32, 0x74, 0x47, 0x51, 0x36, 0x31, 0x2d, 0xce, 0xd2, 0x6e, 0x69}
	qrcContentRE = regexp.MustCompile(`LyricContent="([\s\S]*?)"`)
	qrcEntityRE  = regexp.MustCompile(`&#(\d+);`)
	krcLangRE    = regexp.MustCompile(`(?m)^\[language:(.*)\]$`)
)

func qrcBitnum(a []byte, b uint, c uint) uint32 {
	idx := (b/32)*4 + 3 - (b%32)/8
	return uint32((a[idx]>>(7-(b%8)))&1) << c
}

func qrcBitnumIntr(a uint32, b uint, c uint) uint32 {
	return ((a >> (31 - b)) & 1) << c
}

func qrcBitnumIntl(a uint32, b uint, c uint) uint32 {
	return ((a << b) & 0x80000000) >> c
}

func qrcSboxBit(a byte) byte {
	return (a & 32) | ((a & 31) >> 1) | ((a & 1) << 4)
}

func qrcIP(in []byte) (uint32, uint32) {
	s0 := qrcBitnum(in, 57, 31) | qrcBitnum(in, 49, 30) | qrcBitnum(in, 41, 29) | qrcBitnum(in, 33, 28) |
		qrcBitnum(in, 25, 27) | qrcBitnum(in, 17, 26) | qrcBitnum(in, 9, 25) | qrcBitnum(in, 1, 24) |
		qrcBitnum(in, 59, 23) | qrcBitnum(in, 51, 22) | qrcBitnum(in, 43, 21) | qrcBitnum(in, 35, 20) |
		qrcBitnum(in, 27, 19) | qrcBitnum(in, 19, 18) | qrcBitnum(in, 11, 17) | qrcBitnum(in, 3, 16) |
		qrcBitnum(in, 61, 15) | qrcBitnum(in, 53, 14) | qrcBitnum(in, 45, 13) | qrcBitnum(in, 37, 12) |
		qrcBitnum(in, 29, 11) | qrcBitnum(in, 21, 10) | qrcBitnum(in, 13, 9) | qrcBitnum(in, 5, 8) |
		qrcBitnum(in, 63, 7) | qrcBitnum(in, 55, 6) | qrcBitnum(in, 47, 5) | qrcBitnum(in, 39, 4) |
		qrcBitnum(in, 31, 3) | qrcBitnum(in, 23, 2) | qrcBitnum(in, 15, 1) | qrcBitnum(in, 7, 0)
	s1 := qrcBitnum(in, 56, 31) | qrcBitnum(in, 48, 30) | qrcBitnum(in, 40, 29) | qrcBitnum(in, 32, 28) |
		qrcBitnum(in, 24, 27) | qrcBitnum(in, 16, 26) | qrcBitnum(in, 8, 25) | qrcBitnum(in, 0, 24) |
		qrcBitnum(in, 58, 23) | qrcBitnum(in, 50, 22) | qrcBitnum(in, 42, 21) | qrcBitnum(in, 34, 20) |
		qrcBitnum(in, 26, 19) | qrcBitnum(in, 18, 18) | qrcBitnum(in, 10, 17) | qrcBitnum(in, 2, 16) |
		qrcBitnum(in, 60, 15) | qrcBitnum(in, 52, 14) | qrcBitnum(in, 44, 13) | qrcBitnum(in, 36, 12) |
		qrcBitnum(in, 28, 11) | qrcBitnum(in, 20, 10) | qrcBitnum(in, 12, 9) | qrcBitnum(in, 4, 8) |
		qrcBitnum(in, 62, 7) | qrcBitnum(in, 54, 6) | qrcBitnum(in, 46, 5) | qrcBitnum(in, 38, 4) |
		qrcBitnum(in, 30, 3) | qrcBitnum(in, 22, 2) | qrcBitnum(in, 14, 1) | qrcBitnum(in, 6, 0)
	return s0, s1
}

func qrcInvIP(s0, s1 uint32) [8]byte {
	var d [8]byte
	d[3] = byte(qrcBitnumIntr(s1, 7, 7) | qrcBitnumIntr(s0, 7, 6) | qrcBitnumIntr(s1, 15, 5) | qrcBitnumIntr(s0, 15, 4) | qrcBitnumIntr(s1, 23, 3) | qrcBitnumIntr(s0, 23, 2) | qrcBitnumIntr(s1, 31, 1) | qrcBitnumIntr(s0, 31, 0))
	d[2] = byte(qrcBitnumIntr(s1, 6, 7) | qrcBitnumIntr(s0, 6, 6) | qrcBitnumIntr(s1, 14, 5) | qrcBitnumIntr(s0, 14, 4) | qrcBitnumIntr(s1, 22, 3) | qrcBitnumIntr(s0, 22, 2) | qrcBitnumIntr(s1, 30, 1) | qrcBitnumIntr(s0, 30, 0))
	d[1] = byte(qrcBitnumIntr(s1, 5, 7) | qrcBitnumIntr(s0, 5, 6) | qrcBitnumIntr(s1, 13, 5) | qrcBitnumIntr(s0, 13, 4) | qrcBitnumIntr(s1, 21, 3) | qrcBitnumIntr(s0, 21, 2) | qrcBitnumIntr(s1, 29, 1) | qrcBitnumIntr(s0, 29, 0))
	d[0] = byte(qrcBitnumIntr(s1, 4, 7) | qrcBitnumIntr(s0, 4, 6) | qrcBitnumIntr(s1, 12, 5) | qrcBitnumIntr(s0, 12, 4) | qrcBitnumIntr(s1, 20, 3) | qrcBitnumIntr(s0, 20, 2) | qrcBitnumIntr(s1, 28, 1) | qrcBitnumIntr(s0, 28, 0))
	d[7] = byte(qrcBitnumIntr(s1, 3, 7) | qrcBitnumIntr(s0, 3, 6) | qrcBitnumIntr(s1, 11, 5) | qrcBitnumIntr(s0, 11, 4) | qrcBitnumIntr(s1, 19, 3) | qrcBitnumIntr(s0, 19, 2) | qrcBitnumIntr(s1, 27, 1) | qrcBitnumIntr(s0, 27, 0))
	d[6] = byte(qrcBitnumIntr(s1, 2, 7) | qrcBitnumIntr(s0, 2, 6) | qrcBitnumIntr(s1, 10, 5) | qrcBitnumIntr(s0, 10, 4) | qrcBitnumIntr(s1, 18, 3) | qrcBitnumIntr(s0, 18, 2) | qrcBitnumIntr(s1, 26, 1) | qrcBitnumIntr(s0, 26, 0))
	d[5] = byte(qrcBitnumIntr(s1, 1, 7) | qrcBitnumIntr(s0, 1, 6) | qrcBitnumIntr(s1, 9, 5) | qrcBitnumIntr(s0, 9, 4) | qrcBitnumIntr(s1, 17, 3) | qrcBitnumIntr(s0, 17, 2) | qrcBitnumIntr(s1, 25, 1) | qrcBitnumIntr(s0, 25, 0))
	d[4] = byte(qrcBitnumIntr(s1, 0, 7) | qrcBitnumIntr(s0, 0, 6) | qrcBitnumIntr(s1, 8, 5) | qrcBitnumIntr(s0, 8, 4) | qrcBitnumIntr(s1, 16, 3) | qrcBitnumIntr(s0, 16, 2) | qrcBitnumIntr(s1, 24, 1) | qrcBitnumIntr(s0, 24, 0))
	return d
}

func qrcFeistel(state uint32, key [6]byte) uint32 {
	t1 := qrcBitnumIntl(state, 31, 0) | ((state & 0xF0000000) >> 1) | qrcBitnumIntl(state, 4, 5) |
		qrcBitnumIntl(state, 3, 6) | ((state & 0x0F000000) >> 3) | qrcBitnumIntl(state, 8, 11) |
		qrcBitnumIntl(state, 7, 12) | ((state & 0x00F00000) >> 5) | qrcBitnumIntl(state, 12, 17) |
		qrcBitnumIntl(state, 11, 18) | ((state & 0x000F0000) >> 7) | qrcBitnumIntl(state, 16, 23)
	t2 := qrcBitnumIntl(state, 15, 0) | ((state & 0x0000F000) << 15) | qrcBitnumIntl(state, 20, 5) |
		qrcBitnumIntl(state, 19, 6) | ((state & 0x00000F00) << 13) | qrcBitnumIntl(state, 24, 11) |
		qrcBitnumIntl(state, 23, 12) | ((state & 0x000000F0) << 11) | qrcBitnumIntl(state, 28, 17) |
		qrcBitnumIntl(state, 27, 18) | ((state & 0x0000000F) << 9) | qrcBitnumIntl(state, 0, 23)

	lrg := [6]byte{
		byte(t1>>24) ^ key[0], byte(t1>>16) ^ key[1], byte(t1>>8) ^ key[2],
		byte(t2>>24) ^ key[3], byte(t2>>16) ^ key[4], byte(t2>>8) ^ key[5],
	}
	res := (uint32(qrcSbox[0][qrcSboxBit(lrg[0]>>2)]) << 28) |
		(uint32(qrcSbox[1][qrcSboxBit(((lrg[0]&0x03)<<4)|(lrg[1]>>4))]) << 24) |
		(uint32(qrcSbox[2][qrcSboxBit(((lrg[1]&0x0F)<<2)|(lrg[2]>>6))]) << 20) |
		(uint32(qrcSbox[3][qrcSboxBit(lrg[2]&0x3F)]) << 16) |
		(uint32(qrcSbox[4][qrcSboxBit(lrg[3]>>2)]) << 12) |
		(uint32(qrcSbox[5][qrcSboxBit(((lrg[3]&0x03)<<4)|(lrg[4]>>4))]) << 8) |
		(uint32(qrcSbox[6][qrcSboxBit(((lrg[4]&0x0F)<<2)|(lrg[5]>>6))]) << 4) |
		uint32(qrcSbox[7][qrcSboxBit(lrg[5]&0x3F)])

	return qrcBitnumIntl(res, 15, 0) | qrcBitnumIntl(res, 6, 1) | qrcBitnumIntl(res, 19, 2) |
		qrcBitnumIntl(res, 20, 3) | qrcBitnumIntl(res, 28, 4) | qrcBitnumIntl(res, 11, 5) |
		qrcBitnumIntl(res, 27, 6) | qrcBitnumIntl(res, 16, 7) | qrcBitnumIntl(res, 0, 8) |
		qrcBitnumIntl(res, 14, 9) | qrcBitnumIntl(res, 22, 10) | qrcBitnumIntl(res, 25, 11) |
		qrcBitnumIntl(res, 4, 12) | qrcBitnumIntl(res, 17, 13) | qrcBitnumIntl(res, 30, 14) |
		qrcBitnumIntl(res, 9, 15) | qrcBitnumIntl(res, 1, 16) | qrcBitnumIntl(res, 7, 17) |
		qrcBitnumIntl(res, 23, 18) | qrcBitnumIntl(res, 13, 19) | qrcBitnumIntl(res, 31, 20) |
		qrcBitnumIntl(res, 26, 21) | qrcBitnumIntl(res, 2, 22) | qrcBitnumIntl(res, 8, 23) |
		qrcBitnumIntl(res, 18, 24) | qrcBitnumIntl(res, 12, 25) | qrcBitnumIntl(res, 29, 26) |
		qrcBitnumIntl(res, 5, 27) | qrcBitnumIntl(res, 21, 28) | qrcBitnumIntl(res, 10, 29) |
		qrcBitnumIntl(res, 3, 30) | qrcBitnumIntl(res, 24, 31)
}

func qrcKeySchedule(key []byte, decrypt bool) [16][6]byte {
	var sched [16][6]byte
	shifts := [16]uint{1, 1, 2, 2, 2, 2, 2, 2, 1, 2, 2, 2, 2, 2, 2, 1}
	permC := [28]uint{56, 48, 40, 32, 24, 16, 8, 0, 57, 49, 41, 33, 25, 17, 9, 1, 58, 50, 42, 34, 26, 18, 10, 2, 59, 51, 43, 35}
	permD := [28]uint{62, 54, 46, 38, 30, 22, 14, 6, 61, 53, 45, 37, 29, 21, 13, 5, 60, 52, 44, 36, 28, 20, 12, 4, 27, 19, 11, 3}
	comp := [48]uint{
		13, 16, 10, 23, 0, 4, 2, 27, 14, 5, 20, 9, 22, 18, 11, 3,
		25, 7, 15, 6, 26, 19, 12, 1, 40, 51, 30, 36, 46, 54, 29, 39,
		50, 44, 32, 47, 43, 48, 38, 55, 33, 52, 45, 41, 49, 35, 28, 31,
	}
	var c, d uint32
	for i := 0; i < 28; i++ {
		c += qrcBitnum(key, permC[i], uint(31-i))
		d += qrcBitnum(key, permD[i], uint(31-i))
	}
	for i := 0; i < 16; i++ {
		c = ((c << shifts[i]) | (c >> (28 - shifts[i]))) & 0xFFFFFFF0
		d = ((d << shifts[i]) | (d >> (28 - shifts[i]))) & 0xFFFFFFF0
		togen := i
		if decrypt {
			togen = 15 - i
		}
		for j := 0; j < 24; j++ {
			sched[togen][j/8] |= byte(qrcBitnumIntr(c, comp[j], uint(7-(j%8))))
		}
		for j := 24; j < 48; j++ {
			sched[togen][j/8] |= byte(qrcBitnumIntr(d, comp[j]-27, uint(7-(j%8))))
		}
	}
	return sched
}

func qrcTripleDESKeySetup(key []byte) [3][16][6]byte {
	return [3][16][6]byte{
		qrcKeySchedule(key[16:24], true),
		qrcKeySchedule(key[8:16], false),
		qrcKeySchedule(key[0:8], true),
	}
}

func qrcCryptBlock(in []byte, key [16][6]byte) [8]byte {
	s0, s1 := qrcIP(in)
	for i := 0; i < 15; i++ {
		prev := s1
		s1 = qrcFeistel(s1, key[i]) ^ s0
		s0 = prev
	}
	s0 = qrcFeistel(s1, key[15]) ^ s0
	return qrcInvIP(s0, s1)
}

func inflateAny(data []byte) string {
	if zr, err := zlib.NewReader(bytes.NewReader(data)); err == nil {
		b, rerr := io.ReadAll(io.LimitReader(zr, 4<<20))
		_ = zr.Close()
		if rerr == nil && len(b) > 0 {
			return string(b)
		}
	}
	fr := flate.NewReader(bytes.NewReader(data))
	b, rerr := io.ReadAll(io.LimitReader(fr, 4<<20))
	_ = fr.Close()
	if rerr == nil {
		return string(b)
	}
	return ""
}

// DecryptQRC decrypts QQ Music QRC binary payload (exact parity with qrc_decrypt.js).
func DecryptQRC(encrypted []byte) string {
	if len(encrypted) < 8 {
		return ""
	}
	out := make([]byte, 0, len(encrypted))
	for i := 0; i+8 <= len(encrypted); i += 8 {
		blk := encrypted[i : i+8]
		for k := 0; k < 3; k++ {
			dec := qrcCryptBlock(blk, qrcSchedule[k])
			blk = dec[:]
		}
		out = append(out, blk...)
	}
	return inflateAny(out)
}

// ExtractQRCContent unwraps LyricContent="..." XML wrapper when present.
func ExtractQRCContent(text string) string {
	if text == "" {
		return ""
	}
	if !strings.HasPrefix(text, "<") && !strings.Contains(text, "LyricContent") {
		return text
	}
	m := qrcContentRE.FindStringSubmatch(text)
	if len(m) < 2 {
		return text
	}
	s := m[1]
	s = strings.ReplaceAll(s, "&quot;", "\"")
	s = strings.ReplaceAll(s, "&apos;", "'")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = qrcEntityRE.ReplaceAllStringFunc(s, func(tok string) string {
		n, err := strconv.Atoi(tok[2 : len(tok)-1])
		if err != nil {
			return tok
		}
		return string(rune(n))
	})
	s = strings.ReplaceAll(s, "&amp;", "&")
	return s
}

// DecryptKRC decrypts Kugou KRC payload (skip 4-byte 'krc1' header, XOR KRC_KEY, inflate).
func DecryptKRC(buf []byte) string {
	if len(buf) <= 4 {
		return ""
	}
	dec := make([]byte, len(buf)-4)
	for i := range dec {
		dec[i] = buf[i+4] ^ krcXORKey[i%len(krcXORKey)]
	}
	return inflateAny(dec)
}

// ParseKRCLanguage extracts translation (type=1) and romaji (type=0) lines from KRC [language:...].
func ParseKRCLanguage(krcText string, timedCount int) (trans []string, roman []string) {
	m := krcLangRE.FindStringSubmatch(krcText)
	if len(m) < 2 {
		return nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(m[1]))
	if err != nil {
		return nil, nil
	}
	var payload struct {
		Content []struct {
			Type         int `json:"type"`
			LyricContent any `json:"lyricContent"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return nil, nil
	}
	for _, item := range payload.Content {
		arr, ok := item.LyricContent.([]any)
		if !ok || (timedCount > 0 && len(arr) != timedCount) {
			continue
		}
		lines := make([]string, len(arr))
		for i, entry := range arr {
			switch v := entry.(type) {
			case []any:
				var b strings.Builder
				for _, seg := range v {
					b.WriteString(fmt.Sprint(seg))
				}
				lines[i] = strings.TrimSpace(b.String())
			case string:
				lines[i] = strings.TrimSpace(v)
			}
		}
		if item.Type == 1 {
			trans = lines
		} else if item.Type == 0 {
			roman = lines
		}
	}
	return trans, roman
}

// FormatEnhancedLRC formats millisecond timestamp as [mm:ss.xxx].
func FormatEnhancedLRC(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	m := ms / 60000
	s := (ms % 60000) / 1000
	rem := ms % 1000
	return fmt.Sprintf("[%02d:%02d.%03d]", m, s, rem)
}
