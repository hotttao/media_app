DROP TRIGGER assets_changed ON catalog_assets;
DROP TRIGGER scopes_changed ON catalog_scopes;
DROP TRIGGER members_changed ON catalog_memberships;
DROP TABLE catalog_applicability, catalog_subjects, catalog_borrows, catalog_scope_categories, catalog_categories, catalog_taxonomies;
DROP FUNCTION catalog_discovery_changed();
DROP TABLE catalog_discovery_epochs;
ALTER TABLE catalog_scopes DROP COLUMN enabled,DROP COLUMN revision;
