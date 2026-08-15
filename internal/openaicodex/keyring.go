package openaicodex

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/zalando/go-keyring"
)

// KeyringStore 使用系统钥匙串保存 ChatGPT OAuth 凭证。
type KeyringStore struct{}

// NewKeyringStore 创建 macOS Keychain/Windows Credential Manager 凭证存储。
func NewKeyringStore() KeyringStore { return KeyringStore{} }

func (KeyringStore) Load(_ context.Context) (Credential, error) {
	raw, err := keyring.Get(credentialService, credentialAccount)
	if errors.Is(err, keyring.ErrNotFound) {
		return Credential{}, ErrCredentialNotFound
	}
	if err != nil {
		return Credential{}, err
	}
	var credential Credential
	if err := json.Unmarshal([]byte(raw), &credential); err != nil {
		return Credential{}, err
	}
	if credential.AccessToken == "" || credential.RefreshToken == "" {
		return Credential{}, ErrCredentialNotFound
	}
	return credential, nil
}

func (KeyringStore) Save(_ context.Context, credential Credential) error {
	data, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	return keyring.Set(credentialService, credentialAccount, string(data))
}

func (KeyringStore) Delete(_ context.Context) error {
	err := keyring.Delete(credentialService, credentialAccount)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
