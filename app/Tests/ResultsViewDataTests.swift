import Foundation
import XCTest

@testable import SleepyCleaner

final class ResultsViewDataTests: XCTestCase {
    // MARK: - Fixtures

    private func makeItem(
        _ id: String,
        ruleID: String = "app-caches",
        group: SleepyCleaner.Category = .caches,
        name: String? = nil,
        path: String? = nil,
        bytes: Int64,
        files: Int64 = 1,
        risk: Risk = .safe,
        note: String? = nil,
        bundleID: String? = nil,
        modifiedUnix: Int64? = nil
    ) -> ScanItem {
        ScanItem(
            id: id,
            ruleID: ruleID,
            group: group,
            name: name ?? id,
            path: path ?? "/Users/tester/Library/Caches/\(id)",
            bytes: bytes,
            files: files,
            risk: risk,
            note: note,
            bundleID: bundleID,
            modifiedUnix: modifiedUnix
        )
    }

    private func makeSummary(
        durationMs: Int64 = 1500,
        filesScanned: Int64 = 500,
        itemsFound: Int = 4,
        bytesSafe: Int64 = 3000,
        bytesReview: Int64 = 2000,
        bytesDangerous: Int64 = 4000,
        cancelled: Bool = false,
        inaccessible: [InaccessibleLocation]? = nil,
        inaccessibleCount: Int? = nil,
        largeFilesOmitted: Int? = nil
    ) -> ScanSummary {
        ScanSummary(
            durationMs: durationMs,
            filesScanned: filesScanned,
            itemsFound: itemsFound,
            bytesSafe: bytesSafe,
            bytesReview: bytesReview,
            bytesDangerous: bytesDangerous,
            cancelled: cancelled,
            inaccessible: inaccessible,
            inaccessibleCount: inaccessibleCount,
            largeFilesOmitted: largeFilesOmitted
        )
    }

    private var sampleItems: [ScanItem] {
        [
            makeItem("z-cache", bytes: 2_000, files: 10, risk: .safe),
            makeItem(
                "xcode", ruleID: "xcode-derived-data", group: .developer, name: "DerivedData",
                bytes: 5_000, files: 50, risk: .safe
            ),
            makeItem(
                "chrome", ruleID: "browser-cache", group: .browsers, name: "Default",
                bytes: 4_000, files: 25, risk: .review, bundleID: "com.google.Chrome"
            ),
            makeItem(
                "movie", ruleID: "large-file", group: .largeFiles, name: "Movie.mov",
                path: "/Users/tester/Movies/Movie.mov", bytes: 9_000, files: 1, risk: .dangerous,
                modifiedUnix: 1_700_000_000
            ),
            makeItem("a-cache", bytes: 2_000, files: 2, risk: .safe),
            makeItem(
                "installer", ruleID: "large-file", group: .largeFiles, name: "Installer.dmg",
                path: "/Users/tester/Downloads/Installer.dmg", bytes: 3_000, files: 1, risk: .review,
                modifiedUnix: 1_700_000_000
            ),
        ]
    }

    // MARK: - Sorting & filtering

    func testItemsSortedByBytesThenNameThenID() {
        let items = [
            makeItem("b", name: "Beta", bytes: 100),
            makeItem("a", name: "Alpha", bytes: 100),
            makeItem("big", name: "Big", bytes: 500),
            makeItem("c", name: "Alpha", bytes: 100),
        ]
        let data = ResultsViewData(items: items)
        XCTAssertEqual(data.sortedItems.map(\.id), ["big", "a", "c", "b"])
    }

    func testFilterByCategoryAndRisk() {
        let data = ResultsViewData(items: sampleItems)
        XCTAssertEqual(
            data.items(filter: .all).map(\.id), ["movie", "xcode", "chrome", "installer", "a-cache", "z-cache"])
        XCTAssertEqual(data.items(filter: .category(.caches)).map(\.id), ["a-cache", "z-cache"])
        XCTAssertEqual(data.items(filter: .category(.largeFiles), risk: .review).map(\.id), ["installer"])
        XCTAssertTrue(data.items(filter: .category(.trash)).isEmpty)
        XCTAssertTrue(data.items(filter: .category(.developer), risk: .dangerous).isEmpty)
    }

