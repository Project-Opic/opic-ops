-- +goose Up
-- 3FS / ali3fs 存储纳管：集群档案、节点/磁盘/链/目标快照、存储池、巡检、监控指标。
-- 与 K8s 域同一套约定：TEXT 时间列（to_char）、JSONB 详情、业务表统一 biz_ 前缀。

CREATE TABLE IF NOT EXISTS biz_fs3_cluster (
    id                    BIGSERIAL PRIMARY KEY,
    organization_id       BIGINT,
    name                  VARCHAR(160) NOT NULL,
    cluster_id            VARCHAR(80) NOT NULL DEFAULT 'containerized',
    k8s_context           VARCHAR(160) NOT NULL DEFAULT '',
    namespace             VARCHAR(80) NOT NULL DEFAULT '3fs',
    mgmtd_address         VARCHAR(320) NOT NULL DEFAULT '',
    admin_pod             VARCHAR(160) NOT NULL DEFAULT 'admin-cli-3fs',
    admin_config          VARCHAR(260) NOT NULL DEFAULT '/etc/3fs/admin_cli.toml',
    kubeconfig_path       VARCHAR(320) NOT NULL DEFAULT '',
    kubeconfig_encrypted  TEXT NOT NULL DEFAULT '',
    status                VARCHAR(32) NOT NULL DEFAULT 'configured',
    last_test_status      VARCHAR(32) NOT NULL DEFAULT '',
    last_test_message     VARCHAR(300) NOT NULL DEFAULT '',
    last_tested_at        TEXT,
    last_synced_at        TEXT,
    node_count            INTEGER NOT NULL DEFAULT 0,
    storage_node_count    INTEGER NOT NULL DEFAULT 0,
    target_count          INTEGER NOT NULL DEFAULT 0,
    chain_count           INTEGER NOT NULL DEFAULT 0,
    client_count          INTEGER NOT NULL DEFAULT 0,
    total_capacity_bytes  BIGINT NOT NULL DEFAULT 0,
    used_capacity_bytes   BIGINT NOT NULL DEFAULT 0,
    remark                TEXT NOT NULL DEFAULT '',
    created_at            TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    updated_at            TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS')
);
CREATE INDEX IF NOT EXISTS biz_fs3_cluster_status_idx ON biz_fs3_cluster (status);
CREATE UNIQUE INDEX IF NOT EXISTS biz_fs3_cluster_name_uniq ON biz_fs3_cluster (name);

CREATE TABLE IF NOT EXISTS biz_fs3_node (
    id                BIGSERIAL PRIMARY KEY,
    cluster_pk        BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    node_id           VARCHAR(40) NOT NULL,
    node_type         VARCHAR(20) NOT NULL DEFAULT '',
    status            VARCHAR(60) NOT NULL DEFAULT '',
    hostname          VARCHAR(160) NOT NULL DEFAULT '',
    pid               VARCHAR(40) NOT NULL DEFAULT '',
    tags              VARCHAR(240) NOT NULL DEFAULT '',
    last_heartbeat    TEXT,
    config_version    VARCHAR(80) NOT NULL DEFAULT '',
    release_version   VARCHAR(120) NOT NULL DEFAULT '',
    registered        BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at        TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    CONSTRAINT uniq_fs3_node UNIQUE (cluster_pk, node_id)
);
CREATE INDEX IF NOT EXISTS biz_fs3_node_type_idx ON biz_fs3_node (cluster_pk, node_type);

CREATE TABLE IF NOT EXISTS biz_fs3_target (
    id            BIGSERIAL PRIMARY KEY,
    cluster_pk    BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    target_id     VARCHAR(40) NOT NULL,
    chain_id      VARCHAR(40) NOT NULL DEFAULT '',
    role          VARCHAR(20) NOT NULL DEFAULT '',
    public_state  VARCHAR(40) NOT NULL DEFAULT '',
    local_state   VARCHAR(40) NOT NULL DEFAULT '',
    node_id       VARCHAR(40) NOT NULL DEFAULT '',
    disk_index    INTEGER NOT NULL DEFAULT 0,
    used_size     BIGINT NOT NULL DEFAULT 0,
    updated_at    TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    CONSTRAINT uniq_fs3_target UNIQUE (cluster_pk, target_id)
);
CREATE INDEX IF NOT EXISTS biz_fs3_target_node_idx ON biz_fs3_target (cluster_pk, node_id, disk_index);
CREATE INDEX IF NOT EXISTS biz_fs3_target_chain_idx ON biz_fs3_target (cluster_pk, chain_id);

