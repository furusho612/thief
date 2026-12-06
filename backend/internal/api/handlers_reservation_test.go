// 対応する要求: FR-33 (AWS の RI と Savings Plans の状況)。
// この層は API ハンドラの入力の組み立て (service の検証と既定値、クエリの伝播)、キャッシュ、
// エラーのマッピングを担保する。取得層と SDK 出力の変換は backend/internal/aws/reservation_test.go
// で検証する。
package api

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	awsinternal "github.com/sfuruya0612/thief/backend/internal/aws"
)

// TestHandleReservationsInvalidService は service が受け付けない値のとき 400 BAD_REQUEST を
// 返し、取得関数を呼ばないことを確認する。
func TestHandleReservationsInvalidService(t *testing.T) {
	s := newTestServer(t)
	called := false
	s.reservationSummary = func(context.Context, awsinternal.ReservationQuery) (awsinternal.ReservationSummary, error) {
		called = true
		return awsinternal.ReservationSummary{}, nil
	}

	r := httptest.NewRequest(http.MethodGet, "/api/aws/profiles/prod/reservations?service=lambda", nil)
	r.SetPathValue("profile", "prod")
	w := httptest.NewRecorder()
	s.handleReservations(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusBadRequest, w.Body.String())
	}
	if got := decodeErrorResponse(t, w).Code; got != "BAD_REQUEST" {
		t.Errorf("code = %q, want BAD_REQUEST", got)
	}
	if called {
		t.Error("reservationSummary was called for an invalid service")
	}
}

// TestHandleReservationsDefaultsToEC2 は service を指定しないとき ec2 で取得することを確認する。
func TestHandleReservationsDefaultsToEC2(t *testing.T) {
	s := newTestServer(t)
	var gotService string
	s.reservationSummary = func(_ context.Context, q awsinternal.ReservationQuery) (awsinternal.ReservationSummary, error) {
		gotService = string(q.Service)
		return awsinternal.ReservationSummary{Service: string(q.Service)}, nil
	}

	r := httptest.NewRequest(http.MethodGet, "/api/aws/profiles/prod/reservations", nil)
	r.SetPathValue("profile", "prod")
	w := httptest.NewRecorder()
	s.handleReservations(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusOK, w.Body.String())
	}
	if gotService != "ec2" {
		t.Errorf("service = %q, want ec2", gotService)
	}
}

// TestHandleReservationsReturnsInjectedSummary はハンドラが取得関数へパスとクエリの値を
// すべて渡し、その結果を JSON で返すことを確認する。2 回目の取得はキャッシュから返り、
// 取得関数を再度呼ばない。
func TestHandleReservationsReturnsInjectedSummary(t *testing.T) {
	want := awsinternal.ReservationSummary{
		StartTime: "2026-11-01",
		EndTime:   "2026-12-01",
		Service:   "rds",
		Coverage: []awsinternal.ReservationCoverageResource{{
			TimePeriod:              "2026-11-01",
			CoverageHoursPercentage: 40,
			OnDemandHours:           10,
			ReservedHours:           30,
			TotalRunningHours:       40,
			OnDemandCost:            1.25,
		}},
		Utilization: []awsinternal.ReservationUtilizationResource{{
			TimePeriod:            "2026-11-01",
			UtilizationPercentage: 75,
			PurchasedHours:        30,
			TotalActualHours:      22.5,
			UnusedHours:           7.5,
			NetRISavings:          4.2,
		}},
		ReservedInstances: []awsinternal.ReservedInstanceResource{},
	}

	s := newTestServer(t)
	calls := 0
	var gotProfile, gotRegion, gotService, gotStart, gotEnd, gotGranularity string
	s.reservationSummary = func(_ context.Context, q awsinternal.ReservationQuery) (awsinternal.ReservationSummary, error) {
		calls++
		gotProfile, gotRegion, gotService, gotStart, gotEnd, gotGranularity = q.Profile, q.Region, string(q.Service), q.Start, q.End, q.Granularity
		return want, nil
	}

	do := func(t *testing.T) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet,
			"/api/aws/profiles/prod/reservations?region=ap-northeast-1&service=rds&start=2026-11-01&end=2026-12-01&granularity=MONTHLY", nil)
		r.SetPathValue("profile", "prod")
		w := httptest.NewRecorder()
		s.handleReservations(w, r)
		return w
	}

	first := do(t)
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", first.Code, http.StatusOK, first.Body.String())
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if gotProfile != "prod" || gotRegion != "ap-northeast-1" || gotService != "rds" ||
		gotStart != "2026-11-01" || gotEnd != "2026-12-01" || gotGranularity != "MONTHLY" {
		t.Errorf("args = (%q, %q, %q, %q, %q, %q), want (prod, ap-northeast-1, rds, 2026-11-01, 2026-12-01, MONTHLY)",
			gotProfile, gotRegion, gotService, gotStart, gotEnd, gotGranularity)
	}

	var got awsinternal.ReservationSummary
	if err := json.Unmarshal(first.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("body mismatch (-want +got):\n%s", diff)
	}

	second := do(t)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want %d (body=%s)", second.Code, http.StatusOK, second.Body.String())
	}
	if calls != 1 {
		t.Errorf("calls = %d after the second request, want 1 (cache hit)", calls)
	}
	if got := second.Header().Get("X-Cache-Status"); got != "HIT" {
		t.Errorf("X-Cache-Status = %q, want HIT", got)
	}
	if diff := cmp.Diff(first.Body.String(), second.Body.String()); diff != "" {
		t.Errorf("cached body differs from the first response (-first +second):\n%s", diff)
	}
}

