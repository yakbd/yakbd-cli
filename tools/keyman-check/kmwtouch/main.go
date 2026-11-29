// Command kmwtouch drives KeymanWeb's on-screen keyboard in headless Chromium with touch events, for the touch
// venue of tools/keyman-check. It serves a folder (the KeymanWeb engine under engine/ and the compiled keyboard
// .js), loads a page with one text area under mobile emulation (phone size, touch, an Android user agent, so
// KeymanWeb shows its touch keyboard), taps the text area, and for every case of an expectation file taps the
// keys' rectangles as the page lays them out (Input.dispatchTouchEvent at the centre of the key the keyboard shows
// in its current layer), then reads the text area back. Chromium is driven over --remote-debugging-pipe (the
// DevTools protocol on file descriptors 3 and 4), so only the standard library is needed.
//
//	kmwtouch -dir DIR -keyboard ID -lang BCP47 -chromium PATH expect.tsv
//
// expect.tsv: case, steps (key ids separated by spaces; gestures as runCase says), expected text; '#' lines are
// comments. Prints "touch KEYBOARD CASE PASS" or "... FAIL expected "X" got "Y"", plus one "touch KEYBOARD osk ..." line.
//
// MIT-0.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type message struct {
	ID        int             `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    any             `json:"params,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type cdp struct {
	mu      sync.Mutex
	w       io.Writer
	next    int
	pending map[int]chan message
	session string
	log     io.Writer
}

func (c *cdp) readLoop(r io.Reader) {
	br := bufio.NewReader(r)
	for {
		b, err := br.ReadBytes(0)
		if err != nil {
			return
		}
		var m message
		if json.Unmarshal(b[:len(b)-1], &m) != nil {
			continue
		}
		if m.ID == 0 {
			if m.Method == "Runtime.consoleAPICalled" || m.Method == "Runtime.exceptionThrown" {
				fmt.Fprintf(c.log, "%s %s\n", m.Method, b[:len(b)-1])
			}
			continue
		}
		c.mu.Lock()
		ch := c.pending[m.ID]
		delete(c.pending, m.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- m
		}
	}
}

// call sends one command (on the page session once attached) and waits for its answer.
func (c *cdp) call(method string, params any, result any) error {
	c.mu.Lock()
	c.next++
	id := c.next
	ch := make(chan message, 1)
	c.pending[id] = ch
	b, _ := json.Marshal(message{ID: id, Method: method, Params: params, SessionID: c.session})
	_, err := c.w.Write(append(b, 0))
	c.mu.Unlock()
	if err != nil {
		return err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if result != nil {
			return json.Unmarshal(m.Result, result)
		}
		return nil
	case <-time.After(20 * time.Second):
		return fmt.Errorf("%s: no answer", method)
	}
}

// eval runs a JavaScript expression in the page and decodes its (JSON-compatible) value.
func (c *cdp) eval(expr string, v any) error {
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := c.call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true, "awaitPromise": true}, &r); err != nil {
		return err
	}
	if r.ExceptionDetails != nil {
		return errors.New(r.ExceptionDetails.Text)
	}
	if v != nil && len(r.Result.Value) > 0 {
		return json.Unmarshal(r.Result.Value, v)
	}
	return nil
}

func (c *cdp) tap(x, y float64) error {
	pt := []map[string]any{{"x": x, "y": y, "radiusX": 2, "radiusY": 2, "force": 1, "id": 1}}
	if err := c.call("Input.dispatchTouchEvent", map[string]any{"type": "touchStart", "touchPoints": pt}, nil); err != nil {
		return err
	}
	time.Sleep(60 * time.Millisecond)
	if err := c.call("Input.dispatchTouchEvent", map[string]any{"type": "touchEnd", "touchPoints": []any{}}, nil); err != nil {
		return err
	}
	time.Sleep(150 * time.Millisecond)
	return nil
}

// touch sends one touch event of the given type at x, y (touchEnd: no points).
func (c *cdp) touch(kind string, x, y float64) error {
	pts := []map[string]any{{"x": x, "y": y, "radiusX": 2, "radiusY": 2, "force": 1, "id": 1}}
	if kind == "touchEnd" {
		pts = []map[string]any{}
	}
	return c.call("Input.dispatchTouchEvent", map[string]any{"type": kind, "touchPoints": pts}, nil)
}

