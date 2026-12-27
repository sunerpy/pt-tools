// Package v2 provides site registry for managing site metadata and creation
package v2

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"go.uber.org/zap"
)

var (
	globalSiteRegistry     *SiteRegistry
	globalSiteRegistryOnce sync.Once
)

// GetGlobalSiteRegistry returns the global site registry singleton
func GetGlobalSiteRegistry() *SiteRegistry {
	globalSiteRegistryOnce.Do(func() {
		globalSiteRegistry = NewSiteRegistry(nil)
	})
	return globalSiteRegistry
}

// SiteMeta contains metadata for a site type
type SiteMeta struct {
	// ID is the unique site identifier (e.g., "mteam", "hdsky")
	ID string
	// Name is the human-readable site name
	Name string
	// Kind is the site architecture type
	Kind SiteKind
	// DefaultBaseURL is the default base URL for the site
	DefaultBaseURL string
	// AuthMethod is the authentication method
	AuthMethod AuthMethod
	// RateLimit is the default rate limit (requests per second)
	RateLimit float64
	// RateBurst is the default rate burst
	RateBurst int
}

// SiteRegistry manages site metadata and creation
type SiteRegistry struct {
	mu      sync.RWMutex
	sites   map[string]SiteMeta
	factory *SiteFactory
	logger  *zap.Logger
}

// NewSiteRegistry creates a new SiteRegistry with default site metadata
func NewSiteRegistry(logger *zap.Logger) *SiteRegistry {
	if logger == nil {
		logger = zap.NewNop()
	}

	registry := &SiteRegistry{
		sites:   make(map[string]SiteMeta),
		factory: NewSiteFactory(logger),
		logger:  logger,
	}

	// Register default sites
	registry.registerDefaults()

	return registry
}

// registerDefaults registers site metadata from SiteDefinitionRegistry
func (r *SiteRegistry) registerDefaults() {
	defRegistry := GetDefinitionRegistry()
	for _, def := range defRegistry.GetAll() {
		if def.Unavailable {
			continue
		}
		meta := r.siteMetaFromDefinition(def)
		r.Register(meta)
	}
}

func (r *SiteRegistry) siteMetaFromDefinition(def *SiteDefinition) SiteMeta {
	baseURL := ""
	if len(def.URLs) > 0 {
		baseURL = def.URLs[0]
	}

	authMethod := def.AuthMethod
	if authMethod == "" {
		authMethod = def.Schema.DefaultAuthMethod()
	}

	rateLimit := def.RateLimit
	if rateLimit == 0 {
		rateLimit = 2.0
	}

	rateBurst := def.RateBurst
	if rateBurst == 0 {
		rateBurst = 5
	}

	return SiteMeta{
		ID:             def.ID,
		Name:           def.Name,
		Kind:           def.Schema.ToSiteKind(),
		DefaultBaseURL: baseURL,
		AuthMethod:     authMethod,
		RateLimit:      rateLimit,
		RateBurst:      rateBurst,
	}
}

// Register adds or updates site metadata
func (r *SiteRegistry) Register(meta SiteMeta) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sites[meta.ID] = meta
	r.logger.Debug("Registered site metadata", zap.String("id", meta.ID), zap.String("kind", string(meta.Kind)))
}

// Get returns site metadata by ID
func (r *SiteRegistry) Get(id string) (SiteMeta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	meta, ok := r.sites[id]
	return meta, ok
}

// List returns all registered site IDs
func (r *SiteRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.sites))
	for id := range r.sites {
		ids = append(ids, id)
	}
	return ids
}

// SiteCredentials holds authentication credentials for a site
type SiteCredentials struct {
	Cookie  string
	APIKey  string
	Passkey string
}

