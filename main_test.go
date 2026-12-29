package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeNet func(*http.Request) (int, string)

func (f fakeNet) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r)
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func setup(t *testing.T, f fakeNet) {
	t.Helper()
	dataDir = t.TempDir()
	settings = defaultSettings()
	db = DB{Items: map[string]*Item{}}
	status = Status{Version: appVersion}
	old := client.Transport
	client.Transport = f
	t.Cleanup(func() { client.Transport = old })
}

func TestTesto(t *testing.T) {
	if normURL(" https://www.GitHub.com/A/B/ ") != "github.com/a/b" {
		t.Error("normURL")
	}
	if containsAny("a catalog of things", []string{"cat"}) || !containsAny("Icom CAT control", []string{"cat"}) {
		t.Error("le parole corte vanno cercate intere")
	}
	if !hasExcluded("video TikTok", []string{"tiktok"}) || stripTags("<b>A</b> &amp; B") != "A & B" {
		t.Error("hasExcluded/stripTags")
	}
}

func TestFonti(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	setup(t, func(r *http.Request) (int, string) {
		switch r.URL.Host {
		case "gitlab.com":
			return 200, `[{"path_with_namespace":"g/ft8","web_url":"https://gitlab.com/g/ft8","star_count":2}]`
		case "codeberg.org":
			return 200, `{"data":[{"full_name":"c/new","html_url":"https://codeberg.org/c/new","updated_at":"` + now + `"},{"full_name":"c/old","html_url":"https://codeberg.org/c/old","updated_at":"2001-01-01T00:00:00Z"}]}`
		case "www.bing.com":
			return 200, `<?xml version="1.0" encoding="iso-8859-1"?><rss><channel><item><title>FT8 &amp; co</title><link>https://x.it/</link><description>&lt;b&gt;d&lt;/b&gt;</description></item></channel></rss>`
		case "html.duckduckgo.com":
			return 200, `<div><div><a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fy.it%2Fp&amp;rut=1">CW <b>decoder</b></a> <a class="result__snippet" href="z">sn</a></div></div>`
		}
		return 404, ""
	})
	since := time.Now().AddDate(0, 0, -30)
	if x, err := searchGitLab("ft8", since); err != nil || len(x) != 1 || x[0].Stars != 2 {
		t.Error("GitLab", x, err)
	}
	if x, err := searchCodeberg("ft8", since); err != nil || len(x) != 1 || x[0].Title != "c/new" {
		t.Error("Codeberg", x, err)
	}
	if x, err := searchBing("ft8", 30); err != nil || len(x) != 1 || x[0].Title != "FT8 & co" || x[0].Description != "d" {
		t.Error("Bing", x, err)
	}
	if x, err := searchDDG("cw", 30); err != nil || len(x) != 1 || x[0].URL != "https://y.it/p" || x[0].Title != "CW decoder" {
		t.Error("DDG", x, err)
	}
}

func TestScansioneGitHubESalvataggio(t *testing.T) {
	setup(t, func(r *http.Request) (int, string) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Error("token non inviato")
		}
		return 200, `{"items":[{"full_name":"a/ft8tool","html_url":"https://github.com/a/ft8tool","description":"x","stargazers_count":3,"topics":["ft8"],"license":{"spdx_id":"MIT"}},{"full_name":"a/altro","html_url":"https://github.com/a/altro"}]}`
	})
	settings.GitHubToken = "tok"
	settings.UseGitLab, settings.UseCodeberg, settings.UseBing, settings.UseDDG = false, false, false, false
	settings.Categories = settings.Categories[:1]
	settings.Categories[0].RepoQuery = []string{"ft8"}
	runScan()
	if status.NewFound != 1 || status.Done != 1 || status.Running {
		t.Fatalf("%+v", status)
	}
	it := db.Items["github.com/a/ft8tool"]
	if it == nil || !it.New || it.License != "MIT" || it.Category != "digi" || it.Description != "x  [ft8]" {
		t.Fatalf("%+v", it)
	}
	saveSettings()
	db, settings = DB{}, Settings{}
	loadAll()
	if len(db.Items) != 1 || settings.GitHubToken != "tok" {
		t.Error("rilettura dati")
	}
	if fi, err := os.Stat(filepath.Join(dataDir, "settings.json")); err != nil || (os.PathSeparator == '/' && fi.Mode().Perm() != 0o600) {
		t.Error("permessi", err)
	}
}

func TestServer(t *testing.T) {
	setup(t, func(*http.Request) (int, string) { return 500, "" })
	db.Items["x"] = &Item{ID: "x", Title: "T", New: true}
	db.Items["f"] = &Item{ID: "f", Favorite: true}
	srv := httptest.NewServer(localOnly(handlers()))
	defer srv.Close()
	get := func(path string, h map[string]string) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for k, v := range h {
			if k == "Host" {
				req.Host = v
			} else {
				req.Header.Set(k, v)
			}
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if get("/", nil) != 200 || get("/api/items", map[string]string{"Sec-Fetch-Site": "same-origin"}) != 200 {
		t.Error("la pagina deve funzionare")
	}
	for _, h := range []map[string]string{{"Sec-Fetch-Site": "cross-site"}, {"Origin": "https://evil.example"}, {"Host": "evil.example:47844"}} {
		if get("/api/clear", h) != 403 {
			t.Error("richiesta estranea accettata", h)
		}
	}
	http.Post(srv.URL+"/api/mark", "application/json", strings.NewReader(`{"action":"ignore","ids":["x"]}`))
	if !db.Items["x"].Ignored || db.Items["x"].New {
		t.Error("ignora")
	}
	if !alreadyRunning(srv.URL + "/") {
		t.Error("alreadyRunning")
	}
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	if alreadyRunning(other.URL + "/") {
		t.Error("un altro programma non è HAM-RADAR")
	}

	// pagina aperta ma ferma da più di 45 s: il programma resta vivo; chiusa: termina
	resp, err := http.Get(srv.URL + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	lastPing = time.Now().Add(-time.Hour)
	if shouldQuit() {
		t.Error("si chiude con la pagina aperta")
	}
	mu.Unlock()
	resp.Body.Close()
	for i := 0; i < 100; i++ {
		mu.Lock()
		n := livePages
		mu.Unlock()
		if n == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	lastPing = time.Now().Add(-time.Hour)
	if !shouldQuit() {
		t.Error("non si chiude con la pagina chiusa")
	}
	mu.Unlock()
}

func TestPrimaImpostazione(t *testing.T) {
	b, _ := json.Marshal(defaultSettings())
	if !strings.Contains(string(b), `"autoScanHours":6`) || len(defaultSettings().Categories) != 5 {
		t.Error(string(b))
	}
}

func TestDDGVerifica(t *testing.T) {
	setup(t, func(*http.Request) (int, string) { return 202, `<div class="anomaly-modal__title">` })
	if _, err := searchDDG("cw", 30); err == nil || !strings.Contains(err.Error(), "limite") {
		t.Error("verifica di DuckDuckGo non segnalata", err)
	}
}
