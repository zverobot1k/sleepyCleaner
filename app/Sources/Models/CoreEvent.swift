import Foundation

/// Risk level of a finding. Mirrors `protocol.Risk` in the Go core.
enum Risk: String, Codable, CaseIterable, Sendable {
    /// Regenerable data: caches, logs, build artifacts.
    case safe
    /// Can be deleted at a cost: re-download, re-configuration, running app cache.
    case review

    /// Personal data. The app never suggests deleting it.
    case dangerous
}

/// Sidebar section a finding belongs to. Mirrors `protocol.Group` in the core.
enum Category: String, Codable, CaseIterable, Sendable {
    case caches
    case developer
    case logs
    case browsers
    case trash
    case largeFiles

    /// Order of sections in the sidebar and in the overview.
    static let displayOrder: [Category] = [.caches, .developer, .browsers, .logs, .trash, .largeFiles]
}

/// One finding from the core: a cache folder, a group of build artifacts, a large file.
struct ScanItem: Codable, Identifiable, Hashable, Sendable {
    /// Unique within a scan; used as the list identity.
    let id: String
    /// Selects the localized title and explanation of the finding.
    let ruleID: String
    let group: Category
    /// Display name: an app name, a folder name, or a file name.
    let name: String
    /// Location to reveal in Finder.
    let path: String
    /// Space on disk, counted by allocated blocks.
    let bytes: Int64
    /// Number of files and folders inside the finding.
    let files: Int64
    let risk: Risk
    /// Optional localization code refining the risk, for example `app_running`.
    let note: String?
    /// Set when the finding belongs to an app, so its name and icon can be resolved.
    let bundleID: String?
    /// Newest modification time inside the finding, Unix seconds. `nil` when unknown.
    let modifiedUnix: Int64?
}

/// Throttled snapshot of an ongoing scan.
struct ScanProgress: Codable, Equatable, Sendable {
    let files: Int64
    let items: Int
    let bytesSafe: Int64
    let bytesReview: Int64
    let bytesDangerous: Int64
    let currentPath: String?
    let currentLabel: String?

    static let zero = ScanProgress(
        files: 0,
        items: 0,
        bytesSafe: 0,
        bytesReview: 0,
        bytesDangerous: 0,
        currentPath: nil,
        currentLabel: nil
    )

    var totalBytesFound: Int64 { bytesSafe + bytesReview + bytesDangerous }
}

/// A protected location the core could not read.
struct InaccessibleLocation: Codable, Equatable, Sendable {
    let ruleID: String
    let path: String
}

/// Final message of a scan, whether it finished or was cancelled.
struct ScanSummary: Codable, Equatable, Sendable {
    let durationMs: Int64
    let filesScanned: Int64
    let itemsFound: Int
    let bytesSafe: Int64
    let bytesReview: Int64
    let bytesDangerous: Int64
    let cancelled: Bool
    let inaccessible: [InaccessibleLocation]?
    let inaccessibleCount: Int?
    let largeFilesOmitted: Int?
}

/// Fatal error reported by the core.
struct CoreError: Codable, Equatable, Sendable {
    let code: String
    let message: String
}

/// Wire format of one NDJSON line from the helper. Exactly one payload field
/// is set, matching `ev`.
struct CoreEvent: Codable, Equatable, Sendable {
    let v: Int
    let ev: String
    let scanID: String?
    let item: ScanItem?
    let progress: ScanProgress?
    let summary: ScanSummary?
    let error: CoreError?

    /// Name of the wire format version this app speaks.
    static let protocolVersion = 1

    static let startedEventName = "started"
    static let progressEventName = "progress"
    static let itemEventName = "item"
    static let doneEventName = "done"
    static let errorEventName = "error"

    /// Builds a synthetic failure event, used when the helper cannot start or exits early.
    static func failure(code: String, message: String) -> CoreEvent {
        CoreEvent(
            v: protocolVersion,
            ev: errorEventName,
            scanID: nil,
            item: nil,
            progress: nil,
            summary: nil,
            error: CoreError(code: code, message: message)
        )
    }
}

/// Command written to the helper's stdin.
struct CoreCommand: Encodable, Equatable, Sendable {
    struct RunningApp: Encodable, Equatable, Sendable {
        let bundleID: String
    }

    let v: Int
    let cmd: String
    let scanID: String
    let runningApps: [RunningApp]?

    static func scan(scanID: String, runningBundleIDs: [String]) -> CoreCommand {
        CoreCommand(
            v: CoreEvent.protocolVersion,
            cmd: "scan",
            scanID: scanID,
            runningApps: runningBundleIDs.sorted().map(RunningApp.init(bundleID:))
        )
    }

    static func cancel(scanID: String) -> CoreCommand {
        CoreCommand(v: CoreEvent.protocolVersion, cmd: "cancel", scanID: scanID, runningApps: nil)
    }
}
