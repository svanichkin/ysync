// swiftc macos/Finder.swift macos/BadgeTests.swift -o /tmp/ysync-badge-tests
import Foundation

@main
struct BadgeTests {
    static func main() {
        let snapshot = Snapshot(updated: 0, roots: ["/docs", "/empty"], files: [
            "/docs/photos/a": "copy", "/docs/photos/b": "local",
            "/docs/text/a": "copy", "/docs/c": "conflict",
            "/docs-other/private": "copy"
        ])
        let map = badgeMap([snapshot])
        precondition(map["/docs/photos"] == "local")
        precondition(map["/docs/photos/a"] == "copy")
        precondition(map["/docs/text"] == "copy")
        precondition(map["/docs"] == "conflict")
        precondition(map["/"] == nil && map["/empty"] == nil)
        precondition(map["/docs-other/private"] == nil)
        precondition(badgeMap([]).isEmpty)
    }
}
