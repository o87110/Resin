package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Resinat/Resin/internal/config"
	"github.com/Resinat/Resin/internal/model"
	"github.com/Resinat/Resin/internal/node"
	"github.com/Resinat/Resin/internal/platform"
	"github.com/Resinat/Resin/internal/state"
)

// ------------------------------------------------------------------
// Platform
// ------------------------------------------------------------------

// PlatformResponse is the API response model for a platform.
type PlatformResponse struct {
	ID                               string                       `json:"id"`
	Name                             string                       `json:"name"`
	StickyTTL                        string                       `json:"sticky_ttl"`
	RegexFilters                     []string                     `json:"regex_filters"`
	ExcludeRegexFilters              []string                     `json:"exclude_regex_filters"`
	RegionFilters                    []string                     `json:"region_filters"`
	PriorityTiers                    []model.PlatformPriorityTier `json:"priority_tiers"`
	RoutableNodeCount                int                          `json:"routable_node_count"`
	ReverseProxyMissAction           string                       `json:"reverse_proxy_miss_action"`
	ReverseProxyEmptyAccountBehavior string                       `json:"reverse_proxy_empty_account_behavior"`
	ReverseProxyFixedAccountHeader   string                       `json:"reverse_proxy_fixed_account_header"`
	AllocationPolicy                 string                       `json:"allocation_policy"`
	ProxyToken                       string                       `json:"proxy_token"`
	ProxyTokenSet                    bool                         `json:"proxy_token_set"`
	PassiveCircuitBreakerDisabled    bool                         `json:"passive_circuit_breaker_disabled"`
	UpdatedAt                        string                       `json:"updated_at"`
}

func platformToResponse(p model.Platform) PlatformResponse {
	behavior := normalizePlatformEmptyAccountBehavior(p.ReverseProxyEmptyAccountBehavior)
	fixedHeader := normalizeHeaderFieldName(p.ReverseProxyFixedAccountHeader)
	return PlatformResponse{
		ID:                               p.ID,
		Name:                             p.Name,
		StickyTTL:                        time.Duration(p.StickyTTLNs).String(),
		RegexFilters:                     append([]string{}, p.RegexFilters...),
		ExcludeRegexFilters:              append([]string{}, p.ExcludeRegexFilters...),
		RegionFilters:                    append([]string{}, p.RegionFilters...),
		PriorityTiers:                    platform.NormalizePriorityTiers(p.PriorityTiers),
		RoutableNodeCount:                0,
		ReverseProxyMissAction:           p.ReverseProxyMissAction,
		ReverseProxyEmptyAccountBehavior: behavior,
		ReverseProxyFixedAccountHeader:   fixedHeader,
		AllocationPolicy:                 p.AllocationPolicy,
		ProxyToken:                       p.ProxyToken,
		ProxyTokenSet:                    p.ProxyToken != "",
		PassiveCircuitBreakerDisabled:    p.PassiveCircuitBreakerDisabled,
		UpdatedAt:                        time.Unix(0, p.UpdatedAtNs).UTC().Format(time.RFC3339Nano),
	}
}

func platformToListResponse(p model.Platform) PlatformResponse {
	resp := platformToResponse(p)
	resp.ProxyToken = ""
	return resp
}

func (s *ControlPlaneService) withRoutableNodeCount(resp PlatformResponse) PlatformResponse {
	if s == nil || s.Pool == nil {
		return resp
	}
	plat, ok := s.Pool.GetPlatform(resp.ID)
	if !ok || plat == nil {
		return resp
	}
	resp.RoutableNodeCount = plat.View().Size()
	return resp
}

type platformConfig struct {
	Name                             string
	StickyTTLNs                      int64
	RegexFilters                     []string
	ExcludeRegexFilters              []string
	RegionFilters                    []string
	PriorityTiers                    []model.PlatformPriorityTier
	ReverseProxyMissAction           string
	ReverseProxyEmptyAccountBehavior string
	ReverseProxyFixedAccountHeader   string
	AllocationPolicy                 string
	ProxyToken                       string
	PassiveCircuitBreakerDisabled    bool
}

func normalizePlatformMissAction(raw string) string {
	normalized := platform.NormalizeReverseProxyMissAction(raw)
	if normalized == "" {
		return ""
	}
	return string(normalized)
}

func normalizePlatformEmptyAccountBehavior(raw string) string {
	if platform.ReverseProxyEmptyAccountBehavior(raw).IsValid() {
		return raw
	}
	return string(platform.ReverseProxyEmptyAccountBehaviorRandom)
}

func (s *ControlPlaneService) defaultPlatformConfig(name string) platformConfig {
	return platformConfig{
		Name:                   name,
		StickyTTLNs:            int64(s.EnvCfg.DefaultPlatformStickyTTL),
		RegexFilters:           append([]string{}, s.EnvCfg.DefaultPlatformRegexFilters...),
		ExcludeRegexFilters:    []string{},
		RegionFilters:          append([]string{}, s.EnvCfg.DefaultPlatformRegionFilters...),
		PriorityTiers:          []model.PlatformPriorityTier{},
		ReverseProxyMissAction: s.EnvCfg.DefaultPlatformReverseProxyMissAction,
		ReverseProxyEmptyAccountBehavior: normalizePlatformEmptyAccountBehavior(
			s.EnvCfg.DefaultPlatformReverseProxyEmptyAccountBehavior,
		),
		ReverseProxyFixedAccountHeader: normalizeHeaderFieldName(
			s.EnvCfg.DefaultPlatformReverseProxyFixedAccountHeader,
		),
		AllocationPolicy: s.EnvCfg.DefaultPlatformAllocationPolicy,
		ProxyToken:       "",
	}
}

