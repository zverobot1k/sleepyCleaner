import SwiftUI

/// Row in the results sidebar: icon, title, space and finding count.
struct SidebarRow: View {
    let title: String
    let systemImage: String
    let tint: Color
    let count: Int
    let bytes: Int64

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: systemImage)
                .font(.callout.weight(.semibold))
                .foregroundStyle(tint)
                .frame(width: 24, height: 24)
                .background(RoundedRectangle(cornerRadius: 7, style: .continuous).fill(tint.opacity(0.15)))
            VStack(alignment: .leading, spacing: 1) {
                Text(title)
                    .font(.callout.weight(.medium))
                    .lineLimit(1)
                Text(DisplayFormat.bytes(bytes))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .monospacedDigit()
            }
            Spacer(minLength: 6)
            Text(count.formatted())
                .font(.caption.weight(.medium))
                .monospacedDigit()
                .foregroundStyle(.secondary)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Capsule().fill(Color.primary.opacity(0.07)))
        }
        .padding(.vertical, 3)
    }
}

/// Clickable risk tile that doubles as a risk filter.
struct RiskFilterTile: View {
    let breakdown: RiskBreakdown
    let isSelected: Bool
    let action: () -> Void

    @State private var hovering = false

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 5) {
                    Text(breakdown.risk.emoji)
                    Text(breakdown.risk.title)
                        .font(.caption.weight(.semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                }
                .foregroundStyle(breakdown.risk.tint)
                Text(DisplayFormat.bytes(breakdown.bytes))
                    .font(.system(size: 20, weight: .bold, design: .rounded))
                    .monospacedDigit()
                    .lineLimit(1)
                    .minimumScaleFactor(0.7)
                Text(L10n.format("results.findingsCount", breakdown.count))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .monospacedDigit()
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14)
            .background(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .fill(breakdown.risk.tint.opacity(isSelected ? 0.2 : (hovering ? 0.13 : 0.08)))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .strokeBorder(
                        breakdown.risk.tint.opacity(isSelected ? 0.75 : 0.22),
                        lineWidth: isSelected ? 2 : 1
                    )
            )
            .contentShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
        }
        .buttonStyle(.plain)
        .onHover { hovering = $0 }
        .accessibilityLabel(
            "\(breakdown.risk.title): \(DisplayFormat.bytes(breakdown.bytes)), \(L10n.format("results.findingsCount", breakdown.count))"
        )
        .accessibilityAddTraits(isSelected ? [.isSelected, .isButton] : .isButton)
    }
}

/// One finding in the results list.
struct ResultRow: View {
    let item: ScanItem
    let isSelected: Bool

    @State private var hovering = false

    var body: some View {
        HStack(spacing: 14) {
            ItemIcon(item: item, size: 40)
            VStack(alignment: .leading, spacing: 3) {
                Text(ItemPresentation.title(for: item))
                    .font(.body.weight(.semibold))
                    .lineLimit(1)
                Text(ItemPresentation.subtitle(for: item))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }
            Spacer(minLength: 12)
            VStack(alignment: .trailing, spacing: 5) {
                Text(DisplayFormat.bytes(item.bytes))
                    .font(.callout.weight(.semibold))
                    .monospacedDigit()
                RiskBadge(risk: item.risk, compact: true)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(
                    isSelected
                        ? Color.accentColor.opacity(0.18)
                        : (hovering ? Color.primary.opacity(0.05) : Color.clear)
                )
        )
        .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .onHover { hovering = $0 }
        .accessibilityElement(children: .combine)
        .accessibilityLabel(
            "\(ItemPresentation.title(for: item)), \(DisplayFormat.bytes(item.bytes)), \(item.risk.emoji) \(item.risk.title)"
        )
    }
}

/// Floating Liquid Glass inspector with the details of the selected finding.
/// The only action it offers is revealing the item in Finder.
struct InspectorPanel: View {
    let item: ScanItem
    let onClose: () -> Void

    var body: some View {
        GlassEffectContainer(spacing: 16) {
            HStack(alignment: .top, spacing: 16) {
                ItemIcon(item: item, size: 52)
                VStack(alignment: .leading, spacing: 8) {
                    HStack(spacing: 10) {
                        Text(ItemPresentation.title(for: item))
                            .font(.title3.weight(.semibold))
                            .lineLimit(1)
                        RiskBadge(risk: item.risk)
                    }
                    Text(RuleCatalog.explanation(forRule: item.ruleID))
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineSpacing(2)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: 560, alignment: .leading)
                    if item.note == "app_running" {
                        Label(L10n.string("results.note.app_running"), systemImage: "exclamationmark.triangle.fill")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(.orange)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    HStack(spacing: 18) {
                        metadata(title: L10n.string("results.size"), value: DisplayFormat.bytes(item.bytes))
                        if item.files > 0 {
                            metadata(title: L10n.string("results.files"), value: item.files.formatted())
                        }
                        if let modified = item.modifiedUnix {
                            metadata(
                                title: L10n.string("results.modified"),
                                value: DisplayFormat.date(unixSeconds: modified)
                            )
                        }
                    }
                    Text(PathDisplay.abbreviated(item.path))
                        .font(.caption.monospaced())
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .textSelection(.enabled)
                        .help(item.path)
                }
                Spacer(minLength: 10)
                VStack(alignment: .trailing, spacing: 10) {
                    Button(action: onClose) {
                        Image(systemName: "xmark")
                            .font(.caption.weight(.bold))
                            .frame(width: 14, height: 14)
                    }
                    .buttonStyle(.glass)
                    .controlSize(.small)
                    .buttonBorderShape(.circle)
                    .accessibilityLabel(L10n.string("results.inspector.close"))
                    Spacer(minLength: 0)
                    Button {
                        SystemActions.revealInFinder(path: item.path)
                    } label: {
                        Label(L10n.string("results.reveal"), systemImage: "folder")
                            .font(.body.weight(.semibold))
                            .padding(.horizontal, 4)
                    }
                    .buttonStyle(.glassProminent)
                    .controlSize(.large)
                }
            }
            .padding(20)
            .glassEffect(.regular, in: .rect(cornerRadius: 24))
        }
    }

    private func metadata(title: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(title)
                .font(.caption2)
                .foregroundStyle(.secondary)
            Text(value)
                .font(.callout.weight(.semibold))
                .monospacedDigit()
        }
    }
}
