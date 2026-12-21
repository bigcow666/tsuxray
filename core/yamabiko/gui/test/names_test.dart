// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:yamabiko_gui/namespage.dart';
import 'package:yamabiko_gui/theme.dart';

import 'board_test.dart' show bigWindow;

NamesReport report({bool enabled = true}) => NamesReport.fromJson({
      'enabled': enabled,
      'stats': {
        'direct': 3,
        'domestic': 40,
        'proxy': 2,
        'foreign': 25,
        'blocked': 7,
        'refused6': 11,
        'routes_direct': 2,
        'routes_tunnel': 1,
        'probes': 19,
        'by_site': 12,
        'rechecked': 3,
        'corrected': 1,
      },
      'recent': [
        {
          'at': '2026-12-12T06:00:00Z',
          'name': 'www.bilibili.com',
          'verdict': 'domestic',
          'by': 'probe',
          'asked': 'domestic',
          'addrs': ['175.4.62.127'],
          'count': 4
        },
        {
          'at': '2026-12-12T05:59:00Z',
          'name': 'cdn.example.com',
          'verdict': 'direct',
          'by': 'suffix,example.com,direct',
          'routed': 'direct',
          'addrs': ['203.0.113.4'],
          'count': 1
        },
        {
          'at': '2026-12-12T05:58:30Z',
          'name': 'cdn.bilibili.com',
          'verdict': 'foreign',
          'by': 'probe',
          'asked': 'tunnel',
          'note': 'its site is served domestically, this name is not',
          'addrs': ['203.0.113.9'],
          'count': 1
        },
        {
          'at': '2026-12-12T05:58:00Z',
          'name': 'ads.example',
          'verdict': 'block',
          'by': 'domain,ads.example,block',
          'count': 1
        },
      ],
    });

class Fake {
  NamesReport rep = report();
  Map<String, dynamic> fields = {
    'route_rules': [
      'cidr,8.8.8.0/24,direct',
      'domain-suffix,example.com,direct',
      'keyword,tracker,reject'
    ],
    'names_auto': true,
  };
  final saved = <Map<String, dynamic>>[];
  int restarts = 0;
  final tried = <String>[];

  Widget page() => MaterialApp(
      theme: buildTheme(const Look(0, false)),
      home: Scaffold(
          body: NamesView(
        report: () async => rep,
        tryName: (n) async {
          tried.add(n);
          return n.endsWith('example.com')
              ? ('direct', 'suffix,example.com,direct')
              : ('', '');
        },
        getFields: () async => Map<String, dynamic>.from(fields),
        saveFields: (f) async {
          saved.add(f);
          fields = Map<String, dynamic>.from(f);
          return 'saved 900 bytes; the rules about names took effect at once';
        },
        onSaved: () => restarts++,
      )));
}

