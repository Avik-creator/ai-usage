package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type ProviderStatus struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Plan      string      `json:"plan,omitempty"`
	Icon      string      `json:"icon"`
	Color     string      `json:"color"`
	Lines     []UsageLine `json:"lines"`
	FetchedAt time.Time   `json:"fetchedAt"`
	Error     string      `json:"error,omitempty"`
	Loading   bool        `json:"loading"`
}

type UsageLine struct {
	Type    string  `json:"type"`
	Label   string  `json:"label"`
	Value   string  `json:"value,omitempty"`
	Used    float64 `json:"used,omitempty"`
	Limit   float64 `json:"limit,omitempty"`
	Unit    string  `json:"unit,omitempty"`
	ResetAt string  `json:"resetAt,omitempty"`
}

var globalApp *App

type App struct {
	ctx      context.Context
	mu       sync.RWMutex
	statuses map[string]*ProviderStatus
	client   *http.Client
	visible  bool
	quitting bool
}

func NewApp() *App {
	s := &App{
		statuses: make(map[string]*ProviderStatus),
		client:   &http.Client{Timeout: 15 * time.Second},
	}
	providers := []ProviderStatus{
		{ID: "claude", Name: "Claude", Icon: "\u2726", Color: "#CC8B3C", Loading: true},
		{ID: "codex", Name: "OpenAI / Codex", Icon: "\u25CE", Color: "#10A37F", Loading: true},
		{ID: "cursor", Name: "Cursor", Icon: "\u25C8", Color: "#7C5CFC", Loading: true},
	}
	for i := range providers {
		p := providers[i]
		s.statuses[p.ID] = &p
	}
	return s
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	createTray()
	time.AfterFunc(500*time.Millisecond, func() {
		runtime.WindowHide(a.ctx)
	})
	go func() {
		a.RefreshAll()
		runtime.EventsEmit(a.ctx, "usage:updated", a.GetAll())
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			a.RefreshAll()
			runtime.EventsEmit(a.ctx, "usage:updated", a.GetAll())
		}
	}()
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting {
		return false
	}
	a.visible = false
	runtime.WindowHide(ctx)
	return true
}

func (a *App) toggleWindow() {
	if a.ctx == nil {
		return
	}
	if a.visible {
		runtime.WindowHide(a.ctx)
		a.visible = false
	} else {
		runtime.WindowShow(a.ctx)
		a.visible = true
	}
}

func (a *App) quit() {
	a.quitting = true
	runtime.Quit(a.ctx)
}

func (a *App) GetAll() []ProviderStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]ProviderStatus, 0, len(a.statuses))
	for _, p := range sSortedKeys(a.statuses) {
		out = append(out, *a.statuses[p])
	}
	return out
}

func sSortedKeys(m map[string]*ProviderStatus) []string {
	keys := make([]string, 0, len(m))
	order := []string{"claude", "codex", "cursor"}
	for _, k := range order {
		if _, ok := m[k]; ok {
			keys = append(keys, k)
		}
	}
	return keys
}

func (a *App) Refresh() {
	go func() {
		a.RefreshAll()
		runtime.EventsEmit(a.ctx, "usage:updated", a.GetAll())
	}()
}

func (a *App) RefreshAll() {
	var wg sync.WaitGroup
	for id := range a.statuses {
		wg.Add(1)
		go func(pid string) {
			defer wg.Done()
			a.fetchProvider(pid)
		}(id)
	}
	wg.Wait()
}

