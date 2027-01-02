# The trial application for iOS

One screen: a configuration, start and stop, and a fetch through yamabiko's proxy with its time and speed. It
opens no VPN. It is there to see that the core runs on a phone, what it costs in battery and memory, and to
test it in a simulator.

```sh
sh mobile/bind.sh     # on a Mac with Xcode: Yamabiko.xcframework
mkdir -p mobile/trial/packages/yamabiko_core/ios/yamabiko_core/Frameworks
cp -R Yamabiko.xcframework mobile/trial/packages/yamabiko_core/ios/yamabiko_core/Frameworks/
cd mobile/trial
flutter pub get
flutter build ios --release --no-codesign
```

To put it on a phone, open `ios/Runner.xcworkspace` in Xcode, set your team and an identifier of your own, and
run it. A free Apple ID is enough for this application; it then runs for seven days.

`integration_test/app_test.dart` runs it in a simulator against `tool/trialexit`, a server without an adapter.
The button at the top right copies a report for an [issue](https://github.com/AFK-in-RL/yamabiko/issues),
without passwords, keys and addresses.
