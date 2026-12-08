package agentextension

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"path/filepath"
	"strings"

	agentruntime "github.com/tutti-os/tutti/packages/agent/daemon/runtime"
)

func (service AccountUsageService) probeQoderAccountUsage(ctx context.Context, installation Installation, result AccountUsageResult) AccountUsageResult {
	binding, err := service.Manager.ResolveRuntime(ctx, installation.ID)
	if err != nil || len(binding.Command) == 0 || !filepath.IsAbs(binding.Command[0]) {
		return qoderUsageError(ctx, result, "runtime_unavailable")
	}
	cwd, err := service.Manager.ensureDiscoveryRoot(ctx)
	if err != nil {
		return qoderUsageError(ctx, result, "runtime_unavailable")
	}
	payload, err := queryQoderUsage(ctx, binding, cwd)
	if err != nil {
		return qoderUsageError(ctx, result, "execution_failed")
	}
	quota, err := decodeQoderUsage(payload)
	if err != nil {
		return qoderUsageError(ctx, result, "parse_failed")
	}
	result.Outcome = "available"
	result.BillingMode = "provider_account"
	result.QuotaState = "unavailable"
	if quota != nil {
		result.QuotaState = "complete"
		result.Quotas = []AccountUsageQuota{*quota}
	}
	return result
}

func qoderUsageError(ctx context.Context, result AccountUsageResult, code string) AccountUsageResult {
	result.Outcome = "error"
	result.ErrorCode = code
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.ErrorCode = "timeout"
	}
	return result
}

func queryQoderUsage(ctx context.Context, binding RuntimeBinding, cwd string) (json.RawMessage, error) {
	connection, err := agentruntime.NewLocalProcessTransport().Start(ctx, agentruntime.ProcessSpec{
		Provider:           "qoder",
		Command:            []string{binding.Command[0], "--sdk"},
		CWD:                cwd,
		Env:                append(append([]string(nil), binding.Env...), "QODER_AGENT_SDK_DAEMON=1"),
		ExecutableIdentity: binding.ExecutableIdentity,
	})
	if err != nil {
		return nil, err
	}
	defer connection.Close()
	receiver, ok := connection.(agentruntime.ContextProcessConnection)
	if !ok {
		return nil, errors.New("context-aware reads are required for Qoder SDK transport")
	}
	probe := qoderSDKProbe{connection: receiver}
	// The Qoder CLI exposes the SDK's getUsageInfo through its v2 JSONL daemon.
	// Authenticate with the CLI login and query account-level usage without a session.
	raw, err := probe.call(ctx, "init", map[string]any{
		"type": "daemon.initialize", "daemon_protocol_version": 2, "sdk_version": "1.0.61",
		"capabilities": []string{"multi_session_v2"}, "auth": map[string]string{"type": "qodercli"},
	})
	if err != nil {
		return nil, err
	}
	var init struct {
		ProtocolVersion int `json:"daemon_protocol_version"`
	}
	if err := json.Unmarshal(raw, &init); err != nil || init.ProtocolVersion != 2 {
		return nil, errors.New("unsupported Qoder SDK daemon protocol")
	}
	return probe.call(ctx, "usage", map[string]any{"type": "daemon.get_usage_info"})
}

type qoderSDKProbe struct {
	connection agentruntime.ContextProcessConnection
	buffer     []byte
	outputSize int
}

func (probe *qoderSDKProbe) call(ctx context.Context, id string, request map[string]any) (json.RawMessage, error) {
	data, err := json.Marshal(map[string]any{"type": "control_request", "request_id": id, "request": request})
	if err != nil {
		return nil, err
	}
	if err := probe.connection.Send(append(data, '\n')); err != nil {
		return nil, err
	}
	for {
		line, err := probe.readLine(ctx)
		if err != nil {
			return nil, err
		}
		var frame struct {
			Type     string
			Response struct {
				RequestID string          `json:"request_id"`
				Subtype   string          `json:"subtype"`
				Payload   json.RawMessage `json:"response"`
			}
		}
		if err := json.Unmarshal(line, &frame); err != nil {
			return nil, errors.New("invalid Qoder SDK frame")
		}
		if frame.Type != "control_response" || frame.Response.RequestID != id {
			continue
		}
		if frame.Response.Subtype != "success" || len(frame.Response.Payload) == 0 {
			return nil, errors.New("failed Qoder SDK request")
		}
		return frame.Response.Payload, nil
	}
}

func (probe *qoderSDKProbe) readLine(ctx context.Context) ([]byte, error) {
	for {
		if before, after, found := bytes.Cut(probe.buffer, []byte{'\n'}); found {
			probe.buffer = after
			return before, nil
		}
		frame, err := probe.connection.RecvContext(ctx)
		if err != nil {
			return nil, err
		}
		if frame.ExitCode != nil {
			return nil, io.ErrUnexpectedEOF
		}
		probe.outputSize += len(frame.Stdout)
		if probe.outputSize > accountUsageOutputLimit {
			return nil, errors.New("output limit exceeded by Qoder SDK")
		}
		probe.buffer = append(probe.buffer, frame.Stdout...)
	}
}

type qoderCreditBucket struct {
	Total     *float64
	Remaining *float64
	Unit      string
}

func decodeQoderUsage(raw json.RawMessage) (*AccountUsageQuota, error) {
	var result struct {
		Usage *struct {
			UserQuota          *qoderCreditBucket
			AddOnQuota         *qoderCreditBucket
			OrgResourcePackage *struct {
				qoderCreditBucket
				Cap       *float64
				Available *bool
			}
		}
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	if result.Usage == nil {
		return nil, nil
	}
	buckets := []*qoderCreditBucket{result.Usage.UserQuota, result.Usage.AddOnQuota}
	if org := result.Usage.OrgResourcePackage; org != nil && (org.Available == nil || *org.Available) {
		org.Total = org.Cap
		buckets = append(buckets, &org.qoderCreditBucket)
	}
	var balance, total float64
	hasBalance := false
	for _, bucket := range buckets {
		if bucket == nil {
			continue
		}
		// A partial or non-credit balance must not be used to compute a complete account total.
		if bucket.Remaining == nil || bucket.Total == nil || !strings.EqualFold(bucket.Unit, "credits") {
			return nil, nil
		}
		if *bucket.Total < 0 || *bucket.Remaining < 0 || *bucket.Remaining > *bucket.Total {
			return nil, errors.New("invalid Qoder credit balance")
		}
		balance += *bucket.Remaining
		total += *bucket.Total
		hasBalance = true
	}
	if !hasBalance {
		return nil, nil
	}
	percent := 0.0
	if total > 0 {
		percent = math.Min(100, (balance/total)*100)
	}
	quota, err := validateAccountUsageQuota(accountUsageQuotaPayload{
		QuotaType: "credits", PercentRemaining: &percent, AmountUnit: "credits",
		AmountRemaining: &balance, AmountLimit: &total,
	})
	if err != nil {
		return nil, err
	}
	return &quota, nil
}
