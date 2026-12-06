-- +goose Up
-- +goose StatementBegin
-- The words a request router plugin sends with a target's status (a label and
-- a detail, request_router status wording), kept while the target is queued
-- or downloading and cleared when it finishes or the plugin stops sending
-- them. The limits are the plugin SDK's: 24 and 140 characters. Empty means
-- the plugin sent none, and every target from before these columns has none.
ALTER TABLE public.media_request_targets
    ADD COLUMN IF NOT EXISTS wording_label text NOT NULL DEFAULT ''
        CONSTRAINT media_request_targets_wording_label_check CHECK (char_length(wording_label) <= 24),
    ADD COLUMN IF NOT EXISTS wording_detail text NOT NULL DEFAULT ''
        CONSTRAINT media_request_targets_wording_detail_check CHECK (char_length(wording_detail) <= 140);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.media_request_targets
    DROP COLUMN IF EXISTS wording_detail,
    DROP COLUMN IF EXISTS wording_label;
-- +goose StatementEnd
