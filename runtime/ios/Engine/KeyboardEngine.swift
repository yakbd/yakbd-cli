import Foundation

// What the engine needs from the text field: on iOS the keyboard extension's text document proxy.
public protocol TextSink: AnyObject {
    // The text before the insertion point as the platform reports it (may be shortened), nil when unknown. A real
    // text document proxy reports a change only later (after the run-loop turn), never at once.
    var contextBefore: String? { get }
    func insert(_ text: String)
    // Deletes one unit before the insertion point: on iOS a whole character (grapheme cluster).
    func deleteBackward()
    // Switches to the next keyboard.
    func nextKeyboard()
}

// Text is handled as Unicode scalars: matching compares code points exactly (targets/touch-runtime.md §5), which
// Swift's String comparison (canonical equivalence) does not.
public typealias Scalars = [Unicode.Scalar]

@inline(__always) func scalars(_ s: String) -> Scalars { Array(s.unicodeScalars) }

func string(_ s: Scalars) -> String {
    var out = String.UnicodeScalarView()
    out.append(contentsOf: s)
    return String(out)
}

// Markers are the noncharacters U+FDD0 ... U+FDEF; they live in the context only, never in the field.
@inline(__always) func isMarker(_ c: Unicode.Scalar) -> Bool { c.value >= 0xFDD0 && c.value <= 0xFDEF }

func visible(_ s: Scalars) -> Scalars { s.filter { !isMarker($0) } }

func hasSuffix(_ s: Scalars, _ suffix: Scalars) -> Bool {
    suffix.count <= s.count && Array(s[(s.count - suffix.count)...]) == suffix
}

// The machine of targets/touch-runtime.md §4 and §5: set choice, layers, dead keys, transforms, multi-tap, on a
// context of its own. Drawing and gestures are the view's.
public final class KeyboardEngine {
    public let file: TouchFile
    public private(set) var setIndex = 0
    public private(set) var layerID = "base"
    // The pending dead key.
    public private(set) var pending: String?
    // The context C: the text before the insertion point as the engine knows it, markers included.
    public private(set) var context: Scalars = []
    // The field's text before the insertion point as of this press: read once in sync, then kept up to date with
    // every insert and delete the engine makes, because the platform's report lags behind them.
    private var field: Scalars = []

    static let contextSeed = 64
    static let contextKeep = 256
    public static let multiTapWindow: TimeInterval = 0.4

    private struct TapSequence {
        let base: String
        let set: Int
        let x, y: Double
        var n: Int
        var time: TimeInterval
        var sent: Int // scalars the previous tap sent to the field
    }
    private var sequence: TapSequence?

    private let simple: [[(from: Scalars, to: Scalars)]]
    private let backspaceRules: [[(from: Scalars, to: Scalars)]]

    public init(file: TouchFile) {
        self.file = file
        simple = file.transforms.simple.map { $0.map { (scalars($0.from), scalars($0.to)) } }
        backspaceRules = file.transforms.backspace.map { $0.map { (scalars($0.from), scalars($0.to)) } }
    }

    public var currentSet: TouchFile.KeySet { file.sets[setIndex] }

    public var currentLayer: TouchFile.Layer {
        currentSet.layers.first { $0.id == layerID } ?? currentSet.layers.first { $0.id == "base" }!
    }

    // Chooses the set for a keyboard widthPoints wide (SPEC §14.4 step 1): W mm = points x 25.4 / 160. Returns
    // whether the set changed; a change starts again at the base layer.
    @discardableResult
    public func chooseSet(widthPoints: Double, landscape: Bool) -> Bool {
        let index = KeyboardEngine.chooseSet(file.sets, widthMM: widthPoints * 25.4 / 160, landscape: landscape)
        guard index != setIndex else { return false }
        setIndex = index
        layerID = "base"
        sequence = nil
        return true
    }

    static func chooseSet(_ sets: [TouchFile.KeySet], widthMM: Double, landscape: Bool) -> Int {
        let orientation = landscape ? "landscape" : "portrait"
        var best: Int?
        for (i, s) in sets.enumerated() {
            guard Double(s.minDeviceWidth) <= widthMM, s.orientation == orientation || s.orientation == "any" else { continue }
            guard let b = best else { best = i; continue }
            let o = sets[b]
            if s.minDeviceWidth > o.minDeviceWidth || (s.minDeviceWidth == o.minDeviceWidth && o.orientation == "any" && s.orientation != "any") {
                best = i
            }
        }
        return best ?? 0
    }

