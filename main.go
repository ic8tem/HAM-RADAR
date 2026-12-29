// HAM-RADAR — scopritore di nuovo software radioamatoriale.
// Copyright (C) 2026 Costantino Cerrotta IC8TEM. Licenza GPL v3, vedi LICENSE.

package main

import (
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var uiFS embed.FS

const (
	appName    = "HAM-RADAR"
	appVersion = "1.1.1"
	listenAddr = "127.0.0.1:47844"
)

type Category struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	RepoQuery []string `json:"repoQuery"`
	WebQuery  []string `json:"webQuery"`
	MustAnyOf []string `json:"mustAnyOf"`
}

type Settings struct {
	GitHubToken   string     `json:"githubToken"`
	DaysBack      int        `json:"daysBack"`
	AutoScanStart bool       `json:"autoScanStart"`
	AutoScanHours int        `json:"autoScanHours"`
	UseGitHub     bool       `json:"useGitHub"`
	UseGitLab     bool       `json:"useGitLab"`
	UseCodeberg   bool       `json:"useCodeberg"`
	UseBing       bool       `json:"useBing"`
	UseDDG        bool       `json:"useDDG"`
	ExcludeWords  []string   `json:"excludeWords"`
	Categories    []Category `json:"categories"`
}

type Item struct {
	ID          string    `json:"id"`
	Source      string    `json:"source"`
	Category    string    `json:"category"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Description string    `json:"description"`
	Stars       int       `json:"stars"`
	Language    string    `json:"language"`
	License     string    `json:"license"`
	CreatedAt   string    `json:"createdAt"`
	UpdatedAt   string    `json:"updatedAt"`
	FirstSeen   time.Time `json:"firstSeen"`
	LastSeen    time.Time `json:"lastSeen"`
	New         bool      `json:"new"`
	Ignored     bool      `json:"ignored"`
	Favorite    bool      `json:"favorite"`
	Query       string    `json:"query"`
}

type DB struct {
	Items    map[string]*Item `json:"items"`
	LastScan time.Time        `json:"lastScan"`
}

type Status struct {
	Running  bool      `json:"running"`
	Done     int       `json:"done"`
	Total    int       `json:"total"`
	Current  string    `json:"current"`
	NewFound int       `json:"newFound"`
	LastScan time.Time `json:"lastScan"`
	Log      []string  `json:"log"`
	Version  string    `json:"version"`
}

var (
	mu        sync.Mutex
	settings  Settings
	db        DB
	status    Status
	dataDir   string
	lastPing  = time.Now()
	gotPing   bool
	livePages int // pagine aperte adesso, vedi /api/live
	baseURL   = "http://" + listenAddr + "/"
	client    = &http.Client{Timeout: 25 * time.Second}
)

func defaultSettings() Settings {
	return Settings{
		DaysBack:      30,
		AutoScanStart: true,
		AutoScanHours: 6,
		UseGitHub:     true,
		UseGitLab:     true,
		UseCodeberg:   true,
		UseBing:       true,
		UseDDG:        true,
		ExcludeWords:  []string{"tiktok", "youtube.com/shorts"},
		Categories: []Category{
			{ID: "digi", Name: "Modi digitali (FT8/FT4…)", Enabled: true,
				RepoQuery: []string{"ft8", "ft4", "wsjt-x", "wsjtx", "jtdx", "msk144", "q65", "js8call", "fst4"},
				WebQuery:  []string{"FT8 FT4 software new release", "WSJT-X fork new version", "MSK144 Q65 software amateur radio"},
				MustAnyOf: []string{"ft8", "ft4", "wsjt", "jtdx", "msk144", "q65", "js8", "fst4", "jt65", "jt9", "digital mode", "modi digitali", "weak signal", "meteor scatter", "eme"}},
			{ID: "rot", Name: "Controllo rotore", Enabled: true,
				RepoQuery: []string{"antenna rotator", "rotator controller", "rotor controller ham", "rotctl", "rotctld", "az el rotator", "yaesu g-5500", "prosistel"},
				WebQuery:  []string{"antenna rotator controller software", "rotor control software amateur radio", "hamlib rotator software"},
				MustAnyOf: []string{"rotator", "rotor", "rotore", "rotctl", "azimuth", "g-5500", "prosistel", "spid", "rotor-controller", "antenna-rotator"}},
			{ID: "cat", Name: "Controllo CAT radio", Enabled: true,
				RepoQuery: []string{"cat control radio", "hamlib", "rigctl", "flrig", "ic-7300", "ft-991a", "ft-dx10", "civ icom", "kenwood ts-590", "elecraft k3"},
				WebQuery:  []string{"CAT control software transceiver", "rig control software amateur radio new", "Icom Yaesu Kenwood CAT software"},
				MustAnyOf: []string{"cat", "rig", "hamlib", "transceiver", "icom", "yaesu", "kenwood", "elecraft", "flrig", "ci-v", "civ", "rigctl", "ic-7300", "ft-991", "ts-590", "k3"}},
			{ID: "cw", Name: "Decoder CW", Enabled: true,
				RepoQuery: []string{"cw decoder", "morse decoder", "cw skimmer", "morse code decoder sdr", "cw reader"},
				WebQuery:  []string{"CW decoder software", "morse code decoder software ham radio", "CW skimmer alternative"},
				MustAnyOf: []string{"cw", "morse", "skimmer"}},
			{ID: "log", Name: "Log per contest", Enabled: true,
				RepoQuery: []string{"contest logger", "contest logging", "ham radio logger", "adif logger", "cabrillo", "n1mm", "vhf contest log"},
				WebQuery:  []string{"contest logging software ham radio", "amateur radio contest logger new", "VHF contest log software"},
				MustAnyOf: []string{"contest", "logger", "logging", "log", "adif", "cabrillo", "n1mm", "qso", "logbook"}},
		},
	}
}

// setDataDir: %APPDATA%\HAM-RADAR su Windows, ~/Library/Application Support/HAM-RADAR sul Mac,
// ~/.config/HAM-RADAR su Linux e BSD.
func setDataDir() {
	base := os.Getenv("APPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	if base == "" {
		base = "."
	}
	dataDir = filepath.Join(base, appName)
}

func initDataDir() {
	setDataDir()
	os.MkdirAll(dataDir, 0o700)
	if f, err := os.OpenFile(filepath.Join(dataDir, "hamradar.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
		log.SetOutput(f)
	}
}

func loadAll() {
	settings = defaultSettings()
	if b, err := os.ReadFile(filepath.Join(dataDir, "settings.json")); err == nil {
		var s Settings
		if json.Unmarshal(b, &s) == nil && len(s.Categories) > 0 {
			settings = s
		}
	}
	db = DB{Items: map[string]*Item{}}
	if b, err := os.ReadFile(filepath.Join(dataDir, "items.json")); err == nil {
		json.Unmarshal(b, &db)
		if db.Items == nil {
			db.Items = map[string]*Item{}
		}
	}
	status.LastScan = db.LastScan
	status.Version = appVersion
}

func writeJSONFile(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dataDir, name+".tmp")
	// (Claude) 0600: settings.json può contenere il token GitHub, su Linux e Mac non va reso leggibile agli altri utenti
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dataDir, name))
}

func saveDB()       { writeJSONFile("items.json", db) }
func saveSettings() { writeJSONFile("settings.json", settings) }

func addLog(format string, a ...any) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, a...)
	log.Println(line)
	mu.Lock()
	status.Log = append(status.Log, line)
	if len(status.Log) > 300 {
		status.Log = status.Log[len(status.Log)-300:]
	}
	mu.Unlock()
}

func getBody(req *http.Request) ([]byte, error) {
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36 HAM-RADAR/1.0")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 429 || (resp.StatusCode == 403 && (resp.Header.Get("X-RateLimit-Remaining") == "0" ||
		strings.Contains(strings.ToLower(string(b)), "rate limit"))) {
		return b, fmt.Errorf("limite richieste raggiunto (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return b, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return b, nil
}

func normURL(u string) string {
	u = strings.TrimSpace(u)
	u = strings.TrimSuffix(u, "/")
	u = strings.TrimPrefix(u, "http://")
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "www.")
	return strings.ToLower(u)
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func stripTags(s string) string {
	return strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(s, "")))
}

func containsAny(text string, words []string) bool {
	if len(words) == 0 {
		return true
	}
	t := strings.ToLower(text)
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" {
			continue
		}
		if len(w) <= 3 {
			if regexp.MustCompile(`(^|[^a-z0-9])` + regexp.QuoteMeta(w) + `([^a-z0-9]|$)`).MatchString(t) {
				return true
			}
		} else if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

func hasExcluded(text string, words []string) bool {
	t := strings.ToLower(text)
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		if w != "" && strings.Contains(t, w) {
			return true
		}
	}
	return false
}

func searchGitHub(q, since, token string) ([]Item, error) {
	var out []Item
	for _, cond := range []string{"pushed:>" + since} {
		full := fmt.Sprintf("%s in:name,description,topics %s fork:false", q, cond)
		u := "https://api.github.com/search/repositories?per_page=50&sort=updated&order=desc&q=" + url.QueryEscape(full)
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("Accept", "application/vnd.github+json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		b, err := getBody(req)
		if err != nil {
			return out, err
		}
		var r struct {
			Items []struct {
				FullName    string   `json:"full_name"`
				HTMLURL     string   `json:"html_url"`
				Description string   `json:"description"`
				Stars       int      `json:"stargazers_count"`
				Language    string   `json:"language"`
				CreatedAt   string   `json:"created_at"`
				PushedAt    string   `json:"pushed_at"`
				Topics      []string `json:"topics"`
				License     *struct {
					SPDX string `json:"spdx_id"`
				} `json:"license"`
			} `json:"items"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return out, err
		}
		for _, x := range r.Items {
			lic := ""
			if x.License != nil {
				lic = x.License.SPDX
			}
			desc := x.Description
			if len(x.Topics) > 0 {
				desc += "  [" + strings.Join(x.Topics, ", ") + "]"
			}
			out = append(out, Item{Source: "GitHub", Title: x.FullName, URL: x.HTMLURL, Description: desc,
				Stars: x.Stars, Language: x.Language, License: lic, CreatedAt: x.CreatedAt, UpdatedAt: x.PushedAt})
		}
		if token == "" {
			time.Sleep(6500 * time.Millisecond)
		} else {
			time.Sleep(2200 * time.Millisecond)
		}
	}
	return out, nil
}