// drag moves a held touch from x0, y0 to x1, y1 in steps over about d.
func (c *cdp) drag(x0, y0, x1, y1 float64, d time.Duration) error {
	const steps = 8
	for i := 1; i <= steps; i++ {
		f := float64(i) / steps
		if err := c.touch("touchMove", x0+(x1-x0)*f, y0+(y1-y0)*f); err != nil {
			return err
		}
		time.Sleep(d / steps)
	}
	return nil
}

var flickOffset = map[string][2]float64{"n": {0, -1}, "s": {0, 1}, "e": {1, 0}, "w": {-1, 0},
	"ne": {0.71, -0.71}, "nw": {-0.71, -0.71}, "se": {0.71, 0.71}, "sw": {-0.71, 0.71}}

const page = `<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>keyman-check touch</title></head>
<body style="margin:0"><textarea id="t" style="width:90%%;height:80px;font-size:20px"></textarea>
<script src="engine/keymanweb.js"></script>
<script>
window.kmcState = 'loading';
keyman.init({attachType: 'auto'}).then(function () {
  return keyman.addKeyboards({id: '%[1]s', name: '%[1]s', languages: {id: '%[2]s', name: '%[2]s'}, filename: './%[1]s.js'});
}).then(function () {
  return keyman.setActiveKeyboard('Keyboard_%[1]s', '%[2]s');
}).then(function () { window.kmcState = 'ready'; }, function (e) { window.kmcState = 'error ' + e; });
// The visible key of the shown layer with this key id (or a shown long-press subkey, id popup-<layer>-<key>): its
// centre and size in page coordinates.
window.kmcKey = function (id) {
  var els = document.querySelectorAll('.kmw-key');
  for (var i = 0; i < els.length; i++) {
    var e = els[i], kid = (e.id || '').replace(/^popup-/, '');
    if (kid.slice(kid.indexOf('-') + 1) !== id) continue;
    var r = e.getBoundingClientRect();
    var vv = window.visualViewport || {offsetLeft: 0, offsetTop: 0};
    if (r.width > 0 && r.height > 0 && e.offsetParent !== null) return {x: r.left + r.width / 2 - vv.offsetLeft, y: r.top + r.height / 2 - vv.offsetTop, w: r.width, h: r.height, id: kid, vy: vv.offsetTop, sy: window.scrollY};
  }
  return null;
};
window.kmcText = function () {
  var t = document.getElementById('t');
  return t.value;
};
window.kmcKeys = function () {
  return Array.prototype.filter.call(document.querySelectorAll('.kmw-key'), function (e) { return e.offsetParent !== null; }).map(function (e) { return e.id; }).join(' ');
};
</script></body></html>
`

