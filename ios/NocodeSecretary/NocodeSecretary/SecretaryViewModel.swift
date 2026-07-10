import Combine
import Foundation

@MainActor
final class SecretaryViewModel: ObservableObject {
    typealias ServiceFactory = @MainActor (ConnectionConfiguration) -> any SecretaryService
    typealias Sleeper = @Sendable (Duration) async throws -> Void

    @Published private(set) var configuration: ConnectionConfiguration?
    @Published private(set) var snapshot: SecretarySnapshot?
    @Published private(set) var messages: [ChatMessage] = []
    @Published private(set) var profile: SecretaryProfile?
    @Published private(set) var avatarData: Data?
    @Published var draft = ""
    @Published private(set) var isLoading = false
    @Published private(set) var isSending = false
    @Published private(set) var isConnected = false
    @Published private(set) var isTestingConnection = false
    @Published var alertMessage: String?
    @Published var isSettingsPresented = false

    private let connectionStore: any ConnectionStoring
    private let serviceFactory: ServiceFactory
    private let sleeper: Sleeper
    private var service: (any SecretaryService)?
    private var pollingTask: Task<Void, Never>?
    private var connectionGeneration = 0
    private var loadingGeneration: Int?

    var isRunning: Bool {
        snapshot?.isRunning == true
    }

    var canSend: Bool {
        !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            && !isSending
            && !isRunning
    }

    var requiresConnection: Bool {
        configuration == nil
    }

    init(
        connectionStore: any ConnectionStoring = ConnectionStore(),
        serviceFactory: @escaping ServiceFactory = { SecretaryAPIClient(configuration: $0) },
        sleeper: @escaping Sleeper = { duration in
            try await Task.sleep(for: duration)
        }
    ) {
        self.connectionStore = connectionStore
        self.serviceFactory = serviceFactory
        self.sleeper = sleeper

        do {
            let storedConfiguration = try connectionStore.load()
            configuration = storedConfiguration
            if let storedConfiguration {
                service = serviceFactory(storedConfiguration)
            } else {
                isSettingsPresented = true
            }
        } catch {
            isSettingsPresented = true
            alertMessage = "读取连接配置失败，请重新配置连接"
        }
    }

    deinit {
        pollingTask?.cancel()
    }

    func dismissAlert() {
        alertMessage = nil
    }

    func presentSettings() {
        isSettingsPresented = true
    }

    func dismissSettings() {
        guard configuration != nil else {
            return
        }
        isSettingsPresented = false
    }

    func refresh() async {
        await refresh(showErrors: true)
    }

    @discardableResult
    func pollOnce() async -> Duration {
        await refresh(showErrors: false)
        return isRunning ? .seconds(2) : .seconds(10)
    }

    func startPolling() {
        guard pollingTask == nil else {
            return
        }
        pollingTask = Task { [weak self] in
            while !Task.isCancelled {
                guard let self else {
                    return
                }
                let interval = await self.pollOnce()
                do {
                    try await self.sleeper(interval)
                } catch {
                    return
                }
            }
        }
    }

    func stopPolling() {
        pollingTask?.cancel()
        pollingTask = nil
    }

    func send() async {
        let trimmedContent = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard
            !trimmedContent.isEmpty,
            !isSending,
            !isRunning,
            let service
        else {
            return
        }
        let requestGeneration = connectionGeneration

        isSending = true
        defer { isSending = false }
        do {
            _ = try await service.sendMessage(content: trimmedContent)
            guard requestGeneration == connectionGeneration else {
                return
            }
            draft = ""
            await refresh(showErrors: true)
        } catch let APIError.busy(message) {
            guard requestGeneration == connectionGeneration else {
                return
            }
            alertMessage = message
            await refresh(showErrors: false)
        } catch {
            guard requestGeneration == connectionGeneration else {
                return
            }
            alertMessage = userMessage(for: error)
        }
    }

    func sendQuickCommand(_ command: String) async {
        guard !isSending, !isRunning else {
            return
        }
        draft = command
        await send()
    }

    @discardableResult
    func testAndSave(_ candidate: ConnectionConfiguration) async -> Bool {
        guard !isTestingConnection else {
            return false
        }
        isTestingConnection = true
        defer { isTestingConnection = false }

        do {
            try candidate.validate()
            let candidateService = serviceFactory(candidate)
            let candidateSnapshot = try await candidateService.fetchSnapshot()
            let candidateAvatarData = try await candidateService.fetchAvatarData(
                avatarUrl: candidateSnapshot.secretary.avatarUrl
            )
            try connectionStore.save(candidate)

            stopPolling()
            connectionGeneration &+= 1
            loadingGeneration = nil
            isLoading = false
            configuration = candidate
            service = candidateService
            apply(candidateSnapshot)
            avatarData = candidateAvatarData
            isConnected = true
            isSettingsPresented = false
            alertMessage = nil
            return true
        } catch {
            alertMessage = userMessage(for: error)
            return false
        }
    }

    func clearConnection() {
        do {
            try connectionStore.clear()
            stopPolling()
            connectionGeneration &+= 1
            loadingGeneration = nil
            isLoading = false
            configuration = nil
            service = nil
            snapshot = nil
            messages = []
            profile = nil
            avatarData = nil
            isConnected = false
            isSettingsPresented = true
        } catch {
            alertMessage = "清除连接失败，请重试"
        }
    }

    private func refresh(showErrors: Bool) async {
        let requestGeneration = connectionGeneration
        guard let service, loadingGeneration != requestGeneration else {
            return
        }
        loadingGeneration = requestGeneration
        isLoading = true
        defer {
            if loadingGeneration == requestGeneration {
                loadingGeneration = nil
                isLoading = false
            }
        }

        do {
            let currentSnapshot = try await service.fetchSnapshot()
            guard requestGeneration == connectionGeneration else {
                return
            }
            let previousAvatarURL = profile?.avatarUrl
            let shouldReloadAvatar = avatarData == nil
                || previousAvatarURL != currentSnapshot.secretary.avatarUrl

            isConnected = true
            if shouldReloadAvatar {
                do {
                    let currentAvatarData = try await service.fetchAvatarData(
                        avatarUrl: currentSnapshot.secretary.avatarUrl
                    )
                    guard requestGeneration == connectionGeneration else {
                        return
                    }
                    apply(currentSnapshot)
                    avatarData = currentAvatarData
                } catch {
                    guard requestGeneration == connectionGeneration else {
                        return
                    }
                    if showErrors {
                        alertMessage = userMessage(for: error)
                    }
                }
            } else {
                apply(currentSnapshot)
            }
        } catch {
            guard requestGeneration == connectionGeneration else {
                return
            }
            isConnected = false
            if showErrors {
                alertMessage = userMessage(for: error)
            }
        }
    }

    private func apply(_ currentSnapshot: SecretarySnapshot) {
        snapshot = currentSnapshot
        messages = currentSnapshot.messages
        profile = currentSnapshot.secretary
    }

    private func userMessage(for error: Error) -> String {
        if let apiError = error as? APIError {
            return apiError.localizedDescription
        }
        if let connectionError = error as? ConnectionStoreError {
            return connectionError.localizedDescription
        }
        return "操作失败，请稍后重试"
    }
}
