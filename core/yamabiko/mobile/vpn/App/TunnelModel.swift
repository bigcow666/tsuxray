// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import Foundation
import NetworkExtension
import Yamabiko

/// A lane, as the core reports it: a name for a choice of exit.
struct Lane: Identifiable, Equatable {
  let name: String
  let exit: String  // the node it is set to
  let on: String  // the node that has its new connections; empty: closed
  let closed: Bool
  var id: String { name }
}

/// The VPN configuration the system keeps for this application, the
/// configuration text behind it, and what the running tunnel says of itself.
/// The tunnel runs in the extension's process: it is asked through provider
/// messages, which reach nobody but this application's own extension.
@MainActor
final class TunnelModel: ObservableObject {
  @Published var config: String = ""
  @Published private(set) var status: NEVPNStatus = .invalid
  @Published private(set) var busy = false
  @Published var problem: String?
  @Published private(set) var active = ""
  @Published private(set) var waiting = false  // for the exit's first answer
  @Published private(set) var silent = false  // the extension answers nothing it is asked
  @Published private(set) var exits: [String] = []
  // Those of the configuration that are machines of the network, and their names there.
  @Published private(set) var linked: [String: String] = [:]
  @Published private(set) var lanes: [Lane] = []
  @Published private(set) var bytesUp: Int64 = 0
  @Published private(set) var bytesDown: Int64 = 0
  @Published private(set) var log: [String] = []
  @Published private(set) var network = Mesh(state: "none")
  @Published private(set) var things: [String: [Thing]] = [:]  // by the machine's name
  @Published var invitation: Invitation?  // what is asked about: a line that was opened, or none yet

  private var manager: NETunnelProviderManager?
  private var observer: NSObjectProtocol?
  private var watching: [Task<Void, Never>] = []
  private var heard = false  // the extension has answered since it was connected
  private var asked: [String: Date] = [:]  // when each machine was asked what there is on it

  var version: String { MobileVersion() }
  var connected: Bool { status == .connected }
  var changing: Bool { status == .connecting || status == .disconnecting }

  /// Every exit there is is a machine of the network, or there is none: the phone
  /// may go out by no exit, and is as its system has it then.
  var mayBeDirect: Bool { exits.allSatisfy { $0.hasSuffix(Mesh.suffix) } }

  /// The exit that a machine of the network is: the server of the configuration
  /// whose link goes to it, or itself. nil: it is none.
  func exit(at machine: String) -> String? {
    if let server = linked.first(where: { $0.value == machine })?.key { return server }
    let own = machine + Mesh.suffix
    return exits.contains(own) ? own : nil
  }

  /// The one of the exits that is in use, whichever way it is reached.
  var inUse: String {
    guard active.hasSuffix(Mesh.suffix) else { return active }
    let machine = active.dropLast(Mesh.suffix.count).split(separator: ">").last ?? ""
    return exit(at: String(machine)) ?? active
  }

  // MARK: the configuration text

  private var configFile: URL? {
    FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first?
      .appendingPathComponent("yamabiko.toml")
  }

