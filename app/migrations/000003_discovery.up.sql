CREATE TABLE catalog_taxonomies (
    owner text NOT NULL, taxonomy text NOT NULL, revision bigint NOT NULL,
    PRIMARY KEY(owner,taxonomy)
);
CREATE TABLE catalog_categories (
    owner text NOT NULL, taxonomy text NOT NULL, category_id uuid NOT NULL,
    name text NOT NULL, parent_id uuid,
    PRIMARY KEY(owner,category_id), UNIQUE(owner,taxonomy,category_id),
    FOREIGN KEY(owner,taxonomy) REFERENCES catalog_taxonomies(owner,taxonomy),
    FOREIGN KEY(owner,taxonomy,parent_id) REFERENCES catalog_categories(owner,taxonomy,category_id),
    CHECK(parent_id<>category_id)
);
CREATE INDEX catalog_category_children ON catalog_categories(owner,parent_id,category_id);

ALTER TABLE catalog_scopes ADD COLUMN enabled boolean NOT NULL DEFAULT true,
    ADD COLUMN revision bigint NOT NULL DEFAULT 1;
CREATE TABLE catalog_scope_categories (
    owner text NOT NULL, scope_id uuid NOT NULL, category_id uuid NOT NULL,
    coverage text NOT NULL CHECK(coverage IN ('self','subtree')),
    PRIMARY KEY(owner,scope_id,category_id),
    FOREIGN KEY(owner,scope_id) REFERENCES catalog_scopes(owner,scope_id),
    FOREIGN KEY(owner,category_id) REFERENCES catalog_categories(owner,category_id)
);
CREATE INDEX catalog_scopes_by_category ON catalog_scope_categories(owner,category_id);
CREATE TABLE catalog_borrows (
    owner text NOT NULL, source_id uuid NOT NULL, scope_id uuid NOT NULL, purpose text NOT NULL,
    PRIMARY KEY(owner,source_id,purpose,scope_id), CHECK(source_id<>scope_id),
    FOREIGN KEY(owner,source_id) REFERENCES catalog_scopes(owner,scope_id),
    FOREIGN KEY(owner,scope_id) REFERENCES catalog_scopes(owner,scope_id)
);
CREATE TABLE catalog_subjects (
    owner text NOT NULL, id uuid NOT NULL, subject_kind text NOT NULL,
    subject_id uuid NOT NULL, version uuid, revision bigint NOT NULL, name text NOT NULL,
    PRIMARY KEY(owner,id), UNIQUE NULLS NOT DISTINCT (owner,subject_kind,subject_id,version),
    CHECK((subject_kind='asset' AND version IS NULL) OR (subject_kind='workflow' AND version IS NOT NULL))
);
CREATE TABLE catalog_applicability (
    owner text NOT NULL, id uuid NOT NULL, within_scope uuid, target_kind text NOT NULL,
    target_id uuid NOT NULL, purpose text NOT NULL, effect text NOT NULL,
    FOREIGN KEY(owner,id) REFERENCES catalog_subjects(owner,id),
    FOREIGN KEY(owner,within_scope) REFERENCES catalog_scopes(owner,scope_id),
    UNIQUE NULLS NOT DISTINCT(owner,id,within_scope,target_kind,target_id,purpose,effect)
);
CREATE INDEX catalog_rule_targets ON catalog_applicability(owner,purpose,target_kind,target_id);

-- Bind cursors to all facts that can alter visibility, ranking, or the returned names.
CREATE TABLE catalog_discovery_epochs (owner text PRIMARY KEY, epoch bigint NOT NULL);
CREATE FUNCTION catalog_discovery_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO catalog_discovery_epochs(owner,epoch) VALUES (COALESCE(NEW.owner,OLD.owner),1)
 ON CONFLICT (owner) DO UPDATE SET epoch=catalog_discovery_epochs.epoch+1;
 RETURN NULL;
END;
$$;
CREATE TRIGGER assets_changed AFTER INSERT OR UPDATE OR DELETE ON catalog_assets FOR EACH ROW EXECUTE FUNCTION catalog_discovery_changed();
CREATE TRIGGER scopes_changed AFTER INSERT OR UPDATE OR DELETE ON catalog_scopes FOR EACH ROW EXECUTE FUNCTION catalog_discovery_changed();
CREATE TRIGGER members_changed AFTER INSERT OR UPDATE OR DELETE ON catalog_memberships FOR EACH ROW EXECUTE FUNCTION catalog_discovery_changed();
CREATE TRIGGER subjects_changed AFTER INSERT OR UPDATE OR DELETE ON catalog_subjects FOR EACH ROW EXECUTE FUNCTION catalog_discovery_changed();
CREATE TRIGGER categories_changed AFTER INSERT OR UPDATE OR DELETE ON catalog_categories FOR EACH ROW EXECUTE FUNCTION catalog_discovery_changed();
