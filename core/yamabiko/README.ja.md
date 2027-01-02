<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="gui/docs/cover-dark.png">
    <img src="gui/docs/cover.png" alt="yamabiko: やまびこ、みちびく！ (Yamabiko, michibiku!)" width="100%">
  </picture>
</p>

[English](README.md) | **日本語**

# yamabiko

**回線の質が悪くても速く、どの接続をどこへ通すかを自分で決められる VPN アプリです。** yamabiko は通信を [tsubasa](https://github.com/AFK-in-RL/tsubasa/blob/main/README.ja.md) で自分のサーバーまで運びます。tsubasa は失われたパケットを、送り直しを待たずに作り直します。何をサーバーに通し、何を直接出すかは、サイト、国、プログラムごとに決められます。

![パネル：使っているサーバーの駅名標、ほかのサーバー、それぞれへの経路](gui/docs/service.png)

## 入れる

すべて[最新のリリース](https://github.com/AFK-in-RL/yamabiko/releases/latest)にあります。

| | 取るもの | そのあと |
|---|---|---|
| **Windows** 10、11 | `…-windows-amd64.zip` | 展開して `yamabiko_gui.exe` を開く |
| **macOS** | `…-macos-panel.zip` | `Yamabiko.app` を開く（[最初の 1 回](docs/systems.md#macos)） |
| **Linux**（デスクトップ） | `…-linux-amd64-panel.tar.gz` | 展開して `yamabiko_gui` を開く |
| **Linux**（画面なし） | `…-linux-amd64.tar.gz` | [コマンドで動かす](#パネルを使わない場合) |
| **OpenWrt** のルーター | `…-linux-amd64.tar.gz` | [専用のページ](docs/openwrt.md)（英語） |
| **Android** 8 以降 | `…-android-arm64.apk` | 開く。プレビュー版 |
| **iPhone**、**iPad** | `yamabiko-vpn-unsigned.ipa` | [署名が必要](docs/systems.md#iphone-and-ipad)。プレビュー版 |

ARM のプロセッサでは `amd64` の代わりに `arm64` を取ってください。FreeBSD 用もあります。

## はじめかた

**1. サーバー。** Linux のサーバーで、root で [`tsubasa-tun`](https://github.com/AFK-in-RL/tsubasa/releases/latest) を実行します。

```sh
export TSUBASA_PASSWORD='a long random secret'
tsubasa-tun -mode server -tun-addr 10.9.0.1/24 -gateway -fec -streams -multi
```

もう一度、`-link` とサーバーのアドレスを付けて実行すると、リンクを表示して終わります。

```sh
tsubasa-tun -mode server -tun-addr 10.9.0.1/24 -gateway -fec -streams -multi -link 203.0.113.5
```

**2. リンク。** パネルに貼り付け、自国のサイトをトンネルの外に置きたい場合は国を選び、**運行開始** を押します。

これで、選んだ国のもの以外はすべてサーバーを通ります。マシンと同時に起動させる、ほかの人のパスワードを作る、更新するといったことは [Running a server](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/server.md)（英語）にあります。

## できること

- **何をどこへ通すかを選べます。** サイト、公開されているリスト、国、プログラム、ポートごとの規則です。保存する前に、接続を 1 つ試せます。[Routing](docs/routing.md)（英語）
- **広告とトラッカーをブロックできます。** 設定はひとつ。すべてのプログラムと、ここを経由する機器に効きます。
- **複数のサーバーを同時に使えます。** 動画はこちら、仕事はあちら。複数を指定すれば、いつも一番近いものを使います。
- **先に確認できます。** プログラムの新しい接続を、許可するまで待たせます。AI エージェントを使うときに便利です。
- **家じゅうの機器で使えます。** テレビやゲーム機も、何も入れずにサーバーを通ります。[For all devices at home](docs/home.md)（英語）
- **自分のマシンにどこからでも届きます。** `http://nas.internal` が、ポートを開けずに使えます。[Your own machines](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/machines.md)（英語）
- **プログラムの動きが見えます。** それぞれが何に、どの経路で、どの規則でつながっているか。
- **難しいネットワークも通ります。** UDP が遅くされる、切られる、通らないところでも。[Difficult networks](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/difficult-networks.md)（英語）
- **ワンクリックで更新できます。** サーバーも一緒に更新されます。

## パネルを使わない場合

```sh
echo 'tsubasa://…' | yamabiko -config yamabiko.toml -init -home jp   # 設定を作る。-home は自分の国
sudo yamabiko -config yamabiko.toml                                  # 動かす
sudo yamabiko -config yamabiko.toml -install                         # またはシステムと同時に起動するサービスにする
```

Windows では、管理者として開いたターミナルで `sudo` を付けずに同じように実行します。すべての設定は、1 行ずつの説明とともに [`yamabiko.example.toml`](yamabiko.example.toml) にあります。

管理者権限がない場合は、[ローカルのプロキシ](docs/home.md#as-a-proxy)として動かせます。プロキシは受け取ったものをすべてトンネルに通し、規則は使えません。

## 文書（英語）

| | |
|---|---|
| [The panel](docs/panel.md) | 各ページの見方 |
| [Routing](docs/routing.md) | 規則、リスト、複数のサーバー、なぜそこを通ったか |
| [Settings](docs/settings.md) | すべての設定と、省略したときの値 |
| [Systems](docs/systems.md) | Windows、macOS、Linux、Android、iPhone、FreeBSD での入れ方と違い |
| [For all devices at home](docs/home.md) | 家のネットワークのゲートウェイ、またはプロキシとして。[OpenWrt](docs/openwrt.md) |
| [Control](docs/control.md) | スクリプトからの操作 |
| [Troubleshooting](https://github.com/AFK-in-RL/tsubasa/blob/main/docs/troubleshooting.md) | 遅い、つながらない |
| [Changelog](https://github.com/AFK-in-RL/yamabiko/blob/main/CHANGELOG.md) | 変更点 |

## システムごとの違い

| | Windows | Linux | macOS | FreeBSD | Android | iPhone |
|---|---|---|---|---|---|---|
| 機器のすべての通信 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| パネル | ✓ | ✓ | ✓ | – | ✓ | ✓ |
| サイト、リスト、国、ポートの規則 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| プログラムの規則 | ✓ | ✓ | – | – | 使うアプリを選ぶ | – |
| ほかの機器のゲートウェイ | – | ✓ | – | – | – | – |
| UDP が通らないとき TCP として送る | ✓ | ✓ | ✓ | – | – | – |
| システムと同時に起動 | ✓ | ✓ | ✓ | – | ✓ | – |

詳しくは [Systems](docs/systems.md)（英語）にあります。

## コミュニティ

質問や雑談：<https://t.me/tsubasahub>。リリースのお知らせ：<https://t.me/tsubasafly>。
不具合：[issues](https://github.com/AFK-in-RL/yamabiko/issues)。セキュリティ：[SECURITY.md](SECURITY.md)（英語）。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/AFK-in-RL/yamabiko/stats/stars-dark.svg">
  <img src="https://raw.githubusercontent.com/AFK-in-RL/yamabiko/stats/stars.svg" alt="yamabiko: stars and forks over time" width="100%">
</picture>

yamabiko が役に立ったら、Solana の USDT または USDC を `AQ4poB1f5ur8Q2AaRPVoMwq5ZkTLGYBMy7HPe3DW3YwQ` に送ることができます。お礼として受け取るもので、サポートや商用ライセンスの対価ではありません。

## ライセンス

[PolyForm Noncommercial 1.0.0](LICENSE)。ソースは公開されていて、非商用の目的なら自由に使い、変え、渡すことができます。会社の中での利用も含め、商用には作者のライセンスが必要です。issue で問い合わせてください。渡すときは、ライセンスと [NOTICE](NOTICE) の表示を添えてください。

作者はほかのライセンスでは公開していません。MIT、GPL、AGPL と書かれた複製があっても、その権利は得られません。変更を送った場合は、作者がこのライセンスとそのほかの条件で配布することに同意したものとします。使っているライブラリにはそれぞれのライセンスがあり、各リリースの `THIRD-PARTY-LICENSES.txt` に一覧があります。