// CreateSite creates a Site instance from registry metadata and credentials
func (r *SiteRegistry) CreateSite(siteID string, creds SiteCredentials, customBaseURL string) (Site, error) {
	meta, ok := r.Get(siteID)
	if !ok {
		return nil, fmt.Errorf("site %s not found in registry", siteID)
	}

	// Determine base URL
	baseURL := customBaseURL
	if baseURL == "" {
		baseURL = meta.DefaultBaseURL
	}
	if baseURL == "" {
		return nil, fmt.Errorf("no base URL available for site %s", siteID)
	}

	// Build options based on site kind
	var options []byte
	var err error

	switch meta.Kind {
	case SiteMTorrent:
		if creds.APIKey == "" {
			return nil, fmt.Errorf("site %s requires API key", siteID)
		}
		options, err = json.Marshal(MTorrentOptions{APIKey: creds.APIKey, Cookie: creds.Cookie})
	case SiteNexusPHP:
		if creds.Cookie == "" {
			return nil, fmt.Errorf("site %s requires cookie", siteID)
		}
		options, err = json.Marshal(NexusPHPOptions{Cookie: creds.Cookie})
	case SiteUnit3D:
		if creds.APIKey == "" {
			return nil, fmt.Errorf("site %s requires API key", siteID)
		}
		options, err = json.Marshal(Unit3DOptions{APIKey: creds.APIKey})
	case SiteGazelle:
		if creds.APIKey == "" && creds.Cookie == "" {
			return nil, fmt.Errorf("site %s requires API key or cookie", siteID)
		}
		options, err = json.Marshal(GazelleOptions{APIKey: creds.APIKey, Cookie: creds.Cookie})
	case SiteHDDolby:
		// Cookie 可选：时魔、签到与只知道种子编号的下载（辅种、转种等）用它
		if creds.APIKey == "" {
			return nil, fmt.Errorf("site %s requires API key (the RSS key from getrss.php)", siteID)
		}
		options, err = json.Marshal(HDDolbyOptions{APIKey: creds.APIKey, Cookie: creds.Cookie})
	case SiteRousi:
		if creds.Passkey == "" {
			return nil, fmt.Errorf("site %s requires passkey", siteID)
		}
		options, err = json.Marshal(RousiOptions{Passkey: creds.Passkey, Cookie: creds.Cookie})
	case SiteIPTorrents:
		if creds.Cookie == "" {
			return nil, fmt.Errorf("site %s requires cookie", siteID)
		}
		options, err = json.Marshal(IPTorrentsOptions{Cookie: creds.Cookie})
	case SiteFireFly:
		if creds.Cookie == "" {
			return nil, fmt.Errorf("site %s requires cookie", siteID)
		}
		options, err = json.Marshal(FireFlyOptions{Cookie: creds.Cookie})
	case SitePigGo:
		if creds.APIKey == "" {
			return nil, fmt.Errorf("site %s requires API key (the access token from 个人中心 → 安全设定)", siteID)
		}
		options, err = json.Marshal(PigGoOptions{APIKey: creds.APIKey})
	case SiteTTG:
		if creds.Cookie == "" {
			return nil, fmt.Errorf("site %s requires cookie", siteID)
		}
		options, err = json.Marshal(TTGOptions{Cookie: creds.Cookie})
	case SiteTorrentLeech:
		if creds.Cookie == "" {
			return nil, fmt.Errorf("site %s requires cookie", siteID)
		}
		options, err = json.Marshal(TorrentLeechOptions{Cookie: creds.Cookie})
	default:
		return nil, fmt.Errorf("unsupported site kind: %s", meta.Kind)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to marshal options for site %s: %w", siteID, err)
	}

	// Create site using factory
	site, err := r.factory.CreateSite(SiteConfig{
		Type:      string(meta.Kind),
		ID:        meta.ID,
		Name:      meta.Name,
		BaseURL:   baseURL,
		Options:   options,
		RateLimit: meta.RateLimit,
		RateBurst: meta.RateBurst,
	})
	if err != nil {
		return nil, err
	}
	if s, ok := site.(registeredSearchSite); ok {
		// 站点重建时比较实际请求地址，不在缓存里保存地址或凭据。
		s.setSearchAddress(searchAddressKey(baseURL))
	}
	return site, nil
}

type searchOrigin [sha256.Size]byte

type registeredSearchSite interface {
	searchAddress() searchOrigin
	setSearchAddress(searchOrigin)
}

func searchAddressKey(baseURL string) searchOrigin {
	return sha256.Sum256([]byte(strings.TrimRight(baseURL, "/")))
}

// UsesBaseURL 按 CreateSite 的同一规则判断是否已在使用该地址，空串表示站点的默认地址。
func (r *SiteRegistry) UsesBaseURL(site Site, baseURL string) bool {
	s, ok := site.(registeredSearchSite)
	if !ok {
		return false
	}
	if baseURL == "" {
		baseURL, _ = r.GetDefaultBaseURL(site.ID())
	}
	return s.searchAddress() == searchAddressKey(baseURL)
}

// GetSiteKind returns the site kind for a given site ID
func (r *SiteRegistry) GetSiteKind(siteID string) (SiteKind, bool) {
	meta, ok := r.Get(siteID)
	if !ok {
		return "", false
	}
	return meta.Kind, true
}

// GetDefaultBaseURL returns the default base URL for a given site ID
func (r *SiteRegistry) GetDefaultBaseURL(siteID string) (string, bool) {
	meta, ok := r.Get(siteID)
	if !ok {
		return "", false
	}
	return meta.DefaultBaseURL, true
}
