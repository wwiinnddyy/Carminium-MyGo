package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"carminium-mygo/internal/library"
	"carminium-mygo/internal/player"
	"carminium-mygo/internal/sources"
)

func (a *App) chooseFolderWithCallback(cb func()) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "添加音乐文件夹", Directory: true})
	if err != nil || len(paths) == 0 {
		return
	}
	root := paths[0]
	go func() {
		a.scanFolder(root)
		if cb != nil {
			a.post(cb)
		}
	}()
}

func (a *App) chooseOsuFolder(cb func()) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择 osu! Songs 文件夹", Directory: true})
	if err != nil || len(paths) == 0 {
		return
	}
	root := paths[0]
	go func() {
		if a.lib != nil {
			_, _ = a.lib.AddFolderWithKind(context.Background(), root, "osu")
		}
		a.scanFolder(root)
		if cb != nil {
			a.post(cb)
		}
	}()
}

func (a *App) addLocalFolderPath(raw string, kind string, cb func()) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return
	}
	info, err := os.Stat(p)
	if err != nil || !info.IsDir() {
		a.showToast("文件夹路径无效或不存在")
		return
	}
	go func() {
		if a.lib != nil && kind != "" {
			_, _ = a.lib.AddFolderWithKind(context.Background(), p, kind)
		}
		a.scanFolder(p)
		if cb != nil {
			a.post(cb)
		}
	}()
}

// testRemoteConnection tests connectivity for Subsonic, WebDAV, or SMB inputs.
func testRemoteConnection(ctx context.Context, in library.RemoteSourceInput) (detail string, openSubsonic bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	switch strings.ToLower(strings.TrimSpace(in.Kind)) {
	case "subsonic":
		if strings.TrimSpace(in.ServerURL) == "" {
			return "", false, fmt.Errorf("请输入服务器地址")
		}
		var sessions mediaSessions
		ver, isOpen, e := sessions.client(in).PingInfo(ctx)
		if e != nil {
			return "", false, e
		}
		if isOpen {
			return fmt.Sprintf("连接成功 · OpenSubsonic %s", ver), true, nil
		}
		return strings.TrimSpace(fmt.Sprintf("连接成功 · %s %s", mediaLabel(in.ProtocolMode), ver)), false, nil
	case "webdav":
		if strings.TrimSpace(in.ServerURL) == "" {
			return "", false, fmt.Errorf("请输入 WebDAV 地址")
		}
		c := sources.NewWebDAV(in.ServerURL, in.Username, in.Password)
		if e := c.Test(ctx); e != nil {
			return "", false, e
		}
		return "连接成功 · WebDAV (PROPFIND 207)", false, nil
	case "smb":
		if strings.TrimSpace(in.Host) == "" || strings.TrimSpace(in.ShareName) == "" {
			return "", false, fmt.Errorf("请输入主机地址和共享名")
		}
		c := sources.NewSMB(in.Host, in.ShareName, in.Username, in.Password, in.Domain)
		root, e := c.Connect(ctx)
		if e != nil {
			return "", false, e
		}
		return fmt.Sprintf("连接成功 · %s", root), false, nil
	default:
		return "", false, fmt.Errorf("不支持的协议类型：%s", in.Kind)
	}
}

