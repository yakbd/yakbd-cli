import UIKit
import XCTest

// The weaker level for the public iOS check (yakbd-cli tools/ios-check, target mode): the keyboard's controller,
// compiled into a unit-test bundle hosted in an app, typing into a fake text document proxy. Buttons get their
// actions sent directly; nothing goes through the system keyboard. Like a real proxy, the fake reports a change of
// the text only on a later run-loop turn. The check compiles this file with its own
// CheckCases.swift and the case's layout.json and expect.tsv.
final class FakeTextDocumentProxy: NSObject, UITextDocumentProxy {
    private(set) var text = "" {
        didSet {
            let now = text
            DispatchQueue.main.async { [weak self] in self?.reported = now }
        }
    }
    private var reported = ""

    var documentContextBeforeInput: String? { reported }
    var documentContextAfterInput: String? { "" }
    var selectedText: String? { nil }
    var documentInputMode: UITextInputMode? { nil }
    var documentIdentifier: UUID = UUID()
    var hasText: Bool { !text.isEmpty }

    func adjustTextPosition(byCharacterOffset offset: Int) {}
    func setMarkedText(_ markedText: String, selectedRange: NSRange) {}
    func unmarkText() {}

    func insertText(_ newText: String) {
        text += newText
    }

    func deleteBackward() {
        if !text.isEmpty {
            text.removeLast()
        }
    }
}

final class HostedKeyboardController: KeyboardViewController {
    let fake = FakeTextDocumentProxy()

    override var textDocumentProxy: UITextDocumentProxy { fake }
}

final class HostedKeyboardTests: XCTestCase {
    @MainActor
    func testEveryCaseWithFakeProxy() throws {
        let cases = try CheckCases.load(from: Bundle(for: HostedKeyboardTests.self))
        XCTAssertFalse(cases.isEmpty, "expect.tsv has no case")
        for item in cases {
            let controller = HostedKeyboardController()
            controller.loadViewIfNeeded()
            controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: 216)
            controller.view.setNeedsLayout()
            controller.view.layoutIfNeeded()
            var problem: String?
            for step in item.steps {
                // Steps a second apart, so that no two taps form a multi-tap sequence.
                if step.hasPrefix("long:") {
                    let parts = step.dropFirst(5).split(separator: "=").map(String.init)
                    guard parts.count == 2 else { problem = "bad step \(step)"; break }
                    controller.showPopup(forPlacement: parts[0])
                    guard let choice = Self.button(parts[1], in: controller.view) else {
                        problem = "choice \(parts[1]) not shown"
                        break
                    }
                    choice.sendActions(for: .touchUpInside)
                } else if step.hasPrefix("multi:") || step.hasPrefix("flick:") {
                    // multi:<id>=<n>: n taps at once at the key's place (the layer may change in between);
                    // flick:<id>=<direction>: the key's flick in that direction, chosen as the release would.
                    let parts = step.split(separator: ":", maxSplits: 1)[1].split(separator: "=").map(String.init)
                    guard parts.count == 2, let key = Self.button(parts[0], in: controller.view) else {
                        problem = "key \(step) not found"
                        break
                    }
                    if step.hasPrefix("multi:") {
                        let centre = key.convert(CGPoint(x: key.bounds.midX, y: key.bounds.midY), to: controller.view)
                        for _ in 0..<(Int(parts[1]) ?? 0) {
                            guard let at = Self.button(containing: centre, in: controller.view) else {
                                problem = "no key at \(parts[0])"
                                break
                            }
                            at.sendActions(for: .touchUpInside)
                            // A turn of the run loop between taps, as between real touches (well inside 400 ms).
                            RunLoop.current.run(until: Date().addingTimeInterval(0.03))
                        }
                    } else {
                        // Released 0.8 key heights from the key's centre, outside the key sideways (as the UI test drags).
                        guard let b = key as? KeyButton, let v = Self.flickVector(parts[1]) else {
                            problem = "bad step \(step)"
                            break
                        }
                        let start = b.convert(CGPoint(x: b.bounds.midX, y: b.bounds.midY), to: controller.view)
                        let d = b.bounds.height * 0.8
                        controller.endTouch(on: b, from: start, to: CGPoint(x: start.x + v.dx * d, y: start.y + v.dy * d))
                    }
                    if problem != nil { break }
                } else {
                    guard let key = Self.button(step, in: controller.view) else {
                        problem = "key \(step) not found"
                        break
                    }
                    key.sendActions(for: .touchUpInside)
                }
                RunLoop.current.run(until: Date().addingTimeInterval(0.45))
            }
            let got = controller.fake.text
            let pass = problem == nil && got == item.expected
            var detail = "got \(CheckCases.codePoints(got)), want \(CheckCases.codePoints(item.expected))"
            if let problem {
                detail = problem + "; " + detail
            }
            CheckCases.report(pass, "unit-weaker:\(item.name)", detail)
            XCTAssertTrue(pass, "\(item.name): \(detail)")
        }
    }

    // A unit vector (y down) for a flick direction.
    private static func flickVector(_ dir: String) -> CGVector? {
        let names = ["e", "ne", "n", "nw", "w", "sw", "s", "se"]
        guard let i = names.firstIndex(of: dir) else { return nil }
        let a = Double(i) * Double.pi / 4
        return CGVector(dx: cos(a), dy: -sin(a))
    }

    private static func button(_ id: String, in view: UIView) -> UIButton? {
        if let button = view as? UIButton, button.accessibilityIdentifier == id, !button.isHidden {
            return button
        }
        for sub in view.subviews {
            if let found = button(id, in: sub) {
                return found
            }
        }
        return nil
    }

    // The key button whose frame holds point p (in the controller view's coordinates).
    private static func button(containing p: CGPoint, in view: UIView) -> KeyButton? {
        for sub in view.subviews {
            if let b = sub as? KeyButton, !b.isHidden, b.frame.contains(p) {
                return b
            }
        }
        return nil
    }
}
