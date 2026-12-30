package desktop

import (
	"errors"

	"github.com/egoist/mygo"
)

// Tray wraps the native tray and owns its menu callbacks.
type Tray struct {
	native  *mygo.Tray
	actions Actions
}

// NewTray creates the application tray with localized labels and left-click toggle.
func NewTray(actions Actions, icon []byte) (*Tray, error) {
	items := trayItems(actions)
	t, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "carminium",
		Icon:    icon,
		ToolTip: "Project Carminium",
		Menu:    mygo.NewMenu(items),
	})
	if err != nil {
		return nil, err
	}
	if actions.ToggleMain != nil {
		t.OnClick(actions.ToggleMain)
	} else if actions.ShowMain != nil {
		t.OnClick(actions.ShowMain)
	}
	return &Tray{native: t, actions: actions}, nil
}

func trayItems(a Actions) []*mygo.MenuItem {
	call := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			if fn != nil {
				fn()
			}
		}
	}
	controls := a.Controls
	return []*mygo.MenuItem{
		{ID: "show", Label: "显示主窗口", Click: call(a.ShowMain)},
		{ID: "hide", Label: "隐藏主窗口", Click: call(a.HideMain)},
		mygo.Separator(),
		{ID: "play-pause", Label: "播放 / 暂停", Click: call(func() {
			if controls != nil {
				controls.PlayPause()
			}
		})},
		{ID: "previous", Label: "上一首", Click: call(func() {
			if controls != nil {
				controls.Previous()
			}
		})},
		{ID: "next", Label: "下一首", Click: call(func() {
			if controls != nil {
				controls.Next()
			}
		})},
		{ID: "like", Label: "喜爱 / 取消喜爱", Click: call(func() {
			if controls != nil {
				controls.ToggleLiked()
			}
		})},
		mygo.Separator(),
		{ID: "settings", Label: "设置", Click: call(a.OpenSettings)},
		{ID: "updates", Label: "检查更新…", Click: call(a.CheckForUpdates)},
		{ID: "quit", Label: "退出", Click: call(a.Quit)},
	}
}

func (t *Tray) SetToolTip(tip string) {
	if t != nil && t.native != nil {
		t.native.SetToolTip(tip)
	}
}

func (t *Tray) SetIcon(icon []byte, template bool) error {
	if t == nil || t.native == nil {
		return errors.New("desktop: tray is closed")
	}
	return t.native.SetIcon(icon, template)
}

func (t *Tray) SetVisible(visible bool) error {
	if t == nil || t.native == nil {
		return errors.New("desktop: tray is closed")
	}
	t.native.SetVisible(visible)
	return nil
}

func (t *Tray) Destroy() {
	if t != nil && t.native != nil {
		t.native.Destroy()
		t.native = nil
	}
}

// TraySupported reports whether the backend can create a tray. NewTray is the
// authoritative check and returns a backend error when unavailable.
func TraySupported() bool { return true }
