// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import SwiftUI
import UIKit

/// One's own machines, and what others have shared: how far each is, and what
/// there is on it, a tap away.
struct MachinesView: View {
  @EnvironmentObject private var model: TunnelModel
  @Environment(\.openURL) private var openURL
  @State private var leaving = false
  @State private var copied: String?

  var body: some View {
    NavigationStack {
      List {
        if let problem = model.problem {
          Section { Text(problem).font(.footnote).foregroundStyle(.red) }
        }
        if model.connected {
          own
          ForEach(model.network.shared ?? []) { share in
            shared(share)
          }
        } else {
          Section {
            Text("The tunnel is off.").foregroundStyle(.secondary)
            Button("Turn it on") { Task { await model.connect() } }
              .disabled(model.busy || model.config.isEmpty || model.changing)
          } footer: {
            Text("To add this phone, scan the code on another machine with the camera, or tap + and paste its line.")
          }
        }
      }
      .navigationTitle("Machines")
      .toolbar {
        ToolbarItem(placement: .primaryAction) {
          Button {
            model.invitation = Invitation(line: "")
          } label: {
            Label("Join", systemImage: "plus")
          }
        }
        if model.network.state == "in" {
          ToolbarItem(placement: .secondaryAction) {
            Button("Leave network", role: .destructive) { leaving = true }
          }
        }
      }
      .confirmationDialog("Leave the network?", isPresented: $leaving, titleVisibility: .visible) {
        Button("Leave network", role: .destructive) { Task { await model.leave() } }
      } message: {
        Text("This phone will need a new invitation to return.")
      }
      .safeAreaInset(edge: .bottom) {
        if let copied {
          Text("Copied: \(copied)")
            .font(.footnote)
            .padding(.horizontal, 14).padding(.vertical, 8)
            .background(.thinMaterial, in: Capsule())
            .padding(.bottom, 8)
        }
      }
    }
  }

  @ViewBuilder private var own: some View {
    switch model.network.state {
    case "in":
      ForEach(model.network.machines) { machine in
        section(machine)
      }
      if model.network.machines.isEmpty {
        Section { Text("No other machines yet.").foregroundStyle(.secondary) }
      }
    case "coming":
      Section {
        HStack(spacing: 12) {
          ProgressView()
          Text("Joining …")
          Spacer()
          Button("Cancel") { Task { await model.leave() } }
        }
      } footer: {
        Text("An invitation is for one machine and valid for a day. If this one fails, request another.")
      }
    case "none":  // not heard yet
      Section { ProgressView() }
    case "out":
      Section {
        Text("This phone was removed from the network.")
        Button("Join again") { Task { await model.leave() } }
      }
    case "late":
      Section {
        Text("This invitation is no longer valid.")
        Button("Join again") { Task { await model.leave() } }
      } footer: {
        Text("It was used, has expired or was withdrawn. Request another.")
      }
    default:
      if (model.network.shared ?? []).isEmpty {
        Section {
          Button("Join") { model.invitation = Invitation(line: "") }
        } footer: {
          Text("Scan the code on another machine with the camera, or paste its line.")
        }
      }
    }
  }

  private func section(_ machine: Machine) -> some View {
    Section {
      rows(machine)
    } header: {
      header(machine)
    }
  }

  @ViewBuilder private func shared(_ share: Mesh.Share) -> some View {
    let machines = (share.machines ?? []).map { Machine($0) }
    if share.state == "in" {
      ForEach(machines) { machine in
        Section {
          rows(machine)
          if machine.id == machines.last?.id { remove(share) }
        } header: {
          header(machine)
        } footer: {
          if machine.id == machines.last?.id { Text("Shared by others") }
        }
      }
    } else {
      Section {
        switch share.state {
        case "out":
          Text("No longer shared").foregroundStyle(.secondary)
        case "late":
          Text("This share was used, has expired or was withdrawn.").foregroundStyle(.secondary)
        case "off":
          Text(verbatim: share.error ?? "").foregroundStyle(.secondary)
        default:
          HStack(spacing: 12) {
            ProgressView()
            Text("Connecting …")
          }
        }
        remove(share)
      }
    }
  }

  private func remove(_ share: Mesh.Share) -> some View {
    Button("Remove this share", role: .destructive) { Task { await model.drop(share: share.id) } }
  }

