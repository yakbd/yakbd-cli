import Foundation
import XCTest
@testable import YakbdEngine

// A text field. In scalar mode deleteBackward removes one Unicode scalar; in character mode one Character (a
// grapheme cluster), as UIKit text views do. A lagging field reports its text as it was at the last turn() (the
// end of a run-loop turn), as a real text document proxy does: never the engine's own changes at once.
final class FakeField: TextSink {
    enum Mode { case scalar, character }
    var text = ""
    var mode: Mode
    let lagging: Bool
    private var reported = ""
    var switches = 0
    init(_ mode: Mode = .character, lagging: Bool = false) {
        self.mode = mode
        self.lagging = lagging
    }

    var contextBefore: String? { lagging ? reported : text }
    func turn() { reported = text }
    func insert(_ s: String) { text += s }
    func deleteBackward() {
        guard !text.isEmpty else { return }
        switch mode {
        case .character: text.removeLast()
        case .scalar:
            var v = text.unicodeScalars
            v.removeLast()
            text = String(v)
        }
    }
    func nextKeyboard() { switches += 1 }
}

func cps(_ s: String) -> String { s.unicodeScalars.map { String(format: "U+%04X", $0.value) }.joined(separator: " ") }

func fixture(_ name: String) throws -> TouchFile {
    let url = try XCTUnwrap(Bundle.module.url(forResource: name, withExtension: "json", subdirectory: "Fixtures"))
    return try TouchFile.load(Data(contentsOf: url))
}

// A small file written here: one set, keys by id.
func file(keys: String, rows: [[String]], deadKeys: String = "{}", simple: String = "[]", backspace: String = "[]") throws -> TouchFile {
    let placed = rows.enumerated().map { (r, row) -> String in
        let ps = row.enumerated().map { (i, k) in
            "{\"id\":\"\(k)\",\"key\":\"\(k)\",\"x\":\(Double(i) / Double(row.count)),\"w\":\(1 / Double(row.count))}"
        }
        return "{\"y\":\(Double(r) / Double(rows.count)),\"h\":\(1 / Double(rows.count)),\"keys\":[\(ps.joined(separator: ","))]}"
    }
    let json = """
    {"touchRuntime":1,"target":"ios","layout":{"id":"x","name":"X","language":"en"},
     "ui":{"returnKeyLabels":{"default":"⏎"},"popupColumns":8},"keys":\(keys),
     "sets":[{"minDeviceWidth":0,"orientation":"any","layers":[{"id":"base","rows":[\(placed.joined(separator: ","))]}]}],
     "deadKeys":\(deadKeys),"transforms":{"simple":\(simple),"backspace":\(backspace)}}
    """
    return try TouchFile.load(Data(json.utf8))
}

final class EngineTests: XCTestCase {
    func type(_ e: KeyboardEngine, _ f: FakeField, _ ids: [String], spacing: TimeInterval = 1) {
        var t: TimeInterval = 100
        for id in ids {
            f.turn()
            e.tap(placement: id, at: t, f)
            t += spacing
        }
        f.turn()
    }

