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

// SavingsPlansRecommendationQuery は Savings Plans の購入推奨の生成と取得の条件をまとめる。
// 種類は必須で、対象期間、予約期間、支払い方式は空文字のとき既定値を使う。
type SavingsPlansRecommendationQuery struct {
	Profile  string
	Type     string
	Lookback string
	Term     string
	Payment  string
}

// SavingsPlansRecommendationResource は 1 件の Savings Plans の購入推奨を保持する。
// 金額と率は AWS が返す文字列をそのまま保持する。
type SavingsPlansRecommendationResource struct {
	SavingsPlansType           string `json:"savings_plans_type"`
	AccountScope               string `json:"account_scope"`
	LookbackPeriodInDays       string `json:"lookback_period_in_days"`
	PaymentOption              string `json:"payment_option"`
	TermInYears                string `json:"term_in_years"`
	InstanceFamily             string `json:"instance_family"`
	HourlyCommitmentToPurchase string `json:"hourly_commitment_to_purchase"`
	EstimatedMonthlySavings    string `json:"estimated_monthly_savings"`
	EstimatedSavingsPercentage string `json:"estimated_savings_percentage"`
	EstimatedROI               string `json:"estimated_roi"`
	CurrencyCode               string `json:"currency_code"`
}

// SavingsPlansRecommendationSummary は Savings Plans の購入推奨を保持する。
// 合計の削減額と削減率は行の値から計算する。
type SavingsPlansRecommendationSummary struct {
	SavingsPlansType              string                               `json:"savings_plans_type"`
	AccountScope                  string                               `json:"account_scope"`
	LookbackPeriodInDays          string                               `json:"lookback_period_in_days"`
	PaymentOption                 string                               `json:"payment_option"`
	TermInYears                   string                               `json:"term_in_years"`
	CurrencyCode                  string                               `json:"currency_code"`
	HourlyCommitmentToPurchase    string                               `json:"hourly_commitment_to_purchase"`
	EstimatedMonthlySavingsAmount string                               `json:"estimated_monthly_savings_amount"`
	EstimatedSavingsPercentage    string                               `json:"estimated_savings_percentage"`
	Recommendations               []SavingsPlansRecommendationResource `json:"recommendations"`
}

// SavingsPlansRecommendationGeneration は購入推奨の生成を開始した結果を保持する。
type SavingsPlansRecommendationGeneration struct {
	RecommendationID        string `json:"recommendation_id"`
	GenerationStartedTime   string `json:"generation_started_time"`
	EstimatedCompletionTime string `json:"estimated_completion_time"`
}

// savingsPlansRecommendationGetter は Savings Plans の購入推奨の取得に必要な操作の集合。
type savingsPlansRecommendationGetter interface {
	GetSavingsPlansPurchaseRecommendation(ctx context.Context, params *costexplorer.GetSavingsPlansPurchaseRecommendationInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansPurchaseRecommendationOutput, error)
}

// savingsPlansRecommendationStarter は Savings Plans の購入推奨の生成の開始に必要な操作の集合。
type savingsPlansRecommendationStarter interface {
	StartSavingsPlansPurchaseRecommendationGeneration(ctx context.Context, params *costexplorer.StartSavingsPlansPurchaseRecommendationGenerationInput, optFns ...func(*costexplorer.Options)) (*costexplorer.StartSavingsPlansPurchaseRecommendationGenerationOutput, error)
}

