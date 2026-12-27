package assets

import "github.com/google/uuid"

// Asset is the current business profile. DefinitionID is an external reference,
// never a grant of access or a statement that the profile is ready to run.
type Asset struct {
	AssetID      uuid.UUID
	DefinitionID uuid.UUID
	Name         string
	Profile      []byte
	Revision     int64
}
