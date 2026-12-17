package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zthxxx/zshireki/e2e/harness"
)

// loginProfileEnv boots `zsh -l` with a given HOME, PATH and HISTFILE (no
// .zprofile) and reports what the system login profile leaves of them.
func loginProfileEnv(t *testing.T, homeDir, pathEnv, histFile string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "zsh", "-l", "-c", `print -r -- "$HOME|$PATH|$HISTFILE"`)
	cmd.Dir = homeDir
	cmd.Env = []string{
		"HOME=" + homeDir, "ZDOTDIR=" + homeDir, "PATH=" + pathEnv, "HISTFILE=" + histFile,
		"USER=" + os.Getenv("USER"), "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "TERM=xterm-256color",
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("zsh -l: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return lines[len(lines)-1]
}

// The Alpine image ships an OpenWrt-style login profile that prints a banner
// and resets HOME, PATH and HISTFILE. Sessions must still run against their
// isolated HOME, PATH and history, with the banner cleared off the screen.
func TestS15_SystemLoginProfileResetIsUndone(t *testing.T) {
	cfg := harness.LoadEnvConfig()
	probeHome := t.TempDir()
	probePath := filepath.Join(probeHome, "bin") + ":/usr/bin:/bin"
	probeHist := filepath.Join(probeHome, ".zsh_history")
	got := loginProfileEnv(t, probeHome, probePath, probeHist)
	hostile := got != probeHome+"|"+probePath+"|"+probeHist
	if cfg.Target == "alpine" && !hostile {
		t.Fatalf("alpine image must reset HOME/PATH/HISTFILE in its login profile, got %q", got)
	}

	s := harness.StartSession(t, harness.SessionOptions{Rows: 24, Cols: 100, HistoryFixture: "seed.zsh_history"})
	if s.Screen().Contains("OPENWRT-STYLE LOGIN BANNER") {
		t.Fatalf("login banner left on screen:\n%s", s.Screen().Dump())
	}
	runShellCommand(t, s, ` print -r -- "HOME_OK=${HOME:A}"`, "HOME_OK="+mustRealPath(t, s.HomeDir()))
	runShellCommand(t, s, ` print -r -- "HIST_OK=${HISTFILE:A}"`, "HIST_OK="+mustRealPath(t, s.HistFile()))
	runShellCommand(t, s, ` print -r -- "BIN_OK=${commands[zshireki]:A}"`, "BIN_OK="+mustRealPath(t, s.BinaryPath()))

	// The isolated history is what Ctrl+R searches.
	openPicker(t, s)
	s.Type("BASIC_RUN_OK_42")
	s.WaitFor("seed history match", defaultTimeout, func(scr harness.Screen) bool {
		return strings.Contains(scr.FocusedText(), `echo "BASIC_RUN_OK_42"`)
	})
}

func mustRealPath(t *testing.T, p string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatalf("resolve %s: %v", p, err)
	}
	return real
}
