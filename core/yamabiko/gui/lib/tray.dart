// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// The icon in the tray, which is there while the window is not: it has its
// colours while yamabiko runs, and its menu has what is done most.

import 'dart:async';
import 'dart:io';
import 'dart:ui' show AppExitType;

import 'package:flutter/services.dart';
import 'package:launch_at_startup/launch_at_startup.dart';
import 'package:tray_manager/tray_manager.dart';
import 'package:window_manager/window_manager.dart';

import 'l10n.dart';
import 'machines.dart';
import 'main.dart';

/// Ends the panel, asked or not. To close its window is not to end a Mac's.
Future<void> endPanel() async {
  Platform.isMacOS
      ? await ServicesBinding.instance.exitApplication(AppExitType.required)
      : await windowManager.destroy();
}

/// Where everything goes that no rule says otherwise of.
String _at(Status s) => s.rest.isNotEmpty ? s.rest : s.exits.words(s.active);

/// Draws the icon and writes its menu: [now] is how yamabiko stands, null while
/// none runs, and [asked] how many questions are open. [starts]: the panel can
/// start it.
Future<void> drawTray(Status? now, {int asked = 0, bool starts = false}) async {
  final lit = now != null && now.waiting == null;
  // A Mac's menu bar takes a picture, not an icon file, and a text beside it.
  await trayManager.setIcon(Platform.isMacOS
      ? 'assets/mark${lit ? '' : '-off'}.png'
      : 'assets/tray${asked > 0 ? '-ask' : lit ? '' : '-off'}.${Platform.isLinux ? 'png' : 'ico'}');
  if (Platform.isMacOS) await trayManager.setTitle(asked > 0 ? '$asked' : '');
  await trayManager.setToolTip([
    'yamabiko',
    if (asked > 0)
      '${tr('Waiting for an answer')} $asked'
    else if (now == null)
      tr('Stopped')
    else ...[lit ? tr('In service') : tr('Connecting'), _at(now)],
  ].join(' · '));
  // On a Mac starting with the system is the system's to set (Login Items):
  // the plugin's way needs code of its own in the runner.
  bool? atLogin;
  if (!Platform.isMacOS) {
    atLogin = await launchAtStartup
        .isEnabled()
        .then<bool>((on) => on, onError: (_) => false);
  }
  await trayManager
      .setContextMenu(trayMenu(now, starts: starts, atLogin: atLogin));
}

/// What the icon's menu has, each by a key that says what it does.
Menu trayMenu(Status? now, {bool starts = false, bool? atLogin}) {
  final exits = now?.exits ?? const Exits();
  final to = [if (exits.onlyInside && exits.all.isNotEmpty) '', ...exits.all];
  final used =
      now == null || now.rest.isNotEmpty ? null : exits.plain(now.active);
  final parts = [
    [MenuItem(key: 'show', label: tr('Show'))],
    [
      if (to.length > 8)
        MenuItem(key: 'route', label: '${tr('Choose an exit')}…')
      else if (to.length > 1) ...[
        if (!to.contains(used)) // a lane, or whichever is in a country
          MenuItem.checkbox(label: _at(now!), checked: true),
        for (final e in to)
          MenuItem.checkbox(
              key: 'to:$e', label: exits.words(e), checked: e == used),
      ],
    ],
    [
      if (now != null)
        MenuItem(key: 'stop', label: tr('Stop service'))
      else if (starts)
        MenuItem(key: 'start', label: tr('Start service')),
      if (atLogin != null)
        MenuItem.checkbox(
            key: 'startup', label: tr('Run at startup'), checked: atLogin),
    ],
    [MenuItem(key: 'quit', label: tr('Quit'))],
  ];
  return Menu(items: [
    for (final (i, p) in parts.where((p) => p.isNotEmpty).indexed) ...[
      if (i > 0) MenuItem.separator(),
      ...p,
    ]
  ]);
}

/// Follows how yamabiko stands, whether anybody sees the window or not. It is
/// asked once, and answers when that is another.
class Tray {
  final Future<Status> Function(String? since) read;
  final bool Function() starts;
  Status? _now;
  int _asked = 0;
  bool _over = false;
  Timer? _next;

  Tray(this.read, {required this.starts}) {
    lang.addListener(draw);
    _follow();
  }

  void dispose() {
    _over = true;
    _next?.cancel();
    lang.removeListener(draw);
  }

  /// The icon is a doorbell, too: by it is seen that so many questions are open.
  set asked(int n) {
    _asked = n;
    draw();
  }

  void draw() => drawTray(_now, asked: _asked, starts: starts()).ignore();

  Future<void> _follow() async {
    final was = _now;
    try {
      _now = await read(was?.since);
    } catch (_) {
      _now = null;
    }
    if (_over) return;
    if (_now != null || was != null) draw();
    _next = Timer(
        Duration(
            seconds: switch (_now) {
          null => was == null ? 3 : 1, // it may be back at once, as another
          // One that is older says all there is, and with each packet.
          final s => s.version.isEmpty ? 1 : 10,
        }),
        _follow);
  }
}
