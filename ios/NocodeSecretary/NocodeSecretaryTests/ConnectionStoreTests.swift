import XCTest
import Security
@testable import NocodeSecretary

final class ConnectionStoreTests: XCTestCase {
    func testKeychainStoreSupportsConnectionSecretLifecycle() throws {
        let service = "ConnectionStoreTests.\(UUID().uuidString)"
        let store = KeychainStore(service: service)
        let keys = [
            ConnectionStore.mobileTokenKey,
            ConnectionStore.cloudflareClientIDKey,
            ConnectionStore.cloudflareClientSecretKey
        ]
        defer {
            for key in keys {
                try? store.removeValue(forKey: key)
            }
        }

        for (index, key) in keys.enumerated() {
            XCTAssertNil(try store.value(forKey: key))

            try store.set("", forKey: key)
            XCTAssertEqual(try store.value(forKey: key), "")

            let initialValue = "initial-\(index)"
            try store.set(initialValue, forKey: key)
            XCTAssertEqual(try store.value(forKey: key), initialValue)

            let updatedValue = "updated-\(index)"
            try store.set(updatedValue, forKey: key)
            XCTAssertEqual(try store.value(forKey: key), updatedValue)
#if os(iOS)
            XCTAssertEqual(
                try keychainAccessibility(service: service, account: key),
                kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly as String
            )
#endif
        }

        for key in keys {
            try store.removeValue(forKey: key)
            XCTAssertNil(try store.value(forKey: key))
        }
    }

    func testKeychainStoreThrowsForInvalidUTF8Data() throws {
        let service = "ConnectionStoreInvalidUTF8.\(UUID().uuidString)"
        let account = ConnectionStore.mobileTokenKey
        let store = KeychainStore(service: service)
        defer { try? store.removeValue(forKey: account) }
        let item: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecValueData as String: Data([0xFF]),
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        ]
        XCTAssertEqual(SecItemAdd(item as CFDictionary, nil), errSecSuccess)

