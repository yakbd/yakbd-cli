import Foundation

// The touch runtime file (kbl-spec targets/touch-runtime.md, version 1) as the compiler writes it. The runtime
// reads only this version and refuses any other.
public struct TouchFile: Decodable {
    public static let version = 1

    public let touchRuntime: Int
    public let target: String
    public let layout: LayoutInfo
    public let ui: UISettings
    public let keys: [String: Key]
    public let sets: [KeySet]
    public let deadKeys: [String: DeadKey]
    public let transforms: Transforms

    public struct LayoutInfo: Decodable {
        public let id: String
        public let name: String
        public let language: String
        public let version: String?
    }

    public struct UISettings: Decodable {
        public let returnKeyLabels: [String: String]
        public let popupColumns: Int
    }

    public struct Key: Decodable {
        public let label: String?
        public let hint: String?
        public let function: String?
        public let input: Input?
        public let layer: String?
        public let longPress: [String]?
        public let longPressDefault: Int?
        public let multiTap: [String]?
        public let flicks: [Flick]?
    }

    public struct Flick: Decodable {
        public let direction: String
        public let key: String
    }

    public struct KeySet: Decodable {
        public let minDeviceWidth: Int
        public let orientation: String
        public let layers: [Layer]
    }

    public struct Layer: Decodable {
        public let id: String
        public let returnLayer: String?
        public let rows: [Row]
    }

    public struct Row: Decodable {
        public let y: Double
        public let h: Double
        public let keys: [Placement]
    }

    public struct Placement: Decodable {
        public let id: String
        public let key: String
        public let x: Double
        public let w: Double
    }

    public struct DeadKey: Decodable {
        public let spacing: String
        public let entries: [Entry]
        public let noMatch: String

        public struct Entry: Decodable {
            public let base: DeadIn
            public let result: DeadIn
        }
    }

    // {"text": s} or {"deadKey": id}.
    public enum DeadIn: Decodable, Equatable {
        case text(String)
        case deadKey(String)

        private enum CodingKeys: String, CodingKey { case text, deadKey }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            if let d = try c.decodeIfPresent(String.self, forKey: .deadKey) {
                self = .deadKey(d)
            } else {
                self = .text(try c.decode(String.self, forKey: .text))
            }
        }
    }

    // {"text": s}, {"deadKey": id} or {"action": a}.
    public enum Input: Decodable, Equatable {
        case text(String)
        case deadKey(String)
        case action(String)

        private enum CodingKeys: String, CodingKey { case text, deadKey, action }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            if let d = try c.decodeIfPresent(String.self, forKey: .deadKey) {
                self = .deadKey(d)
            } else if let a = try c.decodeIfPresent(String.self, forKey: .action) {
                self = .action(a)
            } else {
                self = .text(try c.decode(String.self, forKey: .text))
            }
        }
    }

    public struct Rule: Decodable {
        public let from: String
        public let to: String
    }

    public struct Transforms: Decodable {
        public let simple: [[Rule]]
        public let backspace: [[Rule]]
    }

    public enum LoadError: Error, CustomStringConvertible {
        case version(Int)
        case target(String)
        case invalid(String)

        public var description: String {
            switch self {
            case .version(let v): return "touch runtime file version \(v); this runtime reads version \(TouchFile.version)"
            case .target(let t): return "touch runtime file for the target \(t), not ios"
            case .invalid(let why): return "invalid touch runtime file: \(why)"
            }
        }
    }

    // Reads and checks a file: version 1, target ios, a base layer in every set, every named key present.
    public static func load(_ data: Data) throws -> TouchFile {
        struct Head: Decodable { let touchRuntime: Int; let target: String }
        let head: Head
        do {
            head = try JSONDecoder().decode(Head.self, from: data)
        } catch {
            throw LoadError.invalid("\(error)")
        }
        guard head.touchRuntime == version else { throw LoadError.version(head.touchRuntime) }
        guard head.target == "ios" else { throw LoadError.target(head.target) }
        let file: TouchFile
        do {
            file = try JSONDecoder().decode(TouchFile.self, from: data)
        } catch {
            throw LoadError.invalid("\(error)")
        }
        guard !file.sets.isEmpty else { throw LoadError.invalid("no sets") }
        for set in file.sets {
            guard set.layers.contains(where: { $0.id == "base" }) else { throw LoadError.invalid("a set without a base layer") }
            for layer in set.layers {
                for row in layer.rows {
                    for p in row.keys where file.keys[p.key] == nil {
                        throw LoadError.invalid("placement \(p.id) names the unknown key \(p.key)")
                    }
                }
            }
        }
        return file
    }
}
