// Package config resolves the repo, game and tool paths.
//
// Precedence, highest first: environment variables (PATCHWIRE_GAME_DIR,
// PATCHWIRE_SCC, or the legacy CP2077_GAME_DIR and CP2077_SCC when the new
// name is unset), then config.local.json at the repo root, then the defaults.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// SteamLaunchURL starts the game through Steam. Launch options such as
// -skipStartScreen are set in Steam, not passed here.
const SteamLaunchURL = "steam://rungameid/1091500"

// BuildTimeoutSeconds bounds one scc run.
const BuildTimeoutSeconds = 180

// MinFreeBytes is the free disk space below which doctor warns.
const MinFreeBytes = 2 * 1024 * 1024 * 1024

// Mode is how PatchWire finds its mods and keeps its data. It is chosen once
// at startup.
type Mode int

const (
	// Dev means a repo checkout was found. Mods, settings, state, logs and the rest
	// live in the repo, as they always have.
	Dev Mode = iota
	// Installed means no repo was found. The bundled mods ship in the binary and
	// user data lives in the data root, ~/Library/Application Support/PatchWire.
	Installed
)

// String is the word the doctor line shows.
func (m Mode) String() string {
	if m == Installed {
		return "installed"
	}
	return "dev"
}

// Paths holds every file and folder the tool reads or writes.
type Paths struct {
	// Platform is the kind of game install the paths are for.
	Platform Platform
	// Mode says whether Repo is a repo checkout (Dev) or the data root
	// (Installed).
	Mode Mode
	// Repo is the folder that holds config.local.json, staging/ and the rest of
	// the tool's own data: the repo in Dev mode, the data root in Installed mode.
	Repo               string
	GameDir            string
	SCC                string
	ScriptsRoot        string
	OwnedScripts       string
	LegacyOwnedScripts string
	ScriptCache        string
	ScriptCacheBK      string
	// Dylib is scc's shared library: libscc_lib.dylib on macOS,
	// libscc_lib.so on Linux.
	Dylib                 string
	OverrideArchive       string
	LegacyOverrideArchive string
	// InfoPlist is the macOS app's Info.plist, where the game version is read.
	// Empty on Linux.
	InfoPlist string
	// GameExe is the Windows game's Cyberpunk2077.exe, where the game version
	// is read on Linux. Empty on macOS.
	GameExe string
	// ProtonUser is the Windows user folder in the game's Proton prefix. Empty
	// on macOS.
	ProtonUser   string
	UserData     string
	CrashReports string
	ModsDir      string
	// ModsFolder is where the player keeps mod downloads, from mods_folder in
	// config.local.json. Empty when unset.
	ModsFolder string
	// SavesDir is the game's save folder: <UserData>/saves on macOS, Saved
	// Games/CD Projekt Red/Cyberpunk 2077 in the Proton prefix on Linux.
	// PATCHWIRE_SAVES_DIR overrides it.
	SavesDir string
	// SaveBackupsDir holds the save backups, <data root>/save-backups.
	SaveBackupsDir string
	// ProfilesDir holds the saved profiles, <data root>/profiles.
	ProfilesDir string
	// BackupSavesBeforeBuild is save_backup_before_build in config.local.json.
	// It defaults to true.
	BackupSavesBeforeBuild bool
	// NexusAutoCheck is nexus_check_updates in config.local.json: check
	// downloaded mods for new versions once a day when a Nexus key is stored.
	// It defaults to true. The key itself is never in any file.
	NexusAutoCheck bool
	// SelfUpdateCheck is selfupdate_check in config.local.json: ask GitHub once
	// a day whether a newer PatchWire exists. It defaults to true.
	SelfUpdateCheck bool
	// CompatRefresh is compat_refresh in config.local.json: download the
	// works-on-Mac list from GitHub at most once a day. It defaults to true.
	CompatRefresh bool
	// ScriptEditor is script_editor in config.local.json: which editor opens a
	// player-made mod's script. One of the Editor constants. It defaults to auto.
	ScriptEditor string
	// DownloadedDir holds the third-party mods the importer installed, one
	// folder per mod. It sits beside mods/ in both modes.
	DownloadedDir string
	ConfigDir     string
	SettingsFile  string
	BackupsDir    string
	StockBackup   string
	StockSHAFile  string
	StateFile     string
	StateDir      string
	// ModNotesFile keeps each mod's note and tags. It is in the state folder,
	// never in a mod folder.
	ModNotesFile string
	// ArchiveDir is where loose .archive mods go, archive/Mac/mod (macOS) or
	// archive/pc/mod (Linux) in the game folder. ArchiveLedger records the files the build placed there.
	ArchiveDir     string
	ArchiveLedger  string
	ReportsDir     string
	LogsDir        string
	ToolLog        string
	SteamLaunchURL string
}

