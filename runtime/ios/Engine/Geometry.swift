import Foundation

// A rectangle in points, independent of UIKit so that the layout is testable anywhere.
public struct Box: Equatable {
    public var x, y, w, h: Double

    public init(x: Double, y: Double, w: Double, h: Double) {
        self.x = x
        self.y = y
        self.w = w
        self.h = h
    }

    public func contains(_ px: Double, _ py: Double) -> Bool { px >= x && px < x + w && py >= y && py < y + h }
}

// One key placed on the keyboard.
public struct PlacedKey {
    public let id: String  // the placement id: the button's accessibility identifier
    public let key: String // the KeyId
    public let box: Box
}

public enum Geometry {
    // Places the keys of a layer on a keyboard width x height points. With hideNextKeyboard, every placement of a
    // key with function nextKeyboard is left out and its width goes to the row's space key, else its right
    // neighbour, else its left neighbour (targets/touch-runtime.md §3.2).
    public static func place(_ layer: TouchFile.Layer, keys: [String: TouchFile.Key], width: Double, height: Double,
                             hideNextKeyboard: Bool) -> [PlacedKey] {
        var out: [PlacedKey] = []
        for row in layer.rows {
            var xs = row.keys.map { (p: $0, x: $0.x, w: $0.w) }
            if hideNextKeyboard {
                while let i = xs.firstIndex(where: { keys[$0.p.key]?.function == "nextKeyboard" }) {
                    let gone = xs.remove(at: i)
                    guard !xs.isEmpty else { break }
                    if let s = xs.firstIndex(where: { keys[$0.p.key]?.function == "space" }) {
                        if s >= i {
                            // Keys from the hidden one up to the space bar move left; the space bar grows.
                            for j in i..<s { xs[j].x -= gone.w }
                            xs[s].x -= gone.w
                            xs[s].w += gone.w
                        } else {
                            for j in (s + 1)..<i { xs[j].x += gone.w }
                            xs[s].w += gone.w
                        }
                    } else if i < xs.count {
                        xs[i].x -= gone.w
                        xs[i].w += gone.w
                    } else {
                        xs[i - 1].w += gone.w
                    }
                }
            }
            for k in xs {
                out.append(PlacedKey(id: k.p.id, key: k.p.key,
                                     box: Box(x: k.x * width, y: row.y * height, w: k.w * width, h: row.h * height)))
            }
        }
        return out
    }

    // The cells of a long-press popup of count choices, columns per row, inside bounds: above the key when it
    // fits, else over it; shifted sideways to stay inside.
    public static func popup(count: Int, columns: Int, key: Box, bounds: Box) -> [Box] {
        guard count > 0 else { return [] }
        let cols = max(1, min(columns, count))
        let rows = (count + cols - 1) / cols
        let cellW = min(max(key.w, 36), bounds.w / Double(cols))
        let cellH = min(max(key.h, 36), bounds.h / Double(rows))
        let totalW = cellW * Double(cols), totalH = cellH * Double(rows)
        var x = key.x + key.w / 2 - totalW / 2
        x = min(max(x, bounds.x), bounds.x + bounds.w - totalW)
        var y = key.y - totalH
        if y < bounds.y { y = max(bounds.y, min(key.y, bounds.y + bounds.h - totalH)) }
        var cells: [Box] = []
        for i in 0..<count {
            let r = i / cols, c = i % cols
            cells.append(Box(x: x + Double(c) * cellW, y: y + Double(r) * cellH, w: cellW, h: cellH))
        }
        return cells
    }

    // The flick direction of a touch that moved (dx, dy) points (y down) on a key keyHeight high: nil when it
    // moved no more than half the key's height.
    public static func flickDirection(dx: Double, dy: Double, keyHeight: Double) -> String? {
        guard (dx * dx + dy * dy).squareRoot() > keyHeight / 2 else { return nil }
        let names = ["e", "ne", "n", "nw", "w", "sw", "s", "se"]
        var angle = atan2(-dy, dx) // counter-clockwise from east, y up
        if angle < 0 { angle += 2 * Double.pi }
        let sector = Int((angle + Double.pi / 8) / (Double.pi / 4)) % 8
        return names[sector]
    }
}
