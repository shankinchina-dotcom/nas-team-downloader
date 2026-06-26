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
