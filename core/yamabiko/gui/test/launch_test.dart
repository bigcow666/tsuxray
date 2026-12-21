// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:yamabiko_gui/core.dart';

/// The command that asks for rights, with what PowerShell is told to do
/// replaced: the same program and the same options the panel starts it with.
(String, List<String>) asking(String what) {
  const l = CoreLauncher(r'C:\y\yamabiko.exe', r'C:\y\yamabiko.toml');
  final (exe, args) = l.command(windows: true, withRights: true);
  return (exe, [...args.sublist(0, args.length - 1), what]);
}

void main() {
  // These run the real PowerShell: what the panel starts must do something,
  // which no reading of the command line can show.
  final dir = Directory.systemTemp.createTempSync("yamabiko launch it's");
  tearDownAll(() => dir.deleteSync(recursive: true));

  test('started as the panel starts it, PowerShell runs what it is told',
      () async {
    final out = File('${dir.path}\\ran.txt');
    final (exe, args) = asking(
        "Set-Content -LiteralPath '${out.path.replaceAll("'", "''")}' -Value ran");
    await CoreLauncher.askThrough(exe, args);
    expect(out.existsSync(), isTrue,
        reason: 'PowerShell ended without running its command');
    expect(out.readAsStringSync().trim(), 'ran');
  }, skip: !Platform.isWindows);

  test('the command starts yamabiko with its configuration, spaces and all',
      () async {
    // In yamabiko's place, a program that writes down what it was given. The
    // command is the panel's own but for the rights, which would stop this
    // at the system's prompt.
    final core = File('${dir.path}\\yamabiko.cmd')
      ..writeAsStringSync('@echo %*> "%~dp0given.txt"\r\n');
    final l = CoreLauncher(core.path, '${dir.path}\\yamabiko.toml');
    final (exe, args) = l.command(windows: true, withRights: true);
    final start = args.last;
    expect(start, contains(' -Verb RunAs'));
    await CoreLauncher.askThrough(exe, [
      ...args.sublist(0, args.length - 1),
      start.replaceFirst(' -Verb RunAs', '')
    ]);
    final given = File('${dir.path}\\given.txt');
    for (var i = 0; i < 40 && !given.existsSync(); i++) {
      await Future<void>.delayed(const Duration(milliseconds: 250));
    }
    expect(given.existsSync(), isTrue, reason: 'yamabiko was not started');
    expect(given.readAsStringSync().trim(), '-config "${l.config}"');
  }, skip: !Platform.isWindows);

  test('a start that fails is said, with what the system said', () async {
    final (exe, args) = asking(
        "Start-Process -FilePath '${dir.path.replaceAll("'", "''")}\\nothing-here.exe' -Verb RunAs -WindowStyle Hidden");
    await expectLater(
        CoreLauncher.askThrough(exe, args),
        throwsA(isA<StartFailed>().having(
            (e) => '$e',
            'what it says',
            allOf(
                contains('could not be started'), contains('Start-Process')))));
  }, skip: !Platform.isWindows);
}
