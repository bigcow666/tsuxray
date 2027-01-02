# yamabiko on phones

| | |
|---|---|
| [`vpn/`](vpn/README.md) | yamabiko as the VPN of an iPhone or iPad |
| [`../gui/android/`](../gui/android/README.md) | yamabiko as the VPN of an Android phone |
| [`trial/`](trial/README.md) | a small iOS application that fetches a page through yamabiko's proxy, without a VPN |

`mobile.go` and `tunnel.go` are the core's side of all three, in types that gomobile can bind. `bind.sh` makes
the framework for iOS; `gui/android/core.sh` makes the library for Android.

To use yamabiko on a phone, see [Systems](../docs/systems.md#android).