    func testCategoriesFollowDisplayOrderAndSkipEmptyOnes() {
        let data = ResultsViewData(items: sampleItems)
        XCTAssertEqual(data.categories.map(\.category), [.caches, .developer, .browsers, .largeFiles])
        XCTAssertEqual(
            data.categories.map(\.category),
            data.categories.map(\.category).sorted {
                Category.displayOrder.firstIndex(of: $0) ?? 0 < Category.displayOrder.firstIndex(of: $1) ?? 0
            })
        let developer = data.categories.first { $0.category == .developer }
        XCTAssertEqual(developer?.items.map(\.id), ["xcode"])
        XCTAssertEqual(developer?.totalBytes, 5_000)
        XCTAssertEqual(developer?.totalFiles, 50)
        let large = data.categories.first { $0.category == .largeFiles }
        XCTAssertEqual(large?.items.map(\.id), ["movie", "installer"])
        XCTAssertEqual(large?.totalBytes, 12_000)
    }

    func testRiskBreakdownsScopeToSidebarSelection() {
        let data = ResultsViewData(items: sampleItems)

        let all = data.risks
        XCTAssertEqual(all.map(\.risk), [.safe, .review, .dangerous])
        XCTAssertEqual(all.map(\.count), [3, 2, 1])
        XCTAssertEqual(all.map(\.bytes), [9_000, 7_000, 9_000])

        let browsers = data.risks(filter: .category(.browsers))
        XCTAssertEqual(browsers.first { $0.risk == .review }?.count, 1)
        XCTAssertEqual(browsers.first { $0.risk == .review }?.bytes, 4_000)
        XCTAssertEqual(browsers.first { $0.risk == .safe }?.count, 0)

        let trash = data.risks(filter: .category(.trash))
        XCTAssertTrue(trash.allSatisfy { $0.count == 0 && $0.bytes == 0 })
    }

    func testTotals() {
        let data = ResultsViewData(items: sampleItems)
        XCTAssertEqual(data.itemCount, 6)
        XCTAssertEqual(data.totalBytes, 25_000)
        XCTAssertEqual(data.totalFiles, 89)
    }

    // MARK: - Summary

    func testSafeFreeableBytesPrefersSummaryAndFallsBackToItems() {
        let items = sampleItems
        let withoutSummary = ResultsViewData(items: items)
        XCTAssertEqual(withoutSummary.safeFreeableBytes, 9_000)

        let withSummary = ResultsViewData(items: items, summary: makeSummary(bytesSafe: 12_345))
        XCTAssertEqual(withSummary.safeFreeableBytes, 12_345)
    }

    func testSummaryDerivedValues() {
        let inaccessible = [
            InaccessibleLocation(ruleID: "user-logs", path: "/Users/tester/Library/Logs"),
            InaccessibleLocation(ruleID: "trash", path: "/Users/tester/.Trash"),
            InaccessibleLocation(
                ruleID: "safari-container-cache", path: "/Users/tester/Library/Containers/com.apple.Safari"),
            InaccessibleLocation(ruleID: "app-caches", path: "/Users/tester/Library/Caches/com.apple.Safari"),
        ]
        let summary = makeSummary(
            durationMs: 2_500,
            filesScanned: 777,
            cancelled: true,
            inaccessible: inaccessible,
            inaccessibleCount: 14,
            largeFilesOmitted: 7
        )
        let data = ResultsViewData(items: sampleItems, summary: summary)

        XCTAssertTrue(data.wasCancelled)
        XCTAssertEqual(data.filesScanned, 777)
        XCTAssertEqual(data.durationSeconds, 2.5)
        XCTAssertEqual(data.inaccessible.count, 4)
        XCTAssertEqual(data.inaccessibleCount, 14)
        XCTAssertEqual(data.inaccessiblePreview.count, 3)
        XCTAssertEqual(data.inaccessibleRemainder, 11)
        XCTAssertEqual(data.largeFilesOmitted, 7)
    }

    func testAccessibilityCountFallsBackToListLength() {
        let inaccessible = [
            InaccessibleLocation(ruleID: "trash", path: "/Users/tester/.Trash"),
            InaccessibleLocation(ruleID: "user-logs", path: "/Users/tester/Library/Logs"),
        ]
        let summary = makeSummary(inaccessible: inaccessible)
        let data = ResultsViewData(items: [], summary: summary)
        XCTAssertEqual(data.inaccessibleCount, 2)
        XCTAssertEqual(data.inaccessiblePreview.count, 2)
        XCTAssertEqual(data.inaccessibleRemainder, 0)
    }

