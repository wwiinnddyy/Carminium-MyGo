package desktop

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	ipcOpHandshake = 0
	ipcOpFrame     = 1
	ipcOpClose     = 2
	ipcOpPing      = 3
	ipcOpPong      = 4
)

// DiscordRPC implements the local Discord IPC protocol over named pipes (Windows)
// without third-party dependencies.
type DiscordRPC struct {
	mu        sync.Mutex
	conn      io.ReadWriteCloser
	clientID  string
	username  string
	connected bool
	nonce     int
}

func NewDiscordRPC() *DiscordRPC { return &DiscordRPC{} }

func (d *DiscordRPC) Connected() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.connected
}

func (d *DiscordRPC) Username() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.username
}

func (d *DiscordRPC) Connect(clientID string) error {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return errors.New("discord rpc: empty client id")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.connected && d.clientID == clientID && d.conn != nil {
		return nil
	}
	d.closeLocked()

	conn, err := openDiscordPipe()
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]any{"v": 1, "client_id": clientID})
	if err := writeIPCFrame(conn, ipcOpHandshake, payload); err != nil {
		_ = conn.Close()
		return err
	}
	// Bounded handshake read so a hung pipe never deadlocks the RPC worker.
	type hsResp struct {
		op   uint32
		body []byte
		err  error
	}
	ch := make(chan hsResp, 1)
	go func() {
		op, body, e := readIPCFrame(conn)
		ch <- hsResp{op, body, e}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			_ = conn.Close()
			return r.err
		}
		if r.op == ipcOpClose {
			_ = conn.Close()
			return errors.New("discord ipc closed during handshake")
		}
		var ready struct {
			Data struct {
				User struct {
					Username string `json:"username"`
				} `json:"user"`
			} `json:"data"`
		}
		if json.Unmarshal(r.body, &ready) == nil {
			d.username = ready.Data.User.Username
		}
	case <-time.After(4 * time.Second):
		_ = conn.Close()
		return errors.New("discord ipc handshake timeout")
	}
	d.conn = conn
	d.clientID = clientID
	d.connected = true
	go d.drainLoop(conn)
	return nil
}

// drainLoop prevents the Discord IPC pipe buffer from filling up and responds
// to OP_PING frames cleanly.
func (d *DiscordRPC) drainLoop(conn io.ReadWriteCloser) {
	for {
		op, body, err := readIPCFrame(conn)
		if err != nil {
			d.mu.Lock()
			if d.conn == conn {
				d.closeLocked()
			}
			d.mu.Unlock()
			return
		}
		switch op {
		case ipcOpPing:
			d.mu.Lock()
			if d.conn == conn {
				_ = writeIPCFrame(conn, ipcOpPong, body)
			}
			d.mu.Unlock()
		case ipcOpClose:
			d.mu.Lock()
			if d.conn == conn {
				d.closeLocked()
			}
			d.mu.Unlock()
			return
		}
	}
}

func truncateDiscord(s string, maxRunes int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= maxRunes {
		return string(rs)
	}
	if maxRunes <= 1 {
		return string(rs[:maxRunes])
	}
	return string(rs[:maxRunes-1]) + "…"
}

func (d *DiscordRPC) SetActivity(title, artist, album, briefFmt string, playing, showPaused bool, pos, dur time.Duration) error {
	return d.SetActivityFull(title, artist, "", album, briefFmt, playing, showPaused, pos, dur)
}

func (d *DiscordRPC) SetActivityFull(title, artist, albumArtist, album, briefFmt string, playing, showPaused bool, pos, dur time.Duration) error {
	return d.SetActivityWithCover(title, artist, albumArtist, album, briefFmt, "", playing, showPaused, pos, dur)
}

