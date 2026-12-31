import WidgetKit
import SwiftUI

struct Provider: TimelineProvider {
    func placeholder(in context: Context) -> Entry {
        Entry(date: Date(), status: Monitor(Updated: Int64(Date().timeIntervalSince1970), Peers: 4,
            Devices: [.init(Address: "demo", Name: "Laptop", Online: true, Seen: 0, Link: "P2P", RTTUs: 2300)], Folders: [.init(Name: "Documents", Waiting: false, Conflicts: 0)]))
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
