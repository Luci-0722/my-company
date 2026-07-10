import SwiftUI

struct ChatView: View {
    @ObservedObject var viewModel: SecretaryViewModel
    @Environment(\.scenePhase) private var scenePhase

    private let quickCommands = ["查看今日待办", "汇报公司动态", "继续上次"]

    var body: some View {
        ZStack {
            SecretaryDesign.background
                .ignoresSafeArea()

            VStack(spacing: 0) {
                header
                Divider()
                    .overlay(SecretaryDesign.divider)
                conversation
                composer
            }
        }
        .sheet(isPresented: $viewModel.isSettingsPresented) {
            ConnectionSettingsView(viewModel: viewModel)
                .interactiveDismissDisabled(viewModel.requiresConnection)
        }
        .alert("提示", isPresented: alertIsPresented) {
            Button("知道了", role: .cancel) {
                viewModel.dismissAlert()
            }
        } message: {
            Text(viewModel.alertMessage ?? "")
        }
        .onAppear {
            if scenePhase == .active {
                viewModel.startPolling()
            }
        }
        .onDisappear {
            viewModel.stopPolling()
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active {
                viewModel.startPolling()
            } else {
                viewModel.stopPolling()
            }
        }
        .onChange(of: viewModel.isSettingsPresented) { _, isPresented in
            if !isPresented, scenePhase == .active {
                viewModel.startPolling()
            }
        }
    }

    private var alertIsPresented: Binding<Bool> {
        Binding(
            get: { viewModel.alertMessage != nil },
            set: { isPresented in
                if !isPresented {
                    viewModel.dismissAlert()
                }
            }
        )
    }

    private var header: some View {
        HStack(spacing: 13) {
            AuthenticatedAvatarView(avatarData: viewModel.avatarData)

            VStack(alignment: .leading, spacing: 3) {
                Text(viewModel.profile?.name ?? "秘书")
                    .font(.system(.title3, design: .serif, weight: .semibold))
                    .foregroundStyle(SecretaryDesign.ink)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)

                Text(viewModel.profile?.title ?? "董事长秘书")
                    .font(.footnote)
                    .foregroundStyle(SecretaryDesign.mutedInk)
                    .lineLimit(2)

                connectionStatus
            }

            Spacer(minLength: 8)

            Button {
                viewModel.presentSettings()
            } label: {
                Image(systemName: "gearshape")
                    .font(.system(size: 18, weight: .medium))
                    .foregroundStyle(SecretaryDesign.ink)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .accessibilityLabel("连接设置")
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 12)
        .background(SecretaryDesign.header)
    }

    private var connectionStatus: some View {
        HStack(spacing: 5) {
            Circle()
                .fill(viewModel.isConnected ? SecretaryDesign.online : SecretaryDesign.mutedInk)
                .frame(width: 6, height: 6)
            Text(viewModel.isConnected ? "Mac 远程在线" : "等待连接")
                .font(.caption2.weight(.medium))
        }
        .foregroundStyle(viewModel.isConnected ? SecretaryDesign.online : SecretaryDesign.mutedInk)
        .padding(.horizontal, 9)
        .padding(.vertical, 4)
        .background(SecretaryDesign.onlineBackground.opacity(viewModel.isConnected ? 1 : 0.55))
        .clipShape(Capsule())
        .accessibilityElement(children: .combine)
    }

