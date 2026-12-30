package sources

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrSMBUnsupported is returned when the host has no native SMB adapter.
var ErrSMBUnsupported = errors.New("SMB is unsupported on this platform")

// SMBClient describes a platform SMB mount. On Windows it uses native UNC paths
// (`\\host\share`) and optional `net use` credential binding.
type SMBClient struct{ Host, Share, Username, Password, Domain string }

func NewSMB(host, share, user, password, domain string) *SMBClient {
	host = strings.TrimLeft(strings.TrimSpace(host), `\/`)
	share = strings.Trim(strings.TrimSpace(share), `\/`)
	return &SMBClient{Host: host, Share: share, Username: strings.TrimSpace(user), Password: password, Domain: strings.TrimSpace(domain)}
}
func (s *SMBClient) Name() string               { return "smb" }
func (s *SMBClient) Capabilities() Capabilities { return Capabilities{Browse: true, Stream: true} }

// Supported reports whether a platform adapter is compiled in.
func (s *SMBClient) Supported() bool {
	return runtime.GOOS == "windows"
}

// UNCRoot returns the Windows UNC root path `\\host\share`.
func (s *SMBClient) UNCRoot() string {
	return `\\` + s.Host + `\` + s.Share
}

// UNCPath resolves a relative path inside the share to a full UNC path.
func (s *SMBClient) UNCPath(rel string) string {
	if strings.HasPrefix(rel, `\\`) {
		return rel
	}
	rel = strings.TrimLeft(strings.ReplaceAll(rel, "/", `\`), `\`)
	if rel == "" {
		return s.UNCRoot()
	}
	return s.UNCRoot() + `\` + rel
}

func (s *SMBClient) Connect(ctx context.Context) (string, error) {
	if runtime.GOOS != "windows" {
		return "", ErrSMBUnsupported
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s.Host == "" || s.Share == "" {
		return "", errors.New("smb: host and share are required")
	}
	root := s.UNCRoot()
	if s.Username != "" {
		userArg := s.Username
		if s.Domain != "" && !strings.Contains(userArg, `\`) {
			userArg = s.Domain + `\` + userArg
		}
		// Use Win32 WNetAddConnection2W directly so credentials never appear on a CLI process line.
		if err := wnetConnect(root, userArg, s.Password); err != nil {
			if _, statErr := os.ReadDir(root); statErr != nil {
				return "", fmt.Errorf("smb connect failed: %w", err)
			}
		}
	}
	if _, err := os.ReadDir(root); err != nil {
		return "", fmt.Errorf("smb read %s: %w", root, err)
	}
	return root, nil
}

func (s *SMBClient) Disconnect(ctx context.Context) error {
	if runtime.GOOS != "windows" {
		return ErrSMBUnsupported
	}
	if s.Host == "" || s.Share == "" {
		return nil
	}
	return wnetDisconnect(s.UNCRoot())
}

func (s *SMBClient) Search(context.Context, string) (SearchResult, error) {
	return SearchResult{}, ErrUnsupported
}

func (s *SMBClient) Browse(ctx context.Context, rel string) ([]Track, error) {
	return s.WalkAudio(ctx, rel, nil)
}

// WalkAudio recursively enumerates audio files inside the SMB share.
func (s *SMBClient) WalkAudio(ctx context.Context, rel string, onDir func(string)) ([]Track, error) {
	if runtime.GOOS != "windows" {
		return nil, ErrSMBUnsupported
	}
	if _, err := s.Connect(ctx); err != nil {
		return nil, err
	}
	start := s.UNCPath(rel)
	var out []Track
	err := filepath.WalkDir(start, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // skip unreadable subdirectories
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			if onDir != nil {
				onDir(p)
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".mp3", ".flac", ".ogg", ".wav", ".m4a", ".aac", ".opus", ".wma":
			info, _ := d.Info()
			var sz int64
			if info != nil {
				sz = info.Size()
			}
			title := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			relPath, _ := filepath.Rel(s.UNCRoot(), p)
			artist, album := guessSMBMeta(relPath)
			out = append(out, Track{
				ID:     p,
				Path:   p,
				Title:  title,
				Artist: artist,
				Album:  album,
				Suffix: strings.TrimPrefix(ext, "."),
				Size:   sz,
				Source: "smb",
			})
		}
		return nil
	})
	return out, err
}

func guessSMBMeta(rel string) (artist, album string) {
	segs := strings.Split(filepath.ToSlash(rel), "/")
	if len(segs) >= 3 {
		album = segs[len(segs)-2]
		artist = segs[len(segs)-3]
	} else if len(segs) == 2 {
		album = segs[0]
	}
	return artist, album
}

func (s *SMBClient) Stream(ctx context.Context, t Track) (io.ReadCloser, error) {
	if runtime.GOOS != "windows" {
		return nil, ErrSMBUnsupported
	}
	if _, err := s.Connect(ctx); err != nil {
		return nil, err
	}
	p := t.Path
	if p == "" {
		p = t.ID
	}
	return os.Open(s.UNCPath(p))
}

func (s *SMBClient) Lyrics(context.Context, Track) (Lyrics, error) { return Lyrics{}, ErrUnsupported }
