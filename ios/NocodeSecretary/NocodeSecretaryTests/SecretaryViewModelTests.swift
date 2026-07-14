import XCTest
@testable import NocodeSecretary

@MainActor
final class SecretaryViewModelTests: XCTestCase {
    func testMessageFormatterRemovesLiteralMarkdownSyntax() {
        let formatted = MessageTextFormatter.attributedText(
            from: "| 优先级 | 缺口 |\n|:---:|:---|\n| **最痛** | 消息可靠性 |\n\n**重点**\n\n[查看详情](https://example.com)"
        )

        XCTAssertEqual(
            String(formatted.characters),
            "优先级 · 缺口\n最痛 · 消息可靠性\n\n重点\n\n查看详情"
        )
    }

    func testMessageFormatterPreservesPipesOutsideValidatedTablesAndCodeFences() {
        let content = "| 这不是 | 表格 |\n普通 | 管道\n```sh\n| cat | grep |\n|---|---|\n```"

        let formatted = MessageTextFormatter.attributedText(from: content)

        XCTAssertEqual(
            String(formatted.characters),
            "| 这不是 | 表格 |\n普通 | 管道\n| cat | grep |\n|---|---|"
        )
    }

    func testMessageFormatterKeepsEscapedPipeInsideValidatedTableCell() {
        let formatted = MessageTextFormatter.attributedText(
            from: "| 命令 | 说明 |\n|---|---|\n| `cat \\| grep` | 保留管道 |"
        )

        XCTAssertEqual(String(formatted.characters), "命令 · 说明\ncat | grep · 保留管道")
    }

    func testSendSuccessRecordsTrimmedContentClearsDraftAndRefreshesSnapshot() async throws {
        let service = FakeSecretaryService()
        service.snapshots = [.fixture(messages: [.assistant("收到，我马上整理。")])]
        let store = FakeConnectionStore(configuration: .fixture())
        let viewModel = makeViewModel(service: service, store: store)
        viewModel.draft = "  整理今日待办\n"

        await viewModel.send()

        XCTAssertEqual(service.sentContents, ["整理今日待办"])
        XCTAssertEqual(viewModel.draft, "")
        XCTAssertEqual(viewModel.messages.map(\.content), ["收到，我马上整理。"])
        XCTAssertEqual(service.fetchSnapshotCallCount, 1)
    }

    func testSendFailurePreservesDraftAndSetsDismissibleChineseAlert() async throws {
        let service = FakeSecretaryService()
        service.sendError = APIError.network
        let store = FakeConnectionStore(configuration: .fixture())
        let viewModel = makeViewModel(service: service, store: store)
        viewModel.draft = "  请继续跟进  "

        await viewModel.send()

        XCTAssertEqual(viewModel.draft, "  请继续跟进  ")
        XCTAssertEqual(viewModel.alertMessage, "网络连接失败，请检查网络后重试")

        viewModel.dismissAlert()
        XCTAssertNil(viewModel.alertMessage)
    }

    func testRefreshSyncsCurrentIdentityAndAuthenticatedAvatar() async throws {
        let service = FakeSecretaryService()
        let snapshot = SecretarySnapshot.fixture(
            secretary: .fixture(
                id: "secretary-current",
                name: "苏晚",
                title: "董事长秘书",
                avatarUrl: "/assets/office-sprites/characters/style-03/standing/character-style-03-standing.png"
            ),
            messages: [.assistant("董事长，下午好。")]
        )
        let avatarData = Data([0x89, 0x50, 0x4E, 0x47])
        service.snapshots = [snapshot]
        service.avatarData = avatarData
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )

        await viewModel.refresh()

