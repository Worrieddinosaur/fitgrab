// Package extractor resolves direct dl.fuckingfast.co URLs using a local
// Chromium-based browser over the Chrome DevTools Protocol (CDP).
package extractor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

var winEnvRe = regexp.MustCompile(`%([^%]+)%`)

// Browser represents an installed Chromium-based browser binary.
type Browser struct {
	Name string
	Path string
}

// DetectBrowsers returns available Chromium-based browsers ordered by Turnstile reliability.
func DetectBrowsers() []Browser {
	type candidate struct {
		name  string
		bins  []string
		paths []string
	}
	candidates := []candidate{
		{
			name: "Brave",
			bins: []string{"brave-browser", "brave"},
			paths: []string{
				`/usr/bin/brave-browser`,
				`/usr/bin/brave`,
				`/var/lib/flatpak/exports/bin/com.brave.Browser`,
				`%ProgramFiles%\BraveSoftware\Brave-Browser\Application\brave.exe`,
				`%ProgramFiles(x86)%\BraveSoftware\Brave-Browser\Application\brave.exe`,
				`%LocalAppData%\BraveSoftware\Brave-Browser\Application\brave.exe`,
				`/Applications/Brave Browser.app/Contents/MacOS/Brave Browser`,
			},
		},
		{
			name: "Google Chrome",
			bins: []string{"google-chrome", "google-chrome-stable"},
			paths: []string{
				`/usr/bin/google-chrome`,
				`/usr/bin/google-chrome-stable`,
				`/var/lib/flatpak/exports/bin/com.google.Chrome`,
				`%ProgramFiles%\Google\Chrome\Application\chrome.exe`,
				`%ProgramFiles(x86)%\Google\Chrome\Application\chrome.exe`,
				`%LocalAppData%\Google\Chrome\Application\chrome.exe`,
				`/Applications/Google Chrome.app/Contents/MacOS/Google Chrome`,
			},
		},
		{
			name: "Chromium",
			bins: []string{"chromium", "chromium-browser"},
			paths: []string{
				`/usr/bin/chromium`,
				`/usr/bin/chromium-browser`,
				`/snap/bin/chromium`,
				`/var/lib/flatpak/exports/bin/org.chromium.Chromium`,
				`/Applications/Chromium.app/Contents/MacOS/Chromium`,
			},
		},
		{
			name: "Microsoft Edge",
			bins: []string{"microsoft-edge-stable", "microsoft-edge"},
			paths: []string{
				`/usr/bin/microsoft-edge-stable`,
				`/usr/bin/microsoft-edge`,
				`%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe`,
				`%ProgramFiles%\Microsoft\Edge\Application\msedge.exe`,
				`%LocalAppData%\Microsoft\Edge\Application\msedge.exe`,
			},
		},
	}

	var found []Browser
	seen := make(map[string]struct{})
	for _, c := range candidates {
		resolved := resolveCandidate(c.bins, c.paths)
		if resolved == "" {
			continue
		}
		if _, dup := seen[resolved]; !dup {
			seen[resolved] = struct{}{}
			found = append(found, Browser{Name: c.name, Path: resolved})
		}
	}
	return found
}

func resolveCandidate(bins, paths []string) string {
	for _, b := range bins {
		if p, err := exec.LookPath(b); err == nil {
			return p
		}
	}
	for _, raw := range paths {
		expanded := expandWindowsVars(os.ExpandEnv(raw))
		if st, err := os.Stat(expanded); err == nil && !st.IsDir() {
			return expanded
		}
	}
	return ""
}

func expandWindowsVars(p string) string {
	if runtime.GOOS != "windows" || !strings.Contains(p, "%") {
		return p
	}
	return winEnvRe.ReplaceAllStringFunc(p, func(m string) string {
		if v := os.Getenv(strings.Trim(m, "%")); v != "" {
			return v
		}
		return m
	})
}

func cleanUserAgent() string {
	switch runtime.GOOS {
	case "windows":
		return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"
	case "darwin":
		return "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"
	default:
		return "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36"
	}
}

type browserSession struct {
	launcher *launcher.Launcher
	browser  *rod.Browser
	page     *rod.Page
	tempDir  string
	headless bool
}

func (s *browserSession) close() {
	if s == nil {
		return
	}
	if s.browser != nil {
		_ = s.browser.Close()
	}
	if s.launcher != nil {
		s.launcher.Kill()
	}
	if s.tempDir != "" {
		_ = os.RemoveAll(s.tempDir)
	}
}

func createTempProfileDir(opt Browser) (string, error) {
	// Flatpak browsers cannot access host /tmp; create the ephemeral dir inside the app's cache and still delete on close.
	if strings.Contains(opt.Path, "flatpak") {
		if home, err := os.UserHomeDir(); err == nil {
			base := filepath.Join(home, ".var", "app", filepath.Base(opt.Path), "cache")
			if mkErr := os.MkdirAll(base, 0o700); mkErr == nil {
				return os.MkdirTemp(base, "fitgrab-*")
			}
		}
	}
	return os.MkdirTemp("", "fitgrab-*")
}

func startSession(ctx context.Context, opt Browser, headless bool) (*browserSession, error) {
	profileDir, err := createTempProfileDir(opt)
	if err != nil {
		return nil, err
	}

	// Start from NewUserMode instead of New so go-rod does NOT pass --enable-automation
	// or --disable-site-isolation-trials (both fingerprinted by Cloudflare Turnstile).
	l := launcher.NewUserMode().
		Context(ctx).
		Bin(opt.Path).
		UserDataDir(profileDir).
		RemoteDebuggingPort(0).
		Leakless(false).
		Delete("no-startup-window").
		Set("no-first-run").
		Set("no-default-browser-check").
		Set("disable-blink-features", "AutomationControlled")

	if headless {
		l = l.Set("headless", "new").
			Set("window-size", "1280,800").
			Set("user-agent", cleanUserAgent())
	} else {
		l = l.Set("window-size", "560,480")
	}

	controlURL, err := l.Launch()
	if err != nil {
		_ = os.RemoveAll(profileDir)
		return nil, fmt.Errorf("falha ao iniciar %s: %w", opt.Name, err)
	}

	b := rod.New().ControlURL(controlURL).Context(ctx)
	if err := b.Connect(); err != nil {
		l.Kill()
		_ = os.RemoveAll(profileDir)
		return nil, fmt.Errorf("falha ao conectar via CDP no %s: %w", opt.Name, err)
	}

	pages, err := b.Pages()
	var mainPage *rod.Page
	if err == nil && len(pages) > 0 {
		mainPage = pages[0]
	} else {
		mainPage, err = b.Page(proto.TargetCreateTarget{URL: "about:blank"})
		if err != nil {
			_ = b.Close()
			l.Kill()
			_ = os.RemoveAll(profileDir)
			return nil, err
		}
	}
	if !headless {
		// Keep a spare blank tab open in visible mode so popup scripts cannot close the window.
		_, _ = b.Page(proto.TargetCreateTarget{URL: "about:blank"})
		_, _ = mainPage.Activate()
	}

	return &browserSession{
		launcher: l,
		browser:  b,
		page:     mainPage,
		tempDir:  profileDir,
		headless: headless,
	}, nil
}
