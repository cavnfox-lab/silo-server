package requests

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A queued target is listed while it was sent (queued_at) inside the window,
// however recently its status changed, and the one never asked about heads the
// batch. The tests that follow need a database; they skip without
// SILO_TEST_DATABASE_URL.
func TestListDownloadingRequestsRecentQueuedDatabase(t *testing.T) {
	repo, pool := lifecycleTestRepository(t)
	ctx := t.Context()
	for i, id := range []string{"rq-new", "rq-old", "rq-never", "rq-checked", "rq-moved"} {
		insertLifecycleRequest(t, repo, id, 1, 700+i, StatusQueued)
	}
	// Sent just now: CreateTarget stamps queued_at, and nothing was asked yet.
	addDownloadTestTarget(t, repo, pool, "rq-new", Quality1080p, StatusQueued, "")
	addDownloadTestTarget(t, repo, pool, "rq-checked", Quality1080p, StatusQueued, "")
	old := addDownloadTestTarget(t, repo, pool, "rq-old", Quality1080p, StatusQueued, "")
	never := addDownloadTestTarget(t, repo, pool, "rq-never", Quality1080p, StatusQueued, "")
	moved := addDownloadTestTarget(t, repo, pool, "rq-moved", Quality1080p, StatusQueued, "")
	// Sent two hours ago.
	if _, err := pool.Exec(ctx, `UPDATE media_request_targets SET queued_at = now() - interval '2 hours' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	// A target from before queued_at existed, never sent as queued.
	if _, err := pool.Exec(ctx, `UPDATE media_request_targets SET queued_at = NULL WHERE id = $1`, never.ID); err != nil {
		t.Fatal(err)
	}
	// Sent two hours ago, but its status changed just now: still not recent.
	if _, err := pool.Exec(ctx, `UPDATE media_request_targets SET queued_at = now() - interval '2 hours', updated_at = now() WHERE id = $1`, moved.ID); err != nil {
		t.Fatal(err)
	}
	// One recent target was asked about a minute ago, so it sorts after the
	// one never asked about.
	if _, err := pool.Exec(ctx, `
		UPDATE media_request_targets SET download_checked_at = now() - interval '1 minute'
		WHERE request_id = 'rq-checked'`); err != nil {
		t.Fatal(err)
	}

	got, err := repo.ListDownloadingRequests(ctx, 10, time.Now().Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if ids, want := requestIDs(got), []string{"rq-new", "rq-checked"}; !slices.Equal(ids, want) {
		t.Fatalf("recently queued requests = %v, want %v", ids, want)
	}
}

func TestUpdateTargetWordingChangedAndLiveOnlyDatabase(t *testing.T) {
	repo, pool := lifecycleTestRepository(t)
	ctx := t.Context()
	insertLifecycleRequest(t, repo, "wd-a", 1, 801, StatusQueued)
	insertLifecycleRequest(t, repo, "wd-b", 1, 802, StatusCompleted)
	live := addDownloadTestTarget(t, repo, pool, "wd-a", Quality1080p, StatusQueued, "")
	done := addDownloadTestTarget(t, repo, pool, "wd-b", Quality1080p, StatusCompleted, "")
	words := StatusWording{Label: "Searching", Detail: "Looking for a release"}

	row := func(id int64) (xmin string, got StatusWording) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT xmin::text, wording_label, wording_detail FROM media_request_targets WHERE id = $1`, id).
			Scan(&xmin, &got.Label, &got.Detail); err != nil {
			t.Fatal(err)
		}
		return xmin, got
	}

	if err := repo.UpdateTargetWording(ctx, live.ID, words); err != nil {
		t.Fatal(err)
	}
	firstWrite, got := row(live.ID)
	if got != words {
		t.Fatalf("wording = %+v, want %+v", got, words)
	}
	// The same words again write nothing: the row version does not move.
	if err := repo.UpdateTargetWording(ctx, live.ID, words); err != nil {
		t.Fatal(err)
	}
	if again, _ := row(live.ID); again != firstWrite {
		t.Fatalf("an unchanged wording rewrote the row (xmin %s -> %s)", firstWrite, again)
	}
	// Clearing is a change.
	if err := repo.UpdateTargetWording(ctx, live.ID, StatusWording{}); err != nil {
		t.Fatal(err)
	}
	if _, got := row(live.ID); !got.Empty() {
		t.Fatalf("wording = %+v, want it cleared", got)
	}
	// A finished target is never written.
	if err := repo.UpdateTargetWording(ctx, done.ID, words); err != nil {
		t.Fatal(err)
	}
	if _, got := row(done.ID); !got.Empty() {
		t.Fatalf("finished target's wording = %+v, want none", got)
	}
}

