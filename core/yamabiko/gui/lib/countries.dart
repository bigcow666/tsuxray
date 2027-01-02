// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// The countries by name, and the board that one is chosen on. It is set as a
// timetable is: what their names begin with stands where the hours do, and
// beside it are all that do, as minutes stand. What is typed leaves those that
// it says.

import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import 'choosing.dart';
import 'editing.dart';
import 'l10n.dart';
import 'rail.dart';
import 'theme.dart';

/// A country, or a territory whose networks are registered as one's.
class Country {
  final String code; // jp
  final String name; // in the panel's language
  final String head; // what it stands under
  final String _order;
  final List<String> _by; // what it is found by, folded
  final String _english; // and that in English
  Country._(
      this.code, this.name, this.head, this._order, this._by, this._english);

  /// How well [typed] says which it is, 0 best; null where it says another.
  int? says(String typed) {
    final t = _folded(typed);
    if (t.isEmpty) return null;
    if (t == code) return 0;
    if (_by.any((b) => b.startsWith(t))) return 1;
    if (_english.startsWith(t) || code.startsWith(t)) return 2;
    return t.length > 1 && [..._by, _english].any((b) => b.contains(t))
        ? 3
        : null;
  }
}

final Map<Lang, Map<String, Country>> _read = {};

/// All of them by their codes, in the order that the panel's language has.
Map<String, Country> get countries => _read[lang.value] ??= _countries();

/// What a country is called; its code where the table does not have it.
String countryName(String code) =>
    countries[code.toLowerCase()]?.name ?? code.toUpperCase();

Map<String, Country> _countries() {
  final all = <Country>[];
  for (final line in _table.trim().split('\n')) {
    final [code, en, zh, pinyin, ja, ...said] = line.split('|');
    // By the sound of it: Chinese by its pinyin, whose capitals begin the
    // syllables, and Japanese by the kana.
    final (name, sound) = switch (lang.value) {
      Lang.en => (en, _folded(en)),
      Lang.zh => (zh, pinyin.toLowerCase()),
      Lang.ja => (ja, _plain(said.firstOrNull ?? ja)),
    };
    all.add(Country._(
        code,
        name,
        lang.value == Lang.ja
            ? _kana.firstWhere((row) => row.contains(sound[0]))[0]
            : sound[0].toUpperCase(),
        // Sign by sign, as a dictionary has them: all of A before any of Ai.
        lang.value == Lang.zh
            ? pinyin.replaceAllMapped(RegExp('[A-Z]'), (m) => ' ${m[0]}')
            : sound,
        [
          _folded(name),
          sound,
          if (lang.value == Lang.zh)
            pinyin.replaceAll(RegExp('[a-z]'), '').toLowerCase(),
        ],
        _folded(en)));
  }
  all.sort((a, b) => a._order.compareTo(b._order));
  return {for (final c in all) c.code: c};
}

const _kana = [
  'アイウエオ', 'カキクケコ', 'サシスセソ', 'タチツテト', 'ナニヌネノ', //
  'ハヒフヘホ', 'マミムメモ', 'ヤユヨ', 'ラリルレロ', 'ワヲン'
];

/// Kana as a dictionary orders them: with no marks, no small ones and no strokes.
String _plain(String kana) => _swapped(
    kana.replaceAll(RegExp('[ー・]'), ''),
    'ガギグゲゴザジズゼゾダヂヅデドバビブベボパピプペポヴァィゥェォッャュョ',
    'カキクケコサシスセソタチツテトハヒフヘホハヒフヘホウアイウエオツヤユヨ');

/// What is typed and what it is held against, in one spelling: letters alone, as
/// pinyin on its way through an input method is ri'ben.
String _folded(String s) {
  final t = _swapped(
      s.toLowerCase().replaceAll(RegExp(r'[^\p{L}]', unicode: true), ''),
      'åéôçüãí',
      'aeocuai');
  // Hiragana as katakana, which most of the names are in.
  final kana = String.fromCharCodes(
      t.runes.map((r) => r >= 0x3041 && r <= 0x3096 ? r + 0x60 : r));
  return kana.contains(RegExp('[ァ-ヶ]')) ? _plain(kana) : kana;
}

