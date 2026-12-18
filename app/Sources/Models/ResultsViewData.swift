import Foundation

/// Sidebar selection on the results screen.
enum SidebarFilter: Hashable, Sendable {
    case all
    case category(Category)
}

/// One category with its findings, ready for the sidebar.
struct CategoryBreakdown: Identifiable, Equatable, Sendable {
    let category: Category
    let items: [ScanItem]
    let totalBytes: Int64
    let totalFiles: Int64

    var id: Category { category }
}

/// Totals for one risk level.
struct RiskBreakdown: Identifiable, Equatable, Sendable {
    let risk: Risk
    let count: Int
    let bytes: Int64

    var id: Risk { risk }
}

/// Pure, derived view data for the results screen. Grouping, sorting and
/// filtering live here so they can be unit-tested without SwiftUI.
struct ResultsViewData: Equatable, Sendable {
    let allItems: [ScanItem]
    let summary: ScanSummary?

    init(state: ScanState) {
        allItems = state.items
        summary = state.summary
    }

    init(items: [ScanItem], summary: ScanSummary? = nil) {
        allItems = items
        self.summary = summary
    }

    /// Findings sorted by space on disk, biggest first. Ties are ordered by
    /// name and then by ID so the order is stable across scans.
    var sortedItems: [ScanItem] {
        allItems.sorted { lhs, rhs in
            if lhs.bytes != rhs.bytes {
                return lhs.bytes > rhs.bytes
            }
            let byName = lhs.name.localizedCaseInsensitiveCompare(rhs.name)
            if byName != .orderedSame {
                return byName == .orderedAscending
            }
            return lhs.id < rhs.id
        }
    }

    var itemCount: Int { allItems.count }

    var totalBytes: Int64 {
        allItems.reduce(0) { $0 + $1.bytes }
    }

    var totalFiles: Int64 {
        allItems.reduce(0) { $0 + $1.files }
    }

    /// Space that can be freed without risk. The core summary is authoritative;
    /// before a summary arrives the value is computed from the findings.
    var safeFreeableBytes: Int64 {
        summary?.bytesSafe ?? allItems.filter { $0.risk == .safe }.reduce(0) { $0 + $1.bytes }
    }

    /// Non-empty categories in sidebar display order.
    var categories: [CategoryBreakdown] {
        Category.displayOrder.compactMap { category in
            let items = sortedItems.filter { $0.group == category }
            guard !items.isEmpty else { return nil }
            return CategoryBreakdown(
                category: category,
                items: items,
                totalBytes: items.reduce(0) { $0 + $1.bytes },
                totalFiles: items.reduce(0) { $0 + $1.files }
            )
        }
    }

    /// Risk totals across all findings, in risk order.
    var risks: [RiskBreakdown] {
        risks(filter: .all)
    }

    /// Risk totals scoped to the current sidebar selection.
    func risks(filter: SidebarFilter) -> [RiskBreakdown] {
        let scoped = items(filter: filter)
        return Risk.allCases.map { risk in
            let matching = scoped.filter { $0.risk == risk }
            return RiskBreakdown(
                risk: risk,
                count: matching.count,
                bytes: matching.reduce(0) { $0 + $1.bytes }
            )
        }
    }

    /// Findings matching the sidebar selection and an optional risk filter,
    /// biggest first.
    func items(filter: SidebarFilter = .all, risk: Risk? = nil) -> [ScanItem] {
        sortedItems.filter { item in
            if let risk, item.risk != risk {
                return false
            }
            switch filter {
            case .all:
                return true
            case .category(let category):
                return item.group == category
            }
        }
    }

    var wasCancelled: Bool { summary?.cancelled ?? false }

    var inaccessible: [InaccessibleLocation] { summary?.inaccessible ?? [] }

    var inaccessibleCount: Int { summary?.inaccessibleCount ?? inaccessible.count }

    /// First few inaccessible locations shown in the Full Disk Access card.
    var inaccessiblePreview: [InaccessibleLocation] { Array(inaccessible.prefix(3)) }

    /// How many inaccessible locations are not listed in the preview.
    var inaccessibleRemainder: Int { max(0, inaccessibleCount - inaccessiblePreview.count) }

    var largeFilesOmitted: Int { summary?.largeFilesOmitted ?? 0 }

    var filesScanned: Int64 {
        summary?.filesScanned ?? allItems.reduce(0) { $0 + $1.files }
    }

    var durationSeconds: Double? {
        summary.map { Double($0.durationMs) / 1000 }
    }
}