func (d *DiscordRPC) SetActivityWithCover(title, artist, albumArtist, album, briefFmt, coverURL string, playing, showPaused bool, pos, dur time.Duration) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.connected || d.conn == nil {
		return errors.New("discord rpc: not connected")
	}
	if !playing && !showPaused {
		return d.clearLocked()
	}
	d.nonce++
	if albumArtist == "" {
		albumArtist = artist
	}
	stateText := strings.TrimSpace(briefFmt)
	if stateText == "" {
		stateText = "{artist}"
	}
	stateText = strings.ReplaceAll(stateText, "{title}", title)
	stateText = strings.ReplaceAll(stateText, "{artist}", artist)
	stateText = strings.ReplaceAll(stateText, "{album_artist}", albumArtist)
	stateText = strings.ReplaceAll(stateText, "{album}", album)
	if strings.TrimSpace(stateText) == "" {
		stateText = artist
	}
	if !playing {
		stateText = "⏸ " + stateText
	}
	details := truncateDiscord(title, 128)
	state := truncateDiscord(stateText, 128)
	if len([]rune(details)) < 2 {
		details += "  "
	}
	if len([]rune(state)) < 2 {
		state += "  "
	}

	assets := map[string]any{
		"small_image": DiscordBadgeImageURL,
		"small_text":  "Carminium",
	}
	if strings.TrimSpace(coverURL) != "" {
		largeText := album
		if strings.TrimSpace(largeText) == "" {
			largeText = title
		}
		assets["large_image"] = coverURL
		assets["large_text"] = truncateDiscord(largeText, 128)
	}
	activity := map[string]any{
		"type":    2, // Listening
		"details": details,
		"state":   state,
		"assets":  assets,
	}
	if playing && dur > 0 {
		now := time.Now()
		start := now.Add(-pos).Unix()
		end := now.Add(dur - pos).Unix()
		activity["timestamps"] = map[string]any{"start": start, "end": end}
	}
	frame := map[string]any{
		"cmd": "SET_ACTIVITY",
		"args": map[string]any{
			"pid":      os.Getpid(),
			"activity": activity,
		},
		"nonce": fmt.Sprintf("carminium-%d", d.nonce),
	}
	raw, _ := json.Marshal(frame)
	if err := writeIPCFrame(d.conn, ipcOpFrame, raw); err != nil {
		d.closeLocked()
		return err
	}
	return nil
}

func (d *DiscordRPC) Clear() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.connected || d.conn == nil {
		return nil
	}
	return d.clearLocked()
}

func (d *DiscordRPC) clearLocked() error {
	d.nonce++
	frame := map[string]any{
		"cmd":   "SET_ACTIVITY",
		"args":  map[string]any{"pid": os.Getpid()},
		"nonce": fmt.Sprintf("carminium-clr-%d", d.nonce),
	}
	raw, _ := json.Marshal(frame)
	if err := writeIPCFrame(d.conn, ipcOpFrame, raw); err != nil {
		d.closeLocked()
		return err
	}
	return nil
}

func (d *DiscordRPC) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closeLocked()
}

func (d *DiscordRPC) closeLocked() {
	if d.conn != nil {
		_ = writeIPCFrame(d.conn, ipcOpClose, []byte("{}"))
		_ = d.conn.Close()
		d.conn = nil
	}
	d.connected = false
	d.username = ""
}

func openDiscordPipe() (io.ReadWriteCloser, error) {
	if runtime.GOOS != "windows" {
		return nil, ErrUnsupported
	}
	for i := 0; i < 10; i++ {
		path := fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i)
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err == nil {
			return f, nil
		}
	}
	return nil, errors.New("discord ipc pipe not found")
}

func writeIPCFrame(w io.Writer, op uint32, data []byte) error {
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[0:4], op)
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(len(data)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func readIPCFrame(r io.Reader) (uint32, []byte, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	op := binary.LittleEndian.Uint32(hdr[0:4])
	ln := binary.LittleEndian.Uint32(hdr[4:8])
	if ln > 1<<20 {
		return op, nil, errors.New("discord ipc frame too large")
	}
	buf := make([]byte, ln)
	if _, err := io.ReadFull(r, buf); err != nil {
		return op, nil, err
	}
	return op, buf, nil
}
