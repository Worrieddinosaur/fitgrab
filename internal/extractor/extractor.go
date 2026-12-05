package extractor

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Worrieddinosaur/fitgrab/internal/fetcher"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

var (
	// ErrNoLinksSelected indicates an empty extraction slice was passed.
	ErrNoLinksSelected = errors.New("nenhum link selecionado")
	// ErrNoBrowserFound indicates no Chromium-based browser is installed.
	ErrNoBrowserFound = errors.New("nenhum navegador Chromium (Brave, Chrome, Chromium ou Edge) encontrado no sistema")

	errNeedVisibleBrowser = errors.New("cloudflare exigiu interação visual")

	windowOpenRe = regexp.MustCompile(`window\.open\("([^"]+)"\)`)
	hxPostRe     = regexp.MustCompile(`hx-post="([^"]+)"`)
	directDLRe   = regexp.MustCompile(`https://dl\.fuckingfast\.co/dl/[^'"\s<>]+`)
)

// Progress describes the current state of an ongoing link extraction batch.
type Progress struct {
	Index     int
	Total     int
	Filename  string
	SourceURL string
	DirectURL string
	Status    string
	Err       error
}

// Extract resolves direct download URLs sequentially across selected fuckingfast.co links.
// It runs invisibly (--headless=new) by default and automatically falls back to a visible
// window only if Cloudflare demands manual human interaction.
func Extract(
	ctx context.Context,
	links []string,
	browser Browser,
	onProgress func(Progress),
) ([]string, error) {
	if len(links) == 0 {
		return nil, ErrNoLinksSelected
	}
	if browser.Path == "" {
		detected := DetectBrowsers()
		if len(detected) == 0 {
			return nil, ErrNoBrowserFound
		}
		browser = detected[0]
	}

	total := len(links)
	headless := true

	emit := func(p Progress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	emit(Progress{
		Total:  total,
		Status: fmt.Sprintf("Iniciando %s em segundo plano (sem janela)...", browser.Name),
	})

	sess, err := startSession(ctx, browser, headless)
	if err != nil {
		return nil, err
	}
	defer func() {
		sess.close()
	}()

	directLinks := make([]string, 0, total)

	for i, link := range links {
		if err := ctx.Err(); err != nil {
			return directLinks, err
		}
		idx := i + 1
		filename := fetcher.PartFilename(link)
		emit(Progress{
			Index:     idx,
			Total:     total,
			Filename:  filename,
			SourceURL: link,
			Status:    fmt.Sprintf("Extraindo [%d/%d]: %s", idx, total, filename),
		})

		var directURL string
		var extractErr error

		for attempt := 0; attempt < 2; attempt++ {
			directURL, extractErr = extractOne(ctx, sess, link, func(hint string) {
				emit(Progress{
					Index:     idx,
					Total:     total,
					Filename:  filename,
					SourceURL: link,
					Status:    hint,
				})
			})
			if extractErr == nil {
				break
			}
			if err := ctx.Err(); err != nil {
				return directLinks, err
			}
			if errors.Is(extractErr, errNeedVisibleBrowser) && headless {
				headless = false
				emit(Progress{
					Index:     idx,
					Total:     total,
					Filename:  filename,
					SourceURL: link,
					Status:    fmt.Sprintf("Cloudflare exigiu confirmação manual — abrindo janela do %s...", browser.Name),
				})
				sess.close()
				sess, err = startSession(ctx, browser, false)
				if err != nil {
					return directLinks, err
				}
				continue
			}
			if attempt == 0 && sessionIsDead(extractErr) {
				emit(Progress{
					Index:     idx,
					Total:     total,
					Filename:  filename,
					SourceURL: link,
					Status:    fmt.Sprintf("Sessão encerrada — reiniciando %s [%d/%d]...", browser.Name, idx, total),
				})
				sess.close()
				sess, err = startSession(ctx, browser, headless)
				if err != nil {
					return directLinks, err
				}
				continue
			}
			break
		}

		if extractErr == nil && directURL != "" {
			directLinks = append(directLinks, directURL)
			emit(Progress{
				Index:     idx,
				Total:     total,
				Filename:  filename,
				SourceURL: link,
				DirectURL: directURL,
				Status:    fmt.Sprintf("Extraído [%d/%d]: %s", idx, total, filename),
			})
		} else {
			emit(Progress{
				Index:     idx,
				Total:     total,
				Filename:  filename,
				SourceURL: link,
				Err:       extractErr,
				Status:    fmt.Sprintf("Falhou [%d/%d]: %s", idx, total, filename),
			})
		}
	}

	return directLinks, nil
}

func extractOne(ctx context.Context, sess *browserSession, link string, onHint func(string)) (string, error) {
	if err := sess.page.Timeout(25 * time.Second).Navigate(link); err != nil {
		return "", err
	}

	clickedWidget := false
	clickedInterstitial := false
	const maxTicks = 80 // ~60s total when waiting on manual Turnstile

	for tick := 0; tick < maxTicks; tick++ {
		waitDur := 750 * time.Millisecond
		if tick == 0 {
			waitDur = 150 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(waitDur):
		}

		pageHTML, err := sess.page.Timeout(5 * time.Second).HTML()
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if sessionIsDead(err) {
				return "", err
			}
			continue
		}

		// 1) Direct window.open("https://dl.fuckingfast.co/...")
		if m := windowOpenRe.FindStringSubmatch(pageHTML); len(m) > 1 && strings.HasPrefix(m[1], "http") {
			return m[1], nil
		}

		// 2) HTMX hx-post endpoint
		if m := hxPostRe.FindStringSubmatch(pageHTML); len(m) > 1 {
			endpoint := m[1]
			tokObj, tokErr := sess.page.Timeout(3 * time.Second).Eval(`() => {
				return window.turnstileToken
					|| (document.querySelector('[name="cf-turnstile-response"]') || {}).value
					|| "";
			}`)
			token := ""
			if tokErr == nil && tokObj != nil {
				token = tokObj.Value.Str()
			}

			if token == "" && strings.Contains(pageHTML, "data-sitekey") {
				if !clickedWidget && tick >= 2 {
					clickedWidget = true
					tryClickTurnstile(sess.page)
				}
				if sess.headless && tick >= 14 {
					return "", errNeedVisibleBrowser
				}
				if !sess.headless && tick == 10 && onHint != nil {
					onHint("Cloudflare pendente — clique no checkbox da janelinha do navegador se aparecer")
				}
				continue
			}

			fetchRes, fetchErr := sess.page.Timeout(12*time.Second).Eval(`async (token, endpoint) => {
				try {
					const resp = await fetch(endpoint, {
						method: 'POST',
						headers: {
							'HX-Request': 'true',
							'Content-Type': 'application/x-www-form-urlencoded'
						},
						body: 'cf-turnstile-response=' + encodeURIComponent(token)
					});
					const redir = resp.headers.get('hx-redirect') || resp.headers.get('location');
					if (redir) return redir;
					return await resp.text();
				} catch (e) {
					return "";
				}
			}`, token, endpoint)

			if fetchErr == nil && fetchRes != nil {
				val := strings.TrimSpace(fetchRes.Value.Str())
				if strings.HasPrefix(val, "http") {
					return val, nil
				}
				if dl := directDLRe.FindString(val); dl != "" {
					return dl, nil
				}
			}
			continue
		}

		// 3) Full-page Cloudflare Managed Challenge interstitial
		isInterstitial := strings.Contains(pageHTML, "challenges.cloudflare.com") ||
			strings.Contains(pageHTML, "_cf_chl_opt") ||
			strings.Contains(pageHTML, "Just a moment")
		if isInterstitial {
			if !clickedInterstitial && tick >= 3 {
				clickedInterstitial = true
				tryClickTurnstile(sess.page)
			}
			if sess.headless && tick >= 14 {
				return "", errNeedVisibleBrowser
			}
			if !sess.headless && tick == 10 && onHint != nil {
				onHint("Verificação Cloudflare ativa — se aparecer um checkbox na janela do navegador, clique nele")
			}
		}
	}

	return "", errors.New("tempo esgotado aguardando liberação do link")
}

func tryClickTurnstile(page *rod.Page) {
	res, err := page.Timeout(3 * time.Second).Eval(`() => {
		const el = document.querySelector('#cf-turnstile, .cf-turnstile, iframe[src*="challenges.cloudflare.com"]');
		if (!el) return null;
		el.scrollIntoView({ block: 'center' });
		const r = el.getBoundingClientRect();
		if (r.width <= 0 || r.height <= 0) return null;
		return { x: r.left + 30, y: r.top + (r.height / 2) };
	}`)
	if err != nil || res == nil || res.Value.Nil() {
		return
	}
	x := res.Value.Get("x").Num()
	y := res.Value.Get("y").Num()
	if x <= 0 || y <= 0 {
		return
	}
	_ = page.Mouse.MoveLinear(proto.NewPoint(x, y), 4)
	_ = page.Mouse.Click(proto.InputMouseButtonLeft, 1)
}

func sessionIsDead(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, sig := range []string{
		"target closed",
		"session closed",
		"use of closed network connection",
		"websocket",
		"connection refused",
		"broken pipe",
		"eof",
		"context canceled",
		"no such window",
	} {
		if strings.Contains(msg, sig) {
			return true
		}
	}
	return false
}