func platformConfigFromModel(mp model.Platform) platformConfig {
	return platformConfig{
		Name:                             mp.Name,
		StickyTTLNs:                      mp.StickyTTLNs,
		RegexFilters:                     append([]string{}, mp.RegexFilters...),
		ExcludeRegexFilters:              append([]string{}, mp.ExcludeRegexFilters...),
		RegionFilters:                    append([]string{}, mp.RegionFilters...),
		PriorityTiers:                    platform.NormalizePriorityTiers(mp.PriorityTiers),
		ReverseProxyMissAction:           mp.ReverseProxyMissAction,
		ReverseProxyEmptyAccountBehavior: normalizePlatformEmptyAccountBehavior(mp.ReverseProxyEmptyAccountBehavior),
		ReverseProxyFixedAccountHeader:   normalizeHeaderFieldName(mp.ReverseProxyFixedAccountHeader),
		AllocationPolicy:                 mp.AllocationPolicy,
		ProxyToken:                       mp.ProxyToken,
		PassiveCircuitBreakerDisabled:    mp.PassiveCircuitBreakerDisabled,
	}
}

func (cfg platformConfig) toModel(id string, updatedAtNs int64) model.Platform {
	return model.Platform{
		ID:                               id,
		Name:                             cfg.Name,
		StickyTTLNs:                      cfg.StickyTTLNs,
		RegexFilters:                     append([]string{}, cfg.RegexFilters...),
		ExcludeRegexFilters:              append([]string{}, cfg.ExcludeRegexFilters...),
		RegionFilters:                    append([]string{}, cfg.RegionFilters...),
		PriorityTiers:                    platform.NormalizePriorityTiers(cfg.PriorityTiers),
		ReverseProxyMissAction:           cfg.ReverseProxyMissAction,
		ReverseProxyEmptyAccountBehavior: cfg.ReverseProxyEmptyAccountBehavior,
		ReverseProxyFixedAccountHeader:   cfg.ReverseProxyFixedAccountHeader,
		AllocationPolicy:                 cfg.AllocationPolicy,
		ProxyToken:                       cfg.ProxyToken,
		PassiveCircuitBreakerDisabled:    cfg.PassiveCircuitBreakerDisabled,
		UpdatedAtNs:                      updatedAtNs,
	}
}

func (cfg platformConfig) toRuntime(id string) (*platform.Platform, error) {
	compiledRegexFilters, err := platform.CompileRegexFilters(cfg.RegexFilters)
	if err != nil {
		return nil, err
	}
	compiledExcludeRegexFilters, err := platform.CompileExcludeRegexFilters(cfg.ExcludeRegexFilters)
	if err != nil {
		return nil, err
	}
	priorityTiers, err := platform.CompilePriorityTiers(cfg.PriorityTiers)
	if err != nil {
		return nil, err
	}
	plat := platform.NewConfiguredPlatform(
		id,
		cfg.Name,
		compiledRegexFilters,
		compiledExcludeRegexFilters,
		cfg.RegionFilters,
		priorityTiers,
		cfg.StickyTTLNs,
		cfg.ReverseProxyMissAction,
		cfg.ReverseProxyEmptyAccountBehavior,
		cfg.ReverseProxyFixedAccountHeader,
		cfg.AllocationPolicy,
		cfg.PassiveCircuitBreakerDisabled,
	)
	plat.ProxyToken = cfg.ProxyToken
	return plat, nil
}

func validatePlatformMissAction(raw string) *ServiceError {
	if normalizePlatformMissAction(raw) != "" {
		return nil
	}
	return invalidArg(fmt.Sprintf(
		"reverse_proxy_miss_action: must be %s or %s",
		platform.ReverseProxyMissActionTreatAsEmpty,
		platform.ReverseProxyMissActionReject,
	))
}

func validatePlatformEmptyAccountBehavior(raw string) *ServiceError {
	if platform.ReverseProxyEmptyAccountBehavior(raw).IsValid() {
		return nil
	}
	return invalidArg(fmt.Sprintf(
		"reverse_proxy_empty_account_behavior: must be %s, %s, or %s",
		platform.ReverseProxyEmptyAccountBehaviorRandom,
		platform.ReverseProxyEmptyAccountBehaviorFixedHeader,
		platform.ReverseProxyEmptyAccountBehaviorAccountHeaderRule,
	))
}

func normalizeHeaderFieldName(raw string) string {
	normalized, _, err := platform.NormalizeFixedAccountHeaders(raw)
	if err != nil {
		return strings.TrimSpace(raw)
	}
	return normalized
}

func validatePlatformEmptyAccountConfig(cfg *platformConfig) *ServiceError {
	if cfg == nil {
		return invalidArg("platform config is required")
	}
	if err := validatePlatformEmptyAccountBehavior(cfg.ReverseProxyEmptyAccountBehavior); err != nil {
		return err
	}
	normalizedFixedHeaders, fixedHeaders, err := platform.NormalizeFixedAccountHeaders(cfg.ReverseProxyFixedAccountHeader)
	if err != nil {
		return invalidArg("reverse_proxy_fixed_account_header: " + err.Error())
	}
	cfg.ReverseProxyFixedAccountHeader = normalizedFixedHeaders
	if cfg.ReverseProxyEmptyAccountBehavior == string(platform.ReverseProxyEmptyAccountBehaviorFixedHeader) &&
		len(fixedHeaders) == 0 {
		return invalidArg(
			"reverse_proxy_fixed_account_header: required when reverse_proxy_empty_account_behavior is FIXED_HEADER",
		)
	}
	return nil
}

