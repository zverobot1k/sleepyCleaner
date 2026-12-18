import SwiftUI

/// Root of the window: shows one of the four screens for the current phase.
struct ContentView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        ZStack {
            switch model.state.phase {
            case .idle:
                IdleView()
                    .transition(screenTransition)
            case .scanning:
                ScanningView()
                    .transition(screenTransition)
            case .results:
                ResultsView()
                    .transition(screenTransition)
            case .failed(let code):
                FailureView(code: code)
                    .transition(screenTransition)
            }
        }
        .background { CalmBackground() }
        .frame(minWidth: 1_000, minHeight: 660)
        .animation(reduceMotion ? nil : .smooth(duration: 0.35), value: screenKind)
    }

    private var screenKind: Int {
        switch model.state.phase {
        case .idle: 0
        case .scanning: 1
        case .results: 2
        case .failed: 3
        }
    }

    private var screenTransition: AnyTransition {
        reduceMotion ? .opacity : .opacity.combined(with: .scale(scale: 0.985))
    }
}
