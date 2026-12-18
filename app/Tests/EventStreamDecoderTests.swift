import XCTest

@testable import SleepyCleaner

final class EventStreamDecoderTests: XCTestCase {
    private let startedLine = #"{"v":1,"ev":"started","scanID":"s1"}"# + "\n"
    private let doneLine =
        #"{"v":1,"ev":"done","scanID":"s1","summary":{"durationMs":1,"filesScanned":0,"itemsFound":0,"bytesSafe":0,"bytesReview":0,"bytesDangerous":0,"cancelled":false}}"#
        + "\n"

    func testDecodesSeveralLinesFromOneChunk() {
        var decoder = EventStreamDecoder()
        let events = decoder.append(Data((startedLine + doneLine).utf8))

        XCTAssertEqual(events.map(\.ev), ["started", "done"])
    }

    func testReassemblesLineSplitAcrossChunks() {
        let bytes = Array(startedLine.utf8)
        var decoder = EventStreamDecoder()

        XCTAssertTrue(decoder.append(Data(bytes[..<10])).isEmpty)
        XCTAssertTrue(decoder.append(Data(bytes[10..<25])).isEmpty)
        let events = decoder.append(Data(bytes[25...]))

        XCTAssertEqual(events.map(\.ev), ["started"])
        XCTAssertEqual(events.first?.scanID, "s1")
    }

    func testReassemblesMultibyteCharacterSplitAcrossChunks() throws {
        let line =
            #"{"v":1,"ev":"item","scanID":"s1","item":{"id":"x","ruleID":"x","group":"largeFiles","name":"Документы","path":"/tmp/Д","bytes":1,"files":1,"risk":"review"}}"#
            + "\n"
        let bytes = Array(line.utf8)
        // Cut in the middle of the Cyrillic letter "Д" (two bytes).
        let firstCyrillicByte = try XCTUnwrap(bytes.firstIndex(of: 0xD0))
        let cut = firstCyrillicByte + 1
        var decoder = EventStreamDecoder()

        XCTAssertTrue(decoder.append(Data(bytes[..<cut])).isEmpty)
        let events = decoder.append(Data(bytes[cut...]))

        XCTAssertEqual(events.first?.item?.name, "Документы")
        XCTAssertEqual(events.first?.item?.group, .largeFiles)
    }

    func testSkipsMalformedLinesAndKeepsGoing() {
        var decoder = EventStreamDecoder()
        let chunk = "not json\n" + startedLine + #"{"v":1,"ev":"future-event"}"# + "\n" + doneLine
        let events = decoder.append(Data(chunk.utf8))

        // A broken line is dropped; a valid line with an unknown name is
        // passed through so `ScanState` can decide to ignore it.
        XCTAssertEqual(events.map(\.ev), ["started", "future-event", "done"])
    }

    func testFinishReturnsTrailingLineWithoutNewline() {
        var decoder = EventStreamDecoder()
        XCTAssertTrue(
            decoder.append(
                Data(
                    #"{"v":1,"ev":"done","scanID":"s1","summary":{"durationMs":0,"filesScanned":0,"itemsFound":0,"bytesSafe":0,"bytesReview":0,"bytesDangerous":0,"cancelled":false}}"#
                        .utf8)
            ).isEmpty)

        let events = decoder.finish()

        XCTAssertEqual(events.map(\.ev), ["done"])
        XCTAssertTrue(decoder.finish().isEmpty)
    }
}
