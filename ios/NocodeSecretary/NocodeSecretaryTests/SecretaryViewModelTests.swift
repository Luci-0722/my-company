import XCTest
@testable import NocodeSecretary

@MainActor
final class SecretaryViewModelTests: XCTestCase {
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
                avatarUrl: "/assets/office-sprites/character-style-03-standing.png"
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
        let snapshot = SecretarySnapshot.fixture()
        service.snapshots = [snapshot, snapshot]
        service.avatarData = Data([0x89, 0x50, 0x4E, 0x47])
        let viewModel = makeViewModel(
            service: service,
            store: FakeConnectionStore(configuration: .fixture())
        )

        await viewModel.refresh()
        await viewModel.refresh()

        XCTAssertEqual(service.fetchedAvatarURLs, [snapshot.secretary.avatarUrl])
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
        avatarUrl: String = "/assets/office-sprites/character-style-01-standing.png"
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
