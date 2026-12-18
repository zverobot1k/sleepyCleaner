import Foundation

/// Looks up localized strings. The helper sends rule codes; the app maps each
/// code to localized text through these helpers.
enum L10n {
    /// Returns the localized string for key, or key itself when it is missing.
    static func string(_ key: String) -> String {
        Bundle.main.localizedString(forKey: key, value: nil, table: nil)
    }

    /// Returns the localized string for key, or fallback when it is missing.
    static func string(_ key: String, fallback: String) -> String {
        let value = Bundle.main.localizedString(forKey: key, value: nil, table: nil)
        return value == key ? fallback : value
    }

    /// Formats a localized template with the current locale.
    static func format(_ key: String, _ arguments: CVarArg...) -> String {
        String(format: string(key), locale: Locale.current, arguments: arguments)
    }
}

extension Risk {
    var title: String { L10n.string("risk.\(rawValue).title") }
    var explanation: String { L10n.string("risk.\(rawValue).explanation") }

    /// Coloured circle shown next to the risk title.
    var emoji: String {
        switch self {
        case .safe: "🟢"
        case .review: "🟡"
        case .dangerous: "🔴"
        }
    }
}

extension Category {
    var title: String { L10n.string("category.\(rawValue)") }
}

/// Localized titles and explanations of core rules, keyed by rule identifier.
enum RuleCatalog {
    static func title(forRule ruleID: String, fallback: String) -> String {
        L10n.string("rule.\(ruleID).title", fallback: fallback)
    }

    static func title(for item: ScanItem) -> String {
        title(forRule: item.ruleID, fallback: item.name)
    }

    static func explanation(forRule ruleID: String) -> String {
        L10n.string("rule.\(ruleID).explanation", fallback: "")
    }
}

/// User-facing text for a failed scan. Unknown error codes fall back to a
/// generic message instead of showing raw helper diagnostics.
struct ErrorPresentation: Equatable, Sendable {
    let title: String
    let message: String

    init(code: String) {
        let knownCodes: Set<String> = [
            "helper_unavailable", "helper_exited", "protocol_version", "scan_failed",
        ]
        let key = knownCodes.contains(code) ? code : "unknown"
        title = L10n.string("error.\(key).title")
        message = L10n.string("error.\(key).text")
    }
}
