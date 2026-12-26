package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sprout-foundry/sprout/mockup"
)

// fault is one thing a check found on a drawn page.
type fault struct {
	Screen string `json:"screen"`
	Window string `json:"window"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
}

// window is a size the pages are checked at: a laptop and the phone preview.
type window struct {
	name          string
	width, height int
}

var windows = []window{{"laptop", 1280, 900}, {"phone", 390, 844}}

// findChrome is the Chrome or Chromium to render in: $CHROME, else the usual
// install places.
func findChrome() (string, error) {
	if c := os.Getenv("CHROME"); c != "" {
		return c, nil
	}
	if runtime.GOOS == "darwin" {
		for _, p := range []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium"} {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no Chrome found: set CHROME")
}

// runnerScript checks every screen of the page it is added to, then fills
// the pictures with stand-ins and checks every screen again, and posts the
// faults to the frame holding the page.
func runnerScript(phone bool) string {
	return `<script>addEventListener('load', function () { setTimeout(function () {
  var layout = ` + strings.TrimSpace(mockup.LayoutCheckScript()) + `;
  var contrast = function () { return ` + strings.TrimSpace(mockup.ContrastScript()) + `; };
  var showScreen = ` + strings.TrimSpace(mockup.ShowScreenScript()) + `;
  var screens = [].slice.call(document.querySelectorAll('[data-screen]'));
  var out = [], seen = {};
  function show(s) { showScreen(s.getAttribute('data-screen')); }
  function add(screen, kind, text) {
    if (seen[text]) return;
    seen[text] = true;
    out.push({ screen: screen, kind: kind, text: text });
  }
  function pass(pictures) {
    (screens.length ? screens : [null]).forEach(function (s) {
      if (s) show(s);
      var id = s ? s.getAttribute('data-screen') : '';
      JSON.parse(layout(` + fmt.Sprint(phone) + `)).forEach(function (f) { add(id, f.kind + pictures, f.text); });
      if (!pictures) JSON.parse(contrast()).forEach(function (h) { add(id, 'hard_to_read', '“' + h.text + '” ' + h.ratio + ':1 (needs ' + h.need + ':1) in ' + h.where); });
    });
  }
  pass('');
  if (screens.length) show(screens[0]);
  var filled = JSON.parse(` + strings.TrimSpace(mockup.StandInScript()) + `);
  if (filled) {
    filled.forEach(function (f) { add('', f.kind, f.text); });
    pass('+pictures');
  }
  parent.postMessage(JSON.stringify(out), '*');
}, 300); });</script>`
}

// frameHTML holds the page in a frame of the window's exact size, since
// headless Chrome keeps its own window at least 500px wide, and writes what
// the page reports into a script element for --dump-dom to carry out.
func frameHTML(page string, w window) string {
	return fmt.Sprintf(`<!doctype html><html><body style="margin:0">
<iframe src="%s" style="border:0;display:block;width:%dpx;height:%dpx"></iframe>
<script>addEventListener('message', function (e) {
  try { if (!Array.isArray(JSON.parse(e.data))) return; } catch (x) { return; }
  if (document.getElementById('variety-check')) return;
  var el = document.createElement('script');
  el.type = 'application/json';
  el.id = 'variety-check';
  el.textContent = e.data;
  document.body.appendChild(el);
});</script></body></html>`, filepath.Base(page), w.width, w.height)
}

var checkOutRe = regexp.MustCompile(`(?s)<script type="application/json" id="variety-check">(.*?)</script>`)

// checkPage renders one drawn page at each window size and returns its
// faults, and saves a laptop screenshot of its first screen next to it.
func checkPage(ctx context.Context, chrome, path string) ([]fault, error) {
	doc, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	shot := strings.TrimSuffix(path, ".html") + ".png"
	if err := chromeRun(ctx, chrome, path, windows[0], "--screenshot="+shot); err != nil {
		return nil, fmt.Errorf("screenshot: %w", err)
	}
	var all []fault
	for _, w := range windows {
		runner, err := os.CreateTemp(filepath.Dir(path), ".check-*.html")
		if err != nil {
			return nil, err
		}
		page := string(doc)
		if i := strings.LastIndex(page, "</body>"); i >= 0 {
			page = page[:i] + runnerScript(w.name == "phone") + page[i:]
		} else {
			page += runnerScript(w.name == "phone")
		}
		_, err = runner.WriteString(page)
		runner.Close()
		frame := strings.TrimSuffix(runner.Name(), ".html") + "-frame.html"
		if err == nil {
			err = os.WriteFile(frame, []byte(frameHTML(runner.Name(), w)), 0o644)
		}
		if err != nil {
			os.Remove(runner.Name())
			os.Remove(frame)
			return nil, err
		}
		dom, err := chromeOutput(ctx, chrome, frame, w)
		os.Remove(runner.Name())
		os.Remove(frame)
		if err != nil {
			return nil, fmt.Errorf("%s check: %w", w.name, err)
		}
		m := checkOutRe.FindSubmatch(dom)
		if m == nil {
			return nil, fmt.Errorf("%s check: the page did not report", w.name)
		}
		var found []fault
		if err := json.Unmarshal(m[1], &found); err != nil {
			return nil, fmt.Errorf("%s check: %w", w.name, err)
		}
		for i := range found {
			found[i].Window = w.name
		}
		all = append(all, found...)
	}
	return all, nil
}

func chromeArgs(dataDir, page string, w window, extra ...string) []string {
	args := []string{"--headless=new", "--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--no-first-run", "--user-data-dir=" + dataDir,
		fmt.Sprintf("--window-size=%d,%d", max(w.width, 500), w.height), "--virtual-time-budget=4000"}
	return append(append(args, extra...), "file://"+page)
}

func chromeRun(ctx context.Context, chrome, page string, w window, extra ...string) error {
	_, err := chromeExec(ctx, chrome, page, w, extra...)
	return err
}

func chromeOutput(ctx context.Context, chrome, page string, w window) ([]byte, error) {
	return chromeExec(ctx, chrome, page, w, "--dump-dom")
}

// chromeExec runs Chrome once, and once more when it crashes: many headless
// Chromes started at once now and then abort.
func chromeExec(ctx context.Context, chrome, page string, w window, extra ...string) ([]byte, error) {
	out, err := chromeOnce(ctx, chrome, page, w, extra...)
	if err != nil {
		out, err = chromeOnce(ctx, chrome, page, w, extra...)
	}
	return out, err
}

func chromeOnce(ctx context.Context, chrome, page string, w window, extra ...string) ([]byte, error) {
	dataDir, err := os.MkdirTemp("", "variety-chrome-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dataDir)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	abs, err := filepath.Abs(page)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, chrome, chromeArgs(dataDir, abs, w, extra...)...)
	// Chrome's helper processes can hold its output open after it is killed.
	cmd.WaitDelay = 5 * time.Second
	return cmd.Output()
}

// checkPages checks the pages at paths, parallel at a time, writes each
// page's faults to <page>.check.json and returns a report of them.
func checkPages(paths []string, parallel int) (string, error) {
	chrome, err := findChrome()
	if err != nil {
		return "", err
	}
	type checked struct {
		id     string
		faults []fault
		err    error
	}
	var (
		mu    sync.Mutex
		res   []checked
		wg    sync.WaitGroup
		slots = make(chan struct{}, parallel)
	)
	for _, p := range paths {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			f, err := checkPage(context.Background(), chrome, p)
			if err == nil {
				b, _ := json.MarshalIndent(f, "", "  ")
				_ = os.WriteFile(strings.TrimSuffix(p, ".html")+".check.json", b, 0o644)
			}
			mu.Lock()
			res = append(res, checked{id: strings.TrimSuffix(filepath.Base(p), ".html"), faults: f, err: err})
			mu.Unlock()
		}(p)
	}
	wg.Wait()
	sort.Slice(res, func(i, j int) bool { return res[i].id < res[j].id })
	var r strings.Builder
	kinds := map[string]int{}
	clean := 0
	r.WriteString("\nchecks:\n")
	for _, c := range res {
		if c.err != nil {
			fmt.Fprintf(&r, "%-12s check failed: %v\n", c.id, c.err)
			continue
		}
		if len(c.faults) == 0 {
			clean++
			continue
		}
		for _, f := range c.faults {
			kinds[f.Kind]++
			screen := f.Screen
			if screen == "" {
				screen = "-"
			}
			fmt.Fprintf(&r, "%-12s %-7s %-10s %-24s %s\n", c.id, f.Window, screen, f.Kind, f.Text)
		}
	}
	fmt.Fprintf(&r, "clean pages: %d of %d; faults by kind: %v\n", clean, len(res), kinds)
	return r.String(), nil
}