// Env is the subset of the process environment that config reads.
type Env func(key string) (string, bool)

// envNamed returns the first of names that is set. The PATCHWIRE_* name comes
// first, so it wins when both it and the legacy CP2077_* name are set.
func envNamed(env Env, names ...string) (string, bool) {
	for _, k := range names {
		if v, ok := env(k); ok {
			return v, true
		}
	}
	return "", false
}

// OSEnv reads the real process environment.
func OSEnv(key string) (string, bool) {
	return os.LookupEnv(key)
}

// Build derives every path from the repo and game folders. It does no I/O.
// An empty scc, userData or crashReports takes the default location.
func Build(repo, gameDir, scc, userData, crashReports string) Paths {
	return build(Dev, repo, gameDir, scc, userData, crashReports)
}

// BuildInstalled is Build for installed mode: root is the data root. Settings
// sit directly in it, and the mods folder holds the bundled mods the tool
// copies out of the binary.
func BuildInstalled(root, gameDir, scc, userData, crashReports string) Paths {
	return build(Installed, root, gameDir, scc, userData, crashReports)
}

func build(mode Mode, repo, gameDir, scc, userData, crashReports string) Paths {
	return buildFor(Host, mode, repo, gameDir, scc, userData, crashReports)
}

// BuildFor is Build for a given platform. Tests use it to check both layouts.
func BuildFor(platform Platform, repo, gameDir, scc, userData, crashReports string) Paths {
	return buildFor(platform, Dev, repo, gameDir, scc, userData, crashReports)
}

