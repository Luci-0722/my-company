import SwiftUI

@main
struct NocodeSecretaryApp: App {
    @StateObject private var viewModel = SecretaryViewModel()

    var body: some Scene {
        WindowGroup {
            ChatView(viewModel: viewModel)
                .preferredColorScheme(.light)
        }
    }
}
