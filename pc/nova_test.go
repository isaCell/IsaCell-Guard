package main

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFlow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("el teléfono simulado necesita Linux o macOS")
	}
	dir := t.TempDir()
	adb, _ := filepath.Abs("testdata/fakeadb.py")
	t.Setenv("NOVA_ADB", adb)
	t.Setenv("FAKE_STATE", filepath.Join(dir, "state.json"))
	s := &server{token: "secreto", dir: dir}
	h := httptest.NewServer(s.routes())
	defer h.Close()
	s.host = strings.TrimPrefix(h.URL, "http://")

	call := func(path, token, body string) (int, map[string]any) {
		method := "POST"
		if path == "/api/state" {
			method = "GET"
		}
		r, _ := http.NewRequest(method, h.URL+path, strings.NewReader(body))
		r.Header.Set("X-Token", token)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		m := map[string]any{}
		json.Unmarshal(raw, &m)
		return res.StatusCode, m
	}
	if code, _ := call("/api/state", "malo", ""); code != 403 {
		t.Fatal("sin la clave debe negar", code)
	}
	r, _ := http.NewRequest("GET", h.URL+"/api/state", nil)
	r.Host = "atacante.example"
	r.Header.Set("X-Token", "secreto")
	if res, _ := http.DefaultClient.Do(r); res.StatusCode != 403 {
		t.Fatal("otro nombre de host debe negarse")
	}

	p := Phone{Adb: adb, Serial: "FAKE123"}
	scan, err := p.scan([]byte("jar"))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]*App{}
	for _, a := range scan.Apps {
		by[a.Pkg] = a
	}
	for pkg, want := range map[string]int{"com.super.cleaner.launcher": levelHigh, "com.flash.light.pro": levelHigh, "com.whatsapp": levelOK,
		"com.juego.frutas": levelAds, "android": levelOK, "com.marca.tienda": levelAds, "com.google.android.apps.nexuslauncher": levelOK} {
		if by[pkg].Level != want {
			t.Error(pkg, "nivel", by[pkg].Level, "esperaba", want, by[pkg].Reasons)
		}
	}
	if !scan.Names || !by["com.flash.light.pro"].Admin || !by["com.flash.light.pro"].Access || !by["com.google.android.inputmethod.latin"].Protected {
		t.Error("datos incompletos")
	}

	act := func(action string, pkgs ...string) []any {
		b, _ := json.Marshal(request{Serial: "FAKE123", Action: action, Pkgs: pkgs, Backup: true})
		code, m := call("/api/action", "secreto", string(b))
		if code != 200 {
			t.Fatal(code, m)
		}
		return m["results"].([]any)
	}
	ok := func(x any) bool { return x.(map[string]any)["ok"].(bool) }
	res := act("uninstall", "com.super.cleaner.launcher", "com.android.settings", "com.google.android.inputmethod.latin", "com.flash.light.pro", "x; reboot")
	for i, want := range []bool{true, false, false, false, false} {
		if ok(res[i]) != want {
			t.Error("desinstalar", i, res[i])
		}
	}
	state, _ := os.ReadFile(os.Getenv("FAKE_STATE"))
	if !strings.Contains(string(state), `"home": "com.google.android.apps.nexuslauncher/.NexusLauncherActivity"`) {
		t.Error("debió devolver la pantalla de inicio al lanzador de fábrica")
	}
	copies, _ := filepath.Glob(filepath.Join(dir, "Respaldos", "com.super.cleaner.launcher_*.apks"))
	if len(copies) != 1 {
		t.Fatal("falta el respaldo", copies)
	}
	z, err := zip.OpenReader(copies[0])
	if err != nil || len(z.File) != 2 {
		t.Fatal("respaldo malo", err)
	}
	z.Close()
	if err := p.install(copies[0]); err != nil {
		t.Error("instalar respaldo", err)
	}
	if !ok(act("uninstall", "com.marca.tienda")[0]) || !ok(act("restore", "com.marca.tienda")[0]) {
		t.Error("quitar y restaurar app de fábrica")
	}
	if !ok(act("disable", "com.juego.frutas")[0]) || !ok(act("noaccess", "com.flash.light.pro")[0]) {
		t.Error("desactivar o quitar accesibilidad")
	}
	code, m := call("/api/tool", "secreto", `{"serial":"FAKE123","action":"onscreen"}`)
	if code != 200 || m["front"] != "com.super.cleaner.launcher" || len(m["floating"].([]any)) != 1 {
		t.Error("en pantalla", m)
	}
	if code, _ := call("/api/tool", "secreto", `{"serial":"FAKE123","action":"sethome","arg":"a/b;reboot"}`); code != 400 {
		t.Error("componente no válido aceptado")
	}
}
