package com.isacell.helper;

import android.content.Context;
import android.content.pm.ApplicationInfo;
import android.content.pm.ComponentInfo;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.os.Looper;

import java.io.PrintStream;
import java.util.HashSet;
import java.util.Set;

/**
 * Runs on the phone through "adb shell app_process" (nothing is installed) and prints, for every app:
 * package, number of advertising libraries, requested permissions of interest, first install time, visible name.
 */
public final class Labels {
    private static final String[] KITS = {
        "com.google.android.gms.ads", "com.applovin", "com.unity3d.ads", "com.unity3d.services.ads", "com.ironsource",
        "com.vungle", "com.mbridge.msdk", "com.bytedance.sdk.openadsdk", "com.facebook.ads", "com.inmobi", "com.chartboost",
        "com.startapp", "com.my.target", "com.yandex.mobile.ads", "com.mopub", "com.adcolony", "com.tradplus", "net.pubnative",
        "sg.bigo.ads", "com.fyber"
    };

    public static void main(String[] args) throws Exception {
        Looper.prepareMainLooper();
        Class<?> at = Class.forName("android.app.ActivityThread");
        Object thread = at.getMethod("systemMain").invoke(null);
        Context context = (Context) at.getMethod("getSystemContext").invoke(thread);
        PackageManager pm = context.getPackageManager();
        PrintStream out = new PrintStream(System.out, true, "UTF-8");
        for (PackageInfo p : pm.getInstalledPackages(0)) {
            try {
                ApplicationInfo a = p.applicationInfo;
                String label = String.valueOf(a.loadLabel(pm)).replaceAll("[\\t\\r\\n]+", " ");
                Set<String> kits = new HashSet<>();
                String flags = "";
                try {
                    PackageInfo d = pm.getPackageInfo(p.packageName, PackageManager.GET_PERMISSIONS);
                    if (d.requestedPermissions != null)
                        for (String s : d.requestedPermissions) {
                            if (s.equals("android.permission.SYSTEM_ALERT_WINDOW")) flags += "o";
                            if (s.equals("android.permission.REQUEST_INSTALL_PACKAGES")) flags += "i";
                            if (s.equals("android.permission.RECEIVE_BOOT_COMPLETED")) flags += "b";
                            if (s.equals("android.permission.USE_FULL_SCREEN_INTENT")) flags += "f";
                        }
                    PackageInfo c = pm.getPackageInfo(p.packageName, PackageManager.GET_ACTIVITIES | PackageManager.GET_SERVICES
                            | PackageManager.GET_PROVIDERS | PackageManager.GET_RECEIVERS);
                    for (ComponentInfo[] group : new ComponentInfo[][]{c.activities, c.services, c.providers, c.receivers})
                        if (group != null)
                            for (ComponentInfo info : group)
                                for (String k : KITS)
                                    if (info.name.startsWith(k + ".")) kits.add(k.startsWith("com.unity3d") ? "unity" : k);
                } catch (Exception ignored) { }
                out.println(p.packageName + "\t" + kits.size() + "\t" + flags + "\t" + p.firstInstallTime + "\t" + label);
            } catch (Exception ignored) { }
        }
        System.exit(0);
    }
}
