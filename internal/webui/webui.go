package webui

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/Peritius/Nimbus/internal/config"
)

const stubHTML = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Nimbus</title>
<style>
body{font-family:system-ui,-apple-system,sans-serif;background:#1c1c1e;color:#eee;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.box{text-align:center;max-width:400px;padding:24px}
h1{font-size:22px;margin-bottom:12px}
p{font-size:15px;color:#aaa;line-height:1.5}
</style>
</head>
<body>
<div class="box">
<h1>Nimbus</h1>
<p>Будь ласка, встановіть нативний пакет <b>nimbus-gtk</b> або <b>nimbus-qt</b> для повноцінного інтерфейсу.</p>
<p>Please install the native <b>nimbus-gtk</b> or <b>nimbus-qt</b> package for the user interface.</p>
</div>
</body>
</html>`

func openBrowser(url string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("open", url).Start()
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		exec.Command("xdg-open", url).Start()
	}
}

func serveStub() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	addr := l.Addr().String()
	openBrowser("http://" + addr + "/")

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(stubHTML))
	})
	go http.Serve(l, mux)
}

// ShowSettings opens a stub page explaining that native UI packages are required.
func ShowSettings(cfg *config.Config) *config.Config {
	serveStub()
	return nil
}

// ShowAbout opens the stub page.
func ShowAbout(theme string) {
	serveStub()
}

// ShowForecast opens the stub page.
func ShowForecast(lat, lon float64, units, lang, theme, windUnit string) {
	serveStub()
}

// ShowError opens a page carrying a failure message.
func ShowError(title, message string) {
	tmpDir, err := os.MkdirTemp("", "nimbus-error-*")
	if err != nil {
		return
	}
	tmpFile := filepath.Join(tmpDir, "error.html")
	html := fmt.Sprintf(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>%s</title></head><body style="font-family:sans-serif;background:#1c1c1e;color:#eee;display:flex;align-items:center;justify-content:center;height:100vh;margin:0"><div style="text-align:center;padding:20px"><h2>%s</h2><p>%s</p></div></body></html>`, title, title, message)
	if err := os.WriteFile(tmpFile, []byte(html), 0644); err != nil {
		return
	}
	openBrowser("file://" + tmpFile)
}
