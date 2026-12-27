// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import Foundation

/// The network of one's own machines as the core has it (GET /mesh), and what
/// others have shared with this phone.
struct Mesh: Decodable {
  struct Node: Decodable {
    var id: String
    var name: String?
    var can: String?  // "out": it was put out
    var runs: String?
    var links: [Link]?
    var guest: Bool?  // somebody else's machine, let in to some things
  }

  struct Link: Decodable {
    var to: String
    var rtt_ms: Double?
    var via: Bool?
    var by: String?
  }

  /// What somebody else has shared: "coming" until it has been reached, "in",
  /// "out" once it was taken back, "late" where its line was good no longer, and
  /// "off" with an error.
  struct Share: Decodable, Identifiable {
    var id: String
    var state: String
    var error: String?
    var machines: [Shared]?
  }

  struct Shared: Decodable {
    var name: String
    var rtt_ms: Double?
  }

  /// "off" in none, "coming" from an invitation, "late" where that was good no
  /// longer, "in", "out"; "none" where there is no tunnel to ask.
  var state: String
  var me: String?
  var since: String?
  var nodes: [Node]?
  var shared: [Share]?

  enum CodingKeys: String, CodingKey {
    case state, since, nodes, shared
    case me = "self"
  }

  /// What the names of the machines end in, where another program is given one.
  static let suffix = ".internal"

  /// One's own machines but for this phone: the nearest first, and those that are
  /// not there last.
  var machines: [Machine] {
    let own = (nodes ?? []).filter { $0.can != "out" && $0.guest != true }
    let phone = me ?? ""
    let known = Dictionary(own.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
    // Who is there is who this phone reaches, over however many others: one that
    // has gone leaves its last word behind.
    var there: Set<String> = []
    var next = [phone]
    while let id = next.popLast() {
      guard let node = known[id], there.insert(id).inserted else { continue }
      next.append(contentsOf: (node.links ?? []).map(\.to))
    }
    return own.filter { $0.id != phone }
      .map { node -> Machine in
        // Of two one may have measured it alone.
        let to = known[phone]?.links?.first { $0.to == node.id }
        let back = node.links?.first { $0.to == phone }
        var about: [String] = []
        if let runs = node.runs, !runs.isEmpty { about.append(runs) }
        if let by = to?.by, !by.isEmpty, to?.via == true {
          about.append(String(localized: "via \(by)"))
        }
        let far = max(to?.rtt_ms ?? 0, back?.rtt_ms ?? 0)
        return Machine(
          name: node.name ?? "", about: about.joined(separator: " · "),
          ms: there.contains(node.id) ? far : nil)
      }
      .sorted { ($0.ms ?? .infinity, $0.name) < ($1.ms ?? .infinity, $1.name) }
  }

  /// The machines there is something to be asked of now, by their names.
  var reached: [String] {
    let others = (shared ?? []).flatMap { $0.machines ?? [] }.filter { ($0.rtt_ms ?? 0) > 0 }
    return machines.filter { $0.ms != nil }.map(\.name) + others.map(\.name)
  }
}

/// A machine as the application lists it.
struct Machine: Identifiable {
  let name: String
  let about: String  // what it runs, and by way of whom it is reached
  let ms: Double?  // how far it is; 0: not measured yet, nil: not reached
  let own: Bool  // and not somebody else's

  var id: String { name }
  var host: String { name + Mesh.suffix }

  init(name: String, about: String, ms: Double?, own: Bool = true) {
    self.name = name
    self.about = about
    self.ms = ms
    self.own = own
  }

  init(_ shared: Mesh.Shared) {
    let far = shared.rtt_ms ?? 0
    self.init(name: shared.name, about: "", ms: far > 0 ? far : nil, own: false)
  }
}

/// Something on a machine that this phone may open (GET /at/NAME/things).
struct Thing: Decodable, Identifiable {
  var port: Int
  var program: String?
  var speaks: String?  // http, https, ssh, smb, rdp, vnc; empty for what is not known
  var title: String?  // of its page

  var id: Int { port }
  var known: Bool { !(speaks ?? "").isEmpty }

  var name: String {
    switch speaks ?? "" {
    case "smb": return String(localized: "Shared folders")
    case "rdp": return String(localized: "Remote desktop")
    case "ssh": return "SSH"
    case "vnc": return "VNC"
    default:
      if let title, !title.isEmpty { return title }
      if let program, !program.isEmpty { return program }
      return String(port)
    }
  }

  var symbol: String {
    switch speaks ?? "" {
    case "http", "https": return "globe"
    case "smb": return "folder"
    case "ssh": return "terminal"
    case "rdp", "vnc": return "display"
    default: return "circle"
    }
  }

  /// Where it is on a machine, for the application that opens it.
  func url(on host: String) -> URL? {
    switch speaks ?? "" {
    case "http", "https": return URL(string: "\(speaks ?? "http")://\(host):\(port)/")
    case "smb": return URL(string: "smb://\(host)")
    case "ssh": return URL(string: "ssh://\(host):\(port)")
    case "vnc": return URL(string: "vnc://\(host):\(port)")
    case "rdp": return URL(string: "rdp://full%20address=s:\(host):\(port)")
    default: return nil
    }
  }
}

struct Things: Decodable {
  var things: [Thing]?
}

/// The line of an invitation or a share, as it was scanned or is to be pasted.
struct Invitation: Identifiable {
  var line: String
  var id: String { line }

  /// The lines begin so, and are addresses this application is opened with
  /// (CFBundleURLTypes in project.yml).
  private static let beginnings = ["tsubasa-join:", "tsubasa-share:"]

  static func isOne(_ text: String) -> Bool {
    let line = text.trimmingCharacters(in: .whitespacesAndNewlines)
    return beginnings.contains { line.hasPrefix($0) && line.count > $0.count }
  }
}