        XCTAssertThrowsError(try store.value(forKey: account)) { error in
            XCTAssertTrue(error is SecretStoreError)
            XCTAssertEqual(error.localizedDescription, "安全凭据操作失败，请稍后重试")
        }
    }

    func testSaveAndClearUseDefaultsAndSecretStore() throws {
        let suiteName = "ConnectionStoreTests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }
        let secrets = FakeSecretStore()
        let store = ConnectionStore(defaults: defaults, secretStore: secrets)
        let configuration = ConnectionConfiguration(
            serverURL: try XCTUnwrap(URL(string: "https://secretary.example.com/")),
            mobileToken: "mobile-token",
            cloudflareClientID: "client-id",
            cloudflareClientSecret: "client-secret"
        )

        try store.save(configuration)

        XCTAssertEqual(defaults.string(forKey: ConnectionStore.serverURLKey), "https://secretary.example.com/")
        XCTAssertEqual(secrets.values[ConnectionStore.mobileTokenKey], "mobile-token")
        XCTAssertEqual(secrets.values[ConnectionStore.cloudflareClientIDKey], "client-id")
        XCTAssertEqual(secrets.values[ConnectionStore.cloudflareClientSecretKey], "client-secret")
        XCTAssertEqual(try store.load(), configuration)

        try store.clear()

        XCTAssertNil(defaults.string(forKey: ConnectionStore.serverURLKey))
        XCTAssertTrue(secrets.values.isEmpty)
        XCTAssertEqual(
            secrets.removedKeys,
            [
                ConnectionStore.mobileTokenKey,
                ConnectionStore.cloudflareClientIDKey,
                ConnectionStore.cloudflareClientSecretKey
            ]
        )
        XCTAssertNil(try store.load())
    }

    func testLoadMapsMissingSecretsToEmptyStrings() throws {
        let suiteName = "ConnectionStoreMissingSecrets.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }
        defaults.set("https://secretary.example.com/", forKey: ConnectionStore.serverURLKey)
        let store = ConnectionStore(defaults: defaults, secretStore: FakeSecretStore())

        XCTAssertEqual(
            try store.load(),
            ConnectionConfiguration(
                serverURL: try XCTUnwrap(URL(string: "https://secretary.example.com/")),
                mobileToken: "",
                cloudflareClientID: "",
                cloudflareClientSecret: ""
            )
        )
    }

    func testLoadSurfacesSecretReadFailure() throws {
        let suiteName = "ConnectionStoreLoadReadFailure.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }
        defaults.set("https://secretary.example.com/", forKey: ConnectionStore.serverURLKey)
        let secrets = FakeSecretStore()
        let failure = SecretOperation.read(key: ConnectionStore.mobileTokenKey, attempt: 1)
        secrets.failingOperations = [failure]
        let store = ConnectionStore(defaults: defaults, secretStore: secrets)

        XCTAssertThrowsError(try store.load()) { error in
            XCTAssertEqual(error as? FakeSecretStoreError, .operation(failure))
        }
        XCTAssertEqual(defaults.string(forKey: ConnectionStore.serverURLKey), "https://secretary.example.com/")
    }

    func testSaveSnapshotReadFailurePerformsNoWritesOrRemovals() throws {
        let keys = [
            ConnectionStore.mobileTokenKey,
            ConnectionStore.cloudflareClientIDKey,
            ConnectionStore.cloudflareClientSecretKey
        ]
        for failingKey in keys {
            let suiteName = "ConnectionStoreSnapshotReadFailure.\(failingKey).\(UUID().uuidString)"
            let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
            defer { defaults.removePersistentDomain(forName: suiteName) }
            defaults.set("https://previous.example.com/", forKey: ConnectionStore.serverURLKey)
            let secrets = FakeSecretStore()
            let previousValues = [
                ConnectionStore.mobileTokenKey: "previous-token",
                ConnectionStore.cloudflareClientIDKey: "previous-client-id",
                ConnectionStore.cloudflareClientSecretKey: "previous-client-secret"
            ]
            secrets.values = previousValues
            let failure = SecretOperation.read(key: failingKey, attempt: 1)
            secrets.failingOperations = [failure]
            let store = ConnectionStore(defaults: defaults, secretStore: secrets)
            let replacement = ConnectionConfiguration(
                serverURL: try XCTUnwrap(URL(string: "https://replacement.example.com/")),
                mobileToken: "replacement-token",
                cloudflareClientID: "replacement-client-id",
                cloudflareClientSecret: "replacement-client-secret"
            )

            XCTAssertThrowsError(try store.save(replacement)) { error in
                XCTAssertEqual(error as? FakeSecretStoreError, .operation(failure))
            }

            XCTAssertTrue(secrets.operations.allSatisfy(\.isRead), "failingKey=\(failingKey)")
            XCTAssertEqual(secrets.values, previousValues, "failingKey=\(failingKey)")
            XCTAssertEqual(
                defaults.string(forKey: ConnectionStore.serverURLKey),
                "https://previous.example.com/",
                "failingKey=\(failingKey)"
            )
        }
    }

    func testSaveRollsBackURLAndAllSecretsWhenAnySecretWriteFails() throws {
        let keys = [
            ConnectionStore.mobileTokenKey,
            ConnectionStore.cloudflareClientIDKey,
            ConnectionStore.cloudflareClientSecretKey
        ]
        for failingKey in keys {
            let suiteName = "ConnectionStoreSaveFailure.\(failingKey).\(UUID().uuidString)"
            let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
            defer { defaults.removePersistentDomain(forName: suiteName) }
            defaults.set("https://previous.example.com/", forKey: ConnectionStore.serverURLKey)
            let secrets = FakeSecretStore()
            let previousValues = [
                ConnectionStore.mobileTokenKey: "previous-token",
                ConnectionStore.cloudflareClientIDKey: "previous-client-id",
                ConnectionStore.cloudflareClientSecretKey: "previous-client-secret"
            ]
            secrets.values = previousValues
            secrets.failingOperations = [.set(key: failingKey, attempt: 1)]
            let store = ConnectionStore(defaults: defaults, secretStore: secrets)
            let replacement = ConnectionConfiguration(
                serverURL: try XCTUnwrap(URL(string: "https://replacement.example.com/")),
                mobileToken: "replacement-token",
                cloudflareClientID: "replacement-client-id",
                cloudflareClientSecret: "replacement-client-secret"
            )

            XCTAssertThrowsError(try store.save(replacement)) { error in
                XCTAssertEqual(error as? ConnectionStoreError, .saveFailed)
                XCTAssertEqual(error.localizedDescription, "保存连接凭据失败，请重试")
            }

            XCTAssertEqual(secrets.values, previousValues, "failingKey=\(failingKey)")
            XCTAssertEqual(
                defaults.string(forKey: ConnectionStore.serverURLKey),
                "https://previous.example.com/",
                "failingKey=\(failingKey)"
            )
        }
    }

    func testSaveSurfacesRollbackFailureAndStillAttemptsEveryRestoreOperation() throws {
        let suiteName = "ConnectionStoreRollbackFailure.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }
        defaults.set("https://previous.example.com/", forKey: ConnectionStore.serverURLKey)
        let secrets = FakeSecretStore()
        secrets.values = [
            ConnectionStore.mobileTokenKey: "previous-token",
            ConnectionStore.cloudflareClientSecretKey: "previous-client-secret"
        ]
        let originalWriteFailure = SecretOperation.set(
            key: ConnectionStore.cloudflareClientSecretKey,
            attempt: 1
        )
        let rollbackSetFailure = SecretOperation.set(key: ConnectionStore.mobileTokenKey, attempt: 2)
        let rollbackRemoveFailure = SecretOperation.remove(
            key: ConnectionStore.cloudflareClientIDKey,
            attempt: 1
        )
        secrets.failingOperations = [originalWriteFailure, rollbackSetFailure, rollbackRemoveFailure]
        let store = ConnectionStore(defaults: defaults, secretStore: secrets)
        let replacement = ConnectionConfiguration(
            serverURL: try XCTUnwrap(URL(string: "https://replacement.example.com/")),
            mobileToken: "replacement-token",
            cloudflareClientID: "replacement-client-id",
            cloudflareClientSecret: "replacement-client-secret"
        )

        XCTAssertThrowsError(try store.save(replacement)) { error in
            XCTAssertEqual(error as? ConnectionStoreError, .rollbackFailed)
            XCTAssertEqual(error.localizedDescription, "恢复原连接凭据失败，请重新配置连接")
        }

        XCTAssertEqual(
            Array(secrets.operations.suffix(3)),
            [
                rollbackSetFailure,
                rollbackRemoveFailure,
                .set(key: ConnectionStore.cloudflareClientSecretKey, attempt: 2)
            ]
        )
        XCTAssertEqual(secrets.values[ConnectionStore.cloudflareClientSecretKey], "previous-client-secret")
        XCTAssertEqual(defaults.string(forKey: ConnectionStore.serverURLKey), "https://previous.example.com/")
    }

    func testSaveRollbackRestoresStoredEmptyAndRemovesPreviouslyMissingSecret() throws {
        let suiteName = "ConnectionStoreOptionalRollback.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }
        defaults.set("https://previous.example.com/", forKey: ConnectionStore.serverURLKey)
        let secrets = FakeSecretStore()
        let previousValues = [
            ConnectionStore.mobileTokenKey: "previous-token",
            ConnectionStore.cloudflareClientIDKey: ""
        ]
        secrets.values = previousValues
        let originalWriteFailure = SecretOperation.set(
            key: ConnectionStore.cloudflareClientSecretKey,
            attempt: 1
        )
        secrets.failingOperations = [originalWriteFailure]
        let store = ConnectionStore(defaults: defaults, secretStore: secrets)
        let replacement = ConnectionConfiguration(
            serverURL: try XCTUnwrap(URL(string: "https://replacement.example.com/")),
            mobileToken: "replacement-token",
            cloudflareClientID: "replacement-client-id",
            cloudflareClientSecret: "replacement-client-secret"
        )

        XCTAssertThrowsError(try store.save(replacement)) { error in
            XCTAssertEqual(error as? ConnectionStoreError, .saveFailed)
        }

        XCTAssertEqual(secrets.values, previousValues)
        XCTAssertEqual(
            Array(secrets.operations.suffix(3)),
            [
                .set(key: ConnectionStore.mobileTokenKey, attempt: 2),
                .set(key: ConnectionStore.cloudflareClientIDKey, attempt: 2),
                .remove(key: ConnectionStore.cloudflareClientSecretKey, attempt: 1)
            ]
        )
        XCTAssertEqual(defaults.string(forKey: ConnectionStore.serverURLKey), "https://previous.example.com/")
    }

    func testClearAttemptsAllSecretsAndPreservesURLWhenAnyRemovalFails() throws {
        let keys = [
            ConnectionStore.mobileTokenKey,
            ConnectionStore.cloudflareClientIDKey,
            ConnectionStore.cloudflareClientSecretKey
        ]
        for failingKey in keys {
            let suiteName = "ConnectionStoreClearFailure.\(failingKey).\(UUID().uuidString)"
            let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
            defer { defaults.removePersistentDomain(forName: suiteName) }
            defaults.set("https://secretary.example.com/", forKey: ConnectionStore.serverURLKey)
            let secrets = FakeSecretStore()
            secrets.values = [
                ConnectionStore.mobileTokenKey: "mobile-token",
                ConnectionStore.cloudflareClientIDKey: "client-id",
                ConnectionStore.cloudflareClientSecretKey: "client-secret"
            ]
            let failure = SecretOperation.remove(key: failingKey, attempt: 1)
            secrets.failingOperations = [failure]
            let store = ConnectionStore(defaults: defaults, secretStore: secrets)

            XCTAssertThrowsError(try store.clear()) { error in
                XCTAssertEqual(error as? FakeSecretStoreError, .operation(failure))
            }

            XCTAssertEqual(
                secrets.operations.filter { $0.isRemove }.count,
                3,
                "failingKey=\(failingKey)"
            )
            XCTAssertEqual(
                defaults.string(forKey: ConnectionStore.serverURLKey),
                "https://secretary.example.com/",
                "failingKey=\(failingKey)"
            )
        }
    }

    func testClearReturnsFirstRemovalErrorAfterAttemptingEverySecret() throws {
        let suiteName = "ConnectionStoreClearFirstError.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }
        defaults.set("https://secretary.example.com/", forKey: ConnectionStore.serverURLKey)
        let secrets = FakeSecretStore()
        secrets.values = [
            ConnectionStore.mobileTokenKey: "mobile-token",
            ConnectionStore.cloudflareClientIDKey: "client-id",
            ConnectionStore.cloudflareClientSecretKey: "client-secret"
        ]
        let firstFailure = SecretOperation.remove(key: ConnectionStore.mobileTokenKey, attempt: 1)
        let laterFailure = SecretOperation.remove(key: ConnectionStore.cloudflareClientSecretKey, attempt: 1)
        secrets.failingOperations = [firstFailure, laterFailure]
        let store = ConnectionStore(defaults: defaults, secretStore: secrets)

        XCTAssertThrowsError(try store.clear()) { error in
            XCTAssertEqual(error as? FakeSecretStoreError, .operation(firstFailure))
        }
        XCTAssertEqual(secrets.operations.filter { $0.isRemove }.count, 3)
        XCTAssertEqual(defaults.string(forKey: ConnectionStore.serverURLKey), "https://secretary.example.com/")
    }

