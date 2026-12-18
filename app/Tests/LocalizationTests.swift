import Foundation
import XCTest

@testable import SleepyCleaner

/// The helper never sends words, only rule codes. These tests make sure every
/// code and every interface string exists in both shipped languages.
final class LocalizationTests: XCTestCase {
    private let ruleIDs = [
        "app-caches",
        "xcode-derived-data",
        "xcode-archives",
        "xcode-device-support",
        "xcode-simulator-caches",
        "xcode-simulators",
        "npm-cache",
        "pnpm-store",
        "cargo-cache",
        "gradle-cache",
        "maven-repo",
        "user-logs",
        "browser-cache",
        "safari-container-cache",
        "trash",
        "large-file",
    ]

    private let errorCodes = [
        "helper_unavailable",
        "helper_exited",
        "protocol_version",
        "scan_failed",
        "unknown",
    ]

    func testRussianAndEnglishDefineTheSameKeys() throws {
        let ru = try strings(localization: "ru")
        let en = try strings(localization: "en")
        XCTAssertFalse(ru.isEmpty)
        XCTAssertFalse(en.isEmpty)
        XCTAssertEqual(Set(ru.keys), Set(en.keys), "ru and en must define the same keys")
        for (key, value) in ru {
            XCTAssertFalse(value.isEmpty, "ru value is empty for \(key)")
        }
        for (key, value) in en {
            XCTAssertFalse(value.isEmpty, "en value is empty for \(key)")
        }
    }

    func testEveryRuleHasTitleAndExplanation() throws {
        let ru = try strings(localization: "ru")
        let en = try strings(localization: "en")
        for language in [ru, en] {
            for ruleID in ruleIDs {
                let title = language["rule.\(ruleID).title"]
                let explanation = language["rule.\(ruleID).explanation"]
                XCTAssertNotNil(title, "missing title for rule \(ruleID)")
                XCTAssertNotNil(explanation, "missing explanation for rule \(ruleID)")
                XCTAssertFalse((title ?? "").isEmpty, "empty title for rule \(ruleID)")
                XCTAssertFalse((explanation ?? "").isEmpty, "empty explanation for rule \(ruleID)")
            }
        }
    }

    func testNoLocalizedRuleKeysOutsideTheKnownCatalog() throws {
        let ru = try strings(localization: "ru")
        let known = Set(ruleIDs)
        for key in ru.keys where key.hasPrefix("rule.") {
            let parts = key.split(separator: ".")
            XCTAssertEqual(parts.count, 3, "unexpected rule key \(key)")
            XCTAssertTrue(known.contains(String(parts[1])), "unknown rule in localization: \(key)")
        }
    }

    func testEveryErrorCodeIsLocalized() throws {
        for localization in ["ru", "en"] {
            let table = try strings(localization: localization)
            for code in errorCodes {
                XCTAssertNotNil(table["error.\(code).title"], "missing title for error \(code)")
                XCTAssertNotNil(table["error.\(code).text"], "missing text for error \(code)")
            }
        }
    }

    func testRiskCategoriesAndInterfaceKeysExist() throws {
        for localization in ["ru", "en"] {
            let table = try strings(localization: localization)
            for risk in Risk.allCases {
                XCTAssertNotNil(table["risk.\(risk.rawValue).title"])
                XCTAssertNotNil(table["risk.\(risk.rawValue).explanation"])
            }
            for category in Category.allCases {
                XCTAssertNotNil(table["category.\(category.rawValue)"])
            }
            for key in [
                "app.name", "idle.title", "idle.subtitle", "idle.cta", "scanning.title", "scanning.cancel",
                "results.sidebar.all", "results.canFree", "results.rescan", "results.reveal",
                "results.inaccessible.title", "results.inaccessible.open", "results.cancelled.title",
                "results.note.app_running", "results.findingsCount", "results.summaryLine", "results.omitted",
                "results.riskFilterLabel", "error.retry", "unit.seconds",
            ] {
                XCTAssertNotNil(table[key], "missing interface key \(key) in \(localization)")
            }
        }
    }

    func testRiskAndCategoryTitlesAreResolvedInCurrentLocale() {
        for risk in Risk.allCases {
            XCTAssertFalse(risk.title.isEmpty)
            XCTAssertFalse(risk.explanation.isEmpty)
            XCTAssertFalse(risk.title.hasPrefix("risk."))
        }
        for category in Category.allCases {
            XCTAssertFalse(category.title.isEmpty)
            XCTAssertFalse(category.title.hasPrefix("category."))
        }
        XCTAssertEqual(Risk.safe.emoji, "🟢")
        XCTAssertEqual(Risk.review.emoji, "🟡")
        XCTAssertEqual(Risk.dangerous.emoji, "🔴")
    }

    func testRuleCatalogFallsBackToItemNameForUnknownRules() {
        XCTAssertEqual(RuleCatalog.title(forRule: "future-rule", fallback: "Future"), "Future")
        let known = RuleCatalog.title(forRule: "xcode-derived-data", fallback: "ignored")
        XCTAssertNotEqual(known, "ignored")
        XCTAssertFalse(known.isEmpty)
        XCTAssertFalse(RuleCatalog.explanation(forRule: "xcode-derived-data").isEmpty)
        XCTAssertEqual(RuleCatalog.explanation(forRule: "future-rule"), "")
    }

    func testErrorPresentationMapsKnownAndUnknownCodes() {
        for code in errorCodes {
            let presentation = ErrorPresentation(code: code)
            XCTAssertFalse(presentation.title.isEmpty)
            XCTAssertFalse(presentation.message.isEmpty)
            XCTAssertFalse(presentation.title.hasPrefix("error."), "unlocalized title for \(code)")
        }
        let known = ErrorPresentation(code: "helper_unavailable")
        let unknown = ErrorPresentation(code: "totally_new_code")
        XCTAssertEqual(unknown, ErrorPresentation(code: "unknown"))
        XCTAssertNotEqual(known, unknown)
        XCTAssertFalse(unknown.title.contains("totally_new_code"))
        XCTAssertFalse(unknown.message.contains("totally_new_code"))
    }

    // MARK: - Helpers

    private func strings(localization: String) throws -> [String: String] {
        let bundle = Bundle.main
        let path =
            bundle.path(forResource: "Localizable", ofType: "strings", inDirectory: nil, forLocalization: localization)
            ?? bundle.path(forResource: "Localizable", ofType: "strings", inDirectory: "\(localization).lproj")
        let resolved = try XCTUnwrap(path, "\(localization).lproj/Localizable.strings is not bundled")
        let data = try Data(contentsOf: URL(fileURLWithPath: resolved))
        let plist = try PropertyListSerialization.propertyList(from: data, format: nil)
        let dictionary = try XCTUnwrap(plist as? [String: String])
        return dictionary
    }
}
