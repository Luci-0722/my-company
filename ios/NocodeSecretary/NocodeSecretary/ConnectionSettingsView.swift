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

    var body: some View {
        NavigationStack {
            Form {
                Section("连接 Mac") {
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
            _ = await viewModel.testAndSave(candidate)
        }
    }
}
