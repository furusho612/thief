package api

import (
	"encoding/json"
	"net/http"

	awsinternal "github.com/sfuruya0612/thief/backend/internal/aws"
)

// handleReservationRecommendations は 1 サービス分の RI の購入推奨を返す。
// service が空のときは EC2 を使う。対象期間、予約期間、支払い方式は空文字のとき
// 既定値に正規化し、キャッシュキーには正規化した値を使う。受け付けない値のときは 400 を返す。
func (s *Server) handleReservationRecommendations(w http.ResponseWriter, r *http.Request) {
	profile, _ := s.profileAndRegion(r)
	q := r.URL.Query()
	rawService := q.Get("service")
	if rawService == "" {
		rawService = string(awsinternal.ReservationServiceEC2)
	}
	service, err := awsinternal.ParseReservationService(rawService)
	if err != nil {
		writeBadRequest(w, err.Error())
		return
	}

	lookback, term, payment, err := awsinternal.NormalizeReservationRecommendationOptions(q.Get("lookback"), q.Get("term"), q.Get("payment"))
	if err != nil {
		writeBadRequest(w, err.Error())
		return
	}

	query := awsinternal.ReservationRecommendationQuery{
		Profile:  profile,
		Service:  service,
		Lookback: lookback,
		Term:     term,
		Payment:  payment,
	}
	key := reservationRecommendationCacheKey(profile, service, lookback, term, payment)
	s.serveCached(w, r, key, cacheTTL, writeAWSError, func() (any, error) {
		return s.reservationRecommendations(r.Context(), query)
	})
}

// reservationRecommendationCacheKey は RI の購入推奨の取得結果をキャッシュするキーを
// 組み立てる。応答内容を左右する条件はすべてキーに含める。Cost Explorer はグローバルな
// サービスのため、キーにリージョンを含めない。
func reservationRecommendationCacheKey(profile string, service awsinternal.ReservationService, lookback, term, payment string) string {
	return cacheKey("reservation-recommendations", profile, string(service), lookback, term, payment)
}

// savingsPlansRecommendationRequest は Savings Plans の購入推奨の生成の開始で受け取る本文。
type savingsPlansRecommendationRequest struct {
	Type     string `json:"type"`
	Lookback string `json:"lookback"`
	Term     string `json:"term"`
	Payment  string `json:"payment"`
}

// handleStartSavingsPlansRecommendation は Savings Plans の購入推奨の生成を開始し、推奨の
// ID と完了予定時刻を返す。生成は副作用がありキャッシュしないため、呼ぶたびに取得関数を
// 実行する。受け付けない値のときは 400 を返す。
func (s *Server) handleStartSavingsPlansRecommendation(w http.ResponseWriter, r *http.Request) {
	profile, _ := s.profileAndRegion(r)
	var req savingsPlansRecommendationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeBadRequest(w, "invalid json body: "+err.Error())
		return
	}
	query, err := savingsPlansRecommendationQuery(profile, req.Type, req.Lookback, req.Term, req.Payment)
	if err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	generation, err := s.startSavingsPlansRecommendation(r.Context(), query)
	if err != nil {
		writeAWSError(w, err)
		return
	}
	writeJSON(w, generation)
}

// handleSavingsPlansRecommendations は生成済みの Savings Plans の購入推奨を返す。
// 種類、対象期間、予約期間、支払い方式は空文字のとき既定値に正規化し、キャッシュキーには
// 正規化した値を使う。受け付けない値のときは 400 を返す。
func (s *Server) handleSavingsPlansRecommendations(w http.ResponseWriter, r *http.Request) {
	profile, _ := s.profileAndRegion(r)
	q := r.URL.Query()
	query, err := savingsPlansRecommendationQuery(profile, q.Get("type"), q.Get("lookback"), q.Get("term"), q.Get("payment"))
	if err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	key := savingsPlansRecommendationCacheKey(profile, query.Type, query.Lookback, query.Term, query.Payment)
	s.serveCached(w, r, key, cacheTTL, writeAWSError, func() (any, error) {
		return s.savingsPlansRecommendations(r.Context(), query)
	})
}

// savingsPlansRecommendationQuery は受け取った 4 つの値を正規化し、取得条件を組み立てる。
// 種類は必須で、対象期間、予約期間、支払い方式は空文字のとき既定値を使う。
func savingsPlansRecommendationQuery(profile, savingsPlansType, lookback, term, payment string) (awsinternal.SavingsPlansRecommendationQuery, error) {
	normalizedType, normalizedLookback, normalizedTerm, normalizedPayment, err := awsinternal.NormalizeSavingsPlansRecommendationOptions(savingsPlansType, lookback, term, payment)
	if err != nil {
		return awsinternal.SavingsPlansRecommendationQuery{}, err
	}
	return awsinternal.SavingsPlansRecommendationQuery{
		Profile:  profile,
		Type:     normalizedType,
		Lookback: normalizedLookback,
		Term:     normalizedTerm,
		Payment:  normalizedPayment,
	}, nil
}

// savingsPlansRecommendationCacheKey は Savings Plans の購入推奨の取得結果をキャッシュする
// キーを組み立てる。応答内容を左右する条件はすべてキーに含める。Cost Explorer はグローバルな
// サービスのため、キーにリージョンを含めない。
func savingsPlansRecommendationCacheKey(profile, savingsPlansType, lookback, term, payment string) string {
	return cacheKey("savings-plans-recommendations", profile, savingsPlansType, lookback, term, payment)
}
