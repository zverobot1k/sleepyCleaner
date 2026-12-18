import AppKit
import SwiftUI

extension Risk {
    /// Colour of the risk level, used for badges and summary tiles.
    var tint: Color {
        switch self {
        case .safe: .green
        case .review: .orange
        case .dangerous: .red
        }
    }
}

extension Category {
    /// SF Symbol shown for findings of this category.
    var symbolName: String {
        switch self {
        case .caches: "internaldrive"
        case .developer: "hammer"
        case .browsers: "globe"
        case .logs: "doc.text"
        case .trash: "trash"
        case .largeFiles: "externaldrive"
        }
    }

    /// Accent colour of category icons.
    var tint: Color {
        switch self {
        case .caches: .indigo
        case .developer: .purple
        case .browsers: .teal
        case .logs: .blue
        case .trash: .gray
        case .largeFiles: .pink
        }
    }
}

/// Flat translucent card used for content. Only floating chrome uses Liquid
/// Glass; content stays readable with a soft, non-glass fill.
struct CardModifier: ViewModifier {
    @Environment(\.colorScheme) private var colorScheme

    private let radius: CGFloat
    private let elevated: Bool

    init(radius: CGFloat = 18, elevated: Bool = true) {
        self.radius = radius
        self.elevated = elevated
    }

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: radius, style: .continuous)
        content
            .background(shape.fill(Color.white.opacity(colorScheme == .dark ? 0.07 : 0.62)))
            .overlay(
                shape.strokeBorder(
                    Color.white.opacity(colorScheme == .dark ? 0.12 : 0.7),
                    lineWidth: 1
                )
            )
            .shadow(
                color: Color.black.opacity(elevated ? (colorScheme == .dark ? 0.25 : 0.07) : 0),
                radius: elevated ? 16 : 0,
                y: elevated ? 6 : 0
            )
    }
}

extension View {
    func card(radius: CGFloat = 18, elevated: Bool = true) -> some View {
        modifier(CardModifier(radius: radius, elevated: elevated))
    }
}

/// Sleepy emblem shown on the idle and scanning screens.
struct MoonEmblem: View {
    var size: CGFloat = 116

    var body: some View {
        ZStack {
            Circle()
                .fill(
                    LinearGradient(
                        colors: [
                            Color(red: 0.36, green: 0.42, blue: 0.95),
                            Color(red: 0.55, green: 0.42, blue: 0.92),
                            Color(red: 0.31, green: 0.72, blue: 0.84),
                        ],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                )
                .frame(width: size, height: size)
                .shadow(color: Color.indigo.opacity(0.35), radius: size * 0.22, y: size * 0.1)
            Image(systemName: "moon.stars.fill")
                .font(.system(size: size * 0.42, weight: .medium))
                .foregroundStyle(.white)
                .shadow(color: .black.opacity(0.12), radius: 4, y: 2)
        }
        .accessibilityHidden(true)
    }
}

/// Risk label with the coloured circle emoji and localized title.
struct RiskBadge: View {
    let risk: Risk
    var compact = false

    var body: some View {
        HStack(spacing: 4) {
            Text(risk.emoji)
            Text(risk.title)
                .font(compact ? .caption.weight(.medium) : .callout.weight(.semibold))
                .lineLimit(1)
        }
        .foregroundStyle(risk.tint)
        .padding(.horizontal, compact ? 8 : 10)
        .padding(.vertical, compact ? 3 : 5)
        .background(Capsule(style: .continuous).fill(risk.tint.opacity(0.14)))
        .overlay(Capsule(style: .continuous).strokeBorder(risk.tint.opacity(0.3), lineWidth: 1))
        .fixedSize()
        .accessibilityElement(children: .combine)
        .accessibilityLabel("\(risk.emoji) \(risk.title)")
    }
}

/// App icon when the bundle is installed, otherwise a tinted category symbol.
struct ItemIcon: View {
    let item: ScanItem
    var size: CGFloat = 40

    var body: some View {
        Group {
            if let bundleID = item.bundleID, let icon = AppDirectory.icon(for: bundleID) {
                Image(nsImage: icon)
                    .resizable()
                    .interpolation(.high)
                    .frame(width: size, height: size)
            } else {
                ZStack {
                    RoundedRectangle(cornerRadius: size * 0.28, style: .continuous)
                        .fill(item.group.tint.opacity(0.16))
                    Image(systemName: item.group.symbolName)
                        .font(.system(size: size * 0.44, weight: .semibold))
                        .foregroundStyle(item.group.tint)
                }
                .frame(width: size, height: size)
            }
        }
        .accessibilityHidden(true)
    }
}

/// One numeric stat with an icon, used on the scanning screen.
struct StatTile: View {
    let title: String
    let value: String
    let systemImage: String
    let tint: Color

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Image(systemName: systemImage)
                    .foregroundStyle(tint)
                Text(title)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Text(value)
                .font(.system(size: 24, weight: .bold, design: .rounded))
                .monospacedDigit()
                .lineLimit(1)
                .minimumScaleFactor(0.6)
                .contentTransition(.numericText())
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(16)
        .card(radius: 18)
        .accessibilityElement(children: .combine)
    }
}
