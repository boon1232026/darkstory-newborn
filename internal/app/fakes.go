package app

import (
	"bytes"
	"embed"
	"os"
	"path/filepath"
)

// "Wine on Windows": the Doorstop loader (winhttp.dll) + DSFakes Harmony
// plugin sit next to the game exe so each launched process answers the
// game's hardware-identity reads itself — per-process fake hwid/MAC/key
// from env vars, empty adapter list and WMI, exactly what the game sees
// under Wine. No shared registry or adapter changes needed.

//go:embed dsfakes/winhttp.dll dsfakes/DSFakes.dll dsfakes/0Harmony.dll
var dsfakesFS embed.FS

const doorstopINI = `# Doorstop injected by the launcher - makes this process look like a
# separate machine (DSFakes plugin). Delete winhttp.dll to disable.
[General]
enabled=true
target_assembly=DSFakes.dll
redirect_output_log=false
ignore_disable_switch=false

[UnityMono]
dll_search_path_override=
debug_enabled=false
debug_address=127.0.0.1:10000
debug_suspend=false

[Il2Cpp]
coreclr_path=
corlib_dir=
`

var fakesFiles = []string{"winhttp.dll", "DSFakes.dll", "0Harmony.dll"}

// deployFakes drops the loader + plugin into <folder>\Game\ (same content
// = skipped) and writes doorstop_config.ini. Only works when the real game
// exe is present.
func deployFakes(folder string) error {
	dir := filepath.Join(folder, GameDir)
	if _, err := os.Stat(filepath.Join(dir, GameExe)); err != nil {
		return err
	}
	for _, name := range fakesFiles {
		data, err := dsfakesFS.ReadFile("dsfakes/" + name)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, name)
		if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := os.WriteFile(dst, data, 0644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, "doorstop_config.ini"),
		[]byte(doorstopINI), 0644)
}

// removeFakes deletes the Doorstop loader so a real-machine window (group
// 0) launches with a clean process.
func removeFakes(folder string) {
	dir := filepath.Join(folder, GameDir)
	for _, name := range append(fakesFiles, "doorstop_config.ini") {
		os.Remove(filepath.Join(dir, name))
	}
}
