// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import NetworkExtension
import SwiftUI

struct ContentView: View {
  @EnvironmentObject private var model: TunnelModel

  var body: some View {
    TabView {
      ServiceView()
        .tabItem { Label("Service", systemImage: "tram.fill") }
      MachinesView()
        .tabItem { Label("Machines", systemImage: "server.rack") }
    }
    // The line of an invitation is an address of this application's: the camera
    // opens it from the code on another machine.
    .onOpenURL { model.invitation = Invitation(line: $0.absoluteString) }
    .sheet(item: $model.invitation) { JoinView(line: $0.line) }
  }
}

/// The tunnel: whether it is on, where it goes out, its configuration and its log.
struct ServiceView: View {
  @EnvironmentObject private var model: TunnelModel
  @State private var editing = false

  var body: some View {
    NavigationStack {
      Form {
        Section {
          Toggle(isOn: Binding(get: { on }, set: { turn($0) })) {
            VStack(alignment: .leading, spacing: 2) {
              Text("Tunnel")
              Text(statusText).font(.footnote).foregroundStyle(.secondary)
            }
          }
          .disabled(model.busy || model.config.isEmpty || model.changing)
          if let problem = model.problem {
            Text(problem).font(.footnote).foregroundStyle(.red)
          }
        }

        if model.connected {
          Section("Exit") {
            if model.silent {
              Text("The tunnel does not answer the application: nothing of it can be shown here.")
                .font(.footnote).foregroundStyle(.red)
            }
            if model.exits.count > 1 || model.mayBeDirect && !model.exits.isEmpty {
              Picker("In use", selection: Binding(get: { model.inUse }, set: { move(to: $0) })) {
                if model.mayBeDirect { Text("Direct").tag("") }
                ForEach(model.exits, id: \.self) { Text(verbatim: $0).tag($0) }
              }
              .disabled(model.busy)
            } else if model.active.isEmpty {
              LabeledContent("In use") { Text("Direct") }
            } else {
              LabeledContent("In use", value: model.inUse)
            }
            LabeledContent("Sent", value: bytes(model.bytesUp))
            LabeledContent("Received", value: bytes(model.bytesDown))
          }
          if !model.lanes.isEmpty {
            Section("Lanes") {
              ForEach(model.lanes) { lane in
                Picker(
                  selection: Binding(get: { lane.exit }, set: { move(to: $0, lane: lane.name) })
                ) {
                  ForEach(choices(for: lane), id: \.self) { Text($0).tag($0) }
                } label: {
                  VStack(alignment: .leading, spacing: 2) {
                    Text(lane.name)
                    if lane.closed {
                      Text("Closed: its node has not answered")
                        .font(.footnote).foregroundStyle(.red)
                    }
                  }
                }
                .disabled(model.busy)
              }
            }
          }
        }

        Section {
          Button("Edit the configuration") { editing = true }
          Button("Paste a configuration") {
            if let text = UIPasteboard.general.string {
              Task { await model.take(pasted: text) }
            }
          }
        } header: {
          Text("Configuration")
        } footer: {
          Text(
            "Servers' links, the address of a subscription, or yamabiko's own configuration for the adapter mode. A change takes effect the next time the tunnel is turned on."
          )
        }

        if !model.log.isEmpty {
          Section("Log") {
            Text(model.log.suffix(60).joined(separator: "\n"))
              .font(.system(.caption2, design: .monospaced))
              .textSelection(.enabled)
            Button("Copy the log") {
              UIPasteboard.general.string = model.log.joined(separator: "\n")
            }
          }
        }

        Section {
          Text(model.version).font(.footnote).foregroundStyle(.secondary)
        }
      }
      .navigationTitle("yamabiko")
      .sheet(isPresented: $editing) { editor }
    }
  }

  private var editor: some View {
    NavigationStack {
      TextEditor(text: $model.config)
        .font(.system(.footnote, design: .monospaced))
        .autocorrectionDisabled()
        .textInputAutocapitalization(.never)
        .padding(.horizontal, 8)
        .navigationTitle("Configuration")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
          ToolbarItem(placement: .confirmationAction) {
            Button("Done") {
              model.save()
              editing = false
            }
          }
        }
    }
  }

  private var on: Bool {
    switch model.status {
    case .connected, .connecting, .reasserting: return true
    default: return false
    }
  }

  private var statusText: LocalizedStringKey {
    switch model.status {
    case .connected: return model.waiting ? "Reaching the exit …" : "On"
    case .connecting: return "Reaching the exit …"
    case .reasserting: return "Coming back …"
    case .disconnecting: return "Stopping …"
    default: return "Off"
    }
  }

  private func turn(_ on: Bool) {
    if on {
      Task { await model.connect() }
    } else {
      model.disconnect()
    }
  }

  private func move(to exit: String, lane: String? = nil) {
    Task { await model.move(to: exit, lane: lane) }
  }

  /// The nodes a lane can be set to: the configuration's, and the one it is
  /// set to even when the configuration no longer has it.
  private func choices(for lane: Lane) -> [String] {
    model.exits.contains(lane.exit) ? model.exits : model.exits + [lane.exit]
  }

  private func bytes(_ n: Int64) -> String {
    ByteCountFormatter.string(fromByteCount: n, countStyle: .binary)
  }
}