CREATE TABLE IF NOT EXISTS biz_fs3_chain (
    id               BIGSERIAL PRIMARY KEY,
    cluster_pk       BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    chain_id         VARCHAR(40) NOT NULL,
    chain_version    INTEGER NOT NULL DEFAULT 0,
    status           VARCHAR(40) NOT NULL DEFAULT '',
    referenced_by    INTEGER NOT NULL DEFAULT 0,
    preferred_order  VARCHAR(240) NOT NULL DEFAULT '',
    targets          TEXT NOT NULL DEFAULT '',
    updated_at       TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    CONSTRAINT uniq_fs3_chain UNIQUE (cluster_pk, chain_id)
);
CREATE INDEX IF NOT EXISTS biz_fs3_chain_status_idx ON biz_fs3_chain (cluster_pk, status);

CREATE TABLE IF NOT EXISTS biz_fs3_chain_table (
    id                BIGSERIAL PRIMARY KEY,
    cluster_pk        BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    chain_table_id    INTEGER NOT NULL,
    version           INTEGER NOT NULL DEFAULT 1,
    chain_count       INTEGER NOT NULL DEFAULT 0,
    replica_count     INTEGER NOT NULL DEFAULT 1,
    description       VARCHAR(240) NOT NULL DEFAULT '',
    updated_at        TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    CONSTRAINT uniq_fs3_chain_table UNIQUE (cluster_pk, chain_table_id, version)
);
CREATE INDEX IF NOT EXISTS biz_fs3_chain_table_idx ON biz_fs3_chain_table (cluster_pk, chain_table_id, version DESC);

CREATE TABLE IF NOT EXISTS biz_fs3_disk (
    id                BIGSERIAL PRIMARY KEY,
    cluster_pk        BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    node_id           VARCHAR(40) NOT NULL,
    disk_index        INTEGER NOT NULL DEFAULT 0,
    mount_path        VARCHAR(160) NOT NULL DEFAULT '',
    device            VARCHAR(160) NOT NULL DEFAULT '',
    filesystem        VARCHAR(160) NOT NULL DEFAULT '',
    capacity_bytes    BIGINT NOT NULL DEFAULT 0,
    used_bytes        BIGINT NOT NULL DEFAULT 0,
    available_bytes   BIGINT NOT NULL DEFAULT 0,
    usage_pct         NUMERIC(6,2) NOT NULL DEFAULT 0,
    status            VARCHAR(20) NOT NULL DEFAULT 'unknown',
    target_count      INTEGER NOT NULL DEFAULT 0,
    serving_count     INTEGER NOT NULL DEFAULT 0,
    updated_at        TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    CONSTRAINT uniq_fs3_disk UNIQUE (cluster_pk, node_id, disk_index)
);
CREATE INDEX IF NOT EXISTS biz_fs3_disk_status_idx ON biz_fs3_disk (cluster_pk, status);

CREATE TABLE IF NOT EXISTS biz_fs3_pool (
    id                  BIGSERIAL PRIMARY KEY,
    organization_id     BIGINT,
    cluster_pk          BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    name                VARCHAR(160) NOT NULL,
    chain_table_id      INTEGER NOT NULL DEFAULT 0,
    chain_table_version INTEGER NOT NULL DEFAULT 0,
    replica_count       INTEGER NOT NULL DEFAULT 1,
    chain_count         INTEGER NOT NULL DEFAULT 0,
    chunk_size          VARCHAR(40) NOT NULL DEFAULT '',
    stripe_size         VARCHAR(40) NOT NULL DEFAULT '',
    chain_ids           TEXT NOT NULL DEFAULT '',
    status              VARCHAR(30) NOT NULL DEFAULT 'active',
    description         TEXT NOT NULL DEFAULT '',
    created_at          TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    updated_at          TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    CONSTRAINT uniq_fs3_pool_name UNIQUE (cluster_pk, name)
);

CREATE TABLE IF NOT EXISTS biz_fs3_inspection (
    id             BIGSERIAL PRIMARY KEY,
    organization_id BIGINT,
    cluster_pk     BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    name           VARCHAR(160) NOT NULL,
    status         VARCHAR(20) NOT NULL DEFAULT 'running',
    score          INTEGER NOT NULL DEFAULT 0,
    total_items    INTEGER NOT NULL DEFAULT 0,
    passed_items   INTEGER NOT NULL DEFAULT 0,
    warning_items  INTEGER NOT NULL DEFAULT 0,
    failed_items   INTEGER NOT NULL DEFAULT 0,
    summary        TEXT NOT NULL DEFAULT '',
    detail         JSONB NOT NULL DEFAULT '{}'::jsonb,
    started_at     TEXT,
    finished_at    TEXT,
    created_by     VARCHAR(80) NOT NULL DEFAULT '',
    created_at     TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    updated_at     TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS')
);
CREATE INDEX IF NOT EXISTS biz_fs3_inspection_cluster_idx ON biz_fs3_inspection (cluster_pk, id DESC);

