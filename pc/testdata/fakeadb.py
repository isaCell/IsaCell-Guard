#!/usr/bin/env python3
"""A pretend phone for the tests: understands the adb commands that IsaCell Guard uses."""
import json, os, shlex, sys, zipfile
STATE = os.environ['FAKE_STATE']
def load():
    if os.path.exists(STATE):
        return json.load(open(STATE))
    apps = {  # package: [installer, system, label, ads, flags]
        'android': [None, 1, 'Sistema Android', 0, ''],
        'com.android.settings': [None, 1, 'Ajustes', 0, ''],
        'com.google.android.apps.nexuslauncher': [None, 1, 'Pixel Launcher', 0, ''],
        'com.google.android.inputmethod.latin': ['com.android.vending', 1, 'Gboard', 0, ''],
        'com.whatsapp': ['com.android.vending', 0, 'WhatsApp', 0, 'oib'],
        'com.juego.frutas': ['com.android.vending', 0, 'Frutas Mania', 3, 'b'],
        'com.super.cleaner.launcher': [None, 0, 'Super Cleaner Launcher', 5, 'oibf'],
        'com.flash.light.pro': ['com.android.chrome', 0, '<img src=x onerror=alert(1)>', 4, 'obf'],
        'com.marca.tienda': [None, 1, 'Tienda Marca', 2, ''],
    }
    return {'apps': apps, 'removed': {}, 'disabled': [], 'home': 'com.super.cleaner.launcher/.Home', 'log': []}
s = load()
def save(): json.dump(s, open(STATE, 'w'))
LAUNCHERS = {'com.google.android.apps.nexuslauncher': '.NexusLauncherActivity', 'com.super.cleaner.launcher': '.Home', 'com.android.settings': '.FallbackHome'}
a = sys.argv[1:]
if a[:1] == ['-s']: a = a[2:]
s['log'].append(a)
def pk(names): print('\n'.join('package:' + n for n in names))
if a[0] == 'devices':
    print('List of devices attached\nFAKE123 device usb:1 model:Galaxy_A15 transport_id:1')
elif a[0] == 'push': pass
elif a[0] == 'pull':
    open(a[2], 'wb').write(b'apk:' + a[1].encode())
elif a[0] in ('install', 'install-multiple'):
    print('Success')
elif a[0] == 'shell' and 'app_process' in a[1]:
    for p, v in s['apps'].items():
        print(f'{p}\t{v[3]}\t{v[4]}\t1700000000000\t{v[2]}')
elif a[0] == 'shell':
    w = shlex.split(a[1])
    line = ' '.join(w)
    if line.startswith('pm list packages -i'):
        print('\n'.join(f'package:{p}  installer={v[0] or "null"}' for p, v in s['apps'].items()))
    elif line.startswith('pm list packages -s'): pk(p for p, v in s['apps'].items() if v[1])
    elif line.startswith('pm list packages -d'): pk(s['disabled'])
    elif line.startswith('pm list packages -u'): pk(list(s['apps']) + list(s['removed']))
    elif 'query-activities' in line and 'category.HOME' in line:
        print('\n'.join(f'{p}/{c}' for p, c in LAUNCHERS.items() if p in s['apps']))
    elif 'query-activities' in line:
        pk_ = [p for p in s['apps'] if p != 'android']
        print('\n'.join(f'{p}/.Main' for p in pk_))
    elif 'resolve-activity' in line: print('priority=0\n' + s['home'])
    elif 'query-op SYSTEM_ALERT_WINDOW' in line: print('com.super.cleaner.launcher\ncom.flash.light.pro')
    elif 'query-op REQUEST_INSTALL_PACKAGES' in line: print('com.super.cleaner.launcher\ncom.android.vending')
    elif 'default_input_method' in line: print('com.google.android.inputmethod.latin/.Ime')
    elif 'enabled_accessibility_services' in line and w[1] == 'get': print('com.flash.light.pro/.Acc:com.otro/.S')
    elif line.startswith('dumpsys device_policy'): print('Enabled Device Admins (User 0):\n    com.flash.light.pro/.Admin:\n      uid=1')
    elif line.startswith('dumpsys activity'): print('  topResumedActivity=ActivityRecord{1a2 u0 com.super.cleaner.launcher/.AdActivity t5}')
    elif line.startswith('dumpsys window'):
        print('  Window #0 Window{a u0 X}:\n    mOwnerUid=1 package=com.flash.light.pro appop=X\n      ty=APPLICATION_OVERLAY\n  Window #1 Window{b}:\n    package=com.whatsapp\n      ty=BASE_APPLICATION')
    elif line.startswith('getprop'):
        print({'ro.product.manufacturer': 'samsung', 'ro.product.model': 'SM-A155M', 'ro.build.version.release': '15'}[w[1]])
    elif line.startswith('pm path'):
        print(f'package:/data/app/x/base.apk\npackage:/data/app/x/split_config.es.apk')
    elif line.startswith('pm uninstall'):
        p = w[-1]
        if p == 'com.flash.light.pro': print('Failure [DELETE_FAILED_DEVICE_POLICY_MANAGER]')
        else:
            v = s['apps'].pop(p)
            if v[1]: s['removed'][p] = v
            print('Success')
    elif line.startswith('pm disable-user'): s['disabled'].append(w[-1]); print('new state: disabled-user')
    elif line.startswith('cmd package set-home-activity'): s['home'] = w[-1]; print('Success')
    elif line.startswith('cmd package install-existing'): s['apps'][w[-1]] = s['removed'].pop(w[-1]); print('Package installed')
    elif line.startswith('screencap'): pass
save()
