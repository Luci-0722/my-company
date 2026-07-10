import XCTest
@testable import NocodeSecretary

final class ConnectionStoreTests: XCTestCase {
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
}

private final class FakeSecretStore: SecretStoring {
    var values: [String: String] = [:]
    var removedKeys: [String] = []

    func value(forKey key: String) -> String {
        values[key, default: ""]
    }

    func set(_ value: String, forKey key: String) throws {
        values[key] = value
    }

    func removeValue(forKey key: String) throws {
        values.removeValue(forKey: key)
        removedKeys.append(key)
    }
}