// StartSavingsPlansRecommendationGeneration は Savings Plans の購入推奨の生成を開始し、
// 推奨の ID と完了予定時刻を返す。生成は非同期で、完了後に GetSavingsPlansRecommendations で
// 取得する。種類、対象期間、予約期間、支払い方式を検証してから呼ぶ。生成は副作用があるため
// 呼ぶたびに実行し、キャッシュしない。Cost Explorer の呼び出し先を us-east-1 に固定する。
func StartSavingsPlansRecommendationGeneration(ctx context.Context, q SavingsPlansRecommendationQuery) (SavingsPlansRecommendationGeneration, error) {
	if _, err := parseSavingsPlansType(q.Type); err != nil {
		return SavingsPlansRecommendationGeneration{}, err
	}
	if _, err := parseLookbackPeriod(q.Lookback); err != nil {
		return SavingsPlansRecommendationGeneration{}, err
	}
	if _, err := parseTermInYears(q.Term); err != nil {
		return SavingsPlansRecommendationGeneration{}, err
	}
	if _, err := parsePaymentOption(q.Payment); err != nil {
		return SavingsPlansRecommendationGeneration{}, err
	}
	client, err := newCostExplorerClient(ctx, q.Profile, "us-east-1")
	if err != nil {
		return SavingsPlansRecommendationGeneration{}, err
	}
	return startSavingsPlansRecommendationGeneration(ctx, client)
}

// startSavingsPlansRecommendationGeneration は生成の開始を呼び、結果を変換する。
// 生成の開始は入力パラメータを持たないため、条件は呼び出し前の検証にだけ使う。
func startSavingsPlansRecommendationGeneration(ctx context.Context, starter savingsPlansRecommendationStarter) (SavingsPlansRecommendationGeneration, error) {
	out, err := starter.StartSavingsPlansPurchaseRecommendationGeneration(ctx, &costexplorer.StartSavingsPlansPurchaseRecommendationGenerationInput{})
	if err != nil {
		return SavingsPlansRecommendationGeneration{}, fmt.Errorf("start savings plans purchase recommendation generation: %w", err)
	}
	return savingsPlansRecommendationGeneration(out), nil
}

// savingsPlansRecommendationGeneration は生成の開始の出力を変換する。nil は空文字にする。
func savingsPlansRecommendationGeneration(out *costexplorer.StartSavingsPlansPurchaseRecommendationGenerationOutput) SavingsPlansRecommendationGeneration {
	return SavingsPlansRecommendationGeneration{
		RecommendationID:        ptrStr(out.RecommendationId),
		GenerationStartedTime:   ptrStr(out.GenerationStartedTime),
		EstimatedCompletionTime: ptrStr(out.EstimatedCompletionTime),
	}
}

// GetSavingsPlansRecommendations は生成済みの Savings Plans の購入推奨を返す。
// 種類、対象期間、予約期間、支払い方式を検証する。NextPageToken が返る間は全ページを取得する。
func GetSavingsPlansRecommendations(ctx context.Context, q SavingsPlansRecommendationQuery) (SavingsPlansRecommendationSummary, error) {
	savingsPlansType, err := parseSavingsPlansType(q.Type)
	if err != nil {
		return SavingsPlansRecommendationSummary{}, err
	}
	lookback, err := parseLookbackPeriod(q.Lookback)
	if err != nil {
		return SavingsPlansRecommendationSummary{}, err
	}
	term, err := parseTermInYears(q.Term)
	if err != nil {
		return SavingsPlansRecommendationSummary{}, err
	}
	payment, err := parsePaymentOption(q.Payment)
	if err != nil {
		return SavingsPlansRecommendationSummary{}, err
	}
	client, err := newCostExplorerClient(ctx, q.Profile, "us-east-1")
	if err != nil {
		return SavingsPlansRecommendationSummary{}, err
	}
	return getSavingsPlansRecommendations(ctx, client, savingsPlansRecommendationInput(savingsPlansType, lookback, term, payment))
}

// savingsPlansRecommendationInput は Cost Explorer に送る Savings Plans の購入推奨の取得条件を
// 組み立てる。
func savingsPlansRecommendationInput(savingsPlansType cetypes.SupportedSavingsPlansType, lookback cetypes.LookbackPeriodInDays, term cetypes.TermInYears, payment cetypes.PaymentOption) *costexplorer.GetSavingsPlansPurchaseRecommendationInput {
	return &costexplorer.GetSavingsPlansPurchaseRecommendationInput{
		SavingsPlansType:     savingsPlansType,
		LookbackPeriodInDays: lookback,
		TermInYears:          term,
		PaymentOption:        payment,
	}
}

