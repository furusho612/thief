package aws

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
)

// ErrInvalidReservationRecommendationOption は RI の購入推奨の対象期間、予約期間、
// 支払い方式として受け付けない値のエラー。
var ErrInvalidReservationRecommendationOption = errors.New("invalid reservation recommendation option")

// ReservationRecommendationQuery は RI の購入推奨の取得条件をまとめる。
// 対象期間、予約期間、支払い方式は空文字のとき既定値を使う。
type ReservationRecommendationQuery struct {
	Profile  string
	Service  ReservationService
	Lookback string
	Term     string
	Payment  string
}

// ReservationRecommendationResource は 1 件の RI の購入推奨を保持する。
// 金額と率は AWS が返す文字列をそのまま保持する。
type ReservationRecommendationResource struct {
	Service                      string `json:"service"`
	AccountScope                 string `json:"account_scope"`
	LookbackPeriodInDays         string `json:"lookback_period_in_days"`
	PaymentOption                string `json:"payment_option"`
	TermInYears                  string `json:"term_in_years"`
	InstanceType                 string `json:"instance_type"`
	RecommendedCount             string `json:"recommended_count"`
	EstimatedMonthlyCost         string `json:"estimated_monthly_cost"`
	EstimatedMonthlyOnDemandCost string `json:"estimated_monthly_on_demand_cost"`
	EstimatedMonthlySavings      string `json:"estimated_monthly_savings"`
	EstimatedSavingsPercentage   string `json:"estimated_savings_percentage"`
	CurrencyCode                 string `json:"currency_code"`
}

// ReservationRecommendationSummary は 1 サービス分の RI の購入推奨を保持する。
type ReservationRecommendationSummary struct {
	Service                                string                              `json:"service"`
	CurrencyCode                           string                              `json:"currency_code"`
	TotalEstimatedMonthlySavingsAmount     string                              `json:"total_estimated_monthly_savings_amount"`
	TotalEstimatedMonthlySavingsPercentage string                              `json:"total_estimated_monthly_savings_percentage"`
	Recommendations                        []ReservationRecommendationResource `json:"recommendations"`
}

// reservationRecommendationPaginator は RI の購入推奨の paginator が満たす操作の集合。
type reservationRecommendationPaginator interface {
	HasMorePages() bool
	NextPage(ctx context.Context, optFns ...func(*costexplorer.Options)) (*costexplorer.GetReservationPurchaseRecommendationOutput, error)
}

// GetReservationRecommendations は指定したサービスの RI の購入推奨を返す。
// q.Service が空のときは EC2 を使う。対象期間、予約期間、支払い方式が空文字のときは
// THIRTY_DAYS、ONE_YEAR、NO_UPFRONT を使う。Cost Explorer の呼び出し先を us-east-1 に
// 固定する (エンドポイントはグローバル)。NextPageToken が返る間は全ページを取得する。
func GetReservationRecommendations(ctx context.Context, q ReservationRecommendationQuery) (ReservationRecommendationSummary, error) {
	if q.Service == "" {
		q.Service = ReservationServiceEC2
	}
	service, err := ParseReservationService(string(q.Service))
	if err != nil {
		return ReservationRecommendationSummary{}, err
	}
	lookback, err := parseLookbackPeriod(q.Lookback)
	if err != nil {
		return ReservationRecommendationSummary{}, err
	}
	term, err := parseTermInYears(q.Term)
	if err != nil {
		return ReservationRecommendationSummary{}, err
	}
	payment, err := parsePaymentOption(q.Payment)
	if err != nil {
		return ReservationRecommendationSummary{}, err
	}
	client, err := newCostExplorerClient(ctx, q.Profile, "us-east-1")
	if err != nil {
		return ReservationRecommendationSummary{}, err
	}
	paginator := costexplorer.NewGetReservationPurchaseRecommendationPaginator(
		client,
		reservationRecommendationInput(service, lookback, term, payment),
	)
	return getReservationRecommendations(ctx, paginator, service)
}

