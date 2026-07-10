import Foundation

struct ConnectionStore {
    static let serverURLKey = "nocode.secretary.serverURL"
    static let mobileTokenKey = "mobileToken"
    static let cloudflareClientIDKey = "cloudflareClientID"
    static let cloudflareClientSecretKey = "cloudflareClientSecret"
    private static let secretKeys = [mobileTokenKey, cloudflareClientIDKey, cloudflareClientSecretKey]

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
        let previousURL = defaults.string(forKey: Self.serverURLKey)
        let previousSecrets = Dictionary(
            uniqueKeysWithValues: Self.secretKeys.map { key in
                (key, secretStore.value(forKey: key))
            }
        )
        do {
            try secretStore.set(configuration.mobileToken, forKey: Self.mobileTokenKey)
            try secretStore.set(configuration.cloudflareClientID, forKey: Self.cloudflareClientIDKey)
            try secretStore.set(configuration.cloudflareClientSecret, forKey: Self.cloudflareClientSecretKey)
        } catch {
            for key in Self.secretKeys {
                try? secretStore.set(previousSecrets[key, default: ""], forKey: key)
            }
            if let previousURL {
                defaults.set(previousURL, forKey: Self.serverURLKey)
            } else {
                defaults.removeObject(forKey: Self.serverURLKey)
            }
            throw error
        }
        defaults.set(configuration.serverURL.absoluteString, forKey: Self.serverURLKey)
    }

    func clear() throws {
        var firstError: Error?
        for key in Self.secretKeys {
            do {
                try secretStore.removeValue(forKey: key)
            } catch {
                if firstError == nil {
                    firstError = error
                }
            }
        }
        if let firstError {
            throw firstError
        }
        defaults.removeObject(forKey: Self.serverURLKey)
    }
}
