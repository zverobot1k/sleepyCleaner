import AppKit
import Foundation

/// Resolves human-readable app names and icons for findings that belong to a
/// bundle identifier. Results are cached because the results list asks for the
/// same app once per finding.
@MainActor
enum AppDirectory {
    private static var nameCache: [String: String] = [:]
    private static var iconCache: [String: NSImage] = [:]

    static func appURL(for bundleID: String) -> URL? {
        NSWorkspace.shared.urlForApplication(withBundleIdentifier: bundleID)
    }

    static func displayName(for bundleID: String) -> String? {
        if let cached = nameCache[bundleID] {
            return cached
        }
        guard let name = resolveName(for: bundleID) else {
            return nil
        }
        nameCache[bundleID] = name
        return name
    }

    static func icon(for bundleID: String) -> NSImage? {
        if let cached = iconCache[bundleID] {
            return cached
        }
        guard let url = appURL(for: bundleID) else {
            return nil
        }
        let icon = NSWorkspace.shared.icon(forFile: url.path)
        iconCache[bundleID] = icon
        return icon
    }

    private static func resolveName(for bundleID: String) -> String? {
        guard let url = appURL(for: bundleID) else {
            return nil
        }
        if let bundle = Bundle(url: url) {
            let candidates: [String?] = [
                bundle.localizedInfoDictionary?["CFBundleDisplayName"] as? String,
                bundle.localizedInfoDictionary?["CFBundleName"] as? String,
                bundle.infoDictionary?["CFBundleDisplayName"] as? String,
                bundle.infoDictionary?["CFBundleName"] as? String,
            ]
            if let name = candidates.compactMap({ $0 }).first(where: { !$0.isEmpty }) {
                return name
            }
        }
        let fileName = FileManager.default.displayName(atPath: url.path)
        return fileName.hasSuffix(".app") ? String(fileName.dropLast(4)) : fileName
    }
}

/// The only filesystem actions the app performs: reveal a finding in Finder
/// and open the Full Disk Access pane. There is deliberately no delete call.
@MainActor
enum SystemActions {
    static func revealInFinder(path: String) {
        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
    }

    static func openFullDiskAccessSettings() {
        guard let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles") else {
            return
        }
        NSWorkspace.shared.open(url)
    }
}

/// Display text for findings, combining core rule codes with app metadata.
@MainActor
enum ItemPresentation {
    /// Primary line of a finding row.
    static func title(for item: ScanItem) -> String {
        switch item.ruleID {
        case "app-caches":
            return AppDirectory.displayName(for: item.name) ?? item.name
        case "browser-cache":
            if let bundleID = item.bundleID, let browser = AppDirectory.displayName(for: bundleID) {
                return "\(browser) · \(item.name)"
            }
            return item.name
        case "safari-container-cache":
            return AppDirectory.displayName(for: item.bundleID ?? "com.apple.Safari")
                ?? RuleCatalog.title(forRule: item.ruleID, fallback: item.name)
        case "large-file":
            return item.name
        default:
            return RuleCatalog.title(forRule: item.ruleID, fallback: item.name)
        }
    }

    /// Secondary line: the localized rule name where the title is an app or
    /// file name, plus the abbreviated path.
    static func subtitle(for item: ScanItem) -> String {
        let path = PathDisplay.abbreviated(item.path)
        switch item.ruleID {
        case "app-caches", "browser-cache", "large-file":
            let rule = RuleCatalog.title(forRule: item.ruleID, fallback: item.name)
            return "\(rule) · \(path)"
        default:
            return path
        }
    }
}

/// Shortens paths under the home directory with a tilde.
enum PathDisplay {
    static func abbreviated(_ path: String, home: String = NSHomeDirectory()) -> String {
        if path == home {
            return "~"
        }
        let prefix = home.hasSuffix("/") ? home : home + "/"
        if path.hasPrefix(prefix) {
            return "~/" + path.dropFirst(prefix.count)
        }
        return path
    }
}

/// Human-readable sizes and dates for the interface.
enum DisplayFormat {
    static func bytes(_ bytes: Int64) -> String {
        bytes.formatted(.byteCount(style: .file))
    }

    static func date(unixSeconds: Int64) -> String {
        let date = Date(timeIntervalSince1970: TimeInterval(unixSeconds))
        return date.formatted(date: .abbreviated, time: .omitted)
    }

    static func duration(seconds: Double) -> String {
        let style = FloatingPointFormatStyle<Double>.number.precision(.fractionLength(seconds < 10 ? 1 : 0))
        return "\(seconds.formatted(style)) \(L10n.string("unit.seconds"))"
    }
}
