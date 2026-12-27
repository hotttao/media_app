CREATE TABLE catalog_assets (
    owner text NOT NULL,
    asset_id uuid NOT NULL,
    definition_id uuid NOT NULL,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 150 AND name = btrim(name)),
    profile jsonb NOT NULL CHECK (jsonb_typeof(profile) = 'object'),
    revision bigint NOT NULL CHECK (revision > 0),
    PRIMARY KEY (owner, asset_id)
);

CREATE TABLE catalog_scopes (
    owner text NOT NULL,
    scope_id uuid NOT NULL,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 150 AND name = btrim(name)),
    PRIMARY KEY (owner, scope_id),
    UNIQUE (owner, name)
);

CREATE TABLE catalog_memberships (
    owner text NOT NULL,
    scope_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    PRIMARY KEY (owner, scope_id, asset_id),
    FOREIGN KEY (owner, scope_id) REFERENCES catalog_scopes (owner, scope_id),
    FOREIGN KEY (owner, asset_id) REFERENCES catalog_assets (owner, asset_id)
);

CREATE INDEX catalog_memberships_asset_idx ON catalog_memberships (owner, asset_id, scope_id);