        XCTAssertEqual(viewModel.profile, snapshot.secretary)
        XCTAssertEqual(viewModel.messages, snapshot.messages)
        XCTAssertEqual(viewModel.avatarData, avatarData)
        XCTAssertEqual(service.fetchedAvatarURLs, [snapshot.secretary.avatarUrl])
        XCTAssertTrue(viewModel.isConnected)
    }

    func testTestAndSavePersistsOnlyAfterSuccessfulSnapshotAndAvatar() async throws {
        let events = EventRecorder()
        let candidate = ConnectionConfiguration.fixture(server: "https://new.example.com")
        let service = FakeSecretaryService(events: events)
        service.snapshots = [.fixture()]
        service.avatarData = Data([0x89, 0x50, 0x4E, 0x47])
        let store = FakeConnectionStore(events: events)
        let viewModel = SecretaryViewModel(
            connectionStore: store,
            serviceFactory: { _ in service }
        )

        let saved = await viewModel.testAndSave(candidate)

        XCTAssertTrue(saved)
        XCTAssertEqual(store.savedConfigurations, [candidate])
        XCTAssertEqual(events.values, ["snapshot", "avatar", "save"])
        XCTAssertEqual(viewModel.configuration, candidate)
        XCTAssertFalse(viewModel.isSettingsPresented)
    }

    func testFailedTestConnectionPreservesOldConfiguration() async throws {
        let oldConfiguration = ConnectionConfiguration.fixture(server: "https://old.example.com")
        let candidate = ConnectionConfiguration.fixture(server: "https://new.example.com")
        let oldService = FakeSecretaryService()
        let candidateService = FakeSecretaryService()
        candidateService.fetchSnapshotError = APIError.network
        let store = FakeConnectionStore(configuration: oldConfiguration)
        let viewModel = SecretaryViewModel(
            connectionStore: store,
            serviceFactory: { configuration in
                configuration == candidate ? candidateService : oldService
            }
        )

        let saved = await viewModel.testAndSave(candidate)

        XCTAssertFalse(saved)
        XCTAssertEqual(viewModel.configuration, oldConfiguration)
        XCTAssertEqual(store.configuration, oldConfiguration)
        XCTAssertTrue(store.savedConfigurations.isEmpty)
        XCTAssertEqual(viewModel.alertMessage, "网络连接失败，请检查网络后重试")
    }

    func testOldInFlightRefreshCannotOverwriteNewConnection() async throws {
        let oldConfiguration = ConnectionConfiguration.fixture(server: "https://old.example.com")
        let candidate = ConnectionConfiguration.fixture(server: "https://new.example.com")
        let oldSnapshot = SecretarySnapshot.fixture(
            secretary: .fixture(id: "old-secretary", name: "旧秘书"),
            messages: [.assistant("旧服务器消息")]
        )
        let newSnapshot = SecretarySnapshot.fixture(
            secretary: .fixture(id: "new-secretary", name: "新秘书"),
            messages: [.assistant("新服务器消息")]
        )
        let refreshedNewSnapshot = SecretarySnapshot.fixture(
            secretary: newSnapshot.secretary,
            messages: [.assistant("新服务器刷新消息")]
        )
        let oldService = SuspendedSecretaryService()
        let candidateService = FakeSecretaryService()
        candidateService.snapshots = [newSnapshot, refreshedNewSnapshot]
        candidateService.avatarData = Data([0x89, 0x50, 0x4E, 0x47, 0x02])
        let viewModel = SecretaryViewModel(
            connectionStore: FakeConnectionStore(configuration: oldConfiguration),
            serviceFactory: { configuration in
                if configuration == candidate {
                    return candidateService
                }
                return oldService
            }
        )

        let oldRefresh = Task { await viewModel.refresh() }
        await oldService.waitUntilSnapshotRequested()
        let saved = await viewModel.testAndSave(candidate)
        await viewModel.refresh()
        await oldService.completeSnapshot(oldSnapshot)
        await oldRefresh.value

        XCTAssertTrue(saved)
        XCTAssertEqual(viewModel.configuration, candidate)
        XCTAssertEqual(viewModel.profile, newSnapshot.secretary)
        XCTAssertEqual(viewModel.messages, refreshedNewSnapshot.messages)
        XCTAssertEqual(viewModel.avatarData, candidateService.avatarData)
        XCTAssertTrue(viewModel.isConnected)
        XCTAssertEqual(candidateService.fetchSnapshotCallCount, 2)
    }

    func testPollOnceUsesRunningAndIdleCadenceWithoutSleeping() async throws {
        let service = FakeSecretaryService()
        service.snapshots = [
            .fixture(isRunning: true),
            .fixture(isRunning: false)
        ]
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )

        let runningInterval = await viewModel.pollOnce()
        let idleInterval = await viewModel.pollOnce()

        XCTAssertEqual(runningInterval, .seconds(2))
        XCTAssertEqual(idleInterval, .seconds(10))
        XCTAssertEqual(service.fetchSnapshotCallCount, 2)
    }

    func testStopPollingCancelsSuspendedSleeperAndDoesNotFetchAgain() async throws {
        let service = FakeSecretaryService()
        service.snapshots = [.fixture(isRunning: false), .fixture(isRunning: false)]
        let sleeper = PollSleeperProbe()
        let viewModel = SecretaryViewModel(
            connectionStore: FakeConnectionStore(configuration: .fixture()),
            serviceFactory: { _ in service },
            sleeper: { duration in
                try await sleeper.sleep(for: duration)
            }
        )

        viewModel.startPolling()
        await sleeper.waitUntilStarted()
        let durations = await sleeper.recordedDurations()
        XCTAssertEqual(service.fetchSnapshotCallCount, 1)
        XCTAssertEqual(durations, [.seconds(10)])

        viewModel.stopPolling()
        viewModel.stopPolling()
        await sleeper.waitUntilCancelled()
        for _ in 0..<5 {
            await Task.yield()
        }

        let cancellationCount = await sleeper.recordedCancellationCount()
        XCTAssertEqual(cancellationCount, 1)
        XCTAssertEqual(service.fetchSnapshotCallCount, 1)
    }

    func testBusySendShowsServerMessageAndRefreshesState() async throws {
        let service = FakeSecretaryService()
        service.sendError = APIError.busy("秘书正在处理上一条消息，请稍后再试")
        service.snapshots = [.fixture(isRunning: true)]
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )
        viewModel.draft = "继续整理"

        await viewModel.send()

        XCTAssertEqual(viewModel.alertMessage, "秘书正在处理上一条消息，请稍后再试")
        XCTAssertEqual(viewModel.draft, "继续整理")
        XCTAssertTrue(viewModel.isRunning)
        XCTAssertEqual(service.fetchSnapshotCallCount, 1)
    }

    func testRefreshKeepsAuthenticatedAvatarWhenURLIsUnchanged() async throws {
        let service = FakeSecretaryService()
        let initialSnapshot = SecretarySnapshot.fixture(messages: [.assistant("第一条")])
        let updatedSnapshot = SecretarySnapshot.fixture(messages: [.assistant("第二条")])
        service.snapshots = [initialSnapshot, updatedSnapshot]
        service.avatarData = Data([0x89, 0x50, 0x4E, 0x47])
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )

        await viewModel.refresh()
        await viewModel.refresh()

        XCTAssertEqual(service.fetchedAvatarURLs, [initialSnapshot.secretary.avatarUrl])
        XCTAssertEqual(viewModel.snapshot, updatedSnapshot)
        XCTAssertEqual(viewModel.messages.map(\.content), ["第二条"])
    }

    func testChangedAvatarFailureKeepsPreviousIdentitySetAndShowsManualAlert() async throws {
        let previousSnapshot = SecretarySnapshot.fixture(
            secretary: .fixture(
                id: "secretary-old",
                name: "苏晚",
                avatarUrl: "/assets/office-sprites/characters/style-01/standing/character-style-01-standing.png"
            ),
            messages: [.assistant("旧消息")]
        )
        let changedSnapshot = SecretarySnapshot.fixture(
            secretary: .fixture(
                id: "secretary-new",
                name: "林舟",
                avatarUrl: "/assets/office-sprites/characters/style-02/standing/character-style-02-standing.png"
            ),
            messages: [.assistant("新消息")]
        )
        let previousAvatarData = Data([0x89, 0x50, 0x4E, 0x47, 0x01])
        let service = FakeSecretaryService()
        service.snapshots = [previousSnapshot, changedSnapshot]
        service.avatarData = previousAvatarData
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )

        await viewModel.refresh()
        service.avatarError = APIError.network
        await viewModel.refresh()

        XCTAssertEqual(viewModel.snapshot, previousSnapshot)
        XCTAssertEqual(viewModel.profile, previousSnapshot.secretary)
        XCTAssertEqual(viewModel.messages, previousSnapshot.messages)
        XCTAssertEqual(viewModel.avatarData, previousAvatarData)
        XCTAssertTrue(viewModel.isConnected)
        XCTAssertEqual(viewModel.alertMessage, "网络连接失败，请检查网络后重试")
    }

    func testBackgroundPollChangedAvatarFailureKeepsPreviousIdentitySetWithoutAlert() async throws {
        let previousSnapshot = SecretarySnapshot.fixture(
            secretary: .fixture(
                avatarUrl: "/assets/office-sprites/characters/style-01/standing/character-style-01-standing.png"
            )
        )
        let changedSnapshot = SecretarySnapshot.fixture(
            secretary: .fixture(
                id: "secretary-new",
                name: "林舟",
                avatarUrl: "/assets/office-sprites/characters/style-02/standing/character-style-02-standing.png"
            )
        )
        let previousAvatarData = Data([0x89, 0x50, 0x4E, 0x47, 0x01])
        let service = FakeSecretaryService()
        service.snapshots = [previousSnapshot, changedSnapshot]
        service.avatarData = previousAvatarData
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )

        await viewModel.refresh()
        service.avatarError = APIError.network
        _ = await viewModel.pollOnce()

        XCTAssertEqual(viewModel.snapshot, previousSnapshot)
        XCTAssertEqual(viewModel.profile, previousSnapshot.secretary)
        XCTAssertEqual(viewModel.avatarData, previousAvatarData)
        XCTAssertTrue(viewModel.isConnected)
        XCTAssertNil(viewModel.alertMessage)
    }

    func testConnectionLoadFailureShowsDismissibleChineseAlertAndFirstRunSettings() async throws {
        let store = FakeConnectionStore()
        store.loadError = FakeStoreError.readFailed

        let viewModel = SecretaryViewModel(
            connectionStore: store,
            serviceFactory: { _ in FakeSecretaryService() }
        )

        XCTAssertNil(viewModel.configuration)
        XCTAssertTrue(viewModel.isSettingsPresented)
        XCTAssertEqual(viewModel.alertMessage, "读取连接配置失败，请重新配置连接")

        viewModel.dismissAlert()
        XCTAssertNil(viewModel.alertMessage)
    }

    func testSendBlocksWhitespaceAndRunningSnapshot() async throws {
        let service = FakeSecretaryService()
        service.snapshots = [.fixture(isRunning: true)]
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )
        viewModel.draft = "   \n"

        await viewModel.send()
        await viewModel.refresh()
        viewModel.draft = "重复发送"
        await viewModel.send()

        XCTAssertTrue(service.sentContents.isEmpty)
    }

    private func makeViewModel(
        service: FakeSecretaryService,
        store: FakeConnectionStore
    ) -> SecretaryViewModel {
        SecretaryViewModel(
            connectionStore: store,
            serviceFactory: { _ in service }
        )
    }
}

