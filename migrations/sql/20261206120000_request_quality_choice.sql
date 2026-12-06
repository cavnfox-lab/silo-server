-- +goose Up
-- +goose StatementBegin
-- When on, a requester whose playback ceiling allows 4K picks one quality per
-- request (1080p or 2160p) instead of getting HD plus an automatic 4K copy.
-- Off keeps the behavior from before the choice existed.
ALTER TABLE public.request_settings
    ADD COLUMN IF NOT EXISTS quality_choice boolean NOT NULL DEFAULT false;

-- The one quality a request was made for. NULL is every request made without
-- a choice (all rows from before this column, and any request made while the
-- setting was off): its qualities still follow the requester's ceiling and
-- the force_dual_quality setting.
ALTER TABLE public.media_requests
    ADD COLUMN IF NOT EXISTS quality text
        CONSTRAINT media_requests_quality_check CHECK (quality IN ('1080p', '2160p'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.media_requests DROP COLUMN IF EXISTS quality;
ALTER TABLE public.request_settings DROP COLUMN IF EXISTS quality_choice;
-- +goose StatementEnd
