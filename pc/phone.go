package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const home = "android.intent.action.MAIN"

// Scan is the result of analysing a phone.
type Scan struct {
	Info      string   `json:"info"`
	Apps      []*App   `json:"apps"`
	Launchers []string `json:"launchers"`
	Current   string   `json:"current"`
	Names     bool     `json:"names"`
}

var critical = map[string]bool{
	"android": true, "com.android.systemui": true, "com.android.settings": true, "com.android.phone": true,
	"com.android.shell": true, "com.android.bluetooth": true, "com.android.nfc": true, "com.android.server.telecom": true,
	"com.google.android.gms": true, "com.google.android.gsf": true, "com.android.vending": true,
	"com.google.android.packageinstaller": true, "com.android.packageinstaller": true,
	"com.google.android.permissioncontroller": true, "com.android.permissioncontroller": true,
	"com.google.android.webview": true, "com.android.webview": true,
}

func (p Phone) launchers() (all []string, current string) {
	all = parseComponents(p.out("cmd", "package", "query-activities", "--brief", "-a", home, "-c", "android.intent.category.HOME"))
	if c := parseComponents(p.out("cmd", "package", "resolve-activity", "--brief", "-a", home, "-c", "android.intent.category.HOME")); len(c) > 0 {
		current = c[len(c)-1]
	}
	return
}

