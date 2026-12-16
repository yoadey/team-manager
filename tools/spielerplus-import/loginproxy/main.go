// Command loginproxy is an optional helper for spielerplus-import: a small
// reverse proxy in front of www.spielerplus.de that an operator logs into
// with their own browser. While they click through the pages the importer
// reads (team, events, absences, cashbox, ...), it
//
//   - keeps the browser's current SpielerPlus session cookie in a file
//     (COOKIE_PATH, default /secrets/cookie, mode 0600) as soon as a page
//     loads authenticated, so the operator never has to copy it out of
//     DevTools, and
//   - saves every HTML/JSON response body under CAPTURE_DIR, so the
//     importer's selectors can be checked against SpielerPlus's current
//     markup.
//
// It never logs or stores request bodies (the login form carries the
// password), never logs headers, and never prints the cookie value - the
// status page at /__import/ only says whether a session was captured.
//
// Run it only behind a LAN-only ingress, for the duration of one import:
// whoever can reach it can log into SpielerPlus through it.
package main

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const upstream = "https://www.spielerplus.de"

var upstreamOrigins = []string{
	"https://www.spielerplus.de",
	"https://spielerplus.de",
	"http://www.spielerplus.de",
	`https:\/\/www.spielerplus.de`,
	`https:\/\/spielerplus.de`,
	"//www.spielerplus.de",
}

type state struct {
	mu         sync.Mutex
	cookiePath string
	captureDir string
	captured   int
	lastSaved  time.Time
	loggedIn   bool
	lastPath   string
}

func main() {
	st := &state{
		cookiePath: env("COOKIE_PATH", "/secrets/cookie"),
		captureDir: env("CAPTURE_DIR", "/secrets/capture"),
	}
	if err := os.MkdirAll(st.captureDir, 0o700); err != nil {
		log.Fatalf("create capture dir: %v", err)
	}
	up, _ := url.Parse(upstream)

	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(up)
			r.Out.Host = up.Host
			// Bodies get rewritten below, so ask for them uncompressed.
			r.Out.Header.Set("Accept-Encoding", "identity")
			for _, h := range []string{"Origin", "Referer"} {
				if v := r.Out.Header.Get(h); v != "" {
					r.Out.Header.Set(h, toUpstream(v, r.In))
				}
			}
			for _, h := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto",
				"X-Forwarded-Port", "X-Forwarded-Server", "X-Real-Ip", "Forwarded"} {
				r.Out.Header.Del(h)
			}
		},
		ModifyResponse: func(resp *http.Response) error { return st.modify(resp) },
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("upstream error %s %s: %v", r.Method, r.URL.Path, err)
			http.Error(w, "upstream error", http.StatusBadGateway)
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/__import/", st.status)
	mux.Handle("/", proxy)

	addr := env("LISTEN_ADDR", ":8080")
	log.Printf("loginproxy listening on %s -> %s (cookie file: %s, captures: %s)", addr, upstream, st.cookiePath, st.captureDir)
	srv := &http.Server{Addr: addr, Handler: logRequests(mux), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// toUpstream maps a URL on this proxy's own origin back to SpielerPlus.
func toUpstream(v string, in *http.Request) string {
	for _, scheme := range []string{"https://", "http://"} {
		self := scheme + in.Host
		if strings.HasPrefix(v, self) {
			return upstream + strings.TrimPrefix(v, self)
		}
	}
	return v
}

func stripOrigins(s string) string {
	for _, o := range upstreamOrigins {
		s = strings.ReplaceAll(s, o, "")
	}
	return s
}

var domainAttr = regexp.MustCompile(`(?i);\s*domain=[^;]*`)

func (st *state) modify(resp *http.Response) error {
	h := resp.Header
	if loc := h.Get("Location"); loc != "" {
		h.Set("Location", stripOrigins(loc))
	}
	if cookies := h.Values("Set-Cookie"); len(cookies) > 0 {
		h.Del("Set-Cookie")
		for _, c := range cookies {
			h.Add("Set-Cookie", domainAttr.ReplaceAllString(c, ""))
		}
	}
	h.Del("Content-Security-Policy")
	h.Del("Strict-Transport-Security")

	ct := h.Get("Content-Type")
	textual := strings.Contains(ct, "html") || strings.Contains(ct, "json") ||
		strings.Contains(ct, "javascript") || strings.Contains(ct, "css")
	if !textual || resp.Body == nil {
		return nil
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return err
	}

	isPage := strings.Contains(ct, "html") || strings.Contains(ct, "json")
	if isPage {
		st.capture(resp.Request, resp.StatusCode, ct, body)
		st.maybeSaveCookie(resp, ct, body)
	}

	body = []byte(stripOrigins(string(body)))
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	h.Set("Content-Length", fmt.Sprint(len(body)))
	h.Del("Content-Encoding")
	return nil
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// captureIndexLine formats one human-readable metadata line for
// index.log, mapping a capture's sequence number back to the request that
// produced it (method, path, query, status) - sanitized the same way a
// filename component would be, purely for tidy, single-line, injection-
// free log output (a literal newline in a header/query value could
// otherwise forge extra log lines).
func captureIndexLine(n int, method string, status int, urlPath, rawQuery string) string {
	clean := func(s string) string {
		s = strings.Trim(unsafeChars.ReplaceAllString(s, "_"), "_")
		if len(s) > 200 {
			s = s[:200]
		}
		return s
	}
	line := fmt.Sprintf("%04d\t%s\t%d\t%s", n, clean(method), status, clean(urlPath))
	if rawQuery != "" {
		line += "?" + clean(rawQuery)
	}
	return line
}

func (st *state) capture(req *http.Request, status int, ct string, body []byte) {
	st.mu.Lock()
	st.captured++
	n := st.captured
	st.mu.Unlock()

	ext := ".html"
	if strings.Contains(ct, "json") {
		ext = ".json"
	}
	// The written file's own name carries no request-derived data at all
	// (just the internal counter and a hardcoded extension) - deliberately
	// so, after repeated trouble convincing CodeQL's go/path-injection
	// query that a sanitized-and-recheck-containment value was safe to use
	// in a path expression (see git history on this file): there is simply
	// nothing left to taint-track. Readability for the operator (which
	// capture corresponds to which page) comes from index.log instead,
	// a second, fixed-path file this never touches with request data
	// either - only appends a sanitized, tab-separated metadata line to.
	file := filepath.Join(st.captureDir, fmt.Sprintf("%04d%s", n, ext))
	if err := os.WriteFile(file, body, 0o600); err != nil {
		log.Printf("capture write failed: %v", err)
		return
	}
	indexLine := captureIndexLine(n, req.Method, status, req.URL.Path, req.URL.RawQuery)
	f, err := os.OpenFile(filepath.Join(st.captureDir, "index.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		log.Printf("capture index write failed: %v", err)
		return
	}
	defer f.Close()
	if _, err := fmt.Fprintln(f, indexLine); err != nil {
		log.Printf("capture index write failed: %v", err)
	}
}

// maybeSaveCookie stores the browser's cookie (plus anything this response
// rotates) once a page loads authenticated - i.e. an HTML page that is not
// SpielerPlus's login page and offers a logout link.
func (st *state) maybeSaveCookie(resp *http.Response, ct string, body []byte) {
	req := resp.Request
	if req.Method != http.MethodGet || !strings.Contains(ct, "html") || resp.StatusCode != http.StatusOK {
		return
	}
	if strings.Contains(req.URL.Path, "/site/login") || !bytes.Contains(bytes.ToLower(body), []byte("logout")) {
		return
	}

	jar := map[string]string{}
	var order []string
	set := func(name, value string) {
		if _, ok := jar[name]; !ok {
			order = append(order, name)
		}
		jar[name] = value
	}
	for _, c := range req.Cookies() {
		set(c.Name, c.Value)
	}
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
			delete(jar, c.Name)
			continue
		}
		set(c.Name, c.Value)
	}
	var parts []string
	for _, name := range order {
		if v, ok := jar[name]; ok {
			parts = append(parts, name+"="+v)
		}
	}
	if len(parts) == 0 {
		return
	}

	tmp := st.cookiePath + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(parts, "; ")), 0o600); err != nil {
		log.Printf("cookie write failed: %v", err)
		return
	}
	if err := os.Rename(tmp, st.cookiePath); err != nil {
		log.Printf("cookie rename failed: %v", err)
		return
	}
	st.mu.Lock()
	first := !st.loggedIn
	st.loggedIn, st.lastSaved, st.lastPath = true, time.Now(), req.URL.Path
	st.mu.Unlock()
	if first {
		log.Printf("authenticated session captured (%d cookies) on %s", len(parts), req.URL.Path)
	}
}