    private var conversation: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 16) {
                    if !viewModel.messages.isEmpty {
                        Text("今天")
                            .font(.caption)
                            .foregroundStyle(SecretaryDesign.mutedInk)
                            .padding(.top, 4)
                    }

                    ForEach(viewModel.messages) { message in
                        MessageBubble(message: message)
                            .id(message.id)
                    }

                    if viewModel.isRunning {
                        RunningIndicator()
                            .id("secretary-running")
                    }

                    Color.clear
                        .frame(height: 1)
                        .id("conversation-bottom")
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 16)
            }
            .scrollDismissesKeyboard(.interactively)
            .refreshable {
                await viewModel.refresh()
            }
            .onChange(of: viewModel.messages) {
                scrollToNewest(proxy, animated: true)
            }
            .onChange(of: viewModel.isRunning) {
                scrollToNewest(proxy, animated: true)
            }
            .onChange(of: viewModel.isSending) {
                scrollToNewest(proxy, animated: true)
            }
        }
    }

    private func scrollToNewest(_ proxy: ScrollViewProxy, animated: Bool) {
        let action = {
            proxy.scrollTo("conversation-bottom", anchor: .bottom)
        }
        if animated {
            withAnimation(.easeOut(duration: 0.22), action)
        } else {
            action()
        }
    }

    private var composer: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("常用交代")
                .font(.caption.weight(.medium))
                .foregroundStyle(SecretaryDesign.mutedInk)

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(quickCommands, id: \.self) { command in
                        Button(command) {
                            Task {
                                await viewModel.sendQuickCommand(command)
                            }
                        }
                        .buttonStyle(QuickCommandButtonStyle())
                        .disabled(viewModel.isSending || viewModel.isRunning)
                    }
                }
            }

            HStack(alignment: .bottom, spacing: 10) {
                HStack(alignment: .bottom, spacing: 8) {
                    TextField(
                        "给\(viewModel.profile?.name ?? "秘书")发消息…",
                        text: $viewModel.draft,
                        axis: .vertical
                    )
                    .lineLimit(1...4)
                    .font(.body)
                    .foregroundStyle(SecretaryDesign.ink)
                    .accessibilityLabel("消息内容")
                    .submitLabel(.send)
                    .onSubmit {
                        guard viewModel.canSend else {
                            return
                        }
                        Task {
                            await viewModel.send()
                        }
                    }

                    Button(action: {}) {
                        Image(systemName: "mic")
                            .font(.system(size: 18, weight: .medium))
                            .foregroundStyle(SecretaryDesign.mutedInk)
                            .frame(width: 28, height: 28)
                    }
                    .disabled(true)
                    .accessibilityLabel("语音输入暂未开放")
                }
                .padding(.horizontal, 15)
                .padding(.vertical, 12)
                .background(SecretaryDesign.controlBackground)
                .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))

                Button {
                    Task {
                        await viewModel.send()
                    }
                } label: {
                    Group {
                        if viewModel.isSending {
                            ProgressView()
                                .tint(.white)
                        } else {
                            Image(systemName: "paperplane.fill")
                                .font(.system(size: 17, weight: .semibold))
                        }
                    }
                    .foregroundStyle(.white)
                    .frame(width: 48, height: 48)
                    .background(viewModel.canSend ? SecretaryDesign.brass : SecretaryDesign.mutedInk.opacity(0.35))
                    .clipShape(Circle())
                }
                .disabled(!viewModel.canSend)
                .accessibilityLabel(viewModel.isSending ? "正在发送" : "发送消息")
            }
        }
        .padding(.horizontal, 20)
        .padding(.top, 10)
        .padding(.bottom, 12)
        .background(SecretaryDesign.header)
        .overlay(alignment: .top) {
            Divider()
                .overlay(SecretaryDesign.divider)
        }
    }
}

private struct MessageBubble: View {
    let message: ChatMessage

    private var isUser: Bool {
        message.role == .user
    }

    var body: some View {
        HStack {
            if isUser {
                Spacer(minLength: 48)
            }

            VStack(alignment: isUser ? .trailing : .leading, spacing: 6) {
                Text(MessageTextFormatter.attributedText(from: message.content))
                    .font(.body)
                    .foregroundStyle(isUser ? Color.white : SecretaryDesign.ink)
                    .fixedSize(horizontal: false, vertical: true)

                Text(Self.time(from: message.createdAt))
                    .font(.caption2)
                    .foregroundStyle(isUser ? Color.white.opacity(0.72) : SecretaryDesign.mutedInk)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
            .background(isUser ? SecretaryDesign.userBubble : SecretaryDesign.assistantBubble)
            .clipShape(RoundedRectangle(cornerRadius: 17, style: .continuous))
            .shadow(color: Color.black.opacity(0.06), radius: 7, y: 3)
            .frame(maxWidth: 306, alignment: isUser ? .trailing : .leading)

            if !isUser {
                Spacer(minLength: 48)
            }
        }
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .combine)
    }

