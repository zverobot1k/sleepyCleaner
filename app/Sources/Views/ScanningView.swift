import SwiftUI

/// Live progress screen: findings stream in while the helper is running.
struct ScanningView: View {
    @Environment(AppModel.self) private var model
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var pulsing = false

    var body: some View {
        let state = model.state
        VStack(spacing: 20) {
            Spacer(minLength: 8)

            ZStack {
                if !reduceMotion {
                    Circle()
                        .stroke(Color.indigo.opacity(0.35), lineWidth: 2)
                        .frame(width: 118, height: 118)
                        .scaleEffect(pulsing ? 1.32 : 1.0)
                        .opacity(pulsing ? 0 : 1)
                }
                MoonEmblem(size: 118)
            }
            .frame(width: 160, height: 160)

            VStack(spacing: 6) {
                Text(L10n.string("scanning.title"))
                    .font(.system(size: 30, weight: .bold, design: .rounded))
                Text(L10n.string("scanning.subtitle"))
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
            }

            HStack(spacing: 14) {
                StatTile(
                    title: L10n.string("scanning.stat.files"),
                    value: state.progress.files.formatted(),
                    systemImage: "doc.text.magnifyingglass",
                    tint: .blue
                )
                StatTile(
                    title: L10n.string("scanning.stat.items"),
                    value: state.progress.items.formatted(),
                    systemImage: "sparkles",
                    tint: .purple
                )
                StatTile(
                    title: L10n.string("scanning.stat.freeable"),
                    value: DisplayFormat.bytes(state.progress.bytesSafe),
                    systemImage: "leaf.fill",
                    tint: .green
                )
            }
            .frame(maxWidth: 760)

            latestFindings(state.items)
                .frame(maxWidth: 760)

            Spacer(minLength: 4)

            GlassEffectContainer(spacing: 12) {
                Button {
                    model.cancelScan()
                } label: {
                    Label(L10n.string("scanning.cancel"), systemImage: "stop.fill")
                        .font(.body.weight(.medium))
                        .padding(.horizontal, 8)
                }
                .buttonStyle(.glass)
                .controlSize(.large)
                .keyboardShortcut(.cancelAction)
            }

            HStack(spacing: 6) {
                Image(systemName: "tortoise.fill")
                Text(L10n.string("scanning.lowPriority"))
            }
            .font(.footnote)
            .foregroundStyle(.secondary)
            Spacer(minLength: 8)
        }
        .padding(.horizontal, 40)
        .padding(.vertical, 20)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onAppear {
            guard !reduceMotion else { return }
            withAnimation(.easeInOut(duration: 1.6).repeatForever(autoreverses: true)) {
                pulsing = true
            }
        }
    }

    private func latestFindings(_ items: [ScanItem]) -> some View {
        let recent = Array(items.suffix(5).reversed())
        return VStack(alignment: .leading, spacing: 10) {
            Text(L10n.string("scanning.latest"))
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
                .textCase(.uppercase)
            if recent.isEmpty {
                HStack(spacing: 8) {
                    ProgressView()
                        .controlSize(.small)
                    Text(L10n.string("scanning.empty"))
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity, minHeight: 96, alignment: .center)
            } else {
                VStack(spacing: 0) {
                    ForEach(recent) { item in
                        LatestFindingRow(item: item)
                        if item.id != recent.last?.id {
                            Divider().opacity(0.5)
                        }
                    }
                }
                .transition(.opacity)
            }
        }
        .padding(16)
        .frame(maxWidth: .infinity, minHeight: 150, alignment: .topLeading)
        .card(radius: 18)
        .animation(reduceMotion ? nil : .smooth(duration: 0.25), value: recent.map(\.id))
    }
}

private struct LatestFindingRow: View {
    let item: ScanItem

    var body: some View {
        HStack(spacing: 10) {
            ItemIcon(item: item, size: 28)
            VStack(alignment: .leading, spacing: 1) {
                Text(ItemPresentation.title(for: item))
                    .font(.callout.weight(.medium))
                    .lineLimit(1)
                Text(RuleCatalog.title(forRule: item.ruleID, fallback: item.name))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 8)
            Text(item.risk.emoji)
                .accessibilityLabel(item.risk.title)
            Text(DisplayFormat.bytes(item.bytes))
                .font(.callout.weight(.semibold))
                .monospacedDigit()
        }
        .padding(.vertical, 6)
    }
}
