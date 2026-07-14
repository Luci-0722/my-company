import AVFoundation
import SwiftUI

struct ConnectionSettingsView: View {
    @ObservedObject var viewModel: SecretaryViewModel
    @Environment(\.dismiss) private var dismiss

    @State private var serverAddress = ""
    @State private var mobileToken = ""
    @State private var cloudflareClientID = ""
    @State private var cloudflareClientSecret = ""
    @State private var localErrorMessage: String?
    @State private var showsClearConfirmation = false
    @State private var showsScanner = false

    var body: some View {
        NavigationStack {
            Form {
                Section("连接 Mac") {
                    Button {
                        showsScanner = true
                    } label: {
                        Label("扫码连接", systemImage: "qrcode.viewfinder")
                    }
                    .disabled(viewModel.isTestingConnection)

                    TextField("服务器地址", text: $serverAddress)
                        .textInputAutocapitalization(.never)
                        .keyboardType(.URL)
                        .autocorrectionDisabled()
                        .accessibilityLabel("服务器地址")

                    SecureField("手机访问令牌", text: $mobileToken)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityLabel("手机访问令牌")
                }

                Section("Cloudflare Access（可选）") {
                    TextField("Cloudflare Client ID", text: $cloudflareClientID)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityLabel("Cloudflare Client ID")

                    SecureField("Cloudflare Client Secret", text: $cloudflareClientSecret)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityLabel("Cloudflare Client Secret")
                }

                Section {
                    Button {
                        testAndSave()
                    } label: {
                        HStack(spacing: 9) {
                            if viewModel.isTestingConnection {
                                ProgressView()
                                    .tint(.white)
                            } else {
                                Image(systemName: "checkmark.shield.fill")
                            }
                            Text(viewModel.isTestingConnection ? "正在测试连接" : "测试并保存")
                                .fontWeight(.semibold)
                        }
                        .frame(maxWidth: .infinity)
                    }
                    .listRowBackground(SecretaryDesign.brass)
                    .foregroundStyle(.white)
                    .disabled(viewModel.isTestingConnection || requiredFieldsAreEmpty)
                    .accessibilityLabel("测试并保存连接")
                }

                if viewModel.configuration != nil {
                    Section {
                        Button("清除连接", role: .destructive) {
                            showsClearConfirmation = true
                        }
                        .frame(maxWidth: .infinity)
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(SecretaryDesign.background)
            .navigationTitle("连接设置")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if viewModel.configuration != nil {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("取消") {
                            viewModel.dismissSettings()
                            dismiss()
                        }
                    }
                }
            }
            .onAppear(perform: loadCurrentConfiguration)
            .sheet(isPresented: $showsScanner) {
                QRScannerSheet { code in
                    applyPairingCode(code)
                }
            }
            .confirmationDialog(
                "清除连接后，需要重新填写服务器和访问令牌。",
                isPresented: $showsClearConfirmation,
                titleVisibility: .visible
            ) {
                Button("清除连接", role: .destructive) {
                    viewModel.clearConnection()
                }
                Button("取消", role: .cancel) {}
            }
            .alert("无法保存连接", isPresented: localAlertIsPresented) {
                Button("知道了", role: .cancel) {
                    localErrorMessage = nil
                    viewModel.dismissAlert()
                }
            } message: {
                Text(localErrorMessage ?? viewModel.alertMessage ?? "")
            }
        }
    }

    private func applyPairingCode(_ rawCode: String) {
        do {
            let candidate = try MobilePairingCode.configuration(from: rawCode)
            serverAddress = candidate.serverURL.absoluteString
            mobileToken = candidate.mobileToken
            cloudflareClientID = candidate.cloudflareClientID
            cloudflareClientSecret = candidate.cloudflareClientSecret
            Task {
                if await viewModel.testAndSave(candidate) {
                    dismiss()
                }
            }
        } catch APIError.invalidConfiguration {
            localErrorMessage = "连接码里的服务器地址或访问令牌不符合要求"
        } catch {
            localErrorMessage = "二维码不是有效的手机 App 连接码"
        }
    }

    private var requiredFieldsAreEmpty: Bool {
        serverAddress.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || mobileToken.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var localAlertIsPresented: Binding<Bool> {
        Binding(
            get: { localErrorMessage != nil || viewModel.alertMessage != nil },
            set: { isPresented in
                if !isPresented {
                    localErrorMessage = nil
                    viewModel.dismissAlert()
                }
            }
        )
    }

    private func loadCurrentConfiguration() {
        guard let configuration = viewModel.configuration else {
            return
        }
        serverAddress = configuration.serverURL.absoluteString
        mobileToken = configuration.mobileToken
        cloudflareClientID = configuration.cloudflareClientID
        cloudflareClientSecret = configuration.cloudflareClientSecret
    }

    private func testAndSave() {
        let rawAddress = serverAddress.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let serverURL = URL(string: rawAddress) else {
            localErrorMessage = "服务器地址格式不正确"
            return
        }
        let candidate = ConnectionConfiguration(
            serverURL: serverURL,
            mobileToken: mobileToken,
            cloudflareClientID: cloudflareClientID,
            cloudflareClientSecret: cloudflareClientSecret
        )
        Task {
            if await viewModel.testAndSave(candidate) {
                dismiss()
            }
        }
    }
}

private struct MobilePairingCode: Decodable {
    let type: String
    let version: Int
    let serverURL: URL
    let mobileToken: String
    let cloudflareClientID: String?
    let cloudflareClientSecret: String?

    static func configuration(from rawCode: String) throws -> ConnectionConfiguration {
        let data = Data(rawCode.utf8)
        let pairing = try JSONDecoder().decode(MobilePairingCode.self, from: data)
        guard
            pairing.type == "nocode.mobile.secretary.pairing",
            pairing.version == 1
        else {
            throw APIError.invalidConfiguration
        }
        let configuration = ConnectionConfiguration(
            serverURL: pairing.serverURL,
            mobileToken: pairing.mobileToken,
            cloudflareClientID: pairing.cloudflareClientID ?? "",
            cloudflareClientSecret: pairing.cloudflareClientSecret ?? ""
        )
        try configuration.validate()
        return configuration
    }
}

private struct QRScannerSheet: View {
    let onCode: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack {
            ZStack {
                QRScannerView(
                    onCode: { code in
                        dismiss()
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                            onCode(code)
                        }
                    },
                    onError: { message in
                        errorMessage = message
                    }
                )
                ScannerFrame()
            }
            .navigationTitle("扫码连接")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") {
                        dismiss()
                    }
                }
            }
            .alert("无法扫码", isPresented: scannerAlertIsPresented) {
                Button("知道了", role: .cancel) {
                    errorMessage = nil
                    dismiss()
                }
            } message: {
                Text(errorMessage ?? "")
            }
        }
    }

    private var scannerAlertIsPresented: Binding<Bool> {
        Binding(
            get: { errorMessage != nil },
            set: { isPresented in
                if !isPresented {
                    errorMessage = nil
                }
            }
        )
    }
}