func (a *App) fetchProvider(id string) {
	a.mu.Lock()
	if p, ok := a.statuses[id]; ok {
		p.Loading = true
		p.Error = ""
	}
	a.mu.Unlock()

	var lines []UsageLine
	var fetchErr string

	switch id {
	case "claude":
		lines, fetchErr = a.fetchClaude()
	case "codex":
		lines, fetchErr = a.fetchCodex()
	case "cursor":
		lines, fetchErr = a.fetchCursor()
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if p, ok := a.statuses[id]; ok {
		p.Lines = lines
		p.Error = fetchErr
		p.Loading = false
		p.FetchedAt = time.Now()
	}
}

// ── Claude ──────────────────────────────────────────────────────────────────

type claudeCredFile struct {
	ClaudeAiOauth struct {
		AccessToken      string `json:"accessToken"`
		RefreshToken     string `json:"refreshToken"`
		ExpiresAt        int64  `json:"expiresAt"`
		SubscriptionType string `json:"subscriptionType"`
	} `json:"claudeAiOauth"`
}

type claudeUsageResp struct {
	FiveHour         *claudeUtilBand `json:"five_hour"`
	SevenDay         *claudeUtilBand `json:"seven_day"`
	SevenDaySonnet   *claudeUtilBand `json:"seven_day_sonnet"`
	SevenDayOmelette *claudeUtilBand `json:"seven_day_omelette"`
}

type claudeUtilBand struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    string  `json:"resets_at"`
}

func (a *App) loadClaudeCreds() (accessToken, refreshToken, plan string) {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".claude", ".credentials.json")
	var cred claudeCredFile

	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &cred) == nil && cred.ClaudeAiOauth.AccessToken != "" {
			accessToken = cred.ClaudeAiOauth.AccessToken
			refreshToken = cred.ClaudeAiOauth.RefreshToken
		}
	}

	if accessToken == "" {
		if raw := readKeychain("Claude Code-credentials", ""); raw != "" {
			var kcCred claudeCredFile
			if json.Unmarshal([]byte(raw), &kcCred) == nil && kcCred.ClaudeAiOauth.AccessToken != "" {
				accessToken = kcCred.ClaudeAiOauth.AccessToken
				refreshToken = kcCred.ClaudeAiOauth.RefreshToken
				cred = kcCred
				path = ""
			}
		}
	}

	if accessToken == "" {
		return
	}

	plan = formatClaudePlan(cred.ClaudeAiOauth.SubscriptionType)

	if cred.ClaudeAiOauth.ExpiresAt > 0 {
		expiresAt := time.UnixMilli(cred.ClaudeAiOauth.ExpiresAt)
		if time.Now().Add(5 * time.Minute).After(expiresAt) && refreshToken != "" {
			newToken, err := a.refreshClaudeToken(refreshToken)
			if err == nil && newToken != "" {
				accessToken = newToken
				cred.ClaudeAiOauth.AccessToken = newToken
				if path != "" {
					if marshaled, err := json.Marshal(cred); err == nil {
						os.WriteFile(path, marshaled, 0600)
					}
				}
			}
		}
	}
	return
}

func formatClaudePlan(sub string) string {
	switch strings.ToLower(strings.TrimSpace(sub)) {
	case "max":
		return "Max"
	case "pro":
		return "Pro"
	case "team":
		return "Team"
	default:
		return sub
	}
}

func (a *App) refreshClaudeToken(refreshToken string) (string, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
		"client_id":     "9d1c250a-e61b-44d9-88ed-5944d1962f5e",
		"scope":         "user:profile user:inference user:sessions:claude_code user:mcp_servers user:file_upload",
	})
	req, _ := http.NewRequest("POST", "https://platform.claude.com/v1/oauth/token", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("refresh failed: %d", resp.StatusCode)
	}
	var result struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(respBody, &result) != nil {
		return "", fmt.Errorf("parse error")
	}
	return result.AccessToken, nil
}

