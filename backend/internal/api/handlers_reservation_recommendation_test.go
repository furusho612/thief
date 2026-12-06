// 対応する要求: FR-33 (AWS の RI と Savings Plans の状況)。
// この層は RI の購入推奨の API ハンドラの入力の組み立て (service の検証と既定値、
// 対象期間、予約期間、支払い方式の検証と伝播)、キャッシュ、エラーのマッピングを担保する。
// 取得層と SDK 出力の変換は backend/internal/aws/reservation_recommendation_test.go で検証する。
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	awsinternal "github.com/sfuruya0612/thief/backend/internal/aws"
)

// TestHandleReservationRecommendationsInvalidParams はサービス、対象期間、予約期間、
// 支払い方式のいずれかが受け付けない値のとき 400 BAD_REQUEST を返し、取得関数を呼ばないことを
// 確認する。
func TestHandleReservationRecommendationsInvalidParams(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{name: "service", query: "service=lambda"},
		{name: "lookback", query: "service=ec2&lookback=NINETY_DAYS"},
		{name: "term", query: "service=ec2&term=FIVE_YEARS"},
		{name: "payment", query: "service=ec2&payment=SOME_UPFRONT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			called := false
			s.reservationRecommendations = func(context.Context, awsinternal.ReservationRecommendationQuery) (awsinternal.ReservationRecommendationSummary, error) {
				called = true
				return awsinternal.ReservationRecommendationSummary{}, nil
			}

			r := httptest.NewRequest(http.MethodGet, "/api/aws/profiles/prod/reservations/recommendations?"+tt.query, nil)
			r.SetPathValue("profile", "prod")
			w := httptest.NewRecorder()
			s.handleReservationRecommendations(w, r)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusBadRequest, w.Body.String())
			}
			if got := decodeErrorResponse(t, w).Code; got != "BAD_REQUEST" {
				t.Errorf("code = %q, want BAD_REQUEST", got)
			}
			if called {
				t.Error("reservationRecommendations was called for invalid params")
			}
		})
	}
}

// TestHandleReservationRecommendationsDefaultsToEC2 は service を指定しないとき ec2 で
// 取得し、対象期間、予約期間、支払い方式の既定値を正規化して渡すことを確認する。
func TestHandleReservationRecommendationsDefaultsToEC2(t *testing.T) {
	s := newTestServer(t)
	var got awsinternal.ReservationRecommendationQuery
	s.reservationRecommendations = func(_ context.Context, q awsinternal.ReservationRecommendationQuery) (awsinternal.ReservationRecommendationSummary, error) {
		got = q
		return awsinternal.ReservationRecommendationSummary{Service: string(q.Service), Recommendations: []awsinternal.ReservationRecommendationResource{}}, nil
	}

	r := httptest.NewRequest(http.MethodGet, "/api/aws/profiles/prod/reservations/recommendations", nil)
	r.SetPathValue("profile", "prod")
	w := httptest.NewRecorder()
	s.handleReservationRecommendations(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusOK, w.Body.String())
	}
	want := awsinternal.ReservationRecommendationQuery{
		Profile:  "prod",
		Service:  awsinternal.ReservationServiceEC2,
		Lookback: "THIRTY_DAYS",
		Term:     "ONE_YEAR",
		Payment:  "NO_UPFRONT",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("query mismatch (-want +got):\n%s", diff)
	}
}

