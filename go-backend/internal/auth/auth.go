package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

const CookieName = "insight_session"
const SessionLifetime = 7 * 24 * time.Hour

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,32}$`)

func ValidUsername(value string) bool { return usernamePattern.MatchString(value) }

func HashPassword(value string) (string, error) {
	if len(value) < 12 || len(value) > 72 {
		return "", errors.New("密码长度须为 12–72 字节")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(value), bcrypt.DefaultCost)
	return string(hash), err
}

func CheckPassword(hash, value string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(value)) == nil
}

func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func CSRFToken(raw string) string {
	sum := sha256.Sum256([]byte("insight-csrf:" + raw))
	return hex.EncodeToString(sum[:])
}

func VerifyCSRF(raw, candidate string) bool {
	want := CSRFToken(raw)
	return subtle.ConstantTimeCompare([]byte(want), []byte(candidate)) == 1
}

func CreateSession(ctx context.Context, db *gorm.DB, userID uint64) (string, error) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(bytes[:])
	now := time.Now().UTC()
	err := db.WithContext(ctx).Create(&data.UserSession{
		TokenHash: tokenHash(raw), UserID: userID, ExpiresAt: now.Add(SessionLifetime), CreatedAt: now,
	}).Error
	return raw, err
}

func Authenticate(ctx context.Context, db *gorm.DB, request *http.Request) (data.User, string, error) {
	cookie, err := request.Cookie(CookieName)
	if err != nil || cookie.Value == "" {
		return data.User{}, "", errors.New("未登录")
	}
	var session data.UserSession
	if err := db.WithContext(ctx).Where("tokenHash = ? AND expiresAt > ?", tokenHash(cookie.Value), time.Now().UTC()).First(&session).Error; err != nil {
		return data.User{}, "", errors.New("会话已失效")
	}
	var user data.User
	if err := db.WithContext(ctx).Where("id = ? AND active = ?", session.UserID, true).First(&user).Error; err != nil {
		return data.User{}, "", errors.New("账号已停用")
	}
	return user, cookie.Value, nil
}

func RevokeSession(ctx context.Context, db *gorm.DB, raw string) error {
	return db.WithContext(ctx).Where("tokenHash = ?", tokenHash(raw)).Delete(&data.UserSession{}).Error
}