// TestHandleSavingsPlansReturnsInjectedSummary は Savings Plans のハンドラが取得関数へ
// プロファイルと期間を渡し、その結果を JSON で返すことを確認する。2 回目はキャッシュから返る。
func TestHandleSavingsPlansReturnsInjectedSummary(t *testing.T) {
	want := awsinternal.SavingsPlansSummary{
		StartTime: "2026-11-01",
		EndTime:   "2026-12-01",
		Coverage: []awsinternal.SavingsPlansCoverageResource{{
			Service:                    "Amazon EC2",
			TimePeriod:                 "2026-11-01",
			CoveragePercentage:         50,
			SpendCoveredBySavingsPlans: 12.5,
			OnDemandCost:               25,
			TotalCost:                  37.5,
		}},
		Utilization: awsinternal.SavingsPlansUtilizationResource{
			UtilizationPercentage: 80,
			TotalCommitment:       100,
			UsedCommitment:        80,
			UnusedCommitment:      20,
			NetSavings:            5.5,
		},
		SavingsPlans: []awsinternal.SavingsPlanResource{},
	}

	s := newTestServer(t)
	calls := 0
	var gotProfile, gotStart, gotEnd string
	s.savingsPlansSummary = func(_ context.Context, profile, start, end string) (awsinternal.SavingsPlansSummary, error) {
		calls++
		gotProfile, gotStart, gotEnd = profile, start, end
		return want, nil
	}

	do := func(t *testing.T) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet,
			"/api/aws/profiles/prod/savings-plans?start=2026-11-01&end=2026-12-01", nil)
		r.SetPathValue("profile", "prod")
		w := httptest.NewRecorder()
		s.handleSavingsPlans(w, r)
		return w
	}

	first := do(t)
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", first.Code, http.StatusOK, first.Body.String())
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if gotProfile != "prod" || gotStart != "2026-11-01" || gotEnd != "2026-12-01" {
		t.Errorf("args = (%q, %q, %q), want (prod, 2026-11-01, 2026-12-01)", gotProfile, gotStart, gotEnd)
	}

	var got awsinternal.SavingsPlansSummary
	if err := json.Unmarshal(first.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("body mismatch (-want +got):\n%s", diff)
	}

	second := do(t)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want %d (body=%s)", second.Code, http.StatusOK, second.Body.String())
	}
	if calls != 1 {
		t.Errorf("calls = %d after the second request, want 1 (cache hit)", calls)
	}
	if got := second.Header().Get("X-Cache-Status"); got != "HIT" {
		t.Errorf("X-Cache-Status = %q, want HIT", got)
	}
}

