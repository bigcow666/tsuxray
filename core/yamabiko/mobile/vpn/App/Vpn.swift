// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

#if !targetEnvironment(simulator)

import Foundation
import NetworkExtension
import Yamabiko

/// The VPN that the system has for this application. The tunnel runs in the extension's
/// process: it is asked through provider messages, which reach nobody but this application's
/// own extension, and do not reach that where the system takes the two for somebody else's, by
/// what they were signed with. It is asked by way of the tunnel itself then.
@MainActor
final class Vpn {
  /// Told of each change; the second is why it has ended, where it did by itself: "memory"
  /// where the system ended it, or in words.
  var changed: ((VpnState, String) -> Void)?

  private var manager: NETunnelProviderManager?
  private var was = VpnState.off
  private var waiting: [CheckedContinuation<Void, Never>] = []  // for it to end
  private var asked: [Int: CheckedContinuation<Data?, Never>] = [:]
  private var questions = 0
  private var passes: Bool?  // whether the system passes a question on; nil: not known yet

  var now: VpnState {
    switch manager?.connection.status {
    case .connected, .reasserting: return .on
    case .connecting: return .starting
    case .disconnecting: return .stopping
    default: return .off
    }
  }

  init() {
    // Of any connection: a manager may have another after it was saved.
    NotificationCenter.default.addObserver(
      forName: .NEVPNStatusDidChange, object: nil, queue: .main
    ) { [weak self] _ in
      Task { @MainActor in await self?.tell() }
    }
  }

  /// Finds it, if the system has it already.
  func load() async {
    manager = try? await NETunnelProviderManager.loadAllFromPreferences().first
    was = now
  }

  private func tell() async {
    let now = self.now
    if now != was {
      was = now
      if now != .on {  // there is nobody to answer any more
        forget()
        passes = nil
      }
      let why = now == .off ? await ended() : ""
      if now == self.now { changed?(now, why) }
    }
    waiting.forEach { $0.resume() }
    waiting = []
  }

  /// Has nothing wait any more that was asked: of what was under way when the application was
  /// put aside the answer may never come.
  func forget() {
    asked.values.forEach { $0.resume(returning: nil) }
    asked = [:]
    MobileForget()
  }

  /// Why the tunnel ended, or did not start, where a reason was given: by the extension or,
  /// for one that it ended itself, by the system. There is none where a person turned it off.
  /// (Asked of a configuration the system has not got yet, status .invalid, the system's call
  /// brings the application down.)
  private func ended() async -> String {
    guard let connection = manager?.connection, connection.status == .disconnected else { return "" }
    let error: NSError? = await withCheckedContinuation { said in
      connection.fetchLastDisconnectError { said.resume(returning: $0 as NSError?) }
    }
    guard let error else { return "" }
    let killed =
      error.domain == NEVPNConnectionErrorDomain
      && error.code == NEVPNConnectionError.pluginFailed.rawValue
    return killed ? "memory" : error.localizedDescription
  }

  /// Has it start; what comes of that is told. The system asks the person, the first time,
  /// whether this application may add a VPN.
  func start() async throws {
    let manager = self.manager ?? NETunnelProviderManager()
    _ = try await give(manager)
    self.manager = manager
    try manager.connection.startVPNTunnel()
  }

  /// Ends it, and returns when it has ended.
  func stop() async {
    manager?.connection.stopVPNTunnel()
    while now != .off {
      await withCheckedContinuation { waiting.append($0) }
    }
  }

  /// Has the VPN go by the configuration as it is now: from its next start on, and at once if
  /// it runs, which says then what of it is in effect. One that was never started has it from
  /// its first.
  func apply() async throws -> String? {
    guard let manager else { return nil }
    let (text, keys) = try await give(manager)
    return try await ask(TunnelRequest(method: "POST", target: "/take", body: text, keys: keys))?.said
  }

  /// Gives the system the configuration for its VPN, with the keys of its passwords: a
  /// derivation takes 64 MiB, which this process has and the extension has not.
  private func give(_ manager: NETunnelProviderManager) async throws -> (String, String) {
    let text = try Kept.configuration
    let keys = try await away { () throws -> String in
      var error: NSError?
      let keys = MobileDeriveKeys(text, &error)
      if let error { throw error }
      return keys
    }
    let proto = NETunnelProviderProtocol()
    proto.providerBundleIdentifier = (Bundle.main.bundleIdentifier ?? "") + ".tunnel"
    proto.serverAddress = "yamabiko"  // shown in Settings; the servers are in the configuration
    proto.providerConfiguration = [
      Shared.configKey: text, Shared.keysKey: keys, Shared.wordKey: word ?? UUID().uuidString,
    ]
    manager.protocolConfiguration = proto
    manager.localizedDescription = "yamabiko"
    manager.isEnabled = true
    try await manager.saveToPreferences()
    try await manager.loadFromPreferences()  // the system's copy is the one that can be started
    return (text, keys)
  }

  /// What the application says for the tunnel to answer it: the same for as long as the system
  /// has the VPN.
  private var word: String? {
    let proto = manager?.protocolConfiguration as? NETunnelProviderProtocol
    return proto?.providerConfiguration?[Shared.wordKey] as? String
  }

  /// Asks the extension; nil where there is none to answer.
  func ask(_ request: TunnelRequest) async -> TunnelAnswer? {
    if passes != false, let answer = await passed(on: request) {
      passes = true
      return answer
    }
    guard now == .on, passes != true, let word = self.word else { return nil }
    let answer = try? await away {
      MobileAsk(word, request.method, request.target, request.body, request.keys).map {
        TunnelAnswer(status: $0.status, body: $0.body ?? Data())
      }
    }
    if answer != nil { passes = false }
    return answer
  }

  /// What is answered to a question that the system is to pass on; nil where nothing is.
  private func passed(on request: TunnelRequest) async -> TunnelAnswer? {
    guard now == .on, let session = manager?.connection as? NETunnelProviderSession,
      let data = request.data
    else { return nil }
    questions += 1
    let mine = questions
    if passes == nil {  // one that it does not pass on it may say nothing of
      Task { @MainActor in
        try? await Task.sleep(nanoseconds: 1_000_000_000)
        self.asked.removeValue(forKey: mine)?.resume(returning: nil)
      }
    }
    let answer: Data? = await withCheckedContinuation { said in
      asked[mine] = said
      do {
        try session.sendProviderMessage(data) { [weak self] answer in
          Task { @MainActor in self?.asked.removeValue(forKey: mine)?.resume(returning: answer) }
        }
      } catch {
        asked.removeValue(forKey: mine)?.resume(returning: nil)
      }
    }
    return answer.flatMap { TunnelAnswer($0) }
  }
}

#endif
