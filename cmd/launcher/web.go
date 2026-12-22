package main

// The web fallback: a local page (127.0.0.1 only, with a random token) shown
// in an Edge/Chrome app window. Used when the native window cannot be
// created, with -web, and on other systems.

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

//go:embed ui.html
var uiFS embed.FS

var (
	token      string
	lastPing   = time.Now()
	pingMu     sync.Mutex
	pingedOnce bool
	byeAt      time.Time
)

func runWeb() {
	b := make([]byte, 16)
	rand.Read(b)
	token = hex.EncodeToString(b)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal("Cannot start the launcher: " + err.Error())
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", servePage)
	// sent by the page when its window closes (sendBeacon cannot set headers)
	mux.HandleFunc("/api/bye", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == token {
			pingMu.Lock()
			byeAt = time.Now()
			pingMu.Unlock()
			llog("The window says it is closing.")
		}
	})
	api := func(p string, h http.HandlerFunc) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Token") != token {
				llog("Refused %s: wrong token", r.URL.Path)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			ping()
			h(w, r)
		})
	}
	api("/api/state", handleState)
	api("/api/detect", handleDetect)
	api("/api/check", handleCheck)
	api("/api/saves", handleSaves)
	api("/api/eu5mods", handleEU5Mods)
	api("/api/browse", handleBrowse)
	api("/api/save-settings", handleSaveSettings)
	api("/api/convert", handleConvert)
	api("/api/cancel", handleCancel)
	api("/api/log", handleLog)
	api("/api/open", handleOpen)
	api("/api/ping", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]bool{"ok": true}) })

	url := fmt.Sprintf("http://%s/?t=%s", ln.Addr().String(), token)
	llog("Serving the window on %s", ln.Addr().String())
	go watch(openWindow(url))
	if os.Getenv("EU5TOVIC3_LAUNCHER_PRINT") != "" {
		fmt.Println(url)
	}
	http.Serve(ln, mux)
}

func ping() {
	pingMu.Lock()
	lastPing = time.Now()
	pingedOnce = true
	pingMu.Unlock()
}

// watch ends the launcher when its window is gone: the browser it started
// (its own profile, so it is a separate process) exited, or the page said goodbye
// and did not come back. A page that stops pinging (a sleeping or frozen window)
// is only given up after a long time, so the launcher never disappears under an
// open window. A running conversion is always allowed to finish.
func watch(proc *os.Process) {
	started := time.Now()
	exited := make(chan struct{})
	if proc != nil {
		go func() { proc.Wait(); close(exited) }()
	}
	procGone := false
	for {
		time.Sleep(2 * time.Second)
		reason := ""
		select {
		case <-exited:
			if !procGone {
				procGone = true
				if time.Since(started) > 8*time.Second {
					reason = "the browser window was closed"
				} else {
					llog("The browser handed the window to an already running browser; following the page instead.")
				}
			}
		default:
		}
		pingMu.Lock()
		idle := time.Since(lastPing)
		p := pingedOnce
		bye := !byeAt.IsZero() && lastPing.Before(byeAt) && time.Since(byeAt) > 15*time.Second
		pingMu.Unlock()
		switch {
		case reason != "":
		case bye:
			reason = "the window was closed"
		case p && idle > 2*time.Hour:
			reason = "the window has not been heard from for 2 hours"
		case !p && time.Since(started) > 10*time.Minute:
			reason = "the window never connected"
		}
		if reason != "" && !job.isRunning() {
			llog("Stopping: %s.", reason)
			os.Exit(0)
		}
	}
}

func servePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, _ := uiFS.ReadFile("ui.html")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func handleState(w http.ResponseWriter, r *http.Request) {
	s, d := initialSettings()
	for _, o := range allOptions() {
		o.withValue(s[o.Key])
	}
	writeJSON(w, map[string]any{
		"version":        version,
		"settings":       s,
		"columns":        optionColumns,
		"optionHint":     optionHint,
		"detected":       d,
		"converterFound": exists(convExe),
		"converterDir":   convDir,
		"running":        job.isRunning(),
	})
}

func handleCheck(w http.ResponseWriter, r *http.Request) {
	var req struct{ EU5, Vic3, V3Mods string }
	readJSON(r, &req)
	writeJSON(w, checkPaths(req.EU5, req.Vic3, req.V3Mods))
}

func handleDetect(w http.ResponseWriter, r *http.Request) { writeJSON(w, detect()) }

func handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var s map[string]string
	if err := readJSON(r, &s); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if err := storeSettings(clean(s)); err != nil {
		llog("Could not save configuration.txt: %v", err)
		writeJSON(w, map[string]string{"error": "Cannot save configuration.txt: " + err.Error()})
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func handleSaves(w http.ResponseWriter, r *http.Request) {
	if one := r.URL.Query().Get("file"); one != "" {
		writeJSON(w, readSaveInfo(one))
		return
	}
	saves, ok := listSaves(r.URL.Query().Get("dir"))
	writeJSON(w, map[string]any{"saves": saves, "dirExists": ok})
}

func handleEU5Mods(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"mods": listEU5Mods(r.URL.Query().Get("root"))})
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	var req struct{ Kind, Start, Title string }
	readJSON(r, &req)
	p, err := browse(req.Kind, req.Start, req.Title)
	if err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]string{"path": p})
}

func handleOpen(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path string }
	readJSON(r, &req)
	if !exists(req.Path) {
		writeJSON(w, map[string]string{"error": "Not found: " + req.Path})
		return
	}
	if err := openPath(req.Path); err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func handleConvert(w http.ResponseWriter, r *http.Request) {
	var s map[string]string
	if err := readJSON(r, &s); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if err := startConvert(s); err != nil {
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func handleCancel(w http.ResponseWriter, r *http.Request) {
	cancelConvert()
	writeJSON(w, map[string]bool{"ok": true})
}

func handleLog(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	writeJSON(w, job.snapshot(from))
}
