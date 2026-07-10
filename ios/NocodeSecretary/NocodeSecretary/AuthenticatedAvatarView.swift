import SwiftUI
import UIKit

struct AuthenticatedAvatarView: View {
    let avatarData: Data?
    var size: CGFloat = 58

    var body: some View {
        ZStack {
            Circle()
                .fill(SecretaryDesign.controlBackground)

            if let avatarData, let image = UIImage(data: avatarData) {
                Image(uiImage: image)
                    .resizable()
                    .scaledToFit()
                    .frame(width: size * 2.2, height: size * 2.2)
                    .offset(y: size * 0.34)
            } else {
                ProgressView()
                    .tint(SecretaryDesign.online)
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .overlay {
            Circle()
                .stroke(SecretaryDesign.header, lineWidth: 2)
        }
        .accessibilityLabel("当前秘书头像")
    }
}