// getSavingsPlansRecommendations は NextPageToken を辿って購入推奨を全ページ取得し、
// リソースへ変換する。取得関数の分離は、ページの連結を単体テストで固定するためである。
func getSavingsPlansRecommendations(ctx context.Context, getter savingsPlansRecommendationGetter, base *costexplorer.GetSavingsPlansPurchaseRecommendationInput) (SavingsPlansRecommendationSummary, error) {
	var nextPageToken *string
	hasMore := true
	recommendations, err := collectPaged(ctx, func() bool { return hasMore }, func(ctx context.Context) ([]cetypes.SavingsPlansPurchaseRecommendation, error) {
		page := *base
		page.NextPageToken = nextPageToken
		out, err := getter.GetSavingsPlansPurchaseRecommendation(ctx, &page)
		if err != nil {
			return nil, fmt.Errorf("get savings plans purchase recommendation: %w", err)
		}
		nextPageToken = out.NextPageToken
		hasMore = out.NextPageToken != nil && *out.NextPageToken != ""
		if out.SavingsPlansPurchaseRecommendation == nil {
			return nil, nil
		}
		return []cetypes.SavingsPlansPurchaseRecommendation{*out.SavingsPlansPurchaseRecommendation}, nil
	})
	if err != nil {
		return SavingsPlansRecommendationSummary{}, err
	}
	return savingsPlansRecommendationSummary(recommendations), nil
}

// NormalizeSavingsPlansRecommendationOptions は API のクエリや本文で受け取った種類、対象期間、
// 予約期間、支払い方式を、既定値を適用した列挙値の文字列に正規化する。種類は空文字をエラーに
// し、それ以外の受け付けない値もエラーにする。
func NormalizeSavingsPlansRecommendationOptions(savingsPlansType, lookback, term, payment string) (normalizedType, normalizedLookback, normalizedTerm, normalizedPayment string, err error) {
	parsedType, err := parseSavingsPlansType(savingsPlansType)
	if err != nil {
		return "", "", "", "", err
	}
	normalizedLookbackPeriod, err := parseLookbackPeriod(lookback)
	if err != nil {
		return "", "", "", "", err
	}
	normalizedTermInYears, err := parseTermInYears(term)
	if err != nil {
		return "", "", "", "", err
	}
	normalizedPaymentOption, err := parsePaymentOption(payment)
	if err != nil {
		return "", "", "", "", err
	}
	return string(parsedType), string(normalizedLookbackPeriod), string(normalizedTermInYears), string(normalizedPaymentOption), nil
}

// parseSavingsPlansType は Savings Plans の種類の文字列を Cost Explorer の列挙値にする。
// 種類は既定値を持たず、空文字はエラーにする。
func parseSavingsPlansType(raw string) (cetypes.SupportedSavingsPlansType, error) {
	if raw == "" {
		return "", fmt.Errorf("%w: type is required", ErrInvalidReservationRecommendationOption)
	}
	switch cetypes.SupportedSavingsPlansType(raw) {
	case cetypes.SupportedSavingsPlansTypeComputeSp, cetypes.SupportedSavingsPlansTypeEc2InstanceSp, cetypes.SupportedSavingsPlansTypeDatabaseSp, cetypes.SupportedSavingsPlansTypeSagemakerSp:
		return cetypes.SupportedSavingsPlansType(raw), nil
	default:
		return "", fmt.Errorf("%w: type %q", ErrInvalidReservationRecommendationOption, raw)
	}
}

