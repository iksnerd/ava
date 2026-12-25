import Foundation

/// Whether a newer Ava has been released. The bundled `ava` does the lookup
/// (`ava update --check`), so the app has no release logic of its own, and it
/// asks at most once a day.
@MainActor
final class UpdateChecker: ObservableObject {
    @Published private(set) var newVersion: String?
    private var lastAsked: Date?

    var releaseURL: URL? {
        newVersion.flatMap { URL(string: "https://github.com/iksnerd/ava/releases/tag/v\($0)") }
    }

    private struct Answer: Decodable {
        let latest: String
        let available: Bool
    }

    func checkIfDue() {
        if let lastAsked, Date().timeIntervalSince(lastAsked) < 24 * 60 * 60 { return }
        guard let binary = VoicePaths.dictateBinary else { return }
        lastAsked = Date()

        let task = Process()
        task.executableURL = URL(fileURLWithPath: binary)
        task.arguments = ["update", "--check", "--json"]
        task.environment = VoicePaths.hardenedEnvironment
        let output = Pipe()
        task.standardOutput = output
        task.standardError = FileHandle.nullDevice
        task.terminationHandler = { [weak self] finished in
            // The answer is one short line, far below the pipe's buffer, so
            // reading after exit cannot deadlock.
            let data = output.fileHandleForReading.readDataToEndOfFile()
            let answer = finished.terminationStatus == 0
                ? try? JSONDecoder().decode(Answer.self, from: data) : nil
            Task { @MainActor in
                guard let answer else {
                    // Offline or GitHub unreachable: ask again next time.
                    self?.lastAsked = nil
                    return
                }
                self?.newVersion = answer.available ? answer.latest : nil
            }
        }
        do { try task.run() } catch { lastAsked = nil }
    }
}