func buildFor(platform Platform, mode Mode, repo, gameDir, scc, userData, crashReports string) Paths {
	home, _ := os.UserHomeDir()
	archiveDir, libName := "Mac", "libscc_lib.dylib"
	var infoPlist, gameExe, protonUser, savesDir string
	switch platform {
	case Linux:
		archiveDir, libName = "pc", "libscc_lib.so"
		gameExe = filepath.Join(gameDir, "bin", "x64", "Cyberpunk2077.exe")
		protonUser = ProtonUser(gameDir)
		if userData == "" {
			userData = filepath.Join(protonUser, "AppData", "Local", "CD Projekt Red", "Cyberpunk 2077")
			savesDir = filepath.Join(protonUser, "Saved Games", "CD Projekt Red", "Cyberpunk 2077")
		}
		if crashReports == "" {
			crashReports = filepath.Join(protonUser, "AppData", "Local", "REDEngine", "ReportQueue")
		}
	default:
		infoPlist = filepath.Join(gameDir, "Cyberpunk2077.app", "Contents", "Info.plist")
		if userData == "" {
			userData = filepath.Join(home, "Library", "Application Support", "CD Projekt Red", "Cyberpunk 2077")
		}
		if crashReports == "" {
			crashReports = filepath.Join(home, "Library", "Logs", "DiagnosticReports")
		}
	}
	if savesDir == "" {
		savesDir = filepath.Join(userData, "saves")
	}
	if scc == "" {
		scc = filepath.Join(gameDir, "engine", "tools", "scc")
	}
	scriptsRoot := filepath.Join(gameDir, "r6", "scripts")
	cacheDir := filepath.Join(gameDir, "r6", "cache")
	backups := filepath.Join(repo, "backups")
	stock := filepath.Join(backups, "final.redscripts.stock")
	state := filepath.Join(repo, "state")
	logs := filepath.Join(repo, "logs")
	configDir, settings := filepath.Join(repo, "config"), filepath.Join(repo, "config", "settings.json")
	if mode == Installed {
		configDir, settings = repo, filepath.Join(repo, "settings.json")
	}
	return Paths{
		Platform:               platform,
		Mode:                   mode,
		Repo:                   repo,
		GameDir:                gameDir,
		SCC:                    scc,
		ScriptsRoot:            scriptsRoot,
		OwnedScripts:           filepath.Join(scriptsRoot, "patchwire"),
		LegacyOwnedScripts:     filepath.Join(scriptsRoot, "cp2077"),
		ScriptCache:            filepath.Join(cacheDir, "final.redscripts"),
		ScriptCacheBK:          filepath.Join(cacheDir, "final.redscripts.bk"),
		Dylib:                  filepath.Join(gameDir, "engine", "tools", libName),
		OverrideArchive:        filepath.Join(gameDir, "archive", archiveDir, "patch", "patch_99_patchwire.archive"),
		LegacyOverrideArchive:  filepath.Join(gameDir, "archive", archiveDir, "patch", "patch_99_cp2077.archive"),
		InfoPlist:              infoPlist,
		GameExe:                gameExe,
		ProtonUser:             protonUser,
		UserData:               userData,
		CrashReports:           crashReports,
		ModsDir:                filepath.Join(repo, "mods"),
		DownloadedDir:          filepath.Join(repo, "downloaded"),
		SavesDir:               savesDir,
		SaveBackupsDir:         filepath.Join(repo, "save-backups"),
		ProfilesDir:            filepath.Join(repo, "profiles"),
		BackupSavesBeforeBuild: true,
		NexusAutoCheck:         true,
		SelfUpdateCheck:        true,
		CompatRefresh:          true,
		ScriptEditor:           EditorAuto,
		ConfigDir:              configDir,
		SettingsFile:           settings,
		BackupsDir:             backups,
		StockBackup:            stock,
		StockSHAFile:           stock + ".sha256",
		StateFile:              filepath.Join(state, "state.json"),
		StateDir:               state,
		ModNotesFile:           filepath.Join(state, "mod-notes.json"),
		ArchiveDir:             filepath.Join(gameDir, "archive", archiveDir, "mod"),
		ArchiveLedger:          filepath.Join(state, "archives.json"),
		ReportsDir:             filepath.Join(repo, "reports"),
		LogsDir:                logs,
		ToolLog:                filepath.Join(logs, "patchwire.log"),
		SteamLaunchURL:         SteamLaunchURL,
	}
}

type localConfig struct {
	GameDir    string `json:"game_dir"`
	SCC        string `json:"scc"`
	ModsFolder string `json:"mods_folder"`
	// SaveBackupBeforeBuild is a pointer so that an absent key means true.
	SaveBackupBeforeBuild *bool `json:"save_backup_before_build"`
	// NexusCheckUpdates is a pointer so that an absent key means true.
	NexusCheckUpdates *bool `json:"nexus_check_updates"`
	// SelfUpdateCheck is a pointer so that an absent key means true.
	SelfUpdateCheck *bool `json:"selfupdate_check"`
	// CompatRefresh is a pointer so that an absent key means true.
	CompatRefresh *bool `json:"compat_refresh"`
	// ScriptEditor is one of the Editor constants. An absent or unknown value means auto.
	ScriptEditor string `json:"script_editor"`
}

// The script editor choices. Auto opens the script in Visual Studio Code when
// the code command is on PATH, and in the default text editor when it is not.
const (
	EditorAuto    = "auto"
	EditorVSCode  = "vscode"
	EditorDefault = "default"
)

// ValidEditor reports whether v is one of the Editor constants.
func ValidEditor(v string) bool {
	return v == EditorAuto || v == EditorVSCode || v == EditorDefault
}

