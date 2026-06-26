package rules

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"nas-downloader/backend/internal/db"
	"nas-downloader/backend/internal/parser"
)

type Service struct {
	store     *db.Store
	updateURL string
	client    *http.Client
}

type UpdateResult struct {
	CurrentVersion string `json:"currentVersion"`
	RemoteVersion  string `json:"remoteVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
}

func NewService(store *db.Store, updateURL string) *Service {
	return &Service{
		store:     store,
		updateURL: updateURL,
		client:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *Service) Current(ctx context.Context) (parser.RuleSet, error) {
	record, err := s.store.ActiveRule(ctx)
	if err == nil {
		var rules parser.RuleSet
		if json.Unmarshal([]byte(record.Content), &rules) == nil {
			return rules, nil
		}
	}
	if !errors.Is(err, sql.ErrNoRows) && err != nil {
		return parser.RuleSet{}, err
	}
	return defaultRules(), nil
}

func (s *Service) CheckUpdate(ctx context.Context) (UpdateResult, error) {
	current, _ := s.Current(ctx)
	if s.updateURL == "" {
		return UpdateResult{CurrentVersion: current.Version, RemoteVersion: current.Version, HasUpdate: false}, nil
	}
	remote, err := s.fetch(ctx)
	if err != nil {
		return UpdateResult{}, err
	}
	return UpdateResult{CurrentVersion: current.Version, RemoteVersion: remote.Version, HasUpdate: remote.Version != current.Version}, nil
}

func (s *Service) Update(ctx context.Context) (UpdateResult, error) {
	current, _ := s.Current(ctx)
	if s.updateURL == "" {
		return UpdateResult{CurrentVersion: current.Version, RemoteVersion: current.Version, HasUpdate: false}, nil
	}
	remote, err := s.fetch(ctx)
	if err != nil {
		return UpdateResult{}, err
	}
	if remote.Version == "" || len(remote.Platforms) == 0 {
		return UpdateResult{}, errors.New("remote rule is invalid")
	}
	raw, _ := json.Marshal(remote)
	if err := s.store.SaveRule(ctx, remote.Version, string(raw)); err != nil {
		return UpdateResult{}, err
	}
	return UpdateResult{CurrentVersion: current.Version, RemoteVersion: remote.Version, HasUpdate: remote.Version != current.Version}, nil
}

func (s *Service) fetch(ctx context.Context) (parser.RuleSet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.updateURL, nil)
	if err != nil {
		return parser.RuleSet{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return parser.RuleSet{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parser.RuleSet{}, errors.New("rule update request failed")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return parser.RuleSet{}, err
	}
	var rules parser.RuleSet
	if err := json.Unmarshal(body, &rules); err != nil {
		return parser.RuleSet{}, err
	}
	return rules, nil
}

func defaultRules() parser.RuleSet {
	return parser.RuleSet{
		Version: "builtin-2026-06-26",
		Platforms: map[string]parser.PlatformRule{
			"douyin":   {Domains: []string{"douyin.com", "iesdouyin.com"}},
			"wechat":   {Domains: []string{"mp.weixin.qq.com", "channels.weixin.qq.com", "qq.com"}},
			"xhs":      {Domains: []string{"xiaohongshu.com", "xhslink.com"}},
			"bilibili": {Domains: []string{"bilibili.com", "b23.tv"}},
		},
	}
}
