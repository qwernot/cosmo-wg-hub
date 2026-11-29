package store

import (
	"context"
	"encoding/base64"
)

// SetEncryptedSetting 使用主密钥加密后以 base64 写入 settings 表。
func (s *Store) SetEncryptedSetting(ctx context.Context, key, plaintext string) error {
	if s.box == nil {
		return s.SetSetting(ctx, key, plaintext)
	}
	sealed, err := s.box.SealString(plaintext)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, key, base64.StdEncoding.EncodeToString(sealed))
}

// GetEncryptedSetting 从 settings 表读取并解密；不存在时返回空串。
func (s *Store) GetEncryptedSetting(ctx context.Context, key string) (string, error) {
	raw := s.GetSetting(ctx, key, "")
	if raw == "" {
		return "", nil
	}
	if s.box == nil {
		return raw, nil
	}
	buf, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", err
	}
	plain, err := s.box.OpenString(buf)
	if err != nil {
		return "", err
	}
	return plain, nil
}
