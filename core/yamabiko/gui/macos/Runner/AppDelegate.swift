import Cocoa
import FlutterMacOS

@main
class AppDelegate: FlutterAppDelegate {
  // Closed, the panel goes on in the menu bar, whose icon has it back, and so
  // does the one in the Dock.
  override func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
    return false
  }

  override func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
    if !flag { mainFlutterWindow?.makeKeyAndOrderFront(nil) }
    return true
  }

  // To quit is asked about (lib/main.dart), but not where the whole Mac ends:
  // that says why.
  override func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
    let why = NSAppleEventManager.shared().currentAppleEvent?.attributeDescriptor(
      forKeyword: AEKeyword(kAEQuitReason))
    return why == nil ? super.applicationShouldTerminate(sender) : .terminateNow
  }

  override func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool {
    return true
  }
}
