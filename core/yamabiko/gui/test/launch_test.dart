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
    expect(given.readAsStringSync().trim(),
        '-config "${l.config}" -log "${l.log}"');
  }, skip: !Platform.isWindows);

  test('the service command ends as yamabiko does, and says whose it is',
      () async {
    final core = File('${dir.path}\\service.cmd')
      ..writeAsStringSync('@echo %*> "%~dp0told.txt"\r\n@exit /b 3\r\n');
    final l = CoreLauncher(core.path, '${dir.path}\\yamabiko.toml');
    Future<ProcessResult> run(CoreLauncher l) {
      final (exe, args) =
          l.serviceCommand(['-install', '-config', '"${l.config}"']);
      expect(args.last, contains(' -Verb RunAs'));
      return Process.run(exe, [
        ...args.sublist(0, args.length - 1),
        args.last.replaceFirst(' -Verb RunAs', '')
      ]);
    }

    expect((await run(l)).exitCode, 3);
    expect(
        File('${dir.path}\\told.txt').readAsStringSync().trim(),
        matches(RegExp(
            '^-install -config "${RegExp.escape(l.config)}" -for S-1-5-21-[-0-9]+\$')));
    // Not started at all, as where the rights are refused, is no success.
    final none =
        await run(CoreLauncher('${dir.path}\\nothing-here.exe', l.config));
    expect(none.exitCode, isNot(0));
    expect('${none.stderr}', contains('Start-Process'));
  }, skip: !Platform.isWindows);

  test('a first start gives what was pasted on standard input, and starts',
      () async {
    final core = File('${dir.path}\\first.cmd')
      ..writeAsStringSync('@echo off\r\n'
          'if "%1"=="-init" goto init\r\n'
          'echo %*> "%~dp0started.txt"\r\nexit /b 0\r\n'
          ':init\r\n'
          'findstr "^" > "%~dp0pasted.txt"\r\n'
          'if "%5"=="zz" echo yamabiko: no such country>&2\r\n'
          'if "%5"=="zz" exit /b 1\r\n'
          'echo socks-listen = "127.0.0.1:1080"> %3\r\n');
    final l = CoreLauncher(core.path, '${dir.path}\\first\\yamabiko.toml',
        first: true);
    await expectLater(
        l.begin('tsubasa://pw@192.0.2.1:15300', home: 'zz', withSystem: false),
        throwsA(isA<StartFailed>()
            .having((e) => '$e', 'what it says', 'no such country')));
    expect(File(l.config).existsSync(), isFalse);
    final now = await l.begin('tsubasa://pw@192.0.2.1:15300',
        home: '', withSystem: false);
    expect(File('${dir.path}\\pasted.txt').readAsStringSync().trim(),
        'tsubasa://pw@192.0.2.1:15300');
    expect((now.config, now.first), (l.config, false));
    final started = File('${dir.path}\\started.txt');
    for (var i = 0; i < 40 && !started.existsSync(); i++) {
      await Future<void>.delayed(const Duration(milliseconds: 250));
    }
    expect(started.readAsStringSync(), contains('-config'));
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

  test(
      'on a Mac yamabiko is among the bundle\'s helpers, the configuration in the user\'s Library',
      () {
    final l = CoreLauncher.find(
        environment: {'HOME': '/Users/me'},
        panelExecutable: '/Applications/Yamabiko.app/Contents/MacOS/Yamabiko',
        windows: false,
        mac: true,
        exists: (p) => !p.startsWith('/Library/'))!;
    expect(l.core, '/Applications/Yamabiko.app/Contents/Helpers/yamabiko');
    expect(l.config,
        '/Users/me/Library/Application Support/yamabiko/yamabiko.toml');
    expect(
        CoreLauncher.find(
                environment: {'HOME': '/Users/me'},
                panelExecutable: '/opt/yamabiko/yamabiko_gui',
                windows: false,
                mac: false,
                exists: (p) => true)!
            .config,
        '/opt/yamabiko/yamabiko.toml');
  });

  test('on a Mac a service comes before what is beside the panel', () {
    CoreLauncher at(bool Function(String) exists) => CoreLauncher.find(
        environment: {'HOME': '/Users/me'},
        panelExecutable: '/Applications/Yamabiko.app/Contents/MacOS/Yamabiko',
        windows: false,
        mac: true,
        exists: exists)!;
    final its = at((p) => true);
    expect((
      its.core,
      its.config,
      its.service
    ), (
      '/Applications/Yamabiko.app/Contents/Helpers/yamabiko',
      '/Library/Application Support/yamabiko/yamabiko.toml',
      true
    ));
    expect(its.control(),
        'unix:/Library/Application Support/yamabiko/yamabiko.sock');
    expect(its.socket, '/Library/Application Support/yamabiko/yamabiko.sock');
    expect(const CoreLauncher('y', r'C:\my.apps\at work.toml').socket,
        r'C:\my.apps\at work.sock');
    expect(const CoreLauncher('y', '/my.apps/work').socket, '/my.apps/work.sock');
    expect(at((p) => p != '/Library/PrivilegedHelperTools/yamabiko').service,
        isFalse,
        reason: 'a configuration left by a service that was taken away');
  });

  test('on a Mac the rights are asked through osascript, for one command', () {
    const l = CoreLauncher(
        "/Applications/It's \"here\"/Yamabiko.app/Contents/Helpers/yamabiko",
        '/Users/me/Library/Application Support/yamabiko/yamabiko.toml');
    final (exe, args) =
        l.serviceCommand(['-install', '-config', l.config], user: '501');
    expect(exe, 'osascript');
    expect(args, [
      '-e',
      // ignore: lines_longer_than_80_chars
      'do shell script "\'/Applications/It\'\\\\\'\'s \\"here\\"/Yamabiko.app/Contents/Helpers/yamabiko\' \'-install\' \'-config\' \'/Users/me/Library/Application Support/yamabiko/yamabiko.toml\' \'-for\' \'501\'" with administrator privileges'
    ]);
  });

  test('what osascript says of a failure is said without what is around it',
      () {
    expect(
        CoreLauncher.whyNot(
            '0:215: execution error: 2026/12/27 12:00:00 yamabiko: PACKET MODE\r'
            '2026/12/27 12:00:01 yamabiko: the service does not stop: launchctl (1)\n'),
        'the service does not stop: launchctl');
    expect(
        CoreLauncher.whyNot('0:90: execution error: User canceled. (-128)\n'),
        'User canceled.');
    expect(CoreLauncher.whyNot(''), '');
  });

  test('the part of a Mac\'s service that is always there starts yamabiko',
      () async {
    // In its place, one that says twice that yamabiko still runs.
    final at = InternetAddress('${dir.path}/keeper.sock',
        type: InternetAddressType.unix);
    final server = await HttpServer.bind(at, 0);
    final asked = <String>[];
    server.listen((r) {
      asked.add('${r.method} ${r.uri.path}');
      r.response
        ..statusCode = asked.length < 3 ? 409 : 204
        ..close();
    });
    expect(await CoreLauncher.askKeeper(at.address), isTrue);
    expect(asked, ['POST /start', 'POST /start', 'POST /start']);
    await server.close(force: true);
    expect(await CoreLauncher.askKeeper(at.address), isFalse);
  }, skip: Platform.isWindows);
}