/// The countries of the G20, which most who choose one are in: they are at the
/// top, and under their letters as well.
const _g20 = 'ar au br ca cn de fr gb id in it jp kr mx ru sa tr us za';

String _swapped(String s, String from, String to) => s.split('').map((c) {
      final i = from.indexOf(c);
      return i < 0 ? c : to[i];
    }).join();

/// What a country is on a field or a key: its name, and its code small.
class CountryText extends StatelessWidget {
  final String code;
  final Color? color;
  final bool strong;
  const CountryText(this.code, {super.key, this.color, this.strong = false});

  @override
  Widget build(BuildContext context) => code == 'none'
      ? Text(tr('None'), style: TextStyle(color: color))
      : Text.rich(
          TextSpan(children: [
            TextSpan(text: countryName(code)),
            TextSpan(
                text: '  ${code.toUpperCase()}',
                style: TextStyle(
                    fontSize: 10.5,
                    fontWeight: FontWeight.w600,
                    color: color?.withValues(alpha: 0.8) ?? context.inkSoft)),
          ]),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
              color: color, fontWeight: strong ? FontWeight.w700 : null));
}

/// The country that is chosen, in a field that opens the board.
class CountryField extends StatelessWidget {
  final String value; // 'none' for none, '' where it is not said yet
  final Iterable<String>? codes; // those there are, where not all
  final String here; // the one that this machine is set to
  final bool none; // whether there may be none
  final String? title, label, help; // title: of the board
  final ValueChanged<String>? onChanged;
  const CountryField(this.value,
      {super.key,
      this.codes,
      this.here = '',
      this.none = true,
      this.title,
      this.label,
      this.help,
      required this.onChanged});

  @override
  Widget build(BuildContext context) => Opens(
      label: label,
      help: help,
      onTap: onChanged == null
          ? null
          : () async {
              final to = await showDialog<String>(
                  context: context,
                  builder: (_) => CountryBoard(
                      title: title ?? tr('Home country'),
                      now: value.toLowerCase(),
                      codes: codes ?? countries.keys,
                      here: here,
                      none: none));
              if (to != null) onChanged!(to);
            },
      child: value.isEmpty
          ? Text(tr('Choose'), style: TextStyle(color: context.inkFaint))
          : CountryText(value));
}

/// The board. It gives the code of what was chosen, or 'none'.
class CountryBoard extends StatefulWidget {
  final String title, now, here;
  final Iterable<String> codes;
  final bool none;
  const CountryBoard(
      {super.key,
      required this.title,
      required this.now,
      required this.codes,
      this.here = '',
      this.none = true});

  @override
  State<CountryBoard> createState() => _CountryBoardState();
}