    func testDefaultsWithoutSummary() {
        let data = ResultsViewData(items: sampleItems)
        XCTAssertNil(data.summary)
        XCTAssertFalse(data.wasCancelled)
        XCTAssertTrue(data.inaccessible.isEmpty)
        XCTAssertEqual(data.inaccessibleCount, 0)
        XCTAssertEqual(data.inaccessiblePreview.count, 0)
        XCTAssertEqual(data.inaccessibleRemainder, 0)
        XCTAssertEqual(data.largeFilesOmitted, 0)
        XCTAssertEqual(data.filesScanned, 89)
        XCTAssertNil(data.durationSeconds)
    }

    func testStateInitializerReadsItemsAndSummary() {
        var state = ScanState()
        state.apply(TestEvents.started())
        state.apply(TestEvents.item("one", risk: .safe, bytes: 100))
        state.apply(TestEvents.item("two", risk: .review, bytes: 200))
        state.apply(TestEvents.done(itemsFound: 2))

        let data = ResultsViewData(state: state)
        XCTAssertEqual(data.itemCount, 2)
        XCTAssertEqual(data.totalBytes, 300)
        XCTAssertEqual(data.safeFreeableBytes, 2048)
        XCTAssertEqual(data.summary?.filesScanned, 3)
        XCTAssertEqual(data.durationSeconds, 0.012)
    }

    // MARK: - Presentation helpers

    func testPathDisplayAbbreviatesHome() {
        let home = "/Users/tester"
        XCTAssertEqual(PathDisplay.abbreviated("/Users/tester/Library/Caches/Foo", home: home), "~/Library/Caches/Foo")
        XCTAssertEqual(PathDisplay.abbreviated("/Users/tester", home: home), "~")
        XCTAssertEqual(PathDisplay.abbreviated("/Applications/Safari.app", home: home), "/Applications/Safari.app")
        XCTAssertEqual(PathDisplay.abbreviated("/Users/tester2/file", home: home), "/Users/tester2/file")
        XCTAssertEqual(PathDisplay.abbreviated("/Users/tester/file", home: "/Users/tester/"), "~/file")
    }

    @MainActor
    func testItemPresentationUsesRuleCatalogAndAppNames() {
        let ruleItem = makeItem(
            "xcode", ruleID: "xcode-derived-data", group: .developer, name: "DerivedData",
            path: "/Users/tester/Library/Developer/Xcode/DerivedData", bytes: 10
        )
        XCTAssertEqual(
            ItemPresentation.title(for: ruleItem), RuleCatalog.title(forRule: "xcode-derived-data", fallback: "x"))
        XCTAssertEqual(
            ItemPresentation.subtitle(for: ruleItem),
            PathDisplay.abbreviated(ruleItem.path)
        )

        let fileItem = makeItem(
            "movie", ruleID: "large-file", group: .largeFiles, name: "Movie.mov",
            path: "/Users/tester/Movies/Movie.mov", bytes: 10, risk: .dangerous
        )
        XCTAssertEqual(ItemPresentation.title(for: fileItem), "Movie.mov")
        XCTAssertTrue(ItemPresentation.subtitle(for: fileItem).hasPrefix("Movie.mov") == false)
        XCTAssertTrue(ItemPresentation.subtitle(for: fileItem).hasSuffix(PathDisplay.abbreviated(fileItem.path)))

        let browserItem = makeItem(
            "chrome", ruleID: "browser-cache", group: .browsers, name: "Default", bytes: 10, risk: .review
        )
        XCTAssertEqual(ItemPresentation.title(for: browserItem), "Default")

        let cacheItem = makeItem("com.example.UnknownApp", bytes: 10, bundleID: "com.example.UnknownApp")
        XCTAssertFalse(ItemPresentation.title(for: cacheItem).isEmpty)
        XCTAssertFalse(ItemPresentation.subtitle(for: cacheItem).isEmpty)
    }

    func testDisplayFormatBytesIsNonEmpty() {
        XCTAssertFalse(DisplayFormat.bytes(0).isEmpty)
        XCTAssertFalse(DisplayFormat.bytes(1_500_000).isEmpty)
        XCTAssertFalse(DisplayFormat.duration(seconds: 0.42).isEmpty)
        XCTAssertTrue(DisplayFormat.duration(seconds: 0.42).hasSuffix(L10n.string("unit.seconds")))
        XCTAssertFalse(DisplayFormat.date(unixSeconds: 1_700_000_000).isEmpty)
    }
}
