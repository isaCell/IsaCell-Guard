# IsaCell Guard PC — Android Adware Remover (ADB)

**Find and remove adware, hijacked launchers and pop-up ad apps from an Android phone, over USB.** Windows 10/11. One `.exe`, nothing to install on the phone.

![IsaCell Guard PC](docs/pantalla.png)

*Screenshot taken with a simulated phone.*

**[⬇ Download the latest release](../../../releases/latest)** · [Español](#español)

## Features
- Scores every app and explains why: hijacked launcher, ad libraries, overlay, accessibility, device admin, hidden icon, unknown installer.
- Select apps and uninstall, disable, force stop, restore or back up (`.apk` / `.apks`).
- See which app is on screen or floating over it while the ad is showing; take a screenshot.
- Restore the launcher, block app installers, set an ad-blocking private DNS.
- Install `.apk` / `.apks`, save a report, turn USB debugging off when done.

The interface is in Spanish.

## Requirements
1. USB debugging enabled on the phone, and accept the prompt on its screen.
2. Google's [platform-tools](https://developer.android.com/tools/releases/platform-tools) (ADB). The app can download it for you.

## Safety
- Essential Android packages, the keyboard in use and the only launcher are not removed.
- Preinstalled apps are removed for the current user only and can be restored.
- Uninstalling deletes the app's data. The backup keeps the APK, not the data.
- Detection uses signals, not virus signatures: read the reasons before removing anything.
- Use it only on phones you own or have permission to service.

## Build
```sh
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H windowsgui -s -w" -o IsaCellGuardPC.exe .
go test ./...   # Linux/macOS, uses a simulated phone
```
`ui/helper.jar` is built from `helper/` with `javac` and `d8`; it runs on the phone through `app_process` and reads app names and ad libraries.

## Español
1. En el teléfono activa la **depuración USB** y conéctalo.
2. Abre `IsaCellGuardPC.exe` y pulsa **Analizar** (si falta ADB, descárgalo desde el programa).
3. **Marcar sospechosas**, revisa los motivos y **Desinstalar**.
4. Al terminar, **apaga la depuración USB**.

Windows puede avisar porque el programa no está firmado.

## Licencia
MIT — ver [LICENSE](../LICENSE).
