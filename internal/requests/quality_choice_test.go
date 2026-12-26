package requests

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func qualityChoiceStore(choice, forceDual bool) *fakeStore {
	store := newFakeStore()
	store.settings.RequestsEnabled = true
	store.settings.QualityChoice = choice
	store.settings.ForceDualQuality = forceDual
	return store
}

// allowedFor runs allowedQualities for a request stored with the given choice.
func allowedFor(t *testing.T, store *fakeStore, ceiling string, stored Quality) []Quality {
	t.Helper()
	svc := newTestService(store)
	svc.SetEntitlementResolver(fixedCeiling{q: ceiling})
	got, _ := svc.allowedQualities(context.Background(), Request{ID: "r1", RequestedByUserID: 7, Quality: stored}, store.settings)
	return got
}

func TestAllowedQualitiesChoice(t *testing.T) {
	for _, tc := range []struct {
		name      string
		forceDual bool
		ceiling   string
		stored    Quality
		want      []Quality
	}{
		{"no choice, 4K ceiling: today's HD plus 4K", false, "", "", []Quality{Quality1080p, Quality2160p}},
		{"no choice, HD ceiling: HD only", false, "1080p", "", []Quality{Quality1080p}},
		{"1080p choice, 4K ceiling: one 1080p", false, "", Quality1080p, []Quality{Quality1080p}},
		{"2160p choice: exactly 2160p", false, "", Quality2160p, []Quality{Quality2160p}},
		{"2160p choice falls back to 1080p after the ceiling drops", false, "1080p", Quality2160p, []Quality{Quality1080p}},
		{"force dual outranks a stored choice", true, "1080p", Quality1080p, []Quality{Quality1080p, Quality2160p}},
		{"no choice under force dual: both", true, "1080p", "", []Quality{Quality1080p, Quality2160p}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The setting itself does not matter to a stored row: only the row does.
			got := allowedFor(t, qualityChoiceStore(true, tc.forceDual), tc.ceiling, tc.stored)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("allowed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCreateRequestQuality(t *testing.T) {
	for _, tc := range []struct {
		name       string
		choice     bool
		forceDual  bool
		ceiling    string
		ask        Quality
		want       Quality
		wantFields bool // refused with a quality field error
	}{
		{name: "choice off, none asked: nothing stored", ceiling: "", want: ""},
		{name: "choice off, 1080p asked: refused", ceiling: "", ask: Quality1080p, wantFields: true},
		{name: "choice off, 2160p asked: refused", ceiling: "", ask: Quality2160p, wantFields: true},
		{name: "choice on, none asked: standard", choice: true, ceiling: "", want: Quality1080p},
		{name: "choice on, 1080p", choice: true, ceiling: "", ask: Quality1080p, want: Quality1080p},
		{name: "choice on, 2160p with 4K", choice: true, ceiling: "", ask: Quality2160p, want: Quality2160p},
		{name: "choice on, 2160p without 4K: refused", choice: true, ceiling: "1080p", ask: Quality2160p, wantFields: true},
		{name: "choice on, no 4K, none asked: standard", choice: true, ceiling: "1080p", want: Quality1080p},
		{name: "choice on, junk: refused", choice: true, ceiling: "", ask: "720p", wantFields: true},
		{name: "force dual, none asked: nothing stored", choice: true, forceDual: true, ceiling: "", want: ""},
		{name: "force dual, 2160p asked: refused", choice: true, forceDual: true, ceiling: "", ask: Quality2160p, wantFields: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := qualityChoiceStore(tc.choice, tc.forceDual)
			svc := newTestService(store)
			svc.SetEntitlementResolver(fixedCeiling{q: tc.ceiling})
			input := fightClubInput
			input.Quality = tc.ask
			req, err := svc.CreateRequest(context.Background(), testViewer(7), input)
			if tc.wantFields {
				verr, ok := errors.AsType[*ValidationError](err)
				if !ok || verr.FieldErrors["quality"] == "" {
					t.Fatalf("error = %v, want a quality validation error", err)
				}
				if len(store.created) != 0 {
					t.Fatalf("a refused request was stored")
				}
				return
			}
			if err != nil {
				t.Fatalf("CreateRequest: %v", err)
			}
			if req.Quality != tc.want || store.created[0].Input.Quality != tc.want {
				t.Fatalf("stored quality = %q, want %q", req.Quality, tc.want)
			}
		})
	}
}

func TestCreateRequestQualityRefusesOn4KLookupFailure(t *testing.T) {
	store := qualityChoiceStore(true, false)
	svc := newTestService(store)
	svc.SetEntitlementResolver(failingCeiling{})
	input := fightClubInput
	input.Quality = Quality2160p
	if _, err := svc.CreateRequest(context.Background(), testViewer(7), input); err == nil {
		t.Fatal("a 4K choice went through on an unverified ceiling")
	}
}

func TestWatchlistRequestIsStandardWhenChoiceIsOn(t *testing.T) {
	store := qualityChoiceStore(true, false)
	svc := newTestService(store)
	svc.SetEntitlementResolver(fixedCeiling{q: ""}) // may have 4K, but the watchlist never asks
	input := fightClubInput
	input.Source = SourceWatchlist
	req, err := svc.CreateRequest(context.Background(), testViewer(7), input)
	if err != nil {
		t.Fatalf("CreateRequest: %v", err)
	}
	if req.Quality != Quality1080p {
		t.Fatalf("watchlist request quality = %q, want 1080p", req.Quality)
	}
}

func TestFeatureStatusQualityChoice(t *testing.T) {
	for _, tc := range []struct {
		name      string
		choice    bool
		forceDual bool
		resolver  EntitlementResolver
		want      bool
	}{
		{"on, 4K viewer", true, false, fixedCeiling{q: ""}, true},
		{"on, HD viewer", true, false, fixedCeiling{q: "1080p"}, false},
		{"off, 4K viewer", false, false, fixedCeiling{q: ""}, false},
		{"on but force dual", true, true, fixedCeiling{q: ""}, false},
		{"on, lookup failed", true, false, failingCeiling{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := qualityChoiceStore(tc.choice, tc.forceDual)
			svc := newTestService(store)
			svc.SetEntitlementResolver(tc.resolver)
			status, err := svc.GetFeatureStatus(context.Background(), testViewer(7))
			if err != nil {
				t.Fatalf("GetFeatureStatus: %v", err)
			}
			if status.QualityChoice != tc.want {
				t.Fatalf("QualityChoice = %v, want %v", status.QualityChoice, tc.want)
			}
		})
	}
}

// A chosen quality survives approval, retry and the reconciler: each of them
// resolves the quality from the stored request, never from the ceiling.
func TestChosenQualityIsTheOnlyOneSubmitted(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ceiling string
		stored  Quality
		want    []Quality
	}{
		{"1080p choice, 4K ceiling", "", Quality1080p, []Quality{Quality1080p}},
		{"2160p choice", "", Quality2160p, []Quality{Quality2160p}},
		{"no choice, 4K ceiling: unchanged", "", "", []Quality{Quality1080p, Quality2160p}},
		{"no choice, HD ceiling: unchanged", "1080p", "", []Quality{Quality1080p}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := qualityChoiceStore(true, false)
			store.integrations = []Integration{routerInst("router-1")}
			svc, _ := newRoutedService(store)
			svc.SetEntitlementResolver(fixedCeiling{q: tc.ceiling})
			req := Request{ID: "r1", MediaType: MediaTypeMovie, Status: StatusApproved, Outcome: OutcomeActive, RequestedByUserID: 7, Quality: tc.stored}
			store.requests["r1"] = &req
			// Submit twice: the second run is a retry and must not resend or add a quality.
			for range 2 {
				if _, err := svc.submitApprovedRequest(context.Background(), req, Viewer{UserID: 7, IsAdmin: true}, nil); err != nil {
					t.Fatalf("submit: %v", err)
				}
			}
			targets, _ := store.ListTargets(context.Background(), "r1")
			var got []Quality
			for _, target := range targets {
				got = append(got, target.Quality)
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("targets = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAllowedQualitiesStored4KFailedLookupGrantsNothing(t *testing.T) {
	store := qualityChoiceStore(true, false)
	svc := newTestService(store)
	svc.SetEntitlementResolver(failingCeiling{})
	got, resolved := svc.allowedQualities(context.Background(), Request{ID: "r1", RequestedByUserID: 7, Quality: Quality2160p}, store.settings)
	if !slices.Equal(got, []Quality{Quality1080p}) || resolved {
		t.Fatalf("allowed = %v resolved = %v, want 1080p and unresolved", got, resolved)
	}
}

// A chosen quality that a routing rule skips fails the request with a clear
// message instead of leaving it approved with nothing sent.
func TestSubmitRoutedChosenQualitySkippedFailsVisibly(t *testing.T) {
	store := routingStore(capturedFacts(RoutingFacts{}))
	store.settings.RequestsEnabled = true
	store.settings.QualityChoice = true
	store.routes = []Route{{ID: "fallback", MediaType: MediaTypeMovie, Position: 1000, Name: "Everything else", Enabled: true, IsFallback: true,
		HD: RouteDestination{IntegrationID: "radarr-hd"}, SkipUHD: true}}
	store.requests["r1"].Quality = Quality2160p
	svc, router := newRoutedService(store)
	svc.SetEntitlementResolver(fixedCeiling{q: ""})

	if _, err := svc.submitApprovedRequest(context.Background(), *store.requests["r1"], Viewer{}, nil); err != nil {
		t.Fatalf("submit: %v", err)
	}
	got := store.requests["r1"]
	if got.Outcome != OutcomeFailed || got.LastError != "a routing rule skips 4K for this title" {
		t.Fatalf("request = outcome %q error %q, want failed with the skip message", got.Outcome, got.LastError)
	}
	if len(router.fulfillLog) != 0 {
		t.Fatalf("fulfill calls = %+v, want none", router.fulfillLog)
	}
}

// A stored 4K choice whose requester lost 4K before submission goes out as
// 1080p; the stored choice itself is left alone.
func TestSubmitRoutedStored4KFallsBackWhenCeilingDropped(t *testing.T) {
	store := routingStore(capturedFacts(RoutingFacts{}))
	store.settings.RequestsEnabled = true
	store.settings.QualityChoice = true
	store.requests["r1"].Quality = Quality2160p
	svc, router := newRoutedService(store)
	svc.SetEntitlementResolver(fixedCeiling{q: "1080p"})

	if _, err := svc.submitApprovedRequest(context.Background(), *store.requests["r1"], Viewer{}, nil); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if len(router.fulfillLog) != 1 || router.fulfillLog[0].qualities[0] != Quality1080p {
		t.Fatalf("fulfill calls = %+v, want one 1080p call", router.fulfillLog)
	}
	if store.requests["r1"].Quality != Quality2160p {
		t.Fatalf("stored quality = %q, want it left as chosen", store.requests["r1"].Quality)
	}
}

// failingCeiling is an entitlement resolver whose lookup always errors.
type failingCeiling struct{}

func (failingCeiling) MaxPlaybackQuality(context.Context, int, string) (string, error) {
	return "", errors.New("entitlement lookup failed")
}

func (f *fakeStore) FailSubmission(_ context.Context, id string, leaseUntil time.Time, _ Viewer, message string) (*Request, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	req := f.lookupLocked(id)
	if req == nil {
		return nil, ErrNotFound
	}
	if req.Status != StatusApproved || req.Outcome != OutcomeActive ||
		req.SubmitLeaseUntil == nil || !req.SubmitLeaseUntil.Equal(leaseUntil) {
		return nil, ErrInvalidState
	}
	req.Outcome = OutcomeFailed
	req.SubmitLeaseUntil = nil
	req.LastError = message
	copy := *req
	return &copy, nil
}
