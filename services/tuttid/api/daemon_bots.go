package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	generated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/apierrors"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func registerBotRoutes(mux *http.ServeMux, wrapper *generated.ServerInterfaceWrapper) {
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/agent-sessions/{sessionId}/bot-context", wrapper.GetBotHandoffMaterials)
	mux.HandleFunc("PUT /v1/workspaces/{workspaceId}/agent-sessions/{sessionId}/bot-context", boundBotRequest(wrapper.PutBotHandoffMaterials))
	mux.HandleFunc("GET /v1/bots", wrapper.ListBots)
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/bot-targets", wrapper.ListBotTargets)
	mux.HandleFunc("POST /v1/bots", boundBotRequest(wrapper.SaveBot))
	mux.HandleFunc("DELETE /v1/bots/{botId}", wrapper.DeleteBot)
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/bots/{botId}/calls", wrapper.ListBotCalls)
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/bots/{botId}/calls", boundBotRequest(wrapper.StartBotCall))
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/bots/{botId}/calls/{callId}", wrapper.CancelBotCall)
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/bots/{botId}/experience", wrapper.ListBotExperience)
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/bots/{botId}/experience", boundBotRequest(wrapper.ChangeBotExperience))
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/bots/{botId}/triggers", wrapper.ListBotTriggers)
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/bots/{botId}/triggers/{triggerId}", wrapper.DeleteBotTrigger)
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/bots/{botId}/triggers", boundBotRequest(wrapper.SaveBotTrigger))
}

func boundBotRequest(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next(w, r)
	}
}

type botFailure struct{ err error }

func (failure botFailure) write(w http.ResponseWriter) error {
	var detail *apierrors.ProtocolError
	var rejection bot.Rejection
	status := http.StatusBadRequest
	switch {
	case errors.Is(failure.err, bot.ErrMissing), errors.Is(failure.err, handoffsharing.ErrGroupNotFound):
		status = http.StatusNotFound
		detail = apierrors.WorkspaceNotFound("bot_not_found")
	case errors.Is(failure.err, bot.ErrConflict), errors.Is(failure.err, handoffsharing.ErrConflict):
		status = http.StatusConflict
		detail = apierrors.InvalidRequest("bot_conflict")
	case errors.As(failure.err, &rejection):
		detail = apierrors.InvalidRequest(rejection.Reason, apierrors.WithDeveloperMessage(rejection.Detail))
	case errors.Is(failure.err, bot.ErrInvalid), errors.Is(failure.err, handoffsharing.ErrInvalidMaterials):
		detail = apierrors.InvalidRequest("invalid_bot_operation", apierrors.WithDeveloperMessage(failure.err.Error()))
	default:
		status = http.StatusServiceUnavailable
		detail = apierrors.ServiceUnavailable("bot_service_unavailable")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(protocolErrorResponse(detail))
}

func botValue[T any](value *T) T {
	if value != nil {
		return *value
	}
	var zero T
	return zero
}

func botOptional[T comparable](value T) *T {
	var zero T
	if value == zero {
		return nil
	}
	return &value
}

func botDefinitions(items []bot.Definition) []generated.BotDefinition {
	result := make([]generated.BotDefinition, 0, len(items))
	for _, item := range items {
		result = append(result, botDefinition(item))
	}
	return result
}

func botDefinition(item bot.Definition) generated.BotDefinition {
	skills := make([]generated.BotImportedSkill, 0, len(item.ImportedSkills))
	for _, skill := range item.ImportedSkills {
		skills = append(skills, generated.BotImportedSkill{Id: skill.ID, Title: skill.Title, Text: skill.Text})
	}
	return generated.BotDefinition{Id: item.ID, Revision: item.Revision, Name: item.Name, Avatar: botOptional(item.Avatar),
		Role: botOptional(item.Role), AgentTargetId: item.AgentTargetID, Model: botOptional(item.Model),
		ReasoningEffort: botOptional(item.ReasoningEffort), Speed: botOptional(item.Speed), Instructions: botOptional(item.Instructions),
		Permission: generated.BotPermission(item.Permission), AllowReferences: item.AllowReferences, AllowSharedMaterials: item.AllowSharedMaterials, WebSearch: botOptional(item.WebSearch),
		PersonalAgentFile: botOptional(item.PersonalAgentFile), HermesMemory: botOptional(item.HermesMemory),
		PersonalAgentConfig: botOptional(item.PersonalAgentConfig), ApprovedSkills: &item.ApprovedSkills, ImportedSkills: &skills}
}

func botCall(item bot.Call) generated.BotCall {
	return generated.BotCall{Id: item.ID, BotId: item.BotID, BotName: item.BotName, Prompt: item.Prompt,
		Permission: botOptional(generated.BotPermission(item.Permission)),
		Status:     generated.BotCallStatus(item.Status), SourceSessionId: botOptional(item.SourceSessionID),
		Error: botOptional(item.Error), Result: botOptional(item.Result), CreatedAt: item.CreatedAt,
		ContinuationStatus: botOptional(generated.BotCallContinuationStatus(item.ContinuationStatus))}
}

func botExperience(item bot.Experience) generated.BotExperience {
	return generated.BotExperience{Id: item.ID, Text: item.Text, Source: item.Source,
		State: generated.BotExperienceState(item.State), Support: item.Support, Against: item.Against}
}

func botTrigger(item bot.Trigger) generated.BotTrigger {
	return generated.BotTrigger{Id: item.ID, Prompt: item.Prompt, Kind: generated.BotTriggerKind(item.Kind),
		Enabled: item.Enabled, EveryMinutes: botOptional(item.EveryMinutes), NextAt: item.NextAt,
		AllowFullAccess:  botOptional(item.AllowFullAccess),
		SuspensionReason: botOptional(generated.BotTriggerSuspensionReason(item.SuspensionReason)),
		SourceSessionId:  botOptional(item.SourceSessionID)}
}

func (failure botFailure) VisitListBotsResponse(w http.ResponseWriter) error { return failure.write(w) }

func (api DaemonAPI) ListBots(ctx context.Context, _ generated.ListBotsRequestObject) (generated.ListBotsResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	items, err := api.Bots.List(ctx)
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.ListBots200JSONResponse{Items: botDefinitions(items)}, nil
}

func (failure botFailure) VisitSaveBotResponse(w http.ResponseWriter) error { return failure.write(w) }

func (failure botFailure) VisitListBotTargetsResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) ListBotTargets(ctx context.Context, request generated.ListBotTargetsRequestObject) (generated.ListBotTargetsResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	items, err := api.Bots.ListTargets(ctx, request.WorkspaceId)
	if err != nil {
		return botFailure{err}, nil
	}
	targets := make([]generated.BotTarget, 0, len(items))
	for _, item := range items {
		permissions := make([]generated.BotPermission, 0, len(item.Permissions))
		for _, permission := range item.Permissions {
			permissions = append(permissions, generated.BotPermission(permission))
		}
		target := generated.BotTarget{Id: item.ID, Name: item.Name, Provider: item.Provider, WorkspaceWrite: item.WorkspaceWrite,
			Permissions:                 permissions,
			SupportsCachedWebSearch:     botOptional(item.SupportsCachedWebSearch),
			UnavailableReason:           botOptional(generated.BotTargetUnavailableReason(item.UnavailableReason)),
			RequiresExplicitCredentials: botOptional(item.RequiresExplicitCredentials)}
		if len(item.ImportIDs) != 0 {
			target.ImportIds = &item.ImportIDs
		}
		targets = append(targets, target)
	}
	return generated.ListBotTargets200JSONResponse{Items: targets}, nil
}

