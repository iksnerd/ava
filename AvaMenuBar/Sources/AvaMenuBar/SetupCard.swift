import SwiftUI

/// Only while something is missing: a set-up Ava shows nothing here.
struct SetupCard: View {
    @ObservedObject var setup: SetupController

    var body: some View {
        switch setup.state {
        case .checking, .complete:
            EmptyView()
        case .incomplete:
            card {
                Text("Ava still needs its speech tools and voices: about 1.7 GB, a few minutes.")
                    .font(.callout)
                    .fixedSize(horizontal: false, vertical: true)
                if !setup.missing.isEmpty {
                    Text("Missing: " + setup.missing.joined(separator: ", "))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Button {
                    setup.setUp()
                } label: {
                    Label("Set up Ava", systemImage: "arrow.down.circle.fill")
                        .frame(maxWidth: .infinity)
                }
                .glassButton(prominent: true)
            }
        case .running:
            card {
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    Text("Setting up Ava…").font(.callout.weight(.medium))
                }
                Text(setup.progress)
                    .font(.caption.monospaced())
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Text("You can close this panel; setup keeps going.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        case .unavailable:
            card {
                Text(setup.failure ?? "The ava binary is missing from this app. Reinstall Ava.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        case .failed:
            card {
                if setup.needsHomebrew {
                    Text("Ava installs its tools with Homebrew, which isn't on this Mac yet.")
                        .font(.callout)
                        .fixedSize(horizontal: false, vertical: true)
                    Text("Open brew.sh, copy the one line it shows into Terminal, and press Return. When it finishes, click Try again.")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                    if let url = URL(string: "https://brew.sh") {
                        Link("Open brew.sh", destination: url).font(.callout)
                    }
                } else {
                    Text("Setup stopped: " + (setup.failure ?? "unknown error"))
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Button("Try again") { setup.setUp() }
                    .glassButton()
            }
        }
    }

    private func card<Content: View>(@ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            SectionTitle("Setup")
            content()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(10)
        .background(.quaternary.opacity(0.4), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
    }
}
