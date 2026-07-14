import XCTest
@testable import NocodeSecretary

final class SecretaryAPIClientTests: XCTestCase {
    override func tearDown() {
        URLProtocolStub.requestHandler = nil
        super.tearDown()
    }

    func testDefaultSessionUsesShortConnectivityTimeouts() {
        let configuration = SecretaryAPIClient.defaultSessionConfiguration()

        XCTAssertEqual(configuration.timeoutIntervalForRequest, 12)
        XCTAssertEqual(configuration.timeoutIntervalForResource, 20)
        XCTAssertFalse(configuration.waitsForConnectivity)
    }

    func testSnapshotRequestAddsAuthenticationHeadersAndNormalizesURL() throws {
        let configuration = ConnectionConfiguration(
            serverURL: try XCTUnwrap(URL(string: "https://secretary.example.com/")),
            mobileToken: "mobile-token",
            cloudflareClientID: "client-id",
            cloudflareClientSecret: "client-secret"
        )

        let request = try SecretaryAPIClient.makeRequest(
            path: "/api/mobile/secretary",
            configuration: configuration
        )

        XCTAssertEqual(request.url?.absoluteString, "https://secretary.example.com/api/mobile/secretary")
        XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer mobile-token")
        XCTAssertEqual(request.value(forHTTPHeaderField: "CF-Access-Client-Id"), "client-id")
        XCTAssertEqual(request.value(forHTTPHeaderField: "CF-Access-Client-Secret"), "client-secret")
    }

    func testRedirectDelegateRejectsEveryRedirect() throws {
        let delegate = RedirectRejectingDelegate()
        let redirectedRequest = URLRequest(url: try XCTUnwrap(URL(string: "https://attacker.example.net/collect")))

        XCTAssertNil(delegate.redirectRequest(redirectedRequest))
    }

    func testMakeRequestRejectsPathsOutsideCredentialAllowlist() {
        let paths = [
            "/api/mobile/secretary/../admin",
            "/api/mobile/secretary/extra",
            "/health",
            "/api/mobile/secretary?debug=1",
            "/api/mobile/secretary#debug",
            "/assets/office-sprites/characters/style-00/standing/character-style-00-standing.png",
            "/assets/office-sprites/characters/style-09/standing/character-style-09-standing.png",
            "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.jpg",
            "/assets/office-sprites/characters/assistant-08/standing/character-assistant-08-standing.png",
            "https://images.example.net/avatar.png",
            "//images.example.net/avatar.png",
            "https://user:password@secretary.example.com/api/mobile/secretary"
        ]

        for path in paths {
            XCTAssertThrowsError(
                try SecretaryAPIClient.makeRequest(path: path, configuration: configuration()),
                path
            )
        }
    }

    func testMakeRequestAcceptsEveryDocumentedAvatarPath() throws {
        for style in 1...8 {
            let path = "/assets/office-sprites/characters/style-0\(style)/standing/character-style-0\(style)-standing.png"

            let request = try SecretaryAPIClient.makeRequest(path: path, configuration: configuration())

            XCTAssertEqual(request.url?.path, path)
        }

        for style in 1...7 {
            let path = "/assets/office-sprites/characters/assistant-0\(style)/standing/character-assistant-0\(style)-standing.png"

            let request = try SecretaryAPIClient.makeRequest(path: path, configuration: configuration())

            XCTAssertEqual(request.url?.path, path)
        }
    }

    func testMakeRequestRejectsInvalidMethodPathPairs() {
        let invalidPairs = [
            ("/api/mobile/secretary", "POST"),
            ("/api/mobile/secretary", "DELETE"),
            ("/api/mobile/secretary/messages", "GET"),
            ("/api/mobile/secretary/messages", "PUT"),
            ("/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png", "POST")
        ]

        for (path, method) in invalidPairs {
            XCTAssertThrowsError(
                try SecretaryAPIClient.makeRequest(
                    path: path,
                    method: method,
                    configuration: configuration()
                ),
                "\(method) \(path)"
            )
        }
    }

