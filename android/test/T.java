package com.isacell.novaguard;

import java.util.*;

public class T {
    static void check(boolean ok, String what) { if (!ok) throw new AssertionError(what); System.out.println("ok " + what); }
    static Rules.Facts app(String pkg, String installer) { Rules.Facts f = new Rules.Facts(); f.pkg = pkg; f.label = pkg; f.installer = installer; return f; }

    public static void main(String[] args) {
        check(Rules.adKits(Arrays.asList("com.applovin.adview.X", "com.unity3d.ads.A", "com.unity3d.services.ads.B", "com.miapp.Main")) == 2, "cuenta redes de anuncios");
        Rules.Facts f = app("com.super.cleaner.launcher", null);
        f.currentLauncher = f.isLauncher = f.overlayOn = f.canInstall = true; f.adKits = 4;
        check(Rules.judge(f).level == Rules.HIGH, "lanzador intruso = alto");
        f = app("com.whatsapp", "com.android.vending"); f.overlayAsked = f.canInstall = f.boot = true;
        check(Rules.judge(f).level == Rules.OK, "mensajeria de tienda = ok");
        f = app("com.lanzador.bueno", "com.android.vending"); f.currentLauncher = f.isLauncher = true;
        check(Rules.judge(f).level == Rules.OK, "lanzador de tienda sin anuncios = ok");
        f = app("com.juego", "com.android.vending"); f.adKits = 2;
        check(Rules.judge(f).level == Rules.ADS, "juego con anuncios = anuncios");
        f = app("com.flash.linterna", "com.android.chrome"); f.adKits = 3; f.overlayOn = true; f.recent = true;
        check(Rules.judge(f).level == Rules.HIGH, "linterna bajada del navegador = alto");
        f = app("com.google.android.gms", null); f.system = true; f.adKits = 1;
        check(Rules.judge(f).level == Rules.OK, "Google de fabrica = ok");
        f = app("com.marca.navegador", null); f.system = true; f.adKits = 2; f.overlayOn = true;
        check(Rules.judge(f).level == Rules.REVIEW, "fabrica con anuncios encima = revisar");
    }
}
