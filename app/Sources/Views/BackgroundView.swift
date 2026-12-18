import AppKit
import SwiftUI

/// Calm ambient background. It is pure decoration: a soft mesh gradient that
/// adapts to light and dark appearance and never animates at idle.
struct CalmBackground: View {
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        ZStack {
            Color(nsColor: .windowBackgroundColor)
            MeshGradient(
                width: 3,
                height: 3,
                points: [
                    SIMD2<Float>(0, 0), SIMD2<Float>(0.5, 0), SIMD2<Float>(1, 0),
                    SIMD2<Float>(0, 0.55), SIMD2<Float>(0.45, 0.5), SIMD2<Float>(1, 0.6),
                    SIMD2<Float>(0, 1), SIMD2<Float>(0.55, 1), SIMD2<Float>(1, 1),
                ],
                colors: colorScheme == .dark ? darkColors : lightColors
            )
            .opacity(colorScheme == .dark ? 0.55 : 0.5)
        }
        .ignoresSafeArea()
        .accessibilityHidden(true)
    }

    private var lightColors: [Color] {
        [
            Color(red: 0.82, green: 0.86, blue: 1.0), Color(red: 0.88, green: 0.93, blue: 1.0),
            Color(red: 0.86, green: 0.96, blue: 0.95),
            Color(red: 0.86, green: 0.89, blue: 0.99), Color(red: 0.93, green: 0.92, blue: 1.0),
            Color(red: 0.90, green: 0.97, blue: 0.92),
            Color(red: 0.97, green: 0.92, blue: 0.86), Color(red: 0.92, green: 0.90, blue: 1.0),
            Color(red: 0.84, green: 0.93, blue: 1.0),
        ]
    }

    private var darkColors: [Color] {
        [
            Color(red: 0.10, green: 0.12, blue: 0.26), Color(red: 0.13, green: 0.17, blue: 0.32),
            Color(red: 0.09, green: 0.22, blue: 0.28),
            Color(red: 0.15, green: 0.14, blue: 0.30), Color(red: 0.18, green: 0.16, blue: 0.36),
            Color(red: 0.11, green: 0.24, blue: 0.28),
            Color(red: 0.23, green: 0.16, blue: 0.26), Color(red: 0.14, green: 0.15, blue: 0.32),
            Color(red: 0.09, green: 0.19, blue: 0.30),
        ]
    }
}
