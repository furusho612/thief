// 対応する要求: FR-33 (AWS の RI と Savings Plans の状況)。
// この層は RI の購入推奨の API ハンドラの入力の組み立て (service の検証と既定値、
// 対象期間、予約期間、支払い方式の検証と伝播)、キャッシュ、エラーのマッピングを担保する。
// 取得層と SDK 出力の変換は backend/internal/aws/reservation_recommendation_test.go で検証する。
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

// TestHandleSavingsPlansRecommendationsInvalidParams は種類、対象期間、予約期間、支払い方式の
// いずれかが受け付けない値のとき 400 BAD_REQUEST を返し、取得関数を呼ばないことを確認する。
func TestHandleSavingsPlansRecommendationsInvalidParams(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{name: "missing type", query: ""},
		{name: "type", query: "type=LAMBDA_SP"},
		{name: "lookback", query: "type=COMPUTE_SP&lookback=NINETY_DAYS"},
		{name: "term", query: "type=COMPUTE_SP&term=FIVE_YEARS"},
		{name: "payment", query: "type=COMPUTE_SP&payment=SOME_UPFRONT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			called := false
			s.savingsPlansRecommendations = func(context.Context, awsinternal.SavingsPlansRecommendationQuery) (awsinternal.SavingsPlansRecommendationSummary, error) {
				called = true
				return awsinternal.SavingsPlansRecommendationSummary{}, nil
			}

			r := httptest.NewRequest(http.MethodGet, "/api/aws/profiles/prod/savings-plans/recommendations?"+tt.query, nil)
			r.SetPathValue("profile", "prod")
			w := httptest.NewRecorder()
			s.handleSavingsPlansRecommendations(w, r)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusBadRequest, w.Body.String())
			}
			if got := decodeErrorResponse(t, w).Code; got != "BAD_REQUEST" {
				t.Errorf("code = %q, want BAD_REQUEST", got)
			}
			if called {
				t.Error("savingsPlansRecommendations was called for invalid params")
			}
		})
	}
}

