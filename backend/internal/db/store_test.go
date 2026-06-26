package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMigrateIsIdempotentAndCreatesAdmin(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if err := store.EnsureAdmin(ctx, "secret123"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	user, err := store.Authenticate(ctx, "admin", "secret123")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if user.Role != "admin" {
		t.Fatalf("expected admin role, got %q", user.Role)
	}
}

func TestInviteCanCreateMemberAndCannotBeReused(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := store.EnsureAdmin(ctx, "secret123"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	admin, err := store.Authenticate(ctx, "admin", "secret123")
	if err != nil {
		t.Fatalf("authenticate admin: %v", err)
	}
	invite, err := store.CreateInvite(ctx, admin.ID)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	member, err := store.RegisterWithInvite(ctx, "member", "pass12345", invite.Code)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if member.Role != "member" {
		t.Fatalf("expected member, got %q", member.Role)
	}
	if _, err := store.RegisterWithInvite(ctx, "other", "pass12345", invite.Code); err == nil {
		t.Fatal("expected reused invite to fail")
	}
}

func TestEmptyListsReturnNonNilSlices(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	user := User{ID: 1, Role: RoleMember}
	tasks, err := store.ListTasks(ctx, user)
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if tasks == nil {
		t.Fatal("expected empty tasks slice, got nil")
	}

	files, err := store.ListFiles(ctx, user)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	if files == nil {
		t.Fatal("expected empty files slice, got nil")
	}
}

func TestResourceHeadersPersistToQueuedTask(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	_, resources, err := store.CreateBatch(ctx, 7, "https://www.bilibili.com/video/BV1mWVg6CEd1", []Resource{{
		Platform:    "bilibili",
		Type:        "video",
		URL:         "https://upos.example.com/video.mp4",
		Title:       "demo",
		Suffix:      ".mp4",
		ContentType: "video/mp4",
		Headers: map[string]string{
			"Referer":    "https://www.bilibili.com/video/BV1mWVg6CEd1",
			"User-Agent": "Mozilla/5.0",
		},
	}})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if _, err := store.CreateTasks(ctx, 7, []int64{resources[0].ID}); err != nil {
		t.Fatalf("create tasks: %v", err)
	}

	_, resource, err := store.NextQueuedTask(ctx)
	if err != nil {
		t.Fatalf("next queued task: %v", err)
	}
	if resource.Headers["Referer"] != "https://www.bilibili.com/video/BV1mWVg6CEd1" {
		t.Fatalf("headers were not persisted: %+v", resource.Headers)
	}
}
