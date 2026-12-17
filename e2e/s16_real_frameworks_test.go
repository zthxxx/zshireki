package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// S16 runs `zshireki setup` against real Oh My Zsh, zinit and antigen (see
// frameworks_helpers_test.go): migrating the legacy zsh-history-enquirer
// configurations users have, and fresh installs including zinit v3.17.1. After
// deferred loads settle, Ctrl+R must open zshireki; setup is idempotent, and
// uninstall-self restores a fresh install's .zshrc byte for byte.

// fwScenario is one real-framework .zshrc shape.
type fwScenario struct {
	name      string
	framework string // as in assertZshirekiIntegration
	anchor    string // zinit / no-framework block must follow this line
	// legacyBinds: the legacy widget owns ^R before setup. `zinit light`
	// sources the legacy init.zsh, which only checks for the npm package.
	legacyBinds bool
	wantGone    []string // active (uncommented) text setup must remove
	// zshrc seeds HOME and returns the full .zshrc for base (the test prompt,
	// history and ZLE probe settings).
	zshrc func(t *testing.T, f fwEnv, base string) string
}

// fwZinitOmzBlocks loads Oh My Zsh libs (key-bindings rebinds ^R by name) and
// plugins through zinit turbo, then a for block with ices, the structure of
// the jovial zinit example .zshrc. legacy adds the zsh-history-enquirer entry.
func fwZinitOmzBlocks(legacy bool) string {
	entry := ""
	if legacy {
		entry = "    multisrc='*.plugin.zsh' \\\n        zthxxx/zsh-history-enquirer \\\n"
	}
	return `
zinit_omz_libs=(history key-bindings completion)
zinit_omz_plugins=(git extract)
zinit light-mode depth=1 wait lucid as=null for \
    multisrc="lib/{${(j:,:)zinit_omz_libs}}.zsh" \
        ohmyzsh/ohmyzsh \
    multisrc="plugins/{${(j:,:)zinit_omz_plugins}}/*.plugin.zsh" \
        ohmyzsh/ohmyzsh

zinit light-mode depth=1 wait lucid for \
` + entry + `    atinit="ZINIT[COMPINIT_OPTS]=-C" \
        zdharma-continuum/fast-syntax-highlighting \
    blockf \
        zsh-users/zsh-completions \
    atload="_zsh_autosuggest_start; zicompinit; zicdreplay" \
        zsh-users/zsh-autosuggestions
`
}

const fwZinitSource = `source "$HOME/.local/share/zinit/zinit.git/zinit.zsh"` + "\n"

var fwZinitPlugins = []string{
	"ohmyzsh/ohmyzsh", "zdharma-continuum/fast-syntax-highlighting",
	"zsh-users/zsh-completions", "zsh-users/zsh-autosuggestions",
}

func fwZinitFresh(checkout string) func(*testing.T, fwEnv, string) string {
	return func(t *testing.T, f fwEnv, base string) string {
		f.seedZinit(t, checkout, fwZinitPlugins...)
		return base + fwZinitSource + fwZinitOmzBlocks(false)
	}
}

func fwMigrations() []fwScenario {
	legacyRepo := "zthxxx/zsh-history-enquirer"
	return []fwScenario{
		{
			name: "oh-my-zsh plugins entry linked by the legacy npm postinstall", framework: "oh-my-zsh", legacyBinds: true,
			wantGone: []string{"zsh-history-enquirer"},
			zshrc: func(t *testing.T, f fwEnv, base string) string {
				rc := f.omzZshrc(t, "git zsh-history-enquirer")
				npmPkg := filepath.Join(f.home, ".npm-global", "lib", "node_modules", "zsh-history-enquirer")
				f.copyTree(t, f.pluginSource(legacyRepo), npmPkg)
				link := filepath.Join(f.home, ".oh-my-zsh", "custom", "plugins", "zsh-history-enquirer", "zsh-history-enquirer.plugin.zsh")
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(npmPkg, "zsh-history-enquirer.plugin.zsh"), link); err != nil {
					t.Fatal(err)
				}
				return rc + base
			},
		},
		{
			name: "zinit light", framework: "zinit", anchor: fwZinitSource,
			wantGone: []string{legacyRepo},
			zshrc: func(t *testing.T, f fwEnv, base string) string {
				f.seedZinit(t, "zinit", legacyRepo)
				return base + fwZinitSource + "zinit light " + legacyRepo + "\n"
			},
		},
		{
			name: "zinit ice wait pick then zinit light", framework: "zinit", anchor: fwZinitSource, legacyBinds: true,
			wantGone: []string{legacyRepo, "zinit ice"},
			zshrc: func(t *testing.T, f fwEnv, base string) string {
				f.seedZinit(t, "zinit", legacyRepo)
				return base + fwZinitSource + `zinit ice wait lucid pick"zsh-history-enquirer.plugin.zsh"` + "\nzinit light " + legacyRepo + "\n"
			},
		},
		{
			name: "zinit turbo for block next to Oh My Zsh key-bindings", framework: "zinit", anchor: fwZinitSource, legacyBinds: true,
			wantGone: []string{legacyRepo},
			zshrc: func(t *testing.T, f fwEnv, base string) string {
				f.seedZinit(t, "zinit", append([]string{legacyRepo}, fwZinitPlugins...)...)
				return base + fwZinitSource + fwZinitOmzBlocks(true)
			},
		},
		{
			name: "antigen bundle", framework: "antigen", legacyBinds: true,
			wantGone: []string{legacyRepo},
			zshrc: func(t *testing.T, f fwEnv, base string) string {
				f.seedAntigen(t, legacyRepo)
				return base + `source "$HOME/antigen.zsh"` + "\nantigen bundle " + legacyRepo + "\nantigen apply\n"
			},
		},
		{
			name: "antigen bundles heredoc", framework: "antigen", legacyBinds: true,
			wantGone: []string{legacyRepo},
			zshrc: func(t *testing.T, f fwEnv, base string) string {
				f.seedAntigen(t, legacyRepo, "zsh-users/zsh-completions")
				return base + `source "$HOME/antigen.zsh"` + "\nantigen bundles <<EOBUNDLES\nzsh-users/zsh-completions\n" +
					legacyRepo + "\nEOBUNDLES\nantigen apply\n"
			},
		},
	}
}