// savingsPlansRecommendationSummary は GetSavingsPlansPurchaseRecommendation の出力を
// サマリーへ変換する。各 Recommendation の詳細を 1 行ずつ出力し、合計の削減額は行の
// EstimatedMonthlySavingsAmount を加算し、合計削減率は合計削減額を合計 EstimatedOnDemandCost
// で割って求める。合計は小数 2 桁で表す。通貨は最初の空でないサマリーの値を使う。
// 出力が空でも Recommendations は nil ではなく空のスライスになる。
func savingsPlansRecommendationSummary(recommendations []cetypes.SavingsPlansPurchaseRecommendation) SavingsPlansRecommendationSummary {
	summary := SavingsPlansRecommendationSummary{
		Recommendations: make([]SavingsPlansRecommendationResource, 0),
	}
	var totalSavings, totalOnDemandCost float64
	for _, recommendation := range recommendations {
		summary.applySavingsPlansRecommendation(recommendation)
		for _, detail := range recommendation.SavingsPlansPurchaseRecommendationDetails {
			resource := savingsPlansRecommendationResource(detail)
			resource.SavingsPlansType = summary.SavingsPlansType
			resource.AccountScope = summary.AccountScope
			resource.LookbackPeriodInDays = summary.LookbackPeriodInDays
			resource.PaymentOption = summary.PaymentOption
			resource.TermInYears = summary.TermInYears
			summary.Recommendations = append(summary.Recommendations, resource)
			totalSavings += costAmount(detail.EstimatedMonthlySavingsAmount)
			totalOnDemandCost += costAmount(detail.EstimatedOnDemandCost)
		}
	}
	summary.EstimatedMonthlySavingsAmount = formatRecommendationAmount(totalSavings)
	if totalOnDemandCost != 0 {
		summary.EstimatedSavingsPercentage = formatRecommendationAmount(totalSavings / totalOnDemandCost * 100)
	}
	return summary
}

// applySavingsPlansRecommendation は 1 件の Recommendation の共通条件を、まだ埋まっていない
// サマリーのフィールドへ写す。複数の Recommendation があるときは最初の空でない値を使う。
func (s *SavingsPlansRecommendationSummary) applySavingsPlansRecommendation(recommendation cetypes.SavingsPlansPurchaseRecommendation) {
	setIfEmpty(&s.SavingsPlansType, string(recommendation.SavingsPlansType))
	setIfEmpty(&s.AccountScope, string(recommendation.AccountScope))
	setIfEmpty(&s.LookbackPeriodInDays, string(recommendation.LookbackPeriodInDays))
	setIfEmpty(&s.PaymentOption, string(recommendation.PaymentOption))
	setIfEmpty(&s.TermInYears, string(recommendation.TermInYears))
	if recommendation.SavingsPlansPurchaseRecommendationSummary != nil {
		setIfEmpty(&s.CurrencyCode, ptrStr(recommendation.SavingsPlansPurchaseRecommendationSummary.CurrencyCode))
		setIfEmpty(&s.HourlyCommitmentToPurchase, ptrStr(recommendation.SavingsPlansPurchaseRecommendationSummary.HourlyCommitmentToPurchase))
	}
}

// setIfEmpty は *dst が空のときだけ value を代入する。
func setIfEmpty(dst *string, value string) {
	if *dst == "" {
		*dst = value
	}
}

// savingsPlansRecommendationResource は推奨の詳細 1 件をリソースへ変換する。
// 金額と率は SDK の文字列をそのまま写し、nil は空文字にする。InstanceFamily は
// SavingsPlansDetails.InstanceFamily を使う。
func savingsPlansRecommendationResource(detail cetypes.SavingsPlansPurchaseRecommendationDetail) SavingsPlansRecommendationResource {
	instanceFamily := ""
	if detail.SavingsPlansDetails != nil {
		instanceFamily = ptrStr(detail.SavingsPlansDetails.InstanceFamily)
	}
	return SavingsPlansRecommendationResource{
		InstanceFamily:             instanceFamily,
		HourlyCommitmentToPurchase: ptrStr(detail.HourlyCommitmentToPurchase),
		EstimatedMonthlySavings:    ptrStr(detail.EstimatedMonthlySavingsAmount),
		EstimatedSavingsPercentage: ptrStr(detail.EstimatedSavingsPercentage),
		EstimatedROI:               ptrStr(detail.EstimatedROI),
		CurrencyCode:               ptrStr(detail.CurrencyCode),
	}
}
