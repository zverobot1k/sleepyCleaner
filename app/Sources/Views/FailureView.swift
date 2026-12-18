import SwiftUI

/// Shown when the helper cannot start, exits early or reports an error.
struct FailureView: View {
    @Environment(AppModel.self) private var model
    let code: String

    var body: some View {
        let presentation = ErrorPresentation(code: code)
        VStack(spacing: 18) {
            Spacer()
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.system(size: 54, weight: .medium))
                .foregroundStyle(.orange)
                .frame(width: 112, height: 112)
                .background(Circle().fill(Color.orange.opacity(0.14)))
            VStack(spacing: 8) {
                Text(presentation.title)
                    .font(.system(size: 26, weight: .bold, design: .rounded))
                Text(presentation.message)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: 440)
            }
            GlassEffectContainer(spacing: 12) {
                Button {
                    model.startScan()
                } label: {
                    Label(L10n.string("error.retry"), systemImage: "arrow.clockwise")
                        .font(.body.weight(.semibold))
                        .padding(.horizontal, 8)
                }
                .buttonStyle(.glassProminent)
                .controlSize(.large)
                .keyboardShortcut(.defaultAction)
            }
            Spacer()
        }
        .padding(40)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}
