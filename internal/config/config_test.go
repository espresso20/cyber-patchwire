package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsFollowTheSpecPaths(t *testing.T) {
	p := Build("/repo", "/game", "", "/ud", "/crash")
	checks := map[string][2]string{
		"ScriptsRoot":           {p.ScriptsRoot, "/game/r6/scripts"},
		"OwnedScripts":          {p.OwnedScripts, "/game/r6/scripts/patchwire"},
		"LegacyOwnedScripts":    {p.LegacyOwnedScripts, "/game/r6/scripts/cp2077"},
		"ScriptCache":           {p.ScriptCache, "/game/r6/cache/final.redscripts"},
		"ScriptCacheBK":         {p.ScriptCacheBK, "/game/r6/cache/final.redscripts.bk"},
		"SCC":                   {p.SCC, "/game/engine/tools/scc"},
		"Dylib":                 {p.Dylib, "/game/engine/tools/libscc_lib.dylib"},
		"OverrideArchive":       {p.OverrideArchive, "/game/archive/Mac/patch/patch_99_patchwire.archive"},
		"LegacyOverrideArchive": {p.LegacyOverrideArchive, "/game/archive/Mac/patch/patch_99_cp2077.archive"},
		"InfoPlist":             {p.InfoPlist, "/game/Cyberpunk2077.app/Contents/Info.plist"},
		"StockBackup":           {p.StockBackup, "/repo/backups/final.redscripts.stock"},
		"StockSHAFile":          {p.StockSHAFile, "/repo/backups/final.redscripts.stock.sha256"},
		"StateFile":             {p.StateFile, "/repo/state/state.json"},
		"ToolLog":               {p.ToolLog, "/repo/logs/patchwire.log"},
		"SettingsFile":          {p.SettingsFile, "/repo/config/settings.json"},
		"ModsDir":               {p.ModsDir, "/repo/mods"},
		"UserData":              {p.UserData, "/ud"},
		"CrashReports":          {p.CrashReports, "/crash"},
		"Steam":                 {p.SteamLaunchURL, "steam://rungameid/1091500"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
}

func TestLoadUsesLocalConfigThenEnvironment(t *testing.T) {
	repo := t.TempDir()
	cfg := `{"game_dir": "/from/file", "scc": "/file/scc"}`
	if err := os.WriteFile(filepath.Join(repo, "config.local.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(repo, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if p.GameDir != "/from/file" || p.SCC != "/file/scc" {
		t.Fatalf("local config not applied: %+v", p)
	}
	env := func(k string) (string, bool) {
		switch k {
		case "PATCHWIRE_GAME_DIR":
			return "/from/env", true
		case "PATCHWIRE_SCC":
			return "/env/scc", true
		}
		return "", false
	}
	p, err = Load(repo, env)
	if err != nil {
		t.Fatal(err)
	}
	if p.GameDir != "/from/env" || p.SCC != "/env/scc" {
		t.Fatalf("environment should win: %+v", p)
	}
}

func TestLoadRejectsBadLocalConfig(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "config.local.json"), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(repo, noEnv); err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	if got := ExpandHome("~/x/y"); got != filepath.Join(home, "x", "y") {
		t.Errorf("ExpandHome = %q", got)
	}
	if got := ExpandHome("/abs/~x"); got != "/abs/~x" {
		t.Errorf("ExpandHome changed an absolute path: %q", got)
	}
}

func TestFindRepoWalksUpToGoMod(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/espresso20/cyber-patchwire\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindRepo(deep)
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Fatalf("FindRepo = %q, want %q", got, root)
	}
}

func TestFindRepoFailsOutsideTheRepo(t *testing.T) {
	_, err := FindRepo(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "PATCHWIRE_REPO") {
		t.Fatalf("expected a clear error, got %v", err)
	}
}

// makeRepo writes a fake repo root: go.mod naming the module, and mods/ when withMods.
func makeRepo(t *testing.T, dir string, withMods bool) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/espresso20/cyber-patchwire\n\ngo 1.26.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if withMods {
		if err := os.MkdirAll(filepath.Join(dir, "mods"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func noEnv(string) (string, bool) { return "", false }

func TestResolveRepoEnvWins(t *testing.T) {
	root := t.TempDir()
	exeRepo := makeRepo(t, filepath.Join(root, "exe"), true)
	cwdRepo := makeRepo(t, filepath.Join(root, "cwd"), true)
	env := func(k string) (string, bool) {
		if k == "PATCHWIRE_REPO" {
			return "/elsewhere", true
		}
		return "", false
	}
	got, err := ResolveRepo(env, filepath.Join(exeRepo, "bin", "patchwire"), cwdRepo)
	if err != nil || got != "/elsewhere" {
		t.Fatalf("got %q, %v; want the PATCHWIRE_REPO value", got, err)
	}
}

func TestResolveRepoUsesExecutableBeforeCwd(t *testing.T) {
	root := t.TempDir()
	exeRepo := makeRepo(t, filepath.Join(root, "exe"), true)
	cwdRepo := makeRepo(t, filepath.Join(root, "cwd"), true)
	exe := filepath.Join(exeRepo, "bin", "patchwire")
	mustWriteFile(t, exe)
	want, _ := filepath.EvalSymlinks(exeRepo)
	got, err := ResolveRepo(noEnv, exe, cwdRepo)
	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestResolveRepoFollowsSymlinkedExecutable(t *testing.T) {
	root := t.TempDir()
	exeRepo := makeRepo(t, filepath.Join(root, "exe"), true)
	target := filepath.Join(exeRepo, "bin", "patchwire")
	mustWriteFile(t, target)
	linkDir := filepath.Join(root, "home", ".local", "bin")
	if err := os.MkdirAll(linkDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(linkDir, "patchwire")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	cwdRepo := makeRepo(t, filepath.Join(root, "cwd"), true)
	got, err := ResolveRepo(noEnv, link, cwdRepo)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(exeRepo)
	if got != want {
		t.Fatalf("got %q, want the repo behind the link %q", got, want)
	}
}

func TestResolveRepoNeedsModsFolderForExecutable(t *testing.T) {
	root := t.TempDir()
	noMods := makeRepo(t, filepath.Join(root, "exe"), false)
	cwdRepo := makeRepo(t, filepath.Join(root, "cwd"), true)
	exe := filepath.Join(noMods, "bin", "patchwire")
	mustWriteFile(t, exe)
	if got, err := ResolveRepo(noEnv, exe, cwdRepo); err == nil {
		t.Fatalf("got %q; want no repo: the executable's folder has no mods/, and an installed copy ignores the working directory", got)
	}
}

func TestResolveRepoInstalledCopyIgnoresCwd(t *testing.T) {
	root := t.TempDir()
	cwdRepo := makeRepo(t, filepath.Join(root, "cwd"), true)
	exe := filepath.Join(root, "home", ".local", "bin", "patchwire")
	mustWriteFile(t, exe)
	if got, err := ResolveRepo(noEnv, exe, cwdRepo); err == nil {
		t.Fatalf("got %q; an installed copy run inside a checkout must not use the repo", got)
	}
}

func TestResolveRepoFallsBackToCwdForGoRun(t *testing.T) {
	root := t.TempDir()
	cwdRepo := makeRepo(t, filepath.Join(root, "cwd"), true)
	exe := filepath.Join(root, "go-build1234", "b001", "exe", "patchwire")
	mustWriteFile(t, exe)
	got, err := ResolveRepo(noEnv, exe, filepath.Join(cwdRepo, "sub"))
	if err != nil || got != cwdRepo {
		t.Fatalf("got %q, %v; want %q", got, err, cwdRepo)
	}
}

func TestResolveRepoFailsWhenNothingMatches(t *testing.T) {
	if _, err := ResolveRepo(noEnv, "", t.TempDir()); err == nil {
		t.Error("no error when no repo is found")
	}
}

func mustWriteFile(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("bin"), 0o755); err != nil { //nolint:gosec // test binary stand-in
		t.Fatal(err)
	}
}

func TestLegacyEnvNamesFallBack(t *testing.T) {
	repo := t.TempDir()
	legacyOnly := func(k string) (string, bool) {
		switch k {
		case "CP2077_GAME_DIR":
			return "/legacy/game", true
		case "CP2077_SCC":
			return "/legacy/scc", true
		}
		return "", false
	}
	p, err := Load(repo, legacyOnly)
	if err != nil {
		t.Fatal(err)
	}
	if p.GameDir != "/legacy/game" || p.SCC != "/legacy/scc" {
		t.Fatalf("legacy names not used when the new ones are unset: %+v", p)
	}
	both := func(k string) (string, bool) {
		if v, ok := legacyOnly(k); ok {
			return v, ok
		}
		switch k {
		case "PATCHWIRE_GAME_DIR":
			return "/new/game", true
		case "PATCHWIRE_SCC":
			return "/new/scc", true
		}
		return "", false
	}
	p, err = Load(repo, both)
	if err != nil {
		t.Fatal(err)
	}
	if p.GameDir != "/new/game" || p.SCC != "/new/scc" {
		t.Fatalf("PATCHWIRE_* should win over CP2077_*: %+v", p)
	}
}

func TestLegacyRepoEnvFallsBack(t *testing.T) {
	root := t.TempDir()
	cwdRepo := makeRepo(t, filepath.Join(root, "cwd"), true)
	legacy := func(k string) (string, bool) {
		if k == "CP2077_REPO" {
			return "/legacy-repo", true
		}
		return "", false
	}
	got, err := ResolveRepo(legacy, "", cwdRepo)
	if err != nil || got != "/legacy-repo" {
		t.Fatalf("got %q, %v; want the CP2077_REPO value", got, err)
	}
	both := func(k string) (string, bool) {
		if k == "PATCHWIRE_REPO" {
			return "/new-repo", true
		}
		return legacy(k)
	}
	got, err = ResolveRepo(both, "", cwdRepo)
	if err != nil || got != "/new-repo" {
		t.Fatalf("got %q, %v; want the PATCHWIRE_REPO value", got, err)
	}
}

func TestResolveMode(t *testing.T) {
	root := t.TempDir()
	repo, err := filepath.EvalSymlinks(makeRepo(t, filepath.Join(root, "repo"), true))
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)
	exeIn := filepath.Join(repo, "bin", "patchwire")
	exeOut := filepath.Join(root, "Applications", "PatchWire.app", "Contents", "MacOS", "PatchWire")
	nowhere := filepath.Join(root, "nowhere")
	if err := os.MkdirAll(filepath.Dir(exeIn), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exeIn, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	envOf := func(kv ...string) Env {
		return func(k string) (string, bool) {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1], true
				}
			}
			return "", false
		}
	}
	appSupport := filepath.Join(home, "Library", "Application Support", "PatchWire")
	tests := []struct {
		name     string
		env      Env
		exe, cwd string
		mode     Mode
		root     string
	}{
		{"PATCHWIRE_REPO set", envOf("PATCHWIRE_REPO", "/elsewhere"), exeOut, nowhere, Dev, "/elsewhere"},
		{"walk-up from the executable", noEnv, exeIn, nowhere, Dev, repo},
		{"walk-up from the working directory under go run", noEnv, filepath.Join(root, "go-build1", "exe", "patchwire"), repo, Dev, repo},
		{"an installed copy ignores the working directory", noEnv, exeOut, repo, Installed, appSupport},
		{"nothing found", noEnv, exeOut, nowhere, Installed, appSupport},
		{"PATCHWIRE_HOME override", envOf("PATCHWIRE_HOME", "/data/pw"), exeOut, nowhere, Installed, "/data/pw"},
		{"PATCHWIRE_HOME with a tilde", envOf("PATCHWIRE_HOME", "~/pw"), exeOut, nowhere, Installed, filepath.Join(home, "pw")},
		{"a repo beats PATCHWIRE_HOME", envOf("PATCHWIRE_HOME", "/data/pw"), exeIn, nowhere, Dev, repo},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mode, got, err := Resolve(tc.env, tc.exe, tc.cwd)
			if err != nil {
				t.Fatal(err)
			}
			if mode != tc.mode || got != tc.root {
				t.Errorf("got %v %q, want %v %q", mode, got, tc.mode, tc.root)
			}
		})
	}
}

