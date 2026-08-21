package plugins

import (
	"crypto/ed25519"
	"encoding/base64"
)

const officialPublisherKeyID = "nocode-official-1"

// defaultTrustedPublishers 返回 NoCode 官方插件签名公钥。私钥只保存在独立签名环境中。
func defaultTrustedPublishers() map[string]ed25519.PublicKey {
	raw, err := base64.StdEncoding.DecodeString("rnjs+m/eZuyVBeiU9LOf93el6kEMeFqbWUZrzzqWvps=")
	if err != nil || len(raw) != ed25519.PublicKeySize {
		panic("NoCode 官方插件公钥无效")
	}
	return map[string]ed25519.PublicKey{officialPublisherKeyID: ed25519.PublicKey(raw)}
}