func searchGitLab(q string, since time.Time) ([]Item, error) {
	u := "https://gitlab.com/api/v4/projects?per_page=50&order_by=last_activity_at&sort=desc&simple=true&search=" + url.QueryEscape(q) +
		"&last_activity_after=" + url.QueryEscape(since.Format(time.RFC3339))
	req, _ := http.NewRequest("GET", u, nil)
	b, err := getBody(req)
	if err != nil {
		return nil, err
	}
	var r []struct {
		Path        string `json:"path_with_namespace"`
		WebURL      string `json:"web_url"`
		Description string `json:"description"`
		Stars       int    `json:"star_count"`
		CreatedAt   string `json:"created_at"`
		LastAct     string `json:"last_activity_at"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	var out []Item
	for _, x := range r {
		out = append(out, Item{Source: "GitLab", Title: x.Path, URL: x.WebURL, Description: x.Description,
			Stars: x.Stars, CreatedAt: x.CreatedAt, UpdatedAt: x.LastAct})
	}
	return out, nil
}

func searchCodeberg(q string, since time.Time) ([]Item, error) {
	u := "https://codeberg.org/api/v1/repos/search?limit=50&sort=updated&order=desc&q=" + url.QueryEscape(q)
	req, _ := http.NewRequest("GET", u, nil)
	b, err := getBody(req)
	if err != nil {
		return nil, err
	}
	var r struct {
		Data []struct {
			FullName    string `json:"full_name"`
			HTMLURL     string `json:"html_url"`
			Description string `json:"description"`
			Stars       int    `json:"stars_count"`
			Language    string `json:"language"`
			CreatedAt   string `json:"created_at"`
			UpdatedAt   string `json:"updated_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	var out []Item
	for _, x := range r.Data {
		if t, err := time.Parse(time.RFC3339, x.UpdatedAt); err == nil && t.Before(since) {
			continue
		}
		out = append(out, Item{Source: "Codeberg", Title: x.FullName, URL: x.HTMLURL, Description: x.Description,
			Stars: x.Stars, Language: x.Language, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt})
	}
	return out, nil
}

func searchBing(q string, days int) ([]Item, error) {
	mins := days * 1440
	if mins > 525600 {
		mins = 525600
	}
	u := fmt.Sprintf("https://www.bing.com/search?format=rss&count=50&setlang=en&q=%s&qft=%s",
		url.QueryEscape(q), url.QueryEscape(fmt.Sprintf("+filterui:age-lt%d", mins)))
	req, _ := http.NewRequest("GET", u, nil)
	b, err := getBody(req)
	if err != nil {
		return nil, err
	}
	var r struct {
		Channel struct {
			Items []struct {
				Title string `xml:"title"`
				Link  string `xml:"link"`
				Desc  string `xml:"description"`
				Date  string `xml:"pubDate"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xmlUnmarshal(b, &r); err != nil {
		return nil, err
	}
	var out []Item
	for _, x := range r.Channel.Items {
		out = append(out, Item{Source: "Web (Bing)", Title: stripTags(x.Title), URL: x.Link,
			Description: stripTags(x.Desc), UpdatedAt: x.Date})
	}
	return out, nil
}

var ddgRe = regexp.MustCompile(`(?s)<a[^>]+class="result__a"[^>]+href="([^"]+)"[^>]*>(.*?)</a>.*?(?:class="result__snippet"[^>]*>(.*?)</a>|</div>\s*</div>)`)

func searchDDG(q string, days int) ([]Item, error) {
	df := "y"
	switch {
	case days <= 1:
		df = "d"
	case days <= 7:
		df = "w"
	case days <= 31:
		df = "m"
	}
	form := url.Values{"q": {q}, "df": {df}, "kl": {"wt-wt"}}
	req, _ := http.NewRequest("POST", "https://html.duckduckgo.com/html/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	b, err := getBody(req)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, m := range ddgRe.FindAllStringSubmatch(string(b), -1) {
		link := html.UnescapeString(m[1])
		if strings.Contains(link, "duckduckgo.com/l/?") {
			if p, err := url.Parse(strings.Replace(link, "//duckduckgo", "https://duckduckgo", 1)); err == nil {
				if v := p.Query().Get("uddg"); v != "" {
					link = v
				}
			}
		}
		if strings.Contains(link, "duckduckgo.com/y.js") {
			continue
		}
		out = append(out, Item{Source: "Web (DDG)", Title: stripTags(m[2]), URL: link, Description: stripTags(m[3])})
	}
	// (Claude, 29/12/2026) quando sospetta un robot DuckDuckGo risponde con una verifica, non con un errore:
	// senza questo controllo la fonte dava zero risultati senza dirlo.
	if len(out) == 0 && strings.Contains(strings.ToLower(string(b)), "anomaly") {
		return nil, errors.New("limite: DuckDuckGo chiede una verifica, riprovare più tardi")
	}
	return out, nil
}

type job struct {
	label string
	cat   Category
	query string
	run   func() ([]Item, error)
	web   bool
}

func runScan() {
	mu.Lock()
	if status.Running {
		mu.Unlock()
		return
	}
	s := settings
	status.Running = true
	status.Done, status.Total, status.NewFound = 0, 0, 0
	status.Current = "preparazione…"
	mu.Unlock()

	days := s.DaysBack
	if days <= 0 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	sinceS := since.Format("2006-01-02")

	groups := map[string][]job{}
	for _, c := range s.Categories {
		if !c.Enabled {
			continue
		}
		c := c
		for _, q := range c.RepoQuery {
			q := strings.TrimSpace(q)
			if q == "" {
				continue
			}
			if s.UseGitHub {
				groups["github"] = append(groups["github"], job{label: "GitHub: " + q, cat: c, query: q, run: func() ([]Item, error) { return searchGitHub(q, sinceS, s.GitHubToken) }})
			}
			if s.UseGitLab {
				groups["gitlab"] = append(groups["gitlab"], job{label: "GitLab: " + q, cat: c, query: q, run: func() ([]Item, error) { return searchGitLab(q, since) }})
			}
			if s.UseCodeberg {
				groups["codeberg"] = append(groups["codeberg"], job{label: "Codeberg: " + q, cat: c, query: q, run: func() ([]Item, error) { return searchCodeberg(q, since) }})
			}
		}
		for _, q := range c.WebQuery {
			q := strings.TrimSpace(q)
			if q == "" {
				continue
			}
			if s.UseBing {
				groups["bing"] = append(groups["bing"], job{label: "Bing: " + q, cat: c, query: q, run: func() ([]Item, error) { return searchBing(q, days) }, web: true})
			}
			if s.UseDDG {
				groups["ddg"] = append(groups["ddg"], job{label: "DuckDuckGo: " + q, cat: c, query: q, run: func() ([]Item, error) { return searchDDG(q, days) }, web: true})
			}
		}
	}
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	mu.Lock()
	status.Total = total
	mu.Unlock()
	addLog("Scansione avviata: %d ricerche, finestra %d giorni (dal %s)", total, days, sinceS)

	t0 := time.Now()
	var wg sync.WaitGroup
	for name, jobs := range groups {
		wg.Add(1)
		go func(name string, jobs []job) {
			defer wg.Done()
			blocked := false
			for _, j := range jobs {
				mu.Lock()
				status.Current = j.label
				mu.Unlock()
				if blocked {
					mu.Lock()
					status.Done++
					mu.Unlock()
					continue
				}
				items, err := j.run()
				if err != nil {
					addLog("⚠ %s → %v", j.label, err)
					if strings.Contains(err.Error(), "limite") {
						if name == "github" && s.GitHubToken == "" {
							addLog("  GitHub ha limitato le richieste: attendo 60 s (un token nelle Impostazioni evita il problema)")
							time.Sleep(60 * time.Second)
							items, err = j.run()
							if err != nil {
								blocked = true
								addLog("  GitHub sospeso per questa scansione")
							}
						} else {
							blocked = true
							addLog("  sorgente %s sospesa per questa scansione", name)
						}
					}
				}
				merge(items, j, s, since)
				mu.Lock()
				status.Done++
				mu.Unlock()
				if name != "github" {
					time.Sleep(1500 * time.Millisecond)
				}
			}
		}(name, jobs)
	}
	wg.Wait()

	mu.Lock()
	db.LastScan = time.Now()
	status.LastScan = db.LastScan
	status.Running = false
	status.Current = ""
	n := status.NewFound
	saveDB()
	mu.Unlock()
	addLog("Scansione completata in %s: %d novità", time.Since(t0).Round(time.Second), n)
}

func merge(items []Item, j job, s Settings, since time.Time) {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now()
	for _, it := range items {
		if it.URL == "" {
			continue
		}
		text := it.Title + " " + it.Description + " " + it.URL
		if hasExcluded(text, s.ExcludeWords) {
			continue
		}
		if !containsAny(text, j.cat.MustAnyOf) {
			continue
		}
		id := normURL(it.URL)
		if old, ok := db.Items[id]; ok {
			old.LastSeen = now
			if it.Stars > old.Stars {
				old.Stars = it.Stars
			}
			if it.UpdatedAt != "" && it.UpdatedAt != old.UpdatedAt {
				old.UpdatedAt = it.UpdatedAt
			}
			if old.Description == "" {
				old.Description = it.Description
			}
			continue
		}
		it.ID = id
		it.Category = j.cat.ID
		it.Query = j.query
		it.FirstSeen = now
		it.LastSeen = now
		it.New = true
		x := it
		db.Items[id] = &x
		status.NewFound++
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func handlers() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		b, _ := uiFS.ReadFile("ui.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		lastPing, gotPing = time.Now(), true
		mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
	})
	// (Claude, 29/12/2026) Connessione tenuta aperta dalla pagina. I browser rallentano i timer delle
	// finestre ridotte a icona (un giro al minuto), quindi con il solo ping ogni 15 s il programma
	// si chiudeva da solo dopo qualche minuto e la scansione periodica non partiva.
	mux.HandleFunc("/api/live", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "non supportato", 500)
			return
		}
		mu.Lock()
		livePages++
		lastPing, gotPing = time.Now(), true
		mu.Unlock()
		defer func() {
			mu.Lock()
			livePages--
			lastPing = time.Now()
			mu.Unlock()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, ": ok\n\n")
		fl.Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		writeJSON(w, status)
	})
	mux.HandleFunc("/api/items", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		// (Claude) copie, non puntatori: durante una scansione i dati cambiano mentre si scrive la risposta
		out := make([]Item, 0, len(db.Items))
		for _, it := range db.Items {
			out = append(out, *it)
		}
		mu.Unlock()
		sort.Slice(out, func(i, j int) bool { return out[i].FirstSeen.After(out[j].FirstSeen) })
		writeJSON(w, out)
	})
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var s Settings
			if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			mu.Lock()
			settings = s
			saveSettings()
			mu.Unlock()
		}
		mu.Lock()
		defer mu.Unlock()
		writeJSON(w, settings)
	})
	mux.HandleFunc("/api/settings/reset", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tok := settings.GitHubToken
		settings = defaultSettings()
		settings.GitHubToken = tok
		saveSettings()
		s := settings
		mu.Unlock()
		writeJSON(w, s)
	})
	mux.HandleFunc("/api/scan", func(w http.ResponseWriter, r *http.Request) {
		go runScan()
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/mark", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action string   `json:"action"`
			IDs    []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		mu.Lock()
		apply := func(it *Item) {
			switch req.Action {
			case "seen", "seenall":
				it.New = false
			case "ignore":
				it.Ignored, it.New = true, false
			case "unignore":
				it.Ignored = false
			case "fav":
				it.Favorite = true
			case "unfav":
				it.Favorite = false
			}
		}
		if req.Action == "seenall" && len(req.IDs) == 0 {
			for _, it := range db.Items {
				apply(it)
			}
		} else {
			for _, id := range req.IDs {
				if it, ok := db.Items[id]; ok {
					apply(it)
				}
			}
		}
		saveDB()
		mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/clear", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keep := map[string]*Item{}
		for k, it := range db.Items {
			if it.Favorite || it.Ignored {
				keep[k] = it
			}
		}
		db.Items = keep
		saveDB()
		mu.Unlock()
		addLog("Archivio azzerato (conservati preferiti e ignorati)")
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/export.csv", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="ham-radar.csv"`)
		w.Write([]byte{0xEF, 0xBB, 0xBF})
		c := csv.NewWriter(w)
		c.Comma = ';'
		c.Write([]string{"Categoria", "Fonte", "Titolo", "URL", "Descrizione", "Stelle", "Linguaggio", "Licenza", "Creato", "Aggiornato", "Trovato il", "Nuovo", "Preferito"})
		mu.Lock()
		for _, it := range db.Items {
			if it.Ignored {
				continue
			}
			c.Write([]string{it.Category, it.Source, it.Title, it.URL, it.Description, fmt.Sprint(it.Stars), it.Language, it.License,
				it.CreatedAt, it.UpdatedAt, it.FirstSeen.Format("2006-01-02 15:04"), fmt.Sprint(it.New), fmt.Sprint(it.Favorite)})
		}
		mu.Unlock()
		c.Flush()
	})
	mux.HandleFunc("/api/open", func(w http.ResponseWriter, r *http.Request) {
		u := r.URL.Query().Get("u")
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			openInBrowser(u)
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/datadir", func(w http.ResponseWriter, r *http.Request) {
		openFolder(dataDir)
		writeJSON(w, map[string]string{"dir": dataDir})
	})
	mux.HandleFunc("/api/quit", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); shutdown() }()
	})
	return mux
}