func validatePlatformAllocationPolicy(raw string) *ServiceError {
	if platform.AllocationPolicy(raw).IsValid() {
		return nil
	}
	return invalidArg(fmt.Sprintf(
		"allocation_policy: must be %s, %s, or %s",
		platform.AllocationPolicyBalanced,
		platform.AllocationPolicyPreferLowLatency,
		platform.AllocationPolicyPreferIdleIP,
	))
}

func validatePlatformProxyToken(raw string, authVersion config.AuthVersion) *ServiceError {
	if raw == "" {
		return nil
	}
	if raw == "api" || raw == "healthz" || raw == "ui" {
		return invalidArg("proxy_token: must not be reserved keyword: api, healthz, ui")
	}
	switch config.NormalizeAuthVersion(string(authVersion)) {
	case config.AuthVersionV1:
		if err := config.ValidateProxyTokenForV1(raw); err != nil {
			return invalidArg("proxy_token: " + err.Error())
		}
	case config.AuthVersionLegacyV0, "":
		if strings.Contains(raw, ":") || strings.Contains(raw, "@") {
			return invalidArg("proxy_token: must not contain ':' or '@'")
		}
	default:
		if strings.Contains(raw, ":") || strings.Contains(raw, "@") {
			return invalidArg("proxy_token: must not contain ':' or '@'")
		}
	}
	return nil
}

func validatePlatformPriorityTiers(tiers []model.PlatformPriorityTier) *ServiceError {
	if err := platform.ValidatePriorityTiers(tiers); err != nil {
		return invalidArg(err.Error())
	}
	return nil
}

func setPlatformStickyTTL(cfg *platformConfig, d time.Duration) *ServiceError {
	if d <= 0 {
		return invalidArg("sticky_ttl: must be > 0")
	}
	cfg.StickyTTLNs = int64(d)
	return nil
}

func setPlatformMissAction(cfg *platformConfig, missAction string) *ServiceError {
	if err := validatePlatformMissAction(missAction); err != nil {
		return err
	}
	cfg.ReverseProxyMissAction = normalizePlatformMissAction(missAction)
	return nil
}

func setPlatformEmptyAccountBehavior(cfg *platformConfig, behavior string) *ServiceError {
	if err := validatePlatformEmptyAccountBehavior(behavior); err != nil {
		return err
	}
	cfg.ReverseProxyEmptyAccountBehavior = behavior
	return nil
}

func setPlatformAllocationPolicy(cfg *platformConfig, policy string) *ServiceError {
	if err := validatePlatformAllocationPolicy(policy); err != nil {
		return err
	}
	cfg.AllocationPolicy = policy
	return nil
}

func validatePlatformConfig(cfg *platformConfig, validateRegionFilters bool) *ServiceError {
	if validateRegionFilters {
		if err := platform.ValidateRegionFilters(cfg.RegionFilters); err != nil {
			return invalidArg(err.Error())
		}
	}
	if err := validatePlatformEmptyAccountConfig(cfg); err != nil {
		return err
	}
	if err := validatePlatformPriorityTiers(cfg.PriorityTiers); err != nil {
		return err
	}
	return nil
}

func (s *ControlPlaneService) compileAndUpsertPlatform(id string, cfg platformConfig) (model.Platform, *platform.Platform, *ServiceError) {
	if err := platform.ValidatePlatformName(cfg.Name); err != nil {
		return model.Platform{}, nil, invalidArg("name: " + err.Error())
	}
	authVersion := config.AuthVersionLegacyV0
	if s != nil && s.EnvCfg != nil {
		authVersion = s.EnvCfg.AuthVersion
	}
	if err := validatePlatformProxyToken(cfg.ProxyToken, authVersion); err != nil {
		return model.Platform{}, nil, err
	}

	plat, err := cfg.toRuntime(id)
	if err != nil {
		return model.Platform{}, nil, invalidArg(err.Error())
	}
	mp := cfg.toModel(id, time.Now().UnixNano())
	if err := s.Engine.UpsertPlatform(mp); err != nil {
		if errors.Is(err, state.ErrConflict) {
			return model.Platform{}, nil, conflict("platform name already exists")
		}
		if strings.HasPrefix(err.Error(), "platform name: ") {
			return model.Platform{}, nil, invalidArg("name: " + strings.TrimPrefix(err.Error(), "platform name: "))
		}
		return model.Platform{}, nil, internal("persist platform", err)
	}
	return mp, plat, nil
}

// ListPlatforms returns all platforms from the database.
func (s *ControlPlaneService) ListPlatforms() ([]PlatformResponse, error) {
	platforms, err := s.Engine.ListPlatforms()
	if err != nil {
		return nil, internal("list platforms", err)
	}
	resp := make([]PlatformResponse, len(platforms))
	for i, p := range platforms {
		resp[i] = s.withRoutableNodeCount(platformToListResponse(p))
	}
	return resp, nil
}

