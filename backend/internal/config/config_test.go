package config

import "testing"

func TestLoadDouyinResolverURL(t *testing.T) {
	t.Setenv("DOUYIN_RESOLVER_URL", "http://douyin-resolver:8090")

	cfg := Load()

	if cfg.DouyinResolverURL != "http://douyin-resolver:8090" {
		t.Fatalf("expected resolver URL from environment, got %q", cfg.DouyinResolverURL)
	}
}

func TestLoadDouyinResolverURLDefaultsToEmpty(t *testing.T) {
	t.Setenv("DOUYIN_RESOLVER_URL", "")

	if got := Load().DouyinResolverURL; got != "" {
		t.Fatalf("expected empty resolver URL by default, got %q", got)
	}
}

func TestLoadXhsResolverURL(t *testing.T) {
	t.Setenv("XHS_RESOLVER_URL", "http://xhs-resolver:5556")

	cfg := Load()

	if cfg.XhsResolverURL != "http://xhs-resolver:5556" {
		t.Fatalf("expected resolver URL from environment, got %q", cfg.XhsResolverURL)
	}
}

func TestLoadXhsResolverURLDefaultsToEmpty(t *testing.T) {
	t.Setenv("XHS_RESOLVER_URL", "")

	if got := Load().XhsResolverURL; got != "" {
		t.Fatalf("expected empty resolver URL by default, got %q", got)
	}
}