class _CountryBoardState extends State<CountryBoard> {
  final _find = TextEditingController();
  final _roll = ScrollController();
  final _now = GlobalKey();
  late final List<Country> _all = [
    for (final c in countries.values)
      if (widget.codes.contains(c.code)) c
  ];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_now.currentContext case final now?) {
        Scrollable.ensureVisible(now, alignment: 0.4);
      }
    });
  }

  @override
  void dispose() {
    _find.dispose();
    _roll.dispose();
    super.dispose();
  }

  void _take(String code) => Navigator.pop(context, code);

  Widget _row(int i, Widget head, List<String> codes,
          {String? next, bool fixed = false, bool seen = false}) =>
      Ruled(
          shaded: i.isOdd,
          lined: true,
          tallest: 40,
          hour: !fixed && codes.contains(widget.now)
              ? context.lineColor
              : Ruled.pale(context),
          number: head,
          child: Align(
            alignment: Alignment.centerLeft,
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: Wrap(spacing: 2, runSpacing: 2, children: [
                for (final c in codes)
                  _Key(
                      key: seen && c == widget.now ? _now : null,
                      down: c == widget.now,
                      next: c == next,
                      onTap: () => _take(c),
                      child: CountryText(c,
                          color: c == widget.now ? _on(context) : null,
                          strong: c == widget.now)),
              ]),
            ),
          ));

  @override
  Widget build(BuildContext context) {
    final typed = _find.text.trim();
    // By what they stand under, those first that what is typed says best.
    final heads = {
      if (typed.isEmpty)
        'G20': [
          for (final c in _all)
            if (_g20.contains(c.code)) c.code
        ]
    }..removeWhere((_, codes) => codes.isEmpty);
    final said = [
      for (final c in _all)
        if (typed.isEmpty ? 0 : c.says(typed) case final how?) (how, c)
    ];
    for (var how = 0; how < 4; how++) {
      for (final (h, c) in said) {
        if (h == how) (heads[c.head] ??= []).add(c.code);
      }
    }
    // What Enter takes: the best has the grant.
    final next = typed.isEmpty ? null : heads.values.firstOrNull?.first;
    // What is chosen is brought in sight where it stands first.
    final first =
        heads.values.where((of) => of.contains(widget.now)).firstOrNull;
    final board = Column(mainAxisSize: MainAxisSize.min, children: [
      _Sign(widget.title, widget.now),
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
        child: Field(
            key: const ValueKey('country-find'),
            controller: _find,
            autofocus: !context.narrow,
            decoration: InputDecoration(
                isDense: true,
                hintText: tr('Name or code'),
                prefixIcon: const Icon(Icons.search, size: 20),
                prefixIconConstraints:
                    const BoxConstraints(minWidth: 40, minHeight: 24)),
            onChanged: (_) {
              if (_roll.hasClients) _roll.jumpTo(0);
              setState(() {});
            },
            onFieldSubmitted: (_) {
              if (next != null) _take(next);
            }),
      ),
      // Where this machine is, and none, are always in sight.
      if (typed.isEmpty && (widget.none || widget.here.isNotEmpty))
        _row(
            1,
            Icon(Icons.my_location, size: 16, color: context.ink),
            [
              if (countries.containsKey(widget.here)) widget.here,
              if (widget.none) 'none',
            ],
            fixed: true),
      Expanded(
        child: heads.isEmpty
            ? Center(
                child: Text(tr('nothing found'),
                    style: TextStyle(color: context.inkSoft)))
            : Scrollbar(
                controller: _roll,
                thumbVisibility: true,
                child: SingleChildScrollView(
                  controller: _roll,
                  child: Column(children: [
                    for (final (i, MapEntry(key: head, value: codes))
                        in heads.entries.indexed)
                      _row(
                          i,
                          Text(head,
                              style: TextStyle(
                                  fontSize: head.length > 1 ? 12 : 14,
                                  fontWeight: FontWeight.w700,
                                  color: codes.contains(widget.now)
                                      ? _on(context)
                                      : context.ink)),
                          codes,
                          next: next,
                          seen: identical(codes, first)),
                  ]),
                ),
              ),
      ),
    ]);
    return context.narrow
        ? Dialog.fullscreen(child: SafeArea(child: board))
        : Dialog(
            clipBehavior: Clip.antiAlias,
            child: SizedBox(
                width: 620,
                height: math.min(660, MediaQuery.sizeOf(context).height - 48),
                child: board));
  }
}

Color _on(BuildContext context) => Theme.of(context).colorScheme.onPrimary;

/// The band over the board: what is chosen from, and what is chosen now.
class _Sign extends StatelessWidget {
  final String title, now;
  const _Sign(this.title, this.now);

  @override
  Widget build(BuildContext context) => Container(
        color: context.lineColor,
        padding: const EdgeInsets.fromLTRB(16, 10, 6, 10),
        child: Row(children: [
          Expanded(
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title,
                  style: TextStyle(
                      fontSize: now.isEmpty ? 17 : 12,
                      fontWeight: FontWeight.w600,
                      color: _on(context))),
              if (now.isNotEmpty) ...[
                const SizedBox(height: 1),
                DefaultTextStyle.merge(
                    style: const TextStyle(fontSize: 21, height: 1.25),
                    child: CountryText(now, color: _on(context), strong: true)),
              ],
            ]),
          ),
          IconButton(
              tooltip: tr('Close'),
              onPressed: () => Navigator.pop(context),
              icon: Icon(Icons.close, size: 20, color: _on(context))),
        ]),
      );
}