// EffectiveProxyTokenForPlatformName returns the token required for token-path actions.
func (s *ControlPlaneService) EffectiveProxyTokenForPlatformName(platformName string) (string, error) {
	platformName = strings.TrimSpace(platformName)
	if platformName == "" {
		return "", invalidArg("platform: must be non-empty")
	}
	if s == nil || s.Pool == nil {
		return "", internal("platform lookup unavailable", errors.New("platform pool is unavailable"))
	}

	plat, ok := s.Pool.GetPlatformByName(platformName)
	if !ok || plat == nil {
		return "", notFound("platform not found")
	}
	if plat.ProxyToken != "" {
		return plat.ProxyToken, nil
	}
	if s.EnvCfg == nil {
		return "", nil
	}
	return s.EnvCfg.ProxyToken, nil
}

func (s *ControlPlaneService) getPlatformModel(id string) (*model.Platform, error) {
	p, err := s.Engine.GetPlatform(id)
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return nil, notFound("platform not found")
		}
		return nil, internal("get platform", err)
	}
	return p, nil
}

// GetPlatform returns a single platform by ID.
func (s *ControlPlaneService) GetPlatform(id string) (*PlatformResponse, error) {
	mp, err := s.getPlatformModel(id)
	if err != nil {
		return nil, err
	}
	r := s.withRoutableNodeCount(platformToResponse(*mp))
	return &r, nil
}

// CreatePlatformRequest holds create platform parameters.
type CreatePlatformRequest struct {
	Name                             *string                      `json:"name"`
	StickyTTL                        *string                      `json:"sticky_ttl"`
	RegexFilters                     []string                     `json:"regex_filters"`
	ExcludeRegexFilters              []string                     `json:"exclude_regex_filters"`
	RegionFilters                    []string                     `json:"region_filters"`
	PriorityTiers                    []model.PlatformPriorityTier `json:"priority_tiers"`
	ReverseProxyMissAction           *string                      `json:"reverse_proxy_miss_action"`
	ReverseProxyEmptyAccountBehavior *string                      `json:"reverse_proxy_empty_account_behavior"`
	ReverseProxyFixedAccountHeader   *string                      `json:"reverse_proxy_fixed_account_header"`
	AllocationPolicy                 *string                      `json:"allocation_policy"`
	ProxyToken                       *string                      `json:"proxy_token"`
	PassiveCircuitBreakerDisabled    *bool                        `json:"passive_circuit_breaker_disabled"`
}

// CreatePlatform creates a new platform.
func (s *ControlPlaneService) CreatePlatform(req CreatePlatformRequest) (*PlatformResponse, error) {
	// Validate name.
	if req.Name == nil {
		return nil, invalidArg("name is required")
	}
	name := platform.NormalizePlatformName(*req.Name)
	if name == "" {
		return nil, invalidArg("name is required")
	}
	if err := platform.ValidatePlatformName(name); err != nil {
		return nil, invalidArg("name: " + err.Error())
	}
	if name == platform.DefaultPlatformName {
		return nil, conflict("cannot use reserved name 'Default'")
	}

	// Apply defaults from env and overlay request fields.
	cfg := s.defaultPlatformConfig(name)
	if req.StickyTTL != nil {
		d, err := time.ParseDuration(*req.StickyTTL)
		if err != nil {
			return nil, invalidArg("sticky_ttl: " + err.Error())
		}
		if err := setPlatformStickyTTL(&cfg, d); err != nil {
			return nil, err
		}
	}
	if req.RegexFilters != nil {
		cfg.RegexFilters = req.RegexFilters
	}
	if req.ExcludeRegexFilters != nil {
		cfg.ExcludeRegexFilters = req.ExcludeRegexFilters
	}
	if req.RegionFilters != nil {
		cfg.RegionFilters = req.RegionFilters
	}
	if req.PriorityTiers != nil {
		cfg.PriorityTiers = platform.NormalizePriorityTiers(req.PriorityTiers)
	}
	if req.ReverseProxyMissAction != nil {
		if err := setPlatformMissAction(&cfg, *req.ReverseProxyMissAction); err != nil {
			return nil, err
		}
	}
	if req.ReverseProxyEmptyAccountBehavior != nil {
		if err := setPlatformEmptyAccountBehavior(&cfg, *req.ReverseProxyEmptyAccountBehavior); err != nil {
			return nil, err
		}
	}
	if req.ReverseProxyFixedAccountHeader != nil {
		cfg.ReverseProxyFixedAccountHeader = *req.ReverseProxyFixedAccountHeader
	}
	if req.AllocationPolicy != nil {
		if err := setPlatformAllocationPolicy(&cfg, *req.AllocationPolicy); err != nil {
			return nil, err
		}
	}
	if req.ProxyToken != nil {
		cfg.ProxyToken = *req.ProxyToken
	}
	if req.PassiveCircuitBreakerDisabled != nil {
		cfg.PassiveCircuitBreakerDisabled = *req.PassiveCircuitBreakerDisabled
	}
	if err := validatePlatformConfig(&cfg, true); err != nil {
		return nil, err
	}

	id := uuid.New().String()
	mp, plat, svcErr := s.compileAndUpsertPlatform(id, cfg)
	if svcErr != nil {
		return nil, svcErr
	}

	// Register in topology pool.
	// Build the routable view before publish so concurrent readers don't observe
	// a newly created platform with an empty view.
	s.Pool.RebuildPlatform(plat)
	s.Pool.RegisterPlatform(plat)

	r := s.withRoutableNodeCount(platformToResponse(mp))
	return &r, nil
}

