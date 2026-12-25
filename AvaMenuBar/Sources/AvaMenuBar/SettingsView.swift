import SwiftUI

struct SettingsView: View {
    @EnvironmentObject private var settings: VoiceSettings
    @EnvironmentObject private var activity: SpeechActivityMonitor
    @EnvironmentObject private var dictation: DictationController
    @EnvironmentObject private var updates: UpdateChecker
    @StateObject private var server = ServerController()
    @StateObject private var ollama = OllamaStatus()
    @StateObject private var setup = SetupController()

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            PanelHeader(server: server)
            updateNotice
            SetupCard(setup: setup)
            errorBanner
            dictationButtons
            VoiceSection().panelCard()
            ClaudeUpdatesSection(ollama: ollama).panelCard()
            PanelFooter(server: server)
        }
        .padding(14)
        .frame(width: 300)
        // The system glass takes its brightness from whatever is behind the
        // panel: over a black window it turns mid-grey under dark text. This
        // keeps text readable in both appearances and lets some glass through.
        .background(Color(nsColor: .windowBackgroundColor).opacity(0.75))
        .onAppear {
            ollama.track(enabled: settings.config.llmSummary, model: settings.config.summaryModel)
            updates.checkIfDue()
        }
        .onChange(of: settings.config.llmSummary) { on in
            ollama.track(enabled: on, model: settings.config.summaryModel)
        }
        .onChange(of: settings.config.summaryModel) { model in
            ollama.track(enabled: settings.config.llmSummary, model: model)
        }
    }

    @ViewBuilder
    private var updateNotice: some View {
        if let version = updates.newVersion, let url = updates.releaseURL {
            HStack {
                Text("Ava \(version) is available").font(.callout)
                Spacer()
                Link("Download", destination: url).font(.callout.weight(.medium))
            }
            .panelCard()
        }
    }

    private var dictationButtons: some View {
        GlassGroup {
            VStack(spacing: 8) {
                Button {
                    dictation.isRunning ? dictation.stop() : dictation.start()
                } label: {
                    Label(
                        dictation.isRunning ? "Stop" : "Dictate",
                        systemImage: dictation.isRunning ? "stop.fill" : "mic.fill"
                    )
                    .frame(maxWidth: .infinity)
                }
                .glassButton(prominent: setup.state != .incomplete)
                .controlSize(.large)
                .disabled(VoicePaths.dictateBinary == nil || dictation.isStopRequested)
                .help(dictateHelp)

                if activity.isSpeaking {
                    Button(role: .destructive) {
                        Speech.stop()
                    } label: {
                        Label("Stop Speaking", systemImage: "stop.fill")
                            .frame(maxWidth: .infinity)
                    }
                    .glassButton()
                    .controlSize(.large)
                }
            }
        }
    }

    private var dictateHelp: String {
        if VoicePaths.dictateBinary == nil {
            return "ava binary not found — run `make build` (or `make install-bin`) in the repo"
        }
        return dictation.isRunning
            ? "Stop recording and transcribe what was said"
            : "Record, transcribe, and paste at your cursor"
    }

    /// The last thing asked for that failed. Shown under the header so it is
    /// read first, and only when there is something to say.
    @ViewBuilder
    private var errorBanner: some View {
        if let message = server.lastError ?? Speech.lastError {
            HStack(alignment: .top, spacing: 6) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.caption)
                    .foregroundStyle(.orange)
                Text(message)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 0)
            }
            .padding(8)
            .background(Color.orange.opacity(0.1), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Error: \(message)")
        }
    }
}
