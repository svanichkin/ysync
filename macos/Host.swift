import AppKit
import FinderSync
import WidgetKit

@main
final class Host: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private var current: Monitor?
    private var lastReload = Date.distantPast
    private var published: Monitor?
    private let binary = Bundle.main.bundleURL.deletingLastPathComponent().appendingPathComponent("ysync")
    static func main() {
        let app = NSApplication.shared
        let delegate = Host()
        app.delegate = delegate
        app.setActivationPolicy(.accessory)
        withExtendedLifetime(delegate) { app.run() }
    }
    func applicationDidFinishLaunching(_ notification: Notification) {
        let menu = NSMenu()
        menu.delegate = self
        item.menu = menu
        update()
        Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { [weak self] _ in self?.update() }
    }
    func update() {
        current = Monitor.read()
        let symbol = current == nil ? "icloud.slash" :
            (current!.Folders.contains { $0.Conflicts > 0 } ? "exclamationmark.triangle" : "arrow.triangle.2.circlepath")
        item.button?.image = NSImage(systemSymbolName: symbol, accessibilityDescription: "ysync")
        item.button?.title = current.map { " " + $0.count } ?? ""
        item.button?.toolTip = "ysync · " + (current?.count ?? loc("No data","Нет данных"))
        if lastReload == .distantPast || (published != current?.signature && lastReload.timeIntervalSinceNow < -30) {
            WidgetCenter.shared.reloadTimelines(ofKind: "YsyncStatus")
            published = current?.signature
            lastReload = Date()
        }
    }
    func menuNeedsUpdate(_ menu: NSMenu) {
        update()
        menu.removeAllItems()
        func add(_ title: String, _ action: Selector? = nil) {
            let row = menu.addItem(withTitle: title, action: action, keyEquivalent: "")
            row.target = self
        }
        if let s = current {
            add("ysync   " + s.count + "    ·    " + loc("Peers","Пиры") + "  \(s.Peers)    ·    " + loc("Conflicts","Конфликты") + "  " + s.conflicts)
            menu.addItem(.separator())
            if s.Devices.isEmpty { add(loc("No devices","Нет устройств")) }
            for d in s.Devices {
                add(d.Name + "    ·    " + d.detail)
                let dot = NSImage(systemSymbolName: "circle.fill", accessibilityDescription: d.detail)
                menu.items.last?.image = dot?.withSymbolConfiguration(.init(paletteColors: [d.Online ? .systemGreen : .systemGray]))
            }
            if !s.Folders.isEmpty { menu.addItem(.separator()) }
            for f in s.Folders { add(f.Name + "    ·    " + f.detail) }
            add(loc("Updated ","Обновлено ") + s.date.formatted(date: .omitted, time: .standard))
        } else { add("ysync · " + loc("No recent daemon data","Нет свежих данных демона")) }
        menu.addItem(.separator())
        if FileManager.default.isExecutableFile(atPath: binary.path) {
            add(loc("Open ysync in Terminal","Открыть ysync в Терминале"), #selector(terminal))
        }
        add(loc("Finder extensions…","Расширения Finder…"), #selector(settings))
        menu.items.last?.state = FIFinderSyncController.isExtensionEnabled ? .on : .off
        add(loc("Quit monitor","Закрыть монитор"), #selector(quit))
    }
    @objc func terminal() {
        guard let app = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.apple.Terminal") else { return }
        NSWorkspace.shared.open([binary], withApplicationAt: app, configuration: NSWorkspace.OpenConfiguration())
    }
    @objc func settings() { FIFinderSyncController.showExtensionManagementInterface() }
    @objc func quit() { NSApp.terminate(nil) }
}
