package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"carminium-mygo/internal/player"

	"github.com/dhowden/tag"
)

// FileMetadata is the metadata extracted before it is persisted in tracks.
type FileMetadata struct {
	Title, Artist, Album, AlbumArtist, Lyrics, AliasTitle, Genre string
	TrackNumber, DiscNumber, Year                                int
	DurationMS                                                   int64
	Channels                                                     int
	Codec                                                        string
	Profile                                                      string
	SampleRate                                                   int
	BitDepth                                                     int
	Bitrate                                                      int64
	HasCover                                                     bool
	Cover                                                        []byte
}

// ReadMetadata reads embedded tags where dhowden/tag supports the container,
// and fills technical fields from the local probe. Timed sidecars take precedence.
func ReadMetadata(ctx context.Context, path string) (FileMetadata, error) {
	return readMetadata(ctx, path, nil)
}

func readMetadata(ctx context.Context, path string, companions *scanCompanions) (FileMetadata, error) {
	var m FileMetadata
	f, err := os.Open(path)
	if err == nil {
		func() {
			defer f.Close()
			if tm, e := tag.ReadFrom(f); e == nil {
				m.Title, m.Artist, m.Album, m.AlbumArtist = clean(tm.Title()), clean(tm.Artist()), clean(tm.Album()), clean(tm.AlbumArtist())
				m.Year = tm.Year()
				m.Genre = clean(tm.Genre())
				m.Lyrics = tm.Lyrics()
				m.TrackNumber, _ = tm.Track()
				m.DiscNumber, _ = tm.Disc()
				if pic := tm.Picture(); pic != nil && len(pic.Data) != 0 {
					m.HasCover = true
					if companions == nil {
						m.Cover = pic.Data
					}
				}
				if raw := tm.Raw(); raw != nil {
					for k, v := range raw {
						key := strings.ToLower(k)
						if key == "alias" || key == "alias_title" || key == "tit3" {
							if s, ok := v.(string); ok {
								m.AliasTitle = clean(s)
							}
						}
					}
				}
			}
		}()
	}
	probe, probeErr := player.Probe(ctx, player.DecoderConfig{FFprobe: player.FindBinary("", "ffprobe"), ReadTags: m.Title == "" && m.Artist == ""}, path)
	if ctx.Err() != nil {
		return m, ctx.Err()
	}
	if probeErr == nil {
		if m.Title == "" {
			m.Title = probe.Tags["title"]
		}
		if m.Artist == "" {
			m.Artist = probe.Tags["artist"]
		}
		if m.Album == "" {
			m.Album = probe.Tags["album"]
		}
		if m.AlbumArtist == "" {
			m.AlbumArtist = probe.Tags["album_artist"]
		}
		if m.Genre == "" {
			m.Genre = probe.Tags["genre"]
		}
		if m.Year == 0 {
			m.Year = parseInt(probe.Tags["date"])
		}
		if m.TrackNumber == 0 {
			m.TrackNumber = parseInt(probe.Tags["track"])
		}
		if m.DiscNumber == 0 {
			m.DiscNumber = parseInt(probe.Tags["disc"])
		}
		if m.DurationMS == 0 {
			m.DurationMS = int64(probe.Duration * 1000)
		}
		m.Channels = probe.Channels
		m.Codec = probe.Codec
		m.Profile = probe.Profile
		m.SampleRate = probe.SampleRate
		m.BitDepth = probe.BitDepth
		m.Bitrate = probe.Bitrate
	} else if strings.EqualFold(filepath.Ext(path), ".wma") {
		return m, fmt.Errorf("library: WMA metadata unavailable for %s: %w", path, probeErr)
	}
	if text := companions.lyrics(path); text != "" {
		m.Lyrics = text
	}
	if m.Title == "" {
		m.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if !m.HasCover {
		if companions != nil {
			m.HasCover = companions.covers[filepath.Dir(path)]
		} else if b, e := readSiblingCover(path); e == nil {
			m.HasCover = true
			m.Cover = b
		}
	}
	if m.Title == "" && m.Artist == "" && m.Album == "" {
		return m, errors.New("library: no metadata")
	}
	return m, nil
}

func clean(s string) string { return strings.TrimSpace(strings.Trim(s, "\x00")) }
func parseInt(s string) int {
	if i, _ := strconv.Atoi(strings.TrimSpace(strings.Split(s, "/")[0])); i != 0 {
		return i
	}
	return 0
}

const (
	minCoverBytes = 2 * 1024
	maxCoverBytes = 16 * 1024 * 1024
)

func readEmbeddedCover(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tm, err := tag.ReadFrom(f)
	if err != nil {
		return nil, err
	}
	pic := tm.Picture()
	if pic == nil || len(pic.Data) == 0 || len(pic.Data) > maxCoverBytes {
		return nil, os.ErrNotExist
	}
	return pic.Data, nil
}

func readSiblingCover(path string) ([]byte, error) {
	d := filepath.Dir(path)
	entries, e := os.ReadDir(d)
	if e != nil {
		return nil, e
	}
	for _, pref := range coverPrefixes {
		for _, x := range entries {
			if x.IsDir() {
				continue
			}
			n := strings.ToLower(x.Name())
			if !strings.HasPrefix(n, pref) {
				continue
			}
			switch filepath.Ext(n) {
			case ".jpg", ".jpeg", ".png", ".webp":
				info, err := x.Info()
				if err != nil || info.Size() < minCoverBytes || info.Size() > maxCoverBytes {
					continue
				}
				return os.ReadFile(filepath.Join(d, x.Name()))
			}
		}
	}
	return nil, os.ErrNotExist
}
