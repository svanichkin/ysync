import Foundation

@main
struct MonitorTests {
    static func main() throws {
        let data = Data(#"{"Updated":100,"Peers":3,"Devices":[{"Address":"a","Name":"Laptop","Seen":100,"Online":true}],"Folders":[{"Name":"Documents","Waiting":false,"Conflicts":2}]}"#.utf8)
        let state = try JSONDecoder().decode(Monitor.self, from: data)
        precondition(state.count == "1/1" && state.conflicts == "2")
        var next = state
        precondition(next.Devices[0].label(at: 100) == loc("Online","В сети"))
        for kind in ["YGG","P2P"] {
            next.Devices[0].Link = kind
            precondition(next.Devices[0].label(at: 100) == kind)
        }
        var sample = Monitor.Device(Address: "a", Name: "Laptop", Online: true, Seen: 100, Link: "LAN", RTTUs: 700)
        precondition(sample.label(at: 101) == "P2P  <1" + loc(" ms", " мс"))
        sample.Link = "YGG"
        sample.RTTUs = 84110
        precondition(sample.label(at: 101) == "YGG  84" + loc(" ms", " мс"))
        let offline = Monitor.Device(Address: "a", Name: "Desktop", Online: false, Seen: 100)
        precondition(offline.label(at: 1000) == "15" + loc(" min", " мин"))
        next.Devices[0].Link = nil
        next.Devices[0].Seen = 110
        precondition(next.signature == state.signature)
        next.Folders.append(.init(Name: "Photos", Waiting: true, Conflicts: -1))
        precondition(next.conflicts == "—" && next.signature != state.signature)
        if CommandLine.arguments.contains("--live") {
            guard let current = Monitor.read() else { fatalError("Missing daemon snapshot") }
            for device in current.Devices { print(device.label(at: current.Updated)) }
            print("Devices: \(current.count), peers: \(current.Peers), conflicts: \(current.conflicts)")
        }
    }
}