// TestHandleStartSavingsPlansRecommendationInvalidParams は本文の種類、対象期間、予約期間、
// 支払い方式のいずれかが受け付けない値のとき 400 BAD_REQUEST を返し、生成関数を呼ばないことを
// 確認する。
func TestHandleStartSavingsPlansRecommendationInvalidParams(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "missing type", body: `{}`},
		{name: "type", body: `{"type":"LAMBDA_SP"}`},
		{name: "lookback", body: `{"type":"COMPUTE_SP","lookback":"NINETY_DAYS"}`},
		{name: "term", body: `{"type":"COMPUTE_SP","term":"FIVE_YEARS"}`},
		{name: "payment", body: `{"type":"COMPUTE_SP","payment":"SOME_UPFRONT"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			called := false
			s.startSavingsPlansRecommendation = func(context.Context, awsinternal.SavingsPlansRecommendationQuery) (awsinternal.SavingsPlansRecommendationGeneration, error) {
				called = true
				return awsinternal.SavingsPlansRecommendationGeneration{}, nil
			}

			r := httptest.NewRequest(http.MethodPost, "/api/aws/profiles/prod/savings-plans/recommendations", strings.NewReader(tt.body))
			r.SetPathValue("profile", "prod")
			w := httptest.NewRecorder()
			s.handleStartSavingsPlansRecommendation(w, r)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusBadRequest, w.Body.String())
			}
			if got := decodeErrorResponse(t, w).Code; got != "BAD_REQUEST" {
				t.Errorf("code = %q, want BAD_REQUEST", got)
			}
			if called {
				t.Error("startSavingsPlansRecommendation was called for invalid params")
			}
		})
	}
}

// TestHandleStartSavingsPlansRecommendationCallsEveryTime は生成の開始が本文の値を正規化して
// 生成関数へ渡し、結果を JSON で返すことを確認する。生成はキャッシュしないため、2 回目も
// 生成関数を呼ぶ。
func TestHandleStartSavingsPlansRecommendationCallsEveryTime(t *testing.T) {
	want := awsinternal.SavingsPlansRecommendationGeneration{
		RecommendationID:        "rec-1",
		GenerationStartedTime:   "2026-12-06T00:00:00Z",
		EstimatedCompletionTime: "2026-12-06T01:00:00Z",
	}

	s := newTestServer(t)
	calls := 0
	var got awsinternal.SavingsPlansRecommendationQuery
	s.startSavingsPlansRecommendation = func(_ context.Context, q awsinternal.SavingsPlansRecommendationQuery) (awsinternal.SavingsPlansRecommendationGeneration, error) {
		calls++
		got = q
		return want, nil
	}

	do := func(t *testing.T) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost,
			"/api/aws/profiles/prod/savings-plans/recommendations",
			strings.NewReader(`{"type":"DATABASE_SP","lookback":"SIXTY_DAYS","term":"THREE_YEARS","payment":"ALL_UPFRONT"}`))
		r.SetPathValue("profile", "prod")
		w := httptest.NewRecorder()
		s.handleStartSavingsPlansRecommendation(w, r)
		return w
	}

	first := do(t)
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", first.Code, http.StatusOK, first.Body.String())
	}
	wantQuery := awsinternal.SavingsPlansRecommendationQuery{
		Profile:  "prod",
		Type:     "DATABASE_SP",
		Lookback: "SIXTY_DAYS",
		Term:     "THREE_YEARS",
		Payment:  "ALL_UPFRONT",
	}
	if diff := cmp.Diff(wantQuery, got); diff != "" {
		t.Errorf("query mismatch (-want +got):\n%s", diff)
	}

	var body awsinternal.SavingsPlansRecommendationGeneration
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
	if calls != 2 {
		t.Errorf("calls = %d after the second request, want 2 (generation must not be cached)", calls)
	}
}

// TestHandleSavingsPlansRecommendationsCaches はハンドラが取得関数へパスとクエリの値をすべて
// 渡し、その結果を JSON で返し、2 回目の取得がキャッシュから返ることを確認する。
func TestHandleSavingsPlansRecommendationsCaches(t *testing.T) {
	want := awsinternal.SavingsPlansRecommendationSummary{
		SavingsPlansType:              "COMPUTE_SP",
		AccountScope:                  "PAYER",
		LookbackPeriodInDays:          "THIRTY_DAYS",
		PaymentOption:                 "NO_UPFRONT",
		TermInYears:                   "ONE_YEAR",
		CurrencyCode:                  "USD",
		HourlyCommitmentToPurchase:    "1.23",
		EstimatedMonthlySavingsAmount: "30.00",
		EstimatedSavingsPercentage:    "20.00",
		Recommendations: []awsinternal.SavingsPlansRecommendationResource{{
			SavingsPlansType:           "COMPUTE_SP",
			AccountScope:               "PAYER",
			LookbackPeriodInDays:       "THIRTY_DAYS",
			PaymentOption:              "NO_UPFRONT",
			TermInYears:                "ONE_YEAR",
			InstanceFamily:             "m5",
			HourlyCommitmentToPurchase: "1.00",
			EstimatedMonthlySavings:    "30.00",
			EstimatedSavingsPercentage: "20.00",
			EstimatedROI:               "30.00",
			CurrencyCode:               "USD",
		}},
	}

	s := newTestServer(t)
	calls := 0
	var got awsinternal.SavingsPlansRecommendationQuery
	s.savingsPlansRecommendations = func(_ context.Context, q awsinternal.SavingsPlansRecommendationQuery) (awsinternal.SavingsPlansRecommendationSummary, error) {
		calls++
		got = q
		return want, nil
	}

	do := func(t *testing.T) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet,
			"/api/aws/profiles/prod/savings-plans/recommendations?type=COMPUTE_SP&lookback=THIRTY_DAYS&term=ONE_YEAR&payment=NO_UPFRONT", nil)
		r.SetPathValue("profile", "prod")
		w := httptest.NewRecorder()
		s.handleSavingsPlansRecommendations(w, r)
		return w
	}

	first := do(t)
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", first.Code, http.StatusOK, first.Body.String())
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	wantQuery := awsinternal.SavingsPlansRecommendationQuery{
		Profile:  "prod",
		Type:     "COMPUTE_SP",
		Lookback: "THIRTY_DAYS",
		Term:     "ONE_YEAR",
		Payment:  "NO_UPFRONT",
	}
	if diff := cmp.Diff(wantQuery, got); diff != "" {
		t.Errorf("query mismatch (-want +got):\n%s", diff)
	}

	var body awsinternal.SavingsPlansRecommendationSummary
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
}

// TestHandleSavingsPlansRecommendationsNormalizesCacheKey は対象期間、予約期間、支払い方式の
// 既定値の空文字と明示値が同じキャッシュキーになり、2 回目の取得がキャッシュから返ることを
// 確認する。
func TestHandleSavingsPlansRecommendationsNormalizesCacheKey(t *testing.T) {
	s := newTestServer(t)
	calls := 0
	s.savingsPlansRecommendations = func(_ context.Context, q awsinternal.SavingsPlansRecommendationQuery) (awsinternal.SavingsPlansRecommendationSummary, error) {
		calls++
		return awsinternal.SavingsPlansRecommendationSummary{SavingsPlansType: q.Type, Recommendations: []awsinternal.SavingsPlansRecommendationResource{}}, nil
	}

	do := func(t *testing.T, options string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet,
			"/api/aws/profiles/prod/savings-plans/recommendations?type=COMPUTE_SP"+options, nil)
		r.SetPathValue("profile", "prod")
		w := httptest.NewRecorder()
		s.handleSavingsPlansRecommendations(w, r)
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

// TestHandleSavingsPlansRecommendationsEmptyRecommendationsBody は推奨が空のとき、応答本文の
// recommendations が null ではなく空配列になることを確認する。
func TestHandleSavingsPlansRecommendationsEmptyRecommendationsBody(t *testing.T) {
	s := newTestServer(t)
	s.savingsPlansRecommendations = func(context.Context, awsinternal.SavingsPlansRecommendationQuery) (awsinternal.SavingsPlansRecommendationSummary, error) {
		return awsinternal.SavingsPlansRecommendationSummary{
			SavingsPlansType: "COMPUTE_SP",
			Recommendations:  []awsinternal.SavingsPlansRecommendationResource{},
		}, nil
	}

	r := httptest.NewRequest(http.MethodGet, "/api/aws/profiles/prod/savings-plans/recommendations?type=COMPUTE_SP", nil)
	r.SetPathValue("profile", "prod")
	w := httptest.NewRecorder()
	s.handleSavingsPlansRecommendations(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", w.Code, http.StatusOK, w.Body.String())
	}
	if body := w.Body.String(); !strings.Contains(body, `"recommendations":[]`) {
		t.Errorf("body does not contain an empty recommendations array: %s", body)
	}
}

// TestSavingsPlansRecommendationCacheKeyDistinctPerField は、応答内容を左右する条件を 1 つだけ
// 変えたときにキャッシュキーが必ず変わることを確認する。
func TestSavingsPlansRecommendationCacheKeyDistinctPerField(t *testing.T) {
	const (
		profile     = "prod"
		savingsType = "COMPUTE_SP"
		lookback    = "THIRTY_DAYS"
		term        = "ONE_YEAR"
		payment     = "NO_UPFRONT"
	)
	base := savingsPlansRecommendationCacheKey(profile, savingsType, lookback, term, payment)
	keys := map[string]string{base: "base"}

	tests := []struct {
		name string
		key  string
	}{
		{name: "profile", key: savingsPlansRecommendationCacheKey("stg", savingsType, lookback, term, payment)},
		{name: "type", key: savingsPlansRecommendationCacheKey(profile, "DATABASE_SP", lookback, term, payment)},
		{name: "lookback", key: savingsPlansRecommendationCacheKey(profile, savingsType, "SIXTY_DAYS", term, payment)},
		{name: "term", key: savingsPlansRecommendationCacheKey(profile, savingsType, lookback, "THREE_YEARS", payment)},
		{name: "payment", key: savingsPlansRecommendationCacheKey(profile, savingsType, lookback, term, "ALL_UPFRONT")},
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

// TestHandleSavingsPlansRecommendationSSOTokenExpired は SSO トークンが期限切れのとき、生成の
// 開始と取得の 2 つのハンドラが 401 と SSO_TOKEN_EXPIRED を返すことを検証する。AWS SDK は
// HOME 配下の ~/.aws/config と ~/.aws/sso/cache を読むため、t.Setenv で期限切れトークンの
// fixture を注入する (このため t.Parallel とは併用できない)。トークンの期限切れは資格情報の
// 解決段階で検出されるため、AWS への実リクエストは発生しない。
func TestHandleSavingsPlansRecommendationSSOTokenExpired(t *testing.T) {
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
		method string
		path   string
		body   string
		handle func(s *Server, w http.ResponseWriter, r *http.Request)
	}{
		{
			name:   "start",
			method: http.MethodPost,
			path:   "/api/aws/profiles/" + profile + "/savings-plans/recommendations",
			body:   `{"type":"COMPUTE_SP"}`,
			handle: (*Server).handleStartSavingsPlansRecommendation,
		},
		{
			name:   "get",
			method: http.MethodGet,
			path:   "/api/aws/profiles/" + profile + "/savings-plans/recommendations?type=COMPUTE_SP",
			handle: (*Server).handleSavingsPlansRecommendations,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t)
			// newTestServer は実 AWS へ接続しないダミーを入れるため、このテストだけ実装へ戻す。
			s.savingsPlansRecommendations = awsinternal.GetSavingsPlansRecommendations
			s.startSavingsPlansRecommendation = awsinternal.StartSavingsPlansRecommendationGeneration

			r := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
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
