import UIKit

// The keyboard extension: draws the keys of the touch runtime file (layout.json, a resource of the extension) at
// the places the file gives, one button per placement with the placement id as its accessibility identifier, and
// hands presses to the engine, which writes through the text document proxy.
class KeyboardViewController: UIInputViewController {
    private(set) var engine: KeyboardEngine?
    private var buttons: [KeyButton] = []
    private var popup: [KeyButton] = []
    private var popupShield: UIControl?
    private var heightConstraint: NSLayoutConstraint?
    private var lastSize = CGSize.zero
    private var lastLandscape = false
    private var lastHidden = false
    private var holdStart: CGPoint?
    private var proxySink: ProxySink!

    override func viewDidLoad() {
        super.viewDidLoad()
        proxySink = ProxySink(self)
        let height = view.heightAnchor.constraint(equalToConstant: keyboardHeight())
        height.priority = UILayoutPriority(999)
        height.isActive = true
        heightConstraint = height

        guard let url = Bundle(for: KeyboardViewController.self).url(forResource: "layout", withExtension: "json"),
              let data = try? Data(contentsOf: url) else {
            showProblem("layout.json missing")
            return
        }
        do {
            engine = KeyboardEngine(file: try TouchFile.load(data))
        } catch {
            showProblem("\(error)")
        }
    }

    private func showProblem(_ text: String) {
        let label = UILabel()
        label.text = text
        label.numberOfLines = 0
        label.accessibilityIdentifier = "yakbd-problem"
        label.frame = view.bounds.insetBy(dx: 8, dy: 8)
        label.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(label)
    }

    private var isLandscape: Bool {
        let screen = UIScreen.main.bounds
        return screen.width > screen.height
    }

    // The platform's usual keyboard heights (the file leaves the height to the runtime).
    private func keyboardHeight() -> CGFloat {
        let pad = traitCollection.userInterfaceIdiom == .pad
        if isLandscape {
            return pad ? 352 : 162
        }
        return pad ? 264 : 216
    }

    override func viewWillLayoutSubviews() {
        super.viewWillLayoutSubviews()
        heightConstraint?.constant = keyboardHeight()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        guard let engine else { return }
        // Rebuilt whenever the size changes: an early layout pass can have the screen's height, before the keyboard's.
        let size = view.bounds.size
        let width = size.width
        guard width > 0, size.height > 0 else { return }
        let landscape = isLandscape
        let hidden = !needsInputModeSwitchKey
        let changedSet = engine.chooseSet(widthPoints: Double(width), landscape: landscape)
        if changedSet || buttons.isEmpty || size != lastSize || landscape != lastLandscape || hidden != lastHidden {
            lastSize = size
            lastLandscape = landscape
            lastHidden = hidden
            rebuild()
        }
    }

    override func textDidChange(_ textInput: UITextInput?) {
        super.textDidChange(textInput)
        for b in buttons where engine?.file.keys[b.keyID]?.function == "enter" {
            b.setTitle(label(for: b.keyID), for: .normal)
        }
    }

