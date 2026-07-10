import Foundation

struct SecretarySnapshot: Decodable, Equatable {
    let conversationId: String
    let secretary: SecretaryProfile
    let messages: [ChatMessage]
    let isRunning: Bool
}

struct SecretaryProfile: Decodable, Equatable {
    let id: String
    let name: String
    let title: String
    let appearance: String
    let avatarUrl: String
}

struct ChatMessage: Decodable, Identifiable, Equatable {
    let id: String
    let role: ChatRole
    let content: String
    let createdAt: String
}

enum ChatRole: String, Decodable, Equatable {
    case user
    case assistant
}

struct MessageDelivery: Decodable, Equatable {
    let message: ChatMessage
    let run: RunSummary?
}

struct RunSummary: Decodable, Equatable {
    let id: String
    let conversationId: String
    let agentId: String
    let status: String
}

struct ConnectionConfiguration: Equatable {
    var serverURL: URL
    var mobileToken: String
    var cloudflareClientID: String
    var cloudflareClientSecret: String

    func validate() throws {
        guard
            let components = URLComponents(url: serverURL, resolvingAgainstBaseURL: false),
            let scheme = components.scheme?.lowercased(),
            scheme == "http" || scheme == "https",
            let host = components.host?.lowercased(),
            !host.isEmpty,
            !mobileToken.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        else {
            throw APIError.invalidConfiguration
        }

        let clientIDPresent = !cloudflareClientID.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let clientSecretPresent = !cloudflareClientSecret.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        guard clientIDPresent == clientSecretPresent else {
            throw APIError.invalidConfiguration
        }

        guard scheme != "http" || Self.allowsInsecureHTTP(host: host) else {
            throw APIError.invalidConfiguration
        }
    }

    private static func allowsInsecureHTTP(host: String) -> Bool {
        if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "[::1]" {
            return true
        }

        let parts = host.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 4 else {
            return false
        }
        let octets = parts.compactMap { UInt8($0) }
        guard octets.count == 4 else {
            return false
        }
        return octets[0] == 10
            || (octets[0] == 172 && (16...31).contains(octets[1]))
            || (octets[0] == 192 && octets[1] == 168)
    }
}
