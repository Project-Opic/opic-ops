-- +goose Up
-- 3FS 纳管改为「从 K8s 管理选择集群」：记录关联的 K8s 集群，凭据复用 K8s 域加密 kubeconfig。
-- 同时增加安装任务表，支撑「未安装 3FS 时进入安装向导」的异步执行与日志。

ALTER TABLE biz_fs3_cluster ADD COLUMN IF NOT EXISTS k8s_cluster_id BIGINT;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_fs3_cluster_k8s'
    ) THEN
        ALTER TABLE biz_fs3_cluster
            ADD CONSTRAINT fk_fs3_cluster_k8s
            FOREIGN KEY (k8s_cluster_id) REFERENCES biz_k8s_cluster(id) ON DELETE SET NULL;
    END IF;
END $$;
-- +goose StatementEnd

CREATE UNIQUE INDEX IF NOT EXISTS biz_fs3_cluster_k8s_uniq
    ON biz_fs3_cluster (k8s_cluster_id) WHERE k8s_cluster_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS biz_fs3_cluster_k8s_idx ON biz_fs3_cluster (k8s_cluster_id);

CREATE TABLE IF NOT EXISTS biz_fs3_install_job (
    id               BIGSERIAL PRIMARY KEY,
    k8s_cluster_id   BIGINT NOT NULL,
    cluster_pk       BIGINT,
    namespace        VARCHAR(80) NOT NULL DEFAULT '3fs',
    release_name     VARCHAR(120) NOT NULL DEFAULT '3fs',
    status           VARCHAR(20) NOT NULL DEFAULT 'pending',
    stage            VARCHAR(40) NOT NULL DEFAULT 'pending',
    message          TEXT NOT NULL DEFAULT '',
    log              TEXT NOT NULL DEFAULT '',
    params           JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by       VARCHAR(80) NOT NULL DEFAULT '',
    started_at       TEXT,
    finished_at      TEXT,
    created_at       TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS'),
    updated_at       TEXT DEFAULT to_char(now(), 'YYYY-MM-DD HH24:MI:SS')
);
CREATE INDEX IF NOT EXISTS biz_fs3_install_job_k8s_idx
    ON biz_fs3_install_job (k8s_cluster_id, id DESC);
CREATE INDEX IF NOT EXISTS biz_fs3_install_job_status_idx
    ON biz_fs3_install_job (status, id DESC);

-- +goose Down
DROP TABLE IF EXISTS biz_fs3_install_job;
DROP INDEX IF EXISTS biz_fs3_cluster_k8s_idx;
DROP INDEX IF EXISTS biz_fs3_cluster_k8s_uniq;
ALTER TABLE biz_fs3_cluster DROP CONSTRAINT IF EXISTS fk_fs3_cluster_k8s;
ALTER TABLE biz_fs3_cluster DROP COLUMN IF EXISTS k8s_cluster_id;
