package agentextension

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	agentruntime "github.com/tutti-os/tutti/packages/agent/daemon/runtime"
)

func (service AccountUsageService) probeAntigravityAccountUsage(ctx context.Context, installation Installation, result AccountUsageResult) AccountUsageResult {
	binding, err := service.Manager.ResolveRuntime(ctx, installation.ID)
	if err != nil || len(binding.Command) == 0 || !filepath.IsAbs(binding.Command[0]) {
		result.Outcome = "error"
		result.ErrorCode = "runtime_unavailable"
		return result
	}
	// Older CLI releases expose /usage only inside the interactive TUI.
	if !matchesConstraint(binding.Version, ">=1.5.22 <2.0.0") {
		result.Outcome = "unsupported"
		return result
	}
	output, err := agentruntime.RunResolvedExecutableBounded(
		ctx, binding.Command[0], []string{"usage", "--json"}, binding.Env,
		binding.ExecutableIdentity, accountUsageOutputLimit,
	)
	if err != nil {
		result.Outcome = "error"
		result.ErrorCode = "execution_failed"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.ErrorCode = "timeout"
		}
		return result
	}
	quotas, err := decodeAntigravityAccountUsage(output)
	if err != nil {
		result.Outcome = "error"
		result.ErrorCode = "parse_failed"
		return result
	}
	result.Outcome = "available"
	result.BillingMode = "provider_account"
	result.QuotaState = "unavailable"
	if len(quotas) > 0 {
		result.QuotaState = "complete"
		result.Quotas = quotas
	}
	return result
}

func decodeAntigravityAccountUsage(output []byte) ([]AccountUsageQuota, error) {
	var response struct {
		Status  string
		Command struct {
			Name string
			Data struct {
				Groups []struct {
					Name    string
					Buckets []struct {
						Window            string
						Disabled          bool
						RemainingFraction *float64 `json:"remaining_fraction"`
						ResetTime         string   `json:"reset_time"`
					}
				}
			}
		}
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return nil, err
	}
	if response.Status != "SUCCESS" || response.Command.Name != "usage" || response.Command.Data.Groups == nil {
		return nil, errors.New("usage response is missing quota groups")
	}
	var quotas []AccountUsageQuota
	for _, group := range response.Command.Data.Groups {
		for _, bucket := range group.Buckets {
			if bucket.Disabled {
				continue
			}
			var quotaType string
			switch bucket.Window {
			case "5h":
				quotaType = "session"
			case "weekly":
				quotaType = "weekly"
			default:
				continue
			}
			name := strings.TrimSpace(group.Name)
			if name == "" || bucket.RemainingFraction == nil {
				return nil, errors.New("quota is missing a label or remaining fraction")
			}
			var reset *int64
			if bucket.ResetTime != "" {
				parsed, err := time.Parse(time.RFC3339, bucket.ResetTime)
				if err != nil {
					return nil, err
				}
				unixMS := parsed.UnixMilli()
				reset = &unixMS
			}
			percent := *bucket.RemainingFraction * 100
			quota, err := validateAccountUsageQuota(accountUsageQuotaPayload{
				QuotaType: quotaType, ModelName: name,
				PercentRemaining: &percent, ResetsAtUnixMS: reset,
			})
			if err != nil {
				return nil, err
			}
			quotas = append(quotas, quota)
			if len(quotas) > 64 {
				return nil, errors.New("too many quota rows")
			}
		}
	}
	return quotas, nil
}
