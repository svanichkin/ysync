import AppKit
import FinderSync
import Darwin
import os

private let logger = Logger(subsystem: "io.svanichkin.ysync.finder.badges", category: "status")

struct Snapshot: Decodable {
    let updated: Int64
    let roots: [String]
    let files: [String: String]
}

// Propagate the least settled state up to, but never above, each sync root.
func badgeMap(_ snapshots: [Snapshot]) -> [String:String] {
    let priority = ["copy": 1, "local": 2, "conflict": 3]
    var result = [String:String]()
    for snapshot in snapshots {
        let roots = Set(snapshot.roots)
        for (path, state) in snapshot.files {
            guard let rank = priority[state] else { continue }
            var current = path
            var chain = [String]()
            while !roots.contains(current) {
                chain.append(current)
                let parent = (current as NSString).deletingLastPathComponent
                if parent == current { break }
                current = parent
            }
            guard roots.contains(current) else { continue }
            chain.append(current)
            for item in chain where rank > (priority[result[item] ?? ""] ?? 0) {
                result[item] = state
            }
        }
    }
    return result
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
        logger.notice("Starting Finder badges")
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
            guard let data = image.tiffRepresentation, let bitmap = NSImage(data: data) else { continue }
            controller.setBadgeImage(bitmap, label: label, forBadgeIdentifier: key)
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
            let urls: [URL]
            do {
                urls = try FileManager.default.contentsOfDirectory(at: cache, includingPropertiesForKeys: nil)
            } catch {
                logger.error("Cannot enumerate snapshots: \((error as NSError).code)")
                DispatchQueue.main.async { [weak self] in self?.apply([], [:]) }
                return
            }
            let now = Int64(Date().timeIntervalSince1970)
            let snapshots = urls.compactMap { url -> Snapshot? in
                guard url.pathExtension == "json", let data = try? Data(contentsOf: url),
                      let s = try? JSONDecoder().decode(Snapshot.self, from: data),
                      s.updated >= now - 35, s.updated <= now + 5 else { return nil }
                return s
            }
            let badges = badgeMap(snapshots)
            DispatchQueue.main.async { [weak self] in self?.apply(snapshots, badges) }
        }
    }

    private func apply(_ snapshots: [Snapshot], _ badges: [String:String]) {
        loading = false
        let controller = FIFinderSyncController.default()
        let roots = Set(snapshots.flatMap { $0.roots }.map { URL(fileURLWithPath: $0,isDirectory:true) })

        let previous = files
        files = badges
        if controller.directoryURLs != roots {
            controller.directoryURLs = roots
            logger.notice("Monitoring \(roots.count) roots with \(badges.count) badges")
        }
        for url in visible where previous[url.path] != files[url.path] {
            controller.setBadgeIdentifier(files[url.path] ?? "", for: url)
        }
    }

    override func requestBadgeIdentifier(for url: URL) {
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.visible.insert(url)
            let badge = self.files[url.path] ?? ""
            logger.debug("Badge requested, matched: \(!badge.isEmpty)")
            FIFinderSyncController.default().setBadgeIdentifier(badge, for: url)
        }
    }

    override func endObservingDirectory(at url: URL) {
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.visible = self.visible.filter { $0.deletingLastPathComponent().path != url.path }
        }
    }
}
