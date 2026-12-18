import XCTest

@testable import SleepyCleaner

final class ScanStateTests: XCTestCase {
    func testHappyPathEndsWithResults() {
        var state = ScanState()
        XCTAssertEqual(state.phase, .idle)

        state.apply(TestEvents.started())
        XCTAssertEqual(state.phase, .scanning)

        state.apply(TestEvents.item("a"))
        state.apply(TestEvents.item("b", risk: .review))
        state.apply(TestEvents.progress(files: 12, bytesSafe: 2048))
        XCTAssertEqual(state.items.map(\.id), ["a", "b"])
        XCTAssertEqual(state.progress.files, 12)

        state.apply(TestEvents.done(itemsFound: 2))
        XCTAssertEqual(state.phase, .results)
        XCTAssertEqual(state.summary?.itemsFound, 2)
        XCTAssertEqual(state.items.count, 2)
    }

    func testCancelledSummaryStillEndsWithResults() {
        var state = ScanState()
        state.apply(TestEvents.started())
        state.apply(TestEvents.item("a"))
        state.apply(TestEvents.done(cancelled: true, itemsFound: 1))

        XCTAssertEqual(state.phase, .results)
        XCTAssertEqual(state.summary?.cancelled, true)
        XCTAssertEqual(state.items.count, 1)
    }

    func testItemsBeforeStartedAreIgnored() {
        var state = ScanState()
        state.apply(TestEvents.item("a"))

        XCTAssertEqual(state.phase, .idle)
        XCTAssertTrue(state.items.isEmpty)
    }

    func testDoneWithoutStartedIsIgnored() {
        var state = ScanState()
        state.apply(TestEvents.done())

        XCTAssertEqual(state.phase, .idle)
        XCTAssertNil(state.summary)
    }

    func testEventsAfterDoneAreIgnored() {
        var state = ScanState()
        state.apply(TestEvents.started())
        state.apply(TestEvents.done())
        state.apply(TestEvents.item("late"))

        XCTAssertEqual(state.phase, .results)
        XCTAssertTrue(state.items.isEmpty)
    }

    func testErrorMovesToFailedWithCode() {
        var state = ScanState()
        state.apply(TestEvents.started())
        state.apply(TestEvents.error(code: "internal"))

        XCTAssertEqual(state.phase, .failed(code: "internal"))
    }

    func testUnsupportedProtocolVersionFails() {
        var state = ScanState()
        state.apply(CoreEvent(v: 2, ev: "started", scanID: "s1", item: nil, progress: nil, summary: nil, error: nil))

        XCTAssertEqual(state.phase, .failed(code: "protocol_version"))
    }

    func testUnknownEventNameIsIgnored() {
        var state = ScanState()
        state.apply(TestEvents.started())
        state.apply(
            CoreEvent(v: 1, ev: "future-event", scanID: "s1", item: nil, progress: nil, summary: nil, error: nil))

        XCTAssertEqual(state.phase, .scanning)
    }

    func testApplyBatchProcessesEventsInOrder() {
        var state = ScanState()
        state.apply([TestEvents.started(), TestEvents.item("a"), TestEvents.done(itemsFound: 1)])

        XCTAssertEqual(state.phase, .results)
        XCTAssertEqual(state.items.count, 1)
    }
}