// TestHandleReservationRecommendationsReturnsInjectedSummary はハンドラが取得関数へパスと
// クエリの値をすべて渡し、その結果を JSON で返すことを確認する。2 回目の取得はキャッシュから
// 返り、取得関数を再度呼ばない。
func TestHandleReservationRecommendationsReturnsInjectedSummary(t *testing.T) {
	want := awsinternal.ReservationRecommendationSummary{
		Service:                                "opensearch",
		CurrencyCode:                           "USD",
		TotalEstimatedMonthlySavingsAmount:     "99.99",
		TotalEstimatedMonthlySavingsPercentage: "15.5",
		Recommendations: []awsinternal.ReservationRecommendationResource{{
			Service:                      "opensearch",
			AccountScope:                 "LINKED",
			LookbackPeriodInDays:         "SIXTY_DAYS",
			PaymentOption:                "ALL_UPFRONT",
			TermInYears:                  "THREE_YEARS",
			InstanceType:                 "r6g.large.search",
			RecommendedCount:             "2",
			EstimatedMonthlyCost:         "120.50",
			EstimatedMonthlyOnDemandCost: "180.75",
			EstimatedMonthlySavings:      "30.25",
			EstimatedSavingsPercentage:   "20.1",
			CurrencyCode:                 "USD",
		}},
	}

	s := newTestServer(t)
	calls := 0
	var got awsinternal.ReservationRecommendationQuery
	s.reservationRecommendations = func(_ context.Context, q awsinternal.ReservationRecommendationQuery) (awsinternal.ReservationRecommendationSummary, error) {
		calls++
		got = q
		return want, nil
	}

	do := func(t *testing.T) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet,
			"/api/aws/profiles/prod/reservations/recommendations?service=opensearch&lookback=SIXTY_DAYS&term=THREE_YEARS&payment=ALL_UPFRONT", nil)
		r.SetPathValue("profile", "prod")
		w := httptest.NewRecorder()
		s.handleReservationRecommendations(w, r)
		return w
	}

	first := do(t)
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", first.Code, http.StatusOK, first.Body.String())
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	wantQuery := awsinternal.ReservationRecommendationQuery{
		Profile:  "prod",
		Service:  awsinternal.ReservationServiceOpenSearch,
		Lookback: "SIXTY_DAYS",
		Term:     "THREE_YEARS",
		Payment:  "ALL_UPFRONT",
	}
	if diff := cmp.Diff(wantQuery, got); diff != "" {
		t.Errorf("query mismatch (-want +got):\n%s", diff)
	}

	var body awsinternal.ReservationRecommendationSummary
	if err := json.Unmarshal(first.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if diff := cmp.Diff(want, body); diff != "" {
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

// TestHandleReservationRecommendationsNormalizesCacheKey は既定値の空文字と明示値が同じ
// キャッシュキーになり、2 回目の取得がキャッシュから返ることを確認する。
func TestHandleReservationRecommendationsNormalizesCacheKey(t *testing.T) {
	s := newTestServer(t)
	calls := 0
	s.reservationRecommendations = func(_ context.Context, q awsinternal.ReservationRecommendationQuery) (awsinternal.ReservationRecommendationSummary, error) {
		calls++
		return awsinternal.ReservationRecommendationSummary{Service: string(q.Service), Recommendations: []awsinternal.ReservationRecommendationResource{}}, nil
	}

	do := func(t *testing.T, options string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet,
			"/api/aws/profiles/prod/reservations/recommendations?service=ec2"+options, nil)
		r.SetPathValue("profile", "prod")
		w := httptest.NewRecorder()
		s.handleReservationRecommendations(w, r)
		return w
	}

	first := do(t, "")
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", first.Code, http.StatusOK, first.Body.String())
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}

	second := do(t, "&lookback=THIRTY_DAYS&term=ONE_YEAR&payment=NO_UPFRONT")
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want %d (body=%s)", second.Code, http.StatusOK, second.Body.String())
	}
	if calls != 1 {
		t.Errorf("calls = %d after explicit defaults, want 1 (same cache key)", calls)
	}
	if got := second.Header().Get("X-Cache-Status"); got != "HIT" {
		t.Errorf("X-Cache-Status = %q, want HIT", got)
	}
}

// TestHandleReservationRecommendationsEmptyRecommendationsBody は推奨が空のとき、応答本文の
// recommendations が null ではなく空配列になることを確認する。
func TestHandleReservationRecommendationsEmptyRecommendationsBody(t *testing.T) {
	s := newTestServer(t)
	s.reservationRecommendations = func(context.Context, awsinternal.ReservationRecommendationQuery) (awsinternal.ReservationRecommendationSummary, error) {
		return awsinternal.ReservationRecommendationSummary{
			Service:         "ec2",
			Recommendations: []awsinternal.ReservationRecommendationResource{},
		}, nil
	}

	r := httptest.NewRequest(http.MethodGet, "/api/aws/profiles/prod/reservations/recommendations?service=ec2", nil)
	r.SetPathValue("profile", "prod")
	w := httptest.NewRecorder()
	s.handleReservationRecommendations(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusOK, w.Body.String())
	}
	if body := w.Body.String(); !strings.Contains(body, `"recommendations":[]`) {
		t.Errorf("body does not contain an empty recommendations array: %s", body)
	}
}

// TestReservationRecommendationCacheKeyDistinctPerField は、応答内容を左右する条件を 1 つだけ
// 変えたときにキャッシュキーが必ず変わることを確認する。
func TestReservationRecommendationCacheKeyDistinctPerField(t *testing.T) {
	const (
		profile  = "prod"
		service  = awsinternal.ReservationServiceEC2
		lookback = "THIRTY_DAYS"
		term     = "ONE_YEAR"
		payment  = "NO_UPFRONT"
	)
	base := reservationRecommendationCacheKey(profile, service, lookback, term, payment)
	keys := map[string]string{base: "base"}

	tests := []struct {
		name string
		key  string
	}{
		{name: "profile", key: reservationRecommendationCacheKey("stg", service, lookback, term, payment)},
		{name: "service", key: reservationRecommendationCacheKey(profile, awsinternal.ReservationServiceRDS, lookback, term, payment)},
		{name: "lookback", key: reservationRecommendationCacheKey(profile, service, "SIXTY_DAYS", term, payment)},
		{name: "term", key: reservationRecommendationCacheKey(profile, service, lookback, "THREE_YEARS", payment)},
		{name: "payment", key: reservationRecommendationCacheKey(profile, service, lookback, term, "ALL_UPFRONT")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.key == base {
				t.Fatalf("cache key did not change when %s changed (key=%q)", tt.name, tt.key)
			}
			if prev, ok := keys[tt.key]; ok {
				t.Fatalf("cache key collision between %q and %q (key=%q)", prev, tt.name, tt.key)
			}
			keys[tt.key] = tt.name
		})
	}
}