  /// Keeps the configuration text for the next launch, in a file only this
  /// application can read, and not while the phone is locked.
  func save() {
    guard let file = configFile else { return }
    do {
      try FileManager.default.createDirectory(
        at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
      try config.data(using: .utf8)?.write(to: file, options: [.atomic, .completeFileProtection])
    } catch {
      problem = error.localizedDescription
    }
  }

  // MARK: the VPN configuration

  /// Reads what was kept, and the VPN configuration if the system has one.
  func load() async {
    if let file = configFile, let text = try? String(contentsOf: file, encoding: .utf8) {
      config = text
    }
    do {
      let all = try await NETunnelProviderManager.loadAllFromPreferences()
      manager = all.first
      if let manager { follow(manager) }
    } catch {
      problem = error.localizedDescription
    }
  }

  private func follow(_ manager: NETunnelProviderManager) {
    status = manager.connection.status
    if let observer { NotificationCenter.default.removeObserver(observer) }
    observer = NotificationCenter.default.addObserver(
      forName: .NEVPNStatusDidChange, object: manager.connection, queue: .main
    ) { [weak self] _ in
      Task { @MainActor in self?.statusChanged() }
    }
    statusChanged()
  }

  private func statusChanged() {
    guard let manager else { return }
    let was = status
    status = manager.connection.status
    watching.forEach { $0.cancel() }
    watching = []
    if status == .connected {
      heard = false
      // Each question says which answer it has, and is answered once there is
      // another: nothing is asked while nothing changes.
      watching = [
        keepAsking { model, since in await model.refresh(since: since) },
        keepAsking { model, since in await model.readNetwork(since: since) },
      ]
      Task { [weak self] in
        try? await Task.sleep(nanoseconds: 5_000_000_000)
        guard let self, self.connected else { return }
        self.silent = !self.heard
      }
    } else if status == .disconnected || status == .invalid {
      active = ""
      waiting = false
      silent = false
      exits = []
      linked = [:]
      lanes = []
      network = Mesh(state: "none")
      things = [:]
      asked = [:]
      if status == .disconnected, was != .disconnected, was != .invalid { sayWhy(manager) }
    }
  }

  /// Asks again and again, each time with the mark of the last answer.
  private func keepAsking(
    _ ask: @escaping @MainActor (TunnelModel, String) async -> String
  ) -> Task<Void, Never> {
    Task { [weak self] in
      var since = ""
      while !Task.isCancelled {
        guard let self else { return }
        since = await ask(self, since)
        try? await Task.sleep(nanoseconds: 1_000_000_000)
      }
    }
  }

  /// Shows why the tunnel ended, or did not start, where a reason was given: by
  /// the extension or, for one that it ended itself, by the system. There is none
  /// where the person turned it off. (Asked of a configuration the system has not
  /// got yet, status .invalid, the system's call brings the application down.)
  private func sayWhy(_ manager: NETunnelProviderManager) {
    manager.connection.fetchLastDisconnectError { [weak self] error in
      guard let error = error as NSError? else { return }
      let ended =
        error.domain == NEVPNConnectionErrorDomain
        && error.code == NEVPNConnectionError.pluginFailed.rawValue
      let text =
        ended
        ? NSLocalizedString(
          "The system ended the tunnel: most likely it took more memory than it may.", comment: "")
        : error.localizedDescription
      Task { @MainActor in
        if self?.status == .disconnected { self?.problem = text }  // and not on again since
      }
    }
  }

  /// Turns the tunnel on with the configuration as it stands. The keys of its
  /// passwords are derived here: a derivation takes 64 MiB, which this
  /// process has and the extension has not. The system asks the person, the
  /// first time, whether this application may add a VPN configuration.
  func connect() async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    problem = nil
    save()
    let text = config
    let derived = await Task.detached(priority: .userInitiated) { () -> (String, String?) in
      var error: NSError?
      let keys = MobileDeriveKeys(text, &error)
      return (keys, error?.localizedDescription)
    }.value
    if let failed = derived.1 {
      problem = failed
      return
    }
    do {
      let manager = self.manager ?? NETunnelProviderManager()
      let proto = NETunnelProviderProtocol()
      proto.providerBundleIdentifier = (Bundle.main.bundleIdentifier ?? "") + ".tunnel"
      proto.serverAddress = "yamabiko"  // shown in Settings; the servers are in the configuration
      proto.providerConfiguration = [Shared.configKey: text, Shared.keysKey: derived.0]
      manager.protocolConfiguration = proto
      manager.localizedDescription = "yamabiko"
      manager.isEnabled = true
      try await manager.saveToPreferences()
      try await manager.loadFromPreferences()  // the system's copy is the one that can be started
      self.manager = manager
      follow(manager)
      try manager.connection.startVPNTunnel()
    } catch {
      problem = error.localizedDescription
    }
  }

  func disconnect() {
    manager?.connection.stopVPNTunnel()
  }

  /// Takes what was copied elsewhere: an invitation or a share, the links of servers,
  /// the address of a subscription, or a configuration.
  func take(pasted: String) async {
    let text = pasted.trimmingCharacters(in: .whitespacesAndNewlines)
    problem = nil
    if text.isEmpty { return }
    if Invitation.isOne(text) {
      invitation = Invitation(line: text)
    } else if ["tsubasa://", "https://", "http://"].contains(where: { text.hasPrefix($0) }) {
      _ = await makeConfig(from: text)
    } else {
      config = text
      save()
    }
  }

  /// Makes a configuration from servers' links or a subscription's address, which
  /// is fetched, or from nothing, for a phone that has no server.
  private func makeConfig(from pasted: String) async -> Bool {
    let home = Locale.current.region?.identifier ?? ""
    let made = await Task.detached(priority: .userInitiated) { () -> (String, String?) in
      var error: NSError?
      let text = MobileFirstConfig(pasted, home, &error)
      return (text, error?.localizedDescription)
    }.value
    if let failed = made.1 {
      problem = failed
      return false
    }
    config = made.0
    save()
    return true
  }

  // MARK: the network of one's own machines

