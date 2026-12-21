// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// The names page: which way names go, and the rules that say so. yamabiko reads
// the DNS questions on its adapter; a name a rule names goes the way the rule
// says, and a name no rule names is sorted by asking what a domestic client
// would be told (GET /names, GET /names/try, the rules in route.rules).

import 'dart:async';

import 'package:material_ui/material_ui.dart';

import 'l10n.dart';
import 'rail.dart';
import 'theme.dart';

/// What became of one name.
class NameDecision {
  final String name, verdict, by, asked, routed, note;

  /// The lane a rule sends the name by; empty for the exit in use.
  final String lane;
  final List<String> addrs;
  final int count;
  final DateTime? at;
  const NameDecision(this.name, this.verdict, this.by, this.asked, this.routed,
      this.addrs, this.count, this.at,
      [this.note = '', this.lane = '']);

  factory NameDecision.fromJson(Map<String, dynamic> j) => NameDecision(
        '${j['name'] ?? ''}',
        '${j['verdict'] ?? ''}',
        '${j['by'] ?? ''}',
        '${j['asked'] ?? ''}',
        '${j['routed'] ?? ''}',
        ((j['addrs'] as List?) ?? const []).map((e) => '$e').toList(),
        (j['count'] as num?)?.toInt() ?? 0,
        DateTime.tryParse('${j['at'] ?? ''}')?.toLocal(),
        '${j['note'] ?? ''}',
        '${j['lane'] ?? ''}',
      );
}

/// GET /names.
class NamesReport {
  final bool enabled;
  final Map<String, dynamic> stats;
  final List<NameDecision> recent;
  const NamesReport(this.enabled, this.stats, this.recent);

  factory NamesReport.fromJson(Map<String, dynamic> j) => NamesReport(
        j['enabled'] == true,
        (j['stats'] as Map?)?.cast<String, dynamic>() ?? const {},
        ((j['recent'] as List?) ?? const [])
            .map((e) =>
                NameDecision.fromJson((e as Map).cast<String, dynamic>()))
            .toList(),
      );

  int stat(String k) => (stats[k] as num?)?.toInt() ?? 0;
}

/// The ways a verdict reads on the page: the word, and whether the name goes
/// through the tunnel (true), outside it (false), or nowhere (null).
(String, bool?) verdictWords(String verdict) => switch (verdict) {
      'direct' => (tr('Direct'), false),
      'domestic' => (tr('Direct'), false),
      'proxy' => (tr('Tunnel'), true),
      'foreign' => (tr('Tunnel'), true),
      'block' => (tr('Blocked'), null),
      _ => (tr('As its address'), null),
    };

/// Why a verdict was reached, in words.
String reason(String verdict, String by) {
  if (by == 'probe') {
    return verdict == 'domestic'
        ? tr('served domestically, by a probe')
        : tr('served from abroad, by a probe');
  }
  if (by == 'site') {
    return verdict == 'domestic'
        ? tr('served domestically, as the rest of its site')
        : tr('served from abroad, as the rest of its site');
  }
  if (by.isEmpty) return tr('no rule names it');
  return tr('rule {rule}', {'rule': by});
}

/// One rule about names, as the editor holds it.
class NameRule {
  String kind; // suffix, domain, keyword, list
  String value;
  String verdict; // direct, proxy, block, or the name of a lane
  NameRule(this.kind, this.value, this.verdict);

  static const kinds = ['suffix', 'domain', 'keyword', 'list'];
  static const verdicts = ['direct', 'proxy', 'block'];
  static const _aliases = {
    'domain-suffix': 'suffix',
    'full': 'domain',
    'domain-keyword': 'keyword',
    'reject': 'block',
  };

  /// A route.rules line as a rule about names; null for a rule about
  /// addresses, which the editor leaves as it is.
  static NameRule? parse(String line) {
    final parts = line.split(',');
    if (parts.length != 3) return null;
    var kind = parts[0].trim().toLowerCase();
    kind = _aliases[kind] ?? kind;
    if (!kinds.contains(kind)) return null;
    var verdict = parts[2].trim().toLowerCase();
    verdict = _aliases[verdict] ?? verdict;
    return NameRule(kind, parts[1].trim(), verdict);
  }

  String get line => '$kind,${value.trim()},$verdict';
}

/// route.rules with its rules about names replaced by [rules]; the rules about
/// addresses keep their place, first.
List<String> mergeRules(List<String> existing, List<NameRule> rules) => [
      for (final l in existing)
        if (l.trim().isNotEmpty && NameRule.parse(l) == null) l,
      for (final r in rules)
        if (r.value.trim().isNotEmpty) r.line,
    ];