// TestReservationCacheKeyDistinctPerField は、応答内容を左右する条件を 1 つだけ変えたときに
// キャッシュキーが必ず変わることを確認する。
func TestReservationCacheKeyDistinctPerField(t *testing.T) {
	const (
		profile     = "prod"
		region      = "ap-northeast-1"
		service     = awsinternal.ReservationServiceEC2
		start       = "2026-11-01"
		end         = "2026-12-01"
		granularity = "DAILY"
	)
	baseReservationKey := reservationCacheKey(profile, region, service, start, end, granularity)
	baseSavingsKey := savingsPlansCacheKey(profile, start, end)

	keys := map[string]string{baseReservationKey: "reservation base", baseSavingsKey: "savings base"}

	tests := []struct {
		name string
		key  string
	}{
		{name: "reservation profile", key: reservationCacheKey("stg", region, service, start, end, granularity)},
		{name: "reservation region", key: reservationCacheKey(profile, "us-east-1", service, start, end, granularity)},
		{name: "reservation service", key: reservationCacheKey(profile, region, awsinternal.ReservationServiceRDS, start, end, granularity)},
		{name: "reservation start", key: reservationCacheKey(profile, region, service, "2026-10-01", end, granularity)},
		{name: "reservation end", key: reservationCacheKey(profile, region, service, start, "2026-12-31", granularity)},
		{name: "reservation granularity", key: reservationCacheKey(profile, region, service, start, end, "MONTHLY")},
		{name: "savings profile", key: savingsPlansCacheKey("stg", start, end)},
		{name: "savings start", key: savingsPlansCacheKey(profile, "2026-10-01", end)},
		{name: "savings end", key: savingsPlansCacheKey(profile, start, "2026-12-31")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.key == baseReservationKey || tt.key == baseSavingsKey {
				t.Fatalf("cache key did not change when %s changed (key=%q)", tt.name, tt.key)
			}
			if prev, ok := keys[tt.key]; ok {
				t.Fatalf("cache key collision between %q and %q (key=%q)", prev, tt.name, tt.key)
			}
			keys[tt.key] = tt.name
		})
	}
}

// TestReservationHandlersSSOTokenExpired は SSO トークンが期限切れのとき、両方のエンドポイントが
// 401 と SSO_TOKEN_EXPIRED を返すことを確認する。AWS SDK は HOME 配下の ~/.aws を読むため、
// t.Setenv で期限切れトークンの fixture を注入する (このため t.Parallel とは併用できない)。
func TestReservationHandlersSSOTokenExpired(t *testing.T) {
	const (
		profile  = "sso-expired"
		startURL = "https://example.awsapps.com/start"
	)
	home := t.TempDir()
	writeFile := func(rel, content string) string {
		t.Helper()
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
		return path
	}

	configPath := writeFile(".aws/config", `[profile `+profile+`]
sso_start_url = `+startURL+`
sso_region = us-east-1
sso_account_id = 111111111111
sso_role_name = ReadOnly
region = ap-northeast-1
`)
	sum := sha1.Sum([]byte(startURL))
	writeFile(
		filepath.Join(".aws", "sso", "cache", hex.EncodeToString(sum[:])+".json"),
		`{"startUrl": "`+startURL+`", "region": "us-east-1",`+
			` "accessToken": "REDACTED", "expiresAt": "2020-01-02T03:04:05Z"}`,
	)
	t.Setenv("HOME", home)
	t.Setenv("AWS_CONFIG_FILE", configPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(home, ".aws", "credentials"))

	tests := []struct {
		name   string
		path   string
		handle func(s *Server, w http.ResponseWriter, r *http.Request)
	}{
		{
			name:   "reservations",
			path:   "/api/aws/profiles/" + profile + "/reservations?service=ec2",
			handle: (*Server).handleReservations,
		},
		{
			name:   "savings plans",
			path:   "/api/aws/profiles/" + profile + "/savings-plans",
			handle: (*Server).handleSavingsPlans,
		},
		{
			name:   "reservation recommendations",
			path:   "/api/aws/profiles/" + profile + "/reservations/recommendations?service=ec2",
			handle: (*Server).handleReservationRecommendations,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			// エラーの分類は実装の取得関数を通して確認する。期限切れは資格情報の解決段階で
			// 検出されるため、AWS への実リクエストは発生しない。
			s.reservationSummary = awsinternal.GetReservationSummary
			s.savingsPlansSummary = awsinternal.GetSavingsPlansSummary
			s.reservationRecommendations = awsinternal.GetReservationRecommendations

			r := httptest.NewRequest(http.MethodGet, tt.path, nil)
			r.SetPathValue("profile", profile)
			w := httptest.NewRecorder()
			tt.handle(s, w, r)

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusUnauthorized, w.Body.String())
			}
			if got := decodeErrorResponse(t, w).Code; got != "SSO_TOKEN_EXPIRED" {
				t.Errorf("code = %q, want SSO_TOKEN_EXPIRED", got)
			}
		})
	}
}
