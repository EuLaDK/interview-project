-- 关系指向两条具体修订。项目内的复合外键防止不同项目的同名编号串联。
CREATE TABLE app.relations (
    project_id uuid NOT NULL,
    source text NOT NULL,
    source_version bigint NOT NULL CHECK (source_version > 0),
    target text NOT NULL,
    target_version bigint NOT NULL CHECK (target_version > 0),
    kind text NOT NULL CHECK (kind IN ('CONTAINS','DEPENDS','IMPLEMENTS','SOURCE','CONFLICT','REPLACES')),
    evidence text NOT NULL,
    origin text NOT NULL CHECK (origin IN ('REFERENCE','EXAMPLE','REVIEW')),
    confirmed boolean NOT NULL,
    valid_from timestamptz NOT NULL DEFAULT now(),
    valid_until timestamptz,
    CHECK (source <> target),
    PRIMARY KEY (project_id,source,source_version,target,target_version,kind),
    FOREIGN KEY (project_id,source) REFERENCES app.requirements(project_id,code) ON DELETE CASCADE,
    FOREIGN KEY (project_id,target) REFERENCES app.requirements(project_id,code) ON DELETE CASCADE
);
CREATE INDEX relations_incoming ON app.relations(project_id,target,target_version);

-- 每次发布完一整组后再取两端的新版本，避免把同次发布中途的版本组合写进历史。
CREATE VIEW app.explicit_dependencies AS
 SELECT DISTINCT src.project_id,src.code AS source,src.version AS source_version,
        dst.code AS target,dst.version AS target_version,src.description AS evidence
 FROM app.requirements src
 CROSS JOIN LATERAL regexp_matches(src.description,'\[(REQ-[0-9]+)\]','g') AS token(code)
 JOIN app.requirements dst ON dst.project_id=src.project_id AND dst.code=token.code[1]
 WHERE src.code<>dst.code AND src.status='CONFIRMED' AND dst.status='CONFIRMED';

-- 迁移之前只知道当前两端的版本，不能将现有关系回填到更早的快照。
INSERT INTO app.relations(project_id,source,source_version,target,target_version,evidence,kind,origin,confirmed)
 SELECT dep.*,'DEPENDS','REFERENCE',true FROM app.explicit_dependencies dep;

-- 邀请演示的原型依据仅适用于出厂版本。其他项目完全由自己的正式引用生成。
INSERT INTO app.relations(project_id,source,source_version,target,target_version,evidence,kind,origin,confirmed)
 SELECT src.project_id,src.code,src.version,dst.code,dst.version,src.description,'DEPENDS','EXAMPLE',true
 FROM app.requirements src JOIN app.requirements dst ON src.project_id=dst.project_id
 WHERE src.project_id='00000000-0000-0000-0000-000000000001' AND src.version=1
 AND src.code IN ('REQ-012','REQ-015','REQ-018') AND dst.code='REQ-008' AND dst.version=3
 ON CONFLICT DO NOTHING;