class NamesView extends StatefulWidget {
  final Future<NamesReport> Function() report;
  final Future<(String verdict, String by)> Function(String name) tryName;
  final Future<Map<String, dynamic>> Function() getFields;
  final Future<String> Function(Map<String, dynamic>) saveFields;

  /// Called after a save of settings that wait for a restart.
  final VoidCallback? onSaved;
  const NamesView(
      {super.key,
      required this.report,
      required this.tryName,
      required this.getFields,
      required this.saveFields,
      this.onSaved});

  @override
  State<NamesView> createState() => _NamesViewState();
}

class _NamesViewState extends State<NamesView> {
  NamesReport? _report;
  String? _error;
  Timer? _timer;
  bool _polling = false;

  final _try = TextEditingController();
  String? _tried;

  List<NameRule> _rules = [];
  Map<String, dynamic>? _fields;
  bool _dirty = false, _saving = false;
  String? _note;
  bool _noteOk = true;

  @override
  void initState() {
    super.initState();
    _poll();
    _loadRules();
    _timer = Timer.periodic(const Duration(seconds: 2), (_) => _poll());
  }

  @override
  void dispose() {
    _timer?.cancel();
    _try.dispose();
    super.dispose();
  }

  Future<void> _poll() async {
    if (_polling) return;
    _polling = true;
    try {
      final r = await widget.report();
      if (mounted) {
        setState(() {
          _report = r;
          _error = null;
        });
      }
    } catch (e) {
      if (mounted) setState(() => _error = '$e');
    } finally {
      _polling = false;
    }
  }

  Future<void> _loadRules() async {
    try {
      final f = await widget.getFields();
      if (!mounted) return;
      setState(() {
        _fields = f;
        _rules = [
          for (final l in ((f['route_rules'] as List?) ?? const []))
            if (NameRule.parse('$l') case final r?) r
        ];
        _dirty = false;
      });
    } catch (e) {
      if (mounted) {
        setState(() {
          _note = tr('the rules could not be read: {error}', {'error': e});
          _noteOk = false;
        });
      }
    }
  }

  /// The lanes of the configuration, which a rule may name.
  List<String> get _lanes => [
        for (final k in ((_fields?['lanes'] as Map?) ?? const {}).keys) '$k'
      ]..sort();

  Future<void> _ask() async {
    final name = _try.text.trim();
    if (name.isEmpty) return;
    try {
      final (verdict, by) = await widget.tryName(name);
      final (word, _) = verdictWords(verdict);
      setState(() => _tried = verdict.isEmpty
          ? tr(
              '{name}: no rule names it, and it has not been probed yet. It is '
              'sorted the first time it is asked.',
              {'name': name})
          : '$name: $word — ${reason(verdict, by)}');
    } catch (e) {
      setState(() => _tried = '$name: $e');
    }
  }

