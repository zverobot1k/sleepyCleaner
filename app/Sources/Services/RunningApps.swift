import AppKit

/// Thin AppKit bridge, kept separate so `AppModel` stays free of AppKit details.
@MainActor
enum NSWorkspaceBridge {
    /// Bundle identifiers of all apps running right now, including accessory apps.
    static func runningBundleIDs() -> [String] {
        NSWorkspace.shared.runningApplications.compactMap(\.bundleIdentifier)
    }
}
