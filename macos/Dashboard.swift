import WidgetKit
import SwiftUI

struct Entry: TimelineEntry {
    let date: Date
    let status: Monitor?
}
struct Dashboard: View {
    let entry: Entry
    var expanded = false
    @Environment(\.widgetFamily) var widgetSize
    private var family: WidgetFamily { expanded ? .systemLarge : widgetSize }
    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Label("ysync", systemImage: "arrow.triangle.2.circlepath").font(.headline)
                Spacer()
                if let s = entry.status { Text(s.date, style: .time).font(.caption).foregroundStyle(.secondary) }
            }
            if let s = entry.status {
                if family == .systemSmall {
                    Spacer()
                    Text(s.count).font(.system(size: 32, weight: .semibold, design: .rounded))
                    Text(loc("Devices online","Устройств в сети")).font(.caption)
                } else {
                    Divider()
                    let limit = expanded ? s.Devices.count : (family == .systemLarge ? 6 : 3)
                    if s.Devices.isEmpty { Text(loc("No devices","Нет устройств")) }
                    ForEach(Array(s.Devices.prefix(limit)), id: \.Address) { d in
                        HStack {
                            Circle().fill(d.Online ? Color.green : .gray).frame(width: 8,height: 8)
                            Text(d.Name).privacySensitive().truncationMode(.middle)
                            Spacer()
                            Text(d.detail).font(.caption).foregroundStyle(.secondary)
                        }
                    }
                    if family == .systemLarge && !s.Folders.isEmpty {
                        Divider()
                        Text(loc("Folders","Папки") + " · \(s.Folders.count)").font(.headline)
                        ForEach(Array(s.Folders.prefix(expanded ? s.Folders.count : 4).indices), id: \.self) { i in
                            let f = s.Folders[i]
                            HStack {
                                Text(f.Name).privacySensitive()
                                Spacer()
                                Text(f.detail).foregroundStyle(f.Conflicts > 0 ? Color.red : .secondary)
                            }
                        }
                    }
                }
                Spacer(minLength: 0)
                HStack {
                    if family != .systemSmall { Label(s.count,systemImage:"desktopcomputer"); Spacer() }
                    Label(String(s.Peers),systemImage:"network")
                    Spacer()
                    Label(s.conflicts,systemImage:"exclamationmark.triangle")
                }.font(.caption).monospacedDigit()
            } else {
                Spacer()
                Label(loc("No recent data","Нет свежих данных"),systemImage:"icloud.slash").lineLimit(2)
                Spacer()
            }
        }.font(.callout).lineLimit(1).minimumScaleFactor(0.75)
    }
}
