import UIKit

// A stub of the YAKBD iOS runtime for the public check's target mode (README.md): it reads the touch runtime file
// and places one button per placement of the first set (placement id = accessibility identifier). Text inputs are
// inserted, the backspace action deletes, layer keys switch layers, the next-keyboard key follows
// needsInputModeSwitchKey. No dead keys, transforms, long presses or multi-taps: only enough to prove the
// project yakbd writes builds, installs, is enabled and receives taps.
class KeyboardViewController: UIInputViewController {
    private var keys: [String: [String: Any]] = [:]
    private var layers: [[String: Any]] = []
    private var layer = "base"
    private var shown: [UIButton] = []
    private var drawnSize = CGSize.zero

    override func viewDidLoad() {
        super.viewDidLoad()
        let h = view.heightAnchor.constraint(equalToConstant: 216)
        h.priority = UILayoutPriority(999)
        h.isActive = true
        if let url = Bundle(for: KeyboardViewController.self).url(forResource: "layout", withExtension: "json"),
           let data = try? Data(contentsOf: url),
           let root = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
           (root["touchRuntime"] as? Int) == 1,
           let k = root["keys"] as? [String: [String: Any]],
           let sets = root["sets"] as? [[String: Any]],
           let first = sets.first?["layers"] as? [[String: Any]] {
            keys = k
            layers = first
        }
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        if view.bounds.size != drawnSize {
            drawnSize = view.bounds.size
            draw()
        }
    }

    private func draw() {
        shown.forEach { $0.removeFromSuperview() }
        shown = []
        guard let current = layers.first(where: { ($0["id"] as? String) == layer }),
              let rows = current["rows"] as? [[String: Any]] else { return }
        let size = view.bounds.size
        for row in rows {
            let y = (row["y"] as? Double ?? 0) * Double(size.height)
            let rh = (row["h"] as? Double ?? 0) * Double(size.height)
            for p in row["keys"] as? [[String: Any]] ?? [] {
                guard let id = p["id"] as? String, let keyID = p["key"] as? String else { continue }
                let key = keys[keyID] ?? [:]
                let isNext = (key["function"] as? String) == "nextKeyboard"
                if isNext && !needsInputModeSwitchKey { continue }
                let x = (p["x"] as? Double ?? 0) * Double(size.width)
                let w = (p["w"] as? Double ?? 0) * Double(size.width)
                let b = UIButton(type: .system)
                b.frame = CGRect(x: x + 2, y: y + 3, width: max(w - 4, 1), height: max(rh - 6, 1))
                b.setTitle(key["label"] as? String ?? (key["function"] as? String ?? ""), for: .normal)
                b.backgroundColor = .secondarySystemBackground
                b.accessibilityIdentifier = id
                b.accessibilityValue = keyID
                if isNext {
                    b.addTarget(self, action: #selector(handleInputModeList(from:with:)), for: .allTouchEvents)
                } else {
                    b.addTarget(self, action: #selector(tapped(_:)), for: .touchUpInside)
                }
                view.addSubview(b)
                shown.append(b)
            }
        }
    }

    @objc private func tapped(_ sender: UIButton) {
        guard let keyID = sender.accessibilityValue, let key = keys[keyID] else { return }
        if let input = key["input"] as? [String: String] {
            if let text = input["text"] {
                textDocumentProxy.insertText(text)
            } else if input["action"] == "backspace" {
                textDocumentProxy.deleteBackward()
            } else if input["action"] == "enter" {
                textDocumentProxy.insertText("\n")
            }
        }
        if let next = key["layer"] as? String {
            layer = next
            draw()
        }
    }
}
