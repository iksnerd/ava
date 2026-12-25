import SwiftUI

/// Which voice Ava speaks in, how fast and how loud.
struct VoiceSection: View {
    @EnvironmentObject private var settings: VoiceSettings

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            SectionTitle("Voice")

            HStack(spacing: 8) {
                Picker("Voice", selection: $settings.config.voice) {
                    ForEach(KokoroVoice.english, id: \.self) { voice in
                        Text(voice).tag(voice)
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
                .accessibilityLabel("Preview \(settings.config.voice) voice")
                .disabled(settings.config.muted)
                .help(settings.config.muted ? "Unmute to preview a voice" : "Preview \(settings.config.voice)")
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
        Speech.speak("This is the \(settings.config.voice) voice.", voice: settings.config.voice)
    }
}