func (api DaemonAPI) SaveBot(ctx context.Context, request generated.SaveBotRequestObject) (generated.SaveBotResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	body := request.Body
	if body == nil {
		return botFailure{bot.ErrInvalid}, nil
	}
	if botValue(body.Permission) == generated.BotPermissionFullAccess && !botValue(body.ConfirmFullAccess) {
		return botFailure{bot.ErrFullAccessConfirmation}, nil
	}
	definition := bot.Definition{
		ID: botValue(body.Id), Name: botValue(body.Name), Avatar: botValue(body.Avatar),
		Role: botValue(body.Role), AgentTargetID: botValue(body.AgentTargetId), Model: botValue(body.Model),
		ReasoningEffort: botValue(body.ReasoningEffort), Speed: botValue(body.Speed), Instructions: botValue(body.Instructions),
		Permission: string(botValue(body.Permission)), AllowReferences: botValue(body.AllowReferences), AllowSharedMaterials: body.AllowSharedMaterials, WebSearch: botValue(body.WebSearch),
		SkillFiles:        botValue(body.SkillFiles),
		PersonalAgentFile: botValue(body.PersonalAgentFile), HermesMemory: botValue(body.HermesMemory),
		PersonalAgentConfig: botValue(body.PersonalAgentConfig), ApprovedSkills: botValue(body.ApprovedSkills),
	}
	saved, err := api.Bots.Save(ctx, strings.TrimSpace(botValue(body.WorkspaceId)), definition, botValue(body.ExpectedRevision), string(botValue(body.Template)), botValue(body.OrcaFiles))
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.SaveBot200JSONResponse(botDefinition(saved)), nil
}

func (failure botFailure) VisitDeleteBotResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) DeleteBot(ctx context.Context, request generated.DeleteBotRequestObject) (generated.DeleteBotResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	err := api.Bots.Delete(ctx, request.BotId)
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.DeleteBot200JSONResponse{Deleted: err == nil}, nil
}

