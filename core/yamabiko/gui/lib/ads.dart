// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// What has been blocked as an advert today, and by which lists (GET /ads).

import 'dart:async';

import 'package:material_ui/material_ui.dart';

import 'follow.dart';
import 'l10n.dart';
import 'rail.dart';
import 'theme.dart';

/// One entry of a list, and how often it has blocked something.
class Advert {
  final String entry, list, name;
  final int count;
  Advert.fromJson(Map<String, dynamic> j)
      : entry = '${j['entry'] ?? ''}',
        list = '${j['list'] ?? ''}',
        name = '${j['name'] ?? ''}',
        count = (j['count'] as num?)?.toInt() ?? 0;

  /// What to let through for it: a pattern is no name.
  String get site => entry.contains('*') ? name : entry;
}

/// A list, and how it is.
class AdList {
  final String list, problem;
  final int names;
  final DateTime? at;
  AdList.fromJson(Map<String, dynamic> j)
      : list = '${j['list'] ?? ''}',
        problem = '${j['problem'] ?? ''}',
        names = (j['names'] as num?)?.toInt() ?? 0,
        at = _time(j['at_ms']);
}

DateTime? _time(Object? ms) => switch (ms) {
      final num n when n > 0 => DateTime.fromMillisecondsSinceEpoch(n.toInt()),
      _ => null,
    };

/// GET /ads.
class AdsReport {
  final String since;
  final DateTime? paused, from;
  final int total;
  final List<Advert> most;
  final List<AdList> lists;
  AdsReport.fromJson(Map<String, dynamic> j)
      : since = '${j['since'] ?? ''}',
        paused = _time(j['paused_ms']),
        from = _time(j['from_ms']),
        total = (j['total'] as num?)?.toInt() ?? 0,
        most = [
          for (final a in (j['most'] as List?) ?? const [])
            Advert.fromJson(a as Map<String, dynamic>)
        ],
        lists = [
          for (final l in (j['lists'] as List?) ?? const [])
            AdList.fromJson(l as Map<String, dynamic>)
        ];
}

/// Who keeps a list, as it is known by; else its file.
String adListName(String list) => switch (list) {
      _ when list.contains('/hagezi/') => 'HaGeZi',
      _ when list.contains('/AdGuardSDNSFilter/') => 'AdGuard',
      _ when list.contains('/anti-AD/') => 'anti-AD',
      _ when list.contains('/easylist/') => 'EasyList',
      _ => list.split(RegExp(r'[/\\]')).last,
    };

/// What blocked a name, if a list of adverts did: the list, and the entry.
(String, String)? adParts(String by) =>
    switch (RegExp(r'^ads,(.*) \((.*)\)$').firstMatch(by)) {
      final m? => (m[1]!, m[2]!),
      _ => null,
    };

/// A number, its thousands apart.
String counted(int n) =>
    '$n'.replaceAllMapped(RegExp(r'\B(?=(\d{3})+$)'), (_) => ',');

/// The time of day.
String clock(DateTime t) => '${t.hour}:${t.minute.toString().padLeft(2, '0')}';

/// Follows GET /ads, and has [builder] show it: null while nothing is known.
class AdsToday extends StatefulWidget {
  final Future<AdsReport> Function([String? since]) ads;
  final Widget Function(BuildContext, AdsReport?) builder;
  const AdsToday({super.key, required this.ads, required this.builder});

  @override
  State<AdsToday> createState() => _AdsTodayState();
}

class _AdsTodayState extends State<AdsToday> with Follow {
  AdsReport? _now;
  Timer? _over;

  @override
  Future<String?> ask(String? since) async {
    try {
      final r = await widget.ads(since);
      if (!mounted) return null;
      setState(() => _now = r);
      _over?.cancel(); // a pause ends, and nothing says so
      if (r.paused case final until?) {
        _over = Timer(until.difference(DateTime.now()), () {
          if (mounted) setState(() {});
        });
      }
      return r.since;
    } catch (_) {
      return null;
    }
  }

  @override
  void dispose() {
    _over?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.builder(context, _now);
}

/// What was blocked, the most first, as a timetable has its trains.
class AdsBoard extends StatefulWidget {
  final List<Advert> most;
  final ValueChanged<Advert>? onAllow;
  const AdsBoard(this.most, {super.key, required this.onAllow});

  @override
  State<AdsBoard> createState() => _AdsBoardState();
}

class _AdsBoardState extends State<AdsBoard> {
  static const _few = 8;
  bool _all = false;

  @override
  Widget build(BuildContext context) {
    final shown = _all ? widget.most : widget.most.take(_few);
    final narrow = context.narrow;
    Widget row(Widget n, Widget site, Widget list, Widget allow) =>
        Row(children: [
          SizedBox(width: narrow ? 70 : 92, child: n),
          Expanded(child: site),
          if (!narrow) SizedBox(width: 92, child: list),
          SizedBox(
              width: 76,
              child: Align(alignment: Alignment.centerRight, child: allow)),
        ]);
    return DecoratedBox(
      decoration: BoxDecoration(
          color: context.board, border: Border.all(color: context.rule)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Heads(
            child: row(Text(tr('Times')), Text(tr('Site')), Text(tr('List')),
                const SizedBox())),
        for (final (i, a) in shown.indexed)
          Ruled(
            shaded: i.isEven,
            hour: context.lineColor,
            number: hourText(i + 1, Theme.of(context).colorScheme.onPrimary),
            child: row(
              FittedBox(
                fit: BoxFit.scaleDown,
                alignment: Alignment.centerLeft,
                child: Text(counted(a.count),
                    style: TextStyle(
                        fontSize: 22,
                        height: 1,
                        fontWeight: FontWeight.w700,
                        color: context.ink,
                        fontFeatures: const [FontFeature.tabularFigures()])),
              ),
              Tooltip(
                message: a.name,
                waitDuration: const Duration(milliseconds: 400),
                child: Text(a.entry,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                        color: context.ink)),
              ),
              Align(
                  alignment: Alignment.centerLeft,
                  child: Plate(adListName(a.list), color: context.lineColor)),
              TextButton(
                  key: ValueKey('allow:${a.entry}'),
                  onPressed:
                      widget.onAllow == null ? null : () => widget.onAllow!(a),
                  child: Text(tr('Allow'))),
            ),
          ),
        if (widget.most.length > _few)
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
                key: const ValueKey('ads:all'),
                onPressed: () => setState(() => _all = !_all),
                child: Text(_all
                    ? tr('Show less')
                    : tr('Show all {n}', {'n': widget.most.length}))),
          ),
      ]),
    );
  }
}
