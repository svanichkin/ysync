import WidgetKit
import SwiftUI

struct Entry: TimelineEntry {
    let date: Date
    let status: Monitor?
}
struct CompactDevices: View {
    let devices: [Monitor.Device]
    let updated: Int64

    var body: some View {
        let limit = devices.count > 4 ? 3 : 4
        VStack(alignment: .leading, spacing: 3) {
            if devices.isEmpty { Text(loc("No devices", "Нет устройств")).foregroundStyle(.secondary) }
            ForEach(Array(devices.prefix(limit)), id: \.Address) { device in
                HStack(spacing: 5) {
                    Image(systemName: device.Online ? "circle.fill" : "circle")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(device.Online ? Color.green : .secondary)
                    Text(device.Name).privacySensitive().truncationMode(.middle)
                    Spacer(minLength: 0)
                    Text(device.label(at: updated)).monospacedDigit()
                        .font(.system(size: 10)).foregroundStyle(.secondary).fixedSize()
                }
            }
            if devices.count > limit {
                Text(loc("+", "Ещё ") + String(devices.count - limit)).foregroundStyle(.secondary)
            }
        }.font(.system(size: 12, weight: .medium))
    }
}

struct Dashboard: View {
    let entry: Entry
    var expanded = false
    @Environment(\.widgetFamily) var widgetSize
    private var family: WidgetFamily { expanded ? .systemLarge : widgetSize }
    var body: some View {
        VStack(alignment: .leading, spacing: family == .systemSmall ? 4 : 6) {
            HStack {
                Label("ysync", systemImage: "arrow.triangle.2.circlepath").font(.headline)
                Spacer()
                if let s = entry.status { Text(s.date, style: .time).font(.caption).foregroundStyle(.secondary) }
            }
            if let s = entry.status {
                if family == .systemSmall {
                    Divider()
                    CompactDevices(devices: s.Devices, updated: s.Updated)
                } else {
                    Divider()
                    let limit = expanded ? s.Devices.count : (family == .systemLarge ? 6 : 3)
                    if s.Devices.isEmpty { Text(loc("No devices","Нет устройств")) }
                    ForEach(Array(s.Devices.prefix(limit)), id: \.Address) { d in
                        HStack {
                            Circle().fill(d.Online ? Color.green : .gray).frame(width: 8,height: 8)
                            Text(d.Name).privacySensitive().truncationMode(.middle)
                            Spacer()
                            Text(d.label(at: s.Updated)).monospacedDigit().fixedSize().font(.caption).foregroundStyle(.secondary)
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
                    if family == .systemSmall { Text(s.count).fontWeight(.semibold) }
                    else { Label(s.count,systemImage:"desktopcomputer") }
                    Spacer(minLength: 3)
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