func main() {
	dir := flag.String("dir", ".", "the folder to serve: engine/ (KeymanWeb) and KEYBOARD.js")
	kbd := flag.String("keyboard", "", "the keyboard id (KEYBOARD.js in -dir)")
	lang := flag.String("lang", "en", "the keyboard's language tag")
	chromium := flag.String("chromium", "chromium", "the Chromium binary")
	logPath := flag.String("log", "", "write the page's console messages and Chromium's output here")
	flag.Parse()
	if flag.NArg() != 1 || *kbd == "" {
		fmt.Fprintln(os.Stderr, "usage: kmwtouch -dir DIR -keyboard ID [-lang TAG] [-chromium PATH] expect.tsv")
		os.Exit(2)
	}
	exp, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	logw := io.Discard
	if *logPath != "" {
		f, err := os.Create(*logPath)
		if err != nil {
			fail(err)
		}
		defer f.Close()
		logw = f
	}
	pfx := "touch " + *kbd
	if err := os.WriteFile(*dir+"/index.html", []byte(fmt.Sprintf(page, *kbd, *lang)), 0o644); err != nil {
		fail(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fail(err)
	}
	fs := http.FileServer(http.Dir(*dir))
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(logw, "http %s\n", r.URL.Path)
		fs.ServeHTTP(w, r)
	}))

	// fd 3: Chromium reads commands; fd 4: Chromium writes answers and events.
	cmdR, cmdW, _ := os.Pipe()
	outR, outW, _ := os.Pipe()
	prof, _ := os.MkdirTemp("", "kmwtouch-")
	defer os.RemoveAll(prof)
	cmd := exec.Command(*chromium, "--headless", "--no-sandbox", "--disable-gpu", "--no-first-run",
		"--remote-debugging-pipe", "--user-data-dir="+prof, "about:blank")
	cmd.ExtraFiles = []*os.File{cmdR, outW}
	cmd.Stdout, cmd.Stderr = logw, logw
	if err := cmd.Start(); err != nil {
		fmt.Printf("%s osk FAIL chromium did not start: %v\n", pfx, err)
		return
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	cmdR.Close()
	outW.Close()
	c := &cdp{w: cmdW, pending: map[int]chan message{}, log: logw}
	go c.readLoop(outR)

	if err := setup(c, fmt.Sprintf("http://%s/index.html", ln.Addr())); err != nil {
		fmt.Printf("%s osk FAIL %v\n", pfx, err)
		return
	}
	var keys string
	_ = c.eval("kmcKeys()", &keys)
	fmt.Fprintf(logw, "visible keys: %s\n", keys)
	if keys == "" {
		fmt.Printf("%s osk FAIL KeymanWeb shows no touch keyboard after a tap on the text area\n", pfx)
		return
	}
	fmt.Printf("%s osk PASS touch keyboard shown (%d keys)\n", pfx, len(strings.Fields(keys)))
	for _, line := range strings.Split(string(exp), "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 3 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if r := runCase(c, f[1]); r != "" {
			fmt.Printf("%s %s FAIL %s\n", pfx, f[0], r)
			continue
		}
		var got string
		if err := c.eval("kmcText()", &got); err != nil {
			fmt.Printf("%s %s FAIL reading the text: %v\n", pfx, f[0], err)
			continue
		}
		if got == f[2] {
			fmt.Printf("%s %s PASS\n", pfx, f[0])
		} else {
			fmt.Printf("%s %s FAIL expected %q got %q\n", pfx, f[0], f[2], got)
		}
	}
}

// setup attaches to the page, turns on mobile emulation, loads the page and taps the text area.
func setup(c *cdp, url string) error {
	var tg struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
		} `json:"targetInfos"`
	}
	// The first answer can take long while a fresh profile starts (measured: over 20 s once on a loaded host).
	var err error
	for i := 0; i < 4; i++ {
		if err = c.call("Target.getTargets", nil, &tg); err == nil {
			break
		}
	}
	if err != nil {
		return err
	}
	target := ""
	for _, t := range tg.TargetInfos {
		if t.Type == "page" {
			target = t.TargetID
		}
	}
	if target == "" {
		return errors.New("no page target")
	}
	var at struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.call("Target.attachToTarget", map[string]any{"targetId": target, "flatten": true}, &at); err != nil {
		return err
	}
	c.session = at.SessionID
	ua := "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	for _, s := range []struct {
		m string
		p any
	}{
		{"Runtime.enable", nil},
		{"Page.enable", nil},
		{"Emulation.setUserAgentOverride", map[string]any{"userAgent": ua, "platform": "Linux armv8l"}},
		{"Emulation.setDeviceMetricsOverride", map[string]any{"width": 412, "height": 915, "deviceScaleFactor": 2, "mobile": true}},
		{"Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 5}},
		{"Emulation.setEmitTouchEventsForMouse", map[string]any{"enabled": true, "configuration": "mobile"}},
		{"Page.navigate", map[string]any{"url": url}},
	} {
		if err := c.call(s.m, s.p, nil); err != nil {
			return err
		}
	}
	state := ""
	for i := 0; i < 100 && state != "ready" && !strings.HasPrefix(state, "error"); i++ {
		time.Sleep(200 * time.Millisecond)
		_ = c.eval("window.kmcState || ''", &state)
	}
	if state != "ready" {
		return fmt.Errorf("KeymanWeb did not load the keyboard (state %q)", state)
	}
	var r struct{ X, Y float64 }
	if err := c.eval("(function(){var b=document.getElementById('t').getBoundingClientRect();return {x:b.left+b.width/2,y:b.top+b.height/2};})()", &r); err != nil {
		return err
	}
	if err := c.tap(r.X, r.Y); err != nil {
		return err
	}
	time.Sleep(800 * time.Millisecond)
	return nil
}