  @ViewBuilder private func rows(_ machine: Machine) -> some View {
    // Of somebody else's there is only what was shared, known or not.
    let things = (model.things[machine.name] ?? []).filter { $0.known || !machine.own }
    if machine.ms == nil {
      Text("Offline").foregroundStyle(.secondary)
    } else {
      ForEach(things) { thing in
        Button {
          open(thing, on: machine)
        } label: {
          HStack(spacing: 12) {
            Image(systemName: thing.symbol).frame(width: 24)
            Text(verbatim: thing.name).foregroundStyle(Color.primary).lineLimit(1)
            Spacer()
            Text(verbatim: String(thing.port))
              .font(.footnote).monospacedDigit().foregroundStyle(.secondary)
          }
        }
      }
      if let exit = model.exit(at: machine.name) {
        Toggle(isOn: goesOut(by: exit)) {
          Label("Use as exit", systemImage: "arrow.up.right")
        }
        .disabled(model.busy || model.inUse == exit && !model.mayBeDirect)
      } else if things.isEmpty {
        Text("Nothing to open").foregroundStyle(.secondary)
      }
    }
  }

  private func header(_ machine: Machine) -> some View {
    HStack(alignment: .firstTextBaseline, spacing: 8) {
      Text(verbatim: machine.name).font(.title3.weight(.heavy)).foregroundStyle(Color.primary)
      Text(verbatim: machine.about).font(.caption).foregroundStyle(.secondary).lineLimit(1)
      Spacer(minLength: 8)
      if let ms = machine.ms, ms > 0 {
        Text(verbatim: String(max(1, Int(ms.rounded()))))
          .font(.title2.weight(.heavy)).monospacedDigit().foregroundStyle(Color.primary)
        Text(verbatim: "ms").font(.caption).foregroundStyle(.secondary)
      }
    }
    .textCase(nil)
  }

  private func goesOut(by exit: String) -> Binding<Bool> {
    Binding(
      get: { model.inUse == exit },
      set: { on in Task { await model.move(to: on ? exit : "") } })
  }

  /// Opens it in the application the phone has for it; where there is none its
  /// address is copied.
  private func open(_ thing: Thing, on machine: Machine) {
    let address = "\(machine.host):\(thing.port)"
    guard let url = thing.url(on: machine.host) else {
      copy(address)
      return
    }
    openURL(url) { accepted in
      if !accepted { copy(address) }
    }
  }

  private func copy(_ text: String) {
    UIPasteboard.general.string = text
    copied = text
    Task {
      try? await Task.sleep(nanoseconds: 3_000_000_000)
      if copied == text { copied = nil }
    }
  }
}

/// Asks for the line of an invitation or a share, and what this phone is to be
/// called there.
struct JoinView: View {
  @EnvironmentObject private var model: TunnelModel
  @Environment(\.dismiss) private var dismiss
  @State private var line: String
  @State private var name: String
  @State private var joining = false

  init(line: String) {
    _line = State(initialValue: line)
    _name = State(initialValue: JoinView.nameOfPhone)
  }

  var body: some View {
    NavigationStack {
      Form {
        Section {
          TextField("tsubasa-join:…", text: $line, axis: .vertical)
            .lineLimit(3...8)
            .font(.system(.footnote, design: .monospaced))
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
          PasteButton(payloadType: String.self) { given in
            if let first = given.first { line = first }
          }
        } footer: {
          Text("An invitation from one of your machines, or what somebody has shared with you.")
        }
        Section("Name of this phone") {
          TextField("phone", text: $name)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
        }
        if let problem = model.problem {
          Section { Text(problem).font(.footnote).foregroundStyle(.red) }
        }
      }
      .disabled(joining)
      .navigationTitle("Join")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) {
          Button("Cancel") { dismiss() }
        }
        ToolbarItem(placement: .confirmationAction) {
          if joining {
            ProgressView()
          } else {
            Button("Join") { join() }.disabled(!ready)
          }
        }
      }
    }
    .interactiveDismissDisabled(joining)
  }

  private var ready: Bool {
    Invitation.isOne(line) && JoinView.isName(name)
  }

  private func join() {
    joining = true
    Task {
      let joined = await model.join(
        line.trimmingCharacters(in: .whitespacesAndNewlines), as: name)
      joining = false
      if joined { dismiss() }
    }
  }

  /// A name is a part of an address: letters, digits and "-".
  private static func isName(_ text: String) -> Bool {
    text.range(of: "^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$", options: .regularExpression) != nil
  }

  private static var nameOfPhone: String {
    let named = UIDevice.current.name.lowercased()
      .map { $0.isASCII && ($0.isLetter || $0.isNumber) ? $0 : "-" }
    let name = String(named).trimmingCharacters(in: CharacterSet(charactersIn: "-"))
    return isName(name) ? name : "phone"
  }
}