    func testLoadRefuses() throws {
        XCTAssertThrowsError(try TouchFile.load(Data(#"{"touchRuntime":2,"target":"ios"}"#.utf8)))
        XCTAssertThrowsError(try TouchFile.load(Data(#"{"touchRuntime":1,"target":"androidime"}"#.utf8)))
        XCTAssertThrowsError(try file(keys: "{}", rows: [["a"]]))
    }

    func testCompiledFixtures() throws {
        for name in ["touch-onscreen-targets", "touch-qwerty", "minimal-qwerty"] {
            let f = try fixture(name)
            XCTAssertEqual(f.target, "ios")
            for set in f.sets {
                for layer in set.layers {
                    for p in Geometry.place(layer, keys: f.keys, width: 390, height: 216, hideNextKeyboard: true) {
                        XCTAssertNotEqual(f.keys[p.key]?.function, "nextKeyboard")
                        XCTAssertLessThanOrEqual(p.box.x + p.box.w, 390.001, "\(name) \(layer.id) \(p.id)")
                    }
                }
            }
        }
    }

    func testDanishPhone() throws {
        let f = try fixture("touch-onscreen-targets")
        let e = KeyboardEngine(file: f)
        e.chooseSet(widthPoints: 390, landscape: false)
        XCTAssertEqual(e.setIndex, 0)
        let field = FakeField()
        // A dead key shows nothing until the next key; acute + a = á; acute + s = ´s (emitBoth); acute + space = ´.
        type(e, field, ["acute", "a", "acute", "s", "acute", "@space"])
        XCTAssertEqual(field.text, "á´s´")
        // Shift is one-shot: the shift layer returns to base after a letter.
        type(e, field, ["shift", "A", "b"])
        XCTAssertEqual(field.text, "á´s´Ab")
        XCTAssertEqual(e.layerID, "base")
        type(e, field, ["bksp", "bksp"])
        XCTAssertEqual(field.text, "á´s´")
        // Long-press choices are keys pressed without gestures.
        e.choose(key: "aeLig", field)
        XCTAssertEqual(field.text, "á´s´æ")
        // Layer switch to symbols and back.
        type(e, field, ["@layerSwitch.symbols"])
        XCTAssertEqual(e.layerID, "symbols")
        type(e, field, ["1", "@layerSwitch.base"])
        XCTAssertEqual(e.layerID, "base")
        XCTAssertEqual(field.text, "á´s´æ1")
        type(e, field, ["@enter", "@nextKeyboard"])
        XCTAssertEqual(field.text, "á´s´æ1\n")
        XCTAssertEqual(field.switches, 1)
    }

    func testSetChoice() throws {
        let f = try fixture("touch-onscreen-targets")
        let e = KeyboardEngine(file: f)
        XCTAssertFalse(e.chooseSet(widthPoints: 390, landscape: false))
        // 1024 points = 162 mm: the tablet set (minDeviceWidth 100).
        XCTAssertTrue(e.chooseSet(widthPoints: 1024, landscape: true))
        XCTAssertEqual(e.setIndex, 1)
        let sets = [
            TouchFile.KeySet(minDeviceWidth: 0, orientation: "any", layers: []),
            TouchFile.KeySet(minDeviceWidth: 50, orientation: "any", layers: []),
            TouchFile.KeySet(minDeviceWidth: 50, orientation: "landscape", layers: []),
            TouchFile.KeySet(minDeviceWidth: 200, orientation: "any", layers: []),
        ]
        XCTAssertEqual(KeyboardEngine.chooseSet(sets, widthMM: 60, landscape: true), 2)
        XCTAssertEqual(KeyboardEngine.chooseSet(sets, widthMM: 60, landscape: false), 1)
        XCTAssertEqual(KeyboardEngine.chooseSet(sets, widthMM: 10, landscape: false), 0)
        XCTAssertEqual(KeyboardEngine.chooseSet(Array(sets[2...]), widthMM: 10, landscape: false), 0, "no candidate: the first set")
    }

    func testMultiTap() throws {
        let f = try fixture("touch-onscreen-targets")
        let e = KeyboardEngine(file: f)
        let field = FakeField()
        // Two quick taps on shift: the second, on the shift layer's key at the same place, is caps lock.
        type(e, field, ["shift", "unshift"], spacing: 0.2)
        XCTAssertEqual(e.layerID, "caps")
        type(e, field, ["A", "A"])
        XCTAssertEqual(e.layerID, "caps")
        XCTAssertEqual(field.text, "AA")
        // Slow taps are two presses.
        type(e, field, ["unshift", "shift"], spacing: 1)
        XCTAssertEqual(e.layerID, "shift")
    }

    func testMultiTapReplacesText() throws {
        let f = try file(keys: #"{"a":{"input":{"text":"a"},"multiTap":["b","c"]},"b":{"input":{"text":"bb"}},"c":{"input":{"text":"c"}}}"#,
                         rows: [["a"]])
        for lagging in [false, true] {
            let e = KeyboardEngine(file: f)
            let field = FakeField(lagging: lagging)
            type(e, field, ["a", "a"], spacing: 0.1)
            XCTAssertEqual(field.text, "bb")
            e.tap(placement: "a", at: 100.2, field)
            field.turn()
            XCTAssertEqual(field.text, "c")
            e.tap(placement: "a", at: 100.3, field)
            XCTAssertEqual(field.text, "a", "past the end the sequence starts again")
        }
    }

    // a + U+0301 must match a rule written with them, never the precomposed á (and the other way round).
    func testTransformsCompareCodePoints() throws {
        let keys = #"{"a":{"input":{"text":"a"}},"acute":{"input":{"text":"́"}},"aa":{"input":{"text":"á"}},"x":{"input":{"text":"x"}}}"#
        let simple = #"[[{"from":"áx","to":"Q"},{"from":"áx","to":"P"}]]"#
        let e = KeyboardEngine(file: try file(keys: keys, rows: [["a", "acute", "aa", "x"]], simple: simple))
        let field = FakeField(.scalar)
        type(e, field, ["a", "acute", "x"])
        XCTAssertEqual(cps(field.text), cps("Q"))
        type(e, field, ["aa", "x"])
        XCTAssertEqual(cps(field.text), cps("QP"))
    }

    func testTransformsAndMarkers() throws {
        // Marker U+FDD0 after "c" (a key's output); "c<m>h" -> "ç" only when the marker is there.
        let keys = #"{"c":{"input":{"text":"c﷐"}},"k":{"input":{"text":"c"}},"h":{"input":{"text":"h"}},"bs":{"input":{"action":"backspace"}}}"#
        let simple = #"[[{"from":"c﷐h","to":"ç"}]]"#
        let back = #"[[{"from":"ç","to":"c﷐"}]]"#
        let e = KeyboardEngine(file: try file(keys: keys, rows: [["c", "k", "h", "bs"]], simple: simple, backspace: back))
        for (mode, lagging) in [(FakeField.Mode.scalar, false), (.character, false), (.character, true)] {
            let field = FakeField(mode, lagging: lagging)
            type(e, field, ["c", "h", "k", "h"])
            XCTAssertEqual(field.text, "çch")
            XCTAssertFalse(field.text.unicodeScalars.contains { $0.value >= 0xFDD0 && $0.value <= 0xFDEF })
            type(e, field, ["bs", "bs", "bs"])
            XCTAssertEqual(field.text, "c", "backspace: ch -> c -> (nothing) ; ç -> c by rule")
            type(e, field, ["h"])
            XCTAssertEqual(field.text, "ç", "the marker came back with the backspace rule")
            field.text = ""
            field.turn()
            e.sync(field)
        }
    }

    func testDeleteMeasuresCharacters() throws {
        // The field deletes whole characters: replacing "á" by "b" must not eat the character before.
        let keys = #"{"x":{"input":{"text":"x"}},"a":{"input":{"text":"a"}},"m":{"input":{"text":"́"}},"z":{"input":{"text":"z"}}}"#
        let simple = #"[[{"from":"́z","to":"b"}]]"#
        for lagging in [false, true] {
            let e = KeyboardEngine(file: try file(keys: keys, rows: [["x", "a", "m", "z"]], simple: simple))
            let field = FakeField(.character, lagging: lagging)
            type(e, field, ["x", "a", "m", "z"])
            XCTAssertEqual(cps(field.text), cps("xab"), "lagging=\(lagging)")
        }
    }

    func testDeadKeyMachine() throws {
        let keys = #"{"d":{"input":{"deadKey":"d"}},"e":{"input":{"deadKey":"e"}},"t":{"input":{"deadKey":"t"}},"n":{"input":{"deadKey":"n"}},"a":{"input":{"text":"a"}},"q":{"input":{"text":"q"}},"bs":{"input":{"action":"backspace"}},"ret":{"input":{"action":"enter"}},"nil":{"input":{"text":""}}}"#
        let dead = #"""
        {"d":{"spacing":"^","entries":[{"base":{"text":"a"},"result":{"text":"â"}},{"base":{"deadKey":"d"},"result":{"deadKey":"e"}},{"base":{"text":"\b"},"result":{"text":"B"}}],"noMatch":"emitBoth"},
         "e":{"spacing":"~","entries":[{"base":{"text":"a"},"result":{"text":"ã"}}],"noMatch":"emitText"},
         "t":{"spacing":"'","entries":[],"noMatch":"emitSpacing"},
         "n":{"spacing":"`","entries":[],"noMatch":"emitNothing"}}
        """#
        let e = KeyboardEngine(file: try file(keys: keys, rows: [["d", "e", "t", "n", "a", "q", "bs", "ret", "nil"]], deadKeys: dead))
        let field = FakeField()
        type(e, field, ["d", "a"]); XCTAssertEqual(field.text, "â")
        type(e, field, ["d", "d", "a"]); XCTAssertEqual(field.text, "âã", "chained dead key")
        type(e, field, ["d", "q"]); XCTAssertEqual(field.text, "âã^q")
        type(e, field, ["e", "q"]); XCTAssertEqual(field.text, "âã^qq")
        type(e, field, ["t", "q"]); XCTAssertEqual(field.text, "âã^qq'")
        type(e, field, ["n", "q"]); XCTAssertEqual(field.text, "âã^qq'")
        type(e, field, ["d", "nil", "a"]); XCTAssertEqual(field.text, "âã^qq'â", "an explicit nothing keeps the dead key")
        type(e, field, ["d", "bs"]); XCTAssertEqual(field.text, "âã^qq'âB", "an entry with base backspace")
        type(e, field, ["t", "bs"]); XCTAssertEqual(field.text, "âã^qq'âB'")
        type(e, field, ["e", "bs"]); XCTAssertEqual(field.text, "âã^qq'âB", "emitText with T = backspace")
        type(e, field, ["d", "ret"]); XCTAssertEqual(field.text, "âã^qq'âB^\n", "enter ends the dead key: spacing")
        type(e, field, ["d", "t"]); XCTAssertEqual(field.text, "âã^qq'âB^\n^'", "a dead key without entry: its spacing as T")
        XCTAssertNil(e.pending)
    }

    func testContextResetOnOutsideChange() throws {
        let keys = #"{"c":{"input":{"text":"c"}},"h":{"input":{"text":"h"}}}"#
        let e = KeyboardEngine(file: try file(keys: keys, rows: [["c", "h"]], simple: #"[[{"from":"ch","to":"X"}]]"#))
        let field = FakeField()
        type(e, field, ["c"])
        field.text = "" // the app cleared the field
        type(e, field, ["h"])
        XCTAssertEqual(field.text, "h")
        field.text = "abc" // typed elsewhere
        type(e, field, ["h"])
        XCTAssertEqual(field.text, "abX", "the context is seeded from the field")
    }

    func testHiddenNextKeyboard() throws {
        let f = try fixture("touch-onscreen-targets")
        let base = f.sets[0].layers[0]
        let shown = Geometry.place(base, keys: f.keys, width: 100, height: 100, hideNextKeyboard: false)
        let hidden = Geometry.place(base, keys: f.keys, width: 100, height: 100, hideNextKeyboard: true)
        XCTAssertEqual(shown.count, hidden.count + 1)
        let space0 = try XCTUnwrap(shown.first { $0.id == "@space" }).box
        let next = try XCTUnwrap(shown.first { $0.id == "@nextKeyboard" }).box
        let space1 = try XCTUnwrap(hidden.first { $0.id == "@space" }).box
        XCTAssertEqual(space1.w, space0.w + next.w, accuracy: 1e-9)
        XCTAssertEqual(space1.x, next.x, accuracy: 1e-9)
        // The tablet set has no space function in its bottom row: the right neighbour takes the width.
        let tablet = f.sets[1].layers[0]
        let t0 = Geometry.place(tablet, keys: f.keys, width: 100, height: 100, hideNextKeyboard: false)
        let t1 = Geometry.place(tablet, keys: f.keys, width: 100, height: 100, hideNextKeyboard: true)
        let globe = try XCTUnwrap(t0.first { $0.id == "globe" }).box
        let right0 = try XCTUnwrap(t0.first { $0.id == "space" }).box
        let right1 = try XCTUnwrap(t1.first { $0.id == "space" }).box
        XCTAssertEqual(right1.x, globe.x, accuracy: 1e-9)
        XCTAssertEqual(right1.w, right0.w + globe.w, accuracy: 1e-9)
    }

    func testPopupAndFlicks() {
        let bounds = Box(x: 0, y: 0, w: 390, h: 216)
        let cells = Geometry.popup(count: 10, columns: 6, key: Box(x: 370, y: 100, w: 20, h: 50), bounds: bounds)
        XCTAssertEqual(cells.count, 10)
        for c in cells {
            XCTAssertTrue(c.x >= 0 && c.x + c.w <= 390.0001 && c.y >= 0 && c.y + c.h <= 216.0001, "\(c)")
        }
        XCTAssertEqual(cells[6].y, cells[0].y + cells[0].h, accuracy: 1e-9)
        XCTAssertEqual(Geometry.flickDirection(dx: 0, dy: -30, keyHeight: 40), "n")
        XCTAssertEqual(Geometry.flickDirection(dx: 30, dy: 30, keyHeight: 40), "se")
        XCTAssertEqual(Geometry.flickDirection(dx: -30, dy: 0, keyHeight: 40), "w")
        XCTAssertNil(Geometry.flickDirection(dx: 10, dy: 5, keyHeight: 40))
    }
}

final class CheckCaseTests: XCTestCase {
    // The transforms case of the simulator check, on both kinds of fake field.
    func testTransformsCase() throws {
        let f = try fixture("check-transforms")
        for (mode, lagging) in [(FakeField.Mode.scalar, false), (.character, false), (.character, true)] {
            for (steps, want) in [(["c", "h"], "č"), (["e", "acute", "s"], "eś"), (["c", "h", "bksp"], "c"),
                                  (["e", "acute"], "e\u{301}")] {
                let e = KeyboardEngine(file: f)
                let field = FakeField(mode, lagging: lagging)
                var t: TimeInterval = 0
                for s in steps { field.turn(); e.tap(placement: s, at: t, field); t += 1 }
                XCTAssertEqual(cps(field.text), cps(want), "\(mode) lagging=\(lagging) \(steps)")
            }
        }
    }
}

final class ReleaseTests: XCTestCase {
    // A flick is read from where the touch started and ended, wherever that is: far outside the key's own box
    // (the key here is 0.25 of the width, 40 points high), the direction decides; no flick there is a plain tap.
    func testReleaseOutsideTheKey() throws {
        let keys = #"{"n":{"input":{"text":"n"},"flicks":[{"direction":"e","key":"ne"},{"direction":"n","key":"nn"}]},"ne":{"input":{"text":"ń"}},"nn":{"input":{"text":"ñ"}},"a":{"input":{"text":"a"}},"b":{"input":{"text":"b"}},"c":{"input":{"text":"c"}}}"#
        let e = KeyboardEngine(file: try file(keys: keys, rows: [["n", "a", "b", "c"]]))
        let field = FakeField(lagging: true)
        let centre = (x: 50.0, y: 20.0)
        var t: TimeInterval = 0
        func release(_ id: String, _ dx: Double, _ dy: Double) {
            field.turn()
            e.release(placement: id, start: centre, end: (centre.x + dx, centre.y + dy), keyHeight: 40, at: t, field)
            t += 1
            field.turn()
        }
        release("n", 32, 0)    // 0.8 key heights east: past the key's side
        release("n", 300, 4)   // far outside, still east
        release("n", 3, -32)   // north
        release("n", 10, 5)    // too short: a tap
        release("n", -32, 0)   // west: no flick there, a plain tap
        release("n", 0, 500)   // south, far below the keyboard: no flick, a plain tap
        release("a", 200, 0)   // a key without flicks
        XCTAssertEqual(field.text, "ńńñnnna")
    }
}