func TestMarkTargetDownloadCheckedQueuedWithoutProgressDatabase(t *testing.T) {
	repo, pool := lifecycleTestRepository(t)
	ctx := t.Context()
	insertLifecycleRequest(t, repo, "mk-a", 1, 811, StatusQueued)
	insertLifecycleRequest(t, repo, "mk-b", 1, 812, StatusCompleted)
	queued := addDownloadTestTarget(t, repo, pool, "mk-a", Quality1080p, StatusQueued, "")
	done := addDownloadTestTarget(t, repo, pool, "mk-b", Quality1080p, StatusCompleted, "")

	checked := func(id int64) (stamped bool, hasProgress bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT download_checked_at IS NOT NULL, download_phase IS NOT NULL FROM media_request_targets WHERE id = $1`, id).
			Scan(&stamped, &hasProgress); err != nil {
			t.Fatal(err)
		}
		return stamped, hasProgress
	}
	if err := repo.MarkTargetDownloadChecked(ctx, queued.ID); err != nil {
		t.Fatal(err)
	}
	if stamped, progress := checked(queued.ID); !stamped || progress {
		t.Fatalf("queued target stamped = %v, progress = %v; want stamped with no progress", stamped, progress)
	}
	if err := repo.MarkTargetDownloadChecked(ctx, done.ID); err != nil {
		t.Fatal(err)
	}
	if stamped, _ := checked(done.ID); stamped {
		t.Fatal("a finished target was stamped")
	}
}

func TestQualityChoiceStoredDatabase(t *testing.T) {
	repo, pool := lifecycleTestRepository(t)
	ctx := t.Context()

	settings, err := repo.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.QualityChoice {
		t.Fatal("quality_choice defaults to on, want off")
	}
	settings.QualityChoice = true
	saved, err := repo.UpdateSettingsConditional(ctx, settings, settings.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.QualityChoice {
		t.Fatalf("saved settings = %+v, want quality_choice on", saved)
	}
	if reread, err := repo.GetSettings(ctx); err != nil || !reread.QualityChoice {
		t.Fatalf("reread settings = %+v, %v; want quality_choice on", reread, err)
	}
	// The frozen v1 write does not carry the choice, so it keeps the stored one.
	if kept, err := repo.UpdateSettings(ctx, saved); err != nil || !kept.QualityChoice {
		t.Fatalf("v1 write = %+v, %v; want quality_choice kept on", kept, err)
	}

	withQuality, err := repo.CreateRequest(ctx, CreateRequestRecord{
		ID:        "q-chosen",
		Input:     CreateRequestInput{MediaType: MediaTypeMovie, TMDBID: 901, Title: "Chosen", Quality: Quality2160p},
		Status:    StatusApproved,
		Outcome:   OutcomeActive,
		Requester: Viewer{UserID: 1, ProfileID: "profile"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if withQuality.Quality != Quality2160p {
		t.Fatalf("created quality = %q, want 2160p", withQuality.Quality)
	}
	noChoice := insertLifecycleRequest(t, repo, "q-none", 1, 902, StatusApproved)
	if noChoice.Quality != "" {
		t.Fatalf("created quality = %q, want none", noChoice.Quality)
	}
	var stored, unset bool
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT quality = '2160p' FROM media_requests WHERE id = 'q-chosen'),
		       (SELECT quality IS NULL FROM media_requests WHERE id = 'q-none')`).Scan(&stored, &unset); err != nil {
		t.Fatal(err)
	}
	if !stored || !unset {
		t.Fatalf("stored 2160p = %v, NULL when unchosen = %v; want both", stored, unset)
	}
}

func addDownloadTestTarget(t *testing.T, repo *Repository, pool *pgxpool.Pool, requestID string, quality Quality, status Status, refreshedAgo string) Target {
	t.Helper()
	ctx := t.Context()
	target, err := repo.CreateTarget(ctx, Target{RequestID: requestID, Quality: quality, Status: status})
	if err != nil {
		t.Fatal(err)
	}
	if refreshedAgo == "" {
		return target
	}
	if _, err := pool.Exec(ctx, `
		UPDATE media_request_targets
		SET download_phase = 'downloading', download_bytes_total = 1, download_bytes_left = 1,
		    download_count = 1, download_updated_at = now() - $2::interval,
		    download_checked_at = now() - $2::interval
		WHERE id = $1`, target.ID, refreshedAgo); err != nil {
		t.Fatal(err)
	}
	return target
}

func requestIDs(reqs []*Request) []string {
	ids := make([]string, 0, len(reqs))
	for _, req := range reqs {
		ids = append(ids, req.ID)
	}
	return ids
}
