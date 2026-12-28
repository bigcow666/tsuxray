// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// While no yamabiko runs its configuration is there to be looked at all the
// same: the program beside the panel says what it has.

import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';
import 'package:yamabiko_gui/core.dart';
import 'package:yamabiko_gui/l10n.dart';
import 'package:yamabiko_gui/main.dart';
import 'package:yamabiko_gui/rail.dart';
import 'package:yamabiko_gui/theme.dart';

import 'board_test.dart'
    show bigWindow, fieldsJson, loadFonts, previewDir, statusJson;

Map<String, dynamic> config(List<String> servers) => {
      ...fieldsJson,
      'exits': const <String>[],
      'nodes': const <String>[],
      'node_specs': [
        for (final (i, n) in servers.indexed)
          {
            'name': n,
            'server': '203.0.113.${i + 7}:15300',
            'password': 'pw',
            'transport': 'udp'
          }
      ],
      'active': servers[1],
      'apps_direct': ['steam.exe'],
      'route_rules': ['suffix,example.com,proxy'],
    };

/// yamabiko beside the panel, which runs once it is started.
class Rests extends CoreLauncher {
  bool runs = false;
  int read = 0;
  Rests() : super('core', 'config');

  @override
  Future<Map<String, dynamic>> fields() async {
    read++;
    return config(['tokyo', 'osaka', 'sendai']);
  }

  @override
  Future<String> text() async => 'active = "osaka"\n';
  @override
  Future<CoreLauncher> start() async {
    runs = true;
    return this;
  }
}

void main() {
  late Rests core;
  late Api api;
  setUp(() {
    core = Rests();
    api = Api('http://127.0.0.1:9301', launcher: core,
        client: MockClient((r) async {
      if (!core.runs) throw http.ClientException('connection refused');
      return http.Response(
          jsonEncode(switch (r.url.path) {
            '/status' => statusJson(),
            '/config/fields' => config(['tokyo', 'osaka', 'sendai', 'nara']),
            _ => const [],
          }),
          200);
    }));
  });

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 200));
    }
  }

  final whole = GlobalKey();
  Future<void> open(WidgetTester tester,
      [Size size = const Size(1700, 1400)]) async {
    bigWindow(tester, size);
    addTearDown(api.close);
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    await tester.pumpWidget(RepaintBoundary(
        key: whole,
        child: MaterialApp(
            debugShowCheckedModeBanner: false,
            theme: buildTheme(const Look(0, false)),
            home: HomeShell(api: api, launcher: core, findLauncher: false))));
    await settle(tester);
  }

  Future<void> go(WidgetTester tester, int tab) async {
    await tester.tap(find.byType(TopTab).at(tab));
    await settle(tester);
  }

  bool may(WidgetTester tester, String what) =>
      tester
          .widget<ButtonStyleButton>(find.ancestor(
              of: find.text(what),
              matching: find.byWidgetPredicate((w) => w is ButtonStyleButton)))
          .onPressed !=
      null;
  final notice = find.byType(RestartNotice);

  testWidgets('the servers are there, and which it starts on', (tester) async {
    await open(tester);
    expect([
      for (final t in tester.widgetList<ServiceTile>(find.byType(ServiceTile)))
        (t.name, t.inUse)
    ], [
      ('tokyo', false),
      ('osaka', true),
      ('sendai', false)
    ]);
    expect(find.text('3'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
    expect(core.read, 1, reason: 'it is not read again and again');
    expect(notice, findsNothing, reason: 'the board says it itself');
  });

  testWidgets('the settings are read, and not changed until it runs',
      (tester) async {
    await open(tester);
    await go(tester, 7);
    expect(find.text('sendai'), findsOneWidget);
    expect(find.text('nara'), findsNothing);
    expect(notice, findsOneWidget);
    expect(may(tester, 'Save'), isFalse);
    // What is pressed there does nothing, but the sections are gone through.
    final marks = find.byIcon(Icons.radio_button_unchecked);
    await tester.tap(marks.first, warnIfMissed: false);
    await settle(tester);
    expect(marks, findsNWidgets(2));
    expect(tester.widget<TopTab>(find.byType(TopTab).at(7)).unsaved, isFalse);
    await tester.tap(find.byKey(const ValueKey('to:wire')));
    await settle(tester);
    expect(find.byKey(const ValueKey('section:wire')), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('to:servers')));
    await settle(tester);
    // The file as it is written is there as well.
    await tester.tap(find.text('Raw TOML'));
    await settle(tester);
    expect(find.text('active = "osaka"\n'), findsOneWidget);
    expect(may(tester, 'Save'), isFalse);
    await tester.tap(find.text('Form'));
    await settle(tester);

    // Started from here, it is read again from the one that runs.
    await tester.tap(find.text('Start service'));
    await settle(tester);
    await tester.pump(const Duration(seconds: 1));
    await settle(tester);
    expect(notice, findsNothing);
    expect(find.text('nara'), findsOneWidget);
    expect(may(tester, 'Save'), isTrue);
    await tester.tap(marks.first);
    await settle(tester);
    expect(find.byIcon(Icons.radio_button_checked), findsOneWidget);
    await go(tester, 0);
    expect(tester.widget<TopTab>(find.byType(TopTab).at(7)).unsaved, isTrue);
  });

  testWidgets('so are the applications and the rules about names',
      (tester) async {
    await open(tester);
    await go(tester, 2);
    expect(find.text('steam.exe'), findsOneWidget);
    expect(notice, findsOneWidget);
    expect((may(tester, 'Save'), may(tester, 'Add app')), (false, false));
    expect(tester.widget<Switch>(find.byType(Switch)).onChanged, isNull);
    expect(find.byType(Draggable<String>), findsNothing);
    await go(tester, 3);
    expect(find.text('example.com'), findsWidgets);
    expect(
        (may(tester, 'Add a rule'), may(tester, 'Save rules')), (false, false));
    await tester.tap(find.text('example.com').first, warnIfMissed: false);
    await tester.pump();
    expect(tester.testTextInput.isVisible, isFalse);
  });

  group('pictures', () {
    setUpAll(loadFonts);
    for (final (name, tab) in [('service', 0), ('settings', 7)]) {
      testWidgets('of $name at rest, in zh', (tester) async {
        lang.value = Lang.zh;
        addTearDown(() => lang.value = Lang.en);
        await open(tester, const Size(1180, 620));
        await tester.runAsync(() => precacheImage(
            const AssetImage('assets/logo.png'),
            tester.element(find.byType(HomeShell))));
        if (tab > 0) await go(tester, tab);
        await tester.pump(const Duration(milliseconds: 500));
        await tester.runAsync(() async {
          final image = await (whole.currentContext!.findRenderObject()!
                  as RenderRepaintBoundary)
              .toImage();
          final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
          File('$previewDir/rest-$name.png')
            ..parent.createSync(recursive: true)
            ..writeAsBytesSync(bytes!.buffer.asUint8List());
        });
      });
    }
  }, skip: previewDir.isEmpty ? 'draws pictures (PREVIEW)' : false);
}