// Load resolves the paths for the repo at repo. It reads config.local.json
// when present and applies the environment overrides.
func Load(repo string, env Env) (Paths, error) {
	return LoadMode(Dev, repo, env)
}

// LoadMode is Load for either mode. root is the repo (Dev) or the data root
// (Installed).
func LoadMode(mode Mode, repo string, env Env) (Paths, error) {
	home, _ := os.UserHomeDir()
	gameDir := defaultGameDir(Host, home)
	var scc, modsFolder string
	backupSaves := true
	nexusAuto := true
	selfUpdate := true
	compatRefresh := true
	scriptEditor := EditorAuto

	data, err := os.ReadFile(filepath.Join(repo, "config.local.json"))
	switch {
	case err == nil:
		var cfg localConfig
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Paths{}, fmt.Errorf("config.local.json is not valid JSON: %w", err)
		}
		if cfg.GameDir != "" {
			gameDir = cfg.GameDir
		}
		scc = cfg.SCC
		modsFolder = cfg.ModsFolder
		if cfg.SaveBackupBeforeBuild != nil {
			backupSaves = *cfg.SaveBackupBeforeBuild
		}
		if cfg.NexusCheckUpdates != nil {
			nexusAuto = *cfg.NexusCheckUpdates
		}
		if cfg.SelfUpdateCheck != nil {
			selfUpdate = *cfg.SelfUpdateCheck
		}
		if cfg.CompatRefresh != nil {
			compatRefresh = *cfg.CompatRefresh
		}
		if ValidEditor(cfg.ScriptEditor) {
			scriptEditor = cfg.ScriptEditor
		}
	case !errors.Is(err, fs.ErrNotExist):
		return Paths{}, fmt.Errorf("read config.local.json: %w", err)
	}

	if v, ok := envNamed(env, "PATCHWIRE_GAME_DIR", "CP2077_GAME_DIR"); ok {
		gameDir = v
	}
	if v, ok := envNamed(env, "PATCHWIRE_SCC", "CP2077_SCC"); ok {
		scc = v
	}
	gameDir = ExpandHome(gameDir)
	if scc != "" {
		scc = ExpandHome(scc)
	}
	p := build(mode, repo, gameDir, scc, "", "")
	p.ModsFolder = ExpandHome(modsFolder)
	p.BackupSavesBeforeBuild = backupSaves
	p.NexusAutoCheck = nexusAuto
	p.SelfUpdateCheck = selfUpdate
	p.CompatRefresh = compatRefresh
	p.ScriptEditor = scriptEditor
	if v, ok := env("PATCHWIRE_SAVES_DIR"); ok && v != "" {
		p.SavesDir = ExpandHome(v)
	}
	return p, nil
}

// SaveModsFolder writes mods_folder into config.local.json under p.Repo. Other
// keys are kept. The file is created when missing and written atomically.
func SaveModsFolder(p Paths, dir string) error {
	return saveLocalKey(p, "mods_folder", dir)
}

// SaveBackupBeforeBuild writes save_backup_before_build into config.local.json
// under p.Repo. Other keys are kept.
func SaveBackupBeforeBuild(p Paths, on bool) error {
	return saveLocalKey(p, "save_backup_before_build", on)
}

// SaveNexusAutoCheck writes nexus_check_updates into config.local.json under
// p.Repo. Other keys are kept.
func SaveNexusAutoCheck(p Paths, on bool) error {
	return saveLocalKey(p, "nexus_check_updates", on)
}

// SaveSelfUpdateCheck writes selfupdate_check into config.local.json under
// p.Repo. Other keys are kept.
func SaveSelfUpdateCheck(p Paths, on bool) error {
	return saveLocalKey(p, "selfupdate_check", on)
}

// SaveCompatRefresh writes compat_refresh into config.local.json under p.Repo.
// Other keys are kept.
func SaveCompatRefresh(p Paths, on bool) error {
	return saveLocalKey(p, "compat_refresh", on)
}