  Future<void> _save({bool? auto, bool? enabled, bool? remember}) async {
    final f = _fields;
    if (f == null || _saving) return;
    setState(() => _saving = true);
    try {
      final out = Map<String, dynamic>.from(f);
      out['route_rules'] = mergeRules(
          ((f['route_rules'] as List?) ?? const []).map((e) => '$e').toList(),
          _rules);
      if (auto != null) out['names_auto'] = auto;
      if (enabled != null) out['names_enabled'] = enabled;
      if (remember != null) out['names_remember'] = remember;
      final note = await widget.saveFields(out);
      // Rules take effect at once; turning the desk or its probes on or off
      // waits for a restart.
      if (auto != null || enabled != null || remember != null) {
        widget.onSaved?.call();
      }
      if (!mounted) return;
      setState(() {
        _note = note.contains('took effect at once')
            ? tr('Saved. The rules are in effect.')
            : note;
        _noteOk = !note.contains('NOT');
      });
      await _loadRules();
    } catch (e) {
      if (mounted) {
        setState(() {
          _note = '$e';
          _noteOk = false;
        });
      }
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final r = _report;
    if (r != null && !r.enabled) {
      return Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text(tr('Names are not sorted'),
              style: TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w700,
                  color: context.ink)),
          const SizedBox(height: 8),
          SizedBox(
            width: 460,
            child: Text(
                tr('Every name goes the way its address goes. The names desk is '
                    'off, or yamabiko runs as a local proxy, where there is none.'),
                textAlign: TextAlign.center,
                style: TextStyle(color: context.inkSoft)),
          ),
          const SizedBox(height: 16),
          if (_fields != null)
            OutlinedButton(
                onPressed: _saving ? null : () => _save(enabled: true),
                child: Text(tr('Turn it on (takes a restart)'))),
        ]),
      );
    }
    final auto = (_fields?['names_auto'] as bool?) ?? true;
    final remember = (_fields?['names_remember'] as bool?) ?? true;
    return ListView(
      padding: const EdgeInsets.fromLTRB(28, 0, 28, 28),
      children: [
        BarHeading(tr('Names'),
            trailing: Text(
                _error != null
                    ? tr('no contact')
                    : tr('sorted at the DNS question'),
                style: TextStyle(
                    fontSize: 12,
                    color:
                        _error != null ? context.stopped : context.inkSoft))),
        if (r != null)
          FigureRow([
            (w) => Figure(
                width: w,
                label: tr('Direct'),
                value: '${r.stat('direct') + r.stat('domestic')}',
                unit: tr('questions'),
                note: tr('{n} sorted by a probe', {'n': r.stat('domestic')})),
            (w) => Figure(
                width: w,
                label: tr('Tunnel'),
                value: '${r.stat('proxy') + r.stat('foreign')}',
                unit: tr('questions'),
                note: tr('{n} sorted by a probe', {'n': r.stat('foreign')})),
            (w) => Figure(
                width: w,
                label: tr('Blocked'),
                value: '${r.stat('blocked')}',
                unit: '',
                note: tr('{n} IPv6 questions answered empty',
                    {'n': r.stat('refused6')})),
            (w) => Figure(
                width: w,
                label: tr('Probes'),
                value: '${r.stat('probes')}',
                unit: '',
                note: r.stat('rechecked') > 0
                    ? tr(
                        '{n} names went as their site · {checked} answers '
                        'checked, {corrected} put right',
                        {
                            'n': r.stat('by_site'),
                            'checked': r.stat('rechecked'),
                            'corrected': r.stat('corrected')
                          })
                    : tr('{n} names went as their site',
                        {'n': r.stat('by_site')})),
            (w) => Figure(
                width: w,
                label: tr('Routes made'),
                value: '${r.stat('routes_direct') + r.stat('routes_tunnel')}',
                unit: '',
                note: r.stat('route_errors') > 0
                    ? tr('{out} out, {in} in, {failed} failed', {
                        'out': r.stat('routes_direct'),
                        'in': r.stat('routes_tunnel'),
                        'failed': r.stat('route_errors')
                      })
                    : tr('{out} out, {in} in', {
                        'out': r.stat('routes_direct'),
                        'in': r.stat('routes_tunnel')
                      })),
          ]),
        BarHeading(tr('Which way would a name go?')),
        Row(children: [
          Expanded(
            child: TextField(
              key: const ValueKey('try-name'),
              controller: _try,
              onSubmitted: (_) => _ask(),
              decoration: const InputDecoration(
                  isDense: true, hintText: 'www.example.com'),
            ),
          ),
          const SizedBox(width: 10),
          FilledButton(onPressed: _ask, child: Text(tr('Ask'))),
        ]),
        if (_tried != null)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(_tried!,
                key: const ValueKey('tried'),
                style: TextStyle(fontSize: 13, color: context.ink)),
          ),
        BarHeading(tr('Rules'),
            trailing: Row(mainAxisSize: MainAxisSize.min, children: [
              Text(tr('Sort names no rule names'),
                  style: TextStyle(fontSize: 12, color: context.inkSoft)),
              Switch(
                key: const ValueKey('names-auto'),
                value: auto,
                // Shown as saved: it moves when the save has gone through.
                onChanged:
                    _fields == null || _saving ? null : (v) => _save(auto: v),
              ),
            ])),
        Text(
            tr('The most specific rule wins, in whatever order they stand: a '
                'name, then the longest suffix, then a keyword. A list is a file '
                'of names beside yamabiko.toml.'),
            style: TextStyle(fontSize: 12, color: context.inkSoft)),
        Row(children: [
          Expanded(
            child: Text(
                tr('Keep what probes found across restarts, encrypted for this '
                    'user alone. Turned off, what was kept is deleted.'),
                style: TextStyle(fontSize: 12, color: context.inkSoft)),
          ),
          Switch(
            key: const ValueKey('names-remember'),
            value: remember,
            onChanged:
                _fields == null || _saving ? null : (v) => _save(remember: v),
          ),
        ]),
        const SizedBox(height: 10),
        for (var i = 0; i < _rules.length; i++) _ruleRow(i),
        const SizedBox(height: 6),
        Row(children: [
          TextButton.icon(
              key: const ValueKey('add-rule'),
              onPressed: _fields == null
                  ? null
                  : () => setState(() {
                        _rules.add(NameRule('suffix', '', 'direct'));
                        _dirty = true;
                      }),
              icon: const Icon(Icons.add, size: 18),
              label: Text(tr('Add a rule'))),
          const Spacer(),
          if (_note != null)
            Flexible(
              child: Text(_note!,
                  key: const ValueKey('names-note'),
                  textAlign: TextAlign.end,
                  style: TextStyle(
                      fontSize: 12,
                      color: _noteOk ? context.inkSoft : context.stopped)),
            ),
          const SizedBox(width: 10),
          FilledButton(
              key: const ValueKey('save-rules'),
              onPressed: _dirty && !_saving ? () => _save() : null,
              child: Text(tr('Save rules'))),
        ]),
        BarHeading(tr('Lately'),
            trailing: Text(tr('{n} names', {'n': r?.recent.length ?? 0}),
                style: TextStyle(fontSize: 12, color: context.inkSoft))),
        if (r == null || r.recent.isEmpty)
          Text(tr('No name asked yet.'),
              style: TextStyle(color: context.inkFaint))
        else
          Container(
            decoration: BoxDecoration(
                color: context.board,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: context.rule)),
            child: Column(children: [
              for (var i = 0; i < r.recent.length; i++) ...[
                if (i > 0) Divider(height: 1, color: context.rule),
                _decisionRow(r.recent[i]),
              ]
            ]),
          ),
      ],
    );
  }

  Widget _ruleRow(int i) {
    final rule = _rules[i];
    return Padding(
      key: ObjectKey(rule),
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(children: [
        SizedBox(
          width: 120,
          child: DropdownButton<String>(
            isExpanded: true,
            value: rule.kind,
            items: [
              for (final k in NameRule.kinds)
                DropdownMenuItem(value: k, child: Text(k))
            ],
            onChanged: (v) => setState(() {
              rule.kind = v ?? rule.kind;
              _dirty = true;
            }),
          ),
        ),
        const SizedBox(width: 10),
        Expanded(
          child: TextFormField(
            key: ValueKey('rule-value-$i'),
            initialValue: rule.value,
            decoration: InputDecoration(
                isDense: true,
                // A list is a file beside the config, or an address.
                hintText:
                    rule.kind == 'list' ? 'cn.txt · https://…' : 'example.com'),
            onChanged: (v) => setState(() {
              rule.value = v;
              _dirty = true;
            }),
          ),
        ),
        const SizedBox(width: 10),
        SizedBox(
          width: 110,
          child: DropdownButton<String>(
            isExpanded: true,
            value: rule.verdict,
            items: [
              // The verdicts, then the configuration's lanes; and what the
              // rule says now, whatever it is, so that it can be shown.
              for (final v in {...NameRule.verdicts, ..._lanes, rule.verdict})
                DropdownMenuItem(
                    value: v, child: Text(v, overflow: TextOverflow.ellipsis))
            ],
            onChanged: (v) => setState(() {
              rule.verdict = v ?? rule.verdict;
              _dirty = true;
            }),
          ),
        ),
        IconButton(
          tooltip: tr('Remove'),
          icon: const Icon(Icons.close, size: 18),
          onPressed: () => setState(() {
            _rules.removeAt(i);
            _dirty = true;
          }),
        ),
      ]),
    );
  }

  Widget _decisionRow(NameDecision d) {
    final (word, tunnel) = verdictWords(d.verdict);
    // Through the tunnel is the line's colour; outside it, plain ink; a block,
    // the colour of a stop. The line colours include green, so "direct" must
    // not be the green of "running" too.
    final color = switch (tunnel) {
      true => context.lineColor,
      false => context.ink,
      null => d.verdict == 'block' ? context.stopped : context.inkFaint,
    };
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
      child: Row(children: [
        Container(
          width: 108,
          padding: const EdgeInsets.symmetric(vertical: 3),
          decoration: BoxDecoration(
              color: color.withValues(alpha: 0.12),
              borderRadius: BorderRadius.circular(6),
              border: Border.all(color: color.withValues(alpha: 0.5))),
          child: Text(d.lane.isEmpty ? word : '$word · ${d.lane}',
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                  fontSize: 12, fontWeight: FontWeight.w700, color: color)),
        ),
        const SizedBox(width: 14),
        Expanded(
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(d.name,
                style: TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    color: context.ink)),
            Text(
                [
                  reason(d.verdict, d.by),
                  if (d.note.isNotEmpty) d.note,
                  if (d.routed.isNotEmpty)
                    d.routed == 'tunnel'
                        ? tr('a route into the tunnel')
                        : tr('a route out of the tunnel'),
                  if (d.addrs.isNotEmpty) d.addrs.join(' '),
                ].join(' · '),
                style: TextStyle(fontSize: 11, color: context.inkSoft)),
          ]),
        ),
        Text(d.count > 1 ? '×${d.count}' : '',
            style: TextStyle(fontSize: 11, color: context.inkFaint)),
      ]),
    );
  }
}
