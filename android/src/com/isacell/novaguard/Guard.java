package com.isacell.novaguard;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.service.notification.NotificationListenerService;
import android.service.notification.StatusBarNotification;

import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * The watchman. Android keeps a notification reader running, so from here new installations and a changed home
 * screen are noticed, and notifications from silenced apps are removed. The content of notifications is not read.
 */
public class Guard extends NotificationListenerService {
    private final ExecutorService work = Executors.newSingleThreadExecutor();
    private BroadcastReceiver installs;

    @Override public void onListenerConnected() {
        Scan.forgetOldCounts(this);
        if (installs == null) {
            installs = new BroadcastReceiver() {
                @Override public void onReceive(Context c, Intent i) {
                    if (i.getData() == null || i.getBooleanExtra(Intent.EXTRA_REPLACING, false)) return;
                    String pkg = i.getData().getSchemeSpecificPart();
                    work.execute(() -> { installed(pkg); homeChanged(); });
                }
            };
            IntentFilter added = new IntentFilter(Intent.ACTION_PACKAGE_ADDED);
            added.addDataScheme("package");
            registerReceiver(installs, added);
        }
        work.execute(this::homeChanged);
    }

    public void onListenerDisconnected() { stop(); }

    @Override public void onDestroy() {
        stop();
        work.shutdown();
        super.onDestroy();
    }

    private void stop() {
        if (installs != null) unregisterReceiver(installs);
        installs = null;
    }

    @Override public void onNotificationPosted(StatusBarNotification n) {
        String pkg = n.getPackageName();
        if (pkg.equals(getPackageName())) return;
        Scan.countNotice(this, pkg);
        if (n.isClearable() && Scan.list(this, "muted").contains(pkg)) {
            cancelNotification(n.getKey());
            Scan.prefs(this).edit().putInt("removed", Scan.prefs(this).getInt("removed", 0) + 1).apply();
        }
        if (!work.isShutdown()) work.execute(this::homeChanged);
    }

    private void installed(String pkg) {
        Scan.App a = new Scan(this).app(pkg);
        if (a == null) return;
        boolean bad = a.verdict.level >= Rules.REVIEW;
        warn(pkg, (bad ? "⚠ Instalación sospechosa: " : "Se instaló ") + a.facts.label,
                a.verdict.reasons.isEmpty() ? "Sin señales de riesgo." : String.join(". ", a.verdict.reasons), bad);
    }

    private void homeChanged() {
        String now = Scan.currentHome(getPackageManager()), before = Scan.prefs(this).getString("home", null);
        if (now.isEmpty() || now.equals("android") || now.equals(before)) return;
        Scan.prefs(this).edit().putString("home", now).apply();
        if (before == null) return;
        Scan.App a = new Scan(this).app(now);
        if (a != null) warn(now, "⚠ Cambió tu pantalla de inicio", "Ahora es " + a.facts.label + ". Si no fuiste tú, toca aquí.", true);
    }

    private void warn(String pkg, String title, String text, boolean loud) {
        NotificationManager m = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        Notification.Builder b = new Notification.Builder(this).setSmallIcon(R.drawable.ic_stat).setContentTitle(title).setContentText(text)
                .setStyle(new Notification.BigTextStyle().bigText(text)).setAutoCancel(true)
                .setContentIntent(PendingIntent.getActivity(this, pkg.hashCode(),
                        new Intent(this, Main.class).putExtra("pkg", pkg).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                        PendingIntent.FLAG_UPDATE_CURRENT | 0x04000000));   // FLAG_IMMUTABLE
        try {
            // channels are newer than the Android version this is built with, so they are asked for by name
            String id = loud ? "alerta" : "aviso";
            Class<?> channel = Class.forName("android.app.NotificationChannel");
            Object made = channel.getConstructor(String.class, CharSequence.class, int.class)
                    .newInstance(id, loud ? "Alertas" : "Instalaciones", loud ? 4 : 2);
            NotificationManager.class.getMethod("createNotificationChannel", channel).invoke(m, made);
            Notification.Builder.class.getMethod("setChannelId", String.class).invoke(b, id);
        } catch (ReflectiveOperationException ignored) { }
        m.notify(pkg.hashCode(), b.build());
    }
}