func (a *App) fetchClaude() ([]UsageLine, string) {
	accessToken, _, plan := a.loadClaudeCreds()
	if accessToken == "" {
		return noCredLines("Run `claude` to authenticate."), ""
	}

	req, _ := http.NewRequest("GET", "https://api.anthropic.com/api/oauth/usage", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("User-Agent", "claude-code/2.1.69")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err.Error()
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == 401 {
		return nil, "Session expired. Run `claude` to log in again."
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Sprintf("API error (HTTP %d)", resp.StatusCode)
	}

	fmt.Fprintf(os.Stderr, "[claude-usage] raw: %s\n", string(respBody))

	var raw map[string]interface{}
	json.Unmarshal(respBody, &raw)

	var usage claudeUsageResp
	if json.Unmarshal(respBody, &usage) != nil {
		return nil, "parse error"
	}

	// Detect if utilization is 0-1 (fraction) or 0-100 (percentage)
	// by checking any non-nil band's raw value
	utilIsFraction := false
	for _, key := range []string{"five_hour", "seven_day", "seven_day_sonnet", "seven_day_omelette"} {
		if band, ok := raw[key].(map[string]interface{}); ok {
			if u, ok := band["utilization"].(float64); ok && u >= 0 && u <= 1 {
				utilIsFraction = true
				break
			}
		}
	}

	clampAndRem := func(u float64) float64 {
		if utilIsFraction {
			u = u * 100
		}
		rem := 100 - u
		if rem < 0 {
			rem = 0
		}
		if rem > 100 {
			rem = 100
		}
		return rem
	}

	if plan != "" {
		a.mu.Lock()
		if p, ok := a.statuses["claude"]; ok {
			p.Plan = plan
		}
		a.mu.Unlock()
	}

	var lines []UsageLine
	if usage.FiveHour != nil {
		rem := clampAndRem(usage.FiveHour.Utilization)
		lines = append(lines, UsageLine{
			Type: "progress", Label: "Session", Used: rem, Limit: 100, Unit: "%",
			ResetAt: formatISOReset(usage.FiveHour.ResetsAt),
		})
	}
	if usage.SevenDay != nil {
		rem := clampAndRem(usage.SevenDay.Utilization)
		lines = append(lines, UsageLine{
			Type: "progress", Label: "Weekly", Used: rem, Limit: 100, Unit: "%",
			ResetAt: formatISOReset(usage.SevenDay.ResetsAt),
		})
	}
	if usage.SevenDaySonnet != nil {
		rem := clampAndRem(usage.SevenDaySonnet.Utilization)
		lines = append(lines, UsageLine{
			Type: "progress", Label: "Sonnet", Used: rem, Limit: 100, Unit: "%",
			ResetAt: formatISOReset(usage.SevenDaySonnet.ResetsAt),
		})
	}
	if usage.SevenDayOmelette != nil {
		rem := clampAndRem(usage.SevenDayOmelette.Utilization)
		lines = append(lines, UsageLine{
			Type: "progress", Label: "Claude Design", Used: rem, Limit: 100, Unit: "%",
			ResetAt: formatISOReset(usage.SevenDayOmelette.ResetsAt),
		})
	}
	if len(lines) == 0 {
		lines = append(lines, UsageLine{Type: "text", Label: "Status", Value: "No usage data"})
	}
	return lines, ""
}

// ── Codex / OpenAI ──────────────────────────────────────────────────────────

type codexAuthFile struct {
	Tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		AccountID    string `json:"account_id"`
	} `json:"tokens"`
	LastRefresh string `json:"last_refresh"`
}

type codexUsageResp struct {
	PlanType  string `json:"plan_type"`
	RateLimit struct {
		PrimaryWindow   *codexRateWindow `json:"primary_window"`
		SecondaryWindow *codexRateWindow `json:"secondary_window"`
	} `json:"rate_limit"`
}

type codexRateWindow struct {
	UsedPercent       float64 `json:"used_percent"`
	LimitWindowSeconds int    `json:"limit_window_seconds"`
	ResetAfterSeconds int     `json:"reset_after_seconds"`
	ResetAt           int64   `json:"reset_at"`
}

