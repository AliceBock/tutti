package api

import (
	"context"
	"net/http"

	generated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func (failure botFailure) VisitGetBotHandoffMaterialsResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (failure botFailure) VisitPutBotHandoffMaterialsResponse(w http.ResponseWriter) error {
	return failure.write(w)
}

func (api DaemonAPI) GetBotHandoffMaterials(ctx context.Context, request generated.GetBotHandoffMaterialsRequestObject) (generated.GetBotHandoffMaterialsResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	items, err := api.Bots.HandoffMaterials(ctx, request.WorkspaceId, request.SessionId)
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.GetBotHandoffMaterials200JSONResponse(botHandoffMaterials(items)), nil
}

func (api DaemonAPI) PutBotHandoffMaterials(ctx context.Context, request generated.PutBotHandoffMaterialsRequestObject) (generated.PutBotHandoffMaterialsResponseObject, error) {
	if api.Bots == nil {
		return botFailure{bot.ErrUnavailable}, nil
	}
	if request.Body == nil {
		return botFailure{bot.ErrInvalid}, nil
	}
	items := make([]handoffsharing.Material, 0, len(request.Body.Items))
	for _, item := range request.Body.Items {
		items = append(items, handoffsharing.Material{ID: botValue(item.Id), Kind: string(item.Kind), Title: item.Title, Text: item.Text})
	}
	result, err := api.Bots.SaveHandoffMaterials(ctx, request.WorkspaceId, request.SessionId, request.Body.Revision, items)
	if err != nil {
		return botFailure{err}, nil
	}
	return generated.PutBotHandoffMaterials200JSONResponse(botHandoffMaterials(result)), nil
}

func botHandoffMaterials(materials handoffsharing.Materials) generated.BotHandoffMaterials {
	result := generated.BotHandoffMaterials{Revision: materials.Revision, Items: make([]generated.BotHandoffMaterial, 0, len(materials.Items))}
	for _, item := range materials.Items {
		result.Items = append(result.Items, generated.BotHandoffMaterial{Id: item.ID, Kind: generated.BotHandoffMaterialKind(item.Kind),
			AgentAuthored: &item.AgentAuthored, Title: item.Title, Text: item.Text, SourceSessionId: item.SourceSessionID, Revision: item.Revision})
	}
	return result
}