CREATE TABLE IF NOT EXISTS biz_fs3_inspection_item (
    id             BIGSERIAL PRIMARY KEY,
    inspection_id  BIGINT NOT NULL REFERENCES biz_fs3_inspection(id) ON DELETE CASCADE,
    category       VARCHAR(40) NOT NULL DEFAULT '',
    target         VARCHAR(160) NOT NULL DEFAULT '',
    item           VARCHAR(160) NOT NULL DEFAULT '',
    status         VARCHAR(20) NOT NULL DEFAULT 'pass',
    message        TEXT NOT NULL DEFAULT '',
    detail         JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS biz_fs3_inspection_item_idx ON biz_fs3_inspection_item (inspection_id, status);

CREATE TABLE IF NOT EXISTS biz_fs3_metric (
    id                    BIGSERIAL PRIMARY KEY,
    cluster_pk            BIGINT NOT NULL REFERENCES biz_fs3_cluster(id) ON DELETE CASCADE,
    collected_at          TEXT NOT NULL,
    node_count            INTEGER NOT NULL DEFAULT 0,
    storage_node_count    INTEGER NOT NULL DEFAULT 0,
    target_count          INTEGER NOT NULL DEFAULT 0,
    chain_count           INTEGER NOT NULL DEFAULT 0,
    client_count          INTEGER NOT NULL DEFAULT 0,
    total_capacity_bytes  BIGINT NOT NULL DEFAULT 0,
    used_capacity_bytes   BIGINT NOT NULL DEFAULT 0,
    offline_target_count  INTEGER NOT NULL DEFAULT 0,
    unhealthy_chain_count INTEGER NOT NULL DEFAULT 0,
    created_at            TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS')
);
CREATE INDEX IF NOT EXISTS biz_fs3_metric_cluster_idx ON biz_fs3_metric (cluster_pk, id DESC);

CREATE TABLE IF NOT EXISTS biz_fs3_operation_audit (
    id          BIGSERIAL PRIMARY KEY,
    cluster_pk  BIGINT,
    action      VARCHAR(80) NOT NULL DEFAULT '',
    target      VARCHAR(200) NOT NULL DEFAULT '',
    status      VARCHAR(20) NOT NULL DEFAULT '',
    message     TEXT NOT NULL DEFAULT '',
    operator    VARCHAR(80) NOT NULL DEFAULT '',
    created_at  TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS')
);
CREATE INDEX IF NOT EXISTS biz_fs3_audit_cluster_idx ON biz_fs3_operation_audit (cluster_pk, id DESC);

-- 纳管 ali3fs：kubeconfig 由部署侧挂载到 /run/3fs/kubeconfig（只读）。
INSERT INTO biz_fs3_cluster
    (name, cluster_id, k8s_context, namespace, mgmtd_address, admin_pod, admin_config,
     kubeconfig_path, status, remark)
SELECT 'ali3fs', 'containerized', 'context-opic-uat-k8s', '3fs', 'RDMA://mgmtd-3fs:8000',
       'admin-cli-3fs', '/etc/3fs/admin_cli.toml', '/run/3fs/kubeconfig', 'configured',
       '阿里云 3FS 集群（Kubernetes namespace 3fs）'
WHERE NOT EXISTS (SELECT 1 FROM biz_fs3_cluster WHERE name = 'ali3fs');

-- 写权限码（管理员角色为 *，无需显式绑定；便于后续自定义角色授权）。
INSERT INTO sys_permission (code, name, target_type, target_ref, data_scope, status)
SELECT 'system:fs3:manage', '3FS 存储管理', 'ALL', '', 'ALL', 1
WHERE NOT EXISTS (SELECT 1 FROM sys_permission WHERE code = 'system:fs3:manage');

-- +goose Down
DROP TABLE IF EXISTS biz_fs3_operation_audit;
DROP TABLE IF EXISTS biz_fs3_metric;
DROP TABLE IF EXISTS biz_fs3_inspection_item;
DROP TABLE IF EXISTS biz_fs3_inspection;
DROP TABLE IF EXISTS biz_fs3_pool;
DROP TABLE IF EXISTS biz_fs3_disk;
DROP TABLE IF EXISTS biz_fs3_chain_table;
DROP TABLE IF EXISTS biz_fs3_chain;
DROP TABLE IF EXISTS biz_fs3_target;
DROP TABLE IF EXISTS biz_fs3_node;
DROP TABLE IF EXISTS biz_fs3_cluster;
DELETE FROM sys_permission WHERE code = 'system:fs3:manage';