void main() {
  test('rules about names are read in the words lists use, and merged back',
      () {
    expect(NameRule.parse('DOMAIN-SUFFIX, example.com ,Reject')?.line,
        'suffix,example.com,block');
    expect(NameRule.parse('full,www.example.com,direct')?.line,
        'domain,www.example.com,direct');
    expect(NameRule.parse('cidr,8.8.8.0/24,direct'), isNull);
    expect(NameRule.parse('suffix,example.com'), isNull);
    expect(
        mergeRules([
          'suffix,old.example,direct',
          'cidr,10.0.0.0/8,direct',
          '',
          'ip-cidr,8.8.8.0/24,proxy'
        ], [
          NameRule('keyword', 'tracker', 'block'),
          NameRule('suffix', '  ', 'direct'), // nothing written in it: left out
        ]),
        [
          'cidr,10.0.0.0/8,direct',
          'ip-cidr,8.8.8.0/24,proxy',
          'keyword,tracker,block'
        ]);
    expect(verdictWords('domestic'), ('Direct', false));
    expect(verdictWords('foreign'), ('Tunnel', true));
    expect(verdictWords(''), ('As its address', null));
    expect(reason('domestic', 'probe'), 'served domestically, by a probe');
    expect(reason('direct', 'suffix,example.com,direct'),
        'rule suffix,example.com,direct');
    expect(reason('domestic', 'site'),
        'served domestically, as the rest of its site');
    expect(reason('foreign', 'site'),
        'served from abroad, as the rest of its site');
  });

  testWidgets('the page shows the counts, what became of names and why',
      (tester) async {
    bigWindow(tester, const Size(1180, 1400));
    final f = Fake();
    await tester.pumpWidget(f.page());
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    String figure(String label) => tester
        .widget<RichText>(find
            .descendant(
                of: find
                    .ancestor(
                        of: find.text(label), matching: find.byType(Container))
                    .first,
                matching: find.byType(RichText))
            .at(1))
        .text
        .toPlainText();
    expect(figure('Direct'), startsWith('43'));
    expect(figure('Tunnel'), startsWith('27'));
    expect(find.text('40 sorted by a probe'), findsOneWidget);
    expect(find.text('2 out, 1 in'), findsOneWidget);
    expect(
        find.text(
            '12 names went as their site · 3 answers checked, 1 put right'),
        findsOneWidget);
    expect(
        find.text(
            'served from abroad, by a probe · its site is served domestically, '
            'this name is not · 203.0.113.9'),
        findsOneWidget);
    expect(find.text('www.bilibili.com'), findsOneWidget);
    expect(find.text('served domestically, by a probe · 175.4.62.127'),
        findsOneWidget);
    expect(
        find.text(
            'rule suffix,example.com,direct · a route out of the tunnel · 203.0.113.4'),
        findsOneWidget);
    expect(find.text('Blocked'), findsNWidgets(2)); // the figure, and the badge
    expect(find.text('×4'), findsOneWidget);

    await tester.enterText(
        find.byKey(const ValueKey('try-name')), 'www.example.com');
    await tester.tap(find.text('Ask'));
    await tester.pump();
    expect(f.tried, ['www.example.com']);
    expect(tester.widget<Text>(find.byKey(const ValueKey('tried'))).data,
        'www.example.com: Direct — rule suffix,example.com,direct');
    await tester.enterText(find.byKey(const ValueKey('try-name')), 'new.test');
    await tester.tap(find.text('Ask'));
    await tester.pump();
    expect(tester.widget<Text>(find.byKey(const ValueKey('tried'))).data,
        contains('has not been probed yet'));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('rules are edited and saved into effect, address rules untouched',
      (tester) async {
    bigWindow(tester, const Size(1180, 1400));
    final f = Fake();
    await tester.pumpWidget(f.page());
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    // The two name rules are read, in the editor's words.
    expect(find.byKey(const ValueKey('rule-value-0')), findsOneWidget);
    expect(find.byKey(const ValueKey('rule-value-1')), findsOneWidget);
    expect(find.byKey(const ValueKey('rule-value-2')), findsNothing);
    final save = find.byKey(const ValueKey('save-rules'));
    expect(tester.widget<FilledButton>(save).onPressed, isNull,
        reason: 'nothing changed yet');

    await tester.tap(find.byKey(const ValueKey('add-rule')));
    await tester.pump();
    await tester.enterText(
        find.byKey(const ValueKey('rule-value-2')), 'bilibili.com');
    await tester.pump();
    await tester.tap(save);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(f.saved.single['route_rules'], [
      'cidr,8.8.8.0/24,direct',
      'suffix,example.com,direct',
      'keyword,tracker,block',
      'suffix,bilibili.com,direct',
    ]);
    expect(f.restarts, 0, reason: 'rules take effect without a restart');
    expect(tester.widget<Text>(find.byKey(const ValueKey('names-note'))).data,
        'Saved. The rules are in effect.');

    // Remove one, and save again.
    await tester.tap(find.byTooltip('Remove').first);
    await tester.pump();
    await tester.tap(save);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(f.saved.last['route_rules'], [
      'cidr,8.8.8.0/24,direct',
      'keyword,tracker,block',
      'suffix,bilibili.com,direct'
    ]);

    // Turning probes off is saved at once, and waits for a restart.
    await tester.tap(find.byKey(const ValueKey('names-auto')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(f.saved.last['names_auto'], false);
    expect(f.restarts, 1);
    expect(
        tester.widget<Switch>(find.byKey(const ValueKey('names-auto'))).value,
        isFalse,
        reason: 'the switch shows what was saved');

    // Keeping findings across restarts: off, saved, waits for a restart.
    await tester.tap(find.byKey(const ValueKey('names-remember')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(f.saved.last['names_remember'], false);
    expect(f.restarts, 2);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('with the desk off the page says so and offers to turn it on',
      (tester) async {
    bigWindow(tester);
    final f = Fake()..rep = report(enabled: false);
    await tester.pumpWidget(f.page());
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('Names are not sorted'), findsOneWidget);
    await tester.tap(find.text('Turn it on (takes a restart)'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(f.saved.single['names_enabled'], true);
    expect(f.restarts, 1);
    await tester.pumpWidget(const SizedBox());
  });
}