  /// Has this phone be one of its owner's machines, by an invitation, or takes what
  /// somebody else has shared. The tunnel is turned on for it, with a configuration
  /// that needs no server where there is none yet.
  func join(_ line: String, as name: String) async -> Bool {
    problem = nil
    if config.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
      guard await makeConfig(from: "") else { return false }
    }
    if !connected {
      await connect()
      guard await isUp() else {
        if problem == nil { problem = String(localized: "The tunnel did not start.") }
        return false
      }
    }
    return await tell("/mesh/join", ["line": line, "name": name])
  }

  func leave() async {
    _ = await tell("/mesh/leave", [:])
  }

  /// Gives back what somebody else has shared.
  func drop(share id: String) async {
    _ = await tell("/mesh/leave", ["shared": id])
  }

  private func tell(_ target: String, _ ask: [String: String]) async -> Bool {
    problem = nil
    guard let data = try? JSONEncoder().encode(ask),
      let answer = await control("POST", target, String(decoding: data, as: UTF8.self))
    else {
      problem = String(localized: "The tunnel did not answer.")
      return false
    }
    guard answer.status == 200 else {
      problem = answer.body.trimmingCharacters(in: .whitespacesAndNewlines)
      return false
    }
    _ = await readNetwork()
    return true
  }

  /// Waits for the tunnel that was just turned on; false if it ends instead, or
  /// takes half a minute.
  private func isUp() async -> Bool {
    for _ in 0..<150 {
      if connected { return true }
      if problem != nil { return false }
      try? await Task.sleep(nanoseconds: 200_000_000)
    }
    return false
  }

  /// Reads the network, another than the one marked `since` if that is given, and
  /// asks what there is on each machine that was not asked just now; returns the
  /// mark of the new one.
  private func readNetwork(since: String = "") async -> String {
    let target = since.isEmpty ? "/mesh" : "/mesh?since=" + escaped(since)
    guard let answer = await control("GET", target), answer.status == 200,
      let read = try? JSONDecoder().decode(Mesh.self, from: Data(answer.body.utf8))
    else { return "" }
    network = read
    for name in read.reached where Date().timeIntervalSince(asked[name] ?? .distantPast) > 60 {
      asked[name] = Date()
      Task { await readThings(of: name) }
    }
    return read.since ?? ""
  }

  private func readThings(of name: String) async {
    guard let answer = await control("GET", "/at/" + escaped(name) + "/things"),
      answer.status == 200,
      let read = try? JSONDecoder().decode(Things.self, from: Data(answer.body.utf8))
    else {
      asked[name] = nil  // again with the next news of the network
      return
    }
    things[name] = read.things ?? []
  }

  // MARK: asking the tunnel

  private func send(_ request: TunnelRequest) async -> Data? {
    guard let session = manager?.connection as? NETunnelProviderSession,
      let data = try? JSONEncoder().encode(request)
    else { return nil }
    return await withCheckedContinuation { continuation in
      do {
        try session.sendProviderMessage(data) { continuation.resume(returning: $0) }
      } catch {
        continuation.resume(returning: nil)
      }
    }
  }

  /// A request to the core's control plane: the status code and the body.
  private func control(_ method: String, _ target: String, _ body: String = "") async
    -> TunnelAnswer?
  {
    guard
      let data = await send(
        TunnelRequest(op: "control", method: method, target: target, body: body))
    else { return nil }
    return try? JSONDecoder().decode(TunnelAnswer.self, from: data)
  }

  /// Reads the tunnel's status and what it has logged since last time. The
  /// status is another than the one marked `since`, if that is given, and
  /// waited for; returns the mark of the new one.
  @discardableResult
  func refresh(since: String = "") async -> String {
    var mark = ""
    let target = since.isEmpty ? "/status" : "/status?since=\(since)"
    if let answer = await control("GET", target), answer.status == 200 {
      mark = take(status: answer.body)
    }
    if let data = await send(TunnelRequest(op: "logs")),
      let text = String(data: data, encoding: .utf8), !text.isEmpty
    {
      log.append(contentsOf: text.split(separator: "\n").map(String.init))
      if log.count > 400 { log.removeFirst(log.count - 400) }
    }
    return mark
  }

  /// Shows a status, and returns its mark.
  @discardableResult
  private func take(status body: String) -> String {
    guard let data = body.data(using: .utf8),
      let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
    else { return "" }
    active = json["active"] as? String ?? ""
    waiting = json["waiting"] != nil
    exits = json["exits"] as? [String] ?? []
    linked = json["machines"] as? [String: String] ?? [:]
    heard = true
    silent = false
    let stats = json["stats"] as? [String: Any] ?? [:]
    bytesUp = (stats["bytes_up"] as? NSNumber)?.int64Value ?? 0
    bytesDown = (stats["bytes_down"] as? NSNumber)?.int64Value ?? 0
    lanes = (json["lanes"] as? [[String: Any]] ?? []).map {
      Lane(
        name: $0["name"] as? String ?? "", exit: $0["exit"] as? String ?? "",
        on: $0["on"] as? String ?? "", closed: $0["closed"] as? Bool ?? false)
    }
    return json["since"] as? String ?? ""
  }

  /// Moves to another exit or node, or to none (""), or sets a lane to one, without
  /// a restart: the connections under way finish where they are.
  func move(to exit: String, lane: String? = nil) async {
    guard !busy else { return }
    busy = true
    defer { busy = false }
    var target = "/switch?exit=" + escaped(exit)
    if let lane { target += "&lane=" + escaped(lane) }
    guard let answer = await control("POST", target) else {
      problem = String(localized: "The tunnel did not answer.")
      return
    }
    if answer.status == 200 {
      take(status: answer.body)
    } else {
      problem = answer.body.trimmingCharacters(in: .whitespacesAndNewlines)
    }
  }

  private func escaped(_ text: String) -> String {
    var allowed = CharacterSet.urlQueryAllowed
    allowed.remove(charactersIn: "&=+#?")
    return text.addingPercentEncoding(withAllowedCharacters: allowed) ?? text
  }
}
