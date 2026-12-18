import Foundation

@testable import SleepyCleaner

/// Builders for wire events used across the tests.
enum TestEvents {
    static func started(scanID: String = "scan-1") -> CoreEvent {
        CoreEvent(v: 1, ev: "started", scanID: scanID, item: nil, progress: nil, summary: nil, error: nil)
    }

    static func item(_ id: String, risk: Risk = .safe, bytes: Int64 = 1024) -> CoreEvent {
        let item = ScanItem(
            id: id,
            ruleID: "app-caches",
            group: .caches,
            name: id,
            path: "/tmp/\(id)",
            bytes: bytes,
            files: 1,
            risk: risk,
            note: nil,
            bundleID: nil,
            modifiedUnix: nil
        )
        return CoreEvent(v: 1, ev: "item", scanID: "scan-1", item: item, progress: nil, summary: nil, error: nil)
    }

    static func progress(files: Int64, bytesSafe: Int64 = 0) -> CoreEvent {
        let progress = ScanProgress(
            files: files,
            items: 0,
            bytesSafe: bytesSafe,
            bytesReview: 0,
            bytesDangerous: 0,
            currentPath: nil,
            currentLabel: nil
        )
        return CoreEvent(
            v: 1, ev: "progress", scanID: "scan-1", item: nil, progress: progress, summary: nil, error: nil)
    }

    static func done(cancelled: Bool = false, itemsFound: Int = 0) -> CoreEvent {
        let summary = ScanSummary(
            durationMs: 12,
            filesScanned: 3,
            itemsFound: itemsFound,
            bytesSafe: 2048,
            bytesReview: 0,
            bytesDangerous: 0,
            cancelled: cancelled,
            inaccessible: nil,
            inaccessibleCount: nil,
            largeFilesOmitted: nil
        )
        return CoreEvent(v: 1, ev: "done", scanID: "scan-1", item: nil, progress: nil, summary: summary, error: nil)
    }

    static func error(code: String = "internal") -> CoreEvent {
        CoreEvent(
            v: 1,
            ev: "error",
            scanID: "scan-1",
            item: nil,
            progress: nil,
            summary: nil,
            error: CoreError(code: code, message: "boom")
        )
    }
}
