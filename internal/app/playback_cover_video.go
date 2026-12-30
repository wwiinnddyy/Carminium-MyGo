package app

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const maxMotionBytes = 80 << 20

func motionReference(base *url.URL, ref string) (string, error) {
	if ref == "" {
		return "", errMotionSource
	}
	u, err := base.Parse(ref)
	if err != nil || !motionURLAllowed(u) {
		return "", errMotionSource
	}
	return u.String(), nil
}

func hlsMotionField(line, field string) string {
	_, attrs, ok := strings.Cut(line, ":")
	if !ok {
		return ""
	}
	for attrs != "" {
		key, rest, found := strings.Cut(attrs, "=")
		if !found {
			return ""
		}
		var value string
		if strings.HasPrefix(rest, `"`) {
			value, attrs, _ = strings.Cut(rest[1:], `"`)
			attrs = strings.TrimPrefix(attrs, ",")
		} else {
			value, attrs, _ = strings.Cut(rest, ",")
		}
		if strings.TrimSpace(key) == field {
			return value
		}
	}
	return ""
}

// Prefer AVC for wide FFmpeg compatibility, then the tallest image within
// the artwork budget, then the smaller stream at equivalent resolution.
func motionVariant(base *url.URL, body string) (string, error) {
	best, info := "", ""
	bestH, bestBW := 0, 0
	avc := false
	for raw := range strings.Lines(body) {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			info = line
			continue
		}
		if info == "" || line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		attrs := info
		info = ""
		_, height, _ := strings.Cut(hlsMotionField(attrs, "RESOLUTION"), "x")
		h, _ := strconv.Atoi(height)
		if h <= 0 || h > 768 {
			continue
		}
		bw, _ := strconv.Atoi(hlsMotionField(attrs, "BANDWIDTH"))
		isAVC := strings.Contains(hlsMotionField(attrs, "CODECS"), "avc1")
		if best != "" && ((!isAVC && avc) || (isAVC == avc && (h < bestH || h == bestH && bw >= bestBW))) {
			continue
		}
		if candidate, err := motionReference(base, line); err == nil {
			best, bestH, bestBW, avc = candidate, h, bw, isAVC
		}
	}
	if best == "" {
		return "", errMotionSource
	}
	return best, nil
}

// Apple commonly points every BYTERANGE (including the init section) at the
// same fragmented MP4. Fetch that file once, or join independent fMP4 parts.
func motionParts(base *url.URL, body string) ([]string, error) {
	var parts []string
	ranges := false
	for raw := range strings.Lines(body) {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "#EXT-X-KEY:"):
			if hlsMotionField(line, "METHOD") != "NONE" {
				return nil, errMotionSource
			}
			continue
		case strings.HasPrefix(line, "#EXT-X-MAP:"):
			if hlsMotionField(line, "BYTERANGE") != "" {
				ranges = true
			}
			line = hlsMotionField(line, "URI")
		case strings.HasPrefix(line, "#EXT-X-BYTERANGE:"):
			ranges = true
			continue
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		}
		part, err := motionReference(base, line)
		if err != nil {
			return nil, err
		}
		if len(parts) > 0 && parts[len(parts)-1] == part {
			continue
		}
		if len(parts) >= 128 {
			return nil, errMotionSource
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 || ranges && len(parts) != 1 {
		return nil, errMotionSource
	}
	return parts, nil
}

func motionVideoFiles(ctx context.Context, link string) ([]string, error) {
	for depth := 0; depth <= 1; depth++ {
		u, err := url.Parse(link)
		if err != nil || !motionURLAllowed(u) {
			return nil, errMotionSource
		}
		if depth == 0 && !strings.HasSuffix(strings.ToLower(u.Path), ".m3u8") {
			return []string{link}, nil
		}
		data, err := motionMetadata(ctx, link, nil)
		if err != nil {
			return nil, err
		}
		body := strings.TrimSpace(string(data))
		if !strings.HasPrefix(body, "#EXTM3U") {
			return nil, errMotionSource
		}
		if !strings.Contains(body, "#EXT-X-STREAM-INF:") {
			return motionParts(u, body)
		}
		link, err = motionVariant(u, body)
		if err != nil {
			return nil, err
		}
	}
	return nil, errMotionSource
}

func downloadMotionCover(ctx context.Context, link, out string) error {
	parts, err := motionVideoFiles(ctx, link)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(out), ".cover-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	var total int64
	for _, part := range parts {
		resp, err := motionRequest(ctx, part, nil)
		if err != nil {
			return err
		}
		if resp.ContentLength > maxMotionBytes-total {
			resp.Body.Close()
			return errMotionSource
		}
		n, err := io.Copy(f, io.LimitReader(resp.Body, maxMotionBytes-total+1))
		resp.Body.Close()
		total += n
		if err != nil || n == 0 || total > maxMotionBytes {
			return errMotionSource
		}
	}
	var magic [4]byte
	if _, err = f.ReadAt(magic[:], 4); err != nil || total <= 1024 || (string(magic[:]) != "ftyp" && string(magic[:]) != "moov") {
		return errMotionSource
	}
	if err = f.Close(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return os.Rename(f.Name(), out)
}
