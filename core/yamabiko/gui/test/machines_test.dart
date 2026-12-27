// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:material_ui/material_ui.dart';
import 'package:yamabiko_gui/afar.dart';
import 'package:yamabiko_gui/joining.dart';
import 'package:yamabiko_gui/l10n.dart';
import 'package:yamabiko_gui/machines.dart';
import 'package:yamabiko_gui/main.dart';
import 'package:yamabiko_gui/rail.dart';
import 'package:yamabiko_gui/sharing.dart';
import 'package:yamabiko_gui/theme.dart';
import 'package:yamabiko_gui/things.dart';

import 'board_test.dart'
    show
        bigWindow,
        fieldsJson,
        loadFonts,
        logLines,
        previewDir,
        release,
        statusJson;

// Set with --dart-define=CORE_NET=<the control address of a real yamabiko> to
// put the pages over a real network: one of this yamabiko, another, and two
// servers named rome and oslo, all of whose doings are nobody's loss.
const String coreNet = String.fromEnvironment('CORE_NET');

Map<String, dynamic> _node(String name, String can, String runs, String inside,
        Map<String, (double, double, String?)> links,
        {List<String> behind = const [],
        List<String> at = const [],
        required int rank,
        String by = ''}) =>
    {
      'id': 'id-$name',
      'rank': rank,
      'by': by,
      'name': name,
      'can': can,
      'runs': runs,
      'inside': inside,
      'behind': behind,
      'signed_at': at,
      'links': [
        for (final MapEntry(key: to, value: (rtt, loss, by)) in links.entries)
          {
            'to': 'id-$to',
            'rtt_ms': rtt,
            'loss': loss,
            'via': by != null,
            if (by != null && by.isNotEmpty) 'by': by
          }
      ]
    };

/// Six machines as this one, desk, has them: two servers; one at home with a
/// network behind it, and one behind that, reached by way of it alone; one that
/// has gone, whose last word is there still; and one that was taken out.
Map<String, dynamic> meshJson({String self = 'desk'}) => {
      'state': 'in',
      'self': 'id-$self',
      'nodes': [
        _node('laptop', 'open,leave,manage,admit', 'yamabiko 312.25',
            '10.44.7.90', {'desk': (3, 0, null)},
            rank: 6, by: 'home'),
        _node('attic', 'open,leave,manage,admit', 'yamabiko $release',
            '10.18.200.4', {'home': (2.1, 0, null)},
            rank: 5, by: 'home'),
        _node(
            'home',
            'relay,open,leave,manage',
            'yamabiko $release',
            '10.93.14.7',
            {
              'desk': (12.4, 0, null),
              'attic': (0, 0, null),
              'rome': (41, 0, null),
              'oslo': (63, 0.02, null),
              'lin': (52, 0, null)
            },
            behind: ['192.168.1.0/24'],
            rank: 4,
            by: 'desk'),
        _node(
            'desk',
            'open,leave,manage,admit',
            'yamabiko $release',
            '10.61.32.9',
            {
              'home': (12.6, 0, null),
              'rome': (38.2, 0, null),
              'oslo': (81, 0.034, null),
              'attic': (14.8, 0, 'home')
            },
            rank: 2),
        _node('rome', 'relay,exit,leave', 'tsubasa-tun $release', '10.7.120.33',
            {'desk': (38, 0, null), 'oslo': (31, 0, null)},
            at: ['192.0.2.7:15300'], rank: 1),
        _node('oslo', 'relay,exit,leave', 'tsubasa-tun $release', '10.130.2.18',
            {'rome': (30.4, 0, null)},
            at: ['198.51.100.20:15300'], rank: 3, by: 'desk'),
        {'id': 'id-old', 'name': 'old', 'can': 'out', 'links': <Object>[]},
        {
          'id': 'id-lin',
          'name': 'lin-phone',
          'can': '',
          'guest': true,
          'only': [
            {'of': 'home', 'what': ':8096'},
            {'of': 'home', 'what': ':32400'}
          ],
          'links': [
            {'to': 'id-home', 'rtt_ms': 51}
          ]
        },
      ],
      'invitations': [
        {
          'id': 'id-waits',
          'can': 'relay,exit,leave',
          'until': '2026-12-26T09:30:00Z'
        },
        {
          'id': 'id-ticket',
          'can': '',
          'guest': true,
          'until': '2026-12-26T11:00:00Z',
          'only': [
            {'of': 'rome', 'what': '*'}
          ]
        }
      ],
      'shared': [
        {
          'id': 'share-1',
          'state': 'in',
          'machines': [
            {
              'name': 'nas',
              'inside': '10.50.1.2',
              'only': [':5000', '192.168.1.5:445'],
              'rtt_ms': 27.4
            }
          ]
        },
        {'id': 'share-2', 'state': 'coming', 'machines': <Object>[]},
        {'id': 'share-3', 'state': 'late', 'machines': <Object>[]}
      ]
    };

/// The machines, which do what they are asked and say what that was.
class Net {
  final asked = <String>[];
  final bodies = <String, Object?>{};
  String active = 'sendai';
  String mute = ''; // the machine that never answers
  final outs = {'rome': '', 'oslo': '', 'home': 'rome.internal'};
  final exits = ['sendai', 'tokyo', 'rome.internal', 'oslo.internal'];
  Map<String, String> machines = const {}; // which of them are, by a link
  int byLink = 45, checks = 0;
  List<Map<String, dynamic>> lanes = const [];
  var _reads = 0;
  int setCode = 200;
  String setSays = '{"straight":true}';

  /// Whether this machine is in a network, and how one that is asked for
  /// something of it answers.
  String state = 'in';
  int netCode = 200;
  String netSays = '';

  /// What a command says, a piece at a time.
  List<String> says = ['tsubasa://…\n', '[exit status 0]\n'];

  static http.StreamedResponse _json(Object? j, [int code = 200]) =>
      http.StreamedResponse(
          Stream.value(utf8.encode(j is String ? j : jsonEncode(j))), code,
          headers: {'content-type': 'application/json; charset=utf-8'});

  Map<String, dynamic> _status(String at) => {
        ...statusJson(tracks: at == 'desk' && active.isNotEmpty),
        'active': at == 'desk' ? active : outs[at],
        'exits': at == 'desk' ? exits : ['rome.internal', 'oslo.internal'],
        if (at == 'desk' && machines.isNotEmpty) 'machines': machines,
        if (at == 'desk') 'lanes': lanes,
      };