// UpdatePlatform applies a constrained partial patch to a platform.
// This is not RFC 7396 JSON Merge Patch: patch must be a non-empty object and
// null values are rejected.
func (s *ControlPlaneService) UpdatePlatform(id string, patchJSON json.RawMessage) (*PlatformResponse, error) {
	patch, verr := parseMergePatch(patchJSON)
	if verr != nil {
		return nil, verr
	}
	if err := patch.validateFields(platformPatchAllowedFields, func(key string) string {
		return fmt.Sprintf("field %q is read-only or unknown", key)
	}); err != nil {
		return nil, err
	}

	// Load current.
	current, err := s.getPlatformModel(id)
	if err != nil {
		return nil, err
	}
	if current.ID == platform.DefaultPlatformID {
		if nameVal, ok := patch["name"]; ok {
			nameStr, _ := nameVal.(string)
			if nameStr != platform.DefaultPlatformName {
				return nil, conflict("cannot rename Default platform")
			}
		}
	}

	cfg := platformConfigFromModel(*current)

	// Apply patch to current config.
	if nameStr, ok, err := patch.optionalNonEmptyString("name"); err != nil {
		return nil, err
	} else if ok {
		cfg.Name = platform.NormalizePlatformName(nameStr)
		if err := platform.ValidatePlatformName(cfg.Name); err != nil {
			return nil, invalidArg("name: " + err.Error())
		}
		if cfg.Name == platform.DefaultPlatformName && current.ID != platform.DefaultPlatformID {
			return nil, conflict("cannot use reserved name 'Default'")
		}
	}

	if d, ok, err := patch.optionalDurationString("sticky_ttl"); err != nil {
		return nil, err
	} else if ok {
		if err := setPlatformStickyTTL(&cfg, d); err != nil {
			return nil, err
		}
	}

	if filters, ok, err := patch.optionalStringSlice("regex_filters"); err != nil {
		return nil, err
	} else if ok {
		cfg.RegexFilters = filters
	}
	if filters, ok, err := patch.optionalStringSlice("exclude_regex_filters"); err != nil {
		return nil, err
	} else if ok {
		cfg.ExcludeRegexFilters = filters
	}

	regionFiltersPatched := false
	if filters, ok, err := patch.optionalStringSlice("region_filters"); err != nil {
		return nil, err
	} else if ok {
		regionFiltersPatched = true
		cfg.RegionFilters = filters
	}
	if tiers, ok, err := patch.optionalPriorityTierSlice("priority_tiers"); err != nil {
		return nil, err
	} else if ok {
		cfg.PriorityTiers = platform.NormalizePriorityTiers(tiers)
	}

	if ma, ok, err := patch.optionalString("reverse_proxy_miss_action"); err != nil {
		return nil, err
	} else if ok {
		if err := setPlatformMissAction(&cfg, ma); err != nil {
			return nil, err
		}
	}
	if behavior, ok, err := patch.optionalString("reverse_proxy_empty_account_behavior"); err != nil {
		return nil, err
	} else if ok {
		if err := setPlatformEmptyAccountBehavior(&cfg, behavior); err != nil {
			return nil, err
		}
	}
	if fixedHeader, ok, err := patch.optionalString("reverse_proxy_fixed_account_header"); err != nil {
		return nil, err
	} else if ok {
		cfg.ReverseProxyFixedAccountHeader = fixedHeader
	}

	if ap, ok, err := patch.optionalString("allocation_policy"); err != nil {
		return nil, err
	} else if ok {
		if err := setPlatformAllocationPolicy(&cfg, ap); err != nil {
			return nil, err
		}
	}
	if proxyToken, ok, err := patch.optionalString("proxy_token"); err != nil {
		return nil, err
	} else if ok {
		cfg.ProxyToken = proxyToken
	}
	if disabled, ok, err := patch.optionalBool("passive_circuit_breaker_disabled"); err != nil {
		return nil, err
	} else if ok {
		cfg.PassiveCircuitBreakerDisabled = disabled
	}
	if err := validatePlatformConfig(&cfg, regionFiltersPatched); err != nil {
		return nil, err
	}

	mp, plat, svcErr := s.compileAndUpsertPlatform(id, cfg)
	if svcErr != nil {
		return nil, svcErr
	}

	// Replace in topology pool.
	if err := s.Pool.ReplacePlatform(plat); err != nil {
		return nil, internal("replace platform in pool", err)
	}

	r := s.withRoutableNodeCount(platformToResponse(mp))
	return &r, nil
}

// DeletePlatform deletes a platform.
func (s *ControlPlaneService) DeletePlatform(id string) error {
	if id == platform.DefaultPlatformID {
		return conflict("cannot delete Default platform")
	}

	if err := s.Engine.DeletePlatform(id); err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return notFound("platform not found")
		}
		return internal("delete platform", err)
	}
	s.Pool.UnregisterPlatform(id)
	return nil
}

// ResetPlatformToDefault resets a platform to env defaults.
func (s *ControlPlaneService) ResetPlatformToDefault(id string) (*PlatformResponse, error) {
	name, err := s.Engine.GetPlatformName(id)
	if err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return nil, notFound("platform not found")
		}
		return nil, internal("get platform", err)
	}

	cfg := s.defaultPlatformConfig(name)
	mp, plat, svcErr := s.compileAndUpsertPlatform(id, cfg)
	if svcErr != nil {
		return nil, svcErr
	}

	if err := s.Pool.ReplacePlatform(plat); err != nil {
		return nil, internal("replace platform in pool", err)
	}

	r := s.withRoutableNodeCount(platformToResponse(mp))
	return &r, nil
}

