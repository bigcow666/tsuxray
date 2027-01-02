// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// Where an exit is entered, where its machine stands, and where it comes out.

import 'dart:math';

import 'package:material_ui/material_ui.dart';

import 'countries.dart';
import 'l10n.dart';
import 'theme.dart';

/// Whereabouts are an exit's, as the core has found them out.
class Whereabouts {
  final String entered; // the country's code; '' where it is not known
  final String out;
  final String city; // the airport near there
  final int behindMs; // how much farther than the machine sites are
  const Whereabouts(this.entered, this.out,
      {this.city = '', this.behindMs = 0});

  static Whereabouts? fromJson(Object? j) => j is! Map
      ? null
      : Whereabouts((j['in'] as String?) ?? '', (j['out'] as String?) ?? '',
          city: (j['city'] as String?) ?? '',
          behindMs: (j['behind_ms'] as num?)?.toInt() ?? 0);

  /// Less than this nobody can tell: the machine stands where it comes out.
  static const felt = 10;
  int get behind => behindMs > felt ? behindMs : 0;

  String get outName => countryName(out.toLowerCase());
}

/// The way of what goes by an exit: from here, in at one place and out at
/// another, with the machine as the square on it, as far along as it stands.
class WayThrough extends StatelessWidget {
  final Whereabouts where;
  final int rttMs; // to the machine
  const WayThrough(this.where, this.rttMs, {super.key});

  @override
  Widget build(BuildContext context) => LayoutBuilder(builder: (context, box) {
        final out =
            [where.outName, if (where.city.isNotEmpty) where.city].join(' ');
        // It is handed on to a machine that stands in another country: how far
        // along that is nobody knows.
        final handed = where.behind == 0 &&
            where.entered.isNotEmpty &&
            where.entered != where.out;
        final between = handed || where.behind > 0;
        final base = DefaultTextStyle.of(context).style;
        TextPainter text(String large, String small, Color c,
                {FontWeight weight = FontWeight.w700, double height = 1.2}) =>
            TextPainter(
                text: TextSpan(
                    text: large,
                    style: base.merge(TextStyle(
                        fontSize: 13,
                        height: height,
                        fontWeight: weight,
                        fontFeatures: const [FontFeature.tabularFigures()],
                        color: c)),
                    children: [
                      TextSpan(
                          text: small,
                          style: TextStyle(
                              fontSize: 10,
                              height: small.startsWith('\n') ? 1.4 : null,
                              fontWeight: FontWeight.w400,
                              color: context.inkSoft)),
                    ]),
                textAlign: TextAlign.center,
                textDirection: TextDirection.ltr,
                textScaler: MediaQuery.textScalerOf(context),
                textWidthBasis: TextWidthBasis.longestLine)
              ..layout();
        TextPainter far(int ms) => text('$ms', ' ms', context.ink, height: 1.1);
        final there = far(rttMs), behind = far(where.behind);
        final names = [
          text(tr('This machine'), '', context.inkSoft,
              weight: FontWeight.w500),
          if (between)
            text(_name(where.entered), '\n${tr('In at')}', context.ink),
          text(out, between ? '\n${tr('Out at')}' : '', context.ink),
        ];

        // The names stand beside each other, however near the places are: the
        // longest go on below where there is no room, and all is drawn smaller
        // where that would break a word.
        const apart = 10.0;
        double wide(double most) => names.fold(
            apart * (names.length - 1),
            (sum, n) =>
                sum +
                min(n.maxIntrinsicWidth, max(n.minIntrinsicWidth, most))
                    .ceil());
        final width = max(box.maxWidth, wide(0)), end = width - 8;
        var most = width;
        while (wide(most) > width) {
          most--;
        }
        for (final n in names) {
          n.layout(maxWidth: max(n.minIntrinsicWidth, most).ceilToDouble());
        }
        final w = [for (final n in names) n.width.ceilToDouble()];
        final from = max(0.0, 8 - w.first / 2);
        final to = min(width - w.last, end - w.last / 2);
        var stop = end;
        if (between) {
          // What is written over the line is clear of the square, too.
          var least = from + w.first + apart + w[1] / 2;
          var last = to - apart - w[1] / 2;
          if (!handed) {
            least = max(least, 8 + there.width + 26);
            last = min(last, end - behind.width - 26);
          }
          final along = handed ? 0.4 : rttMs / (rttMs + where.behind);
          stop = max(least, min(last, 8 + (end - 8) * along));
        }
        final machine = handed ? end : stop, y = there.height + 8;
        Widget at(TextPainter t, double middle, double top) => Positioned(
            left: middle - t.width.ceil() / 2,
            width: t.width.ceilToDouble(),
            top: top,
            child: RichText(
                text: t.text!,
                textAlign: t.textAlign,
                textScaler: t.textScaler));
        final way = FittedBox(
            fit: BoxFit.scaleDown,
            child: SizedBox(
              width: width,
              height: y + 12 + names.map((n) => n.height).reduce(max),
              child: Stack(children: [
                Positioned.fill(
                    child: CustomPaint(
                        painter: _WayPainter(y, [8, if (between) stop, end],
                            machine, context.lineColor, context.board))),
                at(there, (8 + machine) / 2, 0),
                if (where.behind > 0) at(behind, (machine + end) / 2, 0),
                at(names.first, from + w.first / 2, y + 11),
                if (between) at(names[1], stop, y + 11),
                at(names.last, to + w.last / 2, y + 11),
              ]),
            ));
        for (final t in [there, behind, ...names]) {
          t.dispose();
        }
        return way;
      });

  static String _name(String code) =>
      code.isEmpty ? '' : countryName(code.toLowerCase());
}

class _WayPainter extends CustomPainter {
  final double y;
  final List<double> stops;
  final double machine;
  final Color line, board;
  _WayPainter(this.y, this.stops, this.machine, this.line, this.board);

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawLine(
        Offset(stops.first, y),
        Offset(stops.last, y),
        Paint()
          ..color = line
          ..strokeWidth = 5
          ..strokeCap = StrokeCap.round);
    for (final x in stops) {
      if (x == machine) {
        square(double side, Color c) => canvas.drawRect(
            Rect.fromCenter(center: Offset(x, y), width: side, height: side),
            Paint()..color = c);
        square(17, line);
        square(8, board);
      } else {
        canvas.drawCircle(Offset(x, y), 6, Paint()..color = line);
        canvas.drawCircle(Offset(x, y), 3.2, Paint()..color = board);
      }
    }
  }

  @override
  bool shouldRepaint(_WayPainter old) =>
      old.y != y ||
      old.stops.toString() != stops.toString() ||
      old.machine != machine ||
      old.line != line ||
      old.board != board;
}
