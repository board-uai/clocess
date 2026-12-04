-- +goose Up
-- per-server quota in bytes; NULL for servers paired before quotas existed (uploads are refused
-- until the user sets one through edit_remote)
alter table remotes
  add column quota_bytes bigint check (quota_bytes > 0);

-- size of every stored file, summed per server for the quota
alter table files
  add column size_bytes bigint not null default 0 check (size_bytes >= 0);

-- +goose Down
alter table files
  drop column size_bytes;

alter table remotes
  drop column quota_bytes;
