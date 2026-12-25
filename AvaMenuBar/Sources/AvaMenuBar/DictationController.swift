import Foundation

/// Owns the dictation the panel started: a plain `ava` process, which records,
/// transcribes with whisper.cpp and pastes. It needs sox, whisper-cli and the
/// speech model, which Set up Ava installs.
@MainActor
final class DictationController: ObservableObject {
    /// True from launch until the process exits, transcription included.
    @Published private(set) var isRunning = false
    @Published private(set) var isStopRequested = false

    private var process: Process?

    func start() {
        guard process == nil else { return }
        guard let bin = VoicePaths.dictateBinary else {
            Speech.lastError = "Could not find the ava binary. Reinstall the app."
            return
        }
        let task = Process()
        task.executableURL = URL(fileURLWithPath: bin)
        task.environment = VoicePaths.hardenedEnvironment
        task.terminationHandler = { [weak self] _ in
            Task { @MainActor in self?.finish() }
        }
        do {
            try task.run()
            process = task
            isRunning = true
            Speech.lastError = nil
        } catch {
            // Dictation gives no other feedback: recording begins invisibly, so
            // a failure to launch looks like a working mic that heard nothing.
            Speech.lastError = "Could not start dictation: \(error.localizedDescription)"
        }
    }

    /// SIGINT ends the recording and ava transcribes what it has; one that
    /// lands during transcription changes nothing. Sent once only, because a
    /// second one cancels.
    func stop() {
        guard let process, !isStopRequested else { return }
        isStopRequested = true
        process.interrupt()
    }

    private func finish() {
        process = nil
        isRunning = false
        isStopRequested = false
    }
}
