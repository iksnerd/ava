import AppKit
import SwiftUI

@main
struct AvaMenuBarApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @StateObject private var settings = VoiceSettings()
    @StateObject private var activity = SpeechActivityMonitor()
    @StateObject private var dictation = DictationController()
    @StateObject private var updates = UpdateChecker()

    var body: some Scene {
        MenuBarExtra {
            SettingsView()
                .environmentObject(settings)
                .environmentObject(activity)
                .environmentObject(dictation)
                .environmentObject(updates)
        } label: {
            Label("Ava", systemImage: menuBarIcon)
        }
        .menuBarExtraStyle(.window)
    }

    private var menuBarIcon: String {
        // An open mic outranks the rest: speech queued behind a recording would
        // otherwise read as "speaking", and muted would hide that it is listening.
        if dictation.isRunning { return "mic.fill" }
        if settings.config.muted { return "speaker.slash.fill" }
        return activity.isSpeaking ? "waveform.circle.fill" : "waveform"
    }
}

/// `swift run` has no Info.plist/LSUIElement, so the Dock icon is hidden in
/// code too.
final class AppDelegate: NSObject, NSApplicationDelegate {
    private let speechService = SpeechService()

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)
        NSApp.servicesProvider = speechService
        // Forces macOS to re-scan Info.plist's NSServices now rather than
        // waiting for its own cache to notice — otherwise a freshly
        // (re)installed .app's Services-menu entry can take a while to
        // show up in other apps' right-click menus.
        NSUpdateDynamicServices()
    }
}
