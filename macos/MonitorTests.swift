import Foundation

@main
struct MonitorTests {
    static func main() throws {
        let data = Data(#"{"Updated":100,"Peers":3,"Devices":[{"Address":"a","Name":"Laptop","Seen":100,"Online":true}],"Folders":[{"Name":"Documents","Waiting":false,"Conflicts":2}]}"#.utf8)
        let state = try JSONDecoder().decode(Monitor.self, from: data)
        precondition(state.count == "1/1" && state.conflicts == "2")
        var next = state
        precondition(next.Devices[0].detail == loc("Online","В сети"))
        for kind in ["YGG","P2P","LAN"] {
            next.Devices[0].Link = kind
            precondition(next.Devices[0].detail == kind)
        }
        next.Devices[0].Link = nil
        next.Devices[0].Seen = 110
        precondition(next.signature == state.signature)
        next.Folders.append(.init(Name: "Photos", Waiting: true, Conflicts: -1))
        precondition(next.conflicts == "—" && next.signature != state.signature)
        if CommandLine.arguments.contains("--live") {
            guard let current = Monitor.read() else { fatalError("Missing daemon snapshot") }
            print("Devices: \(current.count), peers: \(current.Peers), conflicts: \(current.conflicts)")
        }
    }
}
