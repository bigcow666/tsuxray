// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import 'dart:async';
import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:window_manager/window_manager.dart';
import 'package:yamabiko_gui/follow.dart';
import 'package:yamabiko_gui/main.dart';
import 'package:yamabiko_gui/theme.dart';

/// A yamabiko that answers a question with the mark of its last answer once
/// it has another, as the real one does.
class Told {
  int bytes = 0;
  final asked = <String>[];
  Completer<void> _news = Completer();
  bool gone = false;

  void say({int more = 0}) {
    bytes += more;
    final n = _news;
    _news = Completer();
    n.complete();
  }

  late final api = Api('http://127.0.0.1:9301', client: MockClient((r) async {
    if (r.url.path != '/status') return http.Response('[]', 200);
    final since = r.url.queryParameters['since'];
    asked.add(since ?? '-');
    while (!gone && since == '$bytes') {
      await _news.future;
    }
    if (gone) throw http.ClientException('refused');
    return http.Response(
        jsonEncode({
          'since': '$bytes',
          'active': 'tokyo',
          'exits': ['tokyo'],
          'version': '310.34',
          'stats': {'bytes_down': bytes, 'bytes_up': 0},
          'servers': []
        }),
        200);
  }));
}

/// A page whose figures move on by themselves, second by second.
class _Moving extends StatefulWidget {
  final void Function() moved;
  const _Moving(this.moved);
  @override
  State<_Moving> createState() => _MovingState();
}

class _MovingState extends State<_Moving> with Follow {
  @override
  Future<String?> ask(String? since) =>
      since == null ? Future.value('a') : Completer<String?>().future;
  @override
  bool still() {
    widget.moved();
    return true;
  }

  @override
  Widget build(BuildContext context) => const SizedBox();
}

void main() {
  testWidgets('unseen, nothing moves, and the memory is given back',
      (tester) async {
    var moved = 0, given = 0;
    await tester.pumpWidget(
        OnScreen(settled: () => given++, child: _Moving(() => moved++)));
    Future<void> seconds(int n) async {
      for (var i = 0; i < n; i++) {
        await tester.pump(const Duration(seconds: 1));
      }
    }

    void window(String event) {
      for (final l in windowManager.listeners) {
        l.onWindowEvent(event);
      }
    }

    await seconds(20);
    expect(moved, inInclusiveRange(18, 20));
    expect(given, 1); // of its start
    window('hide');
    await tester.pump();
    final was = moved;
    await seconds(4);
    expect(given, 1);
    await seconds(20);
    expect((moved, given), (was, 2));
    window('show');
    await tester.pump();
    await seconds(5);
    expect(moved - was, inInclusiveRange(4, 5));
    window('minimize'); // for a moment
    await seconds(2);
    window('restore');
    await seconds(20);
    expect(given, 2);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets(
      'the panel is told when there is something new, and asks nothing while '
      'there is not', (tester) async {
    tester.view.physicalSize = const Size(1200, 1600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final core = Told();
    var now = DateTime(2026, 1, 1);
    Future<void> pass(int ms) async {
      now = now.add(Duration(milliseconds: ms));
      await tester.pump(Duration(milliseconds: ms));
      await tester.pump();
    }

    await tester.pumpWidget(MaterialApp(
        theme: buildTheme(const Look(0, false)),
        home: OnScreen(
            child: HomeShell(
                api: core.api, now: () => now, findLauncher: false))));
    await tester.pump();
    expect(core.asked, ['-']);
    for (var i = 0; i < 20; i++) {
      await pass(1000);
    }
    expect(core.asked, ['-', '0']); // twenty seconds: one question, waiting

    // Traffic: a figure a second, and the next is asked for a second later.
    String down() => tester
        .widgetList<Text>(find.byType(Text, skipOffstage: false))
        .map((t) => t.data ?? t.textSpan?.toPlainText() ?? '')
        .firstWhere((t) => t.contains('Mbit/s') || t.contains('kbit/s'),
            orElse: () => '');
    core.say(more: 1250000);
    await tester.pump();
    for (var i = 0; i < 3; i++) {
      core.say(more: 1250000); // 10 Mbit
      await pass(1000);
    }
    final busy = core.asked.length;
    expect(busy, inInclusiveRange(4, 6));
    expect(down(), isNot(startsWith('0')));

    // It ends: the speeds go to nothing by themselves, and once the strips
    // are empty nothing is done at all.
    await pass(1000);
    await pass(1600);
    expect(core.asked.length, inInclusiveRange(busy, busy + 1));
    final waiting = core.asked.length;
    for (var i = 0; i < 125; i++) {
      await pass(1000);
    }
    expect(core.asked.length, waiting);
    expect(tester.binding.transientCallbackCount, 0);

    // Behind the tray or minimised it does not go on asking; shown it does.
    void window(String event) {
      for (final l in windowManager.listeners) {
        l.onWindowEvent(event);
      }
    }

    var asked = waiting;
    for (final (away, back) in [('hide', 'show'), ('minimize', 'restore')]) {
      window(away);
      await pass(10);
      for (var i = 0; i < 2; i++) {
        core.say(more: 1);
        await pass(3000);
      }
      expect(core.asked.length, asked, reason: away);
      window(back);
      await pass(10);
      expect(core.asked.length, ++asked, reason: back);
      await pass(1000);
      expect(core.asked.length, ++asked, reason: back);
    }

    // yamabiko ends: known at once, and looked for from then on.
    core.gone = true;
    core.say();
    await pass(10);
    for (var i = 0; i < 4; i++) {
      await pass(1000);
    }
    expect(find.textContaining('refused'), findsWidgets);
    core.gone = false;
    await pass(3000);
    await pass(10);
    expect(find.textContaining('refused'), findsNothing);
    await tester.pumpWidget(const SizedBox());
  });
}