func (a *App) loadCodexCreds() (accessToken, refreshToken, accountID string) {
	paths := []string{}
	home, _ := os.UserHomeDir()
	paths = append(paths, filepath.Join(home, ".codex", "auth.json"))
	paths = append(paths, filepath.Join(home, ".config", "codex", "auth.json"))

	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var auth codexAuthFile
		if json.Unmarshal(data, &auth) != nil {
			continue
		}
		if auth.Tokens.AccessToken == "" {
			continue
		}
		accessToken = auth.Tokens.AccessToken
		refreshToken = auth.Tokens.RefreshToken
		accountID = auth.Tokens.AccountID

		if auth.LastRefresh != "" {
			if t, err := time.Parse(time.RFC3339, auth.LastRefresh); err == nil {
				if time.Since(t) > 8*24*time.Hour && refreshToken != "" {
					newToken, err := a.refreshCodexToken(refreshToken)
					if err == nil && newToken != "" {
						accessToken = newToken
						auth.Tokens.AccessToken = newToken
						auth.LastRefresh = time.Now().Format(time.RFC3339)
						if marshaled, err := json.Marshal(auth); err == nil {
							os.WriteFile(p, marshaled, 0600)
						}
					}
				}
			}
		}
		return
	}
	return
}

func (a *App) refreshCodexToken(refreshToken string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", "app_EMoamEEZ73f0CkXaXp7hrann")
	form.Set("refresh_token", refreshToken)

	req, _ := http.NewRequest("POST", "https://auth.openai.com/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("refresh failed: %d", resp.StatusCode)
	}
	var result struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(respBody, &result) != nil {
		return "", fmt.Errorf("parse error")
	}
	return result.AccessToken, nil
}

