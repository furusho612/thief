package aws

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
)

// ReservationService は RI のカバレッジと使用率を取得する対象のサービス。
type ReservationService string

// RI のカバレッジと使用率を取得できるサービス。
const (
	ReservationServiceEC2         ReservationService = "ec2"
	ReservationServiceRDS         ReservationService = "rds"
	ReservationServiceElastiCache ReservationService = "elasticache"
	ReservationServiceOpenSearch  ReservationService = "opensearch"
)

// ErrInvalidReservationService は ReservationService として受け付けない値のエラー。
var ErrInvalidReservationService = errors.New("invalid reservation service")

// ParseReservationService は API のクエリで受け取った文字列を ReservationService に変換する。
func ParseReservationService(raw string) (ReservationService, error) {
	switch ReservationService(raw) {
	case ReservationServiceEC2, ReservationServiceRDS, ReservationServiceElastiCache, ReservationServiceOpenSearch:
		return ReservationService(raw), nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidReservationService, raw)
	}
}

// costExplorerService は Cost Explorer の SERVICE 次元で使うサービス名を返す。
// 値は AWS の Cost Explorer が返す正式名に合わせる (frontend/src/components/StatsRow.tsx と同じ語彙)。
func (s ReservationService) costExplorerService() string {
	switch s {
	case ReservationServiceEC2:
		return "Amazon Elastic Compute Cloud - Compute"
	case ReservationServiceRDS:
		return "Amazon Relational Database Service"
	case ReservationServiceElastiCache:
		return "Amazon ElastiCache"
	case ReservationServiceOpenSearch:
		return "Amazon OpenSearch Service"
	default:
		return ""
	}
}

// ReservationSummary は 1 サービス分の RI のカバレッジ、使用率、購入済み一覧を保持する。
type ReservationSummary struct {
	StartTime         string                           `json:"start_time"`
	EndTime           string                           `json:"end_time"`
	Service           string                           `json:"service"`
	Coverage          []ReservationCoverageResource    `json:"coverage"`
	Utilization       []ReservationUtilizationResource `json:"utilization"`
	ReservedInstances []ReservedInstanceResource       `json:"reserved_instances"`
}

// ReservationCoverageResource は期間ごとの RI のカバレッジを保持する。
type ReservationCoverageResource struct {
	TimePeriod              string  `json:"time_period"`
	CoverageHoursPercentage float64 `json:"coverage_hours_percentage"`
	OnDemandHours           float64 `json:"on_demand_hours"`
	ReservedHours           float64 `json:"reserved_hours"`
	TotalRunningHours       float64 `json:"total_running_hours"`
	OnDemandCost            float64 `json:"on_demand_cost"`
}

// ReservationUtilizationResource は期間ごとの RI の使用率を保持する。
type ReservationUtilizationResource struct {
	TimePeriod            string  `json:"time_period"`
	UtilizationPercentage float64 `json:"utilization_percentage"`
	PurchasedHours        float64 `json:"purchased_hours"`
	TotalActualHours      float64 `json:"total_actual_hours"`
	UnusedHours           float64 `json:"unused_hours"`
	NetRISavings          float64 `json:"net_ri_savings"`
}

// ReservedInstanceResource は購入済みのリザーブドインスタンスを保持する。
// この issue では購入済み一覧を取得しないため、API は常に空配列を返す。
type ReservedInstanceResource struct {
	ID              string  `json:"id"`
	InstanceType    string  `json:"instance_type"`
	Count           int32   `json:"count"`
	State           string  `json:"state"`
	OfferingType    string  `json:"offering_type"`
	Scope           string  `json:"scope"`
	Platform        string  `json:"platform"`
	MultiAZ         bool    `json:"multi_az"`
	StartTime       string  `json:"start_time"`
	EndTime         string  `json:"end_time"`
	DurationSeconds int64   `json:"duration_seconds"`
	FixedPrice      float64 `json:"fixed_price"`
	UsagePrice      float64 `json:"usage_price"`
	Currency        string  `json:"currency"`
}

// SavingsPlansSummary は Savings Plans のカバレッジ、使用率、購入済み一覧を保持する。
type SavingsPlansSummary struct {
	StartTime    string                          `json:"start_time"`
	EndTime      string                          `json:"end_time"`
	Coverage     []SavingsPlansCoverageResource  `json:"coverage"`
	Utilization  SavingsPlansUtilizationResource `json:"utilization"`
	SavingsPlans []SavingsPlanResource           `json:"savings_plans"`
}

