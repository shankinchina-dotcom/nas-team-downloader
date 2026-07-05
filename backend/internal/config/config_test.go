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