// RebuildPlatformView triggers a full rebuild of the platform's routable view.
func (s *ControlPlaneService) RebuildPlatformView(id string) error {
	plat, ok := s.Pool.GetPlatform(id)
	if !ok {
		return notFound("platform not found")
	}
	s.Pool.RebuildPlatform(plat)
	return nil
}

// PreviewFilterRequest holds preview filter parameters.
type PreviewFilterRequest struct {
	PlatformID   *string             `json:"platform_id"`
	PlatformSpec *PlatformSpecFilter `json:"platform_spec"`
}

type PlatformSpecFilter struct {
	RegexFilters        []string `json:"regex_filters"`
	ExcludeRegexFilters []string `json:"exclude_regex_filters"`
	RegionFilters       []string `json:"region_filters"`
}

// PreviewPriorityTiersRequest holds preview priority-tier parameters.
type PreviewPriorityTiersRequest struct {
	PlatformID   *string                          `json:"platform_id"`
	PlatformSpec *PreviewPriorityTierPlatformSpec `json:"platform_spec"`
	TierKey      *string                          `json:"tier_key"`
}

// PreviewPriorityTierPlatformSpec describes a draft platform filter + tier configuration.
type PreviewPriorityTierPlatformSpec struct {
	RegexFilters        []string                     `json:"regex_filters"`
	ExcludeRegexFilters []string                     `json:"exclude_regex_filters"`
	RegionFilters       []string                     `json:"region_filters"`
	PriorityTiers       []model.PlatformPriorityTier `json:"priority_tiers"`
}

// PlatformPriorityTierViewSummary describes one runtime tier-backed node group.
type PlatformPriorityTierViewSummary struct {
	TierKey   string `json:"tier_key"`
	Label     string `json:"label"`
	Kind      string `json:"kind"`
	NodeCount int    `json:"node_count"`
}

// NodeSummary is the API response for a node.
type NodeSummary struct {
	NodeHash                         string    `json:"node_hash"`
	CreatedAt                        string    `json:"created_at"`
	Enabled                          bool      `json:"enabled"`
	DisplayTag                       string    `json:"display_tag,omitempty"`
	HasOutbound                      bool      `json:"has_outbound"`
	LastError                        string    `json:"last_error,omitempty"`
	CircuitOpenSince                 *string   `json:"circuit_open_since"`
	FailureCount                     int       `json:"failure_count"`
	EgressIP                         string    `json:"egress_ip,omitempty"`
	Region                           string    `json:"region,omitempty"`
	LastEgressUpdate                 string    `json:"last_egress_update,omitempty"`
	LastLatencyProbeAttempt          string    `json:"last_latency_probe_attempt,omitempty"`
	LastAuthorityLatencyProbeAttempt string    `json:"last_authority_latency_probe_attempt,omitempty"`
	ReferenceLatencyMs               *float64  `json:"reference_latency_ms,omitempty"`
	LastEgressUpdateAttempt          string    `json:"last_egress_update_attempt,omitempty"`
	Tags                             []NodeTag `json:"tags"`
}

// PriorityTierNodeSummary extends NodeSummary with tier metadata for preview/list UIs.
type PriorityTierNodeSummary struct {
	NodeSummary
	TierKey   string `json:"tier_key"`
	TierKind  string `json:"tier_kind"`
	TierLabel string `json:"tier_label"`
	TierIndex int    `json:"tier_index"`
}

// IsHealthyAndEnabled follows the node-summary health rule used by API/UI
// aggregates: enabled, outbound-ready, and not circuit-open.
func (n NodeSummary) IsHealthyAndEnabled() bool {
	return n.Enabled && n.HasOutbound && n.CircuitOpenSince == nil
}

type NodeTag struct {
	SubscriptionID          string `json:"subscription_id"`
	SubscriptionName        string `json:"subscription_name"`
	Tag                     string `json:"tag"`
	SubscriptionCreatedAtNs int64  `json:"-"`
}

