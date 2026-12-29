// IsaCell Guard PC: find and remove adware from an Android phone over USB (ADB).
package main

import (
	"archive/zip"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed ui/index.html
var page []byte

//go:embed ui/helper.jar
var helper []byte

const platformTools = "https://dl.google.com/android/repository/platform-tools-latest-windows.zip"

type server struct {
	token, host, dir string

	mu      sync.Mutex // one thing at a time on the phone
	busy    int
	windows int
	seen    time.Time
	stateMu sync.Mutex
}

type request struct {
	Serial string   `json:"serial"`
	Action string   `json:"action"`
	Pkgs   []string `json:"pkgs"`
	Backup bool     `json:"backup"`
	Arg    string   `json:"arg"`
}

func main() {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	// only this computer can connect, and only with the secret that the window receives
	port := os.Getenv("NOVA_PORT")
	if port == "" {
		port = "0"
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		panic(err)
	}
	s := &server{token: hex.EncodeToString(b), host: l.Addr().String(), dir: dir, seen: time.Now()}
	if t := os.Getenv("NOVA_TOKEN"); t != "" {
		s.token = t
	}
	go s.watch()
	openWindow("http://" + s.host + "/#" + s.token)
	http.Serve(l, s.routes())
}

// watch closes the program once its window has been closed.
func (s *server) watch() {
	for {
		time.Sleep(5 * time.Second)
		s.stateMu.Lock()
		if s.windows > 0 || s.busy > 0 {
			s.seen = time.Now()
		}
		idle := time.Since(s.seen)
		s.stateMu.Unlock()
		if idle > 90*time.Second && os.Getenv("NOVA_TOKEN") == "" {
			os.Exit(0)
		}
	}
}

func (s *server) count(n *int, by int) {
	s.stateMu.Lock()
	*n += by
	s.seen = time.Now()
	s.stateMu.Unlock()
}

func (s *server) valid(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src blob:")
		w.Write(page)
	})
	mux.HandleFunc("GET /api/alive", func(w http.ResponseWriter, r *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok || !s.valid(r.URL.Query().Get("t")) {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": hola\n\n")
		f.Flush()
		s.count(&s.windows, 1)
		defer s.count(&s.windows, -1)
		<-r.Context().Done()
	})
	api := func(path string, h func(http.ResponseWriter, *http.Request) (any, error)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if !s.valid(r.Header.Get("X-Token")) {
				http.Error(w, "no autorizado", http.StatusForbidden)
				return
			}
			s.count(&s.busy, 1)
			defer s.count(&s.busy, -1)
			out, err := h(w, r)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				out = map[string]string{"error": err.Error()}
			}
			if out != nil {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(out)
			}
		})
	}
	api("GET /api/state", s.state)
	api("POST /api/scan", s.withPhone(func(p Phone, _ request) (any, error) { return p.scan(helper) }))
	api("POST /api/action", s.withPhone(s.action))
	api("POST /api/tool", s.withPhone(s.tool))
	api("POST /api/screenshot", s.screenshot)
	api("POST /api/install", s.install)
	api("POST /api/getadb", s.getAdb)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.host { // a web page using another name for this computer is refused
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *server) state(http.ResponseWriter, *http.Request) (any, error) {
	adb := findAdb()
	out := map[string]any{"adb": adb, "devices": []Device{}, "canDownload": runtime.GOOS == "windows"}
	if adb != "" {
		list, err := Phone{Adb: adb}.run(30*time.Second, "devices", "-l")
		if err != nil {
			return nil, err
		}
		out["devices"] = parseDevices(list)
	}
	return out, nil
}

func phone(serial string) (Phone, error) {
	adb := findAdb()
	if adb == "" {
		return Phone{}, errors.New("no encuentro ADB")
	}
	if !serialRe.MatchString(serial) {
		return Phone{}, errors.New("conecta un teléfono")
	}
	return Phone{Adb: adb, Serial: serial}, nil
}

func (s *server) withPhone(h func(Phone, request) (any, error)) func(http.ResponseWriter, *http.Request) (any, error) {
	return func(_ http.ResponseWriter, r *http.Request) (any, error) {
		var q request
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&q); err != nil {
			return nil, errors.New("petición no válida")
		}
		p, err := phone(q.Serial)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return h(p, q)
	}
}

func (s *server) backups() string { return filepath.Join(s.dir, "Respaldos") }

func (s *server) action(p Phone, q request) (any, error) {
	results := []Result{}
	for _, pkg := range q.Pkgs {
		msg, err := p.act(q.Action, pkg, s.backups(), q.Backup)
		if err != nil {
			msg = err.Error()
		}
		results = append(results, Result{pkg, err == nil, msg})
	}
	return map[string]any{"results": results}, nil
}

