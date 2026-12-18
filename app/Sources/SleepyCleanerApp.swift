import SwiftUI

@main
struct SleepyCleanerApp: App {
    @State private var model = AppModel()

    var body: some Scene {
        WindowGroup("SleepyCleaner") {
            ContentView()
                .environment(model)
        }
        .defaultSize(width: 1_120, height: 760)
        .windowResizability(.contentMinSize)
        .commands {
            // One scan session per window makes no sense; the single window
            // switches between idle, scanning and results on its own.
            CommandGroup(replacing: .newItem) {}
        }
    }
}