func (s *ControlPlaneService) nodeEntryToSummary(h node.Hash, entry *node.NodeEntry) NodeSummary {
	ns := NodeSummary{
		NodeHash:     h.Hex(),
		CreatedAt:    entry.CreatedAt.UTC().Format(time.RFC3339Nano),
		Enabled:      true,
		HasOutbound:  entry.HasOutbound(),
		LastError:    entry.GetLastError(),
		FailureCount: int(entry.FailureCount.Load()),
	}

	if s != nil && s.Pool != nil {
		ns.Enabled = !s.Pool.IsNodeDisabled(h)
		ns.DisplayTag = s.Pool.ResolveNodeDisplayTag(h)
	}

	if cos := entry.CircuitOpenSince.Load(); cos > 0 {
		t := time.Unix(0, cos).UTC().Format(time.RFC3339Nano)
		ns.CircuitOpenSince = &t
	}

	egressIP := entry.GetEgressIP()
	if egressIP.IsValid() {
		ns.EgressIP = egressIP.String()
		ns.Region = entry.GetRegion(nil)
		if s.GeoIP != nil {
			ns.Region = entry.GetRegion(s.GeoIP.Lookup)
		}
	}

	if leu := entry.LastEgressUpdate.Load(); leu > 0 {
		ns.LastEgressUpdate = time.Unix(0, leu).UTC().Format(time.RFC3339Nano)
	}
	if lastAny := entry.LastLatencyProbeAttempt.Load(); lastAny > 0 {
		ns.LastLatencyProbeAttempt = time.Unix(0, lastAny).UTC().Format(time.RFC3339Nano)
	}
	if lastAuthority := entry.LastAuthorityLatencyProbeAttempt.Load(); lastAuthority > 0 {
		ns.LastAuthorityLatencyProbeAttempt = time.Unix(0, lastAuthority).UTC().Format(time.RFC3339Nano)
	}
	if s != nil && s.RuntimeCfg != nil {
		if cfg := s.RuntimeCfg.Load(); cfg != nil {
			if avgMs, ok := node.AverageEWMAForDomainsMs(entry, cfg.LatencyAuthorities); ok {
				ns.ReferenceLatencyMs = &avgMs
			}
		}
	}
	if lastEgressAttempt := entry.LastEgressUpdateAttempt.Load(); lastEgressAttempt > 0 {
		ns.LastEgressUpdateAttempt = time.Unix(0, lastEgressAttempt).UTC().Format(time.RFC3339Nano)
	}

	// Build tags.
	subIDs := entry.SubscriptionIDs()
	for _, subID := range subIDs {
		sub := s.SubMgr.Lookup(subID)
		if sub == nil {
			continue
		}
		managed, ok := sub.ManagedNodes().LoadNode(h)
		if !ok {
			continue
		}
		tags := managed.Tags
		for _, tag := range tags {
			ns.Tags = append(ns.Tags, NodeTag{
				SubscriptionID:          subID,
				SubscriptionName:        sub.Name(),
				Tag:                     sub.Name() + "/" + tag,
				SubscriptionCreatedAtNs: sub.CreatedAtNs,
			})
		}
	}
	if ns.Tags == nil {
		ns.Tags = []NodeTag{}
	}
	return ns
}

func platformPriorityTierLabel(kind string, tierIndex int) string {
	switch kind {
	case platform.PriorityTierViewKindExplicit:
		return fmt.Sprintf("Priority tier %d", tierIndex+1)
	case platform.PriorityTierViewKindFallback:
		return "Fallback tier"
	case platform.PriorityTierViewKindPlatformPool:
		return "Platform pool"
	default:
		return "Unknown tier"
	}
}

func (s *ControlPlaneService) getRuntimePlatform(id string) (*platform.Platform, error) {
	if s == nil || s.Pool == nil {
		return nil, internal("get runtime platform", errors.New("platform pool is unavailable"))
	}
	plat, ok := s.Pool.GetPlatform(id)
	if !ok || plat == nil {
		return nil, notFound("platform not found")
	}
	return plat, nil
}

func (s *ControlPlaneService) priorityTierPreviewGeoLookup() platform.GeoLookupFunc {
	if s != nil && s.GeoIP != nil {
		return s.GeoIP.Lookup
	}
	return nil
}

func (s *ControlPlaneService) buildPriorityTierPreviewPlatform(spec *PreviewPriorityTierPlatformSpec) (*platform.Platform, error) {
	if s == nil || s.Pool == nil {
		return nil, internal("build preview platform", errors.New("platform pool is unavailable"))
	}
	if spec == nil {
		return nil, invalidArg("platform_spec is required")
	}

	cfg := s.defaultPlatformConfig("preview-priority-tiers")
	cfg.RegexFilters = append([]string{}, spec.RegexFilters...)
	cfg.ExcludeRegexFilters = append([]string{}, spec.ExcludeRegexFilters...)
	cfg.RegionFilters = append([]string{}, spec.RegionFilters...)
	cfg.PriorityTiers = platform.NormalizePriorityTiers(spec.PriorityTiers)

	if err := validatePlatformConfig(&cfg, true); err != nil {
		return nil, err
	}

	plat, err := cfg.toRuntime("preview-priority-tiers")
	if err != nil {
		return nil, invalidArg(err.Error())
	}
	plat.FullRebuild(s.Pool.Range, s.Pool.MakeSubLookup(), s.priorityTierPreviewGeoLookup())
	return plat, nil
}

func (s *ControlPlaneService) resolvePriorityTierPreviewPlatform(req PreviewPriorityTiersRequest) (*platform.Platform, error) {
	hasPlatformID := req.PlatformID != nil && *req.PlatformID != ""
	hasPlatformSpec := req.PlatformSpec != nil
	if hasPlatformID == hasPlatformSpec {
		return nil, invalidArg("exactly one of platform_id or platform_spec is required")
	}
	if hasPlatformID {
		return s.getRuntimePlatform(*req.PlatformID)
	}
	return s.buildPriorityTierPreviewPlatform(req.PlatformSpec)
}

// ListPlatformPriorityTierViews returns runtime tier group summaries for a platform.
func (s *ControlPlaneService) ListPlatformPriorityTierViews(id string) ([]PlatformPriorityTierViewSummary, error) {
	plat, err := s.getRuntimePlatform(id)
	if err != nil {
		return nil, err
	}

	descriptors := plat.TierViewDescriptors()
	summaries := make([]PlatformPriorityTierViewSummary, 0, len(descriptors))
	for _, descriptor := range descriptors {
		nodeCount := 0
		if descriptor.View != nil {
			nodeCount = descriptor.View.Size()
		}
		summaries = append(summaries, PlatformPriorityTierViewSummary{
			TierKey:   descriptor.Key,
			Label:     platformPriorityTierLabel(descriptor.Kind, descriptor.Index),
			Kind:      descriptor.Kind,
			NodeCount: nodeCount,
		})
	}
	return summaries, nil
}

