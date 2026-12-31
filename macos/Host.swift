import AppKit
import FinderSync
import SwiftUI
import WidgetKit

// Opening the app or clicking the widget shows all devices, including
// those that didn't fit in the system widget.
struct StatusWindow: View {
    var body: some View {
        VStack(spacing: 16) {
            ScrollView {
                TimelineView(.periodic(from: .now, by: 5)) { tick in
                    Dashboard(entry: Entry(date: tick.date, status: Monitor.read()), expanded: true)
                }
            }
            Divider()
            HStack {
                Button(loc("Finder extensions…", "Расширения Finder…")) {
                    FIFinderSyncController.showExtensionManagementInterface()
                }
                Spacer()
                Button(loc("Close","Закрыть")) { NSApp.terminate(nil) }
                    .keyboardShortcut(.cancelAction)
            }
        }.padding(20).frame(minWidth: 380, minHeight: 240)
    }
}

@main
struct Host: App {
    class Delegate: NSObject, NSApplicationDelegate {
        func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
    }
    @NSApplicationDelegateAdaptor(Delegate.self) var delegate
    var body: some Scene {
        Window("Ysync Finder", id: "status") {
            StatusWindow().onAppear { WidgetCenter.shared.reloadTimelines(ofKind: "YsyncStatus") }
        }.defaultSize(width: 425, height: 340)
    }
}