  late final api = Api('http://127.0.0.1:9301',
      client: MockClient.streaming((r, body) async {
    final sent = utf8.decode(await body.toBytes());
    var path = r.url.path, at = 'desk';
    if (RegExp(r'^/at/(\w+)(/.*)$').firstMatch(path) case final m?) {
      at = m[1]!;
      path = m[2]!;
    }
    if (r.method != 'GET') {
      final q = r.url.hasQuery ? '?${Uri.decodeComponent(r.url.query)}' : '';
      asked.add('$at $path$q');
      bodies['$at $path'] = sent.isEmpty
          ? null
          : path == '/qr'
              ? sent
              : jsonDecode(sent);
    }
    final server = at == 'rome' || at == 'oslo';
    if (at == mute) return Completer<http.StreamedResponse>().future;
    if (at == 'attic' && path != '/things') {
      return _json('attic: this machine may not', 403);
    }
    switch (path) {
      case '/mesh' when r.method == 'GET':
        return _json(state == 'in' ? meshJson(self: at) : {'state': state});
      case '/mesh' || '/mesh/new' || '/mesh/join' || '/mesh/leave':
        if (netCode != 200) return _json(netSays, netCode);
        state = {'/mesh/new': 'in', '/mesh/join': 'coming'}[path] ??
            (path == '/mesh/leave' ? 'off' : state);
        final ask = bodies['$at $path'] as Map?;
        return _json(switch (ask?['do'] ?? path) {
          '/mesh/new' => {'key': 'tsubasa-owner:AAAA-the-key'},
          'invite' => {'Line': invitation},
          'share' => {'Line': shareLine},
          'with' when ask!['who'] == 'id-home' => {
              'With': [
                {'ID': 'id-attic', 'Name': 'attic'},
                {'ID': 'id-laptop', 'Name': 'laptop'}
              ]
            },
          _ => const {}
        });
      case '/v1/about':
        return _json({
          'program': server ? 'tsubasa-tun' : 'yamabiko',
          'version': release,
          'system': 'linux/amd64',
          'began': '2026-12-20T04:00:00Z',
          'on_trial': false,
          if (server) 'out': outs[at],
          if (server) 'out_is_there': true,
        });
      case '/v1/out':
        outs[at] = '${(bodies['$at $path'] as Map)['out']}';
        return _json(const {});
      case '/switch':
        final to = r.url.queryParameters['exit']!;
        if (r.url.queryParameters['lane'] == null) {
          at == 'desk' ? active = to : outs[at] = to;
        }
        return to.isEmpty
            ? _json('yamabiko begins anew, without an exit', 202)
            : _json(_status(at));
      case '/status':
        return _json(_status(at));
      case '/set':
        return _json(setSays, setCode);
      case '/config/fields':
        return _json(fieldsJson);
      case '/v1/settings':
        return _json(settingsJson);
      case '/qr':
        return http.StreamedResponse(
            Stream.value(File('test/qr-sample.png').readAsBytesSync()), 200);
      case '/things':
        return _json({'things': thingsJson[at] ?? const []});
      case '/v1/users':
        _reads++;
        return _json([
          for (final (name, sessions, flows, up, down) in [
            ('', 0, 0, 0, 0),
            ('node id-desk', 1, 14, 700000, 4600000),
            ('node id-home', 1, 2, 30000, 120000),
            ('node id-waits', 1, 0, 0, 0), // an invitation
            ('phone', 1, 6, 90000, 1900000),
            ('tablet', 0, 0, 0, 0),
          ])
            {
              'name': name,
              'sessions': sessions,
              'flows': flows,
              'bytes_from_client': 81000000 + up * _reads,
              'bytes_to_client': name.isEmpty ? 0 : 960000000 + down * _reads,
            }
        ]);
      case '/v1/flows':
        _reads++;
        return _json([
          for (final (user, kind, to, down) in [
            ('node id-desk', 'tcp', 'video.example:443', 3900000),
            ('node id-desk', 'tcp', 'docs.example:443', 24000),
            ('phone', 'tcp', 'music.example:443', 640000),
            ('phone', 'udp', '203.0.113.51:3478', 31000),
          ])
            {
              'user': user,
              'kind': kind,
              'to': to,
              'opened': '2026-12-25T01:00:00Z',
              'bytes_from_client': down ~/ 40 * _reads,
              'bytes_to_client': down * _reads
            }
        ]);
      case '/v1/logs' || '/logs':
        return _json({
          'last': logLines.length,
          'lines': [
            for (final (i, l) in logLines.indexed) {'n': i + 1, 'text': l}
          ]
        });
      case '/v1/run':
        return http.StreamedResponse(
            Stream.fromIterable([for (final s in says) utf8.encode(s)]), 200);
      case '/nodes':
        checks++;
        return _json([
          for (final (name, ms) in [
            for (final e in machines.keys) (e, byLink),
            ('sendai', 61),
            ('tokyo', 56),
            ('rome.internal', 38),
            ('oslo.internal', 81)
          ])
            {'name': name, 'server': '', 'ok': true, 'rtt_ms': ms}
        ]);
    }
    return _json(const {});
  }));

  Future<void> open(WidgetTester tester,
      {Size size = const Size(1180, 860),
      Look l = const Look(0, false)}) async {
    bigWindow(tester, size);
    systemName = 'study.lan';
    addTearDown(api.close);
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    await tester.pumpWidget(RepaintBoundary(
        key: whole,
        child: MaterialApp(
            debugShowCheckedModeBanner: false,
            theme: buildTheme(l),
            home: HomeShell(api: api, findLauncher: false))));
    await settle(tester);
    await tester.tap(find.byType(TopTab).at(1));
    await settle(tester);
  }
}

const shareLine = 'tsubasa-share:bXkgbmFzLCBvbmUgcG9ydCwgb25lIGRheSwgYW5kIG'
    '5vdGhpbmcgZWxzZSBvZiBpdCBhdCBhbGwgZm9yIHdob2V2ZXIgaGFzIHRoaXMgbGluZQ';
const invitation = 'tsubasa-join:hG2dV0pXo3m1cQ9sYk7bT4wRz8uNf6eLaJxC5iPqHvM'
    'KdS2gB1tEoU0yWnZr3lF9jA7k5Xq4c8VbTmHsPeRiD6uGwNzOyLfC1aQ2x3IvJ7KpM5'
    'rBtYhS9dEgU4nWoZ8lF6jAkXcVqTmHbPeRsDiGuNwOzLyCfQaIxJvKpMrBtYh';

const thingsJson = {
  'desk': [
    {'port': 11434, 'program': 'ollama', 'speaks': 'http'}
  ],
  'home': [
    {'port': 22, 'program': 'sshd', 'speaks': 'ssh'},
    {'port': 139, 'program': 'smbd'},
    {'port': 445, 'program': 'smbd', 'speaks': 'smb'},
    {'port': 3389, 'program': 'svchost', 'speaks': 'rdp'},
    {'port': 5357, 'program': 'System'},
    {
      'port': 8096,
      'program': 'jellyfin',
      'speaks': 'http',
      'title': 'Jellyfin'
    },
    {'port': 32400, 'program': 'photos', 'speaks': 'https', 'title': 'Immich'}
  ],
  'attic': [
    {
      'port': 8123,
      'program': 'python3',
      'speaks': 'http',
      'title': 'Home Assistant'
    }
  ],
  'rome': [
    {'port': 22, 'program': 'sshd', 'speaks': 'ssh'},
    {'port': 443, 'program': 'grafana', 'speaks': 'https', 'title': 'Grafana'}
  ],
  'oslo': [
    {'port': 2222, 'program': 'sshd', 'speaks': 'ssh'}
  ],
  'nas': [
    {'port': 5000, 'program': 'nginx', 'speaks': 'http', 'title': 'Photos'}
  ],
};

const settingsJson = {
  'settings': [
    {
      'name': 'cc',
      'value': 'false',
      'default': 'false',
      'usage': 'pace what goes as packets',
      'bool': true
    },
    {
      'name': 'fec',
      'value': 'true',
      'default': 'false',
      'usage': 'repairs',
      'bool': true
    },
    {
      'name': 'gateway',
      'value': 'true',
      'default': 'false',
      'usage': 'the way on to the internet',
      'bool': true
    },
    {
      'name': 'idle',
      'value': '2m0s',
      'default': '2m0s',
      'usage': 'how long a session may say nothing before it is let go'
    },
    {
      'name': 'listen',
      'value': ':15300',
      'default': '',
      'usage': 'the address to listen on'
    },
    {
      'name': 'look-site',
      'value': '',
      'default': '',
      'usage': 'the site to stand for'
    },
    {
      'name': 'max-rate',
      'value': '',
      'default': '',
      'usage': 'the most it sends to a client'
    },
    {
      'name': 'multi',
      'value': 'true',
      'default': 'false',
      'usage': 'several clients, each at an address of its own',
      'bool': true
    },
    {
      'name': 'paths',
      'value': '4',
      'default': '1',
      'usage': 'how many ways of the network a session uses at once'
    },
    {
      'name': 'streams',
      'value': 'true',
      'default': 'false',
      'usage': 'streams',
      'bool': true
    },
    {
      'name': 'transport',
      'value': 'udp',
      'default': 'udp',
      'usage': 'what carries the tunnel'
    },
    {
      'name': 'tun',
      'value': 'tsub0',
      'default': 'tsubasa0',
      'usage': 'the name of the adapter',
      'fixed':
          'it is given on the command line, which goes before the configuration file'
    },
  ]
};

