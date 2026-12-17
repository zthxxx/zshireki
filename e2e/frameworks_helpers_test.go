package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zthxxx/zshireki/e2e/harness"
)

// Helpers for S16/S17, which run against the real plugin frameworks pinned in
// the frameworks e2e image (e2e/frameworks/Dockerfile). Each test copies what
// it needs into an isolated HOME, so the shared checkouts stay pristine.

// fwEnv is one isolated HOME prepared for a real-framework scenario.
type fwEnv struct {
	dir  string // pinned frameworks root (E2E_FRAMEWORKS_DIR)
	home string
	bin  string // zshireki installed into ~/.local/bin, as install.sh does
	path string // session PATH: ~/.local/bin plus the system directories
}

// requireFrameworks skips outside the frameworks image.
func requireFrameworks(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("E2E_FRAMEWORKS_DIR")
	if dir == "" {
		t.Skip("real plugin frameworks are only installed in the frameworks e2e image")
	}
	return dir
}

// newFwEnv installs zshireki the way install.sh does: the binary into
// ~/.local/bin (on PATH) and the widget into ~/.local/share/zshireki/.
func newFwEnv(t *testing.T) fwEnv {
	t.Helper()
	dir := requireFrameworks(t)
	cfg := harness.LoadEnvConfig()
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin", "zshireki")
	copyFileWithMode(t, cfg.BinaryPath, bin, 0o755)
	copyFileWithMode(t, cfg.PluginPath, filepath.Join(home, ".local", "share", "zshireki", "zshireki.plugin.zsh"), 0o644)
	return fwEnv{dir: dir, home: home, bin: bin, path: filepath.Dir(bin) + ":" + s08MinimalPath}
}

// copyTree copies a pinned checkout (including .git) into the scenario HOME.
func (f fwEnv) copyTree(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	if out, err := exec.CommandContext(t.Context(), "cp", "-a", src, dst).CombinedOutput(); err != nil {
		t.Fatalf("cp -a %s %s: %v\n%s", src, dst, err, out)
	}
}

// pluginSource maps a "user/repo" plugin id to its pinned checkout.
func (f fwEnv) pluginSource(id string) string {
	switch id {
	case "ohmyzsh/ohmyzsh":
		return filepath.Join(f.dir, "oh-my-zsh")
	case "zthxxx/zsh-history-enquirer":
		return filepath.Join(f.dir, "legacy", "zsh-history-enquirer")
	default:
		return filepath.Join(f.dir, "plugins", strings.ReplaceAll(id, "/", "---"))
	}
}

// seedZinit installs a zinit checkout and pre-clones plugins where zinit keeps them.
func (f fwEnv) seedZinit(t *testing.T, checkout string, plugins ...string) {
	t.Helper()
	root := filepath.Join(f.home, ".local", "share", "zinit")
	f.copyTree(t, filepath.Join(f.dir, checkout), filepath.Join(root, "zinit.git"))
	for _, id := range plugins {
		f.copyTree(t, f.pluginSource(id), filepath.Join(root, "plugins", strings.ReplaceAll(id, "/", "---")))
	}
}

// seedAntigen installs antigen.zsh and pre-clones bundles into its cache.
func (f fwEnv) seedAntigen(t *testing.T, bundles ...string) {
	t.Helper()
	copyFileWithMode(t, filepath.Join(f.dir, "antigen.zsh"), filepath.Join(f.home, "antigen.zsh"), 0o644)
	for _, id := range bundles {
		f.copyTree(t, f.pluginSource(id), filepath.Join(f.home, ".antigen", "bundles", id))
	}
}

// omzZshrc is Oh My Zsh's own .zshrc template with the given plugins, no theme
// (the base .zshrc after it sets the test prompt) and auto-update disabled.
func (f fwEnv) omzZshrc(t *testing.T, plugins string) string {
	t.Helper()
	f.copyTree(t, filepath.Join(f.dir, "oh-my-zsh"), filepath.Join(f.home, ".oh-my-zsh"))
	raw, err := os.ReadFile(filepath.Join(f.dir, "oh-my-zsh", "templates", "zshrc.zsh-template"))
	if err != nil {
		t.Fatalf("read Oh My Zsh template: %v", err)
	}
	rc := string(raw)
	for old, repl := range map[string]string{
		`ZSH_THEME="robbyrussell"`:             `ZSH_THEME=""`,
		"plugins=(git)":                        "plugins=(" + plugins + ")",
		"# zstyle ':omz:update' mode disabled": "zstyle ':omz:update' mode disabled",
	} {
		if !strings.Contains(rc, old) {
			t.Fatalf("Oh My Zsh template lacks %q", old)
		}
		rc = strings.Replace(rc, old, repl, 1)
	}
	return rc
}

// zshEnv is the environment of every zsh run against the scenario HOME.
func (f fwEnv) zshEnv() []string {
	return []string{
		"HOME=" + f.home, "ZDOTDIR=" + f.home, "PATH=" + f.path, "USER=tester", "SHELL=/bin/zsh",
		"TERM=xterm-256color", "LANG=C.UTF-8", "LC_ALL=C.UTF-8",
	}
}

