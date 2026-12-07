// 対応する要求: FR-33 (AWS の RI と Savings Plans の状況)。
// このファイルは issue 0248 が追加した RI の購入推奨の取得層 (列挙値の正規化、SDK 出力からの
// 変換、取得入力の組み立て、ページの連結) を検証する。Cost Explorer はローカルで再現できず、
// 実 AWS へ接続するテストも書けないため、入力の組み立てと変換の検証に限り、手書きのフェイクを
// 差し込む。
package aws

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
	"github.com/google/go-cmp/cmp"
)

// fakeReservationRecommendationPaginator は reservationRecommendationPaginator の手書き
// フェイク。pages を呼び出し順に返し、err が設定されているときは次のページでエラーを返す。
type fakeReservationRecommendationPaginator struct {
	pages []*costexplorer.GetReservationPurchaseRecommendationOutput
	index int
	err   error
}

func (f *fakeReservationRecommendationPaginator) HasMorePages() bool {
	return f.index < len(f.pages)
}

func (f *fakeReservationRecommendationPaginator) NextPage(_ context.Context, _ ...func(*costexplorer.Options)) (*costexplorer.GetReservationPurchaseRecommendationOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	page := f.pages[f.index]
	f.index++
	return page, nil
}

func TestParseLookbackPeriod(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    cetypes.LookbackPeriodInDays
		wantErr bool
	}{
		{name: "empty uses thirty days", raw: "", want: cetypes.LookbackPeriodInDaysThirtyDays},
		{name: "seven days", raw: "SEVEN_DAYS", want: cetypes.LookbackPeriodInDaysSevenDays},
		{name: "thirty days", raw: "THIRTY_DAYS", want: cetypes.LookbackPeriodInDaysThirtyDays},
		{name: "sixty days", raw: "SIXTY_DAYS", want: cetypes.LookbackPeriodInDaysSixtyDays},
		{name: "unknown", raw: "NINETY_DAYS", wantErr: true},
		{name: "lowercase", raw: "thirty_days", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLookbackPeriod(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidReservationRecommendationOption) {
					t.Fatalf("err = %v, want ErrInvalidReservationRecommendationOption", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("lookback = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseTermInYears(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    cetypes.TermInYears
		wantErr bool
	}{
		{name: "empty uses one year", raw: "", want: cetypes.TermInYearsOneYear},
		{name: "one year", raw: "ONE_YEAR", want: cetypes.TermInYearsOneYear},
		{name: "three years", raw: "THREE_YEARS", want: cetypes.TermInYearsThreeYears},
		{name: "unknown", raw: "FIVE_YEARS", wantErr: true},
		{name: "lowercase", raw: "one_year", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTermInYears(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidReservationRecommendationOption) {
					t.Fatalf("err = %v, want ErrInvalidReservationRecommendationOption", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("term = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParsePaymentOption(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    cetypes.PaymentOption
		wantErr bool
	}{
		{name: "empty uses no upfront", raw: "", want: cetypes.PaymentOptionNoUpfront},
		{name: "no upfront", raw: "NO_UPFRONT", want: cetypes.PaymentOptionNoUpfront},
		{name: "partial upfront", raw: "PARTIAL_UPFRONT", want: cetypes.PaymentOptionPartialUpfront},
		{name: "all upfront", raw: "ALL_UPFRONT", want: cetypes.PaymentOptionAllUpfront},
		{name: "unknown", raw: "SOME_UPFRONT", wantErr: true},
		{name: "lowercase", raw: "no_upfront", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePaymentOption(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidReservationRecommendationOption) {
					t.Fatalf("err = %v, want ErrInvalidReservationRecommendationOption", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("payment = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestNormalizeReservationRecommendationOptions は空文字と明示値が同じ正規化値になり、
// 既定値以外の受理値も通り、不正値でエラーになることを固定する。
func TestNormalizeReservationRecommendationOptions(t *testing.T) {
	t.Run("empty and explicit defaults normalize to the same values", func(t *testing.T) {
		emptyLookback, emptyTerm, emptyPayment, err := NormalizeReservationRecommendationOptions("", "", "")
		if err != nil {
			t.Fatalf("empty options: %v", err)
		}
		explicitLookback, explicitTerm, explicitPayment, err := NormalizeReservationRecommendationOptions("THIRTY_DAYS", "ONE_YEAR", "NO_UPFRONT")
		if err != nil {
			t.Fatalf("explicit defaults: %v", err)
		}
		if emptyLookback != explicitLookback || emptyTerm != explicitTerm || emptyPayment != explicitPayment {
			t.Errorf("empty = (%q, %q, %q), explicit = (%q, %q, %q), want the same",
				emptyLookback, emptyTerm, emptyPayment, explicitLookback, explicitTerm, explicitPayment)
		}
		if emptyLookback != "THIRTY_DAYS" || emptyTerm != "ONE_YEAR" || emptyPayment != "NO_UPFRONT" {
			t.Errorf("normalized = (%q, %q, %q), want (THIRTY_DAYS, ONE_YEAR, NO_UPFRONT)",
				emptyLookback, emptyTerm, emptyPayment)
		}
	})

	t.Run("accepted non-default values pass through", func(t *testing.T) {
		lookback, term, payment, err := NormalizeReservationRecommendationOptions("SIXTY_DAYS", "THREE_YEARS", "ALL_UPFRONT")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if lookback != "SIXTY_DAYS" || term != "THREE_YEARS" || payment != "ALL_UPFRONT" {
			t.Errorf("normalized = (%q, %q, %q), want (SIXTY_DAYS, THREE_YEARS, ALL_UPFRONT)", lookback, term, payment)
		}
	})

	tests := []struct {
		name           string
		lookback, term string
		payment        string
	}{
		{name: "invalid lookback", lookback: "NINETY_DAYS", term: "ONE_YEAR", payment: "NO_UPFRONT"},
		{name: "invalid term", lookback: "THIRTY_DAYS", term: "FIVE_YEARS", payment: "NO_UPFRONT"},
		{name: "invalid payment", lookback: "THIRTY_DAYS", term: "ONE_YEAR", payment: "SOME_UPFRONT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, err := NormalizeReservationRecommendationOptions(tt.lookback, tt.term, tt.payment)
			if !errors.Is(err, ErrInvalidReservationRecommendationOption) {
				t.Fatalf("err = %v, want ErrInvalidReservationRecommendationOption", err)
			}
		})
	}
}

// TestReservationRecommendationDetailInstanceType は 4 サービスそれぞれの InstanceDetails から
// 対応するインスタンス種別を取り出し、推奨数、推定月額コスト (購入した場合とオンデマンド)、
// 推定月額の削減額、削減率、通貨を写すことを固定する。対応しない次元しか持たないときと
// InstanceDetails が nil のときは空文字になることも固定する。
func TestReservationRecommendationDetailInstanceType(t *testing.T) {
	detail := func(details *cetypes.InstanceDetails) cetypes.ReservationPurchaseRecommendationDetail {
		return cetypes.ReservationPurchaseRecommendationDetail{
			InstanceDetails:                        details,
			RecommendedNumberOfInstancesToPurchase: aws.String("3"),
			RecurringStandardMonthlyCost:           aws.String("12.34"),
			EstimatedMonthlyOnDemandCost:           aws.String("120.50"),
			EstimatedMonthlySavingsAmount:          aws.String("30.25"),
			EstimatedMonthlySavingsPercentage:      aws.String("20.1"),
			CurrencyCode:                           aws.String("USD"),
		}
	}

	tests := []struct {
		name         string
		service      ReservationService
		details      *cetypes.InstanceDetails
		wantInstance string
	}{
		{
			name:    "ec2",
			service: ReservationServiceEC2,
			details: &cetypes.InstanceDetails{
				EC2InstanceDetails: &cetypes.EC2InstanceDetails{InstanceType: aws.String("m5.large")},
			},
			wantInstance: "m5.large",
		},
		{
			name:    "rds",
			service: ReservationServiceRDS,
			details: &cetypes.InstanceDetails{
				RDSInstanceDetails: &cetypes.RDSInstanceDetails{InstanceType: aws.String("db.r5.large")},
			},
			wantInstance: "db.r5.large",
		},
		{
			name:    "elasticache",
			service: ReservationServiceElastiCache,
			details: &cetypes.InstanceDetails{
				ElastiCacheInstanceDetails: &cetypes.ElastiCacheInstanceDetails{NodeType: aws.String("cache.r6g.large")},
			},
			wantInstance: "cache.r6g.large",
		},
		{
			name:    "opensearch",
			service: ReservationServiceOpenSearch,
			details: &cetypes.InstanceDetails{
				ESInstanceDetails: &cetypes.ESInstanceDetails{InstanceClass: aws.String("r6g.large.search")},
			},
			wantInstance: "r6g.large.search",
		},
		{
			name:    "mismatched dimension",
			service: ReservationServiceEC2,
			details: &cetypes.InstanceDetails{
				RDSInstanceDetails: &cetypes.RDSInstanceDetails{InstanceType: aws.String("db.r5.large")},
			},
			wantInstance: "",
		},
		{
			name:         "nil details",
			service:      ReservationServiceEC2,
			details:      nil,
			wantInstance: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := ReservationRecommendationResource{
				Service:                      string(tt.service),
				InstanceType:                 tt.wantInstance,
				RecommendedCount:             "3",
				EstimatedMonthlyCost:         "12.34",
				EstimatedMonthlyOnDemandCost: "120.50",
				EstimatedMonthlySavings:      "30.25",
				EstimatedSavingsPercentage:   "20.1",
				CurrencyCode:                 "USD",
			}
			if diff := cmp.Diff(want, reservationRecommendationDetail(tt.service, detail(tt.details))); diff != "" {
				t.Errorf("detail mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// TestReservationRecommendationDetailNilAmounts は nil の金額と率が空文字になることを固定する。
func TestReservationRecommendationDetailNilAmounts(t *testing.T) {
	got := reservationRecommendationDetail(ReservationServiceEC2, cetypes.ReservationPurchaseRecommendationDetail{})
	want := ReservationRecommendationResource{Service: "ec2"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("detail mismatch (-want +got):\n%s", diff)
	}
}

// TestReservationRecommendationSummary は全 Recommendation の全 RecommendationDetails を
// 平坦化し、合計の削減額と削減率を行の値の合計から計算することを固定する。通貨は最初の
// 空でない RecommendationSummary.CurrencyCode を使う。
func TestReservationRecommendationSummary(t *testing.T) {
	recommendations := []cetypes.ReservationPurchaseRecommendation{
		{
			AccountScope:         cetypes.AccountScopeLinked,
			LookbackPeriodInDays: cetypes.LookbackPeriodInDaysSixtyDays,
			PaymentOption:        cetypes.PaymentOptionPartialUpfront,
			TermInYears:          cetypes.TermInYearsThreeYears,
			// 通貨が空のサマリーは読み飛ばす。
			RecommendationSummary: &cetypes.ReservationPurchaseRecommendationSummary{
				CurrencyCode: aws.String(""),
			},
			RecommendationDetails: []cetypes.ReservationPurchaseRecommendationDetail{
				{
					InstanceDetails: &cetypes.InstanceDetails{
						EC2InstanceDetails: &cetypes.EC2InstanceDetails{InstanceType: aws.String("m5.large")},
					},
					RecommendedNumberOfInstancesToPurchase: aws.String("2"),
					RecurringStandardMonthlyCost:           aws.String("12.34"),
					EstimatedMonthlyOnDemandCost:           aws.String("100"),
					EstimatedMonthlySavingsAmount:          aws.String("20"),
					EstimatedMonthlySavingsPercentage:      aws.String("20"),
					CurrencyCode:                           aws.String("USD"),
				},
				{
					InstanceDetails: &cetypes.InstanceDetails{
						EC2InstanceDetails: &cetypes.EC2InstanceDetails{InstanceType: aws.String("c5.xlarge")},
					},
					RecommendedNumberOfInstancesToPurchase: aws.String("1"),
					EstimatedMonthlyOnDemandCost:           aws.String("50"),
					EstimatedMonthlySavingsAmount:          aws.String("10"),
					CurrencyCode:                           aws.String("USD"),
				},
			},
		},
		{
			RecommendationSummary: &cetypes.ReservationPurchaseRecommendationSummary{
				CurrencyCode: aws.String("USD"),
			},
			RecommendationDetails: []cetypes.ReservationPurchaseRecommendationDetail{
				{
					InstanceDetails: &cetypes.InstanceDetails{
						EC2InstanceDetails: &cetypes.EC2InstanceDetails{InstanceType: aws.String("t3.micro")},
					},
					EstimatedMonthlyOnDemandCost:  aws.String("50"),
					EstimatedMonthlySavingsAmount: aws.String("5"),
					CurrencyCode:                  aws.String("USD"),
				},
			},
		},
	}

	want := ReservationRecommendationSummary{
		Service:                                "ec2",
		CurrencyCode:                           "USD",
		TotalEstimatedMonthlySavingsAmount:     "35.00",
		TotalEstimatedMonthlySavingsPercentage: "17.50",
		Recommendations: []ReservationRecommendationResource{
			{
				Service:                      "ec2",
				AccountScope:                 string(cetypes.AccountScopeLinked),
				LookbackPeriodInDays:         string(cetypes.LookbackPeriodInDaysSixtyDays),
				PaymentOption:                string(cetypes.PaymentOptionPartialUpfront),
				TermInYears:                  string(cetypes.TermInYearsThreeYears),
				InstanceType:                 "m5.large",
				RecommendedCount:             "2",
				EstimatedMonthlyCost:         "12.34",
				EstimatedMonthlyOnDemandCost: "100",
				EstimatedMonthlySavings:      "20",
				EstimatedSavingsPercentage:   "20",
				CurrencyCode:                 "USD",
			},
			{
				Service:                      "ec2",
				AccountScope:                 string(cetypes.AccountScopeLinked),
				LookbackPeriodInDays:         string(cetypes.LookbackPeriodInDaysSixtyDays),
				PaymentOption:                string(cetypes.PaymentOptionPartialUpfront),
				TermInYears:                  string(cetypes.TermInYearsThreeYears),
				InstanceType:                 "c5.xlarge",
				RecommendedCount:             "1",
				EstimatedMonthlyOnDemandCost: "50",
				EstimatedMonthlySavings:      "10",
				CurrencyCode:                 "USD",
			},
			{
				Service:                      "ec2",
				InstanceType:                 "t3.micro",
				EstimatedMonthlyOnDemandCost: "50",
				EstimatedMonthlySavings:      "5",
				CurrencyCode:                 "USD",
			},
		},
	}
	if diff := cmp.Diff(want, reservationRecommendationSummary(ReservationServiceEC2, recommendations)); diff != "" {
		t.Errorf("summary mismatch (-want +got):\n%s", diff)
	}
}

// TestReservationRecommendationSummaryZeroOnDemand は合計オンデマンドコストが 0 のとき、
// 合計削減率を空文字にすることを固定する。
func TestReservationRecommendationSummaryZeroOnDemand(t *testing.T) {
	recommendations := []cetypes.ReservationPurchaseRecommendation{{
		RecommendationDetails: []cetypes.ReservationPurchaseRecommendationDetail{{
			EstimatedMonthlySavingsAmount: aws.String("10"),
			EstimatedMonthlyOnDemandCost:  aws.String("0"),
		}},
	}}
	got := reservationRecommendationSummary(ReservationServiceEC2, recommendations)
	if got.TotalEstimatedMonthlySavingsAmount != "10.00" {
		t.Errorf("total savings amount = %q, want 10.00", got.TotalEstimatedMonthlySavingsAmount)
	}
	if got.TotalEstimatedMonthlySavingsPercentage != "" {
		t.Errorf("total savings percentage = %q, want empty", got.TotalEstimatedMonthlySavingsPercentage)
	}
}

// TestReservationRecommendationSummaryEmpty は推奨が空のとき Recommendations が nil ではなく
// 空配列になり、合計削減額が 0.00、合計削減率と通貨が空文字になることを固定する。
func TestReservationRecommendationSummaryEmpty(t *testing.T) {
	got := reservationRecommendationSummary(ReservationServiceRDS, nil)
	want := ReservationRecommendationSummary{
		Service:                            "rds",
		TotalEstimatedMonthlySavingsAmount: "0.00",
		Recommendations:                    []ReservationRecommendationResource{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("summary mismatch (-want +got):\n%s", diff)
	}
	if got.Recommendations == nil {
		t.Error("recommendations is nil, want empty slice")
	}
}

// TestReservationRecommendationInput は Cost Explorer に送る対象期間、予約期間、支払い方式を
// 固定する。
func TestReservationRecommendationInput(t *testing.T) {
	input := reservationRecommendationInput(
		ReservationServiceRDS,
		cetypes.LookbackPeriodInDaysSixtyDays,
		cetypes.TermInYearsThreeYears,
		cetypes.PaymentOptionAllUpfront,
	)
	if service := ptrStr(input.Service); service != "Amazon Relational Database Service" {
		t.Errorf("Service = %q, want Amazon Relational Database Service", service)
	}
	if input.LookbackPeriodInDays != cetypes.LookbackPeriodInDaysSixtyDays {
		t.Errorf("LookbackPeriodInDays = %q, want %q", input.LookbackPeriodInDays, cetypes.LookbackPeriodInDaysSixtyDays)
	}
	if input.TermInYears != cetypes.TermInYearsThreeYears {
		t.Errorf("TermInYears = %q, want %q", input.TermInYears, cetypes.TermInYearsThreeYears)
	}
	if input.PaymentOption != cetypes.PaymentOptionAllUpfront {
		t.Errorf("PaymentOption = %q, want %q", input.PaymentOption, cetypes.PaymentOptionAllUpfront)
	}
}

// TestReservationRecommendationInputSendsService は 4 サービスそれぞれで Cost Explorer の
// SERVICE に正式名を渡すことを固定する。
func TestReservationRecommendationInputSendsService(t *testing.T) {
	tests := []struct {
		name           string
		service        ReservationService
		costExplorerID string
	}{
		{name: "ec2", service: ReservationServiceEC2, costExplorerID: "Amazon Elastic Compute Cloud - Compute"},
		{name: "rds", service: ReservationServiceRDS, costExplorerID: "Amazon Relational Database Service"},
		{name: "elasticache", service: ReservationServiceElastiCache, costExplorerID: "Amazon ElastiCache"},
		{name: "opensearch", service: ReservationServiceOpenSearch, costExplorerID: "Amazon OpenSearch Service"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := reservationRecommendationInput(
				tt.service,
				cetypes.LookbackPeriodInDaysThirtyDays,
				cetypes.TermInYearsOneYear,
				cetypes.PaymentOptionNoUpfront,
			)
			if service := ptrStr(input.Service); service != tt.costExplorerID {
				t.Errorf("Service = %q, want %q", service, tt.costExplorerID)
			}
		})
	}
}

// TestGetReservationRecommendationsPaginates は NextPageToken を持つ 2 ページを取得し、
// Recommendations を連結することを固定する。
func TestGetReservationRecommendationsPaginates(t *testing.T) {
	first := &costexplorer.GetReservationPurchaseRecommendationOutput{
		NextPageToken: aws.String("page-2"),
		Recommendations: []cetypes.ReservationPurchaseRecommendation{{
			RecommendationDetails: []cetypes.ReservationPurchaseRecommendationDetail{{
				InstanceDetails: &cetypes.InstanceDetails{
					EC2InstanceDetails: &cetypes.EC2InstanceDetails{InstanceType: aws.String("m5.large")},
				},
			}},
		}},
	}
	second := &costexplorer.GetReservationPurchaseRecommendationOutput{
		Recommendations: []cetypes.ReservationPurchaseRecommendation{{
			RecommendationDetails: []cetypes.ReservationPurchaseRecommendationDetail{{
				InstanceDetails: &cetypes.InstanceDetails{
					EC2InstanceDetails: &cetypes.EC2InstanceDetails{InstanceType: aws.String("c5.xlarge")},
				},
			}},
		}},
	}
	paginator := &fakeReservationRecommendationPaginator{pages: []*costexplorer.GetReservationPurchaseRecommendationOutput{first, second}}

	got, err := getReservationRecommendations(context.Background(), paginator, ReservationServiceEC2)
	if err != nil {
		t.Fatalf("getReservationRecommendations: %v", err)
	}
	if len(got.Recommendations) != 2 {
		t.Fatalf("recommendations length = %d, want 2", len(got.Recommendations))
	}
	if got.Recommendations[0].InstanceType != "m5.large" {
		t.Errorf("first instance type = %q, want m5.large", got.Recommendations[0].InstanceType)
	}
	if got.Recommendations[1].InstanceType != "c5.xlarge" {
		t.Errorf("second instance type = %q, want c5.xlarge", got.Recommendations[1].InstanceType)
	}
	if paginator.index != 2 {
		t.Errorf("pages read = %d, want 2", paginator.index)
	}
}

// TestGetReservationRecommendationsPropagatesError は取得エラーをラップして返すことを固定する。
func TestGetReservationRecommendationsPropagatesError(t *testing.T) {
	wantErr := errors.New("recommendation failed")
	paginator := &fakeReservationRecommendationPaginator{
		pages: []*costexplorer.GetReservationPurchaseRecommendationOutput{{}},
		err:   wantErr,
	}
	_, err := getReservationRecommendations(context.Background(), paginator, ReservationServiceEC2)
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want wrapped %v", err, wantErr)
	}
}

// TestGetReservationRecommendationsRejectsInvalidService は入口の Service 検証が不正値を
// 拒否することを固定する。検証はクライアント生成より前に行われるため、実 AWS へは接続しない。
func TestGetReservationRecommendationsRejectsInvalidService(t *testing.T) {
	_, err := GetReservationRecommendations(context.Background(), ReservationRecommendationQuery{
		Profile:  "prod",
		Service:  ReservationService("lambda"),
		Lookback: "THIRTY_DAYS",
		Term:     "ONE_YEAR",
		Payment:  "NO_UPFRONT",
	})
	if !errors.Is(err, ErrInvalidReservationService) {
		t.Fatalf("err = %v, want ErrInvalidReservationService", err)
	}
}

// fakeSavingsPlansRecommendationGetter は savingsPlansRecommendationGetter の手書きフェイク。
// pages を呼び出し順に返し、err が設定されているときは次のページでエラーを返す。受け取った
// 入力を inputs に、NextPageToken を tokens に記録する。
type fakeSavingsPlansRecommendationGetter struct {
	pages  []*costexplorer.GetSavingsPlansPurchaseRecommendationOutput
	index  int
	err    error
	inputs []costexplorer.GetSavingsPlansPurchaseRecommendationInput
	tokens []*string
}

func (f *fakeSavingsPlansRecommendationGetter) GetSavingsPlansPurchaseRecommendation(_ context.Context, params *costexplorer.GetSavingsPlansPurchaseRecommendationInput, _ ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansPurchaseRecommendationOutput, error) {
	f.inputs = append(f.inputs, *params)
	f.tokens = append(f.tokens, params.NextPageToken)
	if f.err != nil {
		return nil, f.err
	}
	page := f.pages[f.index]
	f.index++
	return page, nil
}

// fakeSavingsPlansRecommendationStarter は savingsPlansRecommendationStarter の手書きフェイク。
type fakeSavingsPlansRecommendationStarter struct {
	output *costexplorer.StartSavingsPlansPurchaseRecommendationGenerationOutput
	err    error
	calls  int
}

func (f *fakeSavingsPlansRecommendationStarter) StartSavingsPlansPurchaseRecommendationGeneration(_ context.Context, _ *costexplorer.StartSavingsPlansPurchaseRecommendationGenerationInput, _ ...func(*costexplorer.Options)) (*costexplorer.StartSavingsPlansPurchaseRecommendationGenerationOutput, error) {
	f.calls++
	return f.output, f.err
}

// TestParseSavingsPlansType は Savings Plans の種類が 4 種類だけを受け付け、空文字とそれ以外で
// エラーになることを固定する。
func TestParseSavingsPlansType(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    cetypes.SupportedSavingsPlansType
		wantErr bool
	}{
		{name: "compute", raw: "COMPUTE_SP", want: cetypes.SupportedSavingsPlansTypeComputeSp},
		{name: "ec2 instance", raw: "EC2_INSTANCE_SP", want: cetypes.SupportedSavingsPlansTypeEc2InstanceSp},
		{name: "database", raw: "DATABASE_SP", want: cetypes.SupportedSavingsPlansTypeDatabaseSp},
		{name: "sagemaker", raw: "SAGEMAKER_SP", want: cetypes.SupportedSavingsPlansTypeSagemakerSp},
		{name: "empty", raw: "", wantErr: true},
		{name: "unknown", raw: "LAMBDA_SP", wantErr: true},
		{name: "lowercase", raw: "compute_sp", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSavingsPlansType(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidReservationRecommendationOption) {
					t.Fatalf("err = %v, want ErrInvalidReservationRecommendationOption", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("type = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestNormalizeSavingsPlansRecommendationOptions は対象期間、予約期間、支払い方式の空文字と
// 明示値が同じ正規化値になり、種類は必須で、不正値でエラーになることを固定する。
func TestNormalizeSavingsPlansRecommendationOptions(t *testing.T) {
	t.Run("empty defaults normalize to the same values", func(t *testing.T) {
		emptyType, emptyLookback, emptyTerm, emptyPayment, err := NormalizeSavingsPlansRecommendationOptions("COMPUTE_SP", "", "", "")
		if err != nil {
			t.Fatalf("empty options: %v", err)
		}
		explicitType, explicitLookback, explicitTerm, explicitPayment, err := NormalizeSavingsPlansRecommendationOptions("COMPUTE_SP", "THIRTY_DAYS", "ONE_YEAR", "NO_UPFRONT")
		if err != nil {
			t.Fatalf("explicit defaults: %v", err)
		}
		if emptyType != explicitType || emptyLookback != explicitLookback || emptyTerm != explicitTerm || emptyPayment != explicitPayment {
			t.Errorf("empty = (%q, %q, %q, %q), explicit = (%q, %q, %q, %q), want the same",
				emptyType, emptyLookback, emptyTerm, emptyPayment, explicitType, explicitLookback, explicitTerm, explicitPayment)
		}
		if emptyType != "COMPUTE_SP" || emptyLookback != "THIRTY_DAYS" || emptyTerm != "ONE_YEAR" || emptyPayment != "NO_UPFRONT" {
			t.Errorf("normalized = (%q, %q, %q, %q), want (COMPUTE_SP, THIRTY_DAYS, ONE_YEAR, NO_UPFRONT)",
				emptyType, emptyLookback, emptyTerm, emptyPayment)
		}
	})

	t.Run("accepted non-default values pass through", func(t *testing.T) {
		savingsPlansType, lookback, term, payment, err := NormalizeSavingsPlansRecommendationOptions("DATABASE_SP", "SIXTY_DAYS", "THREE_YEARS", "ALL_UPFRONT")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if savingsPlansType != "DATABASE_SP" || lookback != "SIXTY_DAYS" || term != "THREE_YEARS" || payment != "ALL_UPFRONT" {
			t.Errorf("normalized = (%q, %q, %q, %q), want (DATABASE_SP, SIXTY_DAYS, THREE_YEARS, ALL_UPFRONT)", savingsPlansType, lookback, term, payment)
		}
	})

	tests := []struct {
		name                       string
		savingsPlansType, lookback string
		term, payment              string
	}{
		{name: "empty type", savingsPlansType: "", lookback: "THIRTY_DAYS", term: "ONE_YEAR", payment: "NO_UPFRONT"},
		{name: "invalid type", savingsPlansType: "LAMBDA_SP", lookback: "THIRTY_DAYS", term: "ONE_YEAR", payment: "NO_UPFRONT"},
		{name: "invalid lookback", savingsPlansType: "COMPUTE_SP", lookback: "NINETY_DAYS", term: "ONE_YEAR", payment: "NO_UPFRONT"},
		{name: "invalid term", savingsPlansType: "COMPUTE_SP", lookback: "THIRTY_DAYS", term: "FIVE_YEARS", payment: "NO_UPFRONT"},
		{name: "invalid payment", savingsPlansType: "COMPUTE_SP", lookback: "THIRTY_DAYS", term: "ONE_YEAR", payment: "SOME_UPFRONT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, _, err := NormalizeSavingsPlansRecommendationOptions(tt.savingsPlansType, tt.lookback, tt.term, tt.payment)
			if !errors.Is(err, ErrInvalidReservationRecommendationOption) {
				t.Fatalf("err = %v, want ErrInvalidReservationRecommendationOption", err)
			}
		})
	}
}

// TestSavingsPlansRecommendationResource は推奨の詳細からインスタンスファミリ、時間あたりの
// コミットメント、推定月額の削減額、削減率、ROI、通貨を写すことを固定する。SavingsPlansDetails
// と金額が nil のときは空文字になることも固定する。
func TestSavingsPlansRecommendationResource(t *testing.T) {
	detail := cetypes.SavingsPlansPurchaseRecommendationDetail{
		SavingsPlansDetails:           &cetypes.SavingsPlansDetails{InstanceFamily: aws.String("m5")},
		HourlyCommitmentToPurchase:    aws.String("1.23"),
		EstimatedMonthlySavingsAmount: aws.String("45.67"),
		EstimatedSavingsPercentage:    aws.String("22.5"),
		EstimatedROI:                  aws.String("31.2"),
		CurrencyCode:                  aws.String("USD"),
	}
	want := SavingsPlansRecommendationResource{
		InstanceFamily:             "m5",
		HourlyCommitmentToPurchase: "1.23",
		EstimatedMonthlySavings:    "45.67",
		EstimatedSavingsPercentage: "22.5",
		EstimatedROI:               "31.2",
		CurrencyCode:               "USD",
	}
	if diff := cmp.Diff(want, savingsPlansRecommendationResource(detail)); diff != "" {
		t.Errorf("resource mismatch (-want +got):\n%s", diff)
	}

	got := savingsPlansRecommendationResource(cetypes.SavingsPlansPurchaseRecommendationDetail{})
	if diff := cmp.Diff(SavingsPlansRecommendationResource{}, got); diff != "" {
		t.Errorf("nil detail mismatch (-want +got):\n%s", diff)
	}
}

// TestSavingsPlansRecommendationSummary は各詳細を 1 行ずつ出力し、共通条件とサマリーを写し、
// 合計の削減額と削減率を行の値の合計から計算することを固定する。
func TestSavingsPlansRecommendationSummary(t *testing.T) {
	recommendations := []cetypes.SavingsPlansPurchaseRecommendation{
		{
			SavingsPlansType:     cetypes.SupportedSavingsPlansTypeComputeSp,
			AccountScope:         cetypes.AccountScopePayer,
			LookbackPeriodInDays: cetypes.LookbackPeriodInDaysThirtyDays,
			PaymentOption:        cetypes.PaymentOptionNoUpfront,
			TermInYears:          cetypes.TermInYearsOneYear,
			SavingsPlansPurchaseRecommendationSummary: &cetypes.SavingsPlansPurchaseRecommendationSummary{
				CurrencyCode:               aws.String("USD"),
				HourlyCommitmentToPurchase: aws.String("1.23"),
			},
			SavingsPlansPurchaseRecommendationDetails: []cetypes.SavingsPlansPurchaseRecommendationDetail{
				{
					SavingsPlansDetails:           &cetypes.SavingsPlansDetails{InstanceFamily: aws.String("m5")},
					HourlyCommitmentToPurchase:    aws.String("1.00"),
					EstimatedMonthlySavingsAmount: aws.String("20"),
					EstimatedOnDemandCost:         aws.String("100"),
					EstimatedSavingsPercentage:    aws.String("20"),
					EstimatedROI:                  aws.String("30"),
					CurrencyCode:                  aws.String("USD"),
				},
				{
					SavingsPlansDetails:           &cetypes.SavingsPlansDetails{InstanceFamily: aws.String("c5")},
					HourlyCommitmentToPurchase:    aws.String("0.50"),
					EstimatedMonthlySavingsAmount: aws.String("10"),
					EstimatedOnDemandCost:         aws.String("50"),
					EstimatedSavingsPercentage:    aws.String("10"),
					EstimatedROI:                  aws.String("15"),
					CurrencyCode:                  aws.String("USD"),
				},
			},
		},
	}

	want := SavingsPlansRecommendationSummary{
		SavingsPlansType:              "COMPUTE_SP",
		AccountScope:                  "PAYER",
		LookbackPeriodInDays:          "THIRTY_DAYS",
		PaymentOption:                 "NO_UPFRONT",
		TermInYears:                   "ONE_YEAR",
		CurrencyCode:                  "USD",
		HourlyCommitmentToPurchase:    "1.23",
		EstimatedMonthlySavingsAmount: "30.00",
		EstimatedSavingsPercentage:    "20.00",
		Recommendations: []SavingsPlansRecommendationResource{
			{
				SavingsPlansType:           "COMPUTE_SP",
				AccountScope:               "PAYER",
				LookbackPeriodInDays:       "THIRTY_DAYS",
				PaymentOption:              "NO_UPFRONT",
				TermInYears:                "ONE_YEAR",
				InstanceFamily:             "m5",
				HourlyCommitmentToPurchase: "1.00",
				EstimatedMonthlySavings:    "20",
				EstimatedSavingsPercentage: "20",
				EstimatedROI:               "30",
				CurrencyCode:               "USD",
			},
			{
				SavingsPlansType:           "COMPUTE_SP",
				AccountScope:               "PAYER",
				LookbackPeriodInDays:       "THIRTY_DAYS",
				PaymentOption:              "NO_UPFRONT",
				TermInYears:                "ONE_YEAR",
				InstanceFamily:             "c5",
				HourlyCommitmentToPurchase: "0.50",
				EstimatedMonthlySavings:    "10",
				EstimatedSavingsPercentage: "10",
				EstimatedROI:               "15",
				CurrencyCode:               "USD",
			},
		},
	}
	if diff := cmp.Diff(want, savingsPlansRecommendationSummary(recommendations)); diff != "" {
		t.Errorf("summary mismatch (-want +got):\n%s", diff)
	}
}

// TestSavingsPlansRecommendationSummaryEmpty は推奨が nil と空スライスのどちらでも
// Recommendations が nil ではなく空配列になり、合計削減額が 0.00 になることを固定する。
func TestSavingsPlansRecommendationSummaryEmpty(t *testing.T) {
	want := SavingsPlansRecommendationSummary{
		EstimatedMonthlySavingsAmount: "0.00",
		Recommendations:               []SavingsPlansRecommendationResource{},
	}
	for _, tt := range []struct {
		name            string
		recommendations []cetypes.SavingsPlansPurchaseRecommendation
	}{
		{name: "nil", recommendations: nil},
		{name: "empty details", recommendations: []cetypes.SavingsPlansPurchaseRecommendation{{}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := savingsPlansRecommendationSummary(tt.recommendations)
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("summary mismatch (-want +got):\n%s", diff)
			}
			if got.Recommendations == nil {
				t.Error("recommendations is nil, want empty slice")
			}
		})
	}
}

// TestSavingsPlansRecommendationInput は Cost Explorer に送る種類、対象期間、予約期間、
// 支払い方式を固定する。
func TestSavingsPlansRecommendationInput(t *testing.T) {
	input := savingsPlansRecommendationInput(
		cetypes.SupportedSavingsPlansTypeDatabaseSp,
		cetypes.LookbackPeriodInDaysSixtyDays,
		cetypes.TermInYearsThreeYears,
		cetypes.PaymentOptionAllUpfront,
	)
	if input.SavingsPlansType != cetypes.SupportedSavingsPlansTypeDatabaseSp {
		t.Errorf("SavingsPlansType = %q, want %q", input.SavingsPlansType, cetypes.SupportedSavingsPlansTypeDatabaseSp)
	}
	if input.LookbackPeriodInDays != cetypes.LookbackPeriodInDaysSixtyDays {
		t.Errorf("LookbackPeriodInDays = %q, want %q", input.LookbackPeriodInDays, cetypes.LookbackPeriodInDaysSixtyDays)
	}
	if input.TermInYears != cetypes.TermInYearsThreeYears {
		t.Errorf("TermInYears = %q, want %q", input.TermInYears, cetypes.TermInYearsThreeYears)
	}
	if input.PaymentOption != cetypes.PaymentOptionAllUpfront {
		t.Errorf("PaymentOption = %q, want %q", input.PaymentOption, cetypes.PaymentOptionAllUpfront)
	}
}

// TestGetSavingsPlansRecommendationsPaginates は NextPageToken を持つ 2 ページを取得し、
// 2 ページ目のトークンを送り、Recommendations を連結することを固定する。
func TestGetSavingsPlansRecommendationsPaginates(t *testing.T) {
	first := &costexplorer.GetSavingsPlansPurchaseRecommendationOutput{
		NextPageToken: aws.String("page-2"),
		SavingsPlansPurchaseRecommendation: &cetypes.SavingsPlansPurchaseRecommendation{
			SavingsPlansPurchaseRecommendationDetails: []cetypes.SavingsPlansPurchaseRecommendationDetail{{
				SavingsPlansDetails: &cetypes.SavingsPlansDetails{InstanceFamily: aws.String("m5")},
			}},
		},
	}
	second := &costexplorer.GetSavingsPlansPurchaseRecommendationOutput{
		SavingsPlansPurchaseRecommendation: &cetypes.SavingsPlansPurchaseRecommendation{
			SavingsPlansPurchaseRecommendationDetails: []cetypes.SavingsPlansPurchaseRecommendationDetail{{
				SavingsPlansDetails: &cetypes.SavingsPlansDetails{InstanceFamily: aws.String("c5")},
			}},
		},
	}
	getter := &fakeSavingsPlansRecommendationGetter{pages: []*costexplorer.GetSavingsPlansPurchaseRecommendationOutput{first, second}}
	base := savingsPlansRecommendationInput(
		cetypes.SupportedSavingsPlansTypeComputeSp,
		cetypes.LookbackPeriodInDaysThirtyDays,
		cetypes.TermInYearsOneYear,
		cetypes.PaymentOptionNoUpfront,
	)

	got, err := getSavingsPlansRecommendations(context.Background(), getter, base)
	if err != nil {
		t.Fatalf("getSavingsPlansRecommendations: %v", err)
	}
	if len(got.Recommendations) != 2 {
		t.Fatalf("recommendations length = %d, want 2", len(got.Recommendations))
	}
	if got.Recommendations[0].InstanceFamily != "m5" {
		t.Errorf("first instance family = %q, want m5", got.Recommendations[0].InstanceFamily)
	}
	if got.Recommendations[1].InstanceFamily != "c5" {
		t.Errorf("second instance family = %q, want c5", got.Recommendations[1].InstanceFamily)
	}
	if getter.index != 2 {
		t.Errorf("pages read = %d, want 2", getter.index)
	}
	if len(getter.tokens) != 2 {
		t.Fatalf("calls = %d, want 2", len(getter.tokens))
	}
	if getter.tokens[0] != nil {
		t.Errorf("first NextPageToken = %v, want nil", getter.tokens[0])
	}
	if token := getter.tokens[1]; token == nil || *token != "page-2" {
		t.Errorf("second NextPageToken = %v, want page-2", token)
	}
	// 2 回目も同じ 4 つの条件を送る。
	if getter.inputs[1].SavingsPlansType != cetypes.SupportedSavingsPlansTypeComputeSp ||
		getter.inputs[1].LookbackPeriodInDays != cetypes.LookbackPeriodInDaysThirtyDays ||
		getter.inputs[1].TermInYears != cetypes.TermInYearsOneYear ||
		getter.inputs[1].PaymentOption != cetypes.PaymentOptionNoUpfront {
		t.Errorf("second input = %+v, want the same four conditions", getter.inputs[1])
	}
}

// TestGetSavingsPlansRecommendationsPropagatesError は取得エラーをラップして返すことを固定する。
func TestGetSavingsPlansRecommendationsPropagatesError(t *testing.T) {
	wantErr := errors.New("recommendation failed")
	getter := &fakeSavingsPlansRecommendationGetter{
		pages: []*costexplorer.GetSavingsPlansPurchaseRecommendationOutput{{}},
		err:   wantErr,
	}
	_, err := getSavingsPlansRecommendations(context.Background(), getter, &costexplorer.GetSavingsPlansPurchaseRecommendationInput{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want wrapped %v", err, wantErr)
	}
}

// TestStartSavingsPlansRecommendationGenerationMapsOutput は生成の開始の出力から推奨の ID、
// 開始時刻、完了予定時刻を写すことを固定する。
func TestStartSavingsPlansRecommendationGenerationMapsOutput(t *testing.T) {
	starter := &fakeSavingsPlansRecommendationStarter{
		output: &costexplorer.StartSavingsPlansPurchaseRecommendationGenerationOutput{
			RecommendationId:        aws.String("rec-1"),
			GenerationStartedTime:   aws.String("2026-12-06T00:00:00Z"),
			EstimatedCompletionTime: aws.String("2026-12-06T01:00:00Z"),
		},
	}
	got, err := startSavingsPlansRecommendationGeneration(context.Background(), starter)
	if err != nil {
		t.Fatalf("startSavingsPlansRecommendationGeneration: %v", err)
	}
	want := SavingsPlansRecommendationGeneration{
		RecommendationID:        "rec-1",
		GenerationStartedTime:   "2026-12-06T00:00:00Z",
		EstimatedCompletionTime: "2026-12-06T01:00:00Z",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("generation mismatch (-want +got):\n%s", diff)
	}
	if starter.calls != 1 {
		t.Errorf("calls = %d, want 1", starter.calls)
	}
}

// TestStartSavingsPlansRecommendationGenerationValidatesOptions は入口の 4 つの値の検証が
// 不正値を拒否することを固定する。検証はクライアント生成より前に行われるため、実 AWS へは
// 接続しない。
func TestStartSavingsPlansRecommendationGenerationValidatesOptions(t *testing.T) {
	tests := []struct {
		name                       string
		savingsPlansType, lookback string
		term, payment              string
	}{
		{name: "empty type", savingsPlansType: "", lookback: "THIRTY_DAYS", term: "ONE_YEAR", payment: "NO_UPFRONT"},
		{name: "invalid lookback", savingsPlansType: "COMPUTE_SP", lookback: "NINETY_DAYS", term: "ONE_YEAR", payment: "NO_UPFRONT"},
		{name: "invalid term", savingsPlansType: "COMPUTE_SP", lookback: "THIRTY_DAYS", term: "FIVE_YEARS", payment: "NO_UPFRONT"},
		{name: "invalid payment", savingsPlansType: "COMPUTE_SP", lookback: "THIRTY_DAYS", term: "ONE_YEAR", payment: "SOME_UPFRONT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := StartSavingsPlansRecommendationGeneration(context.Background(), SavingsPlansRecommendationQuery{
				Profile:  "prod",
				Type:     tt.savingsPlansType,
				Lookback: tt.lookback,
				Term:     tt.term,
				Payment:  tt.payment,
			})
			if !errors.Is(err, ErrInvalidReservationRecommendationOption) {
				t.Fatalf("err = %v, want ErrInvalidReservationRecommendationOption", err)
			}
		})
	}
}
