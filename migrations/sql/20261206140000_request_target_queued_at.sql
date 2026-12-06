-- +goose Up
-- +goose StatementBegin
-- When a target was sent to its request router plugin as queued (first sent,
-- or sent again by a retry, which replaces the failed target with a new one).
-- The download refresh pass asks about a queued target for a short while after
-- this, so a download that starts seconds after the plugin's first answer
-- shows without waiting for the reconcile pass. updated_at cannot serve: it
-- dates the target's last status change. NULL means the target was never sent
-- as queued, and every target from before this column reads as not recent, so
-- there is no backfill.
ALTER TABLE public.media_request_targets
    ADD COLUMN IF NOT EXISTS queued_at timestamptz;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.media_request_targets
    DROP COLUMN IF EXISTS queued_at;
-- +goose StatementEnd
