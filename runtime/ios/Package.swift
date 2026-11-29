// swift-tools-version:5.9
// The runtime's engine as a Swift package, so that its plain-type tests run anywhere Swift runs (Linux: docs/ios.md). The
// keyboard extension compiles the same Engine/ sources directly (compile -target ios copies them to Keyboard/Engine/).
import PackageDescription

let package = Package(
    name: "YakbdEngine",
    products: [.library(name: "YakbdEngine", targets: ["YakbdEngine"])],
    targets: [
        .target(name: "YakbdEngine", path: "Engine"),
        .testTarget(name: "EngineTests", dependencies: ["YakbdEngine"], path: "Tests/EngineTests",
                    resources: [.copy("Fixtures")]),
    ]
)
