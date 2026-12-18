import SwiftUI

/// The calm first screen: nothing is running, the helper is not even spawned.
struct IdleView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var appeared = false

    var body: some View {
        VStack(spacing: 26) {
            Spacer(minLength: 24)
            MoonEmblem(size: 118)
            VStack(spacing: 10) {
                Text(L10n.string("idle.title"))
                    .font(.system(size: 34, weight: .bold, design: .rounded))
                Text(L10n.string("idle.subtitle"))
                    .font(.body)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
                    .lineSpacing(3)
                    .frame(maxWidth: 620)
            }

            HStack(alignment: .top, spacing: 14) {
                FeatureCard(
                    systemImage: "hand.raised.fill",
                    tint: .green,
                    title: L10n.string("idle.feature.readonly.title"),
                    text: L10n.string("idle.feature.readonly.text")
                )
                FeatureCard(
                    systemImage: "shippingbox.fill",
                    tint: .indigo,
                    title: L10n.string("idle.feature.categories.title"),
                    text: L10n.string("idle.feature.categories.text")
                )
                FeatureCard(
                    systemImage: "chart.pie.fill",
                    tint: .orange,
                    title: L10n.string("idle.feature.risk.title"),
                    text: L10n.string("idle.feature.risk.text")
                )
            }
            .frame(maxWidth: 860)

            Spacer(minLength: 8)

            GlassEffectContainer(spacing: 12) {
                Button {
                    model.startScan()
                } label: {
                    Label(L10n.string("idle.cta"), systemImage: "sparkles")
                        .font(.title3.weight(.semibold))
                        .padding(.horizontal, 12)
                        .padding(.vertical, 4)
                }
                .buttonStyle(.glassProminent)
                .controlSize(.large)
                .keyboardShortcut(.defaultAction)
            }

            Text(L10n.string("idle.footnote"))
                .font(.footnote)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 520)
            Spacer(minLength: 12)
        }
        .padding(.horizontal, 40)
        .padding(.vertical, 20)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .opacity(appeared ? 1 : 0)
        .offset(y: appeared ? 0 : 10)
        .onAppear {
            if reduceMotion {
                appeared = true
            } else {
                withAnimation(.smooth(duration: 0.5)) {
                    appeared = true
                }
            }
        }
    }
}

/// Small informational card on the idle screen.
private struct FeatureCard: View {
    let systemImage: String
    let tint: Color
    let title: String
    let text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Image(systemName: systemImage)
                .font(.title3.weight(.semibold))
                .foregroundStyle(tint)
                .frame(width: 34, height: 34)
                .background(Circle().fill(tint.opacity(0.15)))
            Text(title)
                .font(.callout.weight(.semibold))
            Text(text)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineSpacing(2)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(16)
        .card(radius: 18)
    }
}
