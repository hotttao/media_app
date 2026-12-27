CREATE TABLE catalog_projects (
 owner text NOT NULL, project_id uuid NOT NULL, kind text NOT NULL CHECK (kind IN ('production','research','admission')),
 revision bigint NOT NULL CHECK (revision>0), status text NOT NULL, snapshot jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(), due timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(owner, project_id)
);
CREATE INDEX catalog_project_queue ON catalog_projects(due) WHERE status IN ('approved','processing','cancelling','registering');
CREATE INDEX catalog_project_list ON catalog_projects(owner,kind,project_id);
CREATE TABLE catalog_project_history (
 owner text NOT NULL, project_id uuid NOT NULL, revision bigint NOT NULL,
 snapshot jsonb NOT NULL, PRIMARY KEY(owner,project_id,revision),
 FOREIGN KEY(owner,project_id) REFERENCES catalog_projects(owner,project_id)
);