private final class FakeSecretaryService: SecretaryService, @unchecked Sendable {
    var snapshots: [SecretarySnapshot] = []
    var avatarData = Data()
    var fetchSnapshotError: Error?
    var sendError: Error?
    var avatarError: Error?
    private(set) var sentContents: [String] = []
    private(set) var fetchedAvatarURLs: [String] = []
    private(set) var fetchSnapshotCallCount = 0
    private let events: EventRecorder?

    init(events: EventRecorder? = nil) {
        self.events = events
    }

    func fetchSnapshot() async throws -> SecretarySnapshot {
        fetchSnapshotCallCount += 1
        events?.values.append("snapshot")
        if let fetchSnapshotError {
            throw fetchSnapshotError
        }
        return snapshots.isEmpty ? .fixture() : snapshots.removeFirst()
    }

    func sendMessage(content: String) async throws -> MessageDelivery {
        sentContents.append(content)
        if let sendError {
            throw sendError
        }
        return MessageDelivery(message: .user(content), run: nil)
    }

    func fetchAvatarData(avatarUrl: String) async throws -> Data {
        fetchedAvatarURLs.append(avatarUrl)
        events?.values.append("avatar")
        if let avatarError {
            throw avatarError
        }
        return avatarData
    }
}

private final class SuspendedSecretaryService: SecretaryService, @unchecked Sendable {
    private let gate = SnapshotGate()