// reservationRecommendationInput は Cost Explorer に送る RI の購入推奨の取得条件を組み立てる。
func reservationRecommendationInput(service ReservationService, lookback cetypes.LookbackPeriodInDays, term cetypes.TermInYears, payment cetypes.PaymentOption) *costexplorer.GetReservationPurchaseRecommendationInput {
	return &costexplorer.GetReservationPurchaseRecommendationInput{
		Service:              aws.String(service.costExplorerService()),
		LookbackPeriodInDays: lookback,
		TermInYears:          term,
		PaymentOption:        payment,
	}
}

// getReservationRecommendations は paginator を辿って RI の購入推奨を全ページ取得し、
// リソースへ変換する。paginator の生成と分離しているのは、ページの連結を単体テストで
// 固定するためである。
func getReservationRecommendations(ctx context.Context, paginator reservationRecommendationPaginator, service ReservationService) (ReservationRecommendationSummary, error) {
	recommendations, err := collectPaged(ctx, paginator.HasMorePages, func(ctx context.Context) ([]cetypes.ReservationPurchaseRecommendation, error) {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("get reservation purchase recommendation: %w", err)
		}
		return page.Recommendations, nil
	})
	if err != nil {
		return ReservationRecommendationSummary{}, err
	}
	return reservationRecommendationSummary(service, recommendations), nil
}

// NormalizeReservationRecommendationOptions は API のクエリで受け取った対象期間、予約期間、
// 支払い方式を、既定値を適用した列挙値の文字列に正規化する。受け付けない値のときはエラーを
// 返す。
func NormalizeReservationRecommendationOptions(lookback, term, payment string) (normalizedLookback, normalizedTerm, normalizedPayment string, err error) {
	normalizedLookbackPeriod, err := parseLookbackPeriod(lookback)
	if err != nil {
		return "", "", "", err
	}
	normalizedTermInYears, err := parseTermInYears(term)
	if err != nil {
		return "", "", "", err
	}
	normalizedPaymentOption, err := parsePaymentOption(payment)
	if err != nil {
		return "", "", "", err
	}
	return string(normalizedLookbackPeriod), string(normalizedTermInYears), string(normalizedPaymentOption), nil
}

// parseLookbackPeriod は対象期間の文字列を Cost Explorer の列挙値にする。
// 空文字のときは既定値の THIRTY_DAYS を返す。
func parseLookbackPeriod(raw string) (cetypes.LookbackPeriodInDays, error) {
	if raw == "" {
		return cetypes.LookbackPeriodInDaysThirtyDays, nil
	}
	switch cetypes.LookbackPeriodInDays(raw) {
	case cetypes.LookbackPeriodInDaysSevenDays, cetypes.LookbackPeriodInDaysThirtyDays, cetypes.LookbackPeriodInDaysSixtyDays:
		return cetypes.LookbackPeriodInDays(raw), nil
	default:
		return "", fmt.Errorf("%w: lookback %q", ErrInvalidReservationRecommendationOption, raw)
	}
}

// parseTermInYears は予約期間の文字列を Cost Explorer の列挙値にする。
// 空文字のときは既定値の ONE_YEAR を返す。
func parseTermInYears(raw string) (cetypes.TermInYears, error) {
	if raw == "" {
		return cetypes.TermInYearsOneYear, nil
	}
	switch cetypes.TermInYears(raw) {
	case cetypes.TermInYearsOneYear, cetypes.TermInYearsThreeYears:
		return cetypes.TermInYears(raw), nil
	default:
		return "", fmt.Errorf("%w: term %q", ErrInvalidReservationRecommendationOption, raw)
	}
}

// parsePaymentOption は支払い方式の文字列を Cost Explorer の列挙値にする。
// 空文字のときは既定値の NO_UPFRONT を返す。
func parsePaymentOption(raw string) (cetypes.PaymentOption, error) {
	if raw == "" {
		return cetypes.PaymentOptionNoUpfront, nil
	}
	switch cetypes.PaymentOption(raw) {
	case cetypes.PaymentOptionNoUpfront, cetypes.PaymentOptionPartialUpfront, cetypes.PaymentOptionAllUpfront:
		return cetypes.PaymentOption(raw), nil
	default:
		return "", fmt.Errorf("%w: payment %q", ErrInvalidReservationRecommendationOption, raw)
	}
}