    func testPublicHTTPConfigurationIsRejected() throws {
        let configuration = configuration(serverURL: "http://secretary.example.com")

        XCTAssertThrowsError(try configuration.validate()) { error in
            XCTAssertEqual(error as? APIError, .invalidConfiguration)
        }
    }

    func testBlankOrWhitespaceMobileTokenIsRejected() throws {
        for token in ["", "   ", "\n\t"] {
            let configuration = configuration(mobileToken: token)

            XCTAssertThrowsError(try configuration.validate(), "token=\(token.debugDescription)") { error in
                XCTAssertEqual(error as? APIError, .invalidConfiguration)
            }
        }
    }

    func testHTTPSConfigurationIsAccepted() {
        XCTAssertNoThrow(try configuration(serverURL: "https://secretary.example.com").validate())
    }

    func testUnsupportedOrMissingSchemeIsRejected() {
        for address in ["ftp://secretary.example.com", "secretary.example.com"] {
            XCTAssertThrowsError(try configuration(serverURL: address).validate(), address) { error in
                XCTAssertEqual(error as? APIError, .invalidConfiguration)
            }
        }
    }

    func testBlankCloudflareCredentialsAreValidAndHeadersAreOmitted() throws {
        let configuration = configuration(
            cloudflareClientID: "",
            cloudflareClientSecret: ""
        )

        XCTAssertNoThrow(try configuration.validate())
        let request = try SecretaryAPIClient.makeRequest(
            path: "/api/mobile/secretary",
            configuration: configuration
        )

        XCTAssertNil(request.value(forHTTPHeaderField: "CF-Access-Client-Id"))
        XCTAssertNil(request.value(forHTTPHeaderField: "CF-Access-Client-Secret"))
    }

    func testLocalAndPrivateHTTPConfigurationsAreAccepted() throws {
        let addresses = [
            "http://localhost:8080",
            "http://127.0.0.1:8080",
            "http://[::1]:8080",
            "http://10.0.0.0",
            "http://10.255.255.255",
            "http://100.64.0.0",
            "http://100.125.29.144:8766",
            "http://100.127.255.255",
            "http://172.16.0.0",
            "http://172.31.255.255",
            "http://192.168.0.0",
            "http://192.168.255.255"
        ]

        for address in addresses {
            XCTAssertNoThrow(try configuration(serverURL: address).validate(), address)
        }
    }

    func testIPv6UniqueLocalAndLinkLocalHTTPBoundariesAreAccepted() {
        let addresses = [
            "http://[::1]",
            "http://[fc00::]",
            "http://[fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff]",
            "http://[fe80::]",
            "http://[febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff]"
        ]

        for address in addresses {
            XCTAssertNoThrow(try configuration(serverURL: address).validate(), address)
        }
    }

    func testPublicAndOutOfRangeIPv6HTTPAddressesAreRejected() {
        let addresses = [
            "http://[fbff:ffff:ffff:ffff:ffff:ffff:ffff:ffff]",
            "http://[fe00::]",
            "http://[fec0::]",
            "http://[2001:4860:4860::8888]"
        ]

        for address in addresses {
            XCTAssertThrowsError(try configuration(serverURL: address).validate(), address) { error in
                XCTAssertEqual(error as? APIError, .invalidConfiguration)
            }
        }
    }

    func testAddressesOutsideRFC1918AndMalformedIPv4AreRejected() {
        let addresses = [
            "http://172.15.255.255",
            "http://172.32.0.0",
            "http://192.167.255.255",
            "http://100.63.255.255",
            "http://100.128.0.0",
            "http://10.0.0",
            "http://10.0.0.256",
            "http://10.0.0.invalid"
        ]

        for address in addresses {
            XCTAssertThrowsError(try configuration(serverURL: address).validate(), address) { error in
                XCTAssertEqual(error as? APIError, .invalidConfiguration)
            }
        }
    }

