import XCTest

@testable import SleepyCleaner

final class CoreEventTests: XCTestCase {
    func testDecodesItemEventFromCore() throws {
        let json = """
            {"v":1,"ev":"item","scanID":"s1","item":{"id":"app-caches:com.example.App",\
            "ruleID":"app-caches","group":"caches","name":"com.example.App",\
            "path":"/Users/test/Library/Caches/com.example.App","bytes":4096,"files":3,\
            "risk":"safe","bundleID":"com.example.App"}}
            """
        let event = try JSONDecoder().decode(CoreEvent.self, from: Data(json.utf8))

        XCTAssertEqual(event.v, 1)
        XCTAssertEqual(event.ev, "item")
        let item = try XCTUnwrap(event.item)
        XCTAssertEqual(item.id, "app-caches:com.example.App")
        XCTAssertEqual(item.group, .caches)
        XCTAssertEqual(item.risk, .safe)
        XCTAssertEqual(item.bytes, 4096)
        XCTAssertEqual(item.files, 3)
        XCTAssertEqual(item.bundleID, "com.example.App")
        XCTAssertNil(item.note)
        XCTAssertNil(item.modifiedUnix)
    }

    func testDecodesDoneEventWithInaccessibleLocations() throws {
        let json = """
            {"v":1,"ev":"done","scanID":"s1","summary":{"durationMs":120,"filesScanned":10,\
            "itemsFound":2,"bytesSafe":100,"bytesReview":50,"bytesDangerous":25,"cancelled":true,\
            "inaccessible":[{"ruleID":"ios-backups","path":"/Users/test/Library/Application Support/MobileSync/Backup"}],\
            "inaccessibleCount":1}}
            """
        let event = try JSONDecoder().decode(CoreEvent.self, from: Data(json.utf8))

        let summary = try XCTUnwrap(event.summary)
        XCTAssertTrue(summary.cancelled)
        XCTAssertEqual(summary.itemsFound, 2)
        XCTAssertEqual(summary.inaccessible?.first?.ruleID, "ios-backups")
        XCTAssertEqual(summary.inaccessibleCount, 1)
    }

    func testScanCommandEncodesSortedRunningApps() throws {
        let command = CoreCommand.scan(scanID: "s1", runningBundleIDs: ["com.b.App", "com.a.App"])
        let object = try XCTUnwrap(
            JSONSerialization.jsonObject(with: JSONEncoder().encode(command)) as? [String: Any]
        )

        XCTAssertEqual(object["v"] as? Int, 1)
        XCTAssertEqual(object["cmd"] as? String, "scan")
        XCTAssertEqual(object["scanID"] as? String, "s1")
        let apps = try XCTUnwrap(object["runningApps"] as? [[String: String]])
        XCTAssertEqual(apps.compactMap { $0["bundleID"] }, ["com.a.App", "com.b.App"])
    }

    func testCancelCommandCarriesNoRunningApps() throws {
        let command = CoreCommand.cancel(scanID: "s1")
        let object = try XCTUnwrap(
            JSONSerialization.jsonObject(with: JSONEncoder().encode(command)) as? [String: Any]
        )

        XCTAssertEqual(object["cmd"] as? String, "cancel")
        XCTAssertNil(object["runningApps"])
    }
}
