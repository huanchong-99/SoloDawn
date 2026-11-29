import AppKit
import ApplicationServices
import Foundation
import PermissionFlow

func trace(_ what: String) {
    FileHandle.standardError.write(Data("TRACE \(Date().timeIntervalSince1970) \(what)\n".utf8))
}
trace("main")

if HelperArguments.shouldVerifyResources(arguments: CommandLine.arguments) {
    if let problem = HelperArguments.verifyPackagedResources() {
        FileHandle.standardError.write(Data((problem + "\n").utf8))
        Foundation.exit(1)
    }
    Foundation.exit(0)
}

@MainActor
final class HelperAppDelegate: NSObject, NSApplicationDelegate {
    private let locale: String
    private var controller: PermissionFlowController?

    init(locale: String) {
        self.locale = locale
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        trace("didFinishLaunching")
        let controller = PermissionFlow.makeController(
            configuration: .init(
                requiredAppURLs: [Bundle.main.bundleURL],
                localeIdentifier: locale
            )
        )
        self.controller = controller
        trace("controller made")

        // Defer exit to the next main-queue turn so closePanel(returnToPreviousApp: true)
        // finishes reactivatePreviousFrontmostApplication() after panel.close() posts willClose.
        _ = NotificationCenter.default.addObserver(
            forName: NSWindow.willCloseNotification,
            object: nil,
            queue: .main
        ) { note in
            guard note.object is NSPanel else { return }
            trace("panel willClose")
            DispatchQueue.main.async {
                Foundation.exit(0)
            }
        }

        let url = PermissionFlowPane.fullDiskAccess.settingsURL
        trace("NSWorkspace.open begin")
        let opened = NSWorkspace.shared.open(url)
        trace("NSWorkspace.open end \(opened)")
        trace("AXIsProcessTrusted \(AXIsProcessTrusted())")
        var found: NSRunningApplication?
        for _ in 0..<100 {
            found = NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.systempreferences").first
            if found != nil { break }
            Thread.sleep(forTimeInterval: 0.05)
        }
        if let app = found {
            trace("settings pid \(app.processIdentifier) finishedLaunching \(app.isFinishedLaunching)")
            let el = AXUIElementCreateApplication(app.processIdentifier)
            for key in [kAXMainWindowAttribute, kAXFocusedWindowAttribute, kAXWindowsAttribute] {
                var value: CFTypeRef?
                let r = AXUIElementCopyAttributeValue(el, key as CFString, &value)
                trace("AX \(key) -> \(r.rawValue)")
            }
        } else {
            trace("settings not running yet")
        }
        let pointer = NSEvent.mouseLocation
        trace("authorize begin")
        controller.authorize(
            pane: .fullDiskAccess,
            sourceFrameInScreen: CGRect(x: pointer.x, y: pointer.y, width: 1, height: 1)
        )

        trace("authorize end")
        Thread.detachNewThread { [weak self] in
            let gotLine = readLine(strippingNewline: false) != nil
            trace("line read \(gotLine)")
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    trace("main got line")
                    if gotLine {
                        self?.controller?.closePanel(returnToPreviousApp: true)
                    }
                    trace("closePanel returned")
                }
                DispatchQueue.main.async {
                    trace("exit")
                    Foundation.exit(0)
                }
            }
        }
    }
}

let locale = HelperArguments.localeIdentifier(arguments: CommandLine.arguments)
let app = NSApplication.shared
let delegate = HelperAppDelegate(locale: locale)
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()