    func testCloudflareClientIDWithoutSecretIsRejected() throws {
        let configuration = ConnectionConfiguration(
            serverURL: try XCTUnwrap(URL(string: "https://secretary.example.com")),
            mobileToken: "mobile-token",
            cloudflareClientID: "client-id",
            cloudflareClientSecret: ""
        )

        XCTAssertThrowsError(try configuration.validate()) { error in
            XCTAssertEqual(error as? APIError, .invalidConfiguration)
        }
    }

    func testFetchSnapshotDecodesSecretaryAndAvatarURL() async throws {
        let session = stubbedSession { request in
            XCTAssertEqual(request.url?.absoluteString, "https://secretary.example.com/api/mobile/secretary")
            return try Self.response(
                for: request,
                statusCode: 200,
                json: """
                {
                  "conversationId": "conv-1",
                  "secretary": {
                    "id": "assistant-1",
                    "name": "苏晚",
                    "title": "董事长秘书",
                    "appearance": "style-04",
                    "avatarUrl": "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png"
                  },
                  "messages": [
                    {
                      "id": "msg-1",
                      "role": "assistant",
                      "content": "董事长，早上好",
                      "createdAt": "2026-07-10T01:02:03Z"
                    }
                  ],
                  "isRunning": true
                }
                """
            )
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        let snapshot = try await client.fetchSnapshot()

        XCTAssertEqual(snapshot.conversationId, "conv-1")
        XCTAssertEqual(snapshot.secretary.avatarUrl, "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png")
        XCTAssertEqual(snapshot.messages.first?.role, .assistant)
        XCTAssertTrue(snapshot.isRunning)
    }

    func testSendMessageTrimsContentAndDecodesDelivery() async throws {
        let session = stubbedSession { request in
            XCTAssertEqual(request.httpMethod, "POST")
            XCTAssertEqual(request.value(forHTTPHeaderField: "Content-Type"), "application/json")
            let body = try Self.bodyData(from: request)
            let json = try XCTUnwrap(JSONSerialization.jsonObject(with: body) as? [String: String])
            XCTAssertEqual(json, ["content": "整理今日待办"])
            return try Self.response(
                for: request,
                statusCode: 202,
                json: """
                {
                  "message": {
                    "id": "msg-2",
                    "conversationId": "conv-1",
                    "agentId": "assistant-1",
                    "role": "user",
                    "content": "整理今日待办",
                    "createdAt": "2026-07-10T01:03:00Z"
                  },
                  "run": {
                    "id": "run-1",
                    "conversationId": "conv-1",
                    "agentId": "assistant-1",
                    "status": "queued"
                  }
                }
                """
            )
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        let delivery = try await client.sendMessage(content: "  整理今日待办\n")

        XCTAssertEqual(delivery.message.content, "整理今日待办")
        XCTAssertEqual(delivery.run?.id, "run-1")
        XCTAssertEqual(delivery.run?.status, "queued")
    }

    func testTrustedBackendConflictMessageIsExposedExactlyAsBusyError() async throws {
        let message = "秘书正在处理上一条消息，请稍后再发"
        let session = stubbedSession { request in
            try Self.response(
                for: request,
                statusCode: 409,
                json: "{\"error\":\"\(message)\"}"
            )
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.sendMessage(content: "继续")
            XCTFail("预期服务器错误")
        } catch let error as APIError {
            // 移动端 Go 接口已净化错误文案，客户端必须原样保留。
            XCTAssertEqual(error, .busy(message))
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testFetchAvatarResolvesRelativeURLAndCarriesAuthenticationHeaders() async throws {
        let expectedData = Self.pngSignature + Data([0x01, 0x02])
        let session = stubbedSession { request in
            XCTAssertEqual(
                request.url?.absoluteString,
                "https://secretary.example.com/assets/office-sprites/characters/assistant-02/standing/character-assistant-02-standing.png"
            )
            XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer mobile-token")
            XCTAssertEqual(request.value(forHTTPHeaderField: "CF-Access-Client-Id"), "client-id")
            XCTAssertEqual(request.value(forHTTPHeaderField: "CF-Access-Client-Secret"), "client-secret")
            let response = try XCTUnwrap(
                HTTPURLResponse(
                    url: try XCTUnwrap(request.url),
                    statusCode: 200,
                    httpVersion: nil,
                    headerFields: ["Content-Type": "image/png"]
                )
            )
            return (response, expectedData)
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        let data = try await client.fetchAvatarData(
            avatarUrl: "/assets/office-sprites/characters/assistant-02/standing/character-assistant-02-standing.png"
        )

        XCTAssertEqual(data, expectedData)
    }

    func testFetchAvatarRejectsHTMLBodyWithPNGContentType() async throws {
        let session = stubbedSession { request in
            try Self.binaryResponse(
                for: request,
                contentType: "image/png",
                data: Data("<html>error</html>".utf8)
            )
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchAvatarData(avatarUrl: "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png")
            XCTFail("预期头像数据错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .invalidAvatarData)
            XCTAssertEqual(error.errorDescription, "秘书头像数据无效，请稍后重试")
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testFetchAvatarRejectsWrongContentType() async throws {
        let session = stubbedSession { request in
            try Self.binaryResponse(
                for: request,
                contentType: "application/octet-stream",
                data: Self.pngSignature
            )
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchAvatarData(avatarUrl: "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png")
            XCTFail("预期头像数据错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .invalidAvatarData)
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testFetchAvatarRejectsKnownContentLengthBeforeReadingBody() async throws {
        let session = stubbedSession { request in
            try Self.binaryResponse(
                for: request,
                contentType: "image/png",
                contentLength: 5 * 1_024 * 1_024 + 1,
                data: Self.pngSignature
            )
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchAvatarData(avatarUrl: "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png")
            XCTFail("预期头像数据错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .invalidAvatarData)
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testFetchAvatarRejectsUnknownLengthStreamAfterFiveMiB() async throws {
        let oversizedData = Self.pngSignature + Data(repeating: 0, count: 5 * 1_024 * 1_024)
        let session = stubbedSession { request in
            try Self.binaryResponse(
                for: request,
                contentType: "image/png",
                transferEncoding: "chunked",
                data: oversizedData
            )
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchAvatarData(avatarUrl: "/assets/office-sprites/characters/style-04/standing/character-style-04-standing.png")
            XCTFail("预期头像数据错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .invalidAvatarData)
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testFetchAvatarRejectsAbsoluteURLToAvoidForwardingCredentials() async throws {
        let session = stubbedSession { _ in
            XCTFail("不应请求外部头像地址")
            throw URLError(.unsupportedURL)
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchAvatarData(avatarUrl: "https://images.example.net/avatar.png")
            XCTFail("预期头像地址错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .invalidAvatarURL)
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testMalformedSnapshotReturnsConciseDecodingError() async throws {
        let session = stubbedSession { request in
            try Self.response(for: request, statusCode: 200, json: "not-json")
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchSnapshot()
            XCTFail("预期解码错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .decoding)
            XCTAssertEqual(error.errorDescription, "服务器返回的数据格式不正确")
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testNonHTTPResponseReturnsConciseInvalidResponseError() async throws {
        let session = stubbedSession { request in
            let response = URLResponse(
                url: try XCTUnwrap(request.url),
                mimeType: nil,
                expectedContentLength: 0,
                textEncodingName: nil
            )
            return (response, Data())
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchSnapshot()
            XCTFail("预期响应错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .invalidResponse)
            XCTAssertEqual(error.errorDescription, "服务器响应无效，请稍后重试")
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    func testTransportFailureReturnsConciseNetworkError() async throws {
        let session = stubbedSession { _ in
            throw URLError(.notConnectedToInternet)
        }
        defer { session.invalidateAndCancel() }
        let client = SecretaryAPIClient(configuration: configuration(), session: session)

        do {
            _ = try await client.fetchSnapshot()
            XCTFail("预期网络错误")
        } catch let error as APIError {
            XCTAssertEqual(error, .network)
            XCTAssertEqual(error.errorDescription, "网络连接失败，请检查网络后重试")
        } catch {
            XCTFail("错误类型不正确")
        }
    }

    private func configuration(
        serverURL: String = "https://secretary.example.com/",
        mobileToken: String = "mobile-token",
        cloudflareClientID: String = "client-id",
        cloudflareClientSecret: String = "client-secret"
    ) -> ConnectionConfiguration {
        ConnectionConfiguration(
            serverURL: URL(string: serverURL)!,
            mobileToken: mobileToken,
            cloudflareClientID: cloudflareClientID,
            cloudflareClientSecret: cloudflareClientSecret
        )
    }

    private func stubbedSession(
        handler: @escaping @Sendable (URLRequest) throws -> (URLResponse, Data)
    ) -> URLSession {
        URLProtocolStub.requestHandler = handler
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [URLProtocolStub.self]
        return URLSession(configuration: configuration)
    }

    private static func response(
        for request: URLRequest,
        statusCode: Int,
        json: String
    ) throws -> (HTTPURLResponse, Data) {
        let response = try XCTUnwrap(
            HTTPURLResponse(
                url: try XCTUnwrap(request.url),
                statusCode: statusCode,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )
        )
        return (response, Data(json.utf8))
    }

    private static func binaryResponse(
        for request: URLRequest,
        contentType: String,
        contentLength: Int? = nil,
        transferEncoding: String? = nil,
        data: Data
    ) throws -> (HTTPURLResponse, Data) {
        var headers = ["Content-Type": contentType]
        if let contentLength {
            headers["Content-Length"] = String(contentLength)
        }
        if let transferEncoding {
            headers["Transfer-Encoding"] = transferEncoding
        }
        let response = try XCTUnwrap(
            HTTPURLResponse(
                url: try XCTUnwrap(request.url),
                statusCode: 200,
                httpVersion: nil,
                headerFields: headers
            )
        )
        return (response, data)
    }

    private static let pngSignature = Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A])

    private static func bodyData(from request: URLRequest) throws -> Data {
        if let body = request.httpBody {
            return body
        }
        let stream = try XCTUnwrap(request.httpBodyStream)
        stream.open()
        defer { stream.close() }
        var data = Data()
        let bufferSize = 1_024
        let buffer = UnsafeMutablePointer<UInt8>.allocate(capacity: bufferSize)
        defer { buffer.deallocate() }
        while stream.hasBytesAvailable {
            let count = stream.read(buffer, maxLength: bufferSize)
            if count < 0 {
                throw try XCTUnwrap(stream.streamError)
            }
            if count == 0 {
                break
            }
            data.append(buffer, count: count)
        }
        return data
    }
}

private typealias URLProtocolRequestHandler = @Sendable (URLRequest) throws -> (URLResponse, Data)

private final class URLProtocolHandlerStore: @unchecked Sendable {
    private let lock = NSLock()
    private var handler: URLProtocolRequestHandler?

    func value() -> URLProtocolRequestHandler? {
        lock.lock()
        defer { lock.unlock() }
        return handler
    }

    func setValue(_ handler: URLProtocolRequestHandler?) {
        lock.lock()
        defer { lock.unlock() }
        self.handler = handler
    }
}

private final class URLProtocolStub: URLProtocol {
    private static let handlerStore = URLProtocolHandlerStore()

    static var requestHandler: URLProtocolRequestHandler? {
        get { handlerStore.value() }
        set { handlerStore.setValue(newValue) }
    }

    override class func canInit(with request: URLRequest) -> Bool {
        true
    }

    override class func canonicalRequest(for request: URLRequest) -> URLRequest {
        request
    }

    override func startLoading() {
        guard let handler = Self.requestHandler else {
            client?.urlProtocol(self, didFailWithError: URLError(.badServerResponse))
            return
        }
        do {
            let (response, data) = try handler(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}