    // Draws the current layer again.
    func rebuild() {
        hidePopup()
        buttons.forEach { $0.removeFromSuperview() }
        buttons = []
        guard let engine else { return }
        let bounds = view.bounds
        let placed = Geometry.place(engine.currentLayer, keys: engine.file.keys, width: Double(bounds.width),
                                    height: Double(bounds.height), hideNextKeyboard: !needsInputModeSwitchKey)
        for p in placed {
            guard let key = engine.file.keys[p.key] else { continue }
            let b = KeyButton(placementID: p.id, keyID: p.key)
            b.frame = CGRect(x: p.box.x, y: p.box.y, width: p.box.w, height: p.box.h).insetBy(dx: 3, dy: 4)
            style(b, key: key, keyID: p.key)
            if key.function == "nextKeyboard" {
                b.addTarget(self, action: #selector(handleInputModeList(from:with:)), for: .allTouchEvents)
            } else {
                // A flick may end outside the button: its end is read on both kinds of release.
                b.addTarget(self, action: #selector(keyUp(_:event:)), for: [.touchUpInside, .touchUpOutside])
                b.addTarget(self, action: #selector(keyDown(_:event:)), for: .touchDown)
                b.addTarget(self, action: #selector(keyCancelled(_:event:)), for: .touchCancel)
                if let lp = key.longPress, !lp.isEmpty {
                    let hold = UILongPressGestureRecognizer(target: self, action: #selector(keyHeld(_:)))
                    hold.minimumPressDuration = 0.5
                    hold.cancelsTouchesInView = true
                    b.addGestureRecognizer(hold)
                }
            }
            view.addSubview(b)
            buttons.append(b)
        }
    }

    private func label(for keyID: String) -> String {
        guard let engine, let key = engine.file.keys[keyID] else { return "" }
        if let l = key.label { return l }
        switch key.function {
        case "shift": return "⇧"
        case "capsLock": return "⇪"
        case "backspace": return "⌫"
        case "tab": return "⇥"
        case "escape": return "esc"
        case "nextKeyboard": return "🌐"
        case "space": return engine.file.layout.name
        case "enter":
            let labels = engine.file.ui.returnKeyLabels
            return labels[returnAction()] ?? labels["default"] ?? "⏎"
        default: return ""
        }
    }

    private func returnAction() -> String {
        switch textDocumentProxy.returnKeyType ?? .default {
        case .go: return "go"
        case .google: return "google"
        case .join: return "join"
        case .next: return "next"
        case .route: return "route"
        case .search: return "search"
        case .send: return "send"
        case .yahoo: return "yahoo"
        case .done: return "done"
        case .emergencyCall: return "emergencyCall"
        case .continue: return "continue"
        default: return "default"
        }
    }

    private func style(_ b: KeyButton, key: TouchFile.Key, keyID: String) {
        let title = label(for: keyID)
        b.setTitle(title, for: .normal)
        b.setTitleColor(.label, for: .normal)
        let small = key.function == "space" || title.count > 3
        b.titleLabel?.font = .systemFont(ofSize: small ? 15 : 22)
        b.titleLabel?.adjustsFontSizeToFitWidth = true
        b.titleLabel?.minimumScaleFactor = 0.5
        b.backgroundColor = key.function == nil && key.layer == nil ? UIColor.systemBackground : UIColor.systemGray4
        b.layer.cornerRadius = 5
        b.accessibilityIdentifier = b.placementID
        b.accessibilityLabel = title.isEmpty ? keyID : title
        if let hint = key.hint {
            let h = UILabel()
            h.text = hint
            h.font = .systemFont(ofSize: 10)
            h.textColor = .secondaryLabel
            h.isAccessibilityElement = false
            h.sizeToFit()
            h.frame.origin = CGPoint(x: b.bounds.width - h.frame.width - 3, y: 1)
            h.autoresizingMask = [.flexibleLeftMargin]
            b.addSubview(h)
        }
    }

    @objc private func keyDown(_ sender: KeyButton, event: UIEvent?) {
        sender.touchStart = event?.allTouches?.first?.location(in: view)
    }

    private func touch(of sender: KeyButton, _ event: UIEvent?) -> UITouch? {
        event?.touches(for: sender)?.first ?? event?.allTouches?.first
    }

    @objc private func keyUp(_ sender: KeyButton, event: UIEvent?) {
        let end = touch(of: sender, event)?.location(in: view)
        let start = sender.touchStart ?? end ?? .zero
        sender.touchStart = nil
        endTouch(on: sender, from: start, to: end ?? start)
    }

    @objc private func keyCancelled(_ sender: KeyButton, event: UIEvent?) {
        sender.touchStart = nil
        NSLog("Yakbd touch cancelled")
    }

    // The end of a touch that began on key b at start and ended at end (the view's coordinates), inside the key
    // or not: the engine decides between its flick and a tap.
    func endTouch(on b: KeyButton, from start: CGPoint, to end: CGPoint) {
        guard let engine else { return }
        // Only where a release ended, never which key (a keyboard must not log what is typed).
        if !b.frame.contains(end) {
            NSLog("Yakbd release outside the key: dx=%.1f dy=%.1f h=%.1f", Double(end.x - start.x), Double(end.y - start.y),
                  Double(b.bounds.height))
        }
        let layer = engine.layerID
        engine.release(placement: b.placementID, start: (Double(start.x), Double(start.y)),
                       end: (Double(end.x), Double(end.y)), keyHeight: Double(b.bounds.height),
                       at: ProcessInfo.processInfo.systemUptime, proxySink)
        if engine.layerID != layer { rebuild() }
    }

    // A key chosen by a long press or a flick.
    func press(choice keyID: String) {
        guard let engine else { return }
        hidePopup()
        let layer = engine.layerID
        engine.choose(key: keyID, proxySink)
        if engine.layerID != layer { rebuild() }
    }

    @objc private func keyHeld(_ recognizer: UILongPressGestureRecognizer) {
        guard let b = recognizer.view as? KeyButton else { return }
        switch recognizer.state {
        case .began:
            holdStart = recognizer.location(in: view)
            showPopup(for: b)
        case .changed:
            let at = recognizer.location(in: view)
            for c in popup { c.isHighlighted = c.frame.contains(at) }
        case .ended:
            // Releasing on a choice after moving to it presses it; otherwise the popup stays open for a tap, and a tap outside it
            // closes it without pressing anything.
            let at = recognizer.location(in: view)
            let moved = holdStart.map { hypot(at.x - $0.x, at.y - $0.y) > 4 } ?? false
            if moved, let c = popup.first(where: { $0.frame.contains(at) }) {
                press(choice: c.keyID)
            }
        default:
            break
        }
    }

    // Shows the long-press choices of the placement placementID; their buttons are "lp:<KeyId>".
    func showPopup(forPlacement placementID: String) {
        if let b = buttons.first(where: { $0.placementID == placementID }) {
            showPopup(for: b)
        }
    }

    private func showPopup(for b: KeyButton) {
        hidePopup()
        guard let engine, let choices = engine.file.keys[b.keyID]?.longPress, !choices.isEmpty else { return }
        let shield = UIControl(frame: view.bounds)
        shield.backgroundColor = UIColor.black.withAlphaComponent(0.05)
        shield.addTarget(self, action: #selector(shieldTapped), for: .touchUpInside)
        view.addSubview(shield)
        popupShield = shield
        let f = b.frame
        let cells = Geometry.popup(count: choices.count, columns: engine.file.ui.popupColumns,
                                   key: Box(x: Double(f.minX), y: Double(f.minY), w: Double(f.width), h: Double(f.height)),
                                   bounds: Box(x: 0, y: 0, w: Double(view.bounds.width), h: Double(view.bounds.height)))
        let preselected = engine.file.keys[b.keyID]?.longPressDefault
        for (i, id) in choices.enumerated() {
            let c = KeyButton(placementID: "lp:" + id, keyID: id)
            c.frame = CGRect(x: cells[i].x, y: cells[i].y, width: cells[i].w, height: cells[i].h).insetBy(dx: 2, dy: 2)
            if let key = engine.file.keys[id] { style(c, key: key, keyID: id) }
            c.backgroundColor = i == preselected ? UIColor.systemBlue.withAlphaComponent(0.3) : UIColor.tertiarySystemBackground
            c.addTarget(self, action: #selector(choiceTapped(_:)), for: .touchUpInside)
            view.addSubview(c)
            popup.append(c)
        }
    }

    @objc private func choiceTapped(_ sender: KeyButton) {
        press(choice: sender.keyID)
    }

    @objc private func shieldTapped() {
        hidePopup()
    }

    private func hidePopup() {
        popup.forEach { $0.removeFromSuperview() }
        popup = []
        popupShield?.removeFromSuperview()
        popupShield = nil
    }
}

// One key on screen.
final class KeyButton: UIButton {
    let placementID: String
    let keyID: String
    var touchStart: CGPoint?

    init(placementID: String, keyID: String) {
        self.placementID = placementID
        self.keyID = keyID
        super.init(frame: .zero)
    }

    required init?(coder: NSCoder) {
        fatalError("not used")
    }
}

// The engine's view of the text field: the controller's text document proxy (a test may replace it).
final class ProxySink: TextSink {
    private weak var controller: UIInputViewController?

    init(_ controller: UIInputViewController) {
        self.controller = controller
    }

    // The engine runs on the main thread (UIKit calls the controller there).
    var contextBefore: String? { MainActor.assumeIsolated { controller?.textDocumentProxy.documentContextBeforeInput } }
    func insert(_ text: String) { MainActor.assumeIsolated { controller?.textDocumentProxy.insertText(text) } }
    func deleteBackward() { MainActor.assumeIsolated { controller?.textDocumentProxy.deleteBackward() } }
    func nextKeyboard() { MainActor.assumeIsolated { controller?.advanceToNextInputMode() } }
}
