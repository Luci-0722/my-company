import Foundation
import Darwin

struct SecretarySnapshot: Decodable, Equatable, Sendable {
    let conversationId: String
    let secretary: SecretaryProfile
    let messages: [ChatMessage]
    let isRunning: Bool
}

struct SecretaryProfile: Decodable, Equatable, Sendable {
    let id: String
    let name: String
    let title: String
    let appearance: String
    let avatarUrl: String
}

struct ChatMessage: Decodable, Identifiable, Equatable, Sendable {
    let id: String
    let role: ChatRole
    let content: String
    let createdAt: String
}

enum ChatRole: String, Decodable, Equatable, Sendable {
    case user
    case assistant
}

struct MessageDelivery: Decodable, Equatable, Sendable {
    let message: ChatMessage
    let run: RunSummary?
}

struct RunSummary: Decodable, Equatable, Sendable {
    let id: String
    let conversationId: String
    let agentId: String
    let status: String
}

struct ConnectionConfiguration: Equatable, Sendable {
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
        if host == "localhost" || host == "127.0.0.1" {
            return true
        }

        if let bytes = ipv6Bytes(host: host) {
            let isLoopback = bytes.dropLast().allSatisfy { $0 == 0 } && bytes.last == 1
            let isUniqueLocal = bytes[0] & 0xFE == 0xFC
            let isLinkLocal = bytes[0] == 0xFE && bytes[1] & 0xC0 == 0x80
            return isLoopback || isUniqueLocal || isLinkLocal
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
            || (octets[0] == 100 && (64...127).contains(octets[1]))
            || (octets[0] == 172 && (16...31).contains(octets[1]))
            || (octets[0] == 192 && octets[1] == 168)
    }

    private static func ipv6Bytes(host: String) -> [UInt8]? {
        var normalizedHost = host
        if normalizedHost.hasPrefix("[") && normalizedHost.hasSuffix("]") {
            normalizedHost.removeFirst()
            normalizedHost.removeLast()
        }
        var address = in6_addr()
        let result = normalizedHost.withCString { pointer in
            inet_pton(AF_INET6, pointer, &address)
        }
        guard result == 1 else {
            return nil
        }
        return withUnsafeBytes(of: &address) { Array($0) }
    }
}
