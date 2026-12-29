package main

import (
	"fmt"
	"regexp"
	"strings"
)

// Levels of suspicion.
const (
	levelOK = iota
	levelAds
	levelReview
	levelHigh
)

// App is one package of the phone with what is known about it.
type App struct {
	Pkg       string   `json:"pkg"`
	Label     string   `json:"label"`
	Installer string   `json:"installer"`
	System    bool     `json:"system"`
	Disabled  bool     `json:"disabled"`
	Removed   bool     `json:"removed"`
	Launcher  bool     `json:"launcher"`
	Current   bool     `json:"current"`
	Icon      bool     `json:"icon"`
	Overlay   bool     `json:"overlay"`
	Installs  bool     `json:"installs"`
	Access    bool     `json:"access"`
	Admin     bool     `json:"admin"`
	Reads     bool     `json:"reads"`
	Protected bool     `json:"protected"`
	Named     bool     `json:"-"`
	AdKits    int      `json:"ads"`
	Asked     string   `json:"-"`
	Recent    bool     `json:"recent"`
	Level     int      `json:"level"`
	Score     int      `json:"score"`
	Reasons   []string `json:"reasons"`
}

var stores = map[string]bool{
	"com.android.vending": true, "com.sec.android.app.samsungapps": true, "com.xiaomi.mipicks": true,
	"com.xiaomi.market": true, "com.huawei.appmarket": true, "com.hihonor.appmarket": true, "com.heytap.market": true,
	"com.oppo.market": true, "com.vivo.appstore": true, "com.transsnet.store": true, "com.amazon.venezia": true,
	"org.fdroid.fdroid": true,
}

var junkName = regexp.MustCompile(`clean|boost|limpi|flashlight|linterna|launcher|wallpaper|battery|bater|antivirus|optimiz|cooler`)

func judge(a *App) {
	a.Score, a.Level, a.Reasons = 0, levelOK, []string{}
	add := func(points int, why string) { a.Score += points; a.Reasons = append(a.Reasons, why) }
	if a.Removed {
		return
	}
	ads := a.AdKits > 0
	if a.System {
		if strings.HasPrefix(a.Pkg, "com.google.") || strings.HasPrefix(a.Pkg, "com.android.") || a.Pkg == "android" || !ads {
			return
		}
		add(10, "App de fábrica con publicidad")
		a.Level = levelAds
		if a.Overlay {
			add(25, "Puede mostrarse encima de otras apps")
			a.Level = levelReview
		}
		return
	}
	if a.Current {
		add(35, "Es la pantalla de inicio actual")
	} else if a.Launcher {
		add(15, "Puede ponerse como pantalla de inicio")
	}
	if a.Current && ads {
		add(25, "El lanzador tiene publicidad")
	}
	if ads {
		points := 10
		if a.AdKits >= 3 {
			points = 20
		}
		add(points, fmt.Sprintf("Sistemas de anuncios: %d", a.AdKits))
	}
	if a.Overlay {
		add(25, "Puede mostrarse encima de otras apps")
	} else if strings.Contains(a.Asked, "o") {
		add(10, "Pide mostrarse encima de otras apps")
	}
	if a.Access {
		add(25, "Tiene Accesibilidad activada")
	}
	if a.Admin {
		add(25, "Es administrador del dispositivo")
	}
	if a.Reads {
		add(10, "Lee las notificaciones")
	}
	if !a.Icon && !a.Launcher {
		add(25, "Oculta: no tiene icono")
	}
	if a.Installs || strings.Contains(a.Asked, "i") {
		if ads {
			add(25, "Puede instalar otras apps")
		} else {
			add(15, "Puede instalar otras apps")
		}
	}
	if ads && strings.Contains(a.Asked, "b") {
		add(5, "Arranca sola")
	}
	if ads && strings.Contains(a.Asked, "f") {
		add(10, "Puede abrir avisos a pantalla completa")
	}
	if (ads || !a.Named) && junkName.MatchString(strings.ToLower(a.Pkg+" "+a.Label)) {
		add(10, "Tipo de app que suele abusar de anuncios")
	}
	store := stores[a.Installer]
	if !store {
		if a.Installer == "" {
			add(15, "No se sabe quién la instaló")
		} else {
			add(20, "No vino de una tienda: "+a.Installer)
		}
	}
	if a.Recent && a.Score >= 20 {
		add(10, "Instalada en los últimos 3 días")
	}
	if store {
		a.Score = max(0, a.Score-15)
	}
	switch {
	case a.Score >= 60:
		a.Level = levelHigh
	case a.Score >= 35:
		a.Level = levelReview
	case ads:
		a.Level = levelAds
	}
}
