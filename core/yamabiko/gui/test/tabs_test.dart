// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import 'dart:io';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:yamabiko_gui/l10n.dart';
import 'package:yamabiko_gui/main.dart';
import 'package:yamabiko_gui/rail.dart';
import 'package:yamabiko_gui/theme.dart';

import 'board_test.dart' show bigWindow;

/// Real fonts: the test font gives every letter the same width whatever its
/// weight, and a tab's width is about letters that are wider set bold. Roboto
/// is in the SDK; Segoe UI, the panel's font on Windows, is much wider bold
/// and is there when the tests run on Windows.
Future<List<String>> loadFonts() async {
  Future<bool> load(String family, List<String> files) async {
    final loader = FontLoader(family);
    for (final f in files) {
      final file = File(f);
      if (!file.existsSync()) return false;
      loader.addFont(file.readAsBytes().then((b) => ByteData.view(b.buffer)));
    }
    await loader.load();
    return true;
  }

  final families = <String>[];
  final root = Platform.environment['FLUTTER_ROOT'];
  if (root != null) {
    final dir = '$root/bin/cache/artifacts/material_fonts';
    if (await load('Roboto', [
      '$dir/Roboto-Regular.ttf',
      '$dir/Roboto-Medium.ttf',
      '$dir/Roboto-Bold.ttf'
    ])) {
      families.add('Roboto');
    }
  }
  const win = r'C:\Windows\Fonts';
  if (await load('Segoe UI',
      ['$win\\segoeui.ttf', '$win\\seguisb.ttf', '$win\\segoeuib.ttf'])) {
    families.add('Segoe UI');
  }
  return families;
}

ThemeData themeIn(String family) {
  final t = buildTheme(const Look(0, false));
  return t.copyWith(
      textTheme: t.textTheme.apply(fontFamily: family),
      primaryTextTheme: t.primaryTextTheme.apply(fontFamily: family));
}

double textWidth(String text, String family, FontWeight weight) {
  final p = TextPainter(
      text: TextSpan(
          text: text,
          style:
              TextStyle(fontFamily: family, fontSize: 12, fontWeight: weight)),
      textDirection: TextDirection.ltr)
    ..layout();
  final w = p.width;
  p.dispose();
  return w;
}

void main() {
  tearDown(() => lang.value = Lang.en);

  testWidgets('choosing a tab moves no tab', (tester) async {
    final families = await tester.runAsync(loadFonts) ?? const [];
    if (families.isEmpty) {
      markTestSkipped('no real font to measure with');
      return;
    }
    bigWindow(tester, const Size(1400, 860));
    final api = Api('http://127.0.0.1:9301',
        client: MockClient((r) async => http.Response('[]', 503)));
    addTearDown(api.close);
    for (final family in families) {
      await tester.pumpWidget(LangScope(
          key: ValueKey(family),
          child: MaterialApp(
              theme: themeIn(family),
              home: HomeShell(api: api, findLauncher: false))));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
      // What this font can show: its bold is wider (by much, for Segoe UI),
      // and a short label is narrower than the mark under a chosen tab.
      final wider = textWidth('Connections', family, FontWeight.w700) -
          textWidth('Connections', family, FontWeight.w500);
      expect(wider, greaterThan(0), reason: family);
      if (family == 'Segoe UI') expect(wider, greaterThan(2));
      expect(textWidth('Log', family, FontWeight.w700), lessThan(34));

      final tabs = find.byType(TopTab);
      final count = tester.widgetList(tabs).length;
      expect(count, 7);
      List<Rect> places() =>
          [for (var i = 0; i < count; i++) tester.getRect(tabs.at(i))];
      List<double> icons() => [
            for (var i = 0; i < count; i++)
              tester
                  .getCenter(find.descendant(
                      of: tabs.at(i), matching: find.byType(Icon)))
                  .dx
          ];
      final before = places();
      final iconsBefore = icons();
      for (var i = count - 1; i >= 0; i--) {
        await tester.tap(tabs.at(i));
        // Through the mark's animation, frame by frame, and after it.
        for (var ms = 0; ms <= 400; ms += 40) {
          await tester.pump(Duration(milliseconds: ms == 0 ? 0 : 40));
          expect(tester.widget<TopTab>(tabs.at(i)).selected, isTrue);
          final now = places();
          final iconsNow = icons();
          for (var k = 0; k < count; k++) {
            expect(now[k], before[k],
                reason: '$family: tab $k, with tab $i chosen, $ms ms in');
            expect(iconsNow[k], iconsBefore[k],
                reason: '$family: the icon of tab $k, with tab $i chosen, '
                    '$ms ms in');
          }
        }
      }
    }
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('a tab is as wide as its label set bold, or as its mark',
      (tester) async {
    final families = await tester.runAsync(loadFonts) ?? const [];
    if (families.isEmpty) {
      markTestSkipped('no real font to measure with');
      return;
    }
    Future<double> widthOf(String family, String label, bool selected) async {
      await tester.pumpWidget(MaterialApp(
          theme: themeIn(family),
          home: Scaffold(
              body: Center(
                  child: TopTab(
                      icon: Icons.tune,
                      label: label,
                      selected: selected,
                      onTap: () {})))));
      await tester.pump(const Duration(milliseconds: 300));
      expect(tester.takeException(), isNull, reason: '$family: $label');
      return tester.getSize(find.byType(TopTab)).width;
    }

    for (final family in families) {
      for (final label in ['Log', 'Connections', 'Settings', 'i']) {
        final off = await widthOf(family, label, false);
        final on = await widthOf(family, label, true);
        expect(on, off, reason: '$family: $label');
        // Chosen, the label is bold: it fits between the 16 of padding each
        // side, and the tab is no wider than that takes, or than the mark's
        // 34 takes where the label is shorter.
        final bold = tester.getSize(find.text(label)).width;
        final room = on - 32;
        expect(bold, lessThanOrEqualTo(room), reason: '$family: $label');
        expect(room, lessThanOrEqualTo((bold > 34 ? bold : 34) + 1),
            reason: '$family: $label');
      }
    }
    await tester.pumpWidget(const SizedBox());
  });
}