final whole = GlobalKey();
Finder key(String k) => find.byKey(ValueKey(k));

Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 60));
  }
}

Future<void> tap(WidgetTester tester, String k) async {
  await tester.ensureVisible(key(k));
  await tester.pump();
  await tester.tap(key(k));
  await settle(tester);
}

/// What is written in a part of the page, from left to right.
List<String> said(WidgetTester tester, String k) => tester
    .widgetList<Text>(find.descendant(of: key(k), matching: find.byType(Text)))
    .map((t) => t.data ?? t.textSpan!.toPlainText())
    .where((s) => s.isNotEmpty)
    .toList();

void main() {
  test(
      'the ways there are: what a machine finds itself, then by each that hands on',
      () {
    final n = Machines.fromJson(meshJson());
    expect([for (final m in n.all) m.name],
        ['desk', 'home', 'attic', 'rome', 'oslo', 'laptop']);
    expect(
        n.there,
        {
          for (final m in ['desk', 'home', 'attic', 'rome', 'oslo', 'lin'])
            'id-$m'
        },
        reason: 'the last word of one gone is of then');
    expect([for (final g in n.guests) g.name], ['lin-phone']);
    List<(String, String, int)> to(String from, String name) => [
          for (final j in n.journeys(n.named(from)!, n.named(name)!))
            (
              j.by,
              j.legs.map((l) => '${l.$2.round()} ${l.$1}').join(', '),
              j.ms.round()
            )
        ];
    expect(to('desk', 'oslo'), [
      ('', '81 oslo', 81),
      ('rome', '38 rome, 31 oslo', 69),
      ('home', '13 home, 63 oslo', 76),
    ]);
    // One reached by another alone is drawn by it; and nothing goes by a
    // machine that is itself reached so, nor by one that hands nothing on.
    expect(to('desk', 'attic'), [
      ('', '13 home, 2 attic', 15),
      ('home', '13 home, 2 attic', 15),
    ]);
    expect(insideExit('rome>oslo.internal'), ('oslo', 'rome'));
    expect(insideExit('oslo.internal'), ('oslo', ''));
    expect(insideExit('sendai'), isNull);
    expect(exitInside('oslo', 'rome'), 'rome>oslo.internal');
  });

  test('an exit is one, however it is reached', () {
    const e = Exits(['Rome', 'tokyo=192.0.2.9:1', 'oslo.internal'],
        {'Rome': 'rome', 'gone': 'x'});
    expect([
      for (final s in [
        '',
        'Rome',
        'rome.internal',
        'oslo>rome.internal',
        'tokyo=192.0.2.9:1',
        'oslo.internal',
        'rome>oslo.internal'
      ])
        (e.plain(s), e.machine(s), e.words(s))
    ], [
      ('', null, 'Direct'),
      ('Rome', 'rome', 'Rome'),
      ('Rome', 'rome', 'Rome · Automatic'),
      ('Rome', 'rome', 'Rome via oslo'),
      ('tokyo=192.0.2.9:1', null, 'tokyo'),
      ('oslo.internal', 'oslo', 'oslo.internal'),
      ('oslo.internal', 'oslo', 'oslo.internal via rome'),
    ]);
    expect(e.onlyInside, isFalse);
    expect(const Exits(['oslo.internal']).onlyInside, isTrue);
  });

  test('an address is one with the port left out as well', () {
    expect([
      for (final s in [
        '192.0.2.7',
        ' 192.0.2.7:443 ',
        '2001:db8::7',
        '[2001:db8::7]:443',
        'host.example:443',
        '192.0.2.7:0',
        '192.0.2:443',
        ''
      ])
        atPort(s)
    ], [
      '192.0.2.7:15300',
      '192.0.2.7:443',
      '[2001:db8::7]:15300',
      '[2001:db8::7]:443',
      null,
      null,
      null,
      null
    ]);
  });

  test('a command line is taken apart by its spaces, but between quotes', () {
    expect(words('  -link 192.0.2.7   -config "/etc/my file.toml" '),
        ['-link', '192.0.2.7', '-config', '/etc/my file.toml']);
    expect(words("-name='a b' ''"), ['-name=a b', '']);
    expect(words('   '), isEmpty);
  });

  testWidgets(
      'each machine is a row: how far it is, what it runs, what is behind it, '
      'and where it goes out', (tester) async {
    final net = Net()..active = 'rome>oslo.internal';
    await net.open(tester);
    expect(said(tester, 'machine:desk'),
        ['desk', 'This machine', 'oslo.internal', 'via rome', 'ollama']);
    expect(said(tester, 'machine:home'), [
      '13',
      'home',
      'yamabiko $release',
      'Relay',
      '192.168.1.0/24',
      'rome.internal',
      'Jellyfin',
      'Immich',
      'Shared folders',
      'Remote desktop',
      'SSH',
      '+2'
    ]);
    // By way of another alone; and this one may not see to it.
    expect(said(tester, 'machine:attic'), [
      '15',
      'attic',
      'yamabiko $release · via home',
      'Cannot be managed from this machine.',
      'Home Assistant'
    ]);
    expect(said(tester, 'machine:oslo'), [
      '81',
      'oslo',
      'Server $release · 3 % lost',
      'Relay',
      'Exit',
      'Direct',
      'SSH'
    ]);
    expect(said(tester, 'machine:laptop'),
        ['Offline', 'laptop', 'yamabiko 312.25']);
    expect(key('machine:old'), findsNothing);
    expect(find.text('5 of 6 online'), findsOneWidget);
    final tops = [
      for (final n in ['desk', 'home', 'attic', 'rome', 'oslo', 'laptop'])
        tester.getTopLeft(key('machine:$n')).dy
    ];
    expect(tops, [...tops]..sort());
    // One that is not seen to from here has no page, nor has one that is gone.
    for (final n in ['attic', 'laptop']) {
      await tester.tap(find.text(n));
      await settle(tester);
      expect(key('afar-back'), findsNothing);
    }
    await tester.tap(find.text('desk'));
    await settle(tester);
    expect(find.text('Service status'), findsOneWidget);
  });

  testWidgets(
      'any of them is had to go out at one, by way of another, where the row is',
      (tester) async {
    final net = Net();
    await net.open(tester);
    await tap(tester, 'out:desk');
    expect(find.text('Exit for this machine'), findsOneWidget);
    // An exit that is no machine has one way, and is chosen as it was.
    expect(said(tester, 'way:sendai'), containsAll(['In use', 'sendai']));
    await tap(tester, 'to:oslo.internal');
    expect(said(tester, 'way:oslo.internal').first, '81 ms');
    expect(said(tester, 'way:rome>oslo.internal'),
        containsAll(['69 ms', '38', 'rome', '31', 'oslo', 'Fastest']));
    expect(said(tester, 'way:home>oslo.internal').first, '76 ms');
    await tap(tester, 'way:rome>oslo.internal');
    expect(net.asked, ['desk /switch?exit=rome>oslo.internal']);
    expect(said(tester, 'out:desk'), ['oslo.internal', 'via rome']);

    // Another yamabiko is told the same, and a server where its clients go.
    net.asked.clear();
    await tap(tester, 'out:home');
    await tap(tester, 'to:oslo.internal');
    await tap(tester, 'way:rome>oslo.internal');
    expect(net.asked, ['home /switch?exit=rome>oslo.internal']);
    expect(said(tester, 'out:home'), ['oslo.internal', 'via rome']);
    net.asked.clear();
    await tap(tester, 'out:rome');
    expect(find.text('Exit for the clients of rome'), findsOneWidget);
    expect(key('to:rome.internal'), findsNothing);
    expect(said(tester, 'way:'), contains('In use'));
    await tap(tester, 'to:oslo.internal');
    await tap(tester, 'way:home>oslo.internal');
    expect(net.asked, ['rome /v1/out']);
    expect(net.bodies['rome /v1/out'], {'out': 'home>oslo'});
    expect(said(tester, 'out:rome'), ['oslo.internal', 'via home']);
    await tap(tester, 'out:rome');
    await tap(tester, 'to:');
    await tap(tester, 'way:');
    expect(net.bodies['rome /v1/out'], {'out': ''});
    // The one there is already is not asked for again.
    net.asked.clear();
    await tap(tester, 'out:rome');
    await tap(tester, 'way:');
    expect(net.asked, isEmpty);
  });

  testWidgets('a machine that says nothing is said to, in words',
      (tester) async {
    await (Net()..mute = 'oslo').open(tester);
    await tester.pump(const Duration(seconds: 13));
    await settle(tester);
    expect(said(tester, 'machine:oslo').last, 'no answer');
    expect(find.textContaining('Exception'), findsNothing);
    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(seconds: 100));
  });

  testWidgets('what there is on a machine is opened, or copied, with one tap',
      (tester) async {
    final run = <(String, List<String>)>[], was = startProgram;
    startProgram = (exe, args) async => run.add((exe, args));
    addTearDown(() => startProgram = was);
    await Net().open(tester, size: const Size(1180, 1200));
    await tap(tester, 'thing:home:8096');
    await tap(tester, 'thing:home:32400');
    await tap(tester, 'thing:rome:443');
    expect([
      for (final (_, args) in run) args.single
    ], [
      'http://home.internal:8096/',
      'https://home.internal:32400/',
      'https://rome.internal/'
    ]);
    await tap(tester, 'thing:oslo:2222');
    expect(find.text('Copied: ssh -p 2222 oslo.internal'), findsOneWidget);
    expect(run, hasLength(3), reason: 'nothing here is sure to open that');
    await tap(tester, 'things:home');
    expect(find.textContaining('5357', findRichText: true), findsOneWidget);
  });

  test('a port or an address is what a person means by one', () {
    expect([
      for (final s in [
        '8080',
        ':8080',
        'udp:5353',
        ' 192.168.1.5:445 ',
        '[fd00::5]:445',
        '192.168.1.5',
        'nas',
        '70000',
        ''
      ])
        grantOf(s)
    ], [
      ':8080',
      ':8080',
      'udp::5353',
      '192.168.1.5:445',
      '[fd00::5]:445',
      null,
      null,
      null,
      null
    ]);
  });

  testWidgets('some of what is on a machine is given to somebody else',
      (tester) async {
    final net = Net();
    await net.open(tester, size: const Size(1180, 1200));
    // Those that have some already are no machines of this network.
    expect(find.text('5 of 6 online'), findsOneWidget);
    expect(key('machine:lin-phone'), findsNothing);
    await tap(tester, 'share:home');
    bool may() =>
        tester.widget<ButtonStyleButton>(key('share-go')).onPressed != null;
    expect(may(), isFalse, reason: 'nothing is ticked');
    await tap(tester, 'share::8096');
    final other = find.descendant(
        of: key('share-other'), matching: find.byType(TextField));
    await tester.ensureVisible(other);
    await tester.enterText(other, '192.168.1.5:445, nonsense');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await settle(tester);
    expect(tester.widget<Text>(key('share-wrong')).data, contains('nonsense'));
    expect(may(), isFalse);
    await tester.tap(find.descendant(
        of: find.widgetWithText(InputChip, 'nonsense'),
        matching: find.byTooltip('Delete')));
    await settle(tester);
    await tap(tester, 'share-go');
    expect(net.bodies['desk /mesh'], {
      'do': 'share',
      'only': [
        {'of': 'home', 'what': ':8096'},
        {'of': 'home', 'what': '192.168.1.5:445'}
      ]
    });
    expect(tester.widget<SelectableText>(key('ticket-line')).data, shareLine);
    expect(net.bodies['desk /qr'], shareLine);
    await tester.tap(find.text('Close'));
    await settle(tester);

    // More for one who has some already takes no ticket.
    await tap(tester, 'share:home');
    await tap(tester, 'share::445');
    await tap(tester, 'share-to');
    await tester.tap(find.text('lin-phone').last);
    await settle(tester);
    await tap(tester, 'share-go');
    expect(net.bodies['desk /mesh'], {
      'do': 'change',
      'who': 'id-lin',
      'only': [
        {'of': 'home', 'what': ':8096'},
        {'of': 'home', 'what': ':32400'},
        {'of': 'home', 'what': ':445'}
      ]
    });
    expect(key('share-go'), findsNothing);
  });

  testWidgets('who has what is listed, and it is taken back there',
      (tester) async {
    final net = Net();
    await net.open(tester, size: const Size(1180, 1200));
    expect(said(tester, 'guest:id-lin'),
        ['lin-phone', 'Jellyfin · home', 'Immich · home', 'Stop sharing']);
    expect(
        said(tester, 'guest:id-ticket').skip(2), ['Exit · rome', 'Withdraw']);
    await tester.ensureVisible(key('guest:id-lin'));
    await tester.tap(find.descendant(
        of: key('given:id-lin:home:32400'),
        matching: find.byIcon(Icons.close)));
    await settle(tester);
    expect(net.bodies['desk /mesh'], {
      'do': 'change',
      'who': 'id-lin',
      'only': [
        {'of': 'home', 'what': ':8096'}
      ]
    });
    await tap(tester, 'end:id-lin');
    await tap(tester, 'stop-go');
    expect(net.bodies['desk /mesh'],
        {'do': 'out', 'who': 'id-lin', 'stay': <String>[]});
    await tap(tester, 'end:id-ticket');
    expect(net.bodies['desk /mesh'],
        {'do': 'out', 'who': 'id-ticket', 'stay': <String>[]});
  });

  testWidgets('what others have shared is a line of its own', (tester) async {
    final run = <String>[], was = startProgram;
    startProgram = (exe, args) async => run.add(args.single);
    addTearDown(() => startProgram = was);
    final net = Net();
    await net.open(tester, size: const Size(1180, 1200));
    expect(said(tester, 'shared:nas'),
        ['27', 'nas', 'Photos', '192.168.1.5:445']);
    expect(said(tester, 'shared:share-2'), ['Connecting …']);
    expect(said(tester, 'shared:share-3').single, contains('expired'));
    await tap(tester, 'thing:nas:5000');
    expect(run, ['http://nas.internal:5000/']);
    await tap(tester, 'thing:nas:192.168.1.5:445');
    expect(find.text('Copied: 192.168.1.5:445'), findsOneWidget);
    await tap(tester, 'drop:share-1');
    expect(net.bodies['desk /mesh/leave'], {'shared': 'share-1'});
    await tap(tester, 'receive');
    await tester.enterText(key('receive-line'), ' $shareLine ');
    await settle(tester);
    await tap(tester, 'receive-go');
    expect(net.bodies['desk /mesh/join'], {'line': shareLine, 'name': 'desk'});
  });

  testWidgets('one with no exit but machines may go out by none of them',
      (tester) async {
    final net = Net()..active = 'rome.internal';
    await net.open(tester);
    await tap(tester, 'out:desk');
    expect(key('to:'), findsNothing, reason: 'it has exits of its own');
    await tester.tap(find.text('Cancel'));
    net.exits.removeWhere((e) => !e.endsWith('.internal'));
    await tester.pump(const Duration(seconds: 1));
    await settle(tester);
    net.asked.clear();
    await tap(tester, 'out:desk');
    await tap(tester, 'to:');
    await tap(tester, 'way:');
    await tester.pump(const Duration(milliseconds: 400));
    await settle(tester);
    expect(net.asked, ['desk /switch?exit=']);
    expect(said(tester, 'out:desk'), ['Direct']);
    // Its own page says so, and has nothing of a line there is none of.
    await tester.tap(find.byType(TopTab).at(0));
    await settle(tester);
    expect(tester.widget<Text>(key('station-name')).textSpan!.toPlainText(),
        'Direct');
    expect(find.text('Capacity'), findsNothing);
    expect(key('exit:rome.internal'), findsOneWidget);
    expect(tester.widget<CorePill>(find.byType(CorePill)).reaching, isFalse);
  });

  testWidgets('a machine that has a link as well is one exit, by either way',
      (tester) async {
    final net = Net()
      ..exits.setAll(0, ['Rome', 'sendai', 'tokyo'])
      ..machines = {'Rome': 'rome'}
      ..active = 'Rome';
    await net.open(tester, size: const Size(1180, 1500));
    expect(said(tester, 'out:desk'), ['Rome']);
    await tester.tap(find.byType(TopTab).at(0));
    await settle(tester);
    expect(find.byType(ServiceTile), findsNWidgets(4));
    expect(said(tester, 'exit:Rome'), ['Rome', '45 ms']);
    expect(said(tester, 'exit:oslo.internal'), ['oslo.internal', '81 ms']);
    expect(said(tester, 'route'), ['Non-stop']);
    // Its link's way, those of the network, and the best of them as its own.
    await tap(tester, 'route');
    expect(said(tester, 'to:Rome'), ['Rome', '38 ms']);
    expect(
        said(tester, 'way:Rome'), containsAll(['45 ms', 'Non-stop', 'In use']));
    expect(said(tester, 'way:rome.internal'),
        containsAll(['38 ms', 'Automatic', 'Fastest']));
    expect(key('way:oslo>rome.internal'), findsOneWidget);
    await tap(tester, 'to:oslo.internal');
    expect(find.text('Fastest'), findsOneWidget);
    await tap(tester, 'to:Rome');
    await tap(tester, 'way:rome.internal');
    expect(net.asked, ['desk /switch?exit=rome.internal']);

    expect(find.byType(ServiceTile), findsNWidgets(4));
    expect(said(tester, 'exit:Rome'), ['Rome', '38 ms']);
    expect(tester.widget<ServiceTile>(key('exit:Rome')).inUse, isTrue);
    expect(tester.widget<Text>(key('station-name')).textSpan!.toPlainText(),
        'Rome');
    expect(said(tester, 'route'), ['Automatic']);
    // An exit there was not when they were checked is checked at once.
    final checks = net.checks;
    net.exits.add('attic.internal');
    await tester.pump(const Duration(seconds: 1));
    await settle(tester);
    expect(key('exit:attic.internal'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(net.checks, checks + 1);
  });

  testWidgets('of two ways that are as quick none is called the quickest',
      (tester) async {
    final net = Net()
      ..exits.setAll(0, ['Rome', 'sendai', 'tokyo'])
      ..machines = {'Rome': 'rome'};
    await net.open(tester);
    net.byLink = 39; // as it is when it is looked at, and not as it was
    await tap(tester, 'out:desk');
    await tap(tester, 'to:Rome');
    expect(said(tester, 'way:Rome').first, '39 ms');
    expect(said(tester, 'way:rome.internal').first, '38 ms');
    expect(find.text('Fastest'), findsNothing);
  });

  testWidgets('the service page has a lane and the rest go by way of another',
      (tester) async {
    final net = Net()
      ..active = 'oslo.internal'
      ..lanes = [
        {
          'name': 'media',
          'exit': 'rome>oslo.internal',
          'on': 'rome>oslo.internal'
        }
      ];
    await net.open(tester, size: const Size(1180, 1500));
    await tester.tap(find.byType(TopTab).at(0));
    await settle(tester);
    expect(tester.widget<Text>(key('station-name')).textSpan!.toPlainText(),
        'oslo.internal');
    expect(said(tester, 'route'), ['Automatic']);
    expect(find.text('oslo.internal via rome'), findsOneWidget);
    await tap(tester, 'route:media');
    await tap(tester, 'to:sendai');
    expect(said(tester, 'way:sendai').first, '61 ms');
    await tap(tester, 'way:sendai');
    expect(net.asked, ['desk /switch?exit=sendai&lane=media']);
    await tap(tester, 'route');
    await tap(tester, 'way:home>oslo.internal');
    expect(net.asked.last, 'desk /switch?exit=home>oslo.internal');
    expect(said(tester, 'route'), ['via home']);
    // Where no exit is a machine there is no such thing to choose.
    net
      ..active = 'sendai'
      ..exits.removeWhere((e) => e.endsWith('.internal'));
    await tester.pump(const Duration(seconds: 1));
    await settle(tester);
    expect(key('route'), findsNothing);
    expect(key('route:media'), findsNothing);
  });

  testWidgets(
      'a server is set to what was changed alone, and what came of it is said',
      (tester) async {
    final net = Net();
    await net.open(tester);
    await tester.tap(find.text('rome').first);
    await settle(tester);
    expect(said(tester, 'client:desk').take(2), ['14', 'desk']);
    expect(said(tester, 'client:'), contains('with the shared password'));
    await tap(tester, 'afar:settings');
    Finder field(String name) => find.byWidgetPredicate(
        (w) => w is TextFormField && '${w.key}'.contains('server:$name#'));
    expect(key('server-apply'), findsNothing, reason: 'nothing is changed');
    // One the command line gives is shown, and is not to be typed over.
    await tester.ensureVisible(field('tun'));
    expect(tester.widget<TextFormField>(field('tun')).enabled, isFalse);
    await tester.enterText(field('max-rate'), '200M');
    await settle(tester);
    await tap(tester, 'server:streams');
    await tap(tester, 'server:gateway');
    await tap(tester, 'server:gateway'); // and back: no change
    await tester.enterText(field('paths'), '1'); // what it is without
    await settle(tester);
    expect(find.text('Apply 3 changes'), findsOneWidget);
    await tap(tester, 'server-apply');
    expect(net.asked, ['rome /set']);
    expect(net.bodies['rome /set'],
        {'max-rate': '200M', 'streams': null, 'paths': null});
    expect(find.text('The new settings are in effect.'), findsOneWidget);

    for (final (code, says, shows) in [
      (200, '{"straight":false}', 'check that the new port is open'),
      (
        502,
        'rome: it was not reached again in 1m0s with these settings, and goes back to those before',
        'has returned to the old ones'
      ),
      (
        502,
        'rome: the server would not begin with that: 2026/12/25 02:03:16 tsubasa-tun: invalid -listen',
        'It cannot start with these settings: invalid -listen'
      ),
    ]) {
      net
        ..setCode = code
        ..setSays = says;
      await tester.enterText(field('listen'), ':443$code${says.length}');
      await settle(tester);
      await tap(tester, 'server-apply');
      expect(tester.widget<Text>(key('server-note')).data, contains(shows));
    }
  });

  testWidgets('a server runs its own program, and is stopped by who asked',
      (tester) async {
    final net = Net();
    await net.open(tester);
    await tester.tap(find.text('rome').first);
    await settle(tester);
    await tap(tester, 'afar:commands');
    // The links are of the address the others reach it at.
    await tap(tester, 'ready:-link 192.0.2.7');
    expect(net.bodies['rome /v1/run'], {
      'args': ['-link', '192.0.2.7']
    });
    expect(tester.widget<Text>(key('command-said')).data,
        '\$ tsubasa-tun -link 192.0.2.7\ntsubasa://…\n[exit status 0]\n');
    await tester.enterText(key('command'), 'mesh show "/etc/my net"');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await settle(tester);
    expect(net.bodies['rome /v1/run'], {
      'args': ['mesh', 'show', '/etc/my net']
    });
  });

  testWidgets(
      'another yamabiko has the pages this one has, and takes what is saved '
      'there and then', (tester) async {
    final net = Net();
    await net.open(tester);
    await tester.tap(find.text('home').first);
    await settle(tester);
    expect(find.text('Service status'), findsOneWidget);
    expect(key('afar:machines'), findsNothing);
    // Left for a page of this machine's, it is there still.
    await tester.tap(find.widgetWithText(TopTab, 'Log'));
    await settle(tester);
    expect(key('afar-back').hitTestable(), findsNothing);
    await tester.tap(find.widgetWithText(TopTab, 'Machines'));
    await settle(tester);
    expect(key('afar-back'), findsOneWidget);
    await tap(tester, 'afar:settings');
    // The file as it is written is not for a machine that is somewhere else.
    expect(find.text('Raw TOML'), findsNothing);
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await settle(tester);
    expect(net.asked, ['home /set']);
    expect(find.text('Saved and in effect.'), findsOneWidget);
    expect(find.byType(RestartNotice), findsNothing);
    await tap(tester, 'afar-back');
    expect(key('machine:desk'), findsOneWidget);
  });

  testWidgets('a machine that is with no others begins, or comes in by a line',
      (tester) async {
    final net = Net()..state = 'off';
    await net.open(tester);
    bool can(String k) =>
        tester.widget<ButtonStyleButton>(key(k)).onPressed != null;
    expect(
        tester
            .widget<TextField>(find.descendant(
                of: key('net-name'), matching: find.byType(TextField)))
            .controller!
            .text,
        'study');
    await tester.enterText(key('net-name'), 'My PC');
    await settle(tester);
    expect(find.text('a–z, digits and - only'), findsOneWidget);
    expect((can('net-new'), can('net-join')), (false, false));
    await tester.enterText(key('net-name'), 'desk');
    await settle(tester);
    expect((can('net-new'), can('net-join')), (true, false));
    // What is no invitation is said to be none, and changes nothing.
    net
      ..netCode = 400
      ..netSays = 'mesh: a line that begins with "tsubasa-join:" is wanted';
    await tester.enterText(key('net-line'), ' tsubasa://pw@192.0.2.1:1 ');
    await settle(tester);
    await tap(tester, 'net-join');
    expect(net.bodies['desk /mesh/join'],
        {'line': 'tsubasa://pw@192.0.2.1:1', 'name': 'desk'});
    expect(tester.widget<Text>(key('net-error')).data,
        'Neither an invitation nor a share.');
    net.netCode = 200;
    await tester.enterText(key('net-line'), invitation);
    await settle(tester);
    await tap(tester, 'net-join');
    await tester.pump(const Duration(seconds: 1));
    await settle(tester);
    expect(find.text('Joining …'), findsOneWidget);
    await tap(tester, 'net-clear');
    expect(net.asked.last, 'desk /mesh/leave');
    await tester.pump(const Duration(seconds: 1));
    await settle(tester);

    // Begun here, its key is shown once, and is not gone before it is kept.
    await tester.enterText(key('net-name'), 'desk');
    await settle(tester);
    await tap(tester, 'net-new');
    expect(net.bodies['desk /mesh/new'], {'name': 'desk'});
    expect(find.text('tsubasa-owner:AAAA-the-key'), findsOneWidget);
    expect(can('key-done'), isFalse);
    await tester.tapAt(const Offset(5, 5));
    await settle(tester);
    expect(find.text('tsubasa-owner:AAAA-the-key'), findsOneWidget);
    await tap(tester, 'key-kept');
    await tap(tester, 'key-done');
    expect(find.text('tsubasa-owner:AAAA-the-key'), findsNothing);
  });

  testWidgets('a machine is brought in by a ticket, for one and for today',
      (tester) async {
    final net = Net();
    await net.open(tester);
    await tap(tester, 'net-add');
    net
      ..netCode = 400
      ..netSays =
          'mesh: no machine of the network can be reached from outside: '
              'a new one has nobody to call';
    await tap(tester, 'invite:own');
    expect(tester.widget<Text>(key('invite-error')).data,
        startsWith('No machine in this network can be reached'));
    net.netCode = 200;
    // A server is called where it is, if that is said, and it is an address then.
    await tap(tester, 'invite:server');
    net.asked.clear();
    bool ready() =>
        tester.widget<ButtonStyleButton>(key('invite-go')).onPressed != null;
    expect(ready(), isTrue);
    await tester.enterText(key('invite-at'), 'my server');
    await settle(tester);
    expect(ready(), isFalse);
    await tester.enterText(key('invite-at'), ' 192.0.2.7 ');
    await settle(tester);
    expect(net.asked, isEmpty);
    await tap(tester, 'invite-go');
    expect(net.bodies['desk /mesh'], {
      'do': 'invite',
      'can': 'server',
      'at': ['192.0.2.7:15300']
    });
    expect(find.text('for one machine'), findsOneWidget);
    expect(tester.widget<SelectableText>(key('ticket-line')).data,
        'tsubasa-tun mesh join /etc/tsubasa/mesh $invitation');
    await tester.tap(find.text('Close'));
    await settle(tester);
    await tap(tester, 'net-add');
    await tap(tester, 'invite:own');
    expect(net.bodies['desk /mesh'], {'do': 'invite', 'can': 'own'});
    expect(tester.widget<SelectableText>(key('ticket-line')).data, invitation);
    await tester.tap(find.text('Close'));
    await settle(tester);
    // One that waits is listed, and may be withdrawn.
    expect(said(tester, 'invited:id-waits').first,
        startsWith('Invitation · Server · valid until 12-26'));
    await tap(tester, 'end:id-waits');
    expect(net.bodies['desk /mesh'],
        {'do': 'out', 'who': 'id-waits', 'stay': <String>[]});
  });

  testWidgets(
      'a machine is changed in what was changed alone, and one that came before '
      'takes the key', (tester) async {
    final net = Net();
    await net.open(tester);
    bool can(String k) =>
        tester.widget<ButtonStyleButton>(key(k)).onPressed != null;
    await tap(tester, 'edit:home');
    expect(key('machine-key'), findsNothing);
    expect(can('machine-save'), isFalse, reason: 'nothing is changed');
    await tester.enterText(key('machine-name'), 'nas');
    await settle(tester);
    await tap(tester, 'may:exit');
    final behind = find.descendant(
        of: key('machine-behind'), matching: find.byType(TextField));
    await tester.enterText(behind, '10.1.0.0/16');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await settle(tester);
    net
      ..netCode = 409
      ..netSays = 'mesh: another machine of the network has this name';
    await tap(tester, 'machine-save');
    expect(tester.widget<Text>(key('machine-error')).data,
        'Another machine has this name.');
    net.netCode = 200;
    await tap(tester, 'machine-save');
    final asked = net.bodies['desk /mesh'] as Map;
    expect((asked.remove('can') as String).split(',').toSet(),
        {'relay', 'exit', 'open', 'leave', 'manage'});
    expect(asked, {
      'do': 'change',
      'who': 'id-home',
      'name': 'nas',
      'behind': ['192.168.1.0/24', '10.1.0.0/16']
    });
    expect(key('machine-save'), findsNothing);

    await tap(tester, 'edit:rome'); // the first of all
    await tester.enterText(key('machine-name'), 'roma');
    await settle(tester);
    expect((can('machine-save'), can('machine-out')), (false, false));
    await tester.ensureVisible(key('machine-key'));
    await tester.enterText(key('machine-key'), ' tsubasa-owner:AAAA ');
    await settle(tester);
    await tap(tester, 'machine-save');
    expect(net.bodies['desk /mesh'], {
      'do': 'change',
      'who': 'id-rome',
      'name': 'roma',
      'key': 'tsubasa-owner:AAAA'
    });
    // This one says itself what it is called and where it is reached, and
    // nothing else; and it is not put out here: it leaves.
    await tap(tester, 'edit:desk');
    expect(key('machine-out'), findsNothing);
    expect(tester.widget<CheckboxListTile>(key('may:relay')).onChanged, isNull);
    await tester.enterText(key('machine-name'), 'study');
    await settle(tester);
    await tester.enterText(
        find.descendant(
            of: key('machine-at'), matching: find.byType(TextField)),
        '203.0.113.7:15300');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await settle(tester);
    await tap(tester, 'machine-save');
    expect(net.bodies['desk /mesh'], {
      'do': 'change',
      'who': 'id-desk',
      'name': 'study',
      'at': ['203.0.113.7:15300']
    });
    await tap(tester, 'net-leave');
    await tap(tester, 'leave-go');
    expect(net.asked.last, 'desk /mesh/leave');
  });

  testWidgets('of those that one brought in it is asked which stay',
      (tester) async {
    final net = Net();
    await net.open(tester);
    await tap(tester, 'edit:home');
    await tap(tester, 'machine-out');
    expect(net.bodies['desk /mesh'], {'do': 'with', 'who': 'id-home'});
    expect(find.text('Remove home from the network?'), findsOneWidget);
    expect(key('stay:attic'), findsOneWidget);
    await tap(tester, 'stay:laptop');
    await tap(tester, 'out-go');
    expect(net.bodies['desk /mesh'], {
      'do': 'out',
      'who': 'id-home',
      'stay': ['id-attic']
    });
    // One that brought in nobody goes alone.
    await tap(tester, 'edit:oslo');
    await tap(tester, 'machine-out');
    expect(key('stay:attic'), findsNothing);
    await tap(tester, 'out-go');
    expect(net.bodies['desk /mesh'],
        {'do': 'out', 'who': 'id-oslo', 'stay': <String>[]});
  });

  testWidgets(
      'over real machines: seen, gone out by, set, asked and begun again',
      (tester) async {
    final overrides = HttpOverrides.current;
    HttpOverrides.global = null; // the test binding answers all itself
    addTearDown(() => HttpOverrides.global = overrides);
    if (previewDir.isNotEmpty) await tester.runAsync(loadFonts);
    final api = Api.at(coreNet);
    addTearDown(api.close);
    bigWindow(tester, const Size(1180, 900));
    await tester.pumpWidget(RepaintBoundary(
        key: whole,
        child: MaterialApp(
            debugShowCheckedModeBanner: false,
            theme: buildTheme(const Look(0, false)),
            home: HomeShell(api: api, findLauncher: false))));

    /// Lets real time pass until [ok].
    Future<void> until(String what, bool Function() ok, [int secs = 15]) async {
      for (final w = Stopwatch()..start(); !ok();) {
        expect(w.elapsed.inSeconds, lessThan(secs), reason: 'no $what');
        await tester.runAsync(
            () => Future<void>.delayed(const Duration(milliseconds: 100)));
        await tester.pump(const Duration(milliseconds: 100));
      }
    }

    // Asked beside the panel, by a client of its own: one works by the clock
    // it was made under, and the panel's is the test's.
    late final Api own;
    await tester.runAsync(() async => own = Api.at(coreNet));
    addTearDown(() => own.close());
    Future<T> real<T>(Future<T> Function() ask) async =>
        (await tester.runAsync(ask)) as T;
    bool there(Finder f) => f.evaluate().isNotEmpty;
    Future<void> press(String k) async {
      await until(k, () => there(key(k)));
      await tester.ensureVisible(key(k));
      await tester.tap(key(k));
      await settle(tester);
    }

    Future<void> shot(String name) async {
      if (previewDir.isEmpty) return;
      await tester.pump(const Duration(milliseconds: 500));
      await tester.runAsync(() async {
        final image = await (whole.currentContext!.findRenderObject()!
                as RenderRepaintBoundary)
            .toImage();
        final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
        File('$previewDir/real-$name.png')
          ..parent.createSync(recursive: true)
          ..writeAsBytesSync(bytes!.buffer.asUint8List());
      });
    }

    await until('answer', () => there(find.text('Service status')));
    await tester.tap(find.byType(TopTab).at(1));
    await until('other machines', () => there(key('out:rome')));
    final net = await real(own.machines);
    final other = net.all
        .firstWhere((m) => m.id != net.self && m.runs.startsWith('yamabiko'))
        .name;
    await real(() => own.of(other).switchExit('rome>oslo.internal'));
    await until('way out of $other', () => there(key('out:$other')));
    expect(there(key('out:oslo')), isTrue);
    await shot('machines');

    // This machine goes out at rome, by way of oslo; and the servers agree.
    await press('out:${net.here!.name}');
    await until('the ways', () => there(key('to:rome.internal')));
    await press('to:rome.internal');
    await shot('journey');
    await press('way:oslo>rome.internal');
    await until('way by oslo', () => there(find.text('via oslo')), 40);
    expect((await real(own.status)).active, 'oslo>rome.internal');

    // What oslo serves goes out at rome, and then where it stands again.
    await press('out:oslo');
    await press('to:rome.internal');
    await press('way:rome.internal');
    await until('oslo to go out at rome',
        () => said(tester, 'out:oslo').first == 'rome.internal');
    expect((await real(own.of('oslo').about)).out, 'rome.internal');
    await press('out:oslo');
    await press('to:');
    await press('way:');
    await until('oslo to go out where it stands',
        () => said(tester, 'out:oslo').first == 'Direct');

    // rome is set to something else, on trial, and back.
    await tester.tap(find.text('rome').first);
    await until('the page of rome', () => there(find.text('Clients')));
    await until('its clients', () => there(find.text('desk')));
    await shot('server');
    await press('afar:settings');
    String rate() => tester
        .widget<TextFormField>(find.byWidgetPredicate((w) =>
            w is TextFormField && '${w.key}'.contains('server:max-rate#')))
        .initialValue!;
    await until('its settings', () => there(find.text('Speed limit')));
    final was = rate();
    for (final want in ['321M', was]) {
      await tester.enterText(
          find.byWidgetPredicate((w) =>
              w is TextFormField && '${w.key}'.contains('server:max-rate#')),
          want);
      await settle(tester);
      if (want != was) await shot('settings');
      await press('server-apply');
      await until(
          'it to run with $want',
          () => there(find.textContaining('The new settings are in effect')),
          70);
      expect(rate(), want);
    }
    // What it would not begin with is refused, and it stays as it was.
    await tester.enterText(
        find.byWidgetPredicate(
            (w) => w is TextFormField && '${w.key}'.contains('server:listen#')),
        'nowhere');
    await settle(tester);
    await press('server-apply');
    await until(
        'word that it has gone back',
        () => tester
            .widget<Text>(key('server-note'))
            .data!
            .contains('returned to the old'),
        70);
    await shot('refused');

    // Its own program, run there.
    await press('afar:commands');
    await tester.enterText(key('command'), '-version');
    await settle(tester);
    await press('command-run');
    await until(
        'its version',
        () => (tester.widget<Text>(key('command-said')).data ?? '')
            .contains('[exit status 0]'));
    expect(tester.widget<Text>(key('command-said')).data,
        contains('tsubasa-tun 312'));
    await shot('commands');
    await press('afar:log');
    await until('its log', () => there(find.textContaining('a command from')));
    await press('afar-restart');
    await until('it to begin again',
        () => tester.widget<OutlinedButton>(key('afar-restart')).enabled, 40);
    await press('afar-back');

    // The other yamabiko, by the pages this one has.
    await until(other, () => there(find.text(other)));
    await tester.tap(find.text(other).first);
    await until('its service', () => there(find.text('Service status')));
    await shot('afar');
    await press('afar:settings');
    await until('its form', () => there(find.text('Loss repair')));
    await tester.tap(find.text('Loss repair'));
    await settle(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Save'));
    await until('it to run with them',
        () => there(find.text('Saved and in effect.')), 70);
    expect((await real(own.of(other).status)).active, 'rome>oslo.internal',
        reason: 'a save of something else took its way out from it');
    await shot('afar-saved');
    await press('afar-back');

    // This one goes out as it did.
    await real(() => own.switchExit('rome.internal'));
    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(seconds: 100));
  },
      timeout: const Timeout(Duration(minutes: 5)),
      // Without --dart-define=CORE_NET there is no network to put them over.
      skip: coreNet.isEmpty);

  group('pictures', () {
    setUpAll(loadFonts);

    Future<void> picture(WidgetTester tester, String name,
        {Lang l = Lang.en,
        Look look = const Look(0, false),
        Size size = const Size(1180, 860),
        String active = 'rome>oslo.internal',
        String state = 'in',
        bool ownExits = true,
        Map<String, String> machines = const {},
        Future<void> Function(WidgetTester)? then}) async {
      lang.value = l;
      addTearDown(() => lang.value = Lang.en);
      final net = Net()
        ..active = active
        ..state = state;
      net.outs['rome'] = 'oslo';
      net.machines = machines;
      for (final MapEntry(:key, :value) in machines.entries) {
        net.exits[net.exits.indexOf('$value.internal')] = key;
      }
      if (!ownExits) net.exits.removeWhere((e) => !e.endsWith('.internal'));
      if (ownExits) {
        net.lanes = [
          {
            'name': 'media',
            'exit': 'oslo.internal',
            'on': 'oslo.internal',
            'loss': 0.004
          },
          {'name': 'work', 'exit': 'sendai', 'on': 'sendai', 'loss': 0.0},
        ];
      }
      net.says = [
        'desk: tsubasa://phone-password@192.0.2.7:15300?obfs=tls&ip=10.9.0.0%2F24#192.0.2.7\n',
        '[exit status 0]\n'
      ];
      await net.open(tester, size: size, l: look);
      await tester.runAsync(() => precacheImage(
          AssetImage(look.night ? 'assets/logo-night.png' : 'assets/logo.png'),
          tester.element(find.byType(HomeShell).first)));
      if (then != null) await then(tester);
      await tester.pump(const Duration(milliseconds: 600));
      await tester.runAsync(() async {
        final boundary =
            whole.currentContext!.findRenderObject()! as RenderRepaintBoundary;
        final image = await boundary.toImage();
        final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
        File('$previewDir/$name.png')
          ..parent.createSync(recursive: true)
          ..writeAsBytesSync(bytes!.buffer.asUint8List());
      });
      await tester.pumpWidget(const SizedBox());
    }

    for (final l in Lang.values) {
      testWidgets(
          'machines in ${l.name}',
          (t) => picture(t, 'machines-${l.name}',
              l: l, size: const Size(1180, 1080)));
    }
    testWidgets(
        'machines by night',
        (t) => picture(t, 'machines-night',
            look: const Look(3, true), size: const Size(1180, 1080)));
    testWidgets(
        'machines on a narrow window',
        (t) => picture(t, 'machines-narrow',
            look: const Look(4, false), size: const Size(760, 1120)));
    for (final l in [Lang.zh, Lang.en]) {
      testWidgets(
          'a journey in ${l.name}',
          (t) => picture(t, 'journey-${l.name}',
              l: l, then: (t) => tap(t, 'out:desk')));
    }
    testWidgets(
        'service, without an exit, in zh',
        (t) => picture(t, 'service-none-zh',
                l: Lang.zh,
                active: '',
                ownExits: false,
                size: const Size(1180, 620), then: (t) async {
              await t.tap(find.byType(TopTab).at(0));
              await settle(t);
            }));
    testWidgets(
        'service, by way of another, in zh',
        (t) => picture(t, 'service-by-zh',
                l: Lang.zh, size: const Size(1180, 900), then: (t) async {
              await t.tap(find.byType(TopTab).at(0));
              await settle(t);
            }));
    for (final l in Lang.values) {
      testWidgets(
          'service, of machines with links, in ${l.name}',
          (t) => picture(t, 'service-links-${l.name}',
                  l: l,
                  active: 'Rome',
                  machines: const {'Rome': 'rome'},
                  size: const Size(1180, 900), then: (t) async {
                await t.tap(find.byType(TopTab).at(0));
                await settle(t);
              }));
    }
    testWidgets(
        'the ways to a machine with a link, in zh',
        (t) => picture(t, 'journey-links-zh',
                l: Lang.zh,
                active: 'Rome',
                machines: const {'Rome': 'rome'}, then: (t) async {
              await tap(t, 'out:desk');
            }));
    for (final (page, height) in [
      ('service', 700.0),
      ('settings', 1100.0),
      ('flows', 620.0),
      ('commands', 620.0)
    ]) {
      testWidgets(
          'a server: $page',
          (t) => picture(t, 'server-$page-zh',
                  l: Lang.zh, size: Size(1180, height), then: (t) async {
                await t.tap(find.text('rome').first);
                await settle(t);
                await tap(t, 'afar:$page');
                await t.pump(const Duration(seconds: 1));
                await settle(t);
                if (page == 'settings') {
                  await t.enterText(key('server:max-rate#1'), '200M');
                  await settle(t);
                }
                if (page == 'commands') await tap(t, 'ready:-link 192.0.2.7');
              }));
    }
    for (final (name, state, then) in [
      ('begin', 'off', null),
      (
        'key',
        'off',
        (WidgetTester t) async {
          await t.enterText(key('net-name'), 'desk');
          await settle(t);
          await tap(t, 'net-new');
        }
      ),
      (
        'invite',
        'in',
        (WidgetTester t) async {
          await tap(t, 'net-add');
          await tap(t, 'invite:server');
          await t.enterText(key('invite-at'), '192.0.2.7');
          await settle(t);
        }
      ),
      (
        'ticket',
        'in',
        (WidgetTester t) async {
          await tap(t, 'net-add');
          await tap(t, 'invite:server');
          await t.enterText(key('invite-at'), '192.0.2.7');
          await settle(t);
          await tap(t, 'invite-go');
        }
      ),
      ('machine', 'in', (WidgetTester t) async => tap(t, 'edit:rome')),
      (
        'out',
        'in',
        (WidgetTester t) async {
          await tap(t, 'edit:home');
          await tap(t, 'machine-out');
        }
      ),
      ('coming', 'coming', null),
      (
        'share',
        'in',
        (WidgetTester t) async {
          await tap(t, 'share:home');
          await tap(t, 'share::8096');
        }
      ),
      (
        'share-ticket',
        'in',
        (WidgetTester t) async {
          await tap(t, 'share:home');
          await tap(t, 'share::8096');
          await tap(t, 'share-go');
          final code = t.widget<Image>(key('line-code'));
          await t.runAsync(
              () => precacheImage(code.image, t.element(key('line-code'))));
          await settle(t);
        }
      ),
    ]) {
      testWidgets(
          'joining: $name in zh',
          (t) => picture(t, 'join-$name-zh',
              l: Lang.zh,
              state: state,
              size: Size(1180, name == 'machine' ? 900 : 780),
              then: then));
    }
    testWidgets(
        'another yamabiko in zh',
        (t) => picture(t, 'afar-zh', l: Lang.zh, then: (t) async {
              await t.tap(find.text('home').first);
              await settle(t);
            }));
  },
      skip: previewDir.isEmpty
          ? 'pass --dart-define=PREVIEW=<directory> to draw them'
          : false);
}
