package api

import (
	"net/http"

	awsinternal "github.com/sfuruya0612/thief/backend/internal/aws"
)

// handleReservations は 1 サービス分の RI のカバレッジ、使用率、購入済み一覧を返す。
// service が空のときは EC2 を使い、受け付けない値のときは 400 を返す。
func (s *Server) handleReservations(w http.ResponseWriter, r *http.Request) {
	profile, region := s.profileAndRegion(r)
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

	start, end, granularity := q.Get("start"), q.Get("end"), q.Get("granularity")
	query := awsinternal.ReservationQuery{
		Profile:     profile,
		Region:      region,
		Service:     service,
		Start:       start,
		End:         end,
		Granularity: granularity,
	}
	s.serveCached(w, r, reservationCacheKey(profile, region, service, start, end, granularity), cacheTTL, writeAWSError, func() (any, error) {
		return s.reservationSummary(r.Context(), query)
	})
}

// handleSavingsPlans は Savings Plans の全体の使用率とサービス別のカバレッジを返す。
func (s *Server) handleSavingsPlans(w http.ResponseWriter, r *http.Request) {
	profile, _ := s.profileAndRegion(r)
	q := r.URL.Query()
	start, end := q.Get("start"), q.Get("end")
	s.serveCached(w, r, savingsPlansCacheKey(profile, start, end), cacheTTL, writeAWSError, func() (any, error) {
		return s.savingsPlansSummary(r.Context(), profile, start, end)
	})
}

// reservationCacheKey は RI の取得結果をキャッシュするキーを組み立てる。
// 応答内容を左右する条件はすべてキーに含める。
func reservationCacheKey(profile, region string, service awsinternal.ReservationService, start, end, granularity string) string {
	return cacheKey("reservations", profile, region, string(service), start, end, granularity)
}

// savingsPlansCacheKey は Savings Plans の取得結果をキャッシュするキーを組み立てる。
// Cost Explorer はグローバルなサービスでリージョンに依存しないため、キーにリージョンを含めない。
func savingsPlansCacheKey(profile, start, end string) string {
	return cacheKey("savings-plans", profile, start, end)
}
