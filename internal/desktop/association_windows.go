package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	associationClasses = `Software\Classes\`
	associationCaps    = `Software\Carminium\Capabilities`
	registeredApps     = `Software\RegisteredApplications`
	registeredAppName  = `Carminium`
)

func associationProgID(ext string) string  { return "Carminium.AudioFile" + ext }
func associationCommand(exe string) string { return `"` + exe + `" "%1"` }

// Write only our per-user registrations. Windows owns UserChoice; changing
// defaults requires explicit consent in the Settings page.
func registerAssociations(name, exe string) error {
	var firstErr error
	put := func(path, key, value string) {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err == nil {
			err = k.SetStringValue(key, value)
			k.Close()
		}
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf(`%s\%s: %w`, path, key, err)
		}
	}
	appKey := associationClasses + `Applications\` + filepath.Base(exe)
	icon, command := `"`+exe+`",0`, associationCommand(exe)
	put(appKey, "", name)
	put(appKey, "ApplicationName", name)
	put(appKey, "FriendlyAppName", name)
	put(appKey, "ApplicationIcon", icon)
	put(appKey+`\shell\open\command`, "", command)
	put(associationCaps, "ApplicationName", name)
	put(associationCaps, "ApplicationDescription", name+" Music Player")
	put(associationCaps, "ApplicationIcon", icon)
	for _, typ := range associationTypes {
		id := associationProgID(typ.ext)
		cls := associationClasses + id
		put(cls, "", name+" Audio File")
		put(cls, "FriendlyTypeName", name+" "+typ.label+" Audio")
		put(cls, "MultiSelectModel", "Player")
		put(cls+`\DefaultIcon`, "", icon)
		put(cls+`\shell`, "", "play")
		put(cls+`\shell\play\command`, "", command)
		put(cls+`\shell\open\command`, "", command)
		put(associationClasses+typ.ext+`\OpenWithProgids`, id, "")
		put(appKey+`\SupportedTypes`, typ.ext, "")
		put(associationCaps+`\FileAssociations`, typ.ext, id)
	}
	put(registeredApps, registeredAppName, associationCaps)
	windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify").Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED
	return firstErr
}

func associationValue(root registry.Key, subkey, key string) (string, bool) {
	k, err := registry.OpenKey(root, subkey, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	value, _, err := k.GetStringValue(key)
	return value, err == nil
}

func readAssociations(status *AssociationStatus) error {
	status.CanRegister = true
	status.HintKey = "settings.fileAssoc.hint.win"
	status.SettingsURL = "ms-settings:defaultapps?registeredAppUser=" + registeredAppName
	get := func(subkey, key string) string {
		value, _ := associationValue(registry.CURRENT_USER, subkey, key)
		return value
	}
	status.Registered = get(registeredApps, registeredAppName) == associationCaps && get(associationCaps, "ApplicationName") != ""
	command := associationCommand(status.Executable)
	for i, typ := range associationTypes {
		item := &status.Extensions[i]
		id := associationProgID(typ.ext)
		cls := associationClasses + id
		_, openWith := associationValue(registry.CURRENT_USER, associationClasses+typ.ext+`\OpenWithProgids`, id)
		item.Registered = openWith && get(cls+`\shell\open\command`, "") == command &&
			get(cls+`\shell\play\command`, "") == command && get(associationCaps+`\FileAssociations`, typ.ext) == id
		status.Registered = status.Registered && item.Registered
		choice := get(`Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\`+typ.ext+`\UserChoice`, "ProgId")
		if choice == "" {
			choice, _ = associationValue(registry.CLASSES_ROOT, typ.ext, "")
		}
		item.Default = strings.EqualFold(choice, id)
	}
	return nil
}