    // Compares the field with the context before a press: a change the engine did not make resets the context to
    // the last characters the field reports (§5).
    public func sync(_ sink: TextSink) {
        field = scalars(sink.contextBefore ?? "")
        let known = visible(context)
        if field.count >= known.count && hasSuffix(field, known) {
            return
        }
        context = Array(field.suffix(KeyboardEngine.contextSeed))
        sequence = nil
    }

    // A tap on a placement of the current layer at time t (seconds): multi-tap sequences, then the press.
    public func tap(placement id: String, at time: TimeInterval, _ sink: TextSink) {
        guard let (row, p) = placement(id) else { return }
        sync(sink)
        if var seq = sequence, time - seq.time <= KeyboardEngine.multiTapWindow, seq.set == setIndex,
           abs(seq.x - p.x) < 1e-6, abs(seq.y - row.y) < 1e-6,
           let list = file.keys[seq.base]?.multiTap, !list.isEmpty {
            deleteFromField(seq.sent, sink)
            seq.n += 1
            var key = seq.base
            if seq.n - 2 < list.count {
                key = list[seq.n - 2]
            } else {
                seq.n = 1
            }
            seq.time = time
            seq.sent = press(key: key, sink)
            sequence = seq
            return
        }
        let x = p.x, y = row.y
        let sent = press(key: p.key, sink)
        sequence = TapSequence(base: p.key, set: setIndex, x: x, y: y, n: 1, time: time, sent: sent)
    }

    // The end of a touch that began on placement id at start and ended at end, wherever that is (points, y down),
    // on a key keyHeight high (touch-runtime.md §4): moved more than half the key's height, it is a flick in the
    // nearest direction; a direction the key has no flick for, or no such move, is a plain tap.
    public func release(placement id: String, start: (x: Double, y: Double), end: (x: Double, y: Double),
                        keyHeight: Double, at time: TimeInterval, _ sink: TextSink) {
        if let (_, p) = placement(id),
           let dir = Geometry.flickDirection(dx: end.x - start.x, dy: end.y - start.y, keyHeight: keyHeight),
           let flick = file.keys[p.key]?.flicks?.first(where: { $0.direction == dir }) {
            choose(key: flick.key, sink)
            return
        }
        tap(placement: id, at: time, sink)
    }

    // A press of a key chosen by a long press or a flick: no gestures, no multi-tap.
    public func choose(key: String, _ sink: TextSink) {
        sync(sink)
        sequence = nil
        _ = press(key: key, sink)
    }

    public func placement(_ id: String) -> (TouchFile.Row, TouchFile.Placement)? {
        for row in currentLayer.rows {
            if let p = row.keys.first(where: { $0.id == id }) {
                return (row, p)
            }
        }
        return nil
    }

    // Presses key id (§4): input, then the layer switch. Returns how many scalars the field gained.
    @discardableResult
    func press(key id: String, _ sink: TextSink) -> Int {
        guard let key = file.keys[id] else { return 0 }
        let before = visible(context).count
        var fieldBefore = before
        switch key.input {
        case .text(let t)?:
            machine(.text(scalars(t)), sink)
        case .deadKey(let d)?:
            machine(.dead(d), sink)
        case .action("backspace")?:
            fieldBefore = -1
            machine(.backspace, sink)
        case .action(let a)?:
            endPending(sink)
            switch a {
            case "enter":
                emit(["\n"], transforms: false, sink)
            case "nextKeyboard":
                sink.nextKeyboard()
                return 0
            default: // escape: a keyboard extension cannot send it
                break
            }
        case nil:
            break
        }
        if let target = key.layer {
            switchLayer(target)
        } else if let back = currentLayer.returnLayer {
            switchLayer(back)
        }
        return fieldBefore < 0 ? 0 : max(0, visible(context).count - fieldBefore)
    }

    private func switchLayer(_ id: String) {
        if currentSet.layers.contains(where: { $0.id == id }) {
            layerID = id
        }
    }

    enum MachineInput {
        case text(Scalars)
        case dead(String)
        case backspace
    }

