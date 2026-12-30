package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"carminium-mygo/internal/app"
)

const appName = "Project Carminium"

func legacyUserDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "Carminium")
	}
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("APPDATA"); dir != "" {
			return filepath.Join(dir, "Carminium")
		}
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Carminium")
	case "android", "ios":
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			return filepath.Join(dir, "Carminium")
		}
		return filepath.Join(os.TempDir(), "Carminium")
	default:
		if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
			return filepath.Join(dir, "Carminium")
		}
		return filepath.Join(home, ".config", "Carminium")
	}
	return filepath.Join(home, "Carminium")
}

func main() {
	mygo.App.SetName(appName)
	mygo.App.SetVersion(app.Version)
	dataDir := legacyUserDataDir()
	mygo.App.SetPath(mygo.PathUserData, dataDir)
	mygo.App.SetPath(mygo.PathCache, dataDir)
	// The in-app Update page owns scheduled checks. Only the native signed
	// updater may install a MyGo build, and only on explicit request.
	mygo.Use(updater.New(updater.Options{DisableAutomaticChecks: true}))

	a := app.New(dataDir)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		a.ShowMain()
		a.OpenArguments(args, workingDir)
	})
	mygo.App.OnOpenFile(a.OpenFile)
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			a.ShowMain()
		}
	})
	mygo.App.OnWindowAllClosed(func() {
		if !a.TrayResident() {
			mygo.App.Quit()
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.BeforeQuit() })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.Close() })
	mygo.App.WhenReady(func() {
		a.Start()
		if len(os.Args) > 1 {
			if wd, err := os.Getwd(); err == nil {
				a.OpenArguments(os.Args[1:], wd)
			}
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
