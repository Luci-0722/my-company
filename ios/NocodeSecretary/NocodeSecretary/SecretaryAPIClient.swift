import Foundation

final class RedirectRejectingDelegate: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    func redirectRequest(_ request: URLRequest) -> URLRequest? {
        nil
    }

    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        completionHandler(redirectRequest(request))
    }
}

enum APIError: LocalizedError, Equatable {
    case invalidConfiguration
    case server(String)
    case invalidResponse
    case decoding
    case network
    case invalidAvatarURL
    case invalidAvatarData
    case busy(String)

    var errorDescription: String? {
        switch self {
        case .invalidConfiguration:
            return "连接配置不正确，请检查服务器地址和凭据"
        case let .server(message):
            return message
        case .invalidResponse:
            return "服务器响应无效，请稍后重试"
        case .decoding:
            return "服务器返回的数据格式不正确"
        case .network:
            return "网络连接失败，请检查网络后重试"
        case .invalidAvatarURL:
            return "秘书头像地址无效"
        case .invalidAvatarData:
            return "秘书头像数据无效，请稍后重试"
        case let .busy(message):
            return message
        }
    }
}

protocol SecretaryService: Sendable {
    func fetchSnapshot() async throws -> SecretarySnapshot
    func sendMessage(content: String) async throws -> MessageDelivery
    func fetchAvatarData(avatarUrl: String) async throws -> Data
}

