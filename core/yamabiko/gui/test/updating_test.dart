// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// A newer release: what of one's own is older becomes it, the others first and
// this machine with its panel last, and nobody is shut out by one that does not
// run.

import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';
import 'package:window_manager/window_manager.dart';
import 'package:yamabiko_gui/core.dart';
import 'package:yamabiko_gui/l10n.dart';
import 'package:yamabiko_gui/main.dart';
import 'package:yamabiko_gui/rail.dart';
import 'package:yamabiko_gui/theme.dart';
import 'package:yamabiko_gui/updating.dart';

import 'board_test.dart'
    show bigWindow, fieldsJson, loadFonts, previewDir, statusJson;

/// The yamabiko beside the panel, where it is not the one that runs.
class Beside extends CoreLauncher {
  final List<String> did;
  String runs;
  Beside(this.did, this.runs) : super('core', 'config', service: true);
  @override
  Future<String> version() async => runs;
  @override
  Future<void> update() async {
    did.add('beside');
    runs = '312.31';
  }
}

/// This machine and the others, each with what it runs.
class Fleet {
  final did = <String>[]; // what each was told, in order
  String here = '312.25', release = '312.31';
  Map<String, String> others = {'rome': '312.25', 'oslo': '312.30'};
  Map<String, int> says = const {}; // what one answers, but 200
  int questions = 0, code = 200;

  // This one's own: it is away for so many questions after it was told, its
  // exit is not there for so many more, and it has yet to let go of itself.
  int away = 2, waits = 2, keeps = 1, runs = 1;
  bool good = true, trying = false;

  late final api = Api('http://127.0.0.1:9301', client: MockClient((r) async {
    var path = r.url.path, at = '';
    if (RegExp(r'^/at/(\w+)(/.*)$').firstMatch(path) case final m?) {
      at = m[1]!;
      path = m[2]!;
      if (says[at] case final code?) return http.Response('$at: no', code);
    }
    if (trying && at.isEmpty && away > 0) {
      away--;
      throw http.ClientException('it begins anew');
    }
    http.Response json(Object? j) => http.Response(jsonEncode(j), 200);
    switch ('${r.method} $path') {
      case 'GET /v1/update':
        if (at.isEmpty) questions++;
        if (code != 200) {
          return http.Response('{"error": "no way there"}', code);
        }
        final v = at.isEmpty ? here : others[at]!;
        return json({'release': release, 'newer': newer(release, v)});
      case 'POST /update':
        did.add(at);
        others[at] = release;
        return json({'release': release, 'straight': true});
      case 'POST /v1/update':
        did.add('here');
        if (here == release) return json({'release': '', 'trial_ms': 0});
        runs++;
        trying = true;
        if (good) here = release;
        return json({'release': release, 'trial_ms': 60000});
      case 'GET /v1/about':
        return json({
          'program': 'yamabiko',
          'version': here,
          'began': '2026-12-27T00:00:0${runs}Z',
          'on_trial': trying && good
        });
      case 'POST /v1/settings/keep':
        if (keeps-- > 0) return http.Response('{"error": "it is open"}', 400);
        did.add('keep');
        return json(const {});
      case 'GET /status':
        final j = statusJson()..['version'] = here;
        if (trying && waits > 0) {
          waits--;
          j['waiting'] = {'name': 'tokyo', 'problem': ''};
        }
        return json({...j, 'active': 'rome.internal'});
      case 'GET /mesh':
        return json({
          'state': 'in',
          'self': 'id-desk',
          'nodes': [
            for (final MapEntry(:key, :value)
                in {'desk': here, ...others}.entries)
              {
                'id': 'id-$key',
                'name': key,
                'can': 'manage',
                'runs': 'tsubasa-tun $value',
                'links': [
                  for (final (i, o) in others.keys.indexed)
                    if (key == 'desk') {'to': 'id-$o', 'rtt_ms': 10 + i}
                ]
              }
          ]
        });
      case 'GET /config/fields':
        return json(fieldsJson);
    }
    return http.Response('[]', 200);
  }));
}

