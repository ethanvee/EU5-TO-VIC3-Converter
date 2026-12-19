// EU5ToVic3Launcher: a small window for the EU5 to Victoria 3 converter.
//
// On Windows it is a native Win32 window (native_windows.go). When that window
// cannot be created, when the launcher is started with -web, and on other
// systems, it serves a local page (127.0.0.1 only, with a random token) and
// shows it in an Edge/Chrome app window instead (web.go, ui.html). Settings
// are stored in the converter's configuration.txt (backend.go).
//
// Usage: EU5ToVic3Launcher.exe [-web] [-dir <folder of the launcher>]
package main

import (
	"os"
	"runtime"
)

func init() {
	// Win32 windows belong to the thread that created them: keep the UI on
	// the main thread.
	runtime.LockOSThread()
}

func main() {
	if len(os.Args) == 4 && os.Args[1] == "-meta" {
		metaMain(os.Args[2], os.Args[3]) // child process: read one save's details
		return
	}
	useWeb, dir := parseArgs(os.Args[1:])
	setupPaths(dir)
	if os.Getenv("EU5TOVIC3_LAUNCHER_WEB") != "" || os.Getenv("EU5TOVIC3_LAUNCHER_PRINT") != "" {
		useWeb = true
	}
	go detailsWorker()
	if !useWeb {
		err := runNative()
		if err == nil {
			return
		}
		llog("No native window (%v); using the web page.", err)
	}
	runWeb()
}

// parseArgs reads "-web" and "-dir <folder>" (also --web, -dir=<folder>).
func parseArgs(args []string) (useWeb bool, dir string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) > 2 && a[:2] == "--" {
			a = a[1:]
		}
		switch {
		case a == "-web":
			useWeb = true
		case a == "-dir" && i+1 < len(args):
			dir = args[i+1]
			i++
		case len(a) > 5 && a[:5] == "-dir=":
			dir = a[5:]
		}
	}
	return
}
