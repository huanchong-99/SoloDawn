import sys, re, os, stat
root = sys.argv[1] + "/.build/checkouts/PermissionFlow/Sources"
helper = '''
import Foundation
fileprivate func pfTrace(_ what: String) {
    FileHandle.standardError.write(Data("TRACE \\(Date().timeIntervalSince1970) \\(what)\\n".utf8))
}
'''
def patch(path, pairs):
    p = f"{root}/{path}"
    s = open(p).read()
    s = s.replace("#if os(macOS)\n", "#if os(macOS)\n" + helper, 1)
    for old, new in pairs:
        assert old in s, (path, old)
        s = s.replace(old, new, 1)
    os.chmod(p, os.stat(p).st_mode | stat.S_IWUSR)
    open(p, "w").write(s)
patch("PermissionFlow/PermissionFlowController.swift", [
    ("        closeOtherActivePanelIfNeeded()\n\n        rememberPreviousFrontmostApplication()\n",
     "        closeOtherActivePanelIfNeeded()\n        pfTrace(\"pf remember begin\")\n        rememberPreviousFrontmostApplication()\n        pfTrace(\"pf remember end\")\n"),
    ("        SystemSettings.open(url: pane.settingsURL)\n\n        guard",
     "        SystemSettings.open(url: pane.settingsURL)\n        pfTrace(\"pf SystemSettings.open returned\")\n\n        guard"),
    ("        tracker.startTracking(promptIfNeeded: configuration.promptForAccessibilityTrust)\n        showPanel()\n",
     "        tracker.startTracking(promptIfNeeded: configuration.promptForAccessibilityTrust)\n        pfTrace(\"pf startTracking returned\")\n        showPanel()\n        pfTrace(\"pf showPanel returned\")\n"),
    ("        if panel == nil {\n            panel = FloatingDropPanel(controller: self)\n        }\n",
     "        if panel == nil {\n            panel = FloatingDropPanel(controller: self)\n        }\n        pfTrace(\"pf panel made\")\n"),
    ("        panel.rebuildContent()\n        panel.showWaiting(anchoredAt: pendingLaunchSourceFrame)\n",
     "        panel.rebuildContent()\n        pfTrace(\"pf rebuildContent returned\")\n        panel.showWaiting(anchoredAt: pendingLaunchSourceFrame)\n"),
])
patch("SystemSettingsKit/SettingsNavigator.swift", [
    ("        let didOpen = NSWorkspace.shared.open(url)\n        activateSettings()\n",
     "        pfTrace(\"pf openApplication returned\")\n        let didOpen = NSWorkspace.shared.open(url)\n        pfTrace(\"pf NSWorkspace.open returned \\(didOpen)\")\n        activateSettings()\n        pfTrace(\"pf activateSettings returned\")\n"),
])
patch("PermissionFlow/Tracking/SettingsWindowTracker.swift", [
    ("        hasActiveTrackingTarget = true\n",
     "        pfTrace(\"pf attach found settings\")\n        hasActiveTrackingTarget = true\n"),
    ("        updateFrameFromWindowServer(for: app.processIdentifier)\n        guard AXIsProcessTrusted() else { return }\n",
     "        updateFrameFromWindowServer(for: app.processIdentifier)\n        pfTrace(\"pf windowServer frame done\")\n        guard AXIsProcessTrusted() else { return }\n"),
    ("        guard let window = mainWindow(for: appElement) else { return }\n",
     "        pfTrace(\"pf app observer done\")\n        guard let window = mainWindow(for: appElement) else { pfTrace(\"pf no main window\"); return }\n        pfTrace(\"pf main window found\")\n"),
])
print("patched")