    // SPEC §14.2.
    func machine(_ x: MachineInput, _ sink: TextSink) {
        if case .text(let t) = x, t.isEmpty {
            return
        }
        guard let d = pending, let dead = file.deadKeys[d] else {
            pending = nil
            switch x {
            case .dead(let e): pending = e
            case .text(let t): emit(t, transforms: true, sink)
            case .backspace: backspace(sink)
            }
            return
        }
        let entry = dead.entries.first { e in
            switch (e.base, x) {
            case (.deadKey(let b), .dead(let e)): return b == e
            case (.text(let b), .text(let t)): return scalars(b) == t
            case (.text(let b), .backspace): return scalars(b) == ["\u{8}"]
            default: return false
            }
        }
        if let entry {
            switch entry.result {
            case .deadKey(let f):
                pending = f
            case .text(let r):
                pending = nil
                emit(scalars(r), transforms: true, sink)
            }
            return
        }
        pending = nil
        let spacing = scalars(dead.spacing)
        let both = dead.noMatch == "emitBoth"
        if both || dead.noMatch == "emitSpacing" {
            emit(spacing, transforms: true, sink)
        }
        if both || dead.noMatch == "emitText" {
            switch x {
            case .text(let t): emit(t, transforms: true, sink)
            case .dead(let e): emit(scalars(file.deadKeys[e]?.spacing ?? ""), transforms: true, sink)
            case .backspace: backspace(sink)
            }
        }
    }

    // Enter, escape and next keyboard end a pending dead key as noMatch with T = nothing.
    func endPending(_ sink: TextSink) {
        guard let d = pending else { return }
        pending = nil
        if let dead = file.deadKeys[d], dead.noMatch == "emitBoth" || dead.noMatch == "emitSpacing" {
            emit(scalars(dead.spacing), transforms: true, sink)
        }
    }

    // Appends text to the context, runs the simple transforms, and brings the field to the new context.
    func emit(_ text: Scalars, transforms: Bool, _ sink: TextSink) {
        let old = visible(context)
        context += text
        if transforms {
            _ = apply(simple)
        }
        update(from: old, sink)
    }

    // The backspace action reaching the field: the backspace transforms, else the platform's own backspace.
    func backspace(_ sink: TextSink) {
        let old = visible(context)
        if apply(backspaceRules) {
            update(from: old, sink)
            return
        }
        // The platform's backspace removes the last character of C with the markers next to it.
        while let last = context.last, isMarker(last) { context.removeLast() }
        if !context.isEmpty { context.removeLast() }
        while let last = context.last, isMarker(last) { context.removeLast() }
        _ = deleteOne(sink)
    }

    // Runs groups of rules on the context; returns whether any rule applied.
    private func apply(_ groups: [[(from: Scalars, to: Scalars)]]) -> Bool {
        var any = false
        for group in groups {
            for rule in group where hasSuffix(context, rule.from) {
                context.removeLast(rule.from.count)
                context += rule.to
                any = true
                break
            }
        }
        return any
    }

    // Makes the field's end go from old to the visible context: deletes what differs, inserts the rest.
    private func update(from old: Scalars, _ sink: TextSink) {
        let new = visible(context)
        var common = 0
        while common < old.count, common < new.count, old[common] == new[common] { common += 1 }
        deleteFromField(old.count - common, sink, trimContext: false)
        if common < new.count {
            insert(Array(new[common...]), sink)
        }
        if context.count > KeyboardEngine.contextKeep {
            context.removeFirst(context.count - KeyboardEngine.contextKeep)
        }
    }

    private func insert(_ text: Scalars, _ sink: TextSink) {
        sink.insert(string(text))
        field += text
    }

    // One platform deletion; returns the scalars it removed from the field. When the platform's report shrank at
    // once, that is measured; when it did not (a real text document proxy reports only later), it is the last
    // character (grapheme cluster) of the field as the engine knows it, read before deleting.
    private func deleteOne(_ sink: TextSink) -> Int {
        let before = sink.contextBefore.map(scalars)
        sink.deleteBackward()
        let after = sink.contextBefore.map(scalars)
        var removed: Int
        if let b = before, let a = after, a.count < b.count, Array(b.prefix(a.count)) == a {
            removed = b.count - a.count
        } else {
            removed = string(field).last.map { $0.unicodeScalars.count } ?? 1
        }
        removed = min(removed, field.count)
        field.removeLast(removed)
        return max(removed, 1)
    }

    // Deletes n scalars from the field. A platform deletion may remove more than one scalar (a whole character):
    // the excess is typed again, from the engine's own copy of the field.
    func deleteFromField(_ n: Int, _ sink: TextSink, trimContext: Bool = true) {
        var left = n
        var tries = 0
        while left > 0 && tries < n + 8 {
            tries += 1
            let had = field
            let removed = deleteOne(sink)
            if removed > left, had.count >= removed {
                insert(Array(had[(had.count - removed)..<(had.count - left)]), sink)
            }
            left -= min(removed, left)
        }
        // The context lost the same scalars (outside markers) at its end.
        guard trimContext else { return }
        var drop = n
        while drop > 0, let last = context.last {
            context.removeLast()
            if !isMarker(last) { drop -= 1 }
        }
    }
}
