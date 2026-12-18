import XCTest

@testable import SleepyCleaner

final class EventBatcherTests: XCTestCase {
    func testFirstItemFlushesImmediatelyThenWaitsForInterval() {
        var batcher = EventBatcher()

        let first = batcher.add(TestEvents.item("a"), now: 1.0)
        XCTAssertEqual(first.compactMap(\.item?.id), ["a"])

        XCTAssertTrue(batcher.add(TestEvents.item("b"), now: 1.02).isEmpty)
        XCTAssertTrue(batcher.add(TestEvents.item("c"), now: 1.04).isEmpty)

        let flushed = batcher.add(TestEvents.progress(files: 5), now: 1.06)
        XCTAssertEqual(flushed.compactMap(\.item?.id), ["b", "c"])
        XCTAssertEqual(flushed.last?.ev, "progress")
        XCTAssertTrue(batcher.flush(at: 1.2).isEmpty)
    }

    func testDoneFlushesPendingItemsWithoutWaiting() {
        var batcher = EventBatcher()
        _ = batcher.add(TestEvents.item("a"), now: 1.0)
        XCTAssertTrue(batcher.add(TestEvents.item("b"), now: 1.01).isEmpty)

        let batch = batcher.add(TestEvents.done(itemsFound: 2), now: 1.02)

        XCTAssertEqual(batch.map(\.ev), ["item", "done"])
        XCTAssertEqual(batch.first?.item?.id, "b")
    }

    func testStartedFlushesImmediately() {
        var batcher = EventBatcher()
        let batch = batcher.add(TestEvents.started(), now: 1.0)
        XCTAssertEqual(batch.map(\.ev), ["started"])
    }

    func testFlushReturnsRemainingEvents() {
        var batcher = EventBatcher()
        _ = batcher.add(TestEvents.item("a"), now: 1.0)
        _ = batcher.add(TestEvents.item("b"), now: 1.01)
        _ = batcher.add(TestEvents.item("c"), now: 1.02)

        let remaining = batcher.flush(at: 1.03)

        XCTAssertEqual(remaining.compactMap(\.item?.id), ["b", "c"])
        XCTAssertTrue(batcher.flush(at: 1.04).isEmpty)
    }
}
