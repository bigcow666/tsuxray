# yamabiko on iPhone and iPad: building it

For using it, see [Systems: iPhone and iPad](../../docs/systems.md#iphone-and-ipad).

A preview, for iOS 16 and later.

## Build

macOS with Xcode, XcodeGen, Go and Flutter, and a **paid** Apple Developer membership. A free Apple ID does
not get the Network Extensions capability, and a build signed with one does not install.

```sh
sh mobile/bind.sh                       # the core: Yamabiko.xcframework
mkdir -p mobile/vpn/Frameworks
cp -R Yamabiko.xcframework mobile/vpn/Frameworks/
sh mobile/vpn/panel.sh                  # the panel; "panel.sh debug" for a simulator
cd mobile/vpn
xcodegen generate
open YamabikoVPN.xcodeproj
```

In Xcode, set your team on both targets, and bundle identifiers of your own. The extension's has to be the
application's with `.tunnel` behind it.

**Without signing**, as the release is built:

```sh
xcodebuild -project YamabikoVPN.xcodeproj -scheme YamabikoVPN \
  -configuration Release -sdk iphoneos -derivedDataPath build CODE_SIGNING_ALLOWED=NO build
sh pack.sh build/Build/Products/Release-iphoneos/YamabikoVPN.app yamabiko-vpn-unsigned.ipa
```

`pack.sh` puts the entitlements in, which TrollStore keeps. Anybody else has to sign the application and the
extension with identifiers of their own and a profile for each that has the Network Extensions entitlement.

## What is where

| | |
|---|---|
| `Tunnel/` | the packet tunnel extension: gives the system's adapter what the core asks for, and carries packets between them |
| `App/` | the application, with the panel from `gui/lib`. It keeps the configuration and turns the VPN on and off |
| `Look/` | goes through the application's pages in a simulator and takes a picture of each |
| `project.yml` | describes the Xcode project; no project file and no team is kept |
| `../tunnel.go`, `../mobile.go` | the core's side, bound with gomobile |

## What is different from a computer

- **What goes direct** is kept outside by the system, which is given the networks as excluded routes. If it
  refuses so many, the core sends them out itself.
- **The keys** are derived in the application, because that takes 64 MB and an extension may use 50.
- **Memory** is the hard limit: iOS ends an extension that passes 50 MB, without a word. The core asks the
  system how much is left after each collection of garbage, keeps 5 MB clear, and takes in less when it runs
  short. The next start says in the log how the last one ended.
- **The control interface** has no port: the application asks the extension through the system's messages.
  With some signatures the system passes none on. The application asks at an address inside the tunnel then,
  with a word that it has given the extension at the start.
- **Rules by program** are refused, and a server set to TCP is reached over UDP.

## What is checked

On a computer: the core with an adapter that is played, against a real server, including a configuration that
changes while a connection is open; and every page of the panel on five screen sizes in three languages. In a
simulator on GitHub's Macs: the application's pages.