// SaveScriptEditor writes script_editor into config.local.json under p.Repo.
// Other keys are kept. An unknown choice is refused.
func SaveScriptEditor(p Paths, choice string) error {
	if !ValidEditor(choice) {
		return fmt.Errorf("%q is not an editor choice", choice)
	}
	return saveLocalKey(p, "script_editor", choice)
}

// saveLocalKey sets one key in config.local.json, keeping the others.
func saveLocalKey(p Paths, key string, v any) error {
	path := filepath.Join(p.Repo, "config.local.json")
	cfg := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("config.local.json is not valid JSON: %w", err)
		}
		if cfg == nil {
			cfg = map[string]json.RawMessage{}
		}
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("read config.local.json: %w", err)
	}
	value, err := json.Marshal(v)
	if err != nil {
		return err
	}
	cfg[key] = value
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(out, '\n'), 0o644)
}

// writeAtomic writes data to a temp file beside path, sets mode, and renames
// it over path. It is the same write setup.SaveGameDir uses.
func writeAtomic(path string, data []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ExpandHome replaces a leading "~/" with the home directory.
func ExpandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~"))
}

// FindRepo walks up from start looking for the repo's go.mod. It returns the
// directory holding it.
func FindRepo(start string) (string, error) {
	dir := start
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.Contains(string(data), "module github.com/espresso20/cyber-patchwire") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("repo not found: run patchwire from inside the repo, or set PATCHWIRE_REPO")
		}
		dir = parent
	}
}

// ResolveRepo picks the repo, in this order: PATCHWIRE_REPO (or the legacy
// CP2077_REPO when the new name is unset) when set, the repo
// that holds the executable (symlinks resolved), then the working directory.
// The working directory counts only for a `go run` build or an unknown
// executable: an installed copy run from inside a checkout must keep using
// the player's data, not the repo's.
func ResolveRepo(env Env, executable, cwd string) (string, error) {
	if v, ok := envNamed(env, "PATCHWIRE_REPO", "CP2077_REPO"); ok && v != "" {
		return v, nil
	}
	if executable != "" {
		if resolved, err := filepath.EvalSymlinks(executable); err == nil {
			if repo, ok := walkUpForRepo(filepath.Dir(resolved)); ok {
				return repo, nil
			}
		}
	}
	if cwd != "" && (executable == "" || isGoRunBuild(executable)) {
		if repo, err := FindRepo(cwd); err == nil {
			return repo, nil
		}
	}
	return "", errors.New("repo not found: run patchwire from inside the repo, or set PATCHWIRE_REPO")
}

// isGoRunBuild reports whether exe is a binary `go run` built: those live
// under a go-build* folder in the temp directory.
func isGoRunBuild(exe string) bool {
	for _, part := range strings.Split(filepath.ToSlash(exe), "/") {
		if strings.HasPrefix(part, "go-build") {
			return true
		}
	}
	return false
}

// Resolve chooses the mode, once, at startup. A repo found by ResolveRepo
// means Dev, and the returned root is the repo. Otherwise it is Installed and
// the root is the data root: PATCHWIRE_HOME when set, else
// ~/Library/Application Support/PatchWire on macOS and
// ~/.local/share/patchwire (XDG_DATA_HOME) on Linux. Resolve does no writes.
func Resolve(env Env, executable, cwd string) (Mode, string, error) {
	if repo, err := ResolveRepo(env, executable, cwd); err == nil {
		return Dev, repo, nil
	}
	if v, ok := env("PATCHWIRE_HOME"); ok && v != "" {
		return Installed, ExpandHome(v), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return Installed, "", errors.New("cannot find your home folder; set PATCHWIRE_HOME to a folder for PatchWire's data")
	}
	return Installed, defaultDataRoot(Host, env, home), nil
}

// walkUpForRepo walks up from start to the first folder that holds the repo's
// go.mod and a mods/ folder.
func walkUpForRepo(start string) (string, bool) {
	dir := start
	for {
		if isRepoRoot(dir) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func isRepoRoot(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil || !strings.Contains(string(data), "module github.com/espresso20/cyber-patchwire") {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "mods"))
	return err == nil && info.IsDir()
}