func (a *App) fetchCodex() ([]UsageLine, string) {
	accessToken, _, accountID := a.loadCodexCreds()
	if accessToken == "" {
		return noCredLines("Run `codex` to authenticate."), ""
	}

	req, _ := http.NewRequest("GET", "https://chatgpt.com/backend-api/wham/usage", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "OpenUsage")
	if accountID != "" {
		req.Header.Set("ChatGPT-Account-Id", accountID)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err.Error()
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == 401 {
		return nil, "Session expired. Run `codex` to log in again."
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Sprintf("API error (HTTP %d)", resp.StatusCode)
	}

	var usage codexUsageResp
	if json.Unmarshal(respBody, &usage) != nil {
		return nil, "parse error"
	}

	var lines []UsageLine

	if hpStr := resp.Header.Get("x-codex-primary-used-percent"); hpStr != "" {
		if v := parseFloat(hpStr); v >= 0 {
			var resetAt string
			if usage.RateLimit.PrimaryWindow != nil {
				resetAt = formatResetAt(usage.RateLimit.PrimaryWindow.ResetAt)
			}
			lines = append(lines, UsageLine{
				Type: "progress", Label: "Session", Used: 100 - v, Limit: 100, Unit: "%",
				ResetAt: resetAt,
			})
		}
	}
	if hsStr := resp.Header.Get("x-codex-secondary-used-percent"); hsStr != "" {
		if v := parseFloat(hsStr); v >= 0 {
			var resetAt string
			if usage.RateLimit.SecondaryWindow != nil {
				resetAt = formatResetAt(usage.RateLimit.SecondaryWindow.ResetAt)
			}
			lines = append(lines, UsageLine{
				Type: "progress", Label: "Weekly", Used: 100 - v, Limit: 100, Unit: "%",
				ResetAt: resetAt,
			})
		}
	}

	if len(lines) == 0 {
		if usage.RateLimit.PrimaryWindow != nil {
			v := usage.RateLimit.PrimaryWindow.UsedPercent
			if v >= 0 {
				lines = append(lines, UsageLine{
					Type: "progress", Label: "Session", Used: 100 - v, Limit: 100, Unit: "%",
					ResetAt: formatResetAt(usage.RateLimit.PrimaryWindow.ResetAt),
				})
			}
		}
		if usage.RateLimit.SecondaryWindow != nil {
			v := usage.RateLimit.SecondaryWindow.UsedPercent
			if v >= 0 {
				lines = append(lines, UsageLine{
					Type: "progress", Label: "Weekly", Used: 100 - v, Limit: 100, Unit: "%",
					ResetAt: formatResetAt(usage.RateLimit.SecondaryWindow.ResetAt),
				})
			}
		}
	}

	if usage.PlanType != "" {
		plan := formatCodexPlan(usage.PlanType)
		if plan != "" {
			a.mu.Lock()
			if p, ok := a.statuses["codex"]; ok {
				p.Plan = plan
			}
			a.mu.Unlock()
		}
	}

	if len(lines) == 0 {
		lines = append(lines, UsageLine{Type: "text", Label: "Status", Value: "No usage data"})
	}
	return lines, ""
}

func formatCodexPlan(pt string) string {
	switch strings.ToLower(strings.TrimSpace(pt)) {
	case "prolite":
		return "Pro 5x"
	case "pro":
		return "Pro 20x"
	case "go":
		return "Go"
	case "plus":
		return "Plus"
	case "free":
		return "Free"
	default:
		return pt
	}
}

// ── Cursor ──────────────────────────────────────────────────────────────────

type cursorConnectUsage struct {
	Enabled         bool `json:"enabled"`
	PlanUsage       *struct {
		Limit            float64 `json:"limit"`
		IncludedSpend    float64 `json:"includedSpend"`
		BonusSpend       float64 `json:"bonusSpend"`
		TotalSpend       float64 `json:"totalSpend"`
		TotalPercentUsed float64 `json:"totalPercentUsed"`
		AutoPercentUsed  float64 `json:"autoPercentUsed"`
		ApiPercentUsed   float64 `json:"apiPercentUsed"`
	} `json:"planUsage"`
	BillingCycleStart string `json:"billingCycleStart"`
	BillingCycleEnd   string `json:"billingCycleEnd"`
	SpendLimitUsage   *struct {
		TotalSpend     float64 `json:"totalSpend"`
		PooledUsed     float64 `json:"pooledUsed"`
		IndividualUsed float64 `json:"individualUsed"`
		LimitType      string  `json:"limitType"`
	} `json:"spendLimitUsage"`
	DisplayMessage string `json:"displayMessage"`
}

type cursorPlanResp struct {
	PlanInfo struct {
		PlanName string `json:"planName"`
	} `json:"planInfo"`
}

func (a *App) loadCursorCreds() (accessToken, refreshToken string) {
	accessToken = readCursorSQLite("cursorAuth/accessToken")
	refreshToken = readCursorSQLite("cursorAuth/refreshToken")

	if accessToken == "" {
		accessToken = readKeychain("cursor-access-token", "cursor-user")
	}
	if refreshToken == "" {
		refreshToken = readKeychain("cursor-refresh-token", "cursor-user")
	}

	if accessToken != "" {
		if claims := decodeJWTPayload(accessToken); claims != nil {
			if exp, ok := claims["exp"].(float64); ok {
				expiresAt := time.Unix(int64(exp), 0)
				if time.Now().Add(5 * time.Minute).After(expiresAt) && refreshToken != "" {
					newToken, err := a.refreshCursorToken(refreshToken)
					if err == nil && newToken != "" {
						accessToken = newToken
					}
				}
			}
		}
	}
	return
}

func readCursorSQLite(key string) string {
	home, _ := os.UserHomeDir()
	dbPath := filepath.Join(home, "Library", "Application Support", "Cursor",
		"User", "globalStorage", "state.vscdb")
	if _, err := os.Stat(dbPath); err != nil {
		return ""
	}
	safeKey := strings.ReplaceAll(key, "'", "''")
	query := fmt.Sprintf("SELECT value FROM ItemTable WHERE key = '%s' LIMIT 1;", safeKey)
	cmd := exec.Command("sqlite3", dbPath, query)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func readKeychain(service, account string) string {
	args := []string{"find-generic-password", "-s", service, "-w"}
	if account != "" {
		args = append(args, "-a", account)
	}
	cmd := exec.Command("security", args...)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (a *App) refreshCursorToken(refreshToken string) (string, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"grant_type":    "refresh_token",
		"client_id":     "KbZUR41cY7W6zRSdpSUJ7I7mLYBKOCmB",
		"refresh_token": refreshToken,
	})
	req, _ := http.NewRequest("POST", "https://api2.cursor.sh/oauth/token", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("refresh failed: %d", resp.StatusCode)
	}
	var result struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(respBody, &result) != nil {
		return "", fmt.Errorf("parse error")
	}
	return result.AccessToken, nil
}

func cursorConnectPost(client *http.Client, urlStr, token string) (*http.Response, error) {
	req, _ := http.NewRequest("POST", urlStr, strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	return client.Do(req)
}

func (a *App) fetchCursor() ([]UsageLine, string) {
	accessToken, _ := a.loadCursorCreds()
	if accessToken == "" {
		return noCredLines("Sign in via Cursor app."), ""
	}

	resp, err := cursorConnectPost(a.client,
		"https://api2.cursor.sh/aiserver.v1.DashboardService/GetCurrentPeriodUsage",
		accessToken)
	if err != nil {
		return nil, err.Error()
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == 401 {
		return nil, "Session expired. Sign in via Cursor app."
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return a.fetchCursorREST(accessToken)
	}

	var usage cursorConnectUsage
	if json.Unmarshal(respBody, &usage) != nil {
		return a.fetchCursorREST(accessToken)
	}

	if usage.Enabled == false || usage.PlanUsage == nil {
		return a.fetchCursorREST(accessToken)
	}

	pu := usage.PlanUsage
	var lines []UsageLine
	resetStr := formatResetAtMs(usage.BillingCycleEnd)

	if pu.Limit > 0 {
		remCents := pu.Limit - pu.IncludedSpend
		if remCents < 0 {
			remCents = 0
		}
		lines = append(lines, UsageLine{
			Type: "progress", Label: "Plan usage", Used: float64(remCents), Limit: pu.Limit, Unit: "$",
			ResetAt: resetStr,
		})
	} else if pu.TotalPercentUsed > 0 {
		rem := 100 - pu.TotalPercentUsed
		lines = append(lines, UsageLine{
			Type: "progress", Label: "Plan usage", Used: rem, Limit: 100, Unit: "%",
			ResetAt: resetStr,
		})
	}
	if pu.ApiPercentUsed > 0 {
		rem := 100 - pu.ApiPercentUsed
		lines = append(lines, UsageLine{
			Type: "progress", Label: "API usage", Used: rem, Limit: 100, Unit: "%",
			ResetAt: resetStr,
		})
	}
	if pu.BonusSpend > 0 {
		lines = append(lines, UsageLine{
			Type: "text", Label: "Bonus",
			Value: fmt.Sprintf("$%.2f bonus applied", pu.BonusSpend/100),
		})
	}
	if usage.DisplayMessage != "" {
		lines = append(lines, UsageLine{Type: "text", Label: "", Value: usage.DisplayMessage})
	}

	planResp, planErr := cursorConnectPost(a.client,
		"https://api2.cursor.sh/aiserver.v1.DashboardService/GetPlanInfo",
		accessToken)
	if planErr == nil {
		defer planResp.Body.Close()
		planBody, _ := io.ReadAll(planResp.Body)
		var plan cursorPlanResp
		if json.Unmarshal(planBody, &plan) == nil && plan.PlanInfo.PlanName != "" {
			a.mu.Lock()
			if p, ok := a.statuses["cursor"]; ok {
				p.Plan = plan.PlanInfo.PlanName
			}
			a.mu.Unlock()
		}
	}

	if len(lines) == 0 {
		lines = append(lines, UsageLine{Type: "text", Label: "Status", Value: "No usage data"})
	}
	return lines, ""
}

func (a *App) fetchCursorREST(accessToken string) ([]UsageLine, string) {
	claims := decodeJWTPayload(accessToken)
	if claims == nil {
		return nil, "Failed to decode token"
	}
	sub, _ := claims["sub"].(string)
	parts := strings.Split(sub, "|")
	userID := sub
	if len(parts) > 1 {
		userID = parts[1]
	}
	sessionToken := url.QueryEscape(userID + "::" + accessToken)

	req, _ := http.NewRequest("GET", "https://cursor.com/api/usage?user="+url.QueryEscape(userID), nil)
	req.Header.Set("Cookie", "WorkosCursorSessionToken="+sessionToken)
	req.Header.Set("User-Agent", "AIUsageTracker/1.0")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err.Error()
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Sprintf("API error (HTTP %d)", resp.StatusCode)
	}

	var restUsage map[string]interface{}
	if json.Unmarshal(respBody, &restUsage) != nil {
		return nil, "parse error"
	}

	var lines []UsageLine
	if gpt4, ok := restUsage["gpt-4"].(map[string]interface{}); ok {
		maxReq, _ := gpt4["maxRequestUsage"].(float64)
		numReq, _ := gpt4["numRequests"].(float64)
		if maxReq > 0 {
			lines = append(lines, UsageLine{
				Type: "progress", Label: "GPT-4 requests", Used: numReq, Limit: maxReq, Unit: "req",
			})
		}
	}

	if len(lines) == 0 {
		lines = append(lines, UsageLine{Type: "text", Label: "Status", Value: "No usage data"})
	}
	return lines, ""
}

// ── Helpers ─────────────────────────────────────────────────────────────────

func noCredLines(msg string) []UsageLine {
	return []UsageLine{
		{Type: "text", Label: "Status", Value: "Not logged in"},
		{Type: "text", Label: "Fix", Value: msg},
	}
}

func decodeJWTPayload(token string) map[string]interface{} {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil
	}
	payload := parts[1]
	if l := len(payload) % 4; l > 0 {
		payload += strings.Repeat("=", 4-l)
	}
	data, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		data, err = base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil
		}
	}
	var result map[string]interface{}
	if json.Unmarshal(data, &result) != nil {
		return nil
	}
	return result
}