func shutdown() {
	mu.Lock()
	saveDB()
	mu.Unlock()
	os.Exit(0)
}

// localOnly (Claude, 29/12/2026): risponde solo alla pagina del programma. Senza questo controllo
// un sito qualsiasi aperto nel browser poteva mandare comandi (chiudi, azzera archivio) e,
// con un trucco sul DNS, leggere il token GitHub.
func localOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "127.0.0.1" && host != "localhost") {
			http.Error(w, "accesso negato", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			site := r.Header.Get("Sec-Fetch-Site")
			origin := r.Header.Get("Origin")
			if (site != "" && site != "same-origin" && site != "none") || (origin != "" && origin != "http://"+r.Host) {
				http.Error(w, "accesso negato", http.StatusForbidden)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

// alreadyRunning dice se sulla porta risponde un altro HAM-RADAR e non un programma diverso.
func alreadyRunning(base string) bool {
	c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}} // senza proxy
	resp, err := c.Get(base + "api/status")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var st Status
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&st) == nil && st.Version != ""
}

func shouldQuit() bool {
	return gotPing && livePages == 0 && time.Since(lastPing) > 45*time.Second && !status.Running
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "--versione") {
		fmt.Println(appName, appVersion)
		return
	}
	if detachFromBundle() {
		return
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		if alreadyRunning(baseURL) {
			setDataDir()
			openAppWindow(baseURL)
			return
		}
		// (Claude) porta occupata da un altro programma: se ne usa una libera
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			fmt.Fprintln(os.Stderr, appName+":", err)
			os.Exit(1)
		}
		baseURL = "http://" + ln.Addr().String() + "/"
	}
	initDataDir()
	loadAll()
	addLog("%s %s avviato — dati in %s", appName, appVersion, dataDir)
	srv := &http.Server{Handler: localOnly(handlers())}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println(err)
		}
	}()
	fmt.Println(appName, appVersion, "→", baseURL)
	stop := make(chan os.Signal, 1)
	notifyStop(stop)
	go func() { <-stop; shutdown() }()
	openAppWindow(baseURL)

	go func() {
		mu.Lock()
		auto := settings.AutoScanStart
		mu.Unlock()
		if auto {
			time.Sleep(2 * time.Second)
			runScan()
		}
		for {
			time.Sleep(time.Minute)
			mu.Lock()
			h := settings.AutoScanHours
			last := db.LastScan
			mu.Unlock()
			if h > 0 && time.Since(last) > time.Duration(h)*time.Hour {
				runScan()
			}
		}
	}()
	for {
		time.Sleep(5 * time.Second)
		mu.Lock()
		quit := shouldQuit()
		mu.Unlock()
		if quit {
			shutdown()
		}
	}
}
