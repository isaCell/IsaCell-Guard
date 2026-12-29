# IsaCell Guard — Adware Detector for Android

**Find the app behind pop-up ads and hijacked launchers.** Android 10+. No root, no internet permission, no ads.

**[⬇ Download the latest APK](../../../releases/latest)** · [Español](#español)

## Features
- Scores installed apps: replaced launcher, ad libraries, overlay, accessibility, device admin, hidden icon, unknown installer.
- "Who showed that ad?": the apps that were on screen in the last 15 minutes.
- Warns when an app is installed or the home screen app changes.
- Removes notifications from the apps you choose.
- Shortcuts to uninstall, revoke permissions, private DNS and a shareable report.

The app interface is in Spanish.

## What it cannot do
A normal Android app **cannot block or silently uninstall** other apps. IsaCell Guard warns you and takes you to the system screen. Detection uses signals, not virus signatures: check the reasons before uninstalling. Overlay ads may not appear in the screen history.

## Permissions
| Permission | Why |
|---|---|
| `QUERY_ALL_PACKAGES` | Analyze installed apps |
| `REQUEST_DELETE_PACKAGES` | Open the uninstall confirmation |
| `POST_NOTIFICATIONS` | Alerts |
| Usage access (optional) | Know which app was on screen |
| Notification access (optional) | Alerts, and removing notifications; their text is not read |

## Build
JDK, `aapt`, `zipalign`, `apksigner`, `android.jar`, `r8.jar`:

```sh
D8_JAR=/path/r8.jar KEY_PASS=your_password python3 build.py
```

## Español
Encuentra la app que causa anuncios emergentes o cambia tu pantalla de inicio.

1. Instala el APK y activa **vigilancia** y **Acceso al uso**.
2. Cuando salga un anuncio, abre IsaCell Guard y toca **¿Quién mostró ese anuncio?**
3. Revisa las apps en riesgo y desinstala las que no reconozcas.
4. Si el teléfono no te deja hacer nada, entra en **modo seguro** y desinstala desde Ajustes.

No puede impedir instalaciones: avisa y ayuda a quitarlas.

## Licencia
MIT — ver [LICENSE](../LICENSE).
