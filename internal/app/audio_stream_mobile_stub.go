//go:build !android && !ios

package app

import (
	"context"
	"errors"
	"time"
)

func (s *playSession) startMobileDecoder(context.Context, string, time.Duration, bool) (*pcmDeck, error) {
	return nil, errors.New("mobile decoder is unavailable on desktop")
}
