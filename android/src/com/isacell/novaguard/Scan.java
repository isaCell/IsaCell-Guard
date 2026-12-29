package com.isacell.novaguard;

import android.app.AppOpsManager;
import android.app.admin.DevicePolicyManager;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.*;
import android.provider.Settings;

import java.util.*;

/** Reads from Android what Rules needs to know. */
final class Scan {
    static final class App {
        final Rules.Facts facts = new Rules.Facts();
        Rules.Verdict verdict;
        ApplicationInfo info;
    }

    private final Context context;
    private final PackageManager pm;
    private final Set<String> launchers = new HashSet<>(), admins = new HashSet<>();
    private final String home, accessibility, listeners;

    Scan(Context c) {
        context = c;
        pm = c.getPackageManager();
        for (ResolveInfo r : pm.queryIntentActivities(homeIntent(), 0)) launchers.add(r.activityInfo.packageName);
        home = currentHome(pm);
        DevicePolicyManager dpm = (DevicePolicyManager) c.getSystemService(Context.DEVICE_POLICY_SERVICE);
        List<ComponentName> active = dpm.getActiveAdmins();
        if (active != null) for (ComponentName n : active) admins.add(n.getPackageName());
        accessibility = secure("enabled_accessibility_services");
        listeners = secure("enabled_notification_listeners");
    }

    private static Intent homeIntent() { return new Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME); }

    static String currentHome(PackageManager pm) {
        ResolveInfo r = pm.resolveActivity(homeIntent(), PackageManager.MATCH_DEFAULT_ONLY);
        return r == null || r.activityInfo == null ? "" : r.activityInfo.packageName;
    }

    private String secure(String key) {
        try {
            String s = Settings.Secure.getString(context.getContentResolver(), key);
            return s == null ? "" : ":" + s;
        } catch (RuntimeException e) {
            return "";
        }
    }

    /** null if the app is not there any more. */
    App app(String pkg) {
        PackageInfo p;
        try {
            p = pm.getPackageInfo(pkg, PackageManager.GET_PERMISSIONS);
        } catch (Exception e) {
            return null;
        }
        if (p.applicationInfo == null) return null;
        App a = new App();
        a.info = p.applicationInfo;
        Rules.Facts f = a.facts;
        f.pkg = pkg;
        f.label = String.valueOf(a.info.loadLabel(pm));
        f.system = (a.info.flags & ApplicationInfo.FLAG_SYSTEM) != 0;
        f.installer = pm.getInstallerPackageName(pkg);
        f.isLauncher = launchers.contains(pkg);
        f.currentLauncher = pkg.equals(home);
        f.hasIcon = pm.getLaunchIntentForPackage(pkg) != null;
        f.admin = admins.contains(pkg);
        f.accessibility = accessibility.contains(":" + pkg + "/");
        f.reads = listeners.contains(":" + pkg + "/");
        f.recent = System.currentTimeMillis() - p.firstInstallTime < 3L * 24 * 3600_000;
        List<String> asked = p.requestedPermissions == null ? new ArrayList<>() : Arrays.asList(p.requestedPermissions);
        f.overlayAsked = asked.contains("android.permission.SYSTEM_ALERT_WINDOW");
        f.canInstall = asked.contains("android.permission.REQUEST_INSTALL_PACKAGES");
        f.boot = asked.contains("android.permission.RECEIVE_BOOT_COMPLETED");
        f.fullScreen = asked.contains("android.permission.USE_FULL_SCREEN_INTENT");
        if (f.overlayAsked) {
            try {
                AppOpsManager ops = (AppOpsManager) context.getSystemService(Context.APP_OPS_SERVICE);
                f.overlayOn = ops.checkOpNoThrow("android:system_alert_window", a.info.uid, pkg) == AppOpsManager.MODE_ALLOWED;
            } catch (RuntimeException ignored) { }
        }
        List<String> classes = new ArrayList<>();
        try {                                   // asked one app at a time: the whole list would not fit in one answer
            PackageInfo parts = pm.getPackageInfo(pkg, PackageManager.GET_ACTIVITIES | PackageManager.GET_SERVICES
                    | PackageManager.GET_PROVIDERS | PackageManager.GET_RECEIVERS);
            for (ComponentInfo[] group : new ComponentInfo[][]{parts.activities, parts.services, parts.providers, parts.receivers})
                if (group != null) for (ComponentInfo c : group) classes.add(c.name);
        } catch (Exception ignored) { }
        f.adKits = Rules.adKits(classes);
        f.notices = notices(context, pkg);
        a.verdict = Rules.judge(f);
        return a;
    }

    List<App> all() {
        List<App> out = new ArrayList<>();
        Set<String> trusted = list(context, "trusted");
        for (PackageInfo p : pm.getInstalledPackages(0)) {
            if (p.packageName.equals(context.getPackageName())) continue;
            App a = app(p.packageName);
            if (a == null) continue;
            if (trusted.contains(a.facts.pkg)) a.verdict.level = Rules.OK;
            out.add(a);
        }
        out.sort((a, b) -> a.verdict.level != b.verdict.level ? b.verdict.level - a.verdict.level
                : a.verdict.score != b.verdict.score ? b.verdict.score - a.verdict.score : a.facts.label.compareToIgnoreCase(b.facts.label));
        return out;
    }

    // ------------------------------------------------------------ what is remembered

    static SharedPreferences prefs(Context c) { return c.getSharedPreferences("guard", Context.MODE_PRIVATE); }

    static Set<String> list(Context c, String key) { return new HashSet<>(prefs(c).getStringSet(key, new HashSet<>())); }

    static boolean flip(Context c, String key, String pkg) {
        Set<String> s = list(c, key);
        boolean on = !s.remove(pkg);
        if (on) s.add(pkg);
        prefs(c).edit().putStringSet(key, s).apply();
        return on;
    }

    private static String today() { return "n" + System.currentTimeMillis() / 86_400_000L + ":"; }

    static int notices(Context c, String pkg) { return prefs(c).getInt(today() + pkg, 0); }

    static void countNotice(Context c, String pkg) {
        String key = today() + pkg;
        prefs(c).edit().putInt(key, prefs(c).getInt(key, 0) + 1).apply();
    }

    static void forgetOldCounts(Context c) {
        SharedPreferences.Editor e = prefs(c).edit();
        for (String k : prefs(c).getAll().keySet()) if (k.matches("n\\d+:.*") && !k.startsWith(today())) e.remove(k);
        e.apply();
    }
}