    private static func time(from value: String) -> String {
        guard let date = ISO8601DateFormatter().date(from: value) else {
            return ""
        }
        return date.formatted(date: .omitted, time: .shortened)
    }
}

enum MessageTextFormatter {
    static func attributedText(from content: String) -> AttributedString {
        let normalized = normalizeTables(in: content)
        let options = AttributedString.MarkdownParsingOptions(
            interpretedSyntax: .inlineOnlyPreservingWhitespace
        )
        return (try? AttributedString(markdown: normalized, options: options))
            ?? AttributedString(normalized)
    }

    private static func normalizeTables(in content: String) -> String {
        let lines = content
            .split(separator: "\n", omittingEmptySubsequences: false)
            .map(String.init)
        var normalized: [String] = []
        var index = 0
        var insideCodeFence = false

        while index < lines.count {
            let line = lines[index]
            if isCodeFence(line) {
                insideCodeFence.toggle()
                index += 1
                continue
            }
            if insideCodeFence {
                normalized.append(line)
                index += 1
                continue
            }
            guard
                index + 1 < lines.count,
                let header = tableCells(in: line),
                header.count >= 2,
                let separators = tableCells(in: lines[index + 1]),
                separators.count == header.count,
                separators.allSatisfy(isTableSeparatorCell)
            else {
                normalized.append(line)
                index += 1
                continue
            }

            normalized.append(header.joined(separator: " · "))
            index += 2
            while
                index < lines.count,
                !isCodeFence(lines[index]),
                let row = tableCells(in: lines[index]),
                row.count == header.count
            {
                normalized.append(row.joined(separator: " · "))
                index += 1
            }
        }

        return normalized.joined(separator: "\n")
    }

    private static func tableCells(in line: String) -> [String]? {
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        guard trimmed.hasPrefix("|"), trimmed.hasSuffix("|") else {
            return nil
        }
        var cells: [String] = []
        var current = ""
        var escaped = false
        for character in trimmed.dropFirst().dropLast() {
            if escaped {
                if character != "|" {
                    current.append("\\")
                }
                current.append(character)
                escaped = false
            } else if character == "\\" {
                escaped = true
            } else if character == "|" {
                cells.append(current.trimmingCharacters(in: .whitespaces))
                current = ""
            } else {
                current.append(character)
            }
        }
        if escaped {
            current.append("\\")
        }
        cells.append(current.trimmingCharacters(in: .whitespaces))
        return cells.isEmpty ? nil : cells
    }

    private static func isCodeFence(_ line: String) -> Bool {
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        return trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~")
    }

    private static func isTableSeparatorCell(_ cell: String) -> Bool {
        !cell.isEmpty
            && cell.contains("-")
            && cell.allSatisfy { $0 == "-" || $0 == ":" }
    }
}

private struct RunningIndicator: View {
    var body: some View {
        HStack(spacing: 8) {
            HStack(spacing: 4) {
                Circle().opacity(1)
                Circle().opacity(0.65)
                Circle().opacity(0.35)
            }
            .foregroundStyle(SecretaryDesign.online)
            .frame(width: 30, height: 6)

            Text("秘书正在处理")
                .font(.caption)
                .foregroundStyle(SecretaryDesign.mutedInk)

            Spacer()
        }
        .padding(.leading, 20)
        .accessibilityElement(children: .combine)
    }
}

private struct QuickCommandButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.caption.weight(.medium))
            .foregroundStyle(SecretaryDesign.ink)
            .padding(.horizontal, 10)
            .frame(minHeight: 36)
            .background(SecretaryDesign.onlineBackground.opacity(configuration.isPressed ? 0.65 : 0.85))
            .clipShape(Capsule())
            .overlay {
                Capsule()
                    .stroke(SecretaryDesign.divider, lineWidth: 0.75)
            }
    }
}