var statusTmpl = template.Must(template.New("s").Parse(`<!doctype html>
<html lang="de"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>SpielerPlus Import</title>
<style>body{font-family:system-ui,sans-serif;max-width:40rem;margin:2rem auto;padding:0 1rem;line-height:1.5}
.ok{color:#1a7f37}.no{color:#b35900}a.btn{display:inline-block;padding:.5rem 1rem;background:#1f6feb;color:#fff;border-radius:6px;text-decoration:none}</style>
</head><body>
<h1>SpielerPlus Import</h1>
{{if .LoggedIn}}<p class="ok">✔ Session erfasst ({{.LastSaved}}, zuletzt auf {{.LastPath}}).</p>
{{else}}<p class="no">Noch keine eingeloggte Session erfasst.</p>{{end}}
<p>Mitgeschnittene Seiten: {{.Captured}}</p>
<p><a class="btn" href="/site/login">Bei SpielerPlus einloggen</a></p>
<p>Nach dem Login bitte durch diese Seiten klicken, damit das aktuelle Layout mitgeschnitten wird:</p>
<ul>
<li><a href="/team">Team</a></li>
<li><a href="/events">Termine</a> (inkl. eines Termins mit Zu-/Absagen öffnen und weiter in die Vergangenheit blättern)</li>
<li><a href="/absence">Abwesenheiten</a></li>
<li><a href="/cashbox">Kasse</a>, <a href="/cashbox/dues">Beiträge</a></li>
<li><a href="/punishment-catalog/index">Strafenkatalog</a>, <a href="/punishments/index">Strafen</a></li>
<li>ein Profil eines anderen Mitglieds</li>
</ul>
<p>Danach nicht bei SpielerPlus ausloggen (das würde die Session ungültig machen).</p>
</body></html>`))

func (st *state) status(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	data := struct {
		LoggedIn  bool
		LastSaved string
		LastPath  string
		Captured  int
	}{st.loggedIn, st.lastSaved.Format("15:04:05"), st.lastPath, st.captured}
	st.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = statusTmpl.Execute(w, data)
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *statusRecorder) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }

// logRequests logs method, path and status only - never query strings,
// headers or bodies.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, code: 200}
		next.ServeHTTP(rec, r)
		if !strings.HasPrefix(r.URL.Path, "/assets") && !strings.Contains(r.URL.Path, ".") {
			log.Printf("%s %s -> %d", r.Method, r.URL.Path, rec.code)
		}
	})
}
