import SwiftUI

/// App glyph, name, one line saying what Ava is doing, and the mute switch.
struct PanelHeader: View {
    @EnvironmentObject private var settings: VoiceSettings
    @EnvironmentObject private var activity: SpeechActivityMonitor
    @EnvironmentObject private var dictation: DictationController
    @ObservedObject var server: ServerController

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "waveform")
                .font(.body.weight(.bold))
                .foregroundStyle(.white)
                .frame(width: 32, height: 32)
                .background(Color.accentColor.gradient, in: RoundedRectangle(cornerRadius: 9, style: .continuous))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text("Ava").font(.headline)
                Text(status)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .accessibilityElement(children: .combine)
            Spacer()
            Button {
                toggleMute()
            } label: {
                Image(systemName: settings.config.muted ? "speaker.slash.fill" : "speaker.wave.2.fill")
                    .foregroundStyle(settings.config.muted ? Color.red : Color.primary)
                    .frame(width: 18, height: 18)
                    .accessibilityHidden(true)
            }
            .glassButton()
            .accessibilityLabel(settings.config.muted ? "Unmute Ava" : "Mute Ava")
            .help(
                settings.config.muted
                    ? "Unmute Ava. Hooks, Read Aloud, and Test/Preview are all silenced — this is the same switch as the \"Toggle Ava Mute\" Service"
                    : "Mute Ava. Silences Claude Code hooks, Read Aloud, and Test/Preview — also available system-wide as the \"Toggle Ava Mute\" Service"
            )
        }
    }

    private var status: String {
        if dictation.isRunning { return "Recording…" }
        if activity.isSpeaking { return "Speaking…" }
        if settings.config.muted { return "Muted" }
        if server.status == .stopped { return "Engine stopped" }
        return "Ready"
    }

    // Mirrors the "Toggle Ava Mute" Service (SpeechService.swift) —
    // both flip the same config.json field, so muting from either place
    // stays in sync (the Service's own writes are picked up here via
    // VoiceSettings' external-change poll).
    private func toggleMute() {
        settings.config.muted.toggle()
        if settings.config.muted { Speech.stop() }
    }
}