func (failure botFailure) VisitListBotCallsResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) ListBotCalls(ctx context.Context, request generated.ListBotCallsRequestObject) (generated.ListBotCallsResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	items, err := api.Bots.ListCalls(ctx, request.WorkspaceId, request.BotId, botValue(request.Params.SourceSessionId))
	calls := make([]generated.BotCall, 0, len(items))
	for _, item := range items {
		calls = append(calls, botCall(item))
	}
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.ListBotCalls200JSONResponse{Items: calls}, nil
}

func (failure botFailure) VisitStartBotCallResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) StartBotCall(ctx context.Context, request generated.StartBotCallRequestObject) (generated.StartBotCallResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	body := request.Body
	if body == nil {
		return botFailure{bot.ErrInvalid}, nil
	}
	input := bot.CallInput{ID: body.Id, Prompt: body.Prompt, SourceSessionID: botValue(body.SourceSessionId),
		Continuation: botValue(body.Continuation), AllowWrite: botValue(body.AllowWrite),
		Permission: string(botValue(body.Permission)), Correction: botValue(body.Correction)}
	for _, ref := range botValue(body.References) {
		input.References = append(input.References, bot.Reference{MessageID: ref.MessageId, SessionID: botValue(ref.SessionId)})
	}
	call, err := api.Bots.Start(ctx, request.WorkspaceId, request.BotId, input)
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.StartBotCall200JSONResponse(botCall(call)), nil
}

func (failure botFailure) VisitCancelBotCallResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) CancelBotCall(ctx context.Context, request generated.CancelBotCallRequestObject) (generated.CancelBotCallResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	call, err := api.Bots.Cancel(ctx, request.WorkspaceId, request.BotId, request.CallId)
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.CancelBotCall200JSONResponse(botCall(call)), nil
}

func (failure botFailure) VisitListBotExperienceResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) ListBotExperience(ctx context.Context, request generated.ListBotExperienceRequestObject) (generated.ListBotExperienceResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	items, unavailable, home, err := api.Bots.ListExperience(ctx, request.WorkspaceId, request.BotId,
		botValue(request.Params.SourceSessionId), botValue(request.Params.Query))
	result := make([]generated.BotExperience, 0, len(items))
	for _, item := range items {
		result = append(result, botExperience(item))
	}
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.ListBotExperience200JSONResponse{Items: result, UnavailableSources: unavailable, HermesHome: botOptional(home)}, nil
}

func (failure botFailure) VisitChangeBotExperienceResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) ChangeBotExperience(ctx context.Context, request generated.ChangeBotExperienceRequestObject) (generated.ChangeBotExperienceResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	body := request.Body
	if body == nil {
		return botFailure{bot.ErrInvalid}, nil
	}
	item, err := api.Bots.ChangeExperience(ctx, request.WorkspaceId, request.BotId,
		botValue(body.SourceSessionId), body.Id, string(body.Action), botValue(body.Evidence))
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.ChangeBotExperience200JSONResponse(botExperience(item)), nil
}

func (failure botFailure) VisitListBotTriggersResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) ListBotTriggers(ctx context.Context, request generated.ListBotTriggersRequestObject) (generated.ListBotTriggersResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	items, err := api.Bots.ListTriggers(ctx, request.WorkspaceId, request.BotId)
	result := make([]generated.BotTrigger, 0, len(items))
	for _, item := range items {
		result = append(result, botTrigger(item))
	}
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.ListBotTriggers200JSONResponse{Items: result}, nil
}

func (failure botFailure) VisitSaveBotTriggerResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) SaveBotTrigger(ctx context.Context, request generated.SaveBotTriggerRequestObject) (generated.SaveBotTriggerResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	body := request.Body
	if body == nil {
		return botFailure{bot.ErrInvalid}, nil
	}
	item, err := api.Bots.SaveTrigger(ctx, request.WorkspaceId, request.BotId, bot.Trigger{
		ID: botValue(body.Id), Kind: string(body.Kind), Enabled: body.Enabled, EveryMinutes: botValue(body.EveryMinutes),
		AllowFullAccess: botValue(body.AllowFullAccess),
		Prompt:          body.Prompt, SourceSessionID: botValue(body.SourceSessionId),
	})
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.SaveBotTrigger200JSONResponse(botTrigger(item)), nil
}

func (failure botFailure) VisitDeleteBotTriggerResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) DeleteBotTrigger(ctx context.Context, request generated.DeleteBotTriggerRequestObject) (generated.DeleteBotTriggerResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	if err := api.Bots.DeleteTrigger(ctx, request.WorkspaceId, request.BotId, request.TriggerId); err != nil {
		return botFailure{err}, nil
	}
	return generated.DeleteBotTrigger200JSONResponse{Deleted: true}, nil
}
