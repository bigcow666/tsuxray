// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

import SwiftUI

/// yamabiko on a phone, as a VPN: the switch that turns the tunnel on, with its
/// configuration and what it says of itself, and the machines of one's own.
@main
struct YamabikoApp: App {
  @StateObject private var model = TunnelModel()

  var body: some Scene {
    WindowGroup {
      ContentView()
        .environmentObject(model)
        .task { await model.load() }
    }
  }
}