    func fetchSnapshot() async throws -> SecretarySnapshot {
        await gate.fetch()
    }

    func sendMessage(content: String) async throws -> MessageDelivery {
        MessageDelivery(message: .user(content), run: nil)
    }

    func fetchAvatarData(avatarUrl: String) async throws -> Data {
        Data([0x89, 0x50, 0x4E, 0x47, 0x01])
    }

    func waitUntilSnapshotRequested() async {
        await gate.waitUntilStarted()
    }

    func completeSnapshot(_ snapshot: SecretarySnapshot) async {
        await gate.complete(snapshot)
    }
}

private actor SnapshotGate {
    private var started = false
    private var startedWaiters: [CheckedContinuation<Void, Never>] = []
    private var resultContinuation: CheckedContinuation<SecretarySnapshot, Never>?

    func fetch() async -> SecretarySnapshot {
        started = true
        let waiters = startedWaiters
        startedWaiters.removeAll()
        waiters.forEach { $0.resume() }
        return await withCheckedContinuation { continuation in
            resultContinuation = continuation
        }
    }

    func waitUntilStarted() async {
        guard !started else {
            return
        }
        await withCheckedContinuation { continuation in
            startedWaiters.append(continuation)
        }
    }

    func complete(_ snapshot: SecretarySnapshot) {
        resultContinuation?.resume(returning: snapshot)
        resultContinuation = nil
    }
}