func (p Phone) scan(helper []byte) (*Scan, error) {
	listed, err := p.shell("pm", "list", "packages", "-i", "--user", "0")
	if err != nil {
		return nil, err
	}
	installed := parsePackages(listed)
	if len(installed) == 0 {
		return nil, errors.New("no pude leer la lista de apps")
	}
	s := &Scan{}
	s.Info = strings.TrimSpace(p.out("getprop", "ro.product.manufacturer")) + " " + strings.TrimSpace(p.out("getprop", "ro.product.model")) +
		" · Android " + strings.TrimSpace(p.out("getprop", "ro.build.version.release"))
	system := packageSet(p.out("pm", "list", "packages", "-s", "--user", "0"))
	disabled := packageSet(p.out("pm", "list", "packages", "-d", "--user", "0"))
	everything := packageSet(p.out("pm", "list", "packages", "-u", "--user", "0"))
	launchers, current := p.launchers()
	s.Launchers, s.Current = launchers, current
	icons := map[string]bool{}
	for _, c := range parseComponents(p.out("cmd", "package", "query-activities", "--brief", "-a", home, "-c", "android.intent.category.LAUNCHER")) {
		icons[pkgOf(c)] = true
	}
	isLauncher := map[string]bool{}
	for _, c := range launchers {
		isLauncher[pkgOf(c)] = true
	}
	overlay := packageSet(p.out("cmd", "appops", "query-op", "SYSTEM_ALERT_WINDOW", "allow"))
	installs := packageSet(p.out("cmd", "appops", "query-op", "REQUEST_INSTALL_PACKAGES", "allow"))
	access := colonSet(p.out("settings", "get", "secure", "enabled_accessibility_services"))
	reads := colonSet(p.out("settings", "get", "secure", "enabled_notification_listeners"))
	admins := parseAdmins(p.out("dumpsys", "device_policy"))
	keyboard := pkgOf(strings.TrimSpace(p.out("settings", "get", "secure", "default_input_method")))

	apps := map[string]*App{}
	for pkg, installer := range installed {
		apps[pkg] = &App{Pkg: pkg, Label: pkg, Installer: installer, System: system[pkg], Disabled: disabled[pkg],
			Launcher: isLauncher[pkg], Current: pkg == pkgOf(current), Icon: icons[pkg] || disabled[pkg], Overlay: overlay[pkg],
			Installs: installs[pkg], Access: access[pkg], Admin: admins[pkg], Reads: reads[pkg],
			Protected: critical[pkg] || pkg == keyboard || strings.HasPrefix(pkg, "com.android.providers.")}
	}
	// names and advertising libraries, asked to the phone itself without installing anything
	if len(helper) > 0 {
		tmp := filepath.Join(os.TempDir(), fmt.Sprintf("novaguard-%d.jar", os.Getpid()))
		if os.WriteFile(tmp, helper, 0o600) == nil {
			defer os.Remove(tmp)
			const remote = "/data/local/tmp/novaguard.jar"
			if _, err := p.run(time.Minute, "push", tmp, remote); err == nil {
				out, _ := p.run(4*time.Minute, "shell", "CLASSPATH="+remote+" app_process /system/bin com.isacell.helper.Labels")
				s.Names = parseHelper(out, apps, time.Now()) > 0
				p.out("rm", "-f", remote)
			}
		}
	}
	for _, a := range apps {
		judge(a)
		s.Apps = append(s.Apps, a)
	}
	for pkg := range everything { // removed for this user but still in the phone: can be brought back
		if _, ok := installed[pkg]; !ok {
			s.Apps = append(s.Apps, &App{Pkg: pkg, Label: pkg, Removed: true, Reasons: []string{"Eliminada para este usuario"}})
		}
	}
	sort.Slice(s.Apps, func(i, j int) bool {
		a, b := s.Apps[i], s.Apps[j]
		if a.Level != b.Level {
			return a.Level > b.Level
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return strings.ToLower(a.Label) < strings.ToLower(b.Label)
	})
	return s, nil
}

// Result tells what happened with one app.
type Result struct {
	Pkg string `json:"pkg"`
	OK  bool   `json:"ok"`
	Msg string `json:"msg"`
}

func success(out string, err error) error {
	if err != nil {
		return err
	}
	if strings.Contains(out, "Failure") || strings.Contains(out, "Error:") || strings.Contains(out, "Exception") {
		return errors.New(firstLine(out, "falló"))
	}
	return nil
}

// protect refuses to remove what would leave the phone unusable.
func (p Phone) protect(pkg string) error {
	if critical[pkg] || strings.HasPrefix(pkg, "com.android.providers.") {
		return errors.New("es parte esencial de Android; no la toco")
	}
	if pkg == pkgOf(strings.TrimSpace(p.out("settings", "get", "secure", "default_input_method"))) {
		return errors.New("es el teclado en uso; cambia de teclado primero")
	}
	return nil
}

// leaveHome moves the home screen elsewhere before its app is removed.
func (p Phone) leaveHome(pkg string) error {
	all, current := p.launchers()
	isHome := false
	other := ""
	system := packageSet(p.out("pm", "list", "packages", "-s", "--user", "0"))
	for _, c := range all {
		switch {
		case pkgOf(c) == pkg:
			isHome = true
		case system[pkgOf(c)] && !strings.Contains(c, "FallbackHome"):
			other = c
		}
	}
	if !isHome {
		return nil
	}
	if other == "" {
		if pkgOf(current) == pkg || len(all) < 2 {
			return errors.New("es la única pantalla de inicio disponible; no la quito")
		}
		return nil
	}
	if pkgOf(current) == pkg {
		p.out("cmd", "package", "set-home-activity", other)
	}
	return nil
}

func (p Phone) act(action, pkg, backupDir string, backupFirst bool) (msg string, err error) {
	if !pkgName.MatchString(pkg) {
		return "", errors.New("nombre de paquete no válido")
	}
	appop := func(op, mode string) error { return success(p.shell("cmd", "appops", "set", pkg, op, mode)) }
	switch action {
	case "uninstall", "disable":
		if err = p.protect(pkg); err != nil {
			return
		}
		if err = p.leaveHome(pkg); err != nil {
			return
		}
		p.out("am", "force-stop", pkg)
		if action == "disable" {
			return "Desactivada (se puede activar de nuevo)", success(p.shell("pm", "disable-user", "--user", "0", pkg))
		}
		note := ""
		system := packageSet(p.out("pm", "list", "packages", "-s", "--user", "0"))[pkg]
		if backupFirst && !system {
			if _, err = p.backup(pkg, backupDir); err != nil {
				return "", fmt.Errorf("no la quité porque falló el respaldo: %w", err)
			}
			note = " (con respaldo)"
		}
		var out string
		if system {
			out, err = p.shell("pm", "uninstall", "--user", "0", pkg)
		} else {
			out, err = p.shell("pm", "uninstall", pkg)
		}
		if strings.Contains(out, "DEVICE_POLICY") {
			return "", errors.New("es administrador del dispositivo: quítale ese permiso en el teléfono (Herramientas → Administradores) y repite")
		}
		if err = success(out, err); err != nil {
			return
		}
		if system {
			return "Quitada para este usuario (se puede restaurar)", nil
		}
		return "Desinstalada" + note, nil
	case "enable":
		return "Activada", success(p.shell("pm", "enable", pkg))
	case "restore":
		return "Restaurada", success(p.shell("cmd", "package", "install-existing", pkg))
	case "stop":
		return "Detenida", success(p.shell("am", "force-stop", pkg))
	case "mute":
		return "Notificaciones bloqueadas", appop("POST_NOTIFICATION", "ignore")
	case "unmute":
		return "Notificaciones permitidas", appop("POST_NOTIFICATION", "allow")
	case "nooverlay":
		return "Ya no puede salir encima de otras", appop("SYSTEM_ALERT_WINDOW", "deny")
	case "noinstall":
		return "Ya no puede instalar apps", appop("REQUEST_INSTALL_PACKAGES", "deny")
	case "noaccess":
		current := strings.TrimSpace(p.out("settings", "get", "secure", "enabled_accessibility_services"))
		var keep []string
		for _, part := range strings.Split(current, ":") {
			if part != "" && part != "null" && pkgOf(part) != pkg {
				keep = append(keep, part)
			}
		}
		if len(keep) == 0 {
			return "Accesibilidad retirada", success(p.shell("settings", "delete", "secure", "enabled_accessibility_services"))
		}
		return "Accesibilidad retirada", success(p.shell("settings", "put", "secure", "enabled_accessibility_services", strings.Join(keep, ":")))
	case "backup":
		file, err := p.backup(pkg, backupDir)
		return "Guardada en " + file, err
	}
	return "", errors.New("acción desconocida")
}

// backup copies the APK files of an app to the computer, as .apk or .apks (readable by IsaCell APK Extractor).
func (p Phone) backup(pkg, dir string) (string, error) {
	out, err := p.shell("pm", "path", pkg)
	if err != nil {
		return "", err
	}
	var remote []string
	for _, l := range lines(out) {
		if f, ok := strings.CutPrefix(strings.TrimSpace(l), "package:"); ok && strings.HasSuffix(f, ".apk") {
			remote = append(remote, f)
		}
	}
	if len(remote) == 0 {
		return "", errors.New("no encontré sus archivos")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, ".copiando-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	var local []string
	for _, r := range remote {
		name := path.Base(r)
		if name == "." || name == ".." || strings.ContainsAny(name, `\/:`) {
			return "", errors.New("nombre de archivo extraño en el teléfono")
		}
		f := filepath.Join(tmp, name)
		if _, err := p.run(10*time.Minute, "pull", r, f); err != nil {
			return "", err
		}
		local = append(local, f)
	}
	stamp := time.Now().Format("20060102-150405")
	if len(local) == 1 {
		dest := filepath.Join(dir, pkg+"_"+stamp+".apk")
		return dest, os.Rename(local[0], dest)
	}
	dest := filepath.Join(dir, pkg+"_"+stamp+".apks")
	if err := bundle(dest, local); err != nil {
		os.Remove(dest)
		return "", err
	}
	return dest, nil
}

func bundle(dest string, files []string) (err error) {
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	z := zip.NewWriter(out)
	defer func() {
		if e := z.Close(); err == nil {
			err = e
		}
		if e := out.Close(); err == nil {
			err = e
		}
	}()
	for _, f := range files {
		w, err := z.CreateHeader(&zip.FileHeader{Name: filepath.Base(f), Method: zip.Store})
		if err != nil {
			return err
		}
		in, err := os.Open(f)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, in)
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// install sends a .apk or .apks file from the computer to the phone.
func (p Phone) install(file string) error {
	if strings.HasSuffix(strings.ToLower(file), ".apk") {
		return success(p.run(10*time.Minute, "install", "-r", file))
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		return errors.New("el archivo .apks está dañado")
	}
	defer z.Close()
	tmp, err := os.MkdirTemp("", "novaguard-apks-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	args := []string{"install-multiple", "-r"}
	for i, e := range z.File {
		if !strings.HasSuffix(strings.ToLower(e.Name), ".apk") {
			continue
		}
		in, err := e.Open()
		if err != nil {
			return err
		}
		name := filepath.Join(tmp, fmt.Sprintf("%d.apk", i)) // never a name taken from inside the file
		out, err := os.Create(name)
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, io.LimitReader(in, 2<<30))
		in.Close()
		out.Close()
		if err != nil {
			return err
		}
		args = append(args, name)
	}
	if len(args) == 2 {
		return errors.New("no hay ningún APK dentro")
	}
	return success(p.run(10*time.Minute, args...))
}