func parseFloat(s string) float64 {
	var f float64
	fmt.Sscanf(strings.TrimSpace(s), "%f", &f)
	return f
}

func formatResetAt(unixSec int64) string {
	if unixSec <= 0 {
		return ""
	}
	return formatDurFromNow(time.Unix(unixSec, 0))
}

func parseISO(s string) (time.Time, error) {
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05Z07:00",
		time.RFC3339Nano,
		time.RFC3339,
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse: %s", s)
}

func formatDurFromNow(t time.Time) string {
	dur := time.Until(t)
	if dur < 0 {
		return "resets now"
	}
	if dur < time.Minute {
		return "resets now"
	}
	if dur < time.Hour {
		return fmt.Sprintf("resets in %dm", int(dur.Minutes()))
	}
	if dur < 24*time.Hour {
		return fmt.Sprintf("resets in %dh %dm", int(dur.Hours()), int(dur.Minutes())%60)
	}
	days := int(dur.Hours()) / 24
	hours := int(dur.Hours()) % 24
	if hours > 0 {
		return fmt.Sprintf("resets in %dd %dh", days, hours)
	}
	return fmt.Sprintf("resets in %dd", days)
}

func formatISOReset(iso string) string {
	if iso == "" {
		return ""
	}
	t, err := parseISO(iso)
	if err != nil {
		return ""
	}
	return formatDurFromNow(t)
}

func formatResetAtMs(unixMsStr string) string {
	var ms float64
	fmt.Sscanf(unixMsStr, "%f", &ms)
	if ms <= 0 {
		return ""
	}
	return formatResetAt(int64(ms / 1000))
}
