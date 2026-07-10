import XCTest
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
            XCTAssertEqual(store.value(forKey: key), "")

            let initialValue = "initial-\(index)"
            try store.set(initialValue, forKey: key)
            XCTAssertEqual(store.value(forKey: key), initialValue)

            let updatedValue = "updated-\(index)"
            try store.set(updatedValue, forKey: key)
            XCTAssertEqual(store.value(forKey: key), updatedValue)
        }

        for key in keys {
            try store.removeValue(forKey: key)
            XCTAssertEqual(store.value(forKey: key), "")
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
        XCTAssertEqual(store.load(), configuration)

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
        XCTAssertNil(store.load())
    }

    func testSaveRollsBackURLAndAllSecretsWhenAnySecretWriteFails() throws {
        for failingAttempt in 1...3 {
            let suiteName = "ConnectionStoreSaveFailure.\(failingAttempt).\(UUID().uuidString)"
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
            secrets.failingSetAttempts = [failingAttempt]
            let store = ConnectionStore(defaults: defaults, secretStore: secrets)
            let replacement = ConnectionConfiguration(
                serverURL: try XCTUnwrap(URL(string: "https://replacement.example.com/")),
                mobileToken: "replacement-token",
                cloudflareClientID: "replacement-client-id",
                cloudflareClientSecret: "replacement-client-secret"
            )

            XCTAssertThrowsError(try store.save(replacement)) { error in
                XCTAssertEqual(error as? FakeSecretStoreError, .set(failingAttempt))
            }

            XCTAssertEqual(secrets.values, previousValues, "failingAttempt=\(failingAttempt)")
            XCTAssertEqual(
                defaults.string(forKey: ConnectionStore.serverURLKey),
                "https://previous.example.com/",
                "failingAttempt=\(failingAttempt)"
            )
        }
    }

    func testSaveContinuesBestEffortRollbackAfterRestoreFailure() throws {
        let suiteName = "ConnectionStoreRollbackFailure.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }
        defaults.set("https://previous.example.com/", forKey: ConnectionStore.serverURLKey)
        let secrets = FakeSecretStore()
        secrets.values = [
            ConnectionStore.mobileTokenKey: "previous-token",
            ConnectionStore.cloudflareClientIDKey: "previous-client-id",
            ConnectionStore.cloudflareClientSecretKey: "previous-client-secret"
        ]
        secrets.failingSetAttempts = [2, 3]
        let store = ConnectionStore(defaults: defaults, secretStore: secrets)
        let replacement = ConnectionConfiguration(
            serverURL: try XCTUnwrap(URL(string: "https://replacement.example.com/")),
            mobileToken: "replacement-token",
            cloudflareClientID: "replacement-client-id",
            cloudflareClientSecret: "replacement-client-secret"
        )

        XCTAssertThrowsError(try store.save(replacement)) { error in
            XCTAssertEqual(error as? FakeSecretStoreError, .set(2))
        }

        XCTAssertEqual(secrets.setAttempts.count, 5)
        XCTAssertEqual(secrets.values[ConnectionStore.cloudflareClientIDKey], "previous-client-id")
        XCTAssertEqual(secrets.values[ConnectionStore.cloudflareClientSecretKey], "previous-client-secret")
        XCTAssertEqual(defaults.string(forKey: ConnectionStore.serverURLKey), "https://previous.example.com/")
    }

    func testClearAttemptsAllSecretsAndPreservesURLWhenAnyRemovalFails() throws {
        for failingAttempt in 1...3 {
            let suiteName = "ConnectionStoreClearFailure.\(failingAttempt).\(UUID().uuidString)"
            let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
            defer { defaults.removePersistentDomain(forName: suiteName) }
            defaults.set("https://secretary.example.com/", forKey: ConnectionStore.serverURLKey)
            let secrets = FakeSecretStore()
            secrets.values = [
                ConnectionStore.mobileTokenKey: "mobile-token",
                ConnectionStore.cloudflareClientIDKey: "client-id",
                ConnectionStore.cloudflareClientSecretKey: "client-secret"
            ]
            secrets.failingRemoveAttempts = [failingAttempt]
            let store = ConnectionStore(defaults: defaults, secretStore: secrets)

            XCTAssertThrowsError(try store.clear()) { error in
                XCTAssertEqual(error as? FakeSecretStoreError, .remove(failingAttempt))
            }

            XCTAssertEqual(secrets.removeAttempts.count, 3, "failingAttempt=\(failingAttempt)")
            XCTAssertEqual(
                defaults.string(forKey: ConnectionStore.serverURLKey),
                "https://secretary.example.com/",
                "failingAttempt=\(failingAttempt)"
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
        secrets.failingRemoveAttempts = [1, 3]
        let store = ConnectionStore(defaults: defaults, secretStore: secrets)

        XCTAssertThrowsError(try store.clear()) { error in
            XCTAssertEqual(error as? FakeSecretStoreError, .remove(1))
        }
        XCTAssertEqual(secrets.removeAttempts.count, 3)
        XCTAssertEqual(defaults.string(forKey: ConnectionStore.serverURLKey), "https://secretary.example.com/")
    }
}

private enum FakeSecretStoreError: Error, Equatable {
    case set(Int)
    case remove(Int)
}

private final class FakeSecretStore: SecretStoring {
    var values: [String: String] = [:]
    var removedKeys: [String] = []
    var setAttempts: [String] = []
    var removeAttempts: [String] = []
    var failingSetAttempts: Set<Int> = []
    var failingRemoveAttempts: Set<Int> = []

    func value(forKey key: String) -> String {
        values[key, default: ""]
    }

    func set(_ value: String, forKey key: String) throws {
        setAttempts.append(key)
        if failingSetAttempts.contains(setAttempts.count) {
            throw FakeSecretStoreError.set(setAttempts.count)
        }
        values[key] = value
    }

    func removeValue(forKey key: String) throws {
        removeAttempts.append(key)
        if failingRemoveAttempts.contains(removeAttempts.count) {
            throw FakeSecretStoreError.remove(removeAttempts.count)
        }
        values.removeValue(forKey: key)
        removedKeys.append(key)
    }
}
