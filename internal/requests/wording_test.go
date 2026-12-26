package requests

import (
	"context"
	"strings"
	"testing"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
)

func protoWording(label, detail string) *pluginv1.RequestStatusWording {
	return &pluginv1.RequestStatusWording{Label: label, Detail: detail}
}

// A plugin's wording is kept when it passes the SDK's rules, and dropped whole
// when it does not: it is untrusted text that clients show to requesters.
func TestWordingFromProto(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   *pluginv1.RequestStatusWording
		want StatusWording
	}{
		{"none", nil, StatusWording{}},
		{"label and detail", protoWording("Searching", "Looking for a release"), StatusWording{"Searching", "Looking for a release"}},
		{"label only", protoWording("Searching", ""), StatusWording{Label: "Searching"}},
		{"exactly at the limits", protoWording(strings.Repeat("é", 24), strings.Repeat("x", 140)),
			StatusWording{strings.Repeat("é", 24), strings.Repeat("x", 140)}},
		{"label too long", protoWording(strings.Repeat("x", 25), "ok"), StatusWording{}},
		{"detail too long", protoWording("Searching", strings.Repeat("x", 141)), StatusWording{}},
		{"detail without a label", protoWording("", "Looking"), StatusWording{}},
		{"surrounding space", protoWording(" Searching", ""), StatusWording{}},
		{"line break", protoWording("Searching", "a\nb"), StatusWording{}},
		{"control character", protoWording("Sear\x00ching", ""), StatusWording{}},
		{"unicode line separator", protoWording("Search ing", ""), StatusWording{}},
		{"bidi override in label", protoWording("Sear\u202eching", ""), StatusWording{}},
		{"bidi isolate in detail", protoWording("Searching", "a\u2066b"), StatusWording{}},
		{"zero width space in label", protoWording("Sear\u200bching", ""), StatusWording{}},
		{"zero width joiner in detail", protoWording("Searching", "a\u200db"), StatusWording{}},
		{"byte order mark in label", protoWording("Sear\ufeffching", ""), StatusWording{}},
		// Markup is plain text: it passes through unchanged and clients never
		// render it as HTML.
		{"markup is kept as text", protoWording("<b>Hi</b>", "[a](b)"), StatusWording{"<b>Hi</b>", "[a](b)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wordingFromProto(tc.in); got != tc.want {
				t.Fatalf("wordingFromProto = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestPluginRouterProviderKeepsWording(t *testing.T) {
	fc := &fakeRouterClient{
		fulfilled: []*pluginv1.FulfillmentTarget{
			{Quality: "1080p", ConnectionId: "c1", ExternalId: "7", Status: "queued", Wording: protoWording("In the queue", "3rd of 5")},
			{Quality: "2160p", ConnectionId: "c1", ExternalId: "8", Status: "queued", Wording: protoWording(strings.Repeat("x", 30), "")},
		},
		statuses: []*pluginv1.TargetStatus{
			{Quality: "1080p", ConnectionId: "c1", Status: "downloading", Wording: protoWording("Grabbing", "Two sources")},
			{Quality: "2160p", ConnectionId: "c1", Status: "downloading"},
		},
	}
	p := NewPluginRouterProvider(fakeRouterResolver{c: fc})
	conns := []ResolvedRouterConnection{{ID: "c1", BaseURL: "http://r", APIKey: "k"}}
	targets, _, err := p.Fulfill(context.Background(), 1, "arr", Request{MediaType: MediaTypeMovie, TMDBID: 42, Title: "X"}, []Quality{Quality1080p, Quality2160p}, conns)
	if err != nil {
		t.Fatalf("Fulfill: %v", err)
	}
	if targets[0].Wording != (StatusWording{"In the queue", "3rd of 5"}) || !targets[1].Wording.Empty() {
		t.Fatalf("fulfilled wording = %+v / %+v, want the valid one kept and the over-long one dropped", targets[0].Wording, targets[1].Wording)
	}
	statuses, err := p.CheckStatus(context.Background(), 1, "arr", Request{}, nil, conns)
	if err != nil {
		t.Fatalf("CheckStatus: %v", err)
	}
	if statuses[0].Wording != (StatusWording{"Grabbing", "Two sources"}) || !statuses[1].Wording.Empty() {
		t.Fatalf("status wording = %+v / %+v", statuses[0].Wording, statuses[1].Wording)
	}
}

func wordingFixture(t *testing.T, status Status, w StatusWording) (*Service, *fakeStore, []Target) {
	t.Helper()
	store := newFakeStore()
	store.integrations = []Integration{routerInst("router-1")}
	store.requests["r1"] = &Request{ID: "r1", MediaType: MediaTypeMovie, TMDBID: 550, Status: status, Outcome: OutcomeActive}
	seedDownloadTarget(t, store, "r1", "router-1", Quality1080p, status, nil)
	targets, _ := store.ListTargets(context.Background(), "r1")
	if !w.Empty() {
		if err := store.UpdateTargetWording(context.Background(), targets[0].ID, w); err != nil {
			t.Fatal(err)
		}
		store.wordingWrites = nil
		targets, _ = store.ListTargets(context.Background(), "r1")
	}
	return newTestService(store), store, targets
}

func applyWording(t *testing.T, svc *Service, store *fakeStore, targets []Target, st RouterTargetStatus) Target {
	t.Helper()
	st.Quality, st.ConnectionID = Quality1080p, "router-1"
	if _, err := svc.applyTargetStatuses(context.Background(), newCompletionCheck(*store.requests["r1"], nil), targets, []RouterTargetStatus{st}); err != nil {
		t.Fatalf("applyTargetStatuses: %v", err)
	}
	got, _ := store.ListTargets(context.Background(), "r1")
	return got[0]
}

// Wording is stored, rewritten when it changes, left alone (no write) when it
// does not, and cleared once the plugin stops sending it.
func TestApplyTargetStatusesStoresUpdatesAndClearsWording(t *testing.T) {
	svc, store, targets := wordingFixture(t, StatusQueued, StatusWording{})
	first := StatusWording{"Searching", "Looking for a release"}

	got := applyWording(t, svc, store, targets, RouterTargetStatus{Status: StatusQueued, Wording: first})
	if got.Wording != first || len(store.wordingWrites) != 1 {
		t.Fatalf("after first report: wording %+v, writes %d; want it stored once", got.Wording, len(store.wordingWrites))
	}
	// Same words again: no write.
	targets, _ = store.ListTargets(context.Background(), "r1")
	applyWording(t, svc, store, targets, RouterTargetStatus{Status: StatusQueued, Wording: first})
	if len(store.wordingWrites) != 1 {
		t.Fatalf("writes = %d after an unchanged report, want 1", len(store.wordingWrites))
	}
	// New words with the same status (and no status change to carry them).
	second := StatusWording{"Grabbing", "Two sources"}
	targets, _ = store.ListTargets(context.Background(), "r1")
	got = applyWording(t, svc, store, targets, RouterTargetStatus{Status: StatusQueued, Wording: second})
	if got.Wording != second {
		t.Fatalf("wording = %+v, want %+v", got.Wording, second)
	}
	// Moves to downloading with new words.
	third := StatusWording{"Downloading", ""}
	targets, _ = store.ListTargets(context.Background(), "r1")
	got = applyWording(t, svc, store, targets, RouterTargetStatus{Status: StatusDownloading, Wording: third})
	if got.Status != StatusDownloading || got.Wording != third {
		t.Fatalf("target = %s %+v, want downloading with %+v", got.Status, got.Wording, third)
	}
	// The plugin stops sending wording.
	targets, _ = store.ListTargets(context.Background(), "r1")
	got = applyWording(t, svc, store, targets, RouterTargetStatus{Status: StatusDownloading})
	if !got.Wording.Empty() {
		t.Fatalf("wording = %+v, want it cleared", got.Wording)
	}
}

func TestApplyTargetStatusesDropsWordingWhenTargetFinishes(t *testing.T) {
	svc, store, targets := wordingFixture(t, StatusDownloading, StatusWording{"Grabbing", "Two sources"})
	got := applyWording(t, svc, store, targets, RouterTargetStatus{Status: StatusCompleted, Wording: StatusWording{"Done?", ""}})
	if got.Status != StatusCompleted || !got.Wording.Empty() {
		t.Fatalf("target = %s %+v, want completed with no wording", got.Status, got.Wording)
	}
}

func TestRequestWordingPicksLiveTargets(t *testing.T) {
	a, b := StatusWording{Label: "A"}, StatusWording{Label: "B"}
	for _, tc := range []struct {
		name    string
		targets []Target
		want    StatusWording
	}{
		{"none", []Target{{Status: StatusQueued}}, StatusWording{}},
		{"queued target", []Target{{Status: StatusQueued, Wording: a}}, a},
		{"downloading beats queued", []Target{{Status: StatusQueued, Wording: a}, {Status: StatusDownloading, Wording: b}}, b},
		{"first live with words wins", []Target{{Status: StatusDownloading}, {Status: StatusDownloading, Wording: a}}, a},
		{"finished targets never show it", []Target{{Status: StatusCompleted, Wording: a}, {Status: StatusFailed, Wording: b}}, StatusWording{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := (&Request{Targets: tc.targets}).Wording(); got != tc.want {
				t.Fatalf("Wording() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// Wording ages out with the download progress it sat beside, when the plugin
// stops answering for the target; a single missed poll keeps it.
func TestUnansweredTargetWordingClearsWhenProgressGoesStale(t *testing.T) {
	for _, tc := range []struct {
		name      string
		age       time.Duration
		wantWords bool
	}{
		{"one missed poll keeps it", time.Minute, true},
		{"stale progress clears it", staleDownloadProgress + time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			store.integrations = []Integration{routerInst("router-1")}
			svc := newTestService(store)
			store.requests["r1"] = &Request{ID: "r1", MediaType: MediaTypeMovie, TMDBID: 550, Status: StatusDownloading, Outcome: OutcomeActive}
			seedDownloadTarget(t, store, "r1", "router-1", Quality1080p, StatusDownloading,
				&DownloadProgress{Phase: DownloadPhaseDownloading, BytesTotal: 1000, BytesLeft: 900, Downloads: 1, UpdatedAt: svc.now().Add(-tc.age)})
			targets, _ := store.ListTargets(context.Background(), "r1")
			words := StatusWording{"Grabbing", "Two sources"}
			if err := store.UpdateTargetWording(context.Background(), targets[0].ID, words); err != nil {
				t.Fatal(err)
			}
			targets, _ = store.ListTargets(context.Background(), "r1")
			if _, err := svc.applyTargetStatuses(context.Background(), newCompletionCheck(*store.requests["r1"], nil), targets, nil); err != nil {
				t.Fatalf("applyTargetStatuses: %v", err)
			}
			got := onlyTarget(t, store, "r1")
			if (got.Wording == words) != tc.wantWords || (!tc.wantWords && !got.Wording.Empty()) {
				t.Fatalf("wording = %+v, want kept = %v", got.Wording, tc.wantWords)
			}
		})
	}
}

type fakeRouterClient struct {
	lastReq        *pluginv1.FulfillRequest
	lastCheckReq   *pluginv1.CheckStatusRequest
	statuses       []*pluginv1.TargetStatus
	optionsByField map[string]*pluginv1.ConfigOptionList
	validateResp   *pluginv1.ValidateResponse
	// fulfilled, when set, replaces Fulfill's one canned target.
	fulfilled []*pluginv1.FulfillmentTarget
}

func (f *fakeRouterClient) Fulfill(_ context.Context, req *pluginv1.FulfillRequest) (*pluginv1.FulfillResponse, error) {
	f.lastReq = req
	if f.fulfilled != nil {
		return &pluginv1.FulfillResponse{Targets: f.fulfilled}, nil
	}
	return &pluginv1.FulfillResponse{Targets: []*pluginv1.FulfillmentTarget{
		{Quality: "1080p", ConnectionId: "c1", ExternalId: "7", Status: "queued"},
	}}, nil
}
func (f *fakeRouterClient) CheckStatus(_ context.Context, req *pluginv1.CheckStatusRequest) (*pluginv1.CheckStatusResponse, error) {
	f.lastCheckReq = req
	return &pluginv1.CheckStatusResponse{Statuses: f.statuses}, nil
}
func (f *fakeRouterClient) ListConfigOptions(context.Context, *pluginv1.ListConfigOptionsRequest) (*pluginv1.ListConfigOptionsResponse, error) {
	return &pluginv1.ListConfigOptionsResponse{OptionsByField: f.optionsByField}, nil
}
func (f *fakeRouterClient) TestConnection(context.Context, *pluginv1.TestConnectionRequest) (*pluginv1.TestConnectionResponse, error) {
	return &pluginv1.TestConnectionResponse{Ok: true}, nil
}
func (f *fakeRouterClient) Validate(context.Context, *pluginv1.ValidateRequest) (*pluginv1.ValidateResponse, error) {
	return f.validateResp, nil
}

type fakeRouterResolver struct{ c RouterClient }

func (r fakeRouterResolver) RequestRouterClient(context.Context, int, string) (RouterClient, error) {
	return r.c, nil
}

// seedDownloadTarget stores an active request with one target on connection.
func seedDownloadTarget(t *testing.T, store *fakeStore, requestID, connection string, quality Quality, status Status, download *DownloadProgress) Target {
	t.Helper()
	if store.requests[requestID] == nil {
		store.requests[requestID] = &Request{ID: requestID, MediaType: MediaTypeMovie, TMDBID: 550, Status: status, Outcome: OutcomeActive}
	}
	target, err := store.CreateTarget(context.Background(), Target{
		RequestID: requestID, IntegrationID: connection, Quality: quality, Status: status, ExternalID: "123", Download: download,
	})
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}
	return target
}

func onlyTarget(t *testing.T, store *fakeStore, requestID string) Target {
	t.Helper()
	targets, _ := store.ListTargets(context.Background(), requestID)
	if len(targets) != 1 {
		t.Fatalf("targets = %+v, want one", targets)
	}
	return targets[0]
}