struct SecretaryAPIClient: SecretaryService {
    private static let allowedAvatarPaths: Set<String> = {
        let stylePaths = (1...8).map {
            "/assets/office-sprites/characters/style-0\($0)/standing/character-style-0\($0)-standing.png"
        }
        let assistantPaths = (1...7).map {
            "/assets/office-sprites/characters/assistant-0\($0)/standing/character-assistant-0\($0)-standing.png"
        }
        return Set(stylePaths + assistantPaths)
    }()
    private static let pngSignature = Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A])
    private static let maximumAvatarSize = 5 * 1_024 * 1_024
    private static let maximumBackendErrorSize = 64 * 1_024
    private static let redirectRejectingDelegate = RedirectRejectingDelegate()
    private static let requestTimeout: TimeInterval = 12
    private static let resourceTimeout: TimeInterval = 20

    private let configuration: ConnectionConfiguration
    private let session: URLSession

    init(configuration: ConnectionConfiguration, session: URLSession = Self.defaultSession()) {
        self.configuration = configuration
        self.session = session
    }

    static func defaultSessionConfiguration() -> URLSessionConfiguration {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = requestTimeout
        configuration.timeoutIntervalForResource = resourceTimeout
        configuration.waitsForConnectivity = false
        return configuration
    }

    private static func defaultSession() -> URLSession {
        URLSession(configuration: defaultSessionConfiguration())
    }

    static func makeRequest(
        path: String,
        method: String = "GET",
        body: Data? = nil,
        configuration: ConnectionConfiguration
    ) throws -> URLRequest {
        try configuration.validate()
        guard isAllowedRequest(path: path, method: method) else {
            throw APIError.invalidResponse
        }
        guard let url = resolve(path: path, against: configuration.serverURL) else {
            throw APIError.invalidResponse
        }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.httpBody = body
        request.setValue(
            "Bearer \(configuration.mobileToken.trimmingCharacters(in: .whitespacesAndNewlines))",
            forHTTPHeaderField: "Authorization"
        )
        let clientID = configuration.cloudflareClientID.trimmingCharacters(in: .whitespacesAndNewlines)
        if !clientID.isEmpty {
            request.setValue(clientID, forHTTPHeaderField: "CF-Access-Client-Id")
            request.setValue(
                configuration.cloudflareClientSecret.trimmingCharacters(in: .whitespacesAndNewlines),
                forHTTPHeaderField: "CF-Access-Client-Secret"
            )
        }
        if method.uppercased() == "POST" {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        return request
    }

    func fetchSnapshot() async throws -> SecretarySnapshot {
        let request = try Self.makeRequest(
            path: "/api/mobile/secretary",
            configuration: configuration
        )
        let (data, _) = try await perform(request)
        return try decode(SecretarySnapshot.self, from: data)
    }

    func sendMessage(content: String) async throws -> MessageDelivery {
        let trimmedContent = content.trimmingCharacters(in: .whitespacesAndNewlines)
        let body: Data
        do {
            body = try JSONEncoder().encode(MessageRequest(content: trimmedContent))
        } catch {
            throw APIError.invalidResponse
        }
        let request = try Self.makeRequest(
            path: "/api/mobile/secretary/messages",
            method: "POST",
            body: body,
            configuration: configuration
        )
        let (data, _) = try await perform(request)
        return try decode(MessageDelivery.self, from: data)
    }

    func fetchAvatarData(avatarUrl: String) async throws -> Data {
        guard !avatarUrl.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw APIError.invalidAvatarURL
        }
        let request: URLRequest
        do {
            request = try Self.makeRequest(path: avatarUrl, configuration: configuration)
        } catch APIError.invalidResponse {
            throw APIError.invalidAvatarURL
        }
        return try await performAvatarRequest(request)
    }

    private static func isAllowedRequest(path: String, method: String) -> Bool {
        switch (method, path) {
        case ("GET", "/api/mobile/secretary"):
            return true
        case ("POST", "/api/mobile/secretary/messages"):
            return true
        case ("GET", let avatarPath) where allowedAvatarPaths.contains(avatarPath):
            return true
        default:
            return false
        }
    }

    private static func resolve(path: String, against serverURL: URL) -> URL? {
        guard
            let pathComponents = URLComponents(string: path),
            pathComponents.scheme == nil,
            pathComponents.host == nil
        else {
            return nil
        }
        guard var components = URLComponents(url: serverURL, resolvingAgainstBaseURL: false) else {
            return nil
        }
        components.query = nil
        components.fragment = nil
        var basePath = components.percentEncodedPath
        while basePath.hasSuffix("/") {
            basePath.removeLast()
        }
        components.percentEncodedPath = basePath + "/"
        guard let baseURL = components.url else {
            return nil
        }
        let relativePath = path.drop(while: { $0 == "/" })
        guard let resolvedURL = URL(string: String(relativePath), relativeTo: baseURL)?.absoluteURL else {
            return nil
        }
        return resolvedURL
    }

    private func perform(_ request: URLRequest) async throws -> (Data, HTTPURLResponse) {
        do {
            let (data, response) = try await session.data(
                for: request,
                delegate: Self.redirectRejectingDelegate
            )
            guard let httpResponse = response as? HTTPURLResponse else {
                throw APIError.invalidResponse
            }
            guard (200..<300).contains(httpResponse.statusCode) else {
                let backendMessage = Self.backendMessage(from: data)
                if httpResponse.statusCode == 409 {
                    throw APIError.busy(backendMessage ?? "秘书正在处理上一条消息，请稍后再试")
                }
                if let backendMessage {
                    throw APIError.server(backendMessage)
                }
                throw APIError.server("服务器请求失败，请稍后重试")
            }
            return (data, httpResponse)
        } catch let error as APIError {
            throw error
        } catch {
            throw APIError.network
        }
    }

    private func performAvatarRequest(_ request: URLRequest) async throws -> Data {
        do {
            let (bytes, response) = try await session.bytes(
                for: request,
                delegate: Self.redirectRejectingDelegate
            )
            guard let httpResponse = response as? HTTPURLResponse else {
                throw APIError.invalidResponse
            }
            guard (200..<300).contains(httpResponse.statusCode) else {
                var errorData = Data()
                for try await byte in bytes {
                    if errorData.count >= Self.maximumBackendErrorSize {
                        break
                    }
                    errorData.append(byte)
                }
                if let backendError = try? JSONDecoder().decode(BackendError.self, from: errorData),
                   !backendError.error.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    throw APIError.server(backendError.error)
                }
                throw APIError.server("服务器请求失败，请稍后重试")
            }
            guard
                httpResponse.mimeType?.lowercased() == "image/png",
                httpResponse.expectedContentLength <= Int64(Self.maximumAvatarSize)
            else {
                throw APIError.invalidAvatarData
            }

            var data = Data()
            if httpResponse.expectedContentLength > 0 {
                data.reserveCapacity(Int(httpResponse.expectedContentLength))
            }
            for try await byte in bytes {
                guard data.count < Self.maximumAvatarSize else {
                    throw APIError.invalidAvatarData
                }
                data.append(byte)
            }
            guard !data.isEmpty, data.starts(with: Self.pngSignature) else {
                throw APIError.invalidAvatarData
            }
            return data
        } catch let error as APIError {
            throw error
        } catch {
            throw APIError.network
        }
    }

    private func decode<T: Decodable>(_ type: T.Type, from data: Data) throws -> T {
        do {
            return try JSONDecoder().decode(type, from: data)
        } catch {
            throw APIError.decoding
        }
    }

    private static func backendMessage(from data: Data) -> String? {
        guard
            let backendError = try? JSONDecoder().decode(BackendError.self, from: data),
            !backendError.error.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        else {
            return nil
        }
        return backendError.error
    }
}

private struct MessageRequest: Encodable {
    let content: String
}

private struct BackendError: Decodable {
    let error: String
}
