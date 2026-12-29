#!/usr/bin/env python3
"""Compila IsaCell Guard sin Gradle. Necesita: JDK, aapt, zipalign, apksigner, android.jar y d8 (r8.jar).

Variables: ANDROID_JAR, D8_JAR, KEY_PASS (contraseña de tu firma) y KEYSTORE (opcional).
"""
import glob, os, shutil, subprocess, sys, zipfile
os.chdir(os.path.dirname(os.path.abspath(__file__)))
run = lambda *c: subprocess.run(c, check=True)
jar = os.environ.get('ANDROID_JAR', '/usr/lib/android-sdk/platforms/android-23/android.jar')
d8 = os.environ.get('D8_JAR') or sys.exit('Define D8_JAR (ruta a r8.jar)')
password = os.environ.get('KEY_PASS') or sys.exit('Define KEY_PASS')
key = os.environ.get('KEYSTORE', 'guard.jks')
for d in ('cls', 'dex', 'out'):
    shutil.rmtree(d, ignore_errors=True); os.makedirs(d)
os.makedirs('gen', exist_ok=True)
run('aapt', 'package', '-f', '-m', '-J', 'gen', '-M', 'AndroidManifest.xml', '-S', 'res', '-I', jar)
run('javac', '-nowarn', '-encoding', 'utf8', '--release', '8', '-cp', jar, '-d', 'cls', *glob.glob('src/**/*.java', recursive=True), *glob.glob('gen/**/*.java', recursive=True))
run('java', '-cp', d8, 'com.android.tools.r8.D8', '--release', '--min-api', '29', '--lib', jar, '--output', 'dex', *glob.glob('cls/**/*.class', recursive=True))
run('aapt', 'package', '-f', '-M', 'AndroidManifest.xml', '-S', 'res', '-I', jar, '-F', 'out/base.apk')
with zipfile.ZipFile('out/base.apk', 'a') as z:
    z.write('dex/classes.dex', 'classes.dex', zipfile.ZIP_DEFLATED)
run('zipalign', '-f', '-p', '4', 'out/base.apk', 'out/aligned.apk')
if not os.path.exists(key):
    run('keytool', '-genkeypair', '-keystore', key, '-storepass', password, '-keypass', password, '-alias', 'guard',
        '-keyalg', 'RSA', '-keysize', '2048', '-validity', '10000', '-dname', 'CN=IsaCell Guard')
run('apksigner', 'sign', '--ks', key, '--ks-pass', 'pass:' + password, '--out', 'out/IsaCell-Guard.apk', 'out/aligned.apk')
run('apksigner', 'verify', 'out/IsaCell-Guard.apk')
