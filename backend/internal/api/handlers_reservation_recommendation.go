package api

import (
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
