import SwiftUI

/// Skeleton screen wired to the real scan session. The full interface arrives
/// in the next change; this exists to prove the app talks to the Go helper.
struct ContentView: View {
    @Environment(AppModel.self) private var model

    var body: some View {
        VStack(spacing: 16) {
            Text("SleepyCleaner")
                .font(.largeTitle.weight(.semibold))
            Text(statusText)
                .foregroundStyle(.secondary)
            Button("Сканировать") {
                model.startScan()
            }
            .disabled(model.state.phase.isScanning)
            if model.state.phase.isScanning {
                Button("Остановить") {
                    model.cancelScan()
                }
            }
        }
        .padding(40)
        .frame(minWidth: 560, minHeight: 400)
    }

    private var statusText: String {
        switch model.state.phase {
        case .idle:
            return "Готов к сканированию"
        case .scanning:
            return "Сканирование…"
        case .results:
            let count = model.state.summary?.itemsFound ?? model.state.items.count
            return "Готово: найдено \(count)"
        case .failed(let code):
            return "Ошибка: \(code)"
        }
    }
}
