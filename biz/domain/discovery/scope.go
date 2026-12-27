package discovery

import "github.com/google/uuid"

type Scope struct {
	ScopeID uuid.UUID
	Name    string
}

type Membership struct {
	AssetID  uuid.UUID
	ScopeID  uuid.UUID
	Attached bool
}

// CandidateSummary exposes just the requested direct matches, never the
// asset's complete profile or other memberships.
type CandidateSummary struct {
	AssetID      uuid.UUID
	Name         string
	DefinitionID uuid.UUID
	ScopeIDs     []string
	CoverID      string
}

type Page struct {
	Items     []CandidateSummary
	NextAfter string
}

type ScopePage struct {
	Items     []Scope
	NextAfter string
}