// SavingsPlansCoverageResource はサービス別の Savings Plans のカバレッジを保持する。
type SavingsPlansCoverageResource struct {
	Service                    string  `json:"service"`
	TimePeriod                 string  `json:"time_period"`
	CoveragePercentage         float64 `json:"coverage_percentage"`
	SpendCoveredBySavingsPlans float64 `json:"spend_covered_by_savings_plans"`
	OnDemandCost               float64 `json:"on_demand_cost"`
	TotalCost                  float64 `json:"total_cost"`
}

// SavingsPlansUtilizationResource は Savings Plans の全体の使用率を保持する。
type SavingsPlansUtilizationResource struct {
	UtilizationPercentage float64 `json:"utilization_percentage"`
	TotalCommitment       float64 `json:"total_commitment"`
	UsedCommitment        float64 `json:"used_commitment"`
	UnusedCommitment      float64 `json:"unused_commitment"`
	NetSavings            float64 `json:"net_savings"`
}

// SavingsPlanResource は購入済みの Savings Plans を保持する。
// この issue では購入済み一覧を取得しないため、API は常に空配列を返す。
type SavingsPlanResource struct {
	ID                string  `json:"id"`
	ARN               string  `json:"arn"`
	Type              string  `json:"type"`
	State             string  `json:"state"`
	Commitment        float64 `json:"commitment"`
	Currency          string  `json:"currency"`
	PaymentOption     string  `json:"payment_option"`
	TermSeconds       int64   `json:"term_seconds"`
	StartTime         string  `json:"start_time"`
	EndTime           string  `json:"end_time"`
	Region            string  `json:"region"`
	EC2InstanceFamily string  `json:"ec2_instance_family"`
	UpfrontPayment    float64 `json:"upfront_payment"`
	RecurringPayment  float64 `json:"recurring_payment"`
	Description       string  `json:"description"`
}

// reservationAPI は Cost Explorer SDK クライアントのうち、RI と Savings Plans の取得で
// 利用する操作の集合。テストでは手書きフェイクを差し込む。
type reservationAPI interface {
	GetReservationCoverage(ctx context.Context, params *costexplorer.GetReservationCoverageInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetReservationCoverageOutput, error)
	GetReservationUtilization(ctx context.Context, params *costexplorer.GetReservationUtilizationInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetReservationUtilizationOutput, error)
	GetSavingsPlansCoverage(ctx context.Context, params *costexplorer.GetSavingsPlansCoverageInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansCoverageOutput, error)
	GetSavingsPlansUtilization(ctx context.Context, params *costexplorer.GetSavingsPlansUtilizationInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansUtilizationOutput, error)
}

// ReservationQuery は RI のカバレッジと使用率の取得条件をまとめる。
type ReservationQuery struct {
	Profile     string
	Region      string
	Service     ReservationService
	Start       string
	End         string
	Granularity string
}

// GetReservationSummary は指定したサービスの RI のカバレッジ、使用率、購入済み一覧を返す。
// q.Service が空のときは EC2 を使う。開始日と終了日を両方受け取ったときだけその期間を使い、
// そうでなければ直近 30 日を使う。Cost Explorer の呼び出し先は us-east-1 固定とする
// (PRD の非機能要求)。q.Region は購入済み RI の取得 (後続の issue) で使う。
func GetReservationSummary(ctx context.Context, q ReservationQuery) (ReservationSummary, error) {
	if q.Service == "" {
		q.Service = ReservationServiceEC2
	}
	client, err := newCostExplorerClient(ctx, q.Profile, "us-east-1")
	if err != nil {
		return ReservationSummary{}, err
	}
	return getReservationSummary(ctx, client, q)
}

// getReservationSummary は Cost Explorer クライアントを受け取り、RI のカバレッジと使用率を
// 取得してリソースへ変換する。クライアントの生成と分離しているのは、送る入力を単体テストで
// 固定するためである。
func getReservationSummary(ctx context.Context, client reservationAPI, q ReservationQuery) (ReservationSummary, error) {
	start, end := reservationDateRange(q.Start, q.End)
	period := &cetypes.DateInterval{Start: aws.String(start), End: aws.String(end)}
	filter := costDimensionFilter(cetypes.DimensionService, []string{q.Service.costExplorerService()})
	gran := costGranularity(q.Granularity)

	coverageOut, err := client.GetReservationCoverage(ctx, &costexplorer.GetReservationCoverageInput{
		TimePeriod:  period,
		Filter:      &filter,
		Granularity: gran,
		Metrics:     []string{"Hour", "Cost"},
	})
	if err != nil {
		return ReservationSummary{}, fmt.Errorf("get reservation coverage: %w", err)
	}

	utilizationOut, err := client.GetReservationUtilization(ctx, &costexplorer.GetReservationUtilizationInput{
		TimePeriod:  period,
		Filter:      &filter,
		Granularity: gran,
	})
	if err != nil {
		return ReservationSummary{}, fmt.Errorf("get reservation utilization: %w", err)
	}

	return ReservationSummary{
		StartTime:         start,
		EndTime:           end,
		Service:           string(q.Service),
		Coverage:          reservationCoverageResources(coverageOut),
		Utilization:       reservationUtilizationResources(utilizationOut),
		ReservedInstances: []ReservedInstanceResource{},
	}, nil
}

