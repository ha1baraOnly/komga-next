-- Komga SQLite tasks database schema, generated from the upstream Komga flyway migrations (MIT License).
CREATE TABLE IF NOT EXISTS "flyway_schema_history" (
    "installed_rank" INT NOT NULL PRIMARY KEY,
    "version" VARCHAR(50),
    "description" VARCHAR(200) NOT NULL,
    "type" VARCHAR(20) NOT NULL,
    "script" VARCHAR(1000) NOT NULL,
    "checksum" INT,
    "installed_by" VARCHAR(100) NOT NULL,
    "installed_on" TEXT NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%f','now')),
    "execution_time" INT NOT NULL,
    "success" BOOLEAN NOT NULL
);
CREATE INDEX "flyway_schema_history_s_idx" ON "flyway_schema_history" ("success");
CREATE TABLE TASK
(
    ID                 varchar  NOT NULL PRIMARY KEY,
    PRIORITY           int      NOT NULL,
    GROUP_ID           varchar  NULL,
    CLASS              varchar  NOT NULL,
    SIMPLE_TYPE        varchar  NOT NULL,
    PAYLOAD            varchar  NOT NULL,
    OWNER              varchar  NULL,
    CREATED_DATE       datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    LAST_MODIFIED_DATE datetime NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx__tasks__owner_group_id
    on TASK (OWNER, GROUP_ID);
