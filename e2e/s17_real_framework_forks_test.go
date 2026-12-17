package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// S17 measures the fork cost of loading zshireki under real frameworks with
// strace, which counts every clone/fork syscall of the shell and its children,
// including forks made inside framework code that an xtrace PS4 cannot see
// (zinit's functions turn promptsubst off). The same .zshrc is measured
// without and with the block `zshireki setup` adds; loading zshireki must not
// add a fork. zinit v3.17.1 is included because before zinit b980cad a classic
// `zinit light` block forked once per bindkey the widget makes.

const fwForkRounds = 3

// useZshrc switches .zshrc to rc and loads it once, so caches a framework
// rebuilds for a changed .zshrc (antigen init cache, Oh My Zsh zcompdump) are
// not part of the measured boot.
func (f fwEnv) useZshrc(t *testing.T, rc string) {
	t.Helper()
	// antigen spots a changed .zshrc by mtime (see setupAfterCaches).
	if _, err := os.Stat(filepath.Join(f.home, "antigen.zsh")); err == nil {
		time.Sleep(1100 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(f.home, ".zshrc"), []byte(rc), 0o644); err != nil {
		t.Fatalf("write .zshrc: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "zsh", "-i", "-c", "exit")
	cmd.Dir, cmd.Env = f.home, f.zshEnv()
	_ = cmd.Run()
}

// countForks boots `zsh -i -c exit` with .zshrc set to rc under strace.
func (f fwEnv) countForks(t *testing.T, rc, label string) int {
	t.Helper()
	f.useZshrc(t, rc)
	trace := filepath.Join(f.home, ".strace-"+label)
	cmd := exec.CommandContext(t.Context(), "strace", "-f", "-qq", "-e", "trace=clone,clone3,fork,vfork", "-o", trace, "zsh", "-i", "-c", "exit")
	cmd.Dir, cmd.Env = f.home, f.zshEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("strace zsh: %v\n%s", err, out)
	}
	n := 0
	for _, line := range strings.Split(readFile(t, trace), "\n") {
		if call, _, ok := strings.Cut(line, "("); ok && slices.Contains([]string{"clone", "clone3", "fork", "vfork"}, lastField(call)) {
			n++
		}
	}
	return n
}

// zshirekiWidget reports $widgets[_zshireki_widget] after loading rc.
func (f fwEnv) zshirekiWidget(t *testing.T, rc string) string {
	t.Helper()
	f.useZshrc(t, rc)
	cmd := exec.CommandContext(t.Context(), "zsh", "-i", "-c", `print -r -- "ZW=${widgets[_zshireki_widget]}"`)
	cmd.Dir, cmd.Env = f.home, f.zshEnv()
	out, _ := cmd.CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, "ZW="); ok {
			return v
		}
	}
	t.Fatalf("no widget probe output:\n%s", out)
	return ""
}

func lastField(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

func TestS17_RealFrameworkStartupForkDelta(t *testing.T) {
	requireFrameworks(t)
	scenarios := append(fwFreshInstalls(), fwScenario{
		name: "no framework",
		zshrc: func(_ *testing.T, _ fwEnv, base string) string {
			return base
		},
	})
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			f, without := sc.prepare(t)
			if _, stderr, code := f.setupAfterCaches(t); code != 0 {
				t.Fatalf("setup exit=%d: %s", code, stderr)
			}
			with := readFile(t, filepath.Join(f.home, ".zshrc"))
			f.warm(t)
			// Both variants must really differ in loading zshireki, or the
			// comparison proves nothing (e.g. a stale framework cache).
			if got := f.zshirekiWidget(t, without); got != "" {
				t.Fatalf("zshireki loaded without its block: %q", got)
			}
			if got := f.zshirekiWidget(t, with); got != "user:_zshireki_widget" {
				t.Fatalf("zshireki not loaded with its block: %q\n%s", got, with)
			}

			var report []string
			for round := range fwForkRounds {
				wo := f.countForks(t, without, fmt.Sprintf("without-%d", round))
				wi := f.countForks(t, with, fmt.Sprintf("with-%d", round))
				report = append(report, fmt.Sprintf("round %d: without=%d with=%d", round, wo, wi))
				if wi > wo {
					t.Errorf("loading zshireki added %d fork(s)", wi-wo)
				}
			}
			if t.Failed() {
				t.Fatalf("%s\n.zshrc with zshireki:\n%s", strings.Join(report, "\n"), with)
			}
			t.Log(strings.Join(report, "; "))
		})
	}
}
