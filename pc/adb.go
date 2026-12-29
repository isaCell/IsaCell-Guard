package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var (
	pkgName   = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)
	component = regexp.MustCompile(`^[A-Za-z0-9_.]+/[A-Za-z0-9_.$]+$`)
	serialRe  = regexp.MustCompile(`^[A-Za-z0-9._:\-]+$`)
)

// Phone runs commands on one connected device.
type Phone struct {
	Adb    string
	Serial string
}

func (p Phone) run(timeout time.Duration, args ...string) (string, error) {
	if p.Serial != "" {
		args = append([]string{"-s", p.Serial}, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.Adb, args...)
	hide(cmd)
	out, err := cmd.CombinedOutput()
	text := strings.ReplaceAll(string(out), "\r\n", "\n")
	if ctx.Err() != nil {
		return text, errors.New("el teléfono tardó demasiado en responder")
	}
	if err != nil {
		return text, fmt.Errorf("%s", firstLine(text, err.Error()))
	}
	return text, nil
}

// shell runs a command on the phone. The phone's shell reads the joined line, so every word is quoted.
func (p Phone) shell(words ...string) (string, error) {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return p.run(60*time.Second, "shell", strings.Join(quoted, " "))
}

// out is shell for information that may be missing on some Android versions.
func (p Phone) out(words ...string) string {
	s, err := p.shell(words...)
	if err != nil {
		return ""
	}
	return s
}

func firstLine(s, other string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return other
}

func lines(s string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		out = append(out, strings.TrimRight(sc.Text(), "\r"))
	}
	return out
}

// findAdb looks next to the program, then in the usual places.
func findAdb() string {
	if v := os.Getenv("NOVA_ADB"); v != "" {
		return v
	}
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	var places []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		places = append(places, filepath.Join(dir, name), filepath.Join(dir, "platform-tools", name))
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		places = append(places, filepath.Join(v, "Android", "Sdk", "platform-tools", name))
	}
	places = append(places, `C:\platform-tools\adb.exe`, `C:\adb\adb.exe`)
	for _, f := range places {
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			return f
		}
	}
	if f, err := exec.LookPath(name); err == nil && filepath.IsAbs(f) {
		return f
	}
	return ""
}

// Device is one line of "adb devices -l".
type Device struct {
	Serial string `json:"serial"`
	State  string `json:"state"`
	Model  string `json:"model"`
}

func parseDevices(s string) []Device {
	list := []Device{}
	for _, l := range lines(s) {
		f := strings.Fields(l)
		if len(f) < 2 || strings.HasPrefix(l, "List of") || strings.HasPrefix(l, "*") || !serialRe.MatchString(f[0]) {
			continue
		}
		d := Device{Serial: f[0], State: f[1]}
		for _, w := range f[2:] {
			if strings.HasPrefix(w, "model:") {
				d.Model = strings.ReplaceAll(w[6:], "_", " ")
			}
		}
		list = append(list, d)
	}
	return list
}

// parsePackages reads "pm list packages -i": package:name  installer=store
func parsePackages(s string) map[string]string {
	m := map[string]string{}
	for _, l := range lines(s) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), "package:")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 || !pkgName.MatchString(f[0]) {
			continue
		}
		installer := ""
		for _, w := range f[1:] {
			if v, ok := strings.CutPrefix(w, "installer="); ok && v != "null" {
				installer = v
			}
		}
		m[f[0]] = installer
	}
	return m
}

// parseComponents reads the "package/Activity" lines of query-activities and resolve-activity.
func parseComponents(s string) []string {
	var out []string
	for _, l := range lines(s) {
		if l = strings.TrimSpace(l); component.MatchString(l) {
			out = append(out, l)
		}
	}
	return out
}

func pkgOf(c string) string { p, _, _ := strings.Cut(c, "/"); return p }

func packageSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, l := range lines(s) {
		l = strings.TrimPrefix(strings.TrimSpace(l), "package:")
		if pkgName.MatchString(l) && (strings.Contains(l, ".") || l == "android") {
			m[l] = true
		}
	}
	return m
}

// colonSet reads a setting such as enabled_accessibility_services: pkg/Class:pkg2/Class
func colonSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, part := range strings.Split(strings.TrimSpace(s), ":") {
		if p := pkgOf(part); strings.Contains(part, "/") && pkgName.MatchString(p) {
			m[p] = true
		}
	}
	return m
}

var adminLine = regexp.MustCompile(`^\s+([A-Za-z0-9_.]+)/[A-Za-z0-9_.$]+:`)

func parseAdmins(s string) map[string]bool {
	m := map[string]bool{}
	inside := false
	for _, l := range lines(s) {
		if strings.Contains(l, "Enabled Device Admins") {
			inside = true
			continue
		}
		if inside {
			if x := adminLine.FindStringSubmatch(l); x != nil {
				m[x[1]] = true
			}
		}
	}
	return m
}

var (
	resumed   = regexp.MustCompile(`(?:topResumedActivity|mResumedActivity|ResumedActivity)[=:].*?\s([A-Za-z0-9_.]+)/`)
	ownerName = regexp.MustCompile(`\bpackage=([A-Za-z0-9_.]+)`)
)

// parseOnScreen returns the app in front and the apps drawing a floating window over it.
func parseOnScreen(activities, windows string) (front string, floating []string) {
	if x := resumed.FindStringSubmatch(activities); x != nil {
		front = x[1]
	}
	seen := map[string]bool{}
	owner, over := "", false
	flush := func() {
		if over && owner != "" && !seen[owner] {
			seen[owner] = true
			floating = append(floating, owner)
		}
		owner, over = "", false
	}
	for _, l := range lines(windows) {
		if strings.HasPrefix(strings.TrimSpace(l), "Window #") {
			flush()
		}
		if x := ownerName.FindStringSubmatch(l); x != nil && owner == "" {
			owner = x[1]
		}
		if strings.Contains(l, "ty=APPLICATION_OVERLAY") || strings.Contains(l, "ty=SYSTEM_ALERT") {
			over = true
		}
	}
	flush()
	return
}

func parseHelper(s string, apps map[string]*App, now time.Time) int {
	n := 0
	for _, l := range lines(s) {
		f := strings.SplitN(l, "\t", 5)
		if len(f) != 5 || apps[f[0]] == nil {
			continue
		}
		a := apps[f[0]]
		a.AdKits, _ = strconv.Atoi(f[1])
		a.Asked = f[2]
		if ms, err := strconv.ParseInt(f[3], 10, 64); err == nil && ms > 0 {
			a.Recent = now.Sub(time.UnixMilli(ms)) < 72*time.Hour
		}
		if f[4] != "" {
			a.Label, a.Named = f[4], true
		}
		n++
	}
	return n
}