// syncRemoteSource runs a full remote library sync and drives the live Sync Overlay.
func (a *App) syncRemoteSource(kind string, id int64, name string) {
	if a.lib == nil {
		return
	}
	a.post(func() {
		a.syncServerName.Set(name)
		a.syncPhaseText.Set("正在连接服务器…")
		a.syncCurrentItem.Set("")
		a.syncProgress.Set(0.06)
		a.syncDone.Set(false)
		a.syncError.Set("")
		a.syncOverlayOpen.Set(true)
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()

		secret, err := a.lib.GetRemoteSourceSecret(ctx, kind, id)
		if err != nil {
			a.finishSyncErr(err)
			return
		}

		var libTracks []library.Track
		var added, removed int
		switch kind {
		case "subsonic":
			added, removed, err = a.syncMedia(ctx, secret, func(pct float64, phase, item string) {
				a.post(func() { a.syncProgress.Set(pct); a.syncPhaseText.Set(phase); a.syncCurrentItem.Set(item) })
			})
		case "webdav":
			c := sources.NewWebDAV(secret.ServerURL, secret.Username, secret.Password)
			a.post(func() {
				a.syncPhaseText.Set("正在扫描 WebDAV 目录…")
				a.syncProgress.Set(0.2)
			})
			dirs := 0
			tracks, err := c.WalkAudio(ctx, "", func(dir string) {
				dirs++
				d := dir
				n := dirs
				a.post(func() {
					a.syncCurrentItem.Set(d)
					a.syncPhaseText.Set(fmt.Sprintf("正在扫描目录（已遍历 %d 个目录）…", n))
					p := 0.2 + 0.6*float64(n%40)/40.0
					a.syncProgress.Set(p)
				})
			})
			if err != nil {
				a.finishSyncErr(err)
				return
			}
			for _, s := range tracks {
				sz := s.Size
				relPath := c.RelativePath(s.Path)
				libTracks = append(libTracks, library.Track{
					ID:         library.PathID(fmt.Sprintf("webdav:%d:%s", id, relPath)),
					Path:       fmt.Sprintf("webdav://%d/%s", id, strings.TrimLeft(relPath, "/")),
					Title:      firstNonEmpty(s.Title, filepath.Base(relPath)),
					Artist:     s.Artist,
					Album:      s.Album,
					FileSize:   &sz,
					Source:     "webdav",
					ServerID:   strconv.FormatInt(id, 10),
					Suffix:     s.Suffix,
					WebDAVPath: relPath,
				})
			}

		case "smb":
			c := sources.NewSMB(secret.Host, secret.ShareName, secret.Username, secret.Password, secret.Domain)
			a.post(func() {
				a.syncPhaseText.Set("正在连接 SMB 共享并扫描音频文件…")
				a.syncProgress.Set(0.2)
			})
			dirs := 0
			tracks, err := c.WalkAudio(ctx, "", func(dir string) {
				dirs++
				d := dir
				n := dirs
				a.post(func() {
					a.syncCurrentItem.Set(d)
					a.syncPhaseText.Set(fmt.Sprintf("正在扫描共享目录（已遍历 %d 个目录）…", n))
					p := 0.2 + 0.6*float64(n%40)/40.0
					a.syncProgress.Set(p)
				})
			})
			if err != nil {
				a.finishSyncErr(err)
				return
			}
			for _, s := range tracks {
				sz := s.Size
				title := firstNonEmpty(s.Title, filepath.Base(s.Path))
				artist, album, albumArtist, genre := s.Artist, s.Album, "", ""
				var trackNum, discNum, year *int
				var durMS *int64
				hasCover := false
				if meta, merr := library.ReadMetadata(ctx, s.Path); merr == nil {
					if meta.Title != "" {
						title = meta.Title
					}
					if meta.Artist != "" {
						artist = meta.Artist
					}
					if meta.Album != "" {
						album = meta.Album
					}
					albumArtist = meta.AlbumArtist
					genre = meta.Genre
					if meta.TrackNumber > 0 {
						tr := meta.TrackNumber
						trackNum = &tr
					}
					if meta.DiscNumber > 0 {
						dn := meta.DiscNumber
						discNum = &dn
					}
					if meta.Year > 0 {
						yr := meta.Year
						year = &yr
					}
					if meta.DurationMS > 0 {
						dm := meta.DurationMS
						durMS = &dm
					}
					hasCover = meta.HasCover
				}
				libTracks = append(libTracks, library.Track{
					ID:          library.PathID(fmt.Sprintf("smb:%d:%s", id, s.Path)),
					Path:        s.Path, // Real Windows UNC path \\host\share\...
					Title:       title,
					Artist:      artist,
					Album:       album,
					AlbumArtist: albumArtist,
					TrackNumber: trackNum,
					DiscNumber:  discNum,
					Year:        year,
					DurationMS:  durMS,
					FileSize:    &sz,
					HasCover:    hasCover,
					Genre:       genre,
					Source:      "smb",
					ServerID:    strconv.FormatInt(id, 10),
					Suffix:      s.Suffix,
				})
			}
		}

		if kind != "subsonic" {
			a.post(func() {
				a.syncPhaseText.Set(fmt.Sprintf("正在写入本地索引（共 %d 首曲目）…", len(libTracks)))
				a.syncProgress.Set(0.92)
			})
			added, removed, err = a.lib.UpsertRemoteTracks(ctx, kind, id, libTracks)
		}
		if err != nil {
			a.finishSyncErr(err)
			return
		}
		a.post(func() {
			_ = a.refreshTracks(context.Background())
			a.refreshPlaylists()
			a.remoteRev.Update(func(v int) int { return v + 1 })
			a.foldersRev.Update(func(v int) int { return v + 1 })
			a.syncProgress.Set(1.0)
			a.syncDone.Set(true)
			a.syncCurrentItem.Set("")
			a.syncPhaseText.Set(fmt.Sprintf("同步完成：索引 %d 首曲目，清理 %d 首失效记录", added, removed))
			a.status.Set(fmt.Sprintf("同步完成：%s（%d 首）", name, added))
		})
	}()
}

func (a *App) finishSyncErr(err error) {
	a.post(func() {
		a.syncDone.Set(true)
		a.syncError.Set(err.Error())
		a.syncPhaseText.Set("同步失败")
		a.status.Set("同步失败：" + err.Error())
	})
}

// resolvePlaybackSource turns a local or remote player.Track into an FFmpeg input + optional HTTP headers.
func (a *App) resolvePlaybackSource(ctx context.Context, pt player.Track) (input string, headers string, err error) {
	src := strings.ToLower(strings.TrimSpace(pt.Source))
	p := strings.TrimSpace(pt.Path)

	if src == "local" {
		return p, "", nil
	}
	var meta Track
	tracks := a.tracks.Peek()
	for i := range tracks {
		if tracks[i].ID == pt.ID {
			meta = tracks[i]
			break
		}
	}
	if src == "" {
		src = strings.ToLower(strings.TrimSpace(meta.Source))
	}
	if src == "" {
		switch {
		case strings.HasPrefix(p, "subsonic://"):
			src = "subsonic"
		case strings.HasPrefix(p, "webdav://"):
			src = "webdav"
		case strings.HasPrefix(p, `\\`):
			src = "smb"
		default:
			src = "local"
		}
	}

	if src == "local" {
		return p, "", nil
	}

	// Check StreamCache hit first for network sources.
	cacheKey := ""
	if a.streamCache != nil && a.settings.StreamCacheEnabled && pt.ID != "" && (src == "subsonic" || src == "webdav") {
		cacheKey = src + "_" + pt.ID
		if _, ok := a.streamCache.Get(cacheKey); ok {
			if cached := a.streamCache.Path(cacheKey); cached != "" {
				return cached, "", nil
			}
		}
	}

	if a.lib == nil {
		return p, "", nil
	}

	switch src {
	case "subsonic":
		sidStr := meta.ServerID
		songID := meta.SubsonicID
		if sidStr == "" || songID == "" {
			trimmed := strings.TrimPrefix(p, "subsonic://")
			parts := strings.SplitN(trimmed, "/", 2)
			if len(parts) == 2 {
				sidStr, songID = parts[0], parts[1]
			}
		}
		sid, _ := strconv.ParseInt(sidStr, 10, 64)
		sec, e := a.lib.GetRemoteSourceSecret(ctx, "subsonic", sid)
		if e != nil {
			return "", "", fmt.Errorf("未找到媒体服务器配置：%w", e)
		}
		var streamURL string
		switch c := a.mediaSessions.client(sec).(type) {
		case *sources.JellyfinClient:
			streamURL, e = c.ResolveStreamURL(ctx, songID)
			if e != nil {
				return "", "", e
			}
		case *sources.SubsonicClient:
			streamURL = c.BuildURL("stream", map[string][]string{"id": {songID}})
		}
		if cacheKey != "" {
			go a.cacheRemoteStream(cacheKey, "subsonic", pt.ID, firstNonEmpty(meta.Suffix, "mp3"), streamURL, "")
		}
		return streamURL, "", nil

	case "webdav":
		sidStr := meta.ServerID
		davPath := meta.WebDAVPath
		if sidStr == "" || davPath == "" {
			trimmed := strings.TrimPrefix(p, "webdav://")
			parts := strings.SplitN(trimmed, "/", 2)
			if len(parts) == 2 {
				sidStr, davPath = parts[0], "/"+parts[1]
			}
		}
		sid, _ := strconv.ParseInt(sidStr, 10, 64)
		sec, e := a.lib.GetRemoteSourceSecret(ctx, "webdav", sid)
		if e != nil {
			return "", "", fmt.Errorf("未找到 WebDAV 服务器配置：%w", e)
		}
		c := sources.NewWebDAV(sec.ServerURL, sec.Username, sec.Password)
		authHdr := c.AuthHeader()
		hdr := ""
		if authHdr != "" {
			hdr = "Authorization: " + authHdr + "\r\n"
		}
		fullURL := c.StreamURL(davPath)
		if cacheKey != "" {
			go a.cacheRemoteStream(cacheKey, "webdav", pt.ID, firstNonEmpty(meta.Suffix, "mp3"), fullURL, authHdr)
		}
		return fullURL, hdr, nil

	case "smb":
		if meta.ServerID != "" {
			if sid, e := strconv.ParseInt(meta.ServerID, 10, 64); e == nil {
				if sec, e := a.lib.GetRemoteSourceSecret(ctx, "smb", sid); e == nil {
					c := sources.NewSMB(sec.Host, sec.ShareName, sec.Username, sec.Password, sec.Domain)
					if _, cerr := c.Connect(ctx); cerr != nil {
						return "", "", fmt.Errorf("连接 SMB 共享失败：%w", cerr)
					}
				}
			}
		}
		return p, "", nil
	}
	return p, "", nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// fetchRemoteCover downloads artwork from the server owning the track.
func (a *App) fetchRemoteCover(ctx context.Context, trackID, source, serverID, coverID string) ([]byte, error) {
	if a.lib == nil || source != "subsonic" || coverID == "" {
		return nil, nil
	}
	sid, err := strconv.ParseInt(strings.TrimSpace(serverID), 10, 64)
	if err != nil || sid <= 0 {
		return nil, nil
	}
	sec, err := a.lib.GetRemoteSourceSecret(ctx, "subsonic", sid)
	if err != nil {
		return nil, err
	}
	clientForSource := a.mediaSessions.client(sec)
	if jf, ok := clientForSource.(*sources.JellyfinClient); ok {
		return jf.Cover(ctx, coverID, 600)
	}
	u := clientForSource.(*sources.SubsonicClient).CoverArtURL(coverID, 600)
	if u == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("cover HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// cacheRemoteStream downloads a remote audio stream into StreamCache asynchronously
// with in-flight deduplication and Content-Length truncation verification.
func (a *App) cacheRemoteStream(key, source, trackID, ext, rawURL, authHeader string) {
	if a.streamCache == nil || !a.settings.StreamCacheEnabled || key == "" || rawURL == "" {
		return
	}
	if _, ok := a.streamCache.Get(key); ok {
		return
	}
	ctx, done := a.mediaSessions.begin(context.Background(), "cache:"+key, 5*time.Minute)
	if done == nil {
		return
	}
	defer done()
	cache := a.streamCache
	cache.Protect(key)
	defer cache.Unprotect(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return
	}
	part, err := cache.OpenPart(key)
	if err != nil {
		return
	}
	n, err := io.Copy(part, resp.Body)
	closeErr := part.Close()
	if err != nil || closeErr != nil || ctx.Err() != nil || n <= 0 {
		cache.Remove(key)
		return
	}
	if _, err := cache.CommitExact(key, source, trackID, "original", ext, n, resp.ContentLength); err == nil {
		a.post(func() { a.cacheRev.Update(func(v int) int { return v + 1 }) })
	}
}

// syncRemoteSourceSilent synchronizes a remote library in the background without opening the modal overlay.
func (a *App) syncRemoteSourceSilent(ctx context.Context, src library.RemoteSource) error {
	if a.lib == nil {
		return fmt.Errorf("library unavailable")
	}
	secret, err := a.lib.GetRemoteSourceSecret(ctx, src.Kind, src.ID)
	if err != nil {
		return err
	}
	var libTracks []library.Track
	switch src.Kind {
	case "subsonic":
		_, _, err = a.syncMedia(ctx, secret, nil)
	case "webdav":
		c := sources.NewWebDAV(secret.ServerURL, secret.Username, secret.Password)
		tracks, err := c.WalkAudio(ctx, "", nil)
		if err != nil {
			return err
		}
		for _, s := range tracks {
			sz := s.Size
			relPath := c.RelativePath(s.Path)
			libTracks = append(libTracks, library.Track{
				ID:     library.PathID(fmt.Sprintf("webdav:%d:%s", src.ID, relPath)),
				Path:   fmt.Sprintf("webdav://%d/%s", src.ID, strings.TrimLeft(relPath, "/")),
				Title:  firstNonEmpty(s.Title, filepath.Base(relPath)),
				Artist: s.Artist, Album: s.Album, FileSize: &sz,
				Source: "webdav", ServerID: strconv.FormatInt(src.ID, 10),
				Suffix: s.Suffix, WebDAVPath: relPath,
			})
		}
	case "smb":
		c := sources.NewSMB(secret.Host, secret.ShareName, secret.Username, secret.Password, secret.Domain)
		tracks, err := c.WalkAudio(ctx, "", nil)
		if err != nil {
			return err
		}
		for _, s := range tracks {
			sz := s.Size
			libTracks = append(libTracks, library.Track{
				ID:   library.PathID(fmt.Sprintf("smb:%d:%s", src.ID, s.Path)),
				Path: s.Path, Title: firstNonEmpty(s.Title, filepath.Base(s.Path)),
				Artist: s.Artist, Album: s.Album, FileSize: &sz,
				Source: "smb", ServerID: strconv.FormatInt(src.ID, 10), Suffix: s.Suffix,
			})
		}
	}
	if src.Kind != "subsonic" {
		_, _, err = a.lib.UpsertRemoteTracks(ctx, src.Kind, src.ID, libTracks)
	}
	if err != nil {
		return err
	}
	a.post(func() {
		_ = a.refreshTracks(context.Background())
		a.refreshPlaylists()
		a.remoteRev.Update(func(v int) int { return v + 1 })
	})
	return nil
}
