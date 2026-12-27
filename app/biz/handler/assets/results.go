package assets

import (
	"encoding/json"

	"github.com/google/uuid"

	asset "media_app/app/biz/domain/assets"
	"media_app/app/biz/domain/discovery"
)

type assetDTO struct {
	AssetID      uuid.UUID       `json:"asset_id"`
	DefinitionID uuid.UUID       `json:"definition_id"`
	Name         string          `json:"name"`
	Profile      json.RawMessage `json:"profile"`
	Revision     int64           `json:"revision"`
}

func assetResult(a asset.Asset) assetDTO {
	return assetDTO{
		AssetID: a.AssetID, DefinitionID: a.DefinitionID, Name: a.Name,
		Profile: json.RawMessage(a.Profile), Revision: a.Revision,
	}
}

type scopeDTO struct {
	ScopeID uuid.UUID `json:"scope_id"`
	Name    string    `json:"name"`
}

func scopeResult(s discovery.Scope) scopeDTO { return scopeDTO(s) }

type membershipDTO struct {
	AssetID  uuid.UUID `json:"asset_id"`
	ScopeID  uuid.UUID `json:"scope_id"`
	Attached bool      `json:"attached"`
}

func membershipResult(m discovery.Membership) membershipDTO { return membershipDTO(m) }

type candidateDTO struct {
	AssetID      uuid.UUID `json:"asset_id"`
	Name         string    `json:"name"`
	DefinitionID uuid.UUID `json:"definition_id"`
	ScopeIDs     []string  `json:"scope_ids"`
	CoverID      string    `json:"cover_id,omitempty"`
}

type pageDTO struct {
	Items     []candidateDTO `json:"items"`
	NextAfter string         `json:"next_after"`
}

func searchResult(page discovery.Page) pageDTO {
	out := pageDTO{Items: make([]candidateDTO, len(page.Items)), NextAfter: page.NextAfter}
	for i, c := range page.Items {
		out.Items[i] = candidateDTO(c)
	}
	return out
}

type scopePageDTO struct {
	Items     []scopeDTO `json:"items"`
	NextAfter string     `json:"next_after,omitempty"`
}

func scopePageResult(page discovery.ScopePage) scopePageDTO {
	out := scopePageDTO{Items: make([]scopeDTO, len(page.Items)), NextAfter: page.NextAfter}
	for i, v := range page.Items {
		out.Items[i] = scopeResult(v)
	}
	return out
}