#if os(iOS)
    private func keychainAccessibility(service: String, account: String) throws -> String {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecReturnAttributes as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        var item: CFTypeRef?
        XCTAssertEqual(SecItemCopyMatching(query as CFDictionary, &item), errSecSuccess)
        let attributes = try XCTUnwrap(item as? [String: Any])
        return try XCTUnwrap(attributes[kSecAttrAccessible as String] as? String)
    }
#endif
}

private enum SecretOperation: Hashable, Equatable {
    case read(key: String, attempt: Int)
    case set(key: String, attempt: Int)
    case remove(key: String, attempt: Int)

    var isRead: Bool {
        if case .read = self {
            return true
        }
        return false
    }

    var isRemove: Bool {
        if case .remove = self {
            return true
        }
        return false
    }
}

private enum FakeSecretStoreError: Error, Equatable {
    case operation(SecretOperation)
}

private final class FakeSecretStore: SecretStoring {
    var values: [String: String] = [:]
    var removedKeys: [String] = []
    var operations: [SecretOperation] = []
    var failingOperations: Set<SecretOperation> = []
    private var readAttempts: [String: Int] = [:]
    private var setAttempts: [String: Int] = [:]
    private var removeAttempts: [String: Int] = [:]

    func value(forKey key: String) throws -> String? {
        let attempt = readAttempts[key, default: 0] + 1
        readAttempts[key] = attempt
        let operation = SecretOperation.read(key: key, attempt: attempt)
        operations.append(operation)
        if failingOperations.contains(operation) {
            throw FakeSecretStoreError.operation(operation)
        }
        return values[key]
    }

    func set(_ value: String, forKey key: String) throws {
        let attempt = setAttempts[key, default: 0] + 1
        setAttempts[key] = attempt
        let operation = SecretOperation.set(key: key, attempt: attempt)
        operations.append(operation)
        if failingOperations.contains(operation) {
            throw FakeSecretStoreError.operation(operation)
        }
        values[key] = value
    }

    func removeValue(forKey key: String) throws {
        let attempt = removeAttempts[key, default: 0] + 1
        removeAttempts[key] = attempt
        let operation = SecretOperation.remove(key: key, attempt: attempt)
        operations.append(operation)
        if failingOperations.contains(operation) {
            throw FakeSecretStoreError.operation(operation)
        }
        values.removeValue(forKey: key)
        removedKeys.append(key)
    }
}
