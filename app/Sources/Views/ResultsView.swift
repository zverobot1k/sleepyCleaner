import SwiftUI

/// Results screen: sidebar with sections and sizes, detail column with risk
/// tiles, findings list and a floating inspector. The helper process is
/// already gone by now.
struct ResultsView: View {
    @Environment(AppModel.self) private var model

    @State private var filter: SidebarFilter? = .all
    @State private var riskFilter: Risk?
    @State private var selectedItemID: String?
    @State private var showAllInaccessible = false

    var body: some View {
        let data = ResultsViewData(state: model.state)
        NavigationSplitView {
            sidebar(data)
        } detail: {
            ResultsDetailView(
                data: data,
                filter: filter ?? .all,
                riskFilter: $riskFilter,
                selectedItemID: $selectedItemID,
                showAllInaccessible: $showAllInaccessible,
                onRescan: { model.startScan() }
            )
        }
        .navigationSplitViewStyle(.balanced)
    }

    // MARK: - Sidebar

    private func sidebar(_ data: ResultsViewData) -> some View {
        VStack(spacing: 0) {
            sidebarSummary(data)
            List(selection: $filter) {
                Section(L10n.string("results.sidebar.overview")) {
                    SidebarRow(
                        title: L10n.string("results.sidebar.all"),
                        systemImage: "square.grid.2x2.fill",
                        tint: .accentColor,
                        count: data.itemCount,
                        bytes: data.totalBytes
                    )
                    .tag(SidebarFilter.all)
                }
                Section(L10n.string("results.sidebar.sections")) {
                    ForEach(data.categories) { category in
                        SidebarRow(
                            title: category.category.title,
                            systemImage: category.category.symbolName,
                            tint: category.category.tint,
                            count: category.items.count,
                            bytes: category.totalBytes
                        )
                        .tag(SidebarFilter.category(category.category))
                    }
                }
            }
            .listStyle(.sidebar)
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            GlassEffectContainer(spacing: 12) {
                Button {
                    model.startScan()
                } label: {
                    Label(L10n.string("results.rescan"), systemImage: "arrow.clockwise")
                        .font(.body.weight(.semibold))
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.glass)
                .controlSize(.large)
            }
            .padding(.horizontal, 14)
            .padding(.top, 8)
            .padding(.bottom, 14)
        }
        .navigationSplitViewColumnWidth(min: 250, ideal: 280, max: 330)
    }

    private func sidebarSummary(_ data: ResultsViewData) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(L10n.string("results.canFree"))
                .font(.caption.weight(.medium))
                .foregroundStyle(.secondary)
            Text(DisplayFormat.bytes(data.safeFreeableBytes))
                .font(.system(size: 30, weight: .bold, design: .rounded))
                .monospacedDigit()
                .lineLimit(1)
                .minimumScaleFactor(0.6)
            Text("\(L10n.string("results.totalFound")): \(DisplayFormat.bytes(data.totalBytes))")
                .font(.caption)
                .foregroundStyle(.secondary)
                .monospacedDigit()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 18)
        .padding(.top, 12)
        .padding(.bottom, 10)
    }
}
