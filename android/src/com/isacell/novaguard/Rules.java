package com.isacell.novaguard;

import java.util.*;

/** How suspicious an app looks. Plain Java so it can be tested on a computer. */
final class Rules {
    static final int OK = 0, ADS = 1, REVIEW = 2, HIGH = 3;

    static final class Facts {
        String pkg = "", label = "", installer;
        boolean system, currentLauncher, isLauncher, hasIcon = true, overlayAsked, overlayOn, accessibility, admin,
                reads, canInstall, boot, fullScreen, recent;
        int adKits, notices;
    }

    static final class Verdict {
        int score, level;
        final List<String> reasons = new ArrayList<>();
    }

    private static final String[] AD_KITS = {
        "com.google.android.gms.ads", "com.applovin", "com.unity3d.ads", "com.unity3d.services.ads", "com.ironsource",
        "com.vungle", "com.mbridge.msdk", "com.bytedance.sdk.openadsdk", "com.facebook.ads", "com.inmobi", "com.chartboost",
        "com.startapp", "com.my.target", "com.yandex.mobile.ads", "com.mopub", "com.adcolony", "com.tradplus", "net.pubnative",
        "sg.bigo.ads", "com.fyber"
    };

    private static final Set<String> STORES = new HashSet<>(Arrays.asList("com.android.vending", "com.sec.android.app.samsungapps",
            "com.xiaomi.mipicks", "com.xiaomi.market", "com.huawei.appmarket", "com.hihonor.appmarket", "com.heytap.market",
            "com.oppo.market", "com.vivo.appstore", "com.transsnet.store", "com.amazon.venezia", "org.fdroid.fdroid"));

    /** How many different advertising libraries appear among these class names. */
    static int adKits(Collection<String> classes) {
        Set<String> found = new HashSet<>();
        for (String c : classes)
            for (String k : AD_KITS)
                if (c.startsWith(k + ".")) found.add(k.startsWith("com.unity3d") ? "unity" : k);
        return found.size();
    }

    static boolean fromStore(String installer) { return installer != null && STORES.contains(installer); }

    static Verdict judge(Facts f) {
        Verdict v = new Verdict();
        boolean ads = f.adKits > 0;
        if (f.system) {
            // part of the phone: only worth a look when it carries advertising and is not from Google or Android
            if (!ads || f.pkg.startsWith("com.google.") || f.pkg.startsWith("com.android.")) return v;
            add(v, 10, "App de fábrica con publicidad");
            if (f.overlayOn) add(v, 25, "Puede mostrarse encima de otras apps");
            v.level = v.score >= 35 ? REVIEW : ADS;
            return v;
        }
        if (f.currentLauncher) add(v, 35, "Es tu pantalla de inicio (lanzador) actual");
        else if (f.isLauncher) add(v, 15, "Puede ponerse como pantalla de inicio");
        if (f.currentLauncher && ads) add(v, 25, "Tu lanzador tiene publicidad");
        if (ads) add(v, f.adKits >= 3 ? 20 : 10, "Trae " + f.adKits + (f.adKits == 1 ? " sistema de anuncios" : " sistemas de anuncios"));
        if (f.overlayOn) add(v, 25, "Puede mostrarse encima de otras apps");
        else if (f.overlayAsked) add(v, 10, "Pide mostrarse encima de otras apps");
        if (f.accessibility) add(v, 25, "Tiene Accesibilidad activada: puede tocar la pantalla por ti");
        if (f.admin) add(v, 25, "Es administrador del dispositivo: se resiste a desinstalarse");
        if (f.reads) add(v, 10, "Lee tus notificaciones");
        if (!f.hasIcon && !f.isLauncher) add(v, 25, "Está oculta: no tiene icono");
        if (f.canInstall) add(v, ads ? 25 : 15, "Puede instalar otras apps");
        if (ads && f.boot) add(v, 5, "Arranca sola al encender el teléfono");
        if (ads && f.fullScreen) add(v, 10, "Puede abrir avisos a pantalla completa");
        if (ads && f.notices >= 10) add(v, 15, "Envió " + f.notices + " notificaciones hoy");
        String text = (f.pkg + " " + f.label).toLowerCase(Locale.ROOT);
        if (ads && text.matches(".*(clean|boost|limpi|flashlight|linterna|launcher|wallpaper|battery|bater|antivirus|optimiz|cooler).*"))
            add(v, 10, "Tipo de app que suele abusar de anuncios");
        boolean store = fromStore(f.installer);
        if (!store) add(v, f.installer == null ? 15 : 20, f.installer == null ? "No se sabe quién la instaló" : "No vino de una tienda: la instaló " + f.installer);
        if (f.recent && v.score >= 20) add(v, 10, "Instalada en los últimos 3 días");
        if (store) v.score = Math.max(0, v.score - 15);
        v.level = v.score >= 60 ? HIGH : v.score >= 35 ? REVIEW : ads ? ADS : OK;
        return v;
    }

    private static void add(Verdict v, int points, String why) {
        v.score += points;
        v.reasons.add(why);
    }
}