// warm loads .zshrc twice without a prompt so framework caches (zcompdump,
// zinit compilation, antigen's init cache) exist before anything is measured.
// A framework that reaches for the network means a plugin was not seeded.
func (f fwEnv) warm(t *testing.T) {
	t.Helper()
	for range 2 {
		cmd := exec.CommandContext(t.Context(), "zsh", "-i", "-c", "exit")
		cmd.Dir, cmd.Env = f.home, f.zshEnv()
		out, _ := cmd.CombinedOutput()
		for _, sign := range []string{"Downloading", "Cloning into", "git clone"} {
			if strings.Contains(string(out), sign) {
				t.Fatalf("framework fetched a missing plugin (%q):\n%s", sign, out)
			}
		}
	}
	// zinit creates its directories group-writable on first load, which makes
	// compinit stop at an insecure-directories prompt; users clear it once.
	if zinit := filepath.Join(f.home, ".local", "share", "zinit"); dirExists(zinit) {
		if out, err := exec.CommandContext(t.Context(), "chmod", "-R", "go-w", zinit).CombinedOutput(); err != nil {
			t.Fatalf("chmod zinit: %v\n%s", err, out)
		}
	}
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func (f fwEnv) session(t *testing.T) *harness.Session {
	t.Helper()
	return harness.StartSession(t, harness.SessionOptions{
		Rows: 30, Cols: 120, HomeDir: f.home, PreserveZshrc: true,
		PathOverride: f.path, HistoryFixture: "seed.zsh_history",
	})
}

// settle waits until deferred (zinit turbo) loads are done: the registered
// plugin count, the stock search widget and the ^R binding read the same three
// times in a row. It returns the settled `bindkey '^R'` line.
func settle(t *testing.T, s *harness.Session) string {
	t.Helper()
	var last string
	stable := 0
	for i := range 40 {
		prefix := fmt.Sprintf("SETTLE%d:", i)
		cmd := ` print -r -- "` + prefix + `${#ZINIT_REGISTERED_PLUGINS}|${widgets[history-incremental-search-backward]}|$(bindkey '^R')"`
		s.Type(cmd)
		s.SendKey(harness.KeyEnter)
		// Keys sent before ZLE is back would be echoed by the tty instead of
		// reaching a widget, so wait for the next prompt and for redraws (zinit
		// turbo, fast-syntax-highlighting) to stop.
		s.WaitFor("settle probe "+prefix, defaultTimeout, func(sc harness.Screen) bool {
			r := rowIndexWithPrefix(sc, prefix)
			return r >= 0 && r+1 < sc.Rows() && sc.RowContains(r+1, defaultPromptNeedle)
		})
		scr := s.WaitQuiescent(150*time.Millisecond, 2*time.Second)
		cur := strings.TrimPrefix(rowWithPrefix(scr, prefix), prefix)
		if cur == last {
			stable++
		} else {
			last, stable = cur, 1
		}
		if stable >= 3 {
			return last
		}
		time.Sleep(600 * time.Millisecond)
	}
	t.Fatalf("deferred loads did not settle; last probe %q\n%s", last, s.Screen().Dump())
	return ""
}

func rowWithPrefix(sc harness.Screen, prefix string) string {
	if r := rowIndexWithPrefix(sc, prefix); r >= 0 {
		return sc.Row(r)
	}
	return ""
}

func rowIndexWithPrefix(sc harness.Screen, prefix string) int {
	for r := range sc.Rows() {
		if strings.HasPrefix(sc.Row(r), prefix) {
			return r
		}
	}
	return -1
}

// setupAfterCaches runs `zshireki setup`. antigen invalidates its cache when
// .zshrc is newer than its zcompiled copy (`-nt`), so a rewrite in the same
// second as the warm-up that built the cache would go unnoticed; real users run
// setup well after their shell started.
func (f fwEnv) setupAfterCaches(t *testing.T) (stdout, stderr string, code int) {
	t.Helper()
	time.Sleep(1100 * time.Millisecond)
	return runSetupBinary(t, f.bin, f.home, f.path)
}

// ctrlRInsertsSeedCommand presses Ctrl+R, filters to a seed entry, and checks
// Enter puts it into the command line.
func ctrlRInsertsSeedCommand(t *testing.T, s *harness.Session) {
	t.Helper()
	openPicker(t, s)
	s.Type("BASIC_RUN_OK_42")
	s.WaitFor("seed history match", defaultTimeout, func(scr harness.Screen) bool {
		return strings.Contains(scr.FocusedText(), `echo "BASIC_RUN_OK_42"`)
	})
	s.SendKey(harness.KeyEnter)
	waitPickerClosed(t, s)
	if zle := s.DumpZLE(defaultTimeout); zle.Buffer != `echo "BASIC_RUN_OK_42"` {
		t.Fatalf("confirmed BUFFER = %q", zle.Buffer)
	}
}
