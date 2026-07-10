import Foundation

protocol ConnectionStoring {
    func load() throws -> ConnectionConfiguration?
    func save(_ configuration: ConnectionConfiguration) throws
    func clear() throws
}

enum ConnectionStoreError: LocalizedError, Equatable {
    case saveFailed
    case rollbackFailed

    var errorDescription: String? {
        switch self {
        case .saveFailed:
            return "保存连接凭据失败，请重试"
        case .rollbackFailed:
            return "恢复原连接凭据失败，请重新配置连接"
        }
    }
}

struct ConnectionStore: ConnectionStoring {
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

    func load() throws -> ConnectionConfiguration? {
        guard
            let rawURL = defaults.string(forKey: Self.serverURLKey),
            let serverURL = URL(string: rawURL)
        else {
            return nil
        }
        return ConnectionConfiguration(
            serverURL: serverURL,
            mobileToken: try secretStore.value(forKey: Self.mobileTokenKey) ?? "",
            cloudflareClientID: try secretStore.value(forKey: Self.cloudflareClientIDKey) ?? "",
            cloudflareClientSecret: try secretStore.value(forKey: Self.cloudflareClientSecretKey) ?? ""
        )
    }

    func save(_ configuration: ConnectionConfiguration) throws {
        try configuration.validate()
        let previousURL = defaults.string(forKey: Self.serverURLKey)
        let previousSecrets = try Self.secretKeys.map { key in
            (key: key, value: try secretStore.value(forKey: key))
        }
        do {
            try secretStore.set(configuration.mobileToken, forKey: Self.mobileTokenKey)
            try secretStore.set(configuration.cloudflareClientID, forKey: Self.cloudflareClientIDKey)
            try secretStore.set(configuration.cloudflareClientSecret, forKey: Self.cloudflareClientSecretKey)
        } catch {
            var rollbackFailed = false
            for previousSecret in previousSecrets {
                do {
                    if let value = previousSecret.value {
                        try secretStore.set(value, forKey: previousSecret.key)
                    } else {
                        try secretStore.removeValue(forKey: previousSecret.key)
                    }
                } catch {
                    rollbackFailed = true
                }
            }
            if let previousURL {
                defaults.set(previousURL, forKey: Self.serverURLKey)
            } else {
                defaults.removeObject(forKey: Self.serverURLKey)
            }
            throw rollbackFailed ? ConnectionStoreError.rollbackFailed : ConnectionStoreError.saveFailed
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