// keyAt is the shown key of the current layer with this key id (or a shown subkey), its centre and size.
type keyAt struct {
	X, Y, W, H, Vy, Sy float64
	ID                 string
}

func findKey(c *cdp, id string) (*keyAt, string) {
	var k *keyAt
	if err := c.eval(fmt.Sprintf("kmcKey(%q)", id), &k); err != nil {
		return nil, "finding " + id + ": " + err.Error()
	}
	if k == nil {
		var keys string
		_ = c.eval("kmcKeys()", &keys)
		return nil, fmt.Sprintf("key %s is not shown (shown: %s)", id, keys)
	}
	return k, ""
}

// runCase clears the text area, then types each step where the keyboard shows the key. A step is a key id (a tap),
// N*id (N quick taps: multi-tap), ~id=SUB (hold the key, move to the shown subkey SUB, let go: long press) or
// id>DIR (a flick: a drag of 1.2 key heights towards DIR, n, ne, e, ... nw).
func runCase(c *cdp, taps string) string {
	if err := c.eval("(function(){var t=document.getElementById('t');t.value='';if(keyman.resetContext)keyman.resetContext();return true;})()", nil); err != nil {
		return "clearing the text: " + err.Error()
	}
	time.Sleep(100 * time.Millisecond)
	for _, step := range strings.Fields(taps) {
		id, n, sub, dir := step, 1, "", ""
		if i := strings.Index(step, "*"); i > 0 && step[0] >= '2' && step[0] <= '9' {
			n, id = int(step[0]-'0'), step[i+1:]
		} else if strings.HasPrefix(step, "~") {
			id, sub, _ = strings.Cut(step[1:], "=")
		} else if i := strings.LastIndex(step, ">"); i > 0 {
			id, dir = step[:i], step[i+1:]
		}
		k, why := findKey(c, id)
		if k == nil {
			return why
		}
		fmt.Fprintf(c.log, "%s: %s at %.1f,%.1f size %.1fx%.1f (visual viewport top %.1f, scrollY %.1f)\n", step, k.ID, k.X, k.Y, k.W, k.H, k.Vy, k.Sy)
		switch {
		case sub != "":
			if err := c.touch("touchStart", k.X, k.Y); err != nil {
				return err.Error()
			}
			time.Sleep(900 * time.Millisecond)
			s, why := findKey(c, sub)
			if s == nil {
				_ = c.touch("touchEnd", 0, 0)
				return "after holding " + id + ": " + why
			}
			fmt.Fprintf(c.log, "  subkey %s at %.1f,%.1f\n", s.ID, s.X, s.Y)
			if err := c.drag(k.X, k.Y, s.X, s.Y, 200*time.Millisecond); err != nil {
				return err.Error()
			}
			time.Sleep(100 * time.Millisecond)
			if err := c.touch("touchEnd", 0, 0); err != nil {
				return err.Error()
			}
			time.Sleep(800 * time.Millisecond)
		case dir != "":
			o, ok := flickOffset[dir]
			if !ok {
				return "bad flick " + step
			}
			d := 1.2 * k.H // KeymanWeb triggers a flick at 0.75 row heights (its flick.triggerDist)
			if err := c.touch("touchStart", k.X, k.Y); err != nil {
				return err.Error()
			}
			if err := c.drag(k.X, k.Y, k.X+o[0]*d, k.Y+o[1]*d, 120*time.Millisecond); err != nil {
				return err.Error()
			}
			if err := c.touch("touchEnd", 0, 0); err != nil {
				return err.Error()
			}
			time.Sleep(800 * time.Millisecond)
		case n == 1:
			if err := c.tap(k.X, k.Y); err != nil {
				return err.Error()
			}
		default:
			for i := 0; i < n; i++ {
				if err := c.touch("touchStart", k.X, k.Y); err != nil {
					return err.Error()
				}
				time.Sleep(40 * time.Millisecond)
				if err := c.touch("touchEnd", 0, 0); err != nil {
					return err.Error()
				}
				time.Sleep(60 * time.Millisecond)
			}
			time.Sleep(800 * time.Millisecond)
		}
	}
	time.Sleep(200 * time.Millisecond)
	return ""
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "kmwtouch:", err)
	os.Exit(1)
}
