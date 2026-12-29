package main

// Parti che dipendono dal sistema operativo: finestra, browser predefinito, cartella dati.
// (Claude, 29/12/2026) File nuovo: nella 1.0.0 c'erano solo i comandi di Windows.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type browser struct {
	path    string
	profile string // cartella del profilo dedicato
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// findBrowser cerca un browser di famiglia Chromium, che sa aprire una finestra senza barre (--app).
func findBrowser() *browser {
	switch runtime.GOOS {
	case "windows":
		// Edge per primo, con lo stesso profilo della 1.0.0
		for _, b := range [][]string{
			{"edge-profile", "Microsoft", "Edge", "Application", "msedge.exe"},
			{"chrome-profile", "Google", "Chrome", "Application", "chrome.exe"},
			{"brave-profile", "BraveSoftware", "Brave-Browser", "Application", "brave.exe"},
		} {
			for _, k := range []string{"ProgramFiles(x86)", "ProgramFiles", "ProgramW6432", "LOCALAPPDATA"} {
				d := os.Getenv(k)
				if d == "" {
					continue
				}
				if p := filepath.Join(append([]string{d}, b[1:]...)...); exists(p) {
					return &browser{p, filepath.Join(dataDir, b[0])}
				}
			}
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, b := range [][2]string{
			{"Google Chrome", "chrome-profile"},
			{"Microsoft Edge", "edge-profile"},
			{"Brave Browser", "brave-profile"},
			{"Chromium", "chromium-profile"},
			{"Vivaldi", "vivaldi-profile"},
		} {
			for _, d := range []string{"/Applications", filepath.Join(home, "Applications")} {
				if p := filepath.Join(d, b[0]+".app", "Contents", "MacOS", b[0]); exists(p) {
					return &browser{p, filepath.Join(dataDir, b[1])}
				}
			}
		}
	default:
		for _, b := range [][2]string{
			{"google-chrome-stable", "chrome-profile"},
			{"google-chrome", "chrome-profile"},
			{"microsoft-edge-stable", "edge-profile"},
			{"microsoft-edge", "edge-profile"},
			{"chromium", "chromium-profile"},
			{"chromium-browser", "chromium-profile"},
			{"brave-browser", "brave-profile"},
			{"vivaldi-stable", "vivaldi-profile"},
			{"chrome", "chrome-profile"}, // FreeBSD, OpenBSD
		} {
			p, err := exec.LookPath(b[0])
			if err != nil {
				continue
			}
			prof := filepath.Join(dataDir, b[1])
			// Il Chromium in formato snap (Ubuntu) non può scrivere nelle cartelle nascoste:
			// il profilo va dentro la cartella dello snap.
			if strings.HasPrefix(b[0], "chromium") && (strings.HasPrefix(p, "/snap/") || exists("/snap/bin/chromium")) {
				if home, err := os.UserHomeDir(); err == nil {
					prof = filepath.Join(home, "snap", "chromium", "common", "ham-radar-profile")
				}
			}
			return &browser{p, prof}
		}
	}
	return nil
}

func appArgs(b *browser, u string) []string {
	args := []string{"--app=" + u, "--user-data-dir=" + b.profile,
		"--no-first-run", "--no-default-browser-check", "--disable-features=Translate"}
	// (Claude) La misura si passa solo la prima volta: poi la finestra riapre dov'era.
	if !exists(filepath.Join(b.profile, "Local State")) {
		args = append(args, "--window-size=1350,880")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		args = append(args, "--class=ham-radar")
	}
	return args
}

// openAppWindow apre la finestra del programma; se non c'è un browser adatto, o se si chiude
// subito con un errore, usa il browser predefinito.
func openAppWindow(u string) {
	if b := findBrowser(); b != nil {
		cmd := exec.Command(b.path, appArgs(b, u)...)
		if cmd.Start() == nil {
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				if err == nil {
					return
				}
				addLog("Finestra non aperta con %s (%v): uso il browser predefinito", filepath.Base(b.path), err)
			case <-time.After(3 * time.Second):
				return
			}
		}
	}
	openInBrowser(u)
}

func openInBrowser(u string) {
	switch runtime.GOOS {
	case "windows":
		start("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		start("open", u)
	default:
		start("xdg-open", u)
	}
}

func openFolder(dir string) {
	switch runtime.GOOS {
	case "windows":
		start("explorer", dir)
	case "darwin":
		start("open", dir)
	default:
		start("xdg-open", dir)
	}
}

func start(name string, args ...string) {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		addLog("⚠ %s non disponibile: %v", name, err)
		return
	}
	go cmd.Wait()
}
