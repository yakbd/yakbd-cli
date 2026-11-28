import UIKit
import XCTest

// The stub's hosted test: loads the keyboard with a fake proxy and taps the steps of each case (text keys only).
final class StubProxy: NSObject, UITextDocumentProxy {
    var text = ""
    var documentContextBeforeInput: String? { text }
    var documentContextAfterInput: String? { "" }
    var selectedText: String? { nil }
    var documentInputMode: UITextInputMode? { nil }
    var documentIdentifier: UUID = UUID()
    var hasText: Bool { !text.isEmpty }
    func adjustTextPosition(byCharacterOffset offset: Int) {}
    func setMarkedText(_ markedText: String, selectedRange: NSRange) {}
    func unmarkText() {}
    func insertText(_ newText: String) { text += newText }
    func deleteBackward() { if !text.isEmpty { text.removeLast() } }
}

final class StubController: KeyboardViewController {
    let fake = StubProxy()
    override var textDocumentProxy: UITextDocumentProxy { fake }
}

final class StubHostedTests: XCTestCase {
    @MainActor
    func testCases() throws {
        for item in try CheckCases.load(from: Bundle(for: StubHostedTests.self)) {
            let c = StubController()
            c.loadViewIfNeeded()
            c.view.frame = CGRect(x: 0, y: 0, width: 390, height: 216)
            c.view.layoutIfNeeded()
            var problem: String?
            for step in item.steps {
                guard let b = c.view.subviews.compactMap({ $0 as? UIButton }).first(where: { $0.accessibilityIdentifier == step }) else {
                    problem = "key \(step) not found"
                    break
                }
                b.sendActions(for: .touchUpInside)
            }
            let pass = problem == nil && c.fake.text == item.expected
            CheckCases.report(pass, "unit-weaker:\(item.name)", (problem ?? "") + " got \(CheckCases.codePoints(c.fake.text))")
        }
    }
}
