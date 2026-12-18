import SwiftUI

/// Detail column of the results screen: scrolling content plus the floating
/// Liquid Glass inspector for the selected finding.
struct ResultsDetailView: View {
    let data: ResultsViewData
    let filter: SidebarFilter
    @Binding var riskFilter: Risk?
    @Binding var selectedItemID: String?
    @Binding var showAllInaccessible: Bool
    let onRescan: () -> Void

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let visible = data.items(filter: filter, risk: riskFilter)
        let selectedItem = selectedItemID.flatMap { id in visible.first { $0.id == id } }

        ScrollView {
            ResultsDetailContent(
                data: data,
                filter: filter,
                visibleItems: visible,
                riskFilter: $riskFilter,
                selectedItemID: $selectedItemID,
                showAllInaccessible: $showAllInaccessible,
                onRescan: onRescan
            )
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if let selectedItem {
                InspectorPanel(item: selectedItem) {
                    withAnimation(reduceMotion ? nil : .smooth(duration: 0.25)) {
                        selectedItemID = nil
                    }
                }
                .padding(.horizontal, 22)
                .padding(.top, 8)
                .padding(.bottom, 16)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .background { CalmBackground() }
        .animation(reduceMotion ? nil : .smooth(duration: 0.28), value: selectedItem?.id)
    }
}

/// Scrolling content of the detail column: header, risk tiles, notices,
/// findings list and the footnote.
struct ResultsDetailContent: View {
    let data: ResultsViewData
    let filter: SidebarFilter
    let visibleItems: [ScanItem]
    @Binding var riskFilter: Risk?
    @Binding var selectedItemID: String?
    @Binding var showAllInaccessible: Bool
    let onRescan: () -> Void

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            header
            riskTiles(data.risks(filter: filter))
            if data.wasCancelled {
                cancelledBanner
            }
            if data.inaccessibleCount > 0 {
                inaccessibleCard
            }
            if data.largeFilesOmitted > 0 {
                omittedNote
            }
            resultsList
            Text(L10n.string("results.footnote"))
                .font(.footnote)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 26)
        .padding(.top, 18)
        .padding(.bottom, 16)
    }

    // MARK: - Header

    private var header: some View {
        let title: String
        switch filter {
        case .all:
            title = L10n.string("results.sidebar.all")
        case .category(let category):
            title = category.title
        }
        return VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 28, weight: .bold, design: .rounded))
            HStack(spacing: 12) {
                Text(
                    L10n.format(
                        "results.summaryLine",
                        visibleItems.count,
                        data.filesScanned,
                        durationText
                    )
                )
                .font(.callout)
                .foregroundStyle(.secondary)
                .monospacedDigit()
                if let riskFilter {
                    Button {
                        withAnimation(animation(0.25)) {
                            self.riskFilter = nil
                            selectedItemID = nil
                        }
                    } label: {
                        Label(
                            L10n.format("results.riskFilterLabel", "\(riskFilter.emoji) \(riskFilter.title)"),
                            systemImage: "xmark.circle.fill"
                        )
                        .font(.caption.weight(.medium))
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(riskFilter.tint)
                    .help(L10n.string("results.clearFilter"))
                }
            }
        }
    }

    private var durationText: String {
        guard let seconds = data.durationSeconds else { return "—" }
        return DisplayFormat.duration(seconds: seconds)
    }

    private func riskTiles(_ breakdowns: [RiskBreakdown]) -> some View {
        HStack(spacing: 12) {
            ForEach(breakdowns) { breakdown in
                RiskFilterTile(breakdown: breakdown, isSelected: riskFilter == breakdown.risk) {
                    guard breakdown.count > 0 else { return }
                    withAnimation(animation(0.25)) {
                        riskFilter = (riskFilter == breakdown.risk) ? nil : breakdown.risk
                        selectedItemID = nil
                    }
                }
                .opacity(breakdown.count == 0 ? 0.55 : 1)
            }
        }
    }

    // MARK: - Notices

    private var cancelledBanner: some View {
        HStack(spacing: 12) {
            Image(systemName: "pause.circle.fill")
                .font(.title2)
                .foregroundStyle(.orange)
            VStack(alignment: .leading, spacing: 2) {
                Text(L10n.string("results.cancelled.title"))
                    .font(.callout.weight(.semibold))
                Text(L10n.string("results.cancelled.text"))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer(minLength: 12)
            Button(action: onRescan) {
                Label(L10n.string("results.rescan"), systemImage: "arrow.clockwise")
            }
            .buttonStyle(.bordered)
        }
        .padding(14)
        .background(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .fill(Color.orange.opacity(0.12))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .strokeBorder(Color.orange.opacity(0.35), lineWidth: 1)
        )
    }

    private var inaccessibleCard: some View {
        let locations = showAllInaccessible ? data.inaccessible : data.inaccessiblePreview
        let remainder = showAllInaccessible ? 0 : data.inaccessibleRemainder
        return HStack(alignment: .top, spacing: 14) {
            Image(systemName: "lock.shield.fill")
                .font(.title2)
                .foregroundStyle(.orange)
                .frame(width: 40, height: 40)
                .background(Circle().fill(Color.orange.opacity(0.16)))
            VStack(alignment: .leading, spacing: 6) {
                Text(L10n.string("results.inaccessible.title"))
                    .font(.callout.weight(.semibold))
                Text(L10n.string("results.inaccessible.text"))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
                if !locations.isEmpty {
                    VStack(alignment: .leading, spacing: 2) {
                        ForEach(locations, id: \.path) { location in
                            Text(PathDisplay.abbreviated(location.path))
                                .font(.caption2.monospaced())
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                        if remainder > 0 {
                            Button {
                                withAnimation(animation(0.2)) {
                                    showAllInaccessible = true
                                }
                            } label: {
                                Text(L10n.format("results.inaccessible.more", remainder))
                                    .font(.caption2.weight(.medium))
                            }
                            .buttonStyle(.link)
                        }
                    }
                    .padding(.top, 2)
                }
                Text(L10n.format("results.inaccessible.count", data.inaccessibleCount))
                    .font(.caption2)
                    .foregroundStyle(.tertiary)
            }
            Spacer(minLength: 12)
            Button {
                SystemActions.openFullDiskAccessSettings()
            } label: {
                Label(L10n.string("results.inaccessible.open"), systemImage: "gearshape")
            }
            .buttonStyle(.bordered)
            .fixedSize()
        }
        .padding(16)
        .background(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .fill(Color.orange.opacity(0.1))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .strokeBorder(Color.orange.opacity(0.3), lineWidth: 1)
        )
    }

    private var omittedNote: some View {
        Label(L10n.format("results.omitted", data.largeFilesOmitted), systemImage: "info.circle")
            .font(.caption)
            .foregroundStyle(.secondary)
    }

    // MARK: - Findings list

    private var resultsList: some View {
        Group {
            if visibleItems.isEmpty {
                VStack(spacing: 10) {
                    Image(systemName: "moon.stars")
                        .font(.system(size: 30))
                        .foregroundStyle(.secondary)
                    Text(
                        riskFilter != nil
                            ? L10n.string("results.empty.filtered")
                            : L10n.string("results.empty")
                    )
                    .font(.callout)
                    .foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity, minHeight: 200)
                .card(radius: 18)
            } else {
                VStack(spacing: 2) {
                    ForEach(visibleItems) { item in
                        ResultRow(item: item, isSelected: selectedItemID == item.id)
                            .onTapGesture {
                                toggleSelection(item.id)
                            }
                    }
                }
                .padding(8)
                .card(radius: 18, elevated: false)
            }
        }
    }

    private func toggleSelection(_ id: String) {
        let updated = (selectedItemID == id) ? nil : id
        withAnimation(animation(0.25)) {
            selectedItemID = updated
        }
    }

    private func animation(_ duration: Double) -> Animation? {
        reduceMotion ? nil : .smooth(duration: duration)
    }
}