func TestInstalledLayout(t *testing.T) {
	p := BuildInstalled("/data", "/game", "", "/ud", "/crash")
	want := map[string][2]string{
		"SettingsFile": {p.SettingsFile, "/data/settings.json"},
		"ModsDir":      {p.ModsDir, "/data/mods"},
		"StateFile":    {p.StateFile, "/data/state/state.json"},
		"BackupsDir":   {p.BackupsDir, "/data/backups"},
		"ReportsDir":   {p.ReportsDir, "/data/reports"},
		"ToolLog":      {p.ToolLog, "/data/logs/patchwire.log"},
		"Repo":         {p.Repo, "/data"},
	}
	for name, v := range want {
		if v[0] != v[1] {
			t.Errorf("%s = %q, want %q", name, v[0], v[1])
		}
	}
	if p.Mode != Installed {
		t.Errorf("mode = %v", p.Mode)
	}
	if d := Build("/repo", "/game", "", "", ""); d.Mode != Dev || d.SettingsFile != "/repo/config/settings.json" {
		t.Errorf("dev layout changed: %v %q", d.Mode, d.SettingsFile)
	}
}

func TestModsFolderRoundTripAndHomeExpansion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "config.local.json"), []byte(`{"game_dir": "/games/cp"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := LoadMode(Dev, repo, noEnv)
	if err != nil || p.ModsFolder != "" {
		t.Fatalf("unset: %q, %v", p.ModsFolder, err)
	}

	if err := SaveModsFolder(p, "~/Downloads/Cyberpunk Mods"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(repo, "config.local.json"))
	if !strings.Contains(string(data), `"game_dir": "/games/cp"`) || !strings.Contains(string(data), `"mods_folder": "~/Downloads/Cyberpunk Mods"`) {
		t.Fatalf("saved file = %s", data)
	}

	p, err = LoadMode(Dev, repo, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "Downloads", "Cyberpunk Mods")
	if p.ModsFolder != want {
		t.Fatalf("ModsFolder = %q, want %q", p.ModsFolder, want)
	}
	if p.GameDir != "/games/cp" {
		t.Fatalf("GameDir = %q, the other keys must still load", p.GameDir)
	}
}

func TestSavesPathsAndBackupSetting(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := Build("/repo", "/game", "", "/ud", "/crash")
	if p.SavesDir != "/ud/saves" || p.SaveBackupsDir != "/repo/save-backups" || !p.BackupSavesBeforeBuild {
		t.Fatalf("defaults: %q %q %v", p.SavesDir, p.SaveBackupsDir, p.BackupSavesBeforeBuild)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "config.local.json"), []byte(`{"game_dir": "/games/cp"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := LoadMode(Dev, repo, noEnv)
	if err != nil || !p.BackupSavesBeforeBuild {
		t.Fatalf("absent key must mean true: %v, %v", p.BackupSavesBeforeBuild, err)
	}
	if err := SaveBackupBeforeBuild(p, false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(repo, "config.local.json"))
	if !strings.Contains(string(data), `"save_backup_before_build": false`) || !strings.Contains(string(data), `"game_dir": "/games/cp"`) {
		t.Fatalf("saved file = %s", data)
	}
	p, err = LoadMode(Dev, repo, noEnv)
	if err != nil || p.BackupSavesBeforeBuild {
		t.Fatalf("after off: %v, %v", p.BackupSavesBeforeBuild, err)
	}

	env := func(k string) (string, bool) {
		if k == "PATCHWIRE_SAVES_DIR" {
			return "/elsewhere/saves", true
		}
		return "", false
	}
	p, err = LoadMode(Dev, repo, env)
	if err != nil || p.SavesDir != "/elsewhere/saves" {
		t.Fatalf("env override: %q, %v", p.SavesDir, err)
	}
}

func TestNexusAutoCheckDefaultsOnAndRoundTrips(t *testing.T) {
	repo := t.TempDir()
	p, err := LoadMode(Dev, repo, noEnv)
	if err != nil || !p.NexusAutoCheck {
		t.Fatalf("absent key must mean true: %v, %v", p.NexusAutoCheck, err)
	}
	if err := SaveNexusAutoCheck(p, false); err != nil {
		t.Fatal(err)
	}
	p, err = LoadMode(Dev, repo, noEnv)
	if err != nil || p.NexusAutoCheck {
		t.Fatalf("after off: %v, %v", p.NexusAutoCheck, err)
	}
}

func TestSelfUpdateCheckDefaultsOnAndRoundTrips(t *testing.T) {
	repo := t.TempDir()
	p, err := LoadMode(Dev, repo, noEnv)
	if err != nil || !p.SelfUpdateCheck {
		t.Fatalf("absent key must mean true: %v, %v", p.SelfUpdateCheck, err)
	}
	if err := SaveSelfUpdateCheck(p, false); err != nil {
		t.Fatal(err)
	}
	p, err = LoadMode(Dev, repo, noEnv)
	if err != nil || p.SelfUpdateCheck || !p.NexusAutoCheck {
		t.Fatalf("after off: %v, %v, nexus %v", p.SelfUpdateCheck, err, p.NexusAutoCheck)
	}
}

func TestCompatRefreshDefaultsOnAndRoundTrips(t *testing.T) {
	repo := t.TempDir()
	p, err := LoadMode(Dev, repo, noEnv)
	if err != nil || !p.CompatRefresh {
		t.Fatalf("absent key must mean true: %v, %v", p.CompatRefresh, err)
	}
	if err := SaveCompatRefresh(p, false); err != nil {
		t.Fatal(err)
	}
	p, err = LoadMode(Dev, repo, noEnv)
	if err != nil || p.CompatRefresh || !p.SelfUpdateCheck || !p.NexusAutoCheck {
		t.Fatalf("after off: %v, %v, selfupdate %v, nexus %v", p.CompatRefresh, err, p.SelfUpdateCheck, p.NexusAutoCheck)
	}
	if err := SaveCompatRefresh(p, true); err != nil {
		t.Fatal(err)
	}
	if p, err = LoadMode(Dev, repo, noEnv); err != nil || !p.CompatRefresh {
		t.Fatalf("after on: %v, %v", p.CompatRefresh, err)
	}
}

func TestScriptEditorDefaultsToAutoAndRoundTrips(t *testing.T) {
	repo := t.TempDir()
	p, err := LoadMode(Dev, repo, noEnv)
	if err != nil || p.ScriptEditor != EditorAuto {
		t.Fatalf("absent key must mean auto: %q, %v", p.ScriptEditor, err)
	}
	if err := SaveScriptEditor(p, EditorVSCode); err != nil {
		t.Fatal(err)
	}
	if p, err = LoadMode(Dev, repo, noEnv); err != nil || p.ScriptEditor != EditorVSCode || !p.CompatRefresh {
		t.Fatalf("after vscode: %q, %v", p.ScriptEditor, err)
	}
	if err := SaveScriptEditor(p, "emacs"); err == nil {
		t.Fatal("an unknown editor was saved")
	}
	path := filepath.Join(repo, "config.local.json")
	if err := os.WriteFile(path, []byte(`{"script_editor": "nano"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if p, err = LoadMode(Dev, repo, noEnv); err != nil || p.ScriptEditor != EditorAuto {
		t.Fatalf("unknown value in file must fall back to auto: %q, %v", p.ScriptEditor, err)
	}
}

// The empty-argument fallbacks must resolve under HOME, so a test that leaves
// them empty can only reach the temp home the package's TestMain sets.
func TestEmptyFallbacksResolveUnderHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	p := Build("/repo", "/game", "", "", "")
	for name, got := range map[string]string{
		"UserData":     p.UserData,
		"CrashReports": p.CrashReports,
		"SavesDir":     p.SavesDir,
	} {
		if !strings.HasPrefix(got, home+string(filepath.Separator)) {
			t.Errorf("%s = %s, want it under %s", name, got, home)
		}
	}
}
