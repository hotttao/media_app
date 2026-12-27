-- Persist the intent before calling the workflow service. The bytes stay in workflow.
CREATE TABLE catalog_admissions (
    owner text NOT NULL, request_key text NOT NULL, admission_id uuid NOT NULL,
    digest text NOT NULL, asset_id uuid NOT NULL, expected_revision bigint NOT NULL,
    role text NOT NULL, ordinal integer NOT NULL, resource_id uuid, job_id uuid, claim_ref text,
    retry_at timestamptz NOT NULL DEFAULT now(),
    state text NOT NULL CHECK (state IN ('pending','retaining','retained','accepted','conflict')),
    PRIMARY KEY(owner,request_key), UNIQUE(owner,admission_id),
    FOREIGN KEY(owner,asset_id) REFERENCES catalog_assets(owner,asset_id)
);
CREATE INDEX catalog_admissions_pending ON catalog_admissions(retry_at) WHERE state IN ('retaining','retained');

-- A new revision of a role never mutates previous uses, including the original upload.
CREATE TABLE catalog_asset_resources (
    owner text NOT NULL, asset_id uuid NOT NULL, revision bigint NOT NULL,
    role text NOT NULL CHECK (role IN ('main','packaging','closeup','reference')),
    ordinal integer NOT NULL CHECK (ordinal BETWEEN 0 AND 99 AND (role <> 'main' OR ordinal = 0)),
    resource_id uuid NOT NULL, job_id uuid, claim_ref text NOT NULL, admission_id uuid NOT NULL,
    PRIMARY KEY(owner,asset_id,revision),
    FOREIGN KEY(owner,asset_id) REFERENCES catalog_assets(owner,asset_id),
    FOREIGN KEY(owner,admission_id) REFERENCES catalog_admissions(owner,admission_id),
    UNIQUE(owner,admission_id)
);
CREATE INDEX catalog_resource_slot ON catalog_asset_resources(owner,asset_id,role,ordinal,revision DESC);
CREATE INDEX catalog_resource_assets ON catalog_asset_resources(owner,resource_id,asset_id);
