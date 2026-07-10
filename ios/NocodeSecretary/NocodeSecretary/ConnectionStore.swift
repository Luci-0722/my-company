import Foundation

struct ConnectionStore {
    static let serverURLKey = "nocode.secretary.serverURL"
    static let mobileTokenKey = "mobileToken"
    static let cloudflareClientIDKey = "cloudflareClientID"
    static let cloudflareClientSecretKey = "cloudflareClientSecret"

    private let defaults: UserDefaults
    private let secretStore: SecretStoring

    init(defaults: UserDefaults = .standard, secretStore: SecretStoring = KeychainStore()) {
        self.defaults = defaults
        self.secretStore = secretStore
    }

    func load() -> ConnectionConfiguration? {
        guard
            let rawURL = defaults.string(forKey: Self.serverURLKey),
            let serverURL = URL(string: rawURL)
        else {
            return nil
        }
        return ConnectionConfiguration(
            serverURL: serverURL,
            mobileToken: secretStore.value(forKey: Self.mobileTokenKey),
            cloudflareClientID: secretStore.value(forKey: Self.cloudflareClientIDKey),
            cloudflareClientSecret: secretStore.value(forKey: Self.cloudflareClientSecretKey)
        )
    }

    func save(_ configuration: ConnectionConfiguration) throws {
        try configuration.validate()
        try secretStore.set(configuration.mobileToken, forKey: Self.mobileTokenKey)
        try secretStore.set(configuration.cloudflareClientID, forKey: Self.cloudflareClientIDKey)
        try secretStore.set(configuration.cloudflareClientSecret, forKey: Self.cloudflareClientSecretKey)
        defaults.set(configuration.serverURL.absoluteString, forKey: Self.serverURLKey)
    }

    func clear() throws {
        defaults.removeObject(forKey: Self.serverURLKey)
        try secretStore.removeValue(forKey: Self.mobileTokenKey)
        try secretStore.removeValue(forKey: Self.cloudflareClientIDKey)
        try secretStore.removeValue(forKey: Self.cloudflareClientSecretKey)
    }
}
