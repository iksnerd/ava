import SwiftUI

/// Which voice Ava speaks in, how fast and how loud.
struct VoiceSection: View {
    @EnvironmentObject private var settings: VoiceSettings

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            SectionTitle("Voice")

            HStack(spacing: 8) {
                Picker("Voice", selection: $settings.config.voice) {
                    ForEach(KokoroVoice.groups, id: \.prefix) { group in
                        Section(group.title) {
                            ForEach(KokoroVoice.english.filter { $0.hasPrefix(group.prefix) }, id: \.self) { voice in
                                Text(KokoroVoice.name(voice)).tag(voice)
                            }
                        }
                    }
                    // A voice set by hand in config.json still has to show.
                    if !KokoroVoice.english.contains(settings.config.voice) {
                        Text(settings.config.voice).tag(settings.config.voice)
                    }
                }
                .labelsHidden()
                .frame(maxWidth: .infinity, alignment: .leading)

                Button {
                    previewVoice()
                } label: {
                    Image(systemName: "play.fill")
                        .accessibilityHidden(true)
                }
                .glassButton()
                .accessibilityLabel("Preview \(KokoroVoice.name(settings.config.voice)) voice")
                .disabled(settings.config.muted)
                .help(settings.config.muted ? "Unmute to preview a voice" : "Preview \(KokoroVoice.name(settings.config.voice))")
            }

            SliderRow(
                title: "Speed", value: $settings.config.speed, range: 0.5...2.5,
                valueText: String(format: "%.2fx", settings.config.speed),
                spokenLabel: "Speed",
                spokenValue: String(format: "%.2f times", settings.config.speed)
            ) { EmptyView() }

            SliderRow(
                title: "Volume", value: $settings.config.volume, range: 0...1,
                valueText: String(format: "%.0f%%", settings.config.volume * 100),
                spokenLabel: "Volume",
                spokenValue: String(format: "%.0f percent", settings.config.volume * 100)
            ) { EmptyView() }

            if settings.config.volume == 0 && !settings.config.muted {
                Label("Nothing will be audible", systemImage: "exclamationmark.triangle.fill")
                    .font(.caption)
                    .foregroundStyle(.orange)
                    .help("Volume is at zero, so nothing will be audible even though Mute is off.")
            }
        }
    }

    private func previewVoice() {
        settings.saveNow()
        Speech.speak("This is the \(KokoroVoice.name(settings.config.voice)) voice.", voice: settings.config.voice)
    }
}
