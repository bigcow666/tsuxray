// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import 'dart:io';
import 'dart:ui' as ui;

import 'package:material_ui/material_ui.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:yamabiko_gui/machines.dart';
import 'package:yamabiko_gui/main.dart';
import 'package:yamabiko_gui/rail.dart';
import 'package:yamabiko_gui/theme.dart';

const String previewDir = String.fromEnvironment('PREVIEW');

Widget sign(StationSign s) => MaterialApp(
    theme: buildTheme(const Look(0, false)),
    home: Scaffold(
        body: Center(
            child: SizedBox(
                width: 720,
                child: RepaintBoundary(key: const Key('sign'), child: s)))));

void main() {
  test('a status says what a move did and what is finishing', () {
    final s = Status.fromJson({
      'active': 'osaka',
      'exits': ['tokyo', 'osaka'],
      'stats': <String, dynamic>{},
      'finishing': [
        {'name': 'tokyo', 'connections': 2}
      ],
      'moved': {'from': 'tokyo', 'to': 'osaka', 'took_ms': 344, 'carried': 2},
    });
    expect(s.finishing, {'tokyo': 2});
    expect(s.moved?['took_ms'], 344);
    expect(
        Status.fromJson({
          'active': 'a',
          'exits': ['a']
        }).finishing,
        isEmpty);
  });

  test('a core that can only move on a restart says so, and that is told apart',
      () async {
    final api = Api('http://127.0.0.1:9301',
        client: MockClient((r) async => http.Response(
            'yamabiko starts on "osaka" the next time it starts', 202)));
    addTearDown(api.close);
    expect(api.switchExit('osaka'), throwsA(isA<RestartNeeded>()));
  });

  test('a move that fails says why, and is not taken for a restart', () async {
    final api = Api('http://127.0.0.1:9301',
        client: MockClient((r) async => http.Response(
            'could not reach nowhere (no session in 20s); still on tokyo',
            502)));
    addTearDown(api.close);
    await expectLater(
        api.switchExit('nowhere'),
        throwsA(predicate(
            (e) => e is! RestartNeeded && '$e'.startsWith('could not reach'))));
  });

  testWidgets('the sign shows a move under way, and what is finishing',
      (tester) async {
    await tester.pumpWidget(sign(const StationSign(
        exits: Exits(['tokyo', 'osaka', 'sendai']),
        active: 'tokyo',
        pending: 'osaka')));
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('Changing to osaka …'), findsOneWidget);

    await tester.pumpWidget(sign(const StationSign(
        exits: Exits(['tokyo', 'osaka', 'sendai']),
        active: 'osaka',
        finishing: {'tokyo': 2})));
    await tester.pump(const Duration(milliseconds: 600));
    expect(find.text('Changing to osaka …'), findsNothing);
    expect(find.text('tokyo · 2 connections finishing'), findsOneWidget);
    expect(find.text('osaka'), findsWidgets);

    await tester.pumpWidget(sign(const StationSign(
        exits: Exits(['tokyo', 'osaka', 'sendai']), active: 'osaka')));
    await tester.pump(const Duration(milliseconds: 600));
    expect(find.textContaining('finishing'), findsNothing);
  });

  testWidgets('pictures of a move', (tester) async {
    tester.view.physicalSize = const Size(900, 400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    Future<void> shoot(String name) => tester.runAsync(() async {
          final b = tester.firstRenderObject<RenderRepaintBoundary>(
              find.byKey(const Key('sign')));
          final img = await b.toImage();
          final bytes = await img.toByteData(format: ui.ImageByteFormat.png);
          File('$previewDir/$name.png')
            ..parent.createSync(recursive: true)
            ..writeAsBytesSync(bytes!.buffer.asUint8List());
        });
    await tester.pumpWidget(sign(const StationSign(
        exits: Exits(['tokyo', 'osaka', 'sendai']),
        active: 'tokyo',
        pending: 'osaka')));
    await tester.pump(const Duration(milliseconds: 700));
    await shoot('move-under-way');
    await tester.pumpWidget(sign(const StationSign(
        exits: Exits(['tokyo', 'osaka', 'sendai']),
        active: 'osaka',
        finishing: {'tokyo': 2})));
    await tester.pump(const Duration(milliseconds: 200));
    await shoot('move-turning-over');
    await tester.pump(const Duration(milliseconds: 600));
    await shoot('move-done');
    await tester.pumpWidget(const SizedBox());
  },
      skip: previewDir
          .isEmpty); // pass --dart-define=PREVIEW=<directory> to draw them
}