// reservationRecommendationSummary は GetReservationPurchaseRecommendation の出力を
// サマリーへ変換する。全 Recommendation の全 RecommendationDetails を 1 行ずつ出力し、
// 合計の削減額と削減率は行の値から計算する。合計の削減額は各詳細の削減額を加算し、
// 削減率は合計削減額を合計オンデマンドコストで割って求める。合計は小数 2 桁で表す。
// 通貨は最初の空でない RecommendationSummary.CurrencyCode を使う。
// 出力が空でも Recommendations は nil ではなく空のスライスになる。
func reservationRecommendationSummary(service ReservationService, recommendations []cetypes.ReservationPurchaseRecommendation) ReservationRecommendationSummary {
	summary := ReservationRecommendationSummary{
		Service:         string(service),
		Recommendations: make([]ReservationRecommendationResource, 0),
	}
	var totalSavings, totalOnDemandCost float64
	for _, recommendation := range recommendations {
		if summary.CurrencyCode == "" && recommendation.RecommendationSummary != nil {
			summary.CurrencyCode = ptrStr(recommendation.RecommendationSummary.CurrencyCode)
		}
		for _, detail := range recommendation.RecommendationDetails {
			resource := reservationRecommendationDetail(service, detail)
			resource.AccountScope = string(recommendation.AccountScope)
			resource.LookbackPeriodInDays = string(recommendation.LookbackPeriodInDays)
			resource.PaymentOption = string(recommendation.PaymentOption)
			resource.TermInYears = string(recommendation.TermInYears)
			summary.Recommendations = append(summary.Recommendations, resource)
			totalSavings += costAmount(detail.EstimatedMonthlySavingsAmount)
			totalOnDemandCost += costAmount(detail.EstimatedMonthlyOnDemandCost)
		}
	}
	summary.TotalEstimatedMonthlySavingsAmount = formatRecommendationAmount(totalSavings)
	if totalOnDemandCost != 0 {
		summary.TotalEstimatedMonthlySavingsPercentage = formatRecommendationAmount(totalSavings / totalOnDemandCost * 100)
	}
	return summary
}

// reservationRecommendationDetail は推奨の詳細 1 件をリソースへ変換する。
// 金額と率は SDK の文字列をそのまま写し、nil は空文字にする。EstimatedMonthlyCost には
// 購入した場合の推定月額コスト (RecurringStandardMonthlyCost)、
// EstimatedMonthlyOnDemandCost には購入しない場合の推定月額コストを写す。
func reservationRecommendationDetail(service ReservationService, detail cetypes.ReservationPurchaseRecommendationDetail) ReservationRecommendationResource {
	return ReservationRecommendationResource{
		Service:                      string(service),
		InstanceType:                 reservationInstanceType(service, detail.InstanceDetails),
		RecommendedCount:             ptrStr(detail.RecommendedNumberOfInstancesToPurchase),
		EstimatedMonthlyCost:         ptrStr(detail.RecurringStandardMonthlyCost),
		EstimatedMonthlyOnDemandCost: ptrStr(detail.EstimatedMonthlyOnDemandCost),
		EstimatedMonthlySavings:      ptrStr(detail.EstimatedMonthlySavingsAmount),
		EstimatedSavingsPercentage:   ptrStr(detail.EstimatedMonthlySavingsPercentage),
		CurrencyCode:                 ptrStr(detail.CurrencyCode),
	}
}

// formatRecommendationAmount は金額を小数 2 桁の文字列にする。
func formatRecommendationAmount(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// reservationInstanceType はサービスに対応する InstanceDetails の次元からインスタンス種別を
// 取り出す。対応する次元が無いときは空文字を返す。
func reservationInstanceType(service ReservationService, details *cetypes.InstanceDetails) string {
	if details == nil {
		return ""
	}
	switch service {
	case ReservationServiceEC2:
		if ec2 := details.EC2InstanceDetails; ec2 != nil {
			return ptrStr(ec2.InstanceType)
		}
	case ReservationServiceRDS:
		if rds := details.RDSInstanceDetails; rds != nil {
			return ptrStr(rds.InstanceType)
		}
	case ReservationServiceElastiCache:
		if elastiCache := details.ElastiCacheInstanceDetails; elastiCache != nil {
			return ptrStr(elastiCache.NodeType)
		}
	case ReservationServiceOpenSearch:
		if es := details.ESInstanceDetails; es != nil {
			return ptrStr(es.InstanceClass)
		}
	}
	return ""
}
