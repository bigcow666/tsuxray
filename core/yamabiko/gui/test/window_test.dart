// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import 'dart:convert';

import 'package:flutter/gestures.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:tray_manager/tray_manager.dart';
import 'package:yamabiko_gui/l10n.dart';
import 'package:yamabiko_gui/main.dart';
import 'package:yamabiko_gui/rail.dart';
import 'package:yamabiko_gui/theme.dart';
import 'package:yamabiko_gui/windowbar.dart';

import 'board_test.dart' show bigWindow, statusJson;

/// A window that only writes down what it was asked.
class FakeWindow {
  /// Its own buttons, where the system gives it some.
  final ValueNotifier<bool>? lights;
  FakeWindow([this.lights]);
  final asked = <String>[];
  final maximized = ValueNotifier<bool>(false);
  late final controls = WindowControls(
    minimize: () => asked.add('minimize'),
    toggleMaximize: () {
      asked.add('toggle');
      maximized.value = !maximized.value;
    },
    close: () => asked.add('close'),
    startDrag: () => asked.add('drag'),
    maximized: maximized,
    lights: lights,
  );
}

Api quietApi() => Api('http://127.0.0.1:9301', client: MockClient((r) async {
      if (r.url.path == '/status') {
        return http.Response(jsonEncode(statusJson()), 200);
      }
      return http.Response('[]', 200);
    }));

void main() {
  tearDown(() => lang.value = Lang.en);

  // The test's font is wider than the panel's: 1600 across leaves the bar
  // the free space a window of the usual size has.
  Future<FakeWindow> open(WidgetTester tester,
      {bool framed = false, ValueNotifier<bool>? lights}) async {
    bigWindow(tester, const Size(1600, 860));
    final w = FakeWindow(lights);
    final api = quietApi();
    addTearDown(api.close);
    await tester.pumpWidget(LangScope(
        child: MaterialApp(
            theme: buildTheme(const Look(0, false)),
            home: HomeShell(
                api: api,
                findLauncher: false,
                window: framed ? null : w.controls))));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    return w;
  }

  testWidgets('the bar has the window\'s buttons in its corner, and they work',
      (tester) async {
    final w = await open(tester);
    final size = tester.view.physicalSize;
    final close = find.byKey(const ValueKey('window-close'));
    final maximize = find.byKey(const ValueKey('window-maximize'));
    final minimize = find.byKey(const ValueKey('window-minimize'));
    // Flush in the corner, left to right as a title bar has them.
    expect(tester.getTopRight(close), Offset(size.width, 0));
    expect(tester.getTopRight(maximize), tester.getTopLeft(close));
    expect(tester.getTopRight(minimize), tester.getTopLeft(maximize));
    // Clear of what else is in the bar.
    final pill = tester.getRect(find.byType(CorePill));
    final look = tester.getRect(find.byTooltip('Line colour'));
    for (final r in [pill, look]) {
      expect(r.right, lessThanOrEqualTo(tester.getTopLeft(minimize).dx),
          reason: 'the buttons do not lie over $r');
    }

    await tester.tap(minimize);
    await tester.tap(maximize);
    await tester.pump();
    expect(w.asked, ['minimize', 'toggle']);
    // Maximised, the middle button offers to restore.
    expect(find.byTooltip('Restore'), findsOneWidget);
    expect(find.byTooltip('Maximise'), findsNothing);
    await tester.tap(maximize);
    await tester.pump();
    expect(find.byTooltip('Maximise'), findsOneWidget);
    await tester.tap(close);
    expect(w.asked, ['minimize', 'toggle', 'toggle', 'close']);

    lang.value = Lang.zh;
    await tester.pump();
    expect(find.byTooltip('最小化'), findsOneWidget);
    expect(find.byTooltip('关闭'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('the empty bar moves the window; what is on it keeps its clicks',
      (tester) async {
    final w = await open(tester);
    // The free space between the tabs and the pill.
    final lastTab = tester.getRect(find.byType(TopTab).last);
    final pill = tester.getRect(find.byType(CorePill));
    expect(pill.left - lastTab.right, greaterThan(40),
        reason: 'there is free bar to take hold of');
    final free = Offset((lastTab.right + pill.left) / 2, lastTab.center.dy);
    await tester.dragFrom(free, const Offset(60, 20));
    expect(w.asked, ['drag']);
    // The logo is part of the bar's free space too.
    await tester.dragFrom(tester.getCenter(find.byKey(const ValueKey('logo'))),
        const Offset(40, 10));
    expect(w.asked, ['drag', 'drag']);
    // A double click there fills the screen, as on a title bar.
    await tester.tapAt(free);
    await tester.pump(const Duration(milliseconds: 80));
    await tester.tapAt(free);
    await tester.pump(const Duration(milliseconds: 400));
    expect(w.asked, ['drag', 'drag', 'toggle']);

    // A tab takes its click at once: it does not wait to see whether a
    // second click makes it a double one, and does not move the window.
    w.asked.clear();
    await tester.tap(find.widgetWithText(TopTab, 'Log'));
    await tester.pump();
    expect(find.byIcon(Icons.receipt_long_outlined), findsOneWidget);
    expect(tester.widget<TopTab>(find.widgetWithText(TopTab, 'Log')).selected,
        isTrue);
    expect(w.asked, isEmpty);
    // So does the language menu.
    await tester.tap(find.byKey(const ValueKey('lang-menu')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('日本語'), findsOneWidget);
    expect(w.asked, isEmpty);
    await tester.tapAt(const Offset(600, 500), buttons: kPrimaryButton);
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets(
      'on a Mac the bar has room for the system\'s buttons, and no others',
      (tester) async {
    final lights = ValueNotifier<bool>(true);
    final w = await open(tester, lights: lights);
    expect(find.byType(CaptionButtons), findsNothing);
    final logo = find.byKey(const ValueKey('logo'));
    // Three of 14 with 9 between them, from 20 on, and in the middle of the bar.
    expect(tester.getTopLeft(logo).dx, greaterThanOrEqualTo(80 + 10));
    expect(tester.getCenter(logo).dy, 40);
    expect(tester.getRect(find.byTooltip('Line colour')).right,
        greaterThan(tester.view.physicalSize.width - 30),
        reason: 'nothing is kept free at the other end');
    await tester.dragFrom(tester.getCenter(logo), const Offset(40, 10));
    await tester.dragFrom(const Offset(5, 40), const Offset(40, 10));
    await tester.pump(const Duration(milliseconds: 400));
    expect(w.asked, ['drag', 'drag']);
    // With a screen to itself the window has none.
    lights.value = false;
    await tester.pump();
    expect(tester.getTopLeft(logo).dx, 22);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('to quit ends the panel, which to close its window does not',
      (tester) async {
    final asked = <String>[];
    const channel = MethodChannel('window_manager');
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel,
        (c) async {
      asked.add(c.method);
      return null;
    });
    addTearDown(() => tester.binding.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, null));
    await open(tester);
    (tester.state(find.byType(HomeShell)) as TrayListener)
        .onTrayMenuItemClick(MenuItem(key: 'quit'));
    await tester.pump();
    expect(asked, ['destroy']);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('under a title bar of the system\'s the bar has neither',
      (tester) async {
    await open(tester, framed: true);
    expect(find.byKey(const ValueKey('window-close')), findsNothing);
    expect(find.byKey(const ValueKey('window-drag')), findsNothing);
    expect(find.byType(CorePill), findsOneWidget);
    expect(find.byKey(const ValueKey('lang-menu')), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });
}