// GetSavingsPlansSummary は Savings Plans の全体の使用率とサービス別のカバレッジを返す。
// Cost Explorer はグローバルなサービスのため us-east-1 を使う (GetCost と同じ)。
func GetSavingsPlansSummary(ctx context.Context, profile, start, end string) (SavingsPlansSummary, error) {
	client, err := newCostExplorerClient(ctx, profile, "us-east-1")
	if err != nil {
		return SavingsPlansSummary{}, err
	}
	return getSavingsPlansSummary(ctx, client, start, end)
}

// getSavingsPlansSummary は Cost Explorer クライアントを受け取り、Savings Plans の
// サービス別カバレッジと全体の使用率を取得してリソースへ変換する。
// GetSavingsPlansCoverage は GroupBy を指定すると Granularity を指定できないため、
// カバレッジの取得では Granularity を空のままにする。
func getSavingsPlansSummary(ctx context.Context, client reservationAPI, start, end string) (SavingsPlansSummary, error) {
	start, end = reservationDateRange(start, end)
	period := &cetypes.DateInterval{Start: aws.String(start), End: aws.String(end)}

	coverages, err := getSavingsPlansCoverages(ctx, client, period)
	if err != nil {
		return SavingsPlansSummary{}, err
	}

	utilizationOut, err := client.GetSavingsPlansUtilization(ctx, &costexplorer.GetSavingsPlansUtilizationInput{
		TimePeriod:  period,
		Granularity: cetypes.GranularityDaily,
	})
	if err != nil {
		return SavingsPlansSummary{}, fmt.Errorf("get savings plans utilization: %w", err)
	}

	return SavingsPlansSummary{
		StartTime:    start,
		EndTime:      end,
		Coverage:     savingsPlansCoverageResources(coverages),
		Utilization:  savingsPlansUtilizationResource(utilizationOut),
		SavingsPlans: []SavingsPlanResource{},
	}, nil
}

// getSavingsPlansCoverages は Savings Plans のサービス別カバレッジを NextToken が空になるまで
// 取得して連結する。GetSavingsPlansCoverage の MaxResults の既定は 20 のため、ページを
// 辿らないと 21 サービス目以降が欠落する。NextToken は nil と空文字のどちらでも停止する。
func getSavingsPlansCoverages(ctx context.Context, client reservationAPI, period *cetypes.DateInterval) ([]cetypes.SavingsPlansCoverage, error) {
	var coverages []cetypes.SavingsPlansCoverage
	var token *string
	for {
		out, err := client.GetSavingsPlansCoverage(ctx, &costexplorer.GetSavingsPlansCoverageInput{
			TimePeriod: period,
			GroupBy:    costGroupByDefinition("SERVICE"),
			Metrics:    []string{"SpendCoveredBySavingsPlans"},
			NextToken:  token,
		})
		if err != nil {
			return nil, fmt.Errorf("get savings plans coverage: %w", err)
		}
		coverages = append(coverages, out.SavingsPlansCoverages...)
		if out.NextToken == nil || *out.NextToken == "" {
			break
		}
		token = out.NextToken
	}
	return coverages, nil
}

// reservationDateRange は RI と Savings Plans の取得期間を決める。開始日と終了日を両方
// 受け取ったときはそのまま返し、そうでなければ UTC の前日を終了日、30 日前を開始日とする。
func reservationDateRange(start, end string) (string, string) {
	if start != "" && end != "" {
		return start, end
	}
	now := time.Now().UTC()
	return now.AddDate(0, 0, -30).Format("2006-01-02"), now.AddDate(0, 0, -1).Format("2006-01-02")
}

// costPercent は Cost Explorer が返す率の文字列を float64 に変換する。
// 率は "40%" のように末尾にパーセント記号を含む場合と含まない場合があるため、
// 末尾の記号を取り除いてから解析する。nil または解析できない文字列は 0 として扱う。
func costPercent(s *string) float64 {
	if s == nil {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(*s, "%"), 64)
	if err != nil {
		return 0
	}
	return v
}