func fwFreshInstalls() []fwScenario {
	return []fwScenario{
		{
			name: "oh-my-zsh", framework: "oh-my-zsh",
			zshrc: func(t *testing.T, f fwEnv, base string) string { return f.omzZshrc(t, "git") + base },
		},
		{name: "zinit with turbo Oh My Zsh key-bindings", framework: "zinit", anchor: fwZinitSource, zshrc: fwZinitFresh("zinit")},
		{name: "zinit v3.17.1 with turbo Oh My Zsh key-bindings", framework: "zinit", anchor: fwZinitSource, zshrc: fwZinitFresh("zinit-v3.17.1")},
		{
			name: "antigen", framework: "antigen",
			zshrc: func(t *testing.T, f fwEnv, base string) string {
				f.seedAntigen(t, "zsh-users/zsh-completions")
				return base + `source "$HOME/antigen.zsh"` + "\nantigen bundle zsh-users/zsh-completions\nantigen apply\n"
			},
		},
	}
}

// prepare writes the scenario .zshrc and warms the framework caches.
func (sc fwScenario) prepare(t *testing.T) (fwEnv, string) {
	t.Helper()
	f := newFwEnv(t)
	rc := sc.zshrc(t, f, s08BaseZshrc(f.home))
	if err := os.WriteFile(filepath.Join(f.home, ".zshrc"), []byte(rc), 0o644); err != nil {
		t.Fatalf("write .zshrc: %v", err)
	}
	f.warm(t)
	return f, rc
}

// setupAndCheck runs setup twice and checks the framework syntax it wrote.
func (sc fwScenario) setupAndCheck(t *testing.T, f fwEnv) string {
	t.Helper()
	stdout, stderr, code := f.setupAfterCaches(t)
	if code != 0 {
		t.Fatalf("setup exit=%d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	after := readFile(t, filepath.Join(f.home, ".zshrc"))
	active := s11ActiveCode(after)
	for _, gone := range sc.wantGone {
		if strings.Contains(active, gone) {
			t.Fatalf("%q still active after setup:\n%s\nsetup stdout:\n%s", gone, after, stdout)
		}
	}
	assertZshirekiIntegration(t, after, sc.framework, sc.anchor)

	stdout2, _, code2 := runSetupBinary(t, f.bin, f.home, f.path)
	if code2 != 0 || !strings.Contains(stdout2, "already configured") || readFile(t, filepath.Join(f.home, ".zshrc")) != after {
		t.Fatalf("setup re-run not idempotent (exit=%d):\n%s", code2, stdout2)
	}
	return after
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestS16_RealFrameworkLegacyMigration(t *testing.T) {
	requireFrameworks(t)
	for _, sc := range fwMigrations() {
		t.Run(sc.name, func(t *testing.T) {
			f, _ := sc.prepare(t)
			if sc.legacyBinds {
				before := f.session(t)
				if bound := settle(t, before); !strings.Contains(bound, `"^R" history_enquire`) {
					t.Fatalf("legacy widget does not own ^R before setup: %q", bound)
				}
				before.Close()
			}

			sc.setupAndCheck(t, f)
			if sc.framework == "oh-my-zsh" && dirExists(filepath.Join(f.home, ".oh-my-zsh", "custom", "plugins", "zsh-history-enquirer")) {
				t.Fatal("legacy Oh My Zsh custom plugin link left behind")
			}
			f.warm(t)
			s := f.session(t)
			settle(t, s)
			ctrlRInsertsSeedCommand(t, s)
		})
	}
}

func TestS16_RealFrameworkFreshInstallAndUninstall(t *testing.T) {
	requireFrameworks(t)
	for _, sc := range fwFreshInstalls() {
		t.Run(sc.name, func(t *testing.T) {
			f, rc := sc.prepare(t)
			sc.setupAndCheck(t, f)
			f.warm(t)
			s := f.session(t)
			settle(t, s)
			ctrlRInsertsSeedCommand(t, s)
			s.Close()

			if out, code := runZshireki(t, f.bin, f.home, f.path, "uninstall-self"); code != 0 {
				t.Fatalf("uninstall-self exit=%d:\n%s", code, out)
			}
			if got := readFile(t, filepath.Join(f.home, ".zshrc")); got != rc {
				t.Fatalf("uninstall-self did not restore .zshrc:\n--- want\n%s\n--- got\n%s", rc, got)
			}
			if _, err := os.Lstat(filepath.Join(f.home, ".oh-my-zsh", "custom", "plugins", "zshireki")); err == nil {
				t.Fatal("Oh My Zsh custom plugin zshireki left behind")
			}
		})
	}
}
