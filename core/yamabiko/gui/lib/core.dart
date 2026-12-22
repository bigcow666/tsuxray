// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
//
// Starting the core from the panel. The panel and yamabiko itself are two
// programs: yamabiko owns the adapter and the routes and needs administrator
// rights for them, the panel only talks to it. When the two are installed side
// by side the panel can start yamabiko, asking the system for those rights
// where its configuration needs them.

import 'dart:io';

/// Where yamabiko and its configuration are, if the panel can find them.
class CoreLauncher {
  final String core;
  final String config;
  const CoreLauncher(this.core, this.config);

  /// Looks beside the panel's own executable for `yamabiko` (`yamabiko.exe` on
  /// Windows) and `yamabiko.toml`; `YAMABIKO_CORE` and `YAMABIKO_CONFIG` name
  /// them outright. Null when either is missing.
  ///
  /// On a Mac the panel is an application bundle, which is not a place to
  /// keep what changes: yamabiko is among the bundle's helpers
  /// (`Contents/Helpers/yamabiko`), and the configuration in the user's
  /// `Library/Application Support/yamabiko`.
  static CoreLauncher? find({
    Map<String, String>? environment,
    String? panelExecutable,
    bool? windows,
    bool? mac,
    bool Function(String path)? exists,
  }) {
    final env = environment ?? Platform.environment;
    final onWindows = windows ?? Platform.isWindows;
    final onMac = mac ?? (windows == null && Platform.isMacOS);
    final there = exists ?? (String p) => File(p).existsSync();
    final sep = onWindows ? r'\' : '/';
    final dir = _dirOf(panelExecutable ?? Platform.resolvedExecutable, sep);
    final core = env['YAMABIKO_CORE'] ??
        (onMac
            ? '${_dirOf(dir, sep)}/Helpers/yamabiko'
            : '$dir$sep${onWindows ? 'yamabiko.exe' : 'yamabiko'}');
    final config = env['YAMABIKO_CONFIG'] ??
        (onMac
            ? '${env['HOME'] ?? ''}/Library/Application Support/yamabiko/yamabiko.toml'
            : '$dir${sep}yamabiko.toml');
    if (!there(core) || !there(config)) return null;
    return CoreLauncher(core, config);
  }

  static String _dirOf(String path, String sep) {
    final cut = path.lastIndexOf(sep);
    return cut < 0 ? '.' : path.substring(0, cut);
  }

  /// Where the configuration at [configPath] says yamabiko answers
  /// (`control`): `unix:PATH`, PATH taken from the configuration's directory
  /// where it is relative, as yamabiko takes it, or `http://ADDRESS`. Null
  /// where it names none.
  static String? controlIn(String toml, String configPath, {bool? windows}) {
    final onWindows = windows ?? Platform.isWindows;
    for (final raw in toml.split('\n')) {
      final line = raw.trim();
      if (line.startsWith('[')) break; // the key is a top-level one
      final m = RegExp(r'''^control\s*=\s*["']([^"']*)["']''').firstMatch(line);
      if (m == null) continue;
      final addr = m.group(1)!.trim();
      if (addr.isEmpty) return null;
      if (!addr.startsWith('unix:')) return 'http://$addr';
      final path = addr.substring(5);
      final absolute = onWindows
          ? RegExp(r'^([A-Za-z]:)?[\\/]').hasMatch(path)
          : path.startsWith('/');
      if (absolute) return addr;
      final sep = onWindows ? r'\' : '/';
      return 'unix:${_dirOf(configPath, sep)}$sep$path';
    }
    return null;
  }

  /// Whether a configuration makes yamabiko create a network adapter, which is
  /// what needs administrator rights. One that only listens as a local proxy
  /// (`socks-listen`) does not.
  static bool needsRights(String toml) {
    for (final raw in toml.split('\n')) {
      final line = raw.trim();
      if (line.startsWith('[')) break; // the key is a top-level one
      final m =
          RegExp(r'''^socks-listen\s*=\s*["']([^"']*)["']''').firstMatch(line);
      if (m != null && m.group(1)!.trim().isNotEmpty) return false;
    }
    return true;
  }

  /// What a shell is told, to start yamabiko and leave it running with none
  /// of its output held.
  String shellLine() {
    String sh(String s) => "'${s.replaceAll("'", "'\\''")}'";
    return '${sh(core)} -config ${sh(config)} > /dev/null 2>&1 &';
  }

  /// The command that starts yamabiko: directly, or through the system's
  /// prompt for administrator rights.
  (String executable, List<String> arguments) command(
      {required bool windows, required bool withRights, bool mac = false}) {
    if (!withRights) return (core, ['-config', config]);
    if (mac) {
      // The system's own prompt for an administrator's password, which
      // osascript shows for a shell command. The command leaves yamabiko
      // running behind it, with nothing of its output held: osascript ends
      // when the prompt is answered, and says so if it was refused.
      final quoted = shellLine().replaceAll(r'\', r'\\').replaceAll('"', r'\"');
      return (
        'osascript',
        ['-e', 'do shell script "$quoted" with administrator privileges']
      );
    }
    if (!windows) return ('pkexec', [core, '-config', config]);
    String q(String s) => "'${s.replaceAll("'", "''")}'";
    return (
      'powershell.exe',
      [
        '-NoProfile',
        '-NonInteractive',
        '-WindowStyle',
        'Hidden',
        '-Command',
        // Start-Process joins its arguments with spaces and quotes none of them,
        // so a path with a space in it carries its own double quotes.
        'Start-Process -FilePath ${q(core)} -ArgumentList ${q('-config')},${q('"$config"')} '
            '-Verb RunAs -WindowStyle Hidden',
      ]
    );
  }

  /// Starts yamabiko: at once where it needs no rights, and where it does,
  /// once the system's prompt for them has been answered. Whether yamabiko
  /// came up shows in the panel's next poll. Throws if the command could not
  /// be run, or if the rights were not given.
  Future<void> start() async {
    final withRights = needsRights(await File(config).readAsString());
    final (exe, args) = command(
        windows: Platform.isWindows,
        mac: Platform.isMacOS,
        withRights: withRights);
    if ((Platform.isWindows || Platform.isMacOS) && withRights) {
      await askThrough(exe, args);
      return;
    }
    await Process.start(exe, args, mode: ProcessStartMode.detached);
  }

  /// Runs the program that asks the system for rights (PowerShell on
  /// Windows, osascript on a Mac) and waits for it to end, which it does when
  /// the prompt has been answered: yamabiko is then started by the system and
  /// outlives both.
  ///
  /// It is not started detached, as yamabiko itself is. PowerShell is a
  /// console program and a detached process has no console: started so it
  /// runs nothing and ends at once with a status of 0 (Windows 11, Windows
  /// PowerShell 5.1). Started attached it is given no window to show, and its
  /// status says whether the rights were given.
  static Future<void> askThrough(String exe, List<String> args) async {
    final r = await Process.run(exe, args);
    if (r.exitCode == 0) return;
    final said = '${r.stderr}'
        .split('\n')
        .map((l) => l.trim())
        .firstWhere((l) => l.isNotEmpty, orElse: () => 'status ${r.exitCode}');
    throw StartFailed(
        'administrator rights were not given, or yamabiko could not be '
        'started: $said');
  }
}

/// Why yamabiko was not started, in words for the person at the panel.
class StartFailed implements Exception {
  final String why;
  const StartFailed(this.why);
  @override
  String toString() => why;
}