// ListPlatformPriorityTierNodes returns node summaries for one runtime tier group.
func (s *ControlPlaneService) ListPlatformPriorityTierNodes(id string, tierKey string) ([]NodeSummary, error) {
	plat, err := s.getRuntimePlatform(id)
	if err != nil {
		return nil, err
	}
	descriptor, ok := plat.TierViewDescriptorByKey(strings.TrimSpace(tierKey))
	if !ok || descriptor.View == nil {
		return nil, invalidArg("tier_key: invalid value")
	}

	result := make([]NodeSummary, 0, descriptor.View.Size())
	descriptor.View.Range(func(h node.Hash) bool {
		entry, ok := s.Pool.GetEntry(h)
		if !ok || entry == nil {
			return true
		}
		result = append(result, s.nodeEntryToSummary(h, entry))
		return true
	})
	return result, nil
}

// PreviewPriorityTierNodes previews runtime-tier node results for a saved platform or draft platform spec.
func (s *ControlPlaneService) PreviewPriorityTierNodes(req PreviewPriorityTiersRequest) ([]PriorityTierNodeSummary, error) {
	if s == nil || s.Pool == nil {
		return nil, internal("preview priority tiers", errors.New("platform pool is unavailable"))
	}

	plat, err := s.resolvePriorityTierPreviewPlatform(req)
	if err != nil {
		return nil, err
	}

	descriptors := plat.TierViewDescriptors()
	if req.TierKey != nil {
		tierKey := strings.TrimSpace(*req.TierKey)
		if tierKey == "" {
			return nil, invalidArg("tier_key: invalid value")
		}
		descriptor, ok := plat.TierViewDescriptorByKey(tierKey)
		if !ok || descriptor.View == nil {
			return nil, invalidArg("tier_key: invalid value")
		}
		descriptors = []platform.TierViewDescriptor{descriptor}
	}

	total := 0
	for _, descriptor := range descriptors {
		if descriptor.View != nil {
			total += descriptor.View.Size()
		}
	}

	result := make([]PriorityTierNodeSummary, 0, total)
	for _, descriptor := range descriptors {
		if descriptor.View == nil {
			continue
		}
		label := platformPriorityTierLabel(descriptor.Kind, descriptor.Index)
		descriptor.View.Range(func(h node.Hash) bool {
			entry, ok := s.Pool.GetEntry(h)
			if !ok || entry == nil {
				return true
			}
			result = append(result, PriorityTierNodeSummary{
				NodeSummary: s.nodeEntryToSummary(h, entry),
				TierKey:     descriptor.Key,
				TierKind:    descriptor.Kind,
				TierLabel:   label,
				TierIndex:   descriptor.Index,
			})
			return true
		})
	}
	return result, nil
}

// PreviewFilter returns nodes matching the given filter spec.
func (s *ControlPlaneService) PreviewFilter(req PreviewFilterRequest) ([]NodeSummary, error) {
	hasPlatformID := req.PlatformID != nil && *req.PlatformID != ""
	hasPlatformSpec := req.PlatformSpec != nil

	if hasPlatformID == hasPlatformSpec {
		return nil, invalidArg("exactly one of platform_id or platform_spec is required")
	}

	var regexFilters []*regexp.Regexp
	var excludeRegexFilters []*regexp.Regexp
	var regionFilters []string

	if hasPlatformID {
		plat, ok := s.Pool.GetPlatform(*req.PlatformID)
		if !ok {
			return nil, notFound("platform not found")
		}
		regexFilters = plat.RegexFilters
		excludeRegexFilters = plat.ExcludeRegexFilters
		regionFilters = plat.RegionFilters
	} else {
		compiled, err := platform.CompileRegexFilters(req.PlatformSpec.RegexFilters)
		if err != nil {
			return nil, invalidArg(err.Error())
		}
		compiledExclude, err := platform.CompileExcludeRegexFilters(req.PlatformSpec.ExcludeRegexFilters)
		if err != nil {
			return nil, invalidArg(err.Error())
		}
		regexFilters = compiled
		excludeRegexFilters = compiledExclude
		regionFilters = req.PlatformSpec.RegionFilters
		if err := platform.ValidateRegionFilters(regionFilters); err != nil {
			return nil, invalidArg(err.Error())
		}
	}

	var subLookup node.SubLookupFunc
	if s.Pool != nil {
		subLookup = s.Pool.MakeSubLookup()
	}
	var result []NodeSummary
	s.Pool.Range(func(h node.Hash, entry *node.NodeEntry) bool {
		if !entry.MatchTagFilters(regexFilters, excludeRegexFilters, subLookup) {
			return true
		}
		if len(regionFilters) > 0 {
			region := entry.GetRegion(nil)
			if s.GeoIP != nil {
				region = entry.GetRegion(s.GeoIP.Lookup)
			}
			if !platform.MatchRegionFilter(region, regionFilters) {
				return true
			}
		}
		result = append(result, s.nodeEntryToSummary(h, entry))
		return true
	})
	return result, nil
}
