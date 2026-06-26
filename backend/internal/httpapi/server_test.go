package httpapi

import (
	"strings"
	"testing"
	"time"

	"nas-downloader/backend/internal/config"
	"nas-downloader/backend/internal/db"
)

func TestDownloadContentDispositionUsesSafeUTF8Filename(t *testing.T) {
	file := db.FileAsset{
		FileName: "影视二创/口播剪辑：AI粗剪全包了！",
		FilePath: "/data/downloads/user-1/2026-06-26/video.mp4",
	}

	header := downloadContentDisposition(file)

	if !strings.Contains(header, `filename="download.mp4"`) {
		t.Fatalf("expected ascii fallback with extension, got %q", header)
	}
	if !strings.Contains(header, `filename*=UTF-8''`) {
		t.Fatalf("expected utf8 filename parameter, got %q", header)
	}
	if strings.Contains(header, "/") {
		t.Fatalf("header contains unsafe path separator: %q", header)
	}
	if !strings.Contains(header, "%E5%BD%B1%E8%A7%86%E4%BA%8C%E5%88%9B_%E5%8F%A3%E6%92%AD%E5%89%AA%E8%BE%91") {
		t.Fatalf("expected escaped sanitized utf8 filename, got %q", header)
	}
}

func TestDownloadTokenRoundTripIsScopedToFile(t *testing.T) {
	server := Server{cfg: config.Config{SessionSecret: "test-secret"}}
	user := db.User{ID: 7, Role: db.RoleMember}

	token := server.createDownloadToken(user, 42, time.Now().Add(time.Minute))

	parsed, err := server.parseDownloadToken(token, 42)
	if err != nil {
		t.Fatalf("parse download token: %v", err)
	}
	if parsed.ID != user.ID || parsed.Role != user.Role {
		t.Fatalf("unexpected user from token: %+v", parsed)
	}
	if _, err := server.parseDownloadToken(token, 43); err == nil {
		t.Fatal("expected token to be rejected for another file")
	}
}
