package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"nas-downloader/backend/internal/db"
)

type SessionManager struct {
	secret []byte
}

func NewSessionManager(secret string) *SessionManager {
	if secret == "" {
		secret = "change-this-secret"
	}
	return &SessionManager{secret: []byte(secret)}
}

func (m *SessionManager) Create(user db.User) string {
	expires := time.Now().Add(7 * 24 * time.Hour).Unix()
	payload := fmt.Sprintf("%d:%s:%d", user.ID, user.Role, expires)
	signature := m.sign(payload)
	return base64.RawURLEncoding.EncodeToString([]byte(payload + ":" + signature))
}

func (m *SessionManager) Parse(token string) (db.User, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return db.User{}, err
	}
	parts := strings.Split(string(raw), ":")
	if len(parts) != 4 {
		return db.User{}, errors.New("invalid session")
	}
	payload := strings.Join(parts[:3], ":")
	if !hmac.Equal([]byte(m.sign(payload)), []byte(parts[3])) {
		return db.User{}, errors.New("invalid session signature")
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return db.User{}, err
	}
	expires, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return db.User{}, err
	}
	if time.Now().Unix() > expires {
		return db.User{}, errors.New("session expired")
	}
	return db.User{ID: id, Role: parts[1]}, nil
}

func (m *SessionManager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
