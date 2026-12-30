//go:build !windows

package app

import (
	"os"

	"github.com/egoist/mygo/ui"
)

func registerFontFile(path, family string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return ui.RegisterFont(data, family)
}
