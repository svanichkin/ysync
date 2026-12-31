import Foundation
import Darwin

func loc(_ en: String, _ ru: String) -> String {
    Locale.preferredLanguages.first?.hasPrefix("ru") == true ? ru : en
}

struct Monitor: Codable, Equatable {
    struct Device: Codable, Equatable {
        let Address, Name: String
        let Online: Bool
        var Seen: Int64
        var Link: String?
        var RTTUs: Int64?

        func label(at now: Int64) -> String {
            if Online {
                let link = Link == "LAN" ? "P2P" : (Link ?? loc("Online", "В сети"))
                guard let us = RTTUs, us > 0 else { return link }
                let value = us < 1000 ? "<1" : String(Int((Double(us) / 1000).rounded()))
                return link + "  " + value + loc(" ms", " мс")
            }
            guard Seen > 0 else { return loc("Offline", "Нет связи") }
            let seconds = max(now, Seen) - Seen
            switch seconds {
            case ..<60: return loc("<1 min", "<1 мин")
            case ..<3600: return String(seconds / 60) + loc(" min", " мин")
            case ..<86400: return String(seconds / 3600) + loc(" h", " ч")
            default: return String(seconds / 86400) + loc(" d", " дн")
            }
        }
    }
    struct Folder: Codable, Equatable {
        let Name: String
        let Waiting: Bool
        let Conflicts: Int
        var detail: String {
            if Waiting { return loc("Waiting","Ожидание") }
            if Conflicts < 0 { return loc("Unavailable","Нет данных") }
            return Conflicts == 0 ? loc("No conflicts","Без конфликтов") : loc("Conflicts","Конфликты") + " · " + String(Conflicts)
        }
    }
    let Updated: Int64
    let Peers: Int
    var Devices: [Device]
    var Folders: [Folder]
    var date: Date { Date(timeIntervalSince1970: Double(Updated)) }
    var count: String { "\(Devices.filter(\.Online).count)/\(Devices.count)" }
    var conflicts: String {
        Folders.contains { $0.Conflicts < 0 } ? "—" : String(Folders.reduce(0) { $0 + $1.Conflicts })
    }
    var signature: Monitor {
        var devices = Devices
        for i in devices.indices { devices[i].Seen = 0 }
        return Monitor(Updated: 0, Peers: Peers, Devices: devices, Folders: Folders)
    }
    static func read() -> Monitor? {
        guard let pw = getpwuid(getuid()) else { return nil }
        let url = URL(fileURLWithPath: String(cString: pw.pointee.pw_dir))
            .appendingPathComponent("Library/Caches/io.svanichkin.ysync.monitor/status.json")
        guard let data = try? Data(contentsOf: url),
              var state = try? JSONDecoder().decode(Self.self, from: data),
              (-20...5).contains(state.date.timeIntervalSinceNow) else { return nil }
        state.Folders.sort { $0.Name < $1.Name }
        state.Devices.sort { $0.Online != $1.Online ? $0.Online : $0.Name < $1.Name }
        return state
    }
}
