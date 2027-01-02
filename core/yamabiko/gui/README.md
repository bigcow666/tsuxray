# The panel: building it

For using it, see [The panel](../docs/panel.md). This page is for working on it.

It is a Flutter application for Windows, macOS, Linux, Android and iOS. yamabiko itself is a separate program,
which owns the network adapter and the routes and needs administrator rights; the panel only talks to it, over
the [control interface](../docs/control.md).

## Run it

Flutter 3.47 or later (3.50.3 is used here), and the desktop toolchain of your system: Visual Studio with
"Desktop development with C++" on Windows; clang, cmake, ninja, pkg-config and the headers of GTK 3 on Linux;
Xcode on macOS.

```sh
cd gui
flutter pub get
flutter run -d windows        # or macos, linux
```

The panel looks for `yamabiko.toml` beside it (on Linux in `~/.config/yamabiko`, on a Mac in
`~/Library/Application Support/yamabiko`) and asks the yamabiko that this file's `control` names. To have it
use others:

| | |
|---|---|
| `YAMABIKO_CONFIG`, `YAMABIKO_CORE` | the configuration, and the yamabiko that it starts |
| `--dart-define=YAMABIKO_CONTROL=unix:PATH` | the control address itself |

## Build it

| system | |
|---|---|
| Windows | `flutter clean && flutter build windows --release`, then `go run ./gui/tool/checkicons <Release folder>` from the root |
| Linux | `sh tools/linux/panel.sh OUT VERSION` makes the archive that ends in `-panel` |
| macOS | `sh tools/macos/panel.sh OUT VERSION` makes `Yamabiko.app` and its archive |
| Android | [android/README.md](android/README.md) |
| iPhone and iPad | [mobile/vpn/README.md](../mobile/vpn/README.md) |

`checkicons` is there because Flutter sometimes leaves an older build's icon font in place, and new icons are
then blank.

## Before a release

`flutter analyze` and `flutter test`. Then start yamabiko from the panel once by hand: no test gets past the
system's question for administrator rights.

## What is where

| | |
|---|---|
| `lib/core.dart` | the way to yamabiko |
| `lib/*page.dart` | the pages |
| `lib/ruletable.dart`, `lib/rules.dart` | the table of rules |
| `lib/phone.dart`, `lib/desktop.dart` | what is different on phones and computers |
| `lib/l10n.dart` | every text, in three languages |
| `tray_linux/` | the tray icon on Linux, made here because the usual plugin needs libraries that many systems lack |
