//go:build windows

package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

func assocSupported() bool { return true }

// associateAudio registers BlankCloud as a program for audio files of the current user.
// Windows does not let a program make itself the default silently: after this BlankCloud is
// in "Open with", and the user ticks "Always" there once.
func associateAudio() error {
	target := assocTarget()
	if target == "" {
		return errors.New("blankcloud.exe not found")
	}
	const progID = "BlankCloud.Audio"
	set := func(path, name, value string) error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue(name, value)
	}
	cmd := `"` + target + `" "%1"`
	base := `Software\Classes\`
	steps := [][3]string{
		{base + progID, "", "BlankCloud audio"},
		{base + progID + `\DefaultIcon`, "", target + ",0"},
		{base + progID + `\shell\open\command`, "", cmd},
		{base + `Applications\blankcloud.exe`, "FriendlyAppName", "BlankCloud"},
		{base + `Applications\blankcloud.exe\shell\open\command`, "", cmd},
	}
	for ext := range audioExts {
		steps = append(steps,
			[3]string{base + "." + ext + `\OpenWithProgids`, progID, ""},
			[3]string{base + `Applications\blankcloud.exe\SupportedTypes`, "." + ext, ""})
	}
	for _, s := range steps {
		if err := set(s[0], s[1], s[2]); err != nil {
			return err
		}
	}
	return nil
}