func (s *server) tool(p Phone, q request) (any, error) {
	say := func(text string, err error) (any, error) {
		if err != nil {
			return nil, err
		}
		return map[string]any{"text": text}, nil
	}
	set := func(key, value string) error { return success(p.shell("settings", "put", "global", key, value)) }
	start := func(action string) error { return success(p.shell("am", "start", "-a", action)) }
	switch q.Action {
	case "onscreen":
		front, floating := parseOnScreen(p.out("dumpsys", "activity", "activities"), p.out("dumpsys", "window", "windows"))
		return map[string]any{"front": front, "floating": floating}, nil
	case "sethome":
		if !component.MatchString(q.Arg) {
			return nil, errors.New("lanzador no válido")
		}
		return say("Pantalla de inicio cambiada", success(p.shell("cmd", "package", "set-home-activity", q.Arg)))
	case "dns_on":
		if err := set("private_dns_specifier", "dns.adguard-dns.com"); err != nil {
			return nil, err
		}
		return say("DNS privado de AdGuard activado: bloquea muchos anuncios de internet", set("private_dns_mode", "hostname"))
	case "dns_off":
		return say("DNS privado en automático", set("private_dns_mode", "opportunistic"))
	case "admins":
		return say("Mira el teléfono", success(p.shell("am", "start", "-n", "com.android.settings/.Settings$DeviceAdminSettingsActivity")))
	case "homesettings":
		return say("Mira el teléfono", start("android.settings.HOME_SETTINGS"))
	case "block_installers":
		n := 0
		for pkg := range packageSet(p.out("cmd", "appops", "query-op", "REQUEST_INSTALL_PACKAGES", "allow")) {
			if !stores[pkg] {
				if _, err := p.act("noinstall", pkg, "", false); err == nil {
					n++
				}
			}
		}
		return say(fmt.Sprintf("Quité el permiso de instalar a %d apps (las tiendas lo conservan)", n), nil)
	case "usb_off":
		return say("Depuración USB apagada; ya puedes desconectar", set("adb_enabled", "0"))
	case "reboot":
		_, err := p.run(30*time.Second, "reboot")
		return say("Reiniciando el teléfono", err)
	}
	return nil, errors.New("herramienta desconocida")
}

func (s *server) screenshot(w http.ResponseWriter, r *http.Request) (any, error) {
	p, err := phone(r.URL.Query().Get("serial"))
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tmp, err := os.CreateTemp("", "novaguard-*.png")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	const remote = "/data/local/tmp/novaguard.png"
	if _, err := p.shell("screencap", "-p", remote); err != nil {
		return nil, err
	}
	defer p.out("rm", "-f", remote)
	if _, err := p.run(time.Minute, "pull", remote, tmp.Name()); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(tmp.Name())
	if err != nil {
		return nil, err
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(data)
	return nil, nil
}

func (s *server) install(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := phone(r.URL.Query().Get("serial"))
	if err != nil {
		return nil, err
	}
	ext := ".apk"
	if strings.HasSuffix(strings.ToLower(r.URL.Query().Get("name")), ".apks") {
		ext = ".apks"
	}
	tmp, err := os.CreateTemp("", "novaguard-*"+ext)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, io.LimitReader(r.Body, 4<<30))
	tmp.Close()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := p.install(tmp.Name()); err != nil {
		return nil, err
	}
	return map[string]string{"text": "Instalada"}, nil
}

// getAdb downloads Google's platform-tools next to the program, when the person asks for it.
func (s *server) getAdb(http.ResponseWriter, *http.Request) (any, error) {
	client := http.Client{Timeout: 5 * time.Minute}
	res, err := client.Get(platformTools)
	if err != nil {
		return nil, fmt.Errorf("no pude descargar: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Google respondió %d", res.StatusCode)
	}
	tmp, err := os.CreateTemp("", "platform-tools-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, io.LimitReader(res.Body, 200<<20))
	if err != nil {
		return nil, err
	}
	if err := unzipInto(tmp, n, s.dir); err != nil {
		return nil, err
	}
	return map[string]string{"text": "ADB instalado junto al programa"}, nil
}

// unzipInto extracts only what stays inside platform-tools/.
func unzipInto(f io.ReaderAt, size int64, dir string) error {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return err
	}
	for _, e := range z.File {
		name := filepath.Clean(filepath.FromSlash(e.Name))
		if e.FileInfo().IsDir() || !filepath.IsLocal(name) || !strings.HasPrefix(name, "platform-tools"+string(filepath.Separator)) {
			continue
		}
		dest := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		in, err := e.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dest)
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, io.LimitReader(in, 100<<20))
		in.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
