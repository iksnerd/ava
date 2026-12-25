import SwiftUI

/// What Ava says when Claude Code finishes or needs attention. Collapsed
/// until asked for: these are set once.
struct ClaudeUpdatesSection: View {
    @EnvironmentObject private var settings: VoiceSettings
    @ObservedObject var ollama: OllamaStatus
    @State private var isExpanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            disclosureButton

            if isExpanded {
                limitRow(title: "On finish", keyPath: \.stopMaxChars, defaultValue: 600)
                    .help(
                        settings.config.llmSummary
                            ? "Target length for the LLM summary when Claude finishes responding — a soft budget given to the model, not a hard cutoff"
                            : "How long the spoken summary can be when Claude finishes responding, before it's cut off mid-sentence"
                    )
                limitRow(title: "Notification", keyPath: \.notifyMaxChars, defaultValue: 500)
                    .help("How long a spoken notification (permission prompts, waiting for input) can be, before it's cut off mid-sentence — always a hard cutoff, LLM summary doesn't apply here")

                HStack {
                    Text("LLM summary")
                        .accessibilityHidden(true)
                    Spacer()
                    Toggle("LLM summary", isOn: $settings.config.llmSummary)
                        .labelsHidden()
                        .toggleStyle(.switch)
                        .controlSize(.mini)
                }
                .help("Summarize long \"On finish\" messages with the local Ollama model \(settings.config.summaryModel) instead of a mid-sentence cutoff. Only applies to \"On finish\" — notifications are always truncated, never summarized.")

                // With Ollama down or the model unpulled, hooks quietly
                // truncate instead and nothing else says why.
                if settings.config.llmSummary, let problem = ollama.state.problem {
                    Text(problem)
                        .font(.caption)
                        .foregroundStyle(.orange)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    // A button, not DisclosureGroup, whose label is not clickable on macOS.
    private var disclosureButton: some View {
        Button {
            isExpanded.toggle()
        } label: {
            HStack {
                SectionTitle("Claude updates")
                Spacer()
                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .rotationEffect(.degrees(isExpanded ? 90 : 0))
                    .accessibilityHidden(true)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityValue(isExpanded ? "expanded" : "collapsed")
    }

    // Stored as <= 0 in config to mean "no limit" (read by hook-stop.sh /
    // hook-notify.sh as unlimited). The slider shows/edits `defaultValue`
    // while unlimited so it lands somewhere sane if the toggle is turned back off.
    private func limitRow(
        title: String, keyPath: WritableKeyPath<VoiceConfig, Int>, defaultValue: Int
    ) -> some View {
        let current = settings.config[keyPath: keyPath]
        let isUnlimited = current <= 0

        let valueBinding = Binding<Double>(
            get: { let v = settings.config[keyPath: keyPath]; return Double(v > 0 ? v : defaultValue) },
            set: { settings.config[keyPath: keyPath] = Int($0) }
        )
        let unlimitedBinding = Binding<Bool>(
            get: { settings.config[keyPath: keyPath] <= 0 },
            set: { on in settings.config[keyPath: keyPath] = on ? -1 : defaultValue }
        )

        return SliderRow(
            title: title, value: valueBinding, range: 100...1200,
            valueText: isUnlimited ? "No limit" : "\(current)",
            spokenLabel: "\(title) length limit",
            spokenValue: isUnlimited ? "no limit" : "\(current) characters",
            titleWidth: 76, isDisabled: isUnlimited
        ) {
            Toggle("∞", isOn: unlimitedBinding)
                .toggleStyle(.button)
                .controlSize(.small)
                .help(isUnlimited
                    ? "Currently unlimited: \(title.lowercased()) messages are spoken in full. Click to cap the length again."
                    : "Click for no length limit — \(title.lowercased()) messages get spoken in full instead of capped.")
                .accessibilityLabel("No length limit for \(title.lowercased())")
        }
    }
}
