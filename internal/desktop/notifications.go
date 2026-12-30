package desktop

import (
	"context"
	"log"

	"github.com/egoist/mygo"
)

// NotifyTrack publishes a now-playing notification. Notification failures are
// logged and returned so callers can expose diagnostics without disrupting
// playback.
func NotifyTrack(ctx context.Context, title, artist, album string, artwork []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID: "now-playing", Title: title, Subtitle: artist, Body: album,
		Image: artwork, Silent: true,
	})
	if err := n.ShowContext(ctx); err != nil {
		log.Printf("desktop: now-playing notification: %v", err)
		return err
	}
	return nil
}

// NotificationsSupported reports backend capability without attempting to
// display a notification. It may be called only after MyGo is initialized.
func NotificationsSupported() bool { return mygo.NotificationsSupported() }
