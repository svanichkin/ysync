import AppKit
import FinderSync
import Darwin

private struct Snapshot: Decodable {
    let updated: Int64
    let roots: [String]
    let files: [String: String]
}

// All Finder callbacks and changes to the badge map are serialized on the main queue.
@objc(YSFinder)
final class YSFinder: FIFinderSync {
    private var files: [String: String] = [:]
    private var visible = Set<URL>()
    private var loading = false
    private var timer: Timer?

    override init() {
        super.init()
        DispatchQueue.main.async { [weak self] in self?.start() }
    }

    private func start() {
        let controller = FIFinderSyncController.default()
        controller.directoryURLs = []
        for (key, label, symbol, color) in [
            ("copy", "Подтверждена копия", "checkmark.circle.fill", NSColor.systemGreen),
            ("local", "Нет подтверждения", "clock.fill", NSColor.systemOrange),
            ("conflict", "Конфликт", "exclamationmark.triangle.fill", NSColor.systemRed)
        ] {
            guard let symbol = NSImage(systemSymbolName: symbol, accessibilityDescription: label) else { continue }
            let image = NSImage(size: NSSize(width: 32, height: 32), flipped: false) { rect in
                symbol.draw(in: rect)
                color.setFill()
                rect.fill(using: .sourceAtop)
                return true
            }
            controller.setBadgeImage(image, label: label, forBadgeIdentifier: key)
        }
        refresh()
        timer = Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { [weak self] _ in self?.refresh() }
    }

    private func refresh() {
        guard !loading, let pwd = getpwuid(getuid()) else { return }
        loading = true
        let cache = URL(fileURLWithPath: String(cString: pwd.pointee.pw_dir))
            .appendingPathComponent("Library/Caches/io.svanichkin.ysync")
        DispatchQueue.global(qos: .utility).async { [weak self] in
            let urls = (try? FileManager.default.contentsOfDirectory(at: cache, includingPropertiesForKeys: nil)) ?? []
            let now = Int64(Date().timeIntervalSince1970)
            let snapshots = urls.compactMap { url -> Snapshot? in
                guard url.pathExtension == "json", let data = try? Data(contentsOf: url),
                      let s = try? JSONDecoder().decode(Snapshot.self, from: data),
                      s.updated >= now - 35, s.updated <= now + 5 else { return nil }
                return s
            }
            DispatchQueue.main.async { [weak self] in self?.apply(snapshots) }
        }
    }

    private func apply(_ snapshots: [Snapshot]) {
        loading = false
        let controller = FIFinderSyncController.default()
        let roots = Set(snapshots.flatMap { $0.roots }.map { URL(fileURLWithPath: $0,isDirectory:true) })
        if controller.directoryURLs != roots { controller.directoryURLs = roots }
        let previous = files
        files = [:]
        for s in snapshots { files.merge(s.files) { _, newer in newer } }
        for url in visible where previous[url.path] != files[url.path] {
            controller.setBadgeIdentifier(files[url.path] ?? "", for: url)
        }
    }

    override func requestBadgeIdentifier(for url: URL) {
        visible.insert(url)
        FIFinderSyncController.default().setBadgeIdentifier(files[url.path] ?? "", for: url)
    }

    override func endObservingDirectory(at url: URL) {
        visible = visible.filter { $0.deletingLastPathComponent().path != url.path }
    }
}