private struct ScannerFrame: View {
    var body: some View {
        VStack(spacing: 18) {
            Spacer()
            RoundedRectangle(cornerRadius: 22)
                .stroke(.white, lineWidth: 3)
                .frame(width: 260, height: 260)
                .shadow(radius: 10)
            Text("对准 Mac 上的手机 App 连接二维码")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.white)
                .padding(.horizontal, 16)
                .padding(.vertical, 9)
                .background(.black.opacity(0.56), in: Capsule())
            Spacer()
        }
        .padding()
    }
}

private struct QRScannerView: UIViewControllerRepresentable {
    let onCode: (String) -> Void
    let onError: (String) -> Void

    func makeUIViewController(context: Context) -> QRScannerViewController {
        let controller = QRScannerViewController()
        controller.onCode = onCode
        controller.onError = onError
        return controller
    }

    func updateUIViewController(_ uiViewController: QRScannerViewController, context: Context) {}
}

private final class QRScannerViewController: UIViewController, @preconcurrency AVCaptureMetadataOutputObjectsDelegate {
    var onCode: ((String) -> Void)?
    var onError: ((String) -> Void)?

    private let session = AVCaptureSession()
    private var previewLayer: AVCaptureVideoPreviewLayer?
    private var didReadCode = false

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        configureCamera()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        previewLayer?.frame = view.bounds
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        stopSession()
    }

    private func configureCamera() {
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized:
            startCamera()
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { [weak self] granted in
                DispatchQueue.main.async {
                    if granted {
                        self?.startCamera()
                    } else {
                        self?.onError?("请在系统设置中允许苏晚访问相机")
                    }
                }
            }
        default:
            onError?("请在系统设置中允许苏晚访问相机")
        }
    }

    private func startCamera() {
        guard let camera = AVCaptureDevice.default(for: .video) else {
            onError?("当前设备没有可用相机")
            return
        }
        do {
            let input = try AVCaptureDeviceInput(device: camera)
            if session.canAddInput(input) {
                session.addInput(input)
            }
            let output = AVCaptureMetadataOutput()
            if session.canAddOutput(output) {
                session.addOutput(output)
                output.setMetadataObjectsDelegate(self, queue: DispatchQueue.main)
                output.metadataObjectTypes = [.qr]
            }
            let layer = AVCaptureVideoPreviewLayer(session: session)
            layer.videoGravity = .resizeAspectFill
            layer.frame = view.bounds
            view.layer.insertSublayer(layer, at: 0)
            previewLayer = layer
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                self?.session.startRunning()
            }
        } catch {
            onError?("相机启动失败，请稍后重试")
        }
    }

    private func stopSession() {
        guard session.isRunning else {
            return
        }
        DispatchQueue.global(qos: .userInitiated).async { [session] in
            session.stopRunning()
        }
    }

    func metadataOutput(
        _ output: AVCaptureMetadataOutput,
        didOutput metadataObjects: [AVMetadataObject],
        from connection: AVCaptureConnection
    ) {
        guard
            !didReadCode,
            let object = metadataObjects.first as? AVMetadataMachineReadableCodeObject,
            object.type == .qr,
            let code = object.stringValue
        else {
            return
        }
        didReadCode = true
        stopSession()
        onCode?(code)
    }
}