// reservationCoverageResources は GetReservationCoverage の出力をリソースのスライスへ変換する。
// 出力が空でも nil ではなく空のスライスを返す。
func reservationCoverageResources(out *costexplorer.GetReservationCoverageOutput) []ReservationCoverageResource {
	resources := make([]ReservationCoverageResource, 0, len(out.CoveragesByTime))
	for _, coverage := range out.CoveragesByTime {
		resource := ReservationCoverageResource{TimePeriod: dateIntervalStart(coverage.TimePeriod)}
		if total := coverage.Total; total != nil {
			if hours := total.CoverageHours; hours != nil {
				resource.CoverageHoursPercentage = costPercent(hours.CoverageHoursPercentage)
				resource.OnDemandHours = costAmount(hours.OnDemandHours)
				resource.ReservedHours = costAmount(hours.ReservedHours)
				resource.TotalRunningHours = costAmount(hours.TotalRunningHours)
			}
			if cost := total.CoverageCost; cost != nil {
				resource.OnDemandCost = costAmount(cost.OnDemandCost)
			}
		}
		resources = append(resources, resource)
	}
	return resources
}

// reservationUtilizationResources は GetReservationUtilization の出力をリソースのスライスへ変換する。
// 出力が空でも nil ではなく空のスライスを返す。
func reservationUtilizationResources(out *costexplorer.GetReservationUtilizationOutput) []ReservationUtilizationResource {
	resources := make([]ReservationUtilizationResource, 0, len(out.UtilizationsByTime))
	for _, utilization := range out.UtilizationsByTime {
		resource := ReservationUtilizationResource{TimePeriod: dateIntervalStart(utilization.TimePeriod)}
		if total := utilization.Total; total != nil {
			resource.UtilizationPercentage = costPercent(total.UtilizationPercentage)
			resource.PurchasedHours = costAmount(total.PurchasedHours)
			resource.TotalActualHours = costAmount(total.TotalActualHours)
			resource.UnusedHours = costAmount(total.UnusedHours)
			resource.NetRISavings = costAmount(total.NetRISavings)
		}
		resources = append(resources, resource)
	}
	return resources
}

// savingsPlansCoverageResources は GetSavingsPlansCoverage の全ページを連結したカバレッジを
// リソースのスライスへ変換する。GroupBy を SERVICE の 1 つだけにしているため、Attributes には
// サービス名が 1 つだけ入る。出力が空でも nil ではなく空のスライスを返す。
func savingsPlansCoverageResources(coverages []cetypes.SavingsPlansCoverage) []SavingsPlansCoverageResource {
	resources := make([]SavingsPlansCoverageResource, 0, len(coverages))
	for _, coverage := range coverages {
		resource := SavingsPlansCoverageResource{
			Service:    savingsPlansCoverageService(coverage.Attributes),
			TimePeriod: dateIntervalStart(coverage.TimePeriod),
		}
		if data := coverage.Coverage; data != nil {
			resource.CoveragePercentage = costPercent(data.CoveragePercentage)
			resource.SpendCoveredBySavingsPlans = costAmount(data.SpendCoveredBySavingsPlans)
			resource.OnDemandCost = costAmount(data.OnDemandCost)
			resource.TotalCost = costAmount(data.TotalCost)
		}
		resources = append(resources, resource)
	}
	return resources
}

// savingsPlansUtilizationResource は GetSavingsPlansUtilization の出力の合計から、
// 全体の使用率のリソースを作る。出力が空でもゼロ値のリソースを返す。
func savingsPlansUtilizationResource(out *costexplorer.GetSavingsPlansUtilizationOutput) SavingsPlansUtilizationResource {
	var resource SavingsPlansUtilizationResource
	if out.Total == nil {
		return resource
	}
	if utilization := out.Total.Utilization; utilization != nil {
		resource.UtilizationPercentage = costPercent(utilization.UtilizationPercentage)
		resource.TotalCommitment = costAmount(utilization.TotalCommitment)
		resource.UsedCommitment = costAmount(utilization.UsedCommitment)
		resource.UnusedCommitment = costAmount(utilization.UnusedCommitment)
	}
	if savings := out.Total.Savings; savings != nil {
		resource.NetSavings = costAmount(savings.NetSavings)
	}
	return resource
}

// savingsPlansCoverageService は GroupBy の Attributes からサービス名を取り出す。
// Attributes はサービス名 1 つだけを持つが、Go の map は順序を持たないため、値が 1 つの
// 場合だけ値を返し、それ以外は空文字にする。
func savingsPlansCoverageService(attributes map[string]string) string {
	if len(attributes) != 1 {
		return ""
	}
	for _, value := range attributes {
		return value
	}
	return ""
}

// dateIntervalStart は DateInterval の開始日を返す。nil のときは空文字を返す。
func dateIntervalStart(interval *cetypes.DateInterval) string {
	if interval == nil {
		return ""
	}
	return ptrStr(interval.Start)
}
