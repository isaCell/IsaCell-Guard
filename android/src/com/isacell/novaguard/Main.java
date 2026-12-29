package com.isacell.novaguard;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.AppOpsManager;
import android.app.Dialog;
import android.app.usage.UsageEvents;
import android.app.usage.UsageStatsManager;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.ComponentName;
import android.content.Intent;
import android.content.res.ColorStateList;
import android.graphics.Color;
import android.graphics.LinearGradient;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.net.Uri;
import android.os.Bundle;
import android.os.Process;
import android.provider.Settings;
import android.view.Gravity;
import android.view.View;
import android.view.Window;
import android.view.WindowManager;
import android.widget.*;

import java.text.DateFormat;
import java.util.*;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public class Main extends Activity {
    private static final int BG = 0xFF05070D, CARD = 0xFF0D1220, LINE = 0xFF1C2540, TEXT = 0xFFEAF2FF, SOFT = 0xFF7F8BAA,
            CYAN = 0xFF22E6FF, VIOLET = 0xFF8B5CF6, RED = 0xFFFF5C7A, AMBER = 0xFFFFB547, GREEN = 0xFF3DDC97;
    private static final String[] TABS = {"En riesgo", "Con anuncios", "Todas"};
    private static final String[] NAMES = {"", "ANUNCIOS", "REVISAR", "ALTO"};

    private final ExecutorService work = Executors.newSingleThreadExecutor();
    private List<Scan.App> apps;
    private int tab;
    private String open;                       // app to show once the scan is ready
    private LinearLayout page;
    private ScrollView scroll;
    private Dialog panel;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        scroll = new ScrollView(this);
        scroll.setBackgroundColor(BG);
        scroll.setFitsSystemWindows(true);
        page = column();
        page.setPadding(dp(16), dp(10), dp(16), dp(32));
        scroll.addView(page);
        setContentView(scroll);
        open = getIntent().getStringExtra("pkg");
        if (getSharedPreferences("guard", MODE_PRIVATE).getString("home", null) == null)
            Scan.prefs(this).edit().putString("home", Scan.currentHome(getPackageManager())).apply();
        try {       // Android 13 and newer ask before an app may notify
            if (android.os.Build.VERSION.SDK_INT >= 33) requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, 1);
        } catch (RuntimeException ignored) { }
    }

    @Override protected void onNewIntent(Intent i) {
        super.onNewIntent(i);
        open = i.getStringExtra("pkg");
    }

    @Override protected void onResume() {
        super.onResume();
        draw();
        scan();                                // permissions or apps may have changed while we were away
    }

    @Override protected void onDestroy() {
        work.shutdownNow();
        super.onDestroy();
    }

    private void scan() {
        work.execute(() -> {
            List<Scan.App> found = new Scan(this).all();
            runOnUiThread(() -> {
                if (isDestroyed()) return;
                apps = found;
                draw();
                if (open != null) for (Scan.App a : apps) if (a.facts.pkg.equals(open)) { details(a); break; }
                open = null;
            });
        });
    }

    // ------------------------------------------------------------ main screen

    private void draw() {
        int at = scroll.getScrollY();
        page.removeAllViews();
        TextView title = text("ISACELL GUARD", 26, TEXT);
        title.setTypeface(Typeface.create("sans-serif-light", Typeface.BOLD));
        title.setLetterSpacing(0.14f);
        title.getPaint().setShader(new LinearGradient(0, 0, dp(220), 0, CYAN, VIOLET, Shader.TileMode.CLAMP));
        page.addView(title);

        int high = 0, review = 0, ads = 0;
        if (apps != null) for (Scan.App a : apps) {
            if (a.verdict.level == Rules.HIGH) high++;
            if (a.verdict.level == Rules.REVIEW) review++;
            if (a.facts.adKits > 0) ads++;
        }
        TextView state = text(apps == null ? "Analizando…" : high > 0 ? high + (high == 1 ? " app de riesgo alto" : " apps de riesgo alto")
                : review > 0 ? review + " para revisar" : "No encontré señales de riesgo", 22, apps == null ? SOFT : high > 0 ? RED : review > 0 ? AMBER : GREEN);
        page.addView(state, margins(0, 14, 0, 0));
        if (apps != null) page.addView(text(apps.size() + " apps revisadas · " + ads + " con anuncios · "
                + Scan.prefs(this).getInt("removed", 0) + " notificaciones quitadas", 12, SOFT));

        if (!watching()) card("🔔 Activar vigilancia\nAvisa de instalaciones y cambios de lanzador, y quita notificaciones", AMBER, v -> watchSettings());
        if (!usageAllowed()) card("👁 Permitir «Acceso al uso»\nPara saber qué app mostró un anuncio", AMBER, v -> go(new Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS)));
        main("¿Quién mostró ese anuncio?", v -> culprit());
        card("🛠 Herramientas\nLanzador, permisos, bloqueo de anuncios e informe", LINE, v -> tools());

        LinearLayout chips = new LinearLayout(this);
        for (int i = 0; i < 3; i++) {
            int n = i;
            Button b = button(TABS[i], i == tab ? CYAN : LINE, v -> { tab = n; draw(); });
            b.setTextSize(13);
            LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(0, -2, 1);
            p.setMargins(0, 0, i < 2 ? dp(8) : 0, 0);
            chips.addView(b, p);
        }
        page.addView(chips, margins(0, 14, 0, 6));

        if (apps != null) {
            int shown = 0;
            for (Scan.App a : apps) {
                if (tab == 0 && a.verdict.level < Rules.REVIEW) continue;
                if (tab == 1 && a.facts.adKits == 0) continue;
                row(a);
                shown++;
            }
            if (shown == 0) page.addView(text("Nada en esta lista.", 14, SOFT), margins(4, 12, 0, 0));
        }
        scroll.post(() -> scroll.scrollTo(0, at));
    }

    private static int colour(int level) { return level == Rules.HIGH ? RED : level == Rules.REVIEW ? AMBER : level == Rules.ADS ? VIOLET : LINE; }

    private void row(Scan.App a) {
        LinearLayout r = new LinearLayout(this);
        r.setGravity(Gravity.CENTER_VERTICAL);
        r.setPadding(dp(14), dp(12), dp(14), dp(12));
        r.setBackground(new RippleDrawable(ColorStateList.valueOf(0x22FFFFFF), box(CARD, colour(a.verdict.level), 18), null));
        ImageView icon = new ImageView(this);
        icon.setImageDrawable(a.info.loadIcon(getPackageManager()));
        LinearLayout.LayoutParams ip = new LinearLayout.LayoutParams(dp(42), dp(42));
        ip.setMargins(0, 0, dp(12), 0);
        r.addView(icon, ip);
        LinearLayout mid = column();
        mid.addView(text(a.facts.label, 16, TEXT));
        mid.addView(text(a.verdict.reasons.isEmpty() ? a.facts.pkg : a.verdict.reasons.get(0), 12, SOFT));
        r.addView(mid, new LinearLayout.LayoutParams(0, -2, 1));
        TextView badge = text(NAMES[a.verdict.level], 11, colour(a.verdict.level));
        badge.setTypeface(Typeface.DEFAULT_BOLD);
        r.addView(badge);
        r.setOnClickListener(v -> details(a));
        page.addView(r, margins(0, 8, 0, 0));
    }

    // ------------------------------------------------------------ one app

    private void details(Scan.App a) {
        String pkg = a.facts.pkg;
        LinearLayout s = sheet();
        s.addView(text(a.facts.label, 20, TEXT));
        TextView id = text(pkg, 12, SOFT);
        id.setTextIsSelectable(true);
        s.addView(id);
        StringBuilder why = new StringBuilder();
        for (String reason : a.verdict.reasons) why.append("• ").append(reason).append('\n');
        TextView t = text(why.length() == 0 ? "Sin señales de riesgo." : why.toString().trim(), 14, TEXT);
        t.setLineSpacing(0, 1.2f);
        s.addView(t, margins(0, 12, 0, 12));
        if (a.facts.admin) s.addView(button("1. Quitarle el administrador", AMBER, v -> go(new Intent(Settings.ACTION_SECURITY_SETTINGS))), margins(0, 0, 0, 8));
        if (!a.facts.system) s.addView(primary("Desinstalar", v -> {
            panel.dismiss();
            go(new Intent(Intent.ACTION_DELETE, Uri.parse("package:" + pkg)));
        }), margins(0, 0, 0, 8));
        s.addView(button(a.facts.system ? "Desactivar o forzar detención" : "Forzar detención y permisos", LINE,
                v -> go(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + pkg)))), margins(0, 0, 0, 8));
        if (a.facts.currentLauncher) s.addView(button("Cambiar pantalla de inicio", AMBER, v -> go(new Intent("android.settings.HOME_SETTINGS"))), margins(0, 0, 0, 8));
        boolean muted = Scan.list(this, "muted").contains(pkg), trusted = Scan.list(this, "trusted").contains(pkg);
        s.addView(button(muted ? "Dejar de quitar sus notificaciones" : "Quitar sus notificaciones", LINE, v -> {
            boolean on = Scan.flip(this, "muted", pkg);
            panel.dismiss();
            toast(!on ? "Sus notificaciones se verán de nuevo" : watching() ? "Quitaré sus notificaciones" : "Activa la vigilancia para que funcione");
        }), margins(0, 0, 0, 8));
        s.addView(button(trusted ? "Ya no confío en ella" : "Confío en esta app", LINE, v -> {
            Scan.flip(this, "trusted", pkg);
            panel.dismiss();
            scan();
        }));
        show(s);
    }

    // ------------------------------------------------------------ who showed the ad

    private void culprit() {
        if (!usageAllowed()) {
            say("Falta un permiso", "Activa «Acceso al uso» para IsaCell Guard y vuelve.");
            return;
        }
        UsageStatsManager u = (UsageStatsManager) getSystemService("usagestats");
        long now = System.currentTimeMillis();
        UsageEvents events = u.queryEvents(now - 15 * 60_000, now);
        LinkedList<String[]> seen = new LinkedList<>();
        DateFormat hour = DateFormat.getTimeInstance(DateFormat.MEDIUM);
        UsageEvents.Event e = new UsageEvents.Event();
        String home = Scan.currentHome(getPackageManager());
        while (events.getNextEvent(e)) {
            if (e.getEventType() != UsageEvents.Event.MOVE_TO_FOREGROUND || getPackageName().equals(e.getPackageName())) continue;
            if (!seen.isEmpty() && seen.getFirst()[0].equals(e.getPackageName())) continue;
            seen.addFirst(new String[]{e.getPackageName(), hour.format(new Date(e.getTimeStamp()))});
        }
        LinearLayout s = sheet();
        s.addView(text("Lo último que salió en pantalla", 18, TEXT));
        s.addView(text("Lo más reciente primero. La culpable suele ser la que no abriste tú. Si el anuncio flota encima de otra app, puede no salir aquí: revisa «encima de otras apps».", 12, SOFT), margins(0, 4, 0, 12));
        int count = 0;
        Scan scanner = new Scan(this);
        for (String[] item : seen) {
            if (count == 10) break;
            Scan.App a = scanner.app(item[0]);
            if (a == null) continue;
            String note = item[0].equals(home) ? "  · pantalla de inicio" : a.facts.adKits > 0 ? "  · con anuncios" : "";
            Button b = button(item[1] + "  " + a.facts.label + note, colour(a.verdict.level), v -> { panel.dismiss(); details(a); });
            b.setGravity(Gravity.CENTER_VERTICAL | Gravity.START);
            s.addView(b, margins(0, 0, 0, 8));
            count++;
        }
        if (count == 0) s.addView(text("No hay actividad en los últimos 15 minutos.", 14, TEXT));
        show(s);
    }

    // ------------------------------------------------------------ tools

    private void tools() {
        LinearLayout s = sheet();
        s.addView(text("Herramientas", 20, TEXT), margins(0, 0, 0, 12));
        tool(s, "Elegir pantalla de inicio", v -> go(new Intent("android.settings.HOME_SETTINGS")));
        tool(s, "Quién puede salir encima de otras apps", v -> go(new Intent("android.settings.action.MANAGE_OVERLAY_PERMISSION")));
        tool(s, "Quién puede instalar apps", v -> go(new Intent("android.settings.MANAGE_UNKNOWN_APP_SOURCES")));
        tool(s, "Accesibilidad", v -> go(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)));
        tool(s, "Vigilancia de IsaCell Guard", v -> watchSettings());
        tool(s, "Bloquear anuncios de internet (DNS)", v -> {
            ((ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("DNS", "dns.adguard-dns.com"));
            panel.dismiss();
            new AlertDialog.Builder(this).setTitle("DNS privado")
                    .setMessage("Copié dns.adguard-dns.com\n\nEn Ajustes busca «DNS privado», elige el nombre de host y pégalo. Bloquea muchos anuncios de internet, no todos; tus búsquedas de direcciones pasan por AdGuard.")
                    .setPositiveButton("Abrir Ajustes", (d, w) -> go(new Intent(Settings.ACTION_WIRELESS_SETTINGS))).setNegativeButton("Cerrar", null).show();
        });
        tool(s, "Si el anuncio no deja hacer nada", v -> say("Modo seguro", "Mantén el botón de encendido y luego mantén pulsado «Apagar» hasta que aparezca «Modo seguro».\n\nAsí las apps instaladas quedan desactivadas y puedes desinstalar la culpable desde Ajustes → Apps. Reinicia para volver a la normalidad.\n\nLos pasos cambian según la marca."));
        tool(s, "Compartir informe", v -> report());
        show(s);
    }

    private void tool(LinearLayout s, String name, View.OnClickListener on) { s.addView(button(name, LINE, on), margins(0, 0, 0, 8)); }

    private void report() {
        if (apps == null) { toast("Espera a que termine el análisis"); return; }
        StringBuilder r = new StringBuilder("Informe IsaCell Guard — " + DateFormat.getDateTimeInstance().format(new Date()) + "\n"
                + android.os.Build.MANUFACTURER + " " + android.os.Build.MODEL + " · Android " + android.os.Build.VERSION.RELEASE + "\n");
        for (Scan.App a : apps)
            if (a.verdict.level >= Rules.REVIEW)
                r.append("\n").append(NAMES[a.verdict.level]).append(": ").append(a.facts.label).append(" (").append(a.facts.pkg).append(")\n  ")
                        .append(String.join("\n  ", a.verdict.reasons)).append('\n');
        go(Intent.createChooser(new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, r.toString()), "Compartir informe"));
    }

    // ------------------------------------------------------------ permissions

    private boolean watching() {
        String s = Settings.Secure.getString(getContentResolver(), "enabled_notification_listeners");
        return s != null && s.contains(new ComponentName(this, Guard.class).flattenToString());
    }

    private void watchSettings() {
        new AlertDialog.Builder(this).setTitle("Vigilancia").setMessage("En la pantalla siguiente activa IsaCell Guard. No leo el texto de tus notificaciones ni tengo internet.\n\n"
                        + "Si Android dice «Ajuste restringido»: abre la información de IsaCell Guard, toca ⋮ arriba, «Permitir ajustes restringidos», y vuelve a intentarlo.")
                .setPositiveButton("Continuar", (d, w) -> go(new Intent("android.settings.ACTION_NOTIFICATION_LISTENER_SETTINGS")))
                .setNeutralButton("Información de la app", (d, w) -> go(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + getPackageName()))))
                .show();
    }

    private boolean usageAllowed() {
        AppOpsManager ops = (AppOpsManager) getSystemService(APP_OPS_SERVICE);
        return ops.checkOpNoThrow("android:get_usage_stats", Process.myUid(), getPackageName()) == AppOpsManager.MODE_ALLOWED;
    }

    private void go(Intent i) {
        try { startActivity(i); }
        catch (RuntimeException e) { toast("Este teléfono no tiene ese acceso directo; búscalo en Ajustes"); }
    }

    // ------------------------------------------------------------ pieces

    private LinearLayout sheet() {
        if (panel != null) panel.dismiss();
        LinearLayout s = column();
        s.setPadding(dp(20), dp(20), dp(20), dp(24));
        s.setBackground(box(0xFF0A0F1C, VIOLET, 24));
        return s;
    }

    private void show(View content) {
        panel = new Dialog(this);
        panel.requestWindowFeature(Window.FEATURE_NO_TITLE);
        ScrollView sv = new ScrollView(this);
        sv.addView(content);
        panel.setContentView(sv);
        Window w = panel.getWindow();
        w.setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
        w.setGravity(Gravity.BOTTOM);
        w.setDimAmount(0.7f);
        panel.show();
        w.setLayout(WindowManager.LayoutParams.MATCH_PARENT, WindowManager.LayoutParams.WRAP_CONTENT);
    }

    private void say(String title, String s) { new AlertDialog.Builder(this).setTitle(title).setMessage(s).setPositiveButton("OK", null).show(); }
    private void toast(String s) { Toast.makeText(this, s, Toast.LENGTH_LONG).show(); }
    private int dp(float v) { return (int) (v * getResources().getDisplayMetrics().density + 0.5f); }

    private LinearLayout column() {
        LinearLayout l = new LinearLayout(this);
        l.setOrientation(LinearLayout.VERTICAL);
        return l;
    }

    private LinearLayout.LayoutParams margins(int left, int top, int right, int bottom) {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, -2);
        p.setMargins(dp(left), dp(top), dp(right), dp(bottom));
        return p;
    }

    private TextView text(String s, float size, int color) {
        TextView t = new TextView(this);
        t.setText(s);
        t.setTextSize(size);
        t.setTextColor(color);
        return t;
    }

    private GradientDrawable box(int fill, int stroke, int radius) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(fill);
        g.setCornerRadius(dp(radius));
        g.setStroke(dp(1), stroke);
        return g;
    }

    private Button button(String s, int stroke, View.OnClickListener on) {
        Button b = new Button(this);
        b.setText(s);
        b.setAllCaps(false);
        b.setTextSize(15);
        b.setTextColor(TEXT);
        b.setStateListAnimator(null);
        b.setMinWidth(0);
        b.setMinimumWidth(0);
        b.setPadding(dp(14), dp(10), dp(14), dp(10));
        b.setBackground(new RippleDrawable(ColorStateList.valueOf(0x3322E6FF), box(CARD, stroke, 22), null));
        b.setOnClickListener(on);
        return b;
    }

    private Button primary(String s, View.OnClickListener on) {
        Button b = button(s, LINE, on);
        GradientDrawable g = new GradientDrawable(GradientDrawable.Orientation.LEFT_RIGHT, new int[]{CYAN, VIOLET});
        g.setCornerRadius(dp(26));
        b.setBackground(new RippleDrawable(ColorStateList.valueOf(0x55FFFFFF), g, null));
        b.setTextColor(BG);
        b.setTypeface(Typeface.DEFAULT_BOLD);
        b.setMinHeight(dp(52));
        return b;
    }

    private void main(String s, View.OnClickListener on) { page.addView(primary(s, on), margins(0, 14, 0, 0)); }

    private void card(String s, int stroke, View.OnClickListener on) {
        Button b = button(s, stroke, on);
        b.setGravity(Gravity.CENTER_VERTICAL | Gravity.START);
        page.addView(b, margins(0, 10, 0, 0));
    }
}
