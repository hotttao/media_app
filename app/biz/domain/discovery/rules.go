package discovery

type Category struct {
	CategoryID string `json:"category_id"`
	Taxonomy   string `json:"taxonomy"`
	Name       string `json:"name"`
	ParentID   string `json:"parent_id,omitempty"`
	Revision   int64  `json:"revision"`
}
type Mapping struct {
	CategoryID string `json:"category_id"`
	Coverage   string `json:"coverage"`
}
type Borrow struct {
	ScopeID string `json:"scope_id"`
	Purpose string `json:"purpose"`
}
type ScopeRules struct {
	ScopeID    string    `json:"scope_id"`
	Name       string    `json:"name"`
	Enabled    bool      `json:"enabled"`
	Revision   int64     `json:"revision"`
	Categories []Mapping `json:"categories"`
	Borrows    []Borrow  `json:"borrows"`
}
type Rule struct {
	WithinScope string `json:"within_scope,omitempty"`
	TargetKind  string `json:"target_kind"`
	TargetID    string `json:"target_id"`
	Purpose     string `json:"purpose"`
	Effect      string `json:"effect"`
}
type Applicability struct {
	ID          string `json:"id"`
	SubjectKind string `json:"subject_kind"`
	SubjectID   string `json:"subject_id"`
	Version     string `json:"version,omitempty"`
	Name        string `json:"name"`
	Revision    int64  `json:"revision"`
	Rules       []Rule `json:"rules"`
}

type Candidate struct {
	SubjectKind  string   `json:"subject_kind"`
	SubjectID    string   `json:"subject_id"`
	Version      string   `json:"version,omitempty"`
	DefinitionID string   `json:"definition_id,omitempty"`
	Name         string   `json:"name"`
	Reasons      []string `json:"reasons"`
	Rank         int      `json:"rank"`
	Verification string   `json:"verification"`
}

// Rank 0 is the exact instance, 1 a direct member or class, 2 borrowed,
// and 3 an ancestor which must explicitly opt in to general use.
type Target struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Rank   int    `json:"rank"`
	Label  string `json:"label"`
	Expand bool   `json:"expand"`
}

func (t Target) Key() string { return t.Kind + ":" + t.ID }
