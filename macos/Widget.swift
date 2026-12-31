import WidgetKit
import SwiftUI

struct Entry: TimelineEntry {
    let date: Date
    let status: Monitor?
}
struct Provider: TimelineProvider {
    func placeholder(in context: Context) -> Entry {
        Entry(date: Date(), status: Monitor(Updated: Int64(Date().timeIntervalSince1970), Peers: 4,
            Devices: [.init(Address: "demo", Name: "Laptop", Online: true, Seen: 0)], Folders: [.init(Name: "Documents", Waiting: false, Conflicts: 0)]))
    }
    func getSnapshot(in context: Context, completion: @escaping (Entry) -> Void) {
        completion(context.isPreview ? placeholder(in: context) : Entry(date: Date(), status: Monitor.read()))
    }
    func getTimeline(in context: Context, completion: @escaping (Timeline<Entry>) -> Void) {
        let now = Date()
        var entries = [Entry(date: now, status: Monitor.read())]
        // Expire the snapshot even if the system defers the next refresh.
        entries.append(Entry(date: now.addingTimeInterval(1800), status: nil))
        completion(Timeline(entries: entries, policy: .after(now.addingTimeInterval(900))))
    }
}
struct Dashboard: View {
    let entry: Entry
    @Environment(\.widgetFamily) var family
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
                    let limit = family == .systemLarge ? 6 : 3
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
                        ForEach(Array(s.Folders.prefix(4).indices), id: \.self) { i in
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
@main
struct StatusWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "YsyncStatus", provider: Provider()) { entry in
            if #available(macOS 14, *) {
                Dashboard(entry: entry).containerBackground(.fill.tertiary, for: .widget)
            } else { Dashboard(entry: entry).padding() }
        }.configurationDisplayName("ysync")
         .description(loc("Devices, peers and conflicts","Устройства, пиры и конфликты"))
         .supportedFamilies([.systemSmall, .systemMedium, .systemLarge])
    }
}