/// A key of the board.
class _Key extends StatelessWidget {
  final bool down, next;
  final VoidCallback onTap;
  final Widget child;
  const _Key(
      {super.key,
      required this.down,
      required this.next,
      required this.onTap,
      required this.child});

  @override
  Widget build(BuildContext context) => Semantics(
        button: true,
        selected: down,
        child: Material(
          color: down ? context.lineColor : Colors.transparent,
          shape: RoundedRectangleBorder(
              side: next
                  ? BorderSide(color: context.lineColor, width: 1.5)
                  : BorderSide.none,
              borderRadius: BorderRadius.circular(4)),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: onTap,
            child: Padding(
                padding: EdgeInsets.symmetric(
                    horizontal: 8, vertical: context.narrow ? 11 : 7),
                child: DefaultTextStyle.merge(
                    style: const TextStyle(fontSize: 13.5, height: 1.2),
                    child: child)),
          ),
        ),
      );
}

// code | English | Chinese | its pinyin | Japanese | how that is read, where it
// does not begin with kana. The names are those of Unicode's CLDR, in their short
// forms where it has them.
const _table = '''
ad|Andorra|安道尔|AnDaoEr|アンドラ
ae|United Arab Emirates|阿联酋|ALianQiu|アラブ首長国連邦
af|Afghanistan|阿富汗|AFuHan|アフガニスタン
ag|Antigua & Barbuda|安提瓜和巴布达|AnTiGuaHeBaBuDa|アンティグア・バーブーダ
ai|Anguilla|安圭拉|AnGuiLa|アンギラ
al|Albania|阿尔巴尼亚|AErBaNiYa|アルバニア
am|Armenia|亚美尼亚|YaMeiNiYa|アルメニア
ao|Angola|安哥拉|AnGeLa|アンゴラ
aq|Antarctica|南极洲|NanJiZhou|南極|ナンキョク
ar|Argentina|阿根廷|AGenTing|アルゼンチン
as|American Samoa|美属萨摩亚|MeiShuSaMoYa|米領サモア|ベイリョウサモア
at|Austria|奥地利|AoDiLi|オーストリア
au|Australia|澳大利亚|AoDaLiYa|オーストラリア
aw|Aruba|阿鲁巴|ALuBa|アルバ
ax|Åland Islands|奥兰群岛|AoLanQunDao|オーランド諸島
az|Azerbaijan|阿塞拜疆|ASaiBaiJiang|アゼルバイジャン
ba|Bosnia & Herzegovina|波黑|BoHei|ボスニア・ヘルツェゴビナ
bb|Barbados|巴巴多斯|BaBaDuoSi|バルバドス
bd|Bangladesh|孟加拉国|MengJiaLaGuo|バングラデシュ
be|Belgium|比利时|BiLiShi|ベルギー
bf|Burkina Faso|布基纳法索|BuJiNaFaSuo|ブルキナファソ
bg|Bulgaria|保加利亚|BaoJiaLiYa|ブルガリア
bh|Bahrain|巴林|BaLin|バーレーン
bi|Burundi|布隆迪|BuLongDi|ブルンジ
bj|Benin|贝宁|BeiNing|ベナン
bl|St. Barthélemy|圣巴泰勒米|ShengBaTaiLeiMi|サン・バルテルミー
bm|Bermuda|百慕大|BaiMuDa|バミューダ
bn|Brunei|文莱|WenLai|ブルネイ
bo|Bolivia|玻利维亚|BoLiWeiYa|ボリビア
bq|Caribbean Netherlands|荷属加勒比区|HeShuJiaLeiBiQu|オランダ領カリブ
br|Brazil|巴西|BaXi|ブラジル
bs|Bahamas|巴哈马|BaHaMa|バハマ
bt|Bhutan|不丹|BuDan|ブータン
bw|Botswana|博茨瓦纳|BoCiWaNa|ボツワナ
by|Belarus|白俄罗斯|BaiELuoSi|ベラルーシ
bz|Belize|伯利兹|BoLiZi|ベリーズ
ca|Canada|加拿大|JiaNaDa|カナダ
cd|DR Congo|刚果（金）|GangGuoJin|コンゴ民主共和国
cf|Central African Republic|中非|ZhongFei|中央アフリカ|チュウオウアフリカ
cg|Congo|刚果（布）|GangGuoBu|コンゴ共和国
ch|Switzerland|瑞士|RuiShi|スイス
ci|Côte d'Ivoire|科特迪瓦|KeTeDiWa|コートジボワール
ck|Cook Islands|库克群岛|KuKeQunDao|クック諸島
cl|Chile|智利|ZhiLi|チリ
cm|Cameroon|喀麦隆|KaMaiLong|カメルーン
cn|China|中国|ZhongGuo|中国|チュウゴク
co|Colombia|哥伦比亚|GeLunBiYa|コロンビア
cr|Costa Rica|哥斯达黎加|GeSiDaLiJia|コスタリカ
cu|Cuba|古巴|GuBa|キューバ
cv|Cabo Verde|佛得角|FuDeJiao|カーボベルデ
cw|Curaçao|库拉索|KuLaSuo|キュラソー
cy|Cyprus|塞浦路斯|SaiPuLuSi|キプロス
cz|Czechia|捷克|JieKe|チェコ
de|Germany|德国|DeGuo|ドイツ
dj|Djibouti|吉布提|JiBuTi|ジブチ
dk|Denmark|丹麦|DanMai|デンマーク
dm|Dominica|多米尼克|DuoMiNiKe|ドミニカ国
do|Dominican Republic|多米尼加|DuoMiNiJia|ドミニカ共和国
dz|Algeria|阿尔及利亚|AErJiLiYa|アルジェリア
ec|Ecuador|厄瓜多尔|EGuaDuoEr|エクアドル
ee|Estonia|爱沙尼亚|AiShaNiYa|エストニア
eg|Egypt|埃及|AiJi|エジプト
er|Eritrea|厄立特里亚|ELiTeLiYa|エリトリア
es|Spain|西班牙|XiBanYa|スペイン
et|Ethiopia|埃塞俄比亚|AiSaiEBiYa|エチオピア
eu|European Union|欧盟|OuMeng|欧州連合|オウシュウ
fi|Finland|芬兰|FenLan|フィンランド
fj|Fiji|斐济|FeiJi|フィジー
fk|Falkland Islands|福克兰群岛|FuKeLanQunDao|フォークランド諸島
fm|Micronesia|密克罗尼西亚|MiKeLuoNiXiYa|ミクロネシア連邦
fo|Faroe Islands|法罗群岛|FaLuoQunDao|フェロー諸島
fr|France|法国|FaGuo|フランス
ga|Gabon|加蓬|JiaPeng|ガボン
gb|United Kingdom|英国|YingGuo|イギリス
gd|Grenada|格林纳达|GeLinNaDa|グレナダ
ge|Georgia|格鲁吉亚|GeLuJiYa|ジョージア
gf|French Guiana|法属圭亚那|FaShuGuiYaNa|仏領ギアナ|フツリョウギアナ
gg|Guernsey|根西岛|GenXiDao|ガーンジー
gh|Ghana|加纳|JiaNa|ガーナ
gi|Gibraltar|直布罗陀|ZhiBuLuoTuo|ジブラルタル
gl|Greenland|格陵兰|GeLingLan|グリーンランド
gm|Gambia|冈比亚|GangBiYa|ガンビア
gn|Guinea|几内亚|JiNeiYa|ギニア
gp|Guadeloupe|瓜德罗普|GuaDeLuoPu|グアドループ
gq|Equatorial Guinea|赤道几内亚|ChiDaoJiNeiYa|赤道ギニア|セキドウギニア
gr|Greece|希腊|XiLa|ギリシャ
gt|Guatemala|危地马拉|WeiDiMaLa|グアテマラ
gu|Guam|关岛|GuanDao|グアム
gw|Guinea-Bissau|几内亚比绍|JiNeiYaBiShao|ギニアビサウ
gy|Guyana|圭亚那|GuiYaNa|ガイアナ
hk|Hong Kong|香港|XiangGang|香港|ホンコン
hn|Honduras|洪都拉斯|HongDouLaSi|ホンジュラス
hr|Croatia|克罗地亚|KeLuoDiYa|クロアチア
ht|Haiti|海地|HaiDi|ハイチ
hu|Hungary|匈牙利|XiongYaLi|ハンガリー
id|Indonesia|印度尼西亚|YinDuNiXiYa|インドネシア
ie|Ireland|爱尔兰|AiErLan|アイルランド
il|Israel|以色列|YiSeLie|イスラエル
im|Isle of Man|马恩岛|MaEnDao|マン島
in|India|印度|YinDu|インド
io|British Indian Ocean Territory|英属印度洋领地|YingShuYinDuYangLingDi|英領インド洋地域|エイリョウインド
iq|Iraq|伊拉克|YiLaKe|イラク
ir|Iran|伊朗|YiLang|イラン
is|Iceland|冰岛|BingDao|アイスランド
it|Italy|意大利|YiDaLi|イタリア
je|Jersey|泽西岛|ZeXiDao|ジャージー
jm|Jamaica|牙买加|YaMaiJia|ジャマイカ
jo|Jordan|约旦|YueDan|ヨルダン
jp|Japan|日本|RiBen|日本|ニホン
ke|Kenya|肯尼亚|KenNiYa|ケニア
kg|Kyrgyzstan|吉尔吉斯斯坦|JiErJiSiSiTan|キルギス
kh|Cambodia|柬埔寨|JianPuZhai|カンボジア
ki|Kiribati|基里巴斯|JiLiBaSi|キリバス
km|Comoros|科摩罗|KeMoLuo|コモロ
kn|St. Kitts & Nevis|圣基茨和尼维斯|ShengJiCiHeNiWeiSi|セントクリストファー・ネイビス
kp|North Korea|朝鲜|ChaoXian|北朝鮮|キタチョウセン
kr|South Korea|韩国|HanGuo|韓国|カンコク
kw|Kuwait|科威特|KeWeiTe|クウェート
ky|Cayman Islands|开曼群岛|KaiManQunDao|ケイマン諸島
kz|Kazakhstan|哈萨克斯坦|HaSaKeSiTan|カザフスタン
la|Laos|老挝|LaoWo|ラオス
lb|Lebanon|黎巴嫩|LiBaNen|レバノン
lc|St. Lucia|圣卢西亚|ShengLuXiYa|セントルシア
li|Liechtenstein|列支敦士登|LieZhiDunShiDeng|リヒテンシュタイン
lk|Sri Lanka|斯里兰卡|SiLiLanKa|スリランカ
lr|Liberia|利比里亚|LiBiLiYa|リベリア
ls|Lesotho|莱索托|LaiSuoTuo|レソト
lt|Lithuania|立陶宛|LiTaoWan|リトアニア
lu|Luxembourg|卢森堡|LuSenBao|ルクセンブルク
lv|Latvia|拉脱维亚|LaTuoWeiYa|ラトビア
ly|Libya|利比亚|LiBiYa|リビア
ma|Morocco|摩洛哥|MoLuoGe|モロッコ
mc|Monaco|摩纳哥|MoNaGe|モナコ
md|Moldova|摩尔多瓦|MoErDuoWa|モルドバ
me|Montenegro|黑山|HeiShan|モンテネグロ
mf|St. Martin|法属圣马丁|FaShuShengMaDing|サン・マルタン
mg|Madagascar|马达加斯加|MaDaJiaSiJia|マダガスカル
mh|Marshall Islands|马绍尔群岛|MaShaoErQunDao|マーシャル諸島
mk|North Macedonia|北马其顿|BeiMaQiDun|北マケドニア|キタマケドニア
ml|Mali|马里|MaLi|マリ
mm|Myanmar|缅甸|MianDian|ミャンマー
mn|Mongolia|蒙古|MengGu|モンゴル
mo|Macao|澳门|AoMen|マカオ
mp|Northern Mariana Islands|北马里亚纳群岛|BeiMaLiYaNaQunDao|北マリアナ諸島|キタマリアナ
mq|Martinique|马提尼克|MaTiNiKe|マルティニーク
mr|Mauritania|毛里塔尼亚|MaoLiTaNiYa|モーリタニア
ms|Montserrat|蒙特塞拉特|MengTeSaiLaTe|モントセラト
mt|Malta|马耳他|MaErTa|マルタ
mu|Mauritius|毛里求斯|MaoLiQiuSi|モーリシャス
mv|Maldives|马尔代夫|MaErDaiFu|モルディブ
mw|Malawi|马拉维|MaLaWei|マラウイ
mx|Mexico|墨西哥|MoXiGe|メキシコ
my|Malaysia|马来西亚|MaLaiXiYa|マレーシア
mz|Mozambique|莫桑比克|MoSangBiKe|モザンビーク
na|Namibia|纳米比亚|NaMiBiYa|ナミビア
nc|New Caledonia|新喀里多尼亚|XinKaLiDuoNiYa|ニューカレドニア
ne|Niger|尼日尔|NiRiEr|ニジェール
nf|Norfolk Island|诺福克岛|NuoFuKeDao|ノーフォーク島
ng|Nigeria|尼日利亚|NiRiLiYa|ナイジェリア
ni|Nicaragua|尼加拉瓜|NiJiaLaGua|ニカラグア
nl|Netherlands|荷兰|HeLan|オランダ
no|Norway|挪威|NuoWei|ノルウェー
np|Nepal|尼泊尔|NiPoEr|ネパール
nr|Nauru|瑙鲁|NaoLu|ナウル
nu|Niue|纽埃|NiuAi|ニウエ
nz|New Zealand|新西兰|XinXiLan|ニュージーランド
om|Oman|阿曼|AMan|オマーン
pa|Panama|巴拿马|BaNaMa|パナマ
pe|Peru|秘鲁|BiLu|ペルー
pf|French Polynesia|法属波利尼西亚|FaShuBoLiNiXiYa|仏領ポリネシア|フツリョウポリネシア
pg|Papua New Guinea|巴布亚新几内亚|BaBuYaXinJiNeiYa|パプアニューギニア
ph|Philippines|菲律宾|FeiLvBin|フィリピン
pk|Pakistan|巴基斯坦|BaJiSiTan|パキスタン
pl|Poland|波兰|BoLan|ポーランド
pm|St. Pierre & Miquelon|圣皮埃尔和密克隆|ShengPiAiErHeMiKeLong|サンピエール・ミクロン
pr|Puerto Rico|波多黎各|BoDuoLiGe|プエルトリコ
ps|Palestine|巴勒斯坦|BaLeSiTan|パレスチナ
pt|Portugal|葡萄牙|PuTaoYa|ポルトガル
pw|Palau|帕劳|PaLao|パラオ
py|Paraguay|巴拉圭|BaLaGui|パラグアイ
qa|Qatar|卡塔尔|KaTaEr|カタール
re|Réunion|留尼汪|LiuNiWang|レユニオン
ro|Romania|罗马尼亚|LuoMaNiYa|ルーマニア
rs|Serbia|塞尔维亚|SaiErWeiYa|セルビア
ru|Russia|俄罗斯|ELuoSi|ロシア
rw|Rwanda|卢旺达|LuWangDa|ルワンダ
sa|Saudi Arabia|沙特阿拉伯|ShaTeALaBo|サウジアラビア
sb|Solomon Islands|所罗门群岛|SuoLuoMenQunDao|ソロモン諸島
sc|Seychelles|塞舌尔|SaiSheEr|セーシェル
sd|Sudan|苏丹|SuDan|スーダン
se|Sweden|瑞典|RuiDian|スウェーデン
sg|Singapore|新加坡|XinJiaPo|シンガポール
si|Slovenia|斯洛文尼亚|SiLuoWenNiYa|スロベニア
sk|Slovakia|斯洛伐克|SiLuoFaKe|スロバキア
sl|Sierra Leone|塞拉利昂|SaiLaLiAng|シエラレオネ
sm|San Marino|圣马力诺|ShengMaLiNuo|サンマリノ
sn|Senegal|塞内加尔|SaiNeiJiaEr|セネガル
so|Somalia|索马里|SuoMaLi|ソマリア
sr|Suriname|苏里南|SuLiNan|スリナム
ss|South Sudan|南苏丹|NanSuDan|南スーダン|ミナミスーダン
st|São Tomé & Príncipe|圣多美和普林西比|ShengDuoMeiHePuLinXiBi|サントメ・プリンシペ
sv|El Salvador|萨尔瓦多|SaErWaDuo|エルサルバドル
sx|Sint Maarten|荷属圣马丁|HeShuShengMaDing|シント・マールテン
sy|Syria|叙利亚|XuLiYa|シリア
sz|Eswatini|斯威士兰|SiWeiShiLan|エスワティニ
tc|Turks & Caicos Islands|特克斯和凯科斯群岛|TeKeSiHeKaiKeSiQunDao|タークス・カイコス諸島
td|Chad|乍得|ZhaDe|チャド
tg|Togo|多哥|DuoGe|トーゴ
th|Thailand|泰国|TaiGuo|タイ
tj|Tajikistan|塔吉克斯坦|TaJiKeSiTan|タジキスタン
tk|Tokelau|托克劳|TuoKeLao|トケラウ
tl|Timor-Leste|东帝汶|DongDiWen|東ティモール|ヒガシティモール
tm|Turkmenistan|土库曼斯坦|TuKuManSiTan|トルクメニスタン
tn|Tunisia|突尼斯|TuNiSi|チュニジア
to|Tonga|汤加|TangJia|トンガ
tr|Türkiye|土耳其|TuErQi|トルコ
tt|Trinidad & Tobago|特立尼达和多巴哥|TeLiNiDaHeDuoBaGe|トリニダード・トバゴ
tv|Tuvalu|图瓦卢|TuWaLu|ツバル
tw|Taiwan|台湾|TaiWan|台湾|タイワン
tz|Tanzania|坦桑尼亚|TanSangNiYa|タンザニア
ua|Ukraine|乌克兰|WuKeLan|ウクライナ
ug|Uganda|乌干达|WuGanDa|ウガンダ
us|United States|美国|MeiGuo|アメリカ
uy|Uruguay|乌拉圭|WuLaGui|ウルグアイ
uz|Uzbekistan|乌兹别克斯坦|WuZiBieKeSiTan|ウズベキスタン
va|Vatican City|梵蒂冈|FanDiGang|バチカン
vc|St. Vincent & Grenadines|圣文森特和格林纳丁斯|ShengWenSenTeHeGeLinNaDingSi|セントビンセント・グレナディーン
ve|Venezuela|委内瑞拉|WeiNeiRuiLa|ベネズエラ
vg|British Virgin Islands|英属维尔京群岛|YingShuWeiErJingQunDao|英領バージン諸島|エイリョウバージン
vi|U.S. Virgin Islands|美属维尔京群岛|MeiShuWeiErJingQunDao|米領バージン諸島|ベイリョウバージン
vn|Vietnam|越南|YueNan|ベトナム
vu|Vanuatu|瓦努阿图|WaNuATu|バヌアツ
wf|Wallis & Futuna|瓦利斯和富图纳|WaLiSiHeFuTuNa|ウォリス・フツナ
ws|Samoa|萨摩亚|SaMoYa|サモア
ye|Yemen|也门|YeMen|イエメン
yt|Mayotte|马约特|MaYueTe|マヨット
za|South Africa|南非|NanFei|南アフリカ|ミナミアフリカ
zm|Zambia|赞比亚|ZanBiYa|ザンビア
zw|Zimbabwe|津巴布韦|JinBaBuWei|ジンバブエ
''';
