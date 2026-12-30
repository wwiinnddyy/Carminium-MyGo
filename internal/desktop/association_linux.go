package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const associationDesktopFile = "carminium.desktop"

func associationDesktopDir() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "applications"), nil
}

func associationExecLine(exe string) string {
	// Exec is first decoded as a desktop entry string, then as quoted
	// arguments; escape backslashes at both levels. %F passes local paths.
	quoted := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`, "\n", `\n`, "\r", `\r`).Replace(exe)
	return `Exec="` + quoted + `" %F`
}

func associationMIMEs() []string {
	types := make([]string, 0, len(associationTypes))
	for _, typ := range associationTypes {
		if !slices.Contains(types, typ.mime) {
			types = append(types, typ.mime)
		}
	}
	return types
}

func registerAssociations(name, exe string) error {
	dir, err := associationDesktopDir()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	types := associationMIMEs()
	entry := "[Desktop Entry]\nType=Application\nName=" + name + "\n" + associationExecLine(exe) +
		"\nIcon=audio-x-generic\nTerminal=false\nCategories=AudioVideo;Audio;Player;\nMimeType=" + strings.Join(types, ";") + ";\nStartupNotify=true\n"
	file, err := os.CreateTemp(dir, ".carminium-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(entry)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(file.Name(), filepath.Join(dir, associationDesktopFile)); err != nil {
		return err
	}
	if update, err := exec.LookPath("update-desktop-database"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		_ = exec.CommandContext(ctx, update, dir).Run()
		cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	args := append([]string{"default", associationDesktopFile}, types...)
	if err := exec.CommandContext(ctx, "xdg-mime", args...).Run(); err != nil {
		return fmt.Errorf("xdg-mime: %w", err)
	}
	return nil
}

// mimeapps.list files are processed in decreasing precedence. Only the first
// application under Default Applications is the selected handler.
func mergeAssociationDefaults(defaults map[string]string, data string) {
	active := false
	for raw := range strings.Lines(data) {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			active = line == "[Default Applications]"
			continue
		}
		if !active || !strings.HasPrefix(line, "audio/") {
			continue
		}
		mime, apps, ok := strings.Cut(line, "=")
		mime = strings.TrimSpace(mime)
		if !ok || defaults[mime] != "" {
			continue
		}
		for app := range strings.SplitSeq(apps, ";") {
			if app = strings.TrimSpace(app); app != "" {
				defaults[mime] = app
				break
			}
		}
	}
}

func readAssociations(status *AssociationStatus) error {
	status.HintKey = "settings.fileAssoc.hint.linux"
	status.CanRegister = true
	dir, err := associationDesktopDir()
	if err != nil {
		return err
	}
	entry, err := os.ReadFile(filepath.Join(dir, associationDesktopFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	execLine := associationExecLine(status.Executable)
	for line := range strings.Lines(string(entry)) {
		if strings.TrimSpace(line) == execLine {
			status.Registered = true
			break
		}
	}
	defaults := make(map[string]string)
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	for _, base := range []string{config, dir} {
		for desktop := range strings.SplitSeq(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
			if desktop != "" && filepath.Base(desktop) == desktop {
				data, _ := os.ReadFile(filepath.Join(base, strings.ToLower(desktop)+"-mimeapps.list"))
				mergeAssociationDefaults(defaults, string(data))
			}
		}
		data, _ := os.ReadFile(filepath.Join(base, "mimeapps.list"))
		mergeAssociationDefaults(defaults, string(data))
	}
	for i, typ := range associationTypes {
		status.Extensions[i].Registered = status.Registered
		status.Extensions[i].Default = defaults[typ.mime] == associationDesktopFile
	}
	return nil
}
