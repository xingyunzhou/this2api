package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/this2api/this2api/internal/config"
	"github.com/this2api/this2api/internal/model"
)

// deriveAESKey derives a 32-byte AES key from the app's secret key.
func deriveAESKey() []byte {
	h := sha256.Sum256([]byte(config.C.Auth.SecretKey))
	return h[:]
}

func encryptKey(plainKey string) (string, error) {
	key := deriveAESKey()
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aesGCM.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := aesGCM.Seal(nonce, nonce, []byte(plainKey), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func decryptKey(encrypted string) (string, error) {
	key := deriveAESKey()
	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := aesGCM.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}
	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

func GenerateAPIKey() (plainKey string, keyHash string, keyPrefix string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", "", fmt.Errorf("failed to generate random bytes: %w", err)
	}
	plainKey = "sk-" + hex.EncodeToString(b)
	hash := sha256.Sum256([]byte(plainKey))
	keyHash = hex.EncodeToString(hash[:])
	keyPrefix = plainKey[:11] + "..."
	return
}

func HashAPIKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])
}

func CreateAPIKey(name string) (*model.APIKey, string, error) {
	plainKey, keyHash, keyPrefix, err := GenerateAPIKey()
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate api key: %w", err)
	}

	encrypted, err := encryptKey(plainKey)
	if err != nil {
		return nil, "", fmt.Errorf("failed to encrypt api key: %w", err)
	}

	apiKey := &model.APIKey{
		Name:         name,
		KeyHash:      keyHash,
		KeyPrefix:    keyPrefix,
		KeyEncrypted: encrypted,
		IsActive:     true,
		RateLimit:    60,
	}
	if err := DB.Create(apiKey).Error; err != nil {
		return nil, "", fmt.Errorf("failed to create api key: %w", err)
	}
	return apiKey, plainKey, nil
}

func GetAPIKeyByHash(hash string) (*model.APIKey, error) {
	var key model.APIKey
	err := DB.Where("key_hash = ? AND is_active = ?", hash, true).First(&key).Error
	if err != nil {
		return nil, err
	}
	return &key, nil
}

// APIKeyWithDecrypted is a response struct that includes the decrypted key.
type APIKeyWithDecrypted struct {
	model.APIKey
	Key string `json:"key"`
}

func GetAllAPIKeys() ([]APIKeyWithDecrypted, error) {
	var keys []model.APIKey
	err := DB.Order("id desc").Find(&keys).Error
	if err != nil {
		return nil, err
	}

	result := make([]APIKeyWithDecrypted, len(keys))
	for i, k := range keys {
		decrypted := k.KeyPrefix // fallback to prefix if decrypt fails
		if k.KeyEncrypted != "" {
			if plain, err := decryptKey(k.KeyEncrypted); err == nil {
				decrypted = plain
			} else {
				log.Printf("[WARN] failed to decrypt API key %d (%s): %v", k.ID, k.KeyPrefix, err)
				decrypted = k.KeyPrefix + " (decrypt failed)"
			}
		}
		result[i] = APIKeyWithDecrypted{APIKey: k, Key: decrypted}
	}
	return result, nil
}

func DeleteAPIKey(id uint) error {
	return DB.Delete(&model.APIKey{}, id).Error
}

func UpdateAPIKeyUsage(id uint) error {
	now := time.Now()
	return DB.Model(&model.APIKey{}).Where("id = ?", id).Updates(map[string]interface{}{
		"total_requests": DB.Raw("total_requests + 1"),
		"last_used_at":   &now,
	}).Error
}