private final class FakeConnectionStore: ConnectionStoring {
    var configuration: ConnectionConfiguration?
    var loadError: Error?
    private(set) var savedConfigurations: [ConnectionConfiguration] = []
    private let events: EventRecorder?

    init(configuration: ConnectionConfiguration? = nil, events: EventRecorder? = nil) {
        self.configuration = configuration
        self.events = events
    }

    func load() throws -> ConnectionConfiguration? {
        if let loadError {
            throw loadError
        }
        return configuration
    }

    func save(_ configuration: ConnectionConfiguration) throws {
        events?.values.append("save")
        savedConfigurations.append(configuration)
        self.configuration = configuration
    }

    func clear() throws {
        configuration = nil
    }
}

private enum FakeStoreError: Error {
    case readFailed
}

private final class EventRecorder {
    var values: [String] = []
}

private actor PollSleeperProbe {
    private var durations: [Duration] = []
    private var cancellationCount = 0
    private var startedWaiters: [CheckedContinuation<Void, Never>] = []
    private var cancelledWaiters: [CheckedContinuation<Void, Never>] = []

    func sleep(for duration: Duration) async throws {
        durations.append(duration)
        let waiters = startedWaiters
        startedWaiters.removeAll()
        waiters.forEach { $0.resume() }

        do {
            try await Task.sleep(for: .seconds(3_600))
        } catch {
            cancellationCount += 1
            let waiters = cancelledWaiters
            cancelledWaiters.removeAll()
            waiters.forEach { $0.resume() }
            throw error
        }
    }

    func waitUntilStarted() async {
        guard durations.isEmpty else {
            return
        }
        await withCheckedContinuation { continuation in
            startedWaiters.append(continuation)
        }
    }

    func waitUntilCancelled() async {
        guard cancellationCount == 0 else {
            return
        }
        await withCheckedContinuation { continuation in
            cancelledWaiters.append(continuation)
        }
    }

    func recordedDurations() -> [Duration] {
        durations
    }

    func recordedCancellationCount() -> Int {
        cancellationCount
    }
}

private extension ConnectionConfiguration {
    static func fixture(server: String = "https://secretary.example.com") -> ConnectionConfiguration {
        ConnectionConfiguration(
            serverURL: URL(string: server)!,
            mobileToken: "mobile-token",
            cloudflareClientID: "",
            cloudflareClientSecret: ""
        )
    }
}

private extension SecretaryProfile {
    static func fixture(
        id: String = "secretary-1",
        name: String = "苏晚",
        title: String = "董事长秘书",
        avatarUrl: String = "/assets/office-sprites/characters/style-01/standing/character-style-01-standing.png"
    ) -> SecretaryProfile {
        SecretaryProfile(
            id: id,
            name: name,
            title: title,
            appearance: "style-01",
            avatarUrl: avatarUrl
        )
    }
}

private extension SecretarySnapshot {
    static func fixture(
        secretary: SecretaryProfile = .fixture(),
        messages: [ChatMessage] = [],
        isRunning: Bool = false
    ) -> SecretarySnapshot {
        SecretarySnapshot(
            conversationId: "conversation-1",
            secretary: secretary,
            messages: messages,
            isRunning: isRunning
        )
    }
}

private extension ChatMessage {
    static func assistant(_ content: String) -> ChatMessage {
        ChatMessage(
            id: UUID().uuidString,
            role: .assistant,
            content: content,
            createdAt: "2026-07-10T06:18:00Z"
        )
    }

    static func user(_ content: String) -> ChatMessage {
        ChatMessage(
            id: UUID().uuidString,
            role: .user,
            content: content,
            createdAt: "2026-07-10T06:19:00Z"
        )
    }
}
