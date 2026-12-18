package analysis

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
)

type AIConfig struct {
	APIKey      string  `json:"apiKey"`
	BaseURL     string  `json:"baseUrl"`
	Model       string  `json:"model"`
	Temperature float64 `json:"temperature"`
}

type Credentials struct{ AEAD cipher.AEAD }

// LoadCredentials uses the explicit environment key first. Local development may
// reuse the key created by start.cmd, so go run works from the backend directory.
func LoadCredentials(getenv func(string) string, localKeyFile string) (Credentials, error) {
	encoded := strings.TrimSpace(getenv("ANALYSIS_ENCRYPTION_KEY"))
	if getenv("GO_ENV") != "production" && getenv("NODE_ENV") != "production" {
		if contents, err := os.ReadFile(localKeyFile); err == nil {
			saved := strings.TrimSpace(string(contents))
			if saved != "" && encoded != "" && saved != encoded {
				return Credentials{}, errors.New("ANALYSIS_ENCRYPTION_KEY 与 .local/analysis.key 不一致；请继续使用原密钥")
			}
			if encoded == "" {
				encoded = saved
			}
		}
	}
	return NewCredentials(encoded)
}

func NewCredentials(encodedKey string) (Credentials, error) {
	if encodedKey == "" {
		return Credentials{}, errors.New("未设置 ANALYSIS_ENCRYPTION_KEY；可在 go-backend 运行 start.cmd 生成并复用 .local/analysis.key，或为 API 和 Worker 设置相同的环境变量")
	}
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != 32 {
		return Credentials{}, errors.New("ANALYSIS_ENCRYPTION_KEY 必须是 32 字节密钥的 Base64 编码")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return Credentials{}, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return Credentials{}, err
	}
	return Credentials{AEAD: aead}, nil
}

func (c Credentials) Encrypt(jobID uint64, config AIConfig) (nonce, ciphertext []byte, err error) {
	return c.EncryptScoped(strconv.FormatUint(jobID, 10), config)
}

func (c Credentials) EncryptScoped(scope string, config AIConfig) (nonce, ciphertext []byte, err error) {
	plaintext, err := json.Marshal(config)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, c.AEAD.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	ciphertext = c.AEAD.Seal(nil, nonce, plaintext, []byte(scope))
	return nonce, ciphertext, nil
}

func (c Credentials) Decrypt(jobID uint64, nonce, ciphertext []byte) (AIConfig, error) {
	return c.DecryptScoped(strconv.FormatUint(jobID, 10), nonce, ciphertext)
}

func (c Credentials) DecryptScoped(scope string, nonce, ciphertext []byte) (AIConfig, error) {
	plaintext, err := c.AEAD.Open(nil, nonce, ciphertext, []byte(scope))
	if err != nil {
		return AIConfig{}, errors.New("分析任务凭据解密失败")
	}
	var config AIConfig
	if err := json.Unmarshal(plaintext, &config); err != nil {
		return AIConfig{}, errors.New("分析任务凭据格式无效")
	}
	return config, nil
}
