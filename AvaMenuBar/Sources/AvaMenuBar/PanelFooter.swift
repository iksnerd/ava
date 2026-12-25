import AppKit
import SwiftUI

/// The speech engine's state with its Start/Stop button, and the rarely used
/// actions behind an overflow menu.
struct PanelFooter: View {
    @EnvironmentObject private var settings: VoiceSettings
    @ObservedObject var server: ServerController

    var body: some View {
        HStack(spacing: 8) {
            HStack(spacing: 6) {
                Circle()
                    .fill(statusColor)
                    .frame(width: 7, height: 7)
                    .accessibilityHidden(true)
                Text(statusText)
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
            .accessibilityElement(children: .combine)
            .help(
                server.status == .stopped && !settings.config.engineAutoStart
                    ? "Hooks won't auto-restart the server until you press Start."
                    : "The mlx-engine server that speaks in the Kokoro voices"
            )

            Button(server.status == .running ? "Stop" : "Start") {
                server.status == .running ? server.stop() : server.start()
            }
            .glassButton()
            .controlSize(.small)
            .disabled(server.status == .starting || server.status == .stopping)
            .accessibilityLabel(server.status == .running ? "Stop engine" : "Start engine")
            .help(
                server.status == .running
                    ? "Stopping also keeps Claude Code hooks from silently restarting it, until you press Start again"
                    : "Start again to let Claude Code hooks auto-start the server on demand"
            )

            Spacer()

            Menu {
                Button("Speak a Test Phrase") { runTest() }
                    .disabled(settings.config.muted)
                // macOS has no deep link to Keyboard Shortcuts → Services.
                Button("Keyboard Settings…") { openKeyboardSettings() }
                Divider()
                Button("Quit Ava") { NSApp.terminate(nil) }
            } label: {
                Image(systemName: "ellipsis")
            }
            .glassMenu()
            .fixedSize()
            .accessibilityLabel("More")
            .help(
                "Test phrase, Keyboard Settings and Quit. In Keyboard Settings, open Keyboard Shortcuts → Services to enable \"Toggle Ava Mute\" and \"Read Aloud with Ava\" and optionally bind each to a global shortcut"
            )
        }
    }

    private var statusColor: Color {
        switch server.status {
        case .running: return .green
        case .starting, .stopping: return .orange
        case .stopped, .unknown: return .gray
        }
    }

    private var statusText: String {
        switch server.status {
        case .running: return "Engine running"
        case .stopped: return "Engine stopped"
        case .starting: return "Engine starting…"
        case .stopping: return "Engine stopping…"
        case .unknown: return "Checking engine…"
        }
    }

    private func runTest() {
        settings.saveNow()
        Speech.speak("This is Ava, speaking at the current speed, volume, and voice settings.")
    }

    // No anchor fragment (?Shortcuts, ?KeyboardShortcuts, ?Services) reliably
    // lands on the Keyboard Shortcuts screen as of macOS 26 — all three were
    // tried and each fell back to the pane's default view ("Modifier Keys"),
    // confirmed via `log stream` showing `OpenBundleArguments skipReveal:true`
    // for the request (i.e. the anchor wasn't recognized, so it didn't
    // navigate anywhere in particular). Rather than ship a link that
    // confidently lands on the wrong screen, this just opens the Keyboard
    // pane itself — the menu's tooltip tells the user the one extra click.
    private func openKeyboardSettings() {
        guard let url = URL(string: "x-apple.systempreferences:com.apple.preference.keyboard") else {
            return
        }
        NSWorkspace.shared.open(url)
    }
}