void main() {
  test('a release is newer by its number, within what can speak with it', () {
    expect([
      for (final (a, b) in [
        ('312.31', '312.25'),
        ('313.01', '312.99'),
        ('312.31', '312.25+0ffc736f'),
        ('312.31', '312.31'),
        ('312.25', '312.31'),
        ('320.01', '312.31'),
        ('312.31', '312-dev'),
        ('312.31', '312-try-ab12cd3'),
        ('312.31', ''),
        ('', '312.25'),
      ])
        newer(a, b)
    ], [
      true,
      true,
      true,
      false,
      false,
      false,
      false,
      false,
      false,
      false
    ]);
  });

  late int reopened;
  late DateTime now;
  setUp(() {
    reopened = 0;
    now = DateTime(2026, 12, 27, 12);
    final (open, version, released) =
        (reopenPanel, panelVersion, panelIsReleased);
    reopenPanel = () async => reopened++;
    panelVersion = '312.25';
    panelIsReleased = true;
    addTearDown(() {
      reopenPanel = open;
      panelVersion = version;
      panelIsReleased = released;
    });
  });

  Future<void> settle(WidgetTester tester, [int times = 6]) async {
    for (var i = 0; i < times; i++) {
      now = now.add(const Duration(milliseconds: 300));
      await tester.pump(const Duration(milliseconds: 300));
    }
  }

  Future<void> open(WidgetTester tester, Fleet f, [CoreLauncher? l]) async {
    bigWindow(tester, const Size(1700, 1600));
    addTearDown(f.api.close);
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    await tester.pumpWidget(MaterialApp(
        theme: buildTheme(const Look(0, false)),
        home: HomeShell(
            api: f.api, launcher: l, findLauncher: false, now: () => now)));
    await settle(tester);
  }

  String? says(WidgetTester tester) => tester
      .widgetList<RestartNotice>(find.byType(RestartNotice))
      .firstOrNull
      ?.says;

  Future<void> focus() async {
    for (final l in windowManager.listeners) {
      l.onWindowFocus();
    }
  }

  testWidgets(
      'the others become it, then this one, and the panel is opened again',
      (tester) async {
    final f = Fleet();
    await open(tester, f);
    // The one that this machine goes out at is the last of the others.
    expect(
        says(tester), 'Version 312.31 is out, for oslo, rome, this machine.');
    expect(f.did, isEmpty);
    await tester.tap(find.text('Update'));
    await tester.pump();
    expect(says(tester), startsWith('Updating oslo …  1 / 3'));
    expect(find.text('Update'), findsNothing);
    await settle(tester, 20);
    // It is told to stay once its exit is there, and as often as it takes.
    expect(f.did, ['oslo', 'rome', 'here', 'keep']);
    expect((f.away, f.waits, f.keeps), (0, 0, -1));
    expect(reopened, 1);
    expect(find.text('Service status'), findsOneWidget,
        reason: 'the board stood while it began anew');
  });

  testWidgets('one that fails is said, and does not hold up the others',
      (tester) async {
    final f = Fleet()..says = const {'oslo': 502};
    await open(tester, f);
    await tester.tap(find.text('Update'));
    await settle(tester);
    expect(says(tester), 'oslo could not be updated: no');
    expect(f.did, isEmpty);
    await tester.tap(find.text('Continue'));
    await settle(tester, 20);
    expect(f.did, ['rome', 'here', 'keep']);
    expect(reopened, 1);
  });

  testWidgets('one that does not run here is what it was again, and it says so',
      (tester) async {
    final f = Fleet()
      ..others = {}
      ..good = false;
    await open(tester, f);
    expect(says(tester), 'Version 312.31 is out.');
    await tester.tap(find.text('Update'));
    await settle(tester, 12);
    expect(says(tester), contains('is 312.25 again'));
    expect(f.did, ['here']);
    expect(find.text('Try again'), findsOneWidget);
    expect(reopened, 0);
  });

  testWidgets(
      'a service is updated by itself, and the panel by what is beside it',
      (tester) async {
    final f = Fleet()..others = {};
    await open(tester, f, Beside(f.did, '312.25'));
    await tester.tap(find.text('Update'));
    await settle(tester, 20);
    expect(f.did, ['here', 'keep', 'beside']);
    expect(reopened, 1);
  });

  testWidgets('where yamabiko is it already, the panel alone becomes it',
      (tester) async {
    final f = Fleet()
      ..others = {}
      ..here = '312.31';
    await open(tester, f, Beside(f.did, '312.25'));
    expect(says(tester), 'Version 312.31 is out.');
    await tester.tap(find.text('Update'));
    await settle(tester);
    expect(f.did, ['here', 'beside']);
    expect(reopened, 1);
  });

  testWidgets('what was not saved is not lost to it', (tester) async {
    final f = Fleet()..others = {};
    await open(tester, f);
    await tester.tap(find.byType(TopTab).last);
    await settle(tester);
    await tester.tap(find.byKey(const ValueKey('to:wire')));
    await settle(tester);
    await tester.enterText(
        find.byWidgetPredicate((w) =>
            w.key is ValueKey<String> &&
            (w.key as ValueKey<String>).value.startsWith('set:max_rate')),
        '30M');
    await tester.pump();
    await tester.tap(find.text('Update'));
    await settle(tester, 20);
    expect(f.did, ['here', 'keep']);
    await focus();
    await tester.pump();
    expect(reopened, 0);
    expect(says(tester), contains('Reopen the panel'));
    await tester.tap(find.text('Reopen'));
    expect(reopened, 1);
  });

  testWidgets('it is asked when the panel opens, and once a day when looked at',
      (tester) async {
    final f = Fleet()..release = '312.25';
    await open(tester, f);
    expect(find.byType(RestartNotice), findsNothing);
    expect(f.questions, 1);
    await focus();
    await settle(tester);
    expect(f.questions, 1);
    f
      ..release = '312.31'
      ..code = 400;
    now = now.add(const Duration(days: 1));
    await settle(tester);
    expect(f.questions, 1, reason: 'nobody has looked at it');
    await focus();
    await settle(tester);
    expect(f.questions, 2);
    expect(find.byType(RestartNotice), findsNothing);
    // No answer is none: it is asked again at the next look.
    f.code = 200;
    await focus();
    await settle(tester);
    expect(f.questions, 3);
    expect(says(tester), startsWith('Version 312.31 is out'));
    // Put away, it does not come back for the same release.
    await tester.tap(find.byTooltip('Later'));
    now = now.add(const Duration(days: 2));
    await focus();
    await settle(tester);
    expect(find.byType(RestartNotice), findsNothing);
  });

  testWidgets('one that cannot become it is not offered it', (tester) async {
    // A phone, one that is not this machine's to see to, and one too old here.
    final f = Fleet()..says = const {'rome': 404, 'oslo': 403};
    await open(tester, f);
    expect(says(tester), 'Version 312.31 is out.');
    await tester.pumpWidget(const SizedBox());
    final old = Fleet()..code = 404;
    await open(tester, old);
    expect(find.byType(RestartNotice), findsNothing);
    await tester.pumpWidget(const SizedBox());
    final built = Fleet()
      ..here = '312-try-ab12cd3'
      ..others = {};
    await open(tester, built, Beside(built.did, '312-try-ab12cd3'));
    expect(find.byType(RestartNotice), findsNothing);
  });

  group('pictures', () {
    setUpAll(loadFonts);
    for (final l in Lang.values) {
      testWidgets('of the strip in ${l.name}', (tester) async {
        lang.value = l;
        addTearDown(() => lang.value = Lang.en);
        final f = Fleet()..says = const {'oslo': 502};
        bigWindow(tester, const Size(1180, 560));
        addTearDown(f.api.close);
        final key = GlobalKey();
        await tester.pumpWidget(RepaintBoundary(
            key: key,
            child: MaterialApp(
                debugShowCheckedModeBanner: false,
                theme: buildTheme(const Look(0, false)),
                home: HomeShell(
                    api: f.api, findLauncher: false, now: () => now))));
        await settle(tester);
        Future<void> shot(String name) => tester.runAsync(() async {
              final image = await (key.currentContext!.findRenderObject()!
                      as RenderRepaintBoundary)
                  .toImage();
              final bytes =
                  await image.toByteData(format: ui.ImageByteFormat.png);
              File('$previewDir/update-$name-${l.name}.png')
                ..parent.createSync(recursive: true)
                ..writeAsBytesSync(bytes!.buffer.asUint8List());
            });
        await tester.runAsync(() => precacheImage(
            const AssetImage('assets/logo.png'),
            tester.element(find.byType(HomeShell))));
        await tester.pump();
        await shot('1-out');
        await tester.tap(find.byIcon(Icons.restart_alt));
        await tester.pump(const Duration(milliseconds: 200));
        await shot('2-wrong');
        await tester.tap(find.byIcon(Icons.restart_alt));
        await settle(tester, 2);
        await shot('3-here');
        await settle(tester, 20);
        await tester.pumpWidget(const SizedBox());
      });
    }
  }, skip: previewDir.isEmpty ? 'draws pictures (PREVIEW)' : false);
}
