package assets

type Admission struct {
	RequestKey, Digest, AssetID, Role string
	Ordinal                           int
	ExpectedRevision                  int64
}

type ResourceUse struct {
	AssetID    string `json:"asset_id"`
	Revision   int64  `json:"revision"`
	Role       string `json:"role"`
	Ordinal    int    `json:"ordinal"`
	ResourceID string `json:"resource_id"`
	JobID      string `json:"job_id,omitempty"`
	Current    bool   `json:"current"`
}

func ValidPosition(role string, ordinal int) bool {
	switch role {
	case "main":
		return ordinal == 0
	case "packaging", "reference", "closeup":
		return ordinal >= 0 && ordinal < 100
	}
	return false
}

type PendingRelease struct {
	Owner       string
	AdmissionID string
	ResourceID  string
	State       string
}
