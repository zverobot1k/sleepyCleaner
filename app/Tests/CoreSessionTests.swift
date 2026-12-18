import XCTest

@testable import SleepyCleaner

/// End-to-end checks of the process plumbing: a real child process, real pipes,
/// real readability callbacks. The helper is replaced by a small shell script
/// so the tests do not depend on the built Go binary.
@MainActor
final class CoreSessionTests: XCTestCase {
    private var temporaryDirectory: URL?

    override func tearDownWithError() throws {
        if let temporaryDirectory {
            try FileManager.default.removeItem(at: temporaryDirectory)
        }
        temporaryDirectory = nil
        try super.tearDownWithError()
    }

    func testCoreClientStreamsEventsAndFinishesWhenHelperExits() async throws {
        let helper = try makeHelper(script: Self.successfulHelperScript)
        let client = CoreClient(helperURL: helper)

        try client.start(scanID: "scan-1", runningBundleIDs: ["com.example.App"])

        var events: [CoreEvent] = []
        for await event in client.events {
            events.append(event)
        }

        XCTAssertEqual(events.map(\.ev), ["started", "progress", "item", "done"])
        XCTAssertEqual(events.compactMap(\.item?.id), ["app-caches:com.example.App"])
        XCTAssertEqual(events.last?.summary?.bytesSafe, 2048)
    }

    func testStartFailsWhenHelperIsMissing() {
        let missing = URL(fileURLWithPath: "/nonexistent/sleepycore")
        let client = CoreClient(helperURL: missing)

        XCTAssertThrowsError(try client.start(scanID: "scan-1", runningBundleIDs: []))
    }

    func testAppModelReachesResultsAndStopsHelper() async throws {
        let helper = try makeHelper(script: Self.successfulHelperScript)
        let model = AppModel(helperURL: helper)

        model.startScan()
        try await waitUntil { model.state.phase == .results }

        XCTAssertEqual(model.state.items.map(\.id), ["app-caches:com.example.App"])
        XCTAssertEqual(model.state.summary?.itemsFound, 1)
        XCTAssertGreaterThan(model.state.progress.files, 0)
    }

    func testAppModelReportsHelperThatExitsWithoutSummary() async throws {
        let helper = try makeHelper(script: "#!/bin/sh\nexit 0\n")
        let model = AppModel(helperURL: helper)

        model.startScan()
        try await waitUntil { model.state.phase.isFailed }

        XCTAssertEqual(model.state.phase, .failed(code: "helper_exited"))
    }

    func testAppModelReportsMissingHelper() async {
        let model = AppModel(helperURL: URL(fileURLWithPath: "/nonexistent/sleepycore"))

        model.startScan()
        try? await waitUntil { model.state.phase.isFailed }

        XCTAssertEqual(model.state.phase, .failed(code: "helper_unavailable"))
    }

    // MARK: - Helpers

    private static let successfulHelperScript = """
        #!/bin/sh
        IFS= read -r command
        printf '%s\\n' '{"v":1,"ev":"started","scanID":"scan-1"}'
        printf '%s\\n' '{"v":1,"ev":"progress","scanID":"scan-1","progress":{"files":7,"items":0,"bytesSafe":0,"bytesReview":0,"bytesDangerous":0}}'
        printf '%s\\n' '{"v":1,"ev":"item","scanID":"scan-1","item":{"id":"app-caches:com.example.App","ruleID":"app-caches","group":"caches","name":"com.example.App","path":"/tmp/com.example.App","bytes":2048,"files":3,"risk":"safe"}}'
        printf '%s\\n' '{"v":1,"ev":"done","scanID":"scan-1","summary":{"durationMs":5,"filesScanned":7,"itemsFound":1,"bytesSafe":2048,"bytesReview":0,"bytesDangerous":0,"cancelled":false}}'
        """

    private func makeHelper(script: String) throws -> URL {
        let directory = FileManager.default.temporaryDirectory
            .appending(path: "sleepycore-tests-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        temporaryDirectory = directory

        let helper = directory.appending(path: "sleepycore")
        try Data(script.utf8).write(to: helper)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: helper.path)
        return helper
    }

    private func waitUntil(
        timeout: Duration = .seconds(5),
        _ condition: @MainActor () -> Bool
    ) async throws {
        let deadline = ContinuousClock.now + timeout
        while ContinuousClock.now < deadline {
            if condition() {
                return
            }
            try await Task.sleep(for: .milliseconds(20))
        }
        XCTFail("Condition was not met within \(timeout)")
    }
}
