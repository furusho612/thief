// 対応する要求: FR-33 (AWS の RI と Savings Plans の状況)。
// このファイルは issue 0246 が追加した取得層 (ParseReservationService、カバレッジと使用率の
// 変換、取得入力の組み立て、Savings Plans カバレッジのページング) を検証する。
// Cost Explorer はローカルで再現できず、実 AWS へ接続するテストも書けないため、入力の
// 組み立てと SDK 出力からの変換の検証に限り、手書きのフェイクを差し込む。
package aws

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
	"github.com/google/go-cmp/cmp"
)

// fakeReservationAPI は reservationAPI の手書きフェイク。受け取った入力を値でコピーして
// 保持し、設定された出力またはエラーを返す。GetReservationUtilization は GroupBy の有無で
// 時系列の取得と Subscription ID 単位の取得を区別し、別のフィールドに記録する。
// Savings Plans カバレッジと使用率の詳細はページごとに出力を切り替えられるよう、呼び出し順に
// 出力のスライスを消費する。
type fakeReservationAPI struct {
	coverageInput                   *costexplorer.GetReservationCoverageInput
	utilizationInput                *costexplorer.GetReservationUtilizationInput
	utilizationDetailInput          *costexplorer.GetReservationUtilizationInput
	savingsCoverageInputs           []costexplorer.GetSavingsPlansCoverageInput
	savingsUtilizationInput         *costexplorer.GetSavingsPlansUtilizationInput
	savingsUtilizationDetailsInputs []costexplorer.GetSavingsPlansUtilizationDetailsInput

	coverageOutput                   *costexplorer.GetReservationCoverageOutput
	utilizationOutput                *costexplorer.GetReservationUtilizationOutput
	utilizationDetailOutput          *costexplorer.GetReservationUtilizationOutput
	savingsCoverageOutputs           []*costexplorer.GetSavingsPlansCoverageOutput
	savingsUtilizationOutput         *costexplorer.GetSavingsPlansUtilizationOutput
	savingsUtilizationDetailsOutputs []*costexplorer.GetSavingsPlansUtilizationDetailsOutput

	coverageErr                  error
	utilizationErr               error
	utilizationDetailErr         error
	savingsCoverageErr           error
	savingsUtilizationErr        error
	savingsUtilizationDetailsErr error
}

func (f *fakeReservationAPI) GetReservationCoverage(_ context.Context, params *costexplorer.GetReservationCoverageInput, _ ...func(*costexplorer.Options)) (*costexplorer.GetReservationCoverageOutput, error) {
	in := *params
	f.coverageInput = &in
	if f.coverageErr != nil {
		return nil, f.coverageErr
	}
	if f.coverageOutput != nil {
		return f.coverageOutput, nil
	}
	return &costexplorer.GetReservationCoverageOutput{}, nil
}

func (f *fakeReservationAPI) GetReservationUtilization(_ context.Context, params *costexplorer.GetReservationUtilizationInput, _ ...func(*costexplorer.Options)) (*costexplorer.GetReservationUtilizationOutput, error) {
	in := *params
	if len(params.GroupBy) > 0 {
		f.utilizationDetailInput = &in
		if f.utilizationDetailErr != nil {
			return nil, f.utilizationDetailErr
		}
		if f.utilizationDetailOutput != nil {
			return f.utilizationDetailOutput, nil
		}
		return &costexplorer.GetReservationUtilizationOutput{}, nil
	}
	f.utilizationInput = &in
	if f.utilizationErr != nil {
		return nil, f.utilizationErr
	}
	if f.utilizationOutput != nil {
		return f.utilizationOutput, nil
	}
	return &costexplorer.GetReservationUtilizationOutput{}, nil
}

func (f *fakeReservationAPI) GetSavingsPlansCoverage(_ context.Context, params *costexplorer.GetSavingsPlansCoverageInput, _ ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansCoverageOutput, error) {
	in := *params
	f.savingsCoverageInputs = append(f.savingsCoverageInputs, in)
	if f.savingsCoverageErr != nil {
		return nil, f.savingsCoverageErr
	}
	index := len(f.savingsCoverageInputs) - 1
	if index < len(f.savingsCoverageOutputs) {
		return f.savingsCoverageOutputs[index], nil
	}
	return &costexplorer.GetSavingsPlansCoverageOutput{}, nil
}

func (f *fakeReservationAPI) GetSavingsPlansUtilization(_ context.Context, params *costexplorer.GetSavingsPlansUtilizationInput, _ ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansUtilizationOutput, error) {
	in := *params
	f.savingsUtilizationInput = &in
	if f.savingsUtilizationErr != nil {
		return nil, f.savingsUtilizationErr
	}
	if f.savingsUtilizationOutput != nil {
		return f.savingsUtilizationOutput, nil
	}
	return &costexplorer.GetSavingsPlansUtilizationOutput{}, nil
}

func (f *fakeReservationAPI) GetSavingsPlansUtilizationDetails(_ context.Context, params *costexplorer.GetSavingsPlansUtilizationDetailsInput, _ ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansUtilizationDetailsOutput, error) {
	in := *params
	f.savingsUtilizationDetailsInputs = append(f.savingsUtilizationDetailsInputs, in)
	if f.savingsUtilizationDetailsErr != nil {
		return nil, f.savingsUtilizationDetailsErr
	}
	index := len(f.savingsUtilizationDetailsInputs) - 1
	if index < len(f.savingsUtilizationDetailsOutputs) {
		return f.savingsUtilizationDetailsOutputs[index], nil
	}
	return &costexplorer.GetSavingsPlansUtilizationDetailsOutput{}, nil
}

// emptyReservedInstances は購入済み RI が無いことを表す取得関数。このファイルの取得層の
// テストは購入済み一覧を検証対象にしないため、空の一覧を返す。購入済み一覧の検証は
// reservation_inventory_test.go が持つ。
func emptyReservedInstances(context.Context, ReservationService) ([]ReservedInstanceResource, error) {
	return []ReservedInstanceResource{}, nil
}

// emptySavingsPlans は購入済み Savings Plans が無いことを表す取得関数。
func emptySavingsPlans(context.Context) ([]SavingsPlanResource, error) {
	return []SavingsPlanResource{}, nil
}

func TestParseReservationService(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    ReservationService
		wantErr bool
	}{
		{name: "ec2", raw: "ec2", want: ReservationServiceEC2},
		{name: "rds", raw: "rds", want: ReservationServiceRDS},
		{name: "elasticache", raw: "elasticache", want: ReservationServiceElastiCache},
		{name: "opensearch", raw: "opensearch", want: ReservationServiceOpenSearch},
		{name: "empty", raw: "", wantErr: true},
		{name: "unknown", raw: "lambda", wantErr: true},
		{name: "case sensitive", raw: "EC2", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseReservationService(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidReservationService) {
					t.Fatalf("err = %v, want ErrInvalidReservationService", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("service = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCostPercent(t *testing.T) {
	tests := []struct {
		name string
		in   *string
		want float64
	}{
		{name: "with percent sign", in: aws.String("40%"), want: 40},
		{name: "without percent sign", in: aws.String("69.1136"), want: 69.1136},
		{name: "zero percent", in: aws.String("0%"), want: 0},
		{name: "nil", in: nil, want: 0},
		{name: "unparsable", in: aws.String("not a number"), want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := costPercent(tt.in); got != tt.want {
				t.Errorf("costPercent(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestReservationDateRange(t *testing.T) {
	t.Run("explicit range is returned as is", func(t *testing.T) {
		start, end := reservationDateRange("2026-11-01", "2026-12-01")
		if start != "2026-11-01" || end != "2026-12-01" {
			t.Errorf("range = (%q, %q), want (2026-11-01, 2026-12-01)", start, end)
		}
	})

	t.Run("empty range ends yesterday and starts 30 days ago", func(t *testing.T) {
		before := time.Now().UTC()
		start, end := reservationDateRange("", "")
		after := time.Now().UTC()

		// 実時刻の日付境界を跨いでも通るよう、呼び出し前後の日付のどちらかと一致すればよい。
		date := func(t time.Time, days int) string {
			return t.AddDate(0, 0, days).Format("2006-01-02")
		}
		if want := []string{date(before, -1), date(after, -1)}; end != want[0] && end != want[1] {
			t.Errorf("end = %q, want %q or %q", end, want[0], want[1])
		}
		if want := []string{date(before, -30), date(after, -30)}; start != want[0] && start != want[1] {
			t.Errorf("start = %q, want %q or %q", start, want[0], want[1])
		}
	})
}

func TestReservationCoverageResources(t *testing.T) {
	t.Run("multiple periods", func(t *testing.T) {
		out := &costexplorer.GetReservationCoverageOutput{
			CoveragesByTime: []cetypes.CoverageByTime{
				{
					TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-01")},
					Total: &cetypes.Coverage{
						CoverageHours: &cetypes.CoverageHours{
							CoverageHoursPercentage: aws.String("40%"),
							OnDemandHours:           aws.String("10.5"),
							ReservedHours:           aws.String("29.5"),
							TotalRunningHours:       aws.String("40"),
						},
						CoverageCost: &cetypes.CoverageCost{OnDemandCost: aws.String("1.25")},
					},
				},
				{
					TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-02")},
					Total: &cetypes.Coverage{
						CoverageHours: &cetypes.CoverageHours{
							CoverageHoursPercentage: aws.String("69.1136"),
							OnDemandHours:           aws.String("0"),
							ReservedHours:           aws.String("24"),
							TotalRunningHours:       aws.String("24"),
						},
					},
				},
				{TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-03")}},
			},
		}
		want := []ReservationCoverageResource{
			{
				TimePeriod:              "2026-11-01",
				CoverageHoursPercentage: 40,
				OnDemandHours:           10.5,
				ReservedHours:           29.5,
				TotalRunningHours:       40,
				OnDemandCost:            1.25,
			},
			{
				TimePeriod:              "2026-11-02",
				CoverageHoursPercentage: 69.1136,
				OnDemandHours:           0,
				ReservedHours:           24,
				TotalRunningHours:       24,
				OnDemandCost:            0,
			},
			{TimePeriod: "2026-11-03"},
		}
		if diff := cmp.Diff(want, reservationCoverageResources(out)); diff != "" {
			t.Errorf("coverage mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("empty result is non-nil empty slice", func(t *testing.T) {
		got := reservationCoverageResources(&costexplorer.GetReservationCoverageOutput{})
		if got == nil {
			t.Fatal("coverage is nil, want empty slice")
		}
		if len(got) != 0 {
			t.Errorf("len = %d, want 0", len(got))
		}
	})
}

func TestReservationUtilizationResources(t *testing.T) {
	t.Run("multiple periods", func(t *testing.T) {
		out := &costexplorer.GetReservationUtilizationOutput{
			UtilizationsByTime: []cetypes.UtilizationByTime{
				{
					TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-01")},
					Total: &cetypes.ReservationAggregates{
						UtilizationPercentage: aws.String("75%"),
						PurchasedHours:        aws.String("30"),
						TotalActualHours:      aws.String("22.5"),
						UnusedHours:           aws.String("7.5"),
						NetRISavings:          aws.String("4.2"),
					},
				},
				{
					TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-02")},
					Total: &cetypes.ReservationAggregates{
						UtilizationPercentage: aws.String("100"),
						PurchasedHours:        aws.String("24"),
						TotalActualHours:      aws.String("24"),
						UnusedHours:           aws.String("0"),
						NetRISavings:          aws.String("0"),
					},
				},
				{TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-03")}},
			},
		}
		want := []ReservationUtilizationResource{
			{
				TimePeriod:            "2026-11-01",
				UtilizationPercentage: 75,
				PurchasedHours:        30,
				TotalActualHours:      22.5,
				UnusedHours:           7.5,
				NetRISavings:          4.2,
			},
			{
				TimePeriod:            "2026-11-02",
				UtilizationPercentage: 100,
				PurchasedHours:        24,
				TotalActualHours:      24,
				UnusedHours:           0,
				NetRISavings:          0,
			},
			{TimePeriod: "2026-11-03"},
		}
		if diff := cmp.Diff(want, reservationUtilizationResources(out)); diff != "" {
			t.Errorf("utilization mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("empty result is non-nil empty slice", func(t *testing.T) {
		got := reservationUtilizationResources(&costexplorer.GetReservationUtilizationOutput{})
		if got == nil {
			t.Fatal("utilization is nil, want empty slice")
		}
		if len(got) != 0 {
			t.Errorf("len = %d, want 0", len(got))
		}
	})
}

func TestSavingsPlansCoverageResources(t *testing.T) {
	t.Run("multiple services", func(t *testing.T) {
		coverages := []cetypes.SavingsPlansCoverage{
			{
				Attributes: map[string]string{"SERVICE": "Amazon EC2"},
				TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-01")},
				Coverage: &cetypes.SavingsPlansCoverageData{
					CoveragePercentage:         aws.String("50%"),
					SpendCoveredBySavingsPlans: aws.String("12.5"),
					OnDemandCost:               aws.String("25"),
					TotalCost:                  aws.String("37.5"),
				},
			},
			{
				Attributes: map[string]string{"SERVICE": "Amazon RDS"},
				TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-02")},
			},
			{
				// Attributes が空のカバレッジは Service を空文字にする。
				Attributes: map[string]string{},
			},
			{
				// TimePeriod が nil のカバレッジは TimePeriod を空文字にする。
				Attributes: map[string]string{"SERVICE": "Amazon S3"},
			},
		}
		want := []SavingsPlansCoverageResource{
			{
				Service:                    "Amazon EC2",
				TimePeriod:                 "2026-11-01",
				CoveragePercentage:         50,
				SpendCoveredBySavingsPlans: 12.5,
				OnDemandCost:               25,
				TotalCost:                  37.5,
			},
			{Service: "Amazon RDS", TimePeriod: "2026-11-02"},
			{},
			{Service: "Amazon S3"},
		}
		if diff := cmp.Diff(want, savingsPlansCoverageResources(coverages)); diff != "" {
			t.Errorf("savings plans coverage mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("empty result is non-nil empty slice", func(t *testing.T) {
		got := savingsPlansCoverageResources(nil)
		if got == nil {
			t.Fatal("savings plans coverage is nil, want empty slice")
		}
		if len(got) != 0 {
			t.Errorf("len = %d, want 0", len(got))
		}
	})
}

func TestSavingsPlansUtilizationResource(t *testing.T) {
	t.Run("total is converted", func(t *testing.T) {
		out := &costexplorer.GetSavingsPlansUtilizationOutput{
			Total: &cetypes.SavingsPlansUtilizationAggregates{
				Utilization: &cetypes.SavingsPlansUtilization{
					UtilizationPercentage: aws.String("80%"),
					TotalCommitment:       aws.String("100"),
					UsedCommitment:        aws.String("80"),
					UnusedCommitment:      aws.String("20"),
				},
				Savings: &cetypes.SavingsPlansSavings{NetSavings: aws.String("5.5")},
			},
		}
		want := SavingsPlansUtilizationResource{
			UtilizationPercentage: 80,
			TotalCommitment:       100,
			UsedCommitment:        80,
			UnusedCommitment:      20,
			NetSavings:            5.5,
		}
		if diff := cmp.Diff(want, savingsPlansUtilizationResource(out)); diff != "" {
			t.Errorf("savings plans utilization mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("empty result is zero value", func(t *testing.T) {
		if got := savingsPlansUtilizationResource(&costexplorer.GetSavingsPlansUtilizationOutput{}); got != (SavingsPlansUtilizationResource{}) {
			t.Errorf("utilization = %+v, want zero value", got)
		}
	})
}

// TestReservationUtilizationDetailResources は Subscription ID ごとのグループを 1 行ずつにし、
// 属性、使用率、購入時間、実使用時間、未使用時間を写すことを固定する。属性キーは大文字小文字を
// 区別せず、台数が解析できないときは 0 になる。
func TestReservationUtilizationDetailResources(t *testing.T) {
	t.Run("groups are converted with attributes and utilization", func(t *testing.T) {
		out := &costexplorer.GetReservationUtilizationOutput{
			UtilizationsByTime: []cetypes.UtilizationByTime{
				{
					Groups: []cetypes.ReservationUtilizationGroup{{
						Value: aws.String("sub-1"),
						Attributes: map[string]string{
							"InstanceType":      "m5.large",
							"NumberOfInstances": "3",
							"Scope":             "Region",
							"Platform":          "Linux/UNIX",
							"StartDateTime":     "2026-01-01T00:00:00Z",
							"EndDateTime":       "2027-01-01T00:00:00Z",
						},
						Utilization: &cetypes.ReservationAggregates{
							UtilizationPercentage: aws.String("75%"),
							PurchasedHours:        aws.String("30"),
							TotalActualHours:      aws.String("22.5"),
							UnusedHours:           aws.String("7.5"),
						},
					}},
				},
				{
					Groups: []cetypes.ReservationUtilizationGroup{
						{
							// 属性キーの大文字小文字が異なっても値を取り出す。
							Value: aws.String("sub-2"),
							Attributes: map[string]string{
								"instanceType":      "db.r5.large",
								"numberOfInstances": "not a number",
								"scope":             "Availability Zone",
								"platform":          "Linux/UNIX",
								"startdatetime":     "2026-02-01T00:00:00Z",
								"enddatetime":       "2027-02-01T00:00:00Z",
							},
						},
						{
							// 属性が無いグループは空文字と 0 になる。
							Value: aws.String("sub-3"),
						},
					},
				},
			},
		}
		want := []ReservationUtilizationDetailResource{
			{
				SubscriptionID:        "sub-1",
				InstanceType:          "m5.large",
				Count:                 3,
				Scope:                 "Region",
				Platform:              "Linux/UNIX",
				StartTime:             "2026-01-01T00:00:00Z",
				EndTime:               "2027-01-01T00:00:00Z",
				UtilizationPercentage: 75,
				PurchasedHours:        30,
				TotalActualHours:      22.5,
				UnusedHours:           7.5,
			},
			{
				SubscriptionID: "sub-2",
				InstanceType:   "db.r5.large",
				Count:          0,
				Scope:          "Availability Zone",
				Platform:       "Linux/UNIX",
				StartTime:      "2026-02-01T00:00:00Z",
				EndTime:        "2027-02-01T00:00:00Z",
			},
			{SubscriptionID: "sub-3"},
		}
		if diff := cmp.Diff(want, reservationUtilizationDetailResources(out)); diff != "" {
			t.Errorf("reservation utilization details mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("empty result is non-nil empty slice", func(t *testing.T) {
		got := reservationUtilizationDetailResources(&costexplorer.GetReservationUtilizationOutput{})
		if got == nil {
			t.Fatal("reservation utilization details is nil, want empty slice")
		}
		if len(got) != 0 {
			t.Errorf("len = %d, want 0", len(got))
		}
	})
}

// TestSavingsPlansUtilizationDetailResources は ARN ごとの使用率とコミットメント、純節約額を
// 写すことを固定する。Utilization と Savings が無い詳細はゼロ値になる。
func TestSavingsPlansUtilizationDetailResources(t *testing.T) {
	t.Run("details are converted", func(t *testing.T) {
		out := &costexplorer.GetSavingsPlansUtilizationDetailsOutput{
			SavingsPlansUtilizationDetails: []cetypes.SavingsPlansUtilizationDetail{
				{
					SavingsPlanArn: aws.String("arn:aws:savingsplans::123456789012:savingsplan/sp-1"),
					Utilization: &cetypes.SavingsPlansUtilization{
						UtilizationPercentage: aws.String("80%"),
						TotalCommitment:       aws.String("100"),
						UsedCommitment:        aws.String("80"),
						UnusedCommitment:      aws.String("20"),
					},
					Savings: &cetypes.SavingsPlansSavings{NetSavings: aws.String("5.5")},
				},
				{
					SavingsPlanArn: aws.String("arn:aws:savingsplans::123456789012:savingsplan/sp-2"),
				},
			},
		}
		want := []SavingsPlansUtilizationDetailResource{
			{
				ARN:                   "arn:aws:savingsplans::123456789012:savingsplan/sp-1",
				UtilizationPercentage: 80,
				TotalCommitment:       100,
				UsedCommitment:        80,
				UnusedCommitment:      20,
				NetSavings:            5.5,
			},
			{ARN: "arn:aws:savingsplans::123456789012:savingsplan/sp-2"},
		}
		if diff := cmp.Diff(want, savingsPlansUtilizationDetailResources(out)); diff != "" {
			t.Errorf("savings plans utilization details mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("empty result is non-nil empty slice", func(t *testing.T) {
		got := savingsPlansUtilizationDetailResources(&costexplorer.GetSavingsPlansUtilizationDetailsOutput{})
		if got == nil {
			t.Fatal("savings plans utilization details is nil, want empty slice")
		}
		if len(got) != 0 {
			t.Errorf("len = %d, want 0", len(got))
		}
	})
}

// TestGetReservationSummarySendsInputs は 4 サービスそれぞれで Cost Explorer へ送る
// SERVICE の値、期間、粒度、Metrics と、変換結果を固定する。
func TestGetReservationSummarySendsInputs(t *testing.T) {
	coverageOutput := &costexplorer.GetReservationCoverageOutput{
		CoveragesByTime: []cetypes.CoverageByTime{{
			TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-01")},
			Total: &cetypes.Coverage{
				CoverageHours: &cetypes.CoverageHours{
					CoverageHoursPercentage: aws.String("40%"),
					OnDemandHours:           aws.String("10"),
					ReservedHours:           aws.String("30"),
					TotalRunningHours:       aws.String("40"),
				},
				CoverageCost: &cetypes.CoverageCost{OnDemandCost: aws.String("1.25")},
			},
		}},
	}
	utilizationOutput := &costexplorer.GetReservationUtilizationOutput{
		UtilizationsByTime: []cetypes.UtilizationByTime{{
			TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-01")},
			Total: &cetypes.ReservationAggregates{
				UtilizationPercentage: aws.String("75%"),
				PurchasedHours:        aws.String("30"),
				TotalActualHours:      aws.String("22.5"),
				UnusedHours:           aws.String("7.5"),
				NetRISavings:          aws.String("4.2"),
			},
		}},
	}
	utilizationDetailOutput := &costexplorer.GetReservationUtilizationOutput{
		UtilizationsByTime: []cetypes.UtilizationByTime{{
			Groups: []cetypes.ReservationUtilizationGroup{{
				Value: aws.String("sub-1"),
				Attributes: map[string]string{
					"InstanceType":      "m5.large",
					"NumberOfInstances": "2",
					"Scope":             "Region",
					"Platform":          "Linux/UNIX",
					"StartDateTime":     "2026-01-01T00:00:00Z",
					"EndDateTime":       "2027-01-01T00:00:00Z",
				},
				Utilization: &cetypes.ReservationAggregates{
					UtilizationPercentage: aws.String("75%"),
					PurchasedHours:        aws.String("30"),
					TotalActualHours:      aws.String("22.5"),
					UnusedHours:           aws.String("7.5"),
				},
			}},
		}},
	}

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
			client := &fakeReservationAPI{coverageOutput: coverageOutput, utilizationOutput: utilizationOutput, utilizationDetailOutput: utilizationDetailOutput}
			query := ReservationQuery{
				Profile:     "prod",
				Region:      "ap-northeast-1",
				Service:     tt.service,
				Start:       "2026-11-01",
				End:         "2026-12-01",
				Granularity: "MONTHLY",
			}
			got, err := getReservationSummary(context.Background(), client, query, emptyReservedInstances)
			if err != nil {
				t.Fatalf("getReservationSummary: %v", err)
			}

			if client.coverageInput == nil || client.utilizationInput == nil || client.utilizationDetailInput == nil {
				t.Fatal("Cost Explorer was not called")
			}
			assertDateInterval(t, client.coverageInput.TimePeriod, "2026-11-01", "2026-12-01")
			assertDateInterval(t, client.utilizationInput.TimePeriod, "2026-11-01", "2026-12-01")
			assertDateInterval(t, client.utilizationDetailInput.TimePeriod, "2026-11-01", "2026-12-01")
			assertServiceFilter(t, client.coverageInput.Filter, tt.costExplorerID)
			assertServiceFilter(t, client.utilizationInput.Filter, tt.costExplorerID)
			assertServiceFilter(t, client.utilizationDetailInput.Filter, tt.costExplorerID)
			if got := client.coverageInput.Granularity; got != cetypes.GranularityMonthly {
				t.Errorf("coverage granularity = %q, want %q", got, cetypes.GranularityMonthly)
			}
			if got := client.utilizationInput.Granularity; got != cetypes.GranularityMonthly {
				t.Errorf("utilization granularity = %q, want %q", got, cetypes.GranularityMonthly)
			}
			if got := client.utilizationDetailInput.Granularity; got != "" {
				t.Errorf("utilization detail granularity = %q, want empty (GroupBy forbids Granularity)", got)
			}
			assertDimensionGroupBy(t, client.utilizationDetailInput.GroupBy, "SUBSCRIPTION_ID")
			if diff := cmp.Diff([]string{"Hour", "Cost"}, client.coverageInput.Metrics); diff != "" {
				t.Errorf("coverage metrics mismatch (-want +got):\n%s", diff)
			}

			want := ReservationSummary{
				StartTime: "2026-11-01",
				EndTime:   "2026-12-01",
				Service:   string(tt.service),
				Coverage: []ReservationCoverageResource{{
					TimePeriod:              "2026-11-01",
					CoverageHoursPercentage: 40,
					OnDemandHours:           10,
					ReservedHours:           30,
					TotalRunningHours:       40,
					OnDemandCost:            1.25,
				}},
				Utilization: []ReservationUtilizationResource{{
					TimePeriod:            "2026-11-01",
					UtilizationPercentage: 75,
					PurchasedHours:        30,
					TotalActualHours:      22.5,
					UnusedHours:           7.5,
					NetRISavings:          4.2,
				}},
				UtilizationDetails: []ReservationUtilizationDetailResource{{
					SubscriptionID:        "sub-1",
					InstanceType:          "m5.large",
					Count:                 2,
					Scope:                 "Region",
					Platform:              "Linux/UNIX",
					StartTime:             "2026-01-01T00:00:00Z",
					EndTime:               "2027-01-01T00:00:00Z",
					UtilizationPercentage: 75,
					PurchasedHours:        30,
					TotalActualHours:      22.5,
					UnusedHours:           7.5,
				}},
				ReservedInstances: []ReservedInstanceResource{},
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("summary mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// TestGetSavingsPlansSummarySendsInputs は Savings Plans のカバレッジと使用率で Cost Explorer へ
// 送る GroupBy、Metrics、期間、粒度と、変換結果を固定する。カバレッジは GroupBy を指定する
// ため Granularity を送らない。
func TestGetSavingsPlansSummarySendsInputs(t *testing.T) {
	coverageOutput := &costexplorer.GetSavingsPlansCoverageOutput{
		SavingsPlansCoverages: []cetypes.SavingsPlansCoverage{{
			Attributes: map[string]string{"SERVICE": "Amazon EC2"},
			TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-11-01")},
			Coverage: &cetypes.SavingsPlansCoverageData{
				CoveragePercentage:         aws.String("50%"),
				SpendCoveredBySavingsPlans: aws.String("12.5"),
				OnDemandCost:               aws.String("25"),
				TotalCost:                  aws.String("37.5"),
			},
		}},
	}
	utilizationOutput := &costexplorer.GetSavingsPlansUtilizationOutput{
		Total: &cetypes.SavingsPlansUtilizationAggregates{
			Utilization: &cetypes.SavingsPlansUtilization{
				UtilizationPercentage: aws.String("80%"),
				TotalCommitment:       aws.String("100"),
				UsedCommitment:        aws.String("80"),
				UnusedCommitment:      aws.String("20"),
			},
			Savings: &cetypes.SavingsPlansSavings{NetSavings: aws.String("5.5")},
		},
	}
	utilizationDetailsOutput := &costexplorer.GetSavingsPlansUtilizationDetailsOutput{
		SavingsPlansUtilizationDetails: []cetypes.SavingsPlansUtilizationDetail{{
			SavingsPlanArn: aws.String("arn:aws:savingsplans::123456789012:savingsplan/sp-1"),
			Utilization: &cetypes.SavingsPlansUtilization{
				UtilizationPercentage: aws.String("80%"),
				TotalCommitment:       aws.String("100"),
				UsedCommitment:        aws.String("80"),
				UnusedCommitment:      aws.String("20"),
			},
			Savings: &cetypes.SavingsPlansSavings{NetSavings: aws.String("5.5")},
		}},
	}
	client := &fakeReservationAPI{
		savingsCoverageOutputs:           []*costexplorer.GetSavingsPlansCoverageOutput{coverageOutput},
		savingsUtilizationOutput:         utilizationOutput,
		savingsUtilizationDetailsOutputs: []*costexplorer.GetSavingsPlansUtilizationDetailsOutput{utilizationDetailsOutput},
	}
	got, err := getSavingsPlansSummary(context.Background(), client, "2026-11-01", "2026-12-01", emptySavingsPlans)
	if err != nil {
		t.Fatalf("getSavingsPlansSummary: %v", err)
	}

	if len(client.savingsCoverageInputs) != 1 || client.savingsUtilizationInput == nil || len(client.savingsUtilizationDetailsInputs) != 1 {
		t.Fatalf("Cost Explorer was not called as expected: coverage calls=%d utilization call=%v detail calls=%d",
			len(client.savingsCoverageInputs), client.savingsUtilizationInput != nil, len(client.savingsUtilizationDetailsInputs))
	}
	coverageInput := client.savingsCoverageInputs[0]
	assertDateInterval(t, coverageInput.TimePeriod, "2026-11-01", "2026-12-01")
	assertDateInterval(t, client.savingsUtilizationInput.TimePeriod, "2026-11-01", "2026-12-01")
	assertDimensionGroupBy(t, coverageInput.GroupBy, "SERVICE")
	if got := coverageInput.Granularity; got != "" {
		t.Errorf("coverage granularity = %q, want empty (GroupBy forbids Granularity)", got)
	}
	if diff := cmp.Diff([]string{"SpendCoveredBySavingsPlans"}, coverageInput.Metrics); diff != "" {
		t.Errorf("coverage metrics mismatch (-want +got):\n%s", diff)
	}
	if got := client.savingsUtilizationInput.Granularity; got != cetypes.GranularityDaily {
		t.Errorf("utilization granularity = %q, want %q", got, cetypes.GranularityDaily)
	}
	detailsInput := client.savingsUtilizationDetailsInputs[0]
	assertDateInterval(t, detailsInput.TimePeriod, "2026-11-01", "2026-12-01")
	wantDataType := []cetypes.SavingsPlansDataType{
		cetypes.SavingsPlansDataTypeAttributes,
		cetypes.SavingsPlansDataTypeUtilization,
		cetypes.SavingsPlansDataTypeSavings,
	}
	if diff := cmp.Diff(wantDataType, detailsInput.DataType); diff != "" {
		t.Errorf("utilization details DataType mismatch (-want +got):\n%s", diff)
	}
	if detailsInput.NextToken != nil {
		t.Errorf("utilization details NextToken = %q, want nil", ptrStr(detailsInput.NextToken))
	}

	want := SavingsPlansSummary{
		StartTime: "2026-11-01",
		EndTime:   "2026-12-01",
		Coverage: []SavingsPlansCoverageResource{{
			Service:                    "Amazon EC2",
			TimePeriod:                 "2026-11-01",
			CoveragePercentage:         50,
			SpendCoveredBySavingsPlans: 12.5,
			OnDemandCost:               25,
			TotalCost:                  37.5,
		}},
		Utilization: SavingsPlansUtilizationResource{
			UtilizationPercentage: 80,
			TotalCommitment:       100,
			UsedCommitment:        80,
			UnusedCommitment:      20,
			NetSavings:            5.5,
		},
		UtilizationDetails: []SavingsPlansUtilizationDetailResource{{
			ARN:                   "arn:aws:savingsplans::123456789012:savingsplan/sp-1",
			UtilizationPercentage: 80,
			TotalCommitment:       100,
			UsedCommitment:        80,
			UnusedCommitment:      20,
			NetSavings:            5.5,
		}},
		SavingsPlans: []SavingsPlanResource{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("summary mismatch (-want +got):\n%s", diff)
	}
}

// TestGetSavingsPlansCoveragesPaginates は NextToken を辿って 2 ページ目も取得し、カバレッジを
// 連結することを固定する。MaxResults の既定は 20 のため、ページを辿らないと 21 サービス目
// 以降が欠落する。
func TestGetSavingsPlansCoveragesPaginates(t *testing.T) {
	first := &costexplorer.GetSavingsPlansCoverageOutput{
		SavingsPlansCoverages: []cetypes.SavingsPlansCoverage{{
			Attributes: map[string]string{"SERVICE": "Amazon EC2"},
		}},
		NextToken: aws.String("page-2"),
	}
	second := &costexplorer.GetSavingsPlansCoverageOutput{
		SavingsPlansCoverages: []cetypes.SavingsPlansCoverage{{
			Attributes: map[string]string{"SERVICE": "Amazon RDS"},
		}},
	}
	client := &fakeReservationAPI{savingsCoverageOutputs: []*costexplorer.GetSavingsPlansCoverageOutput{first, second}}
	period := &cetypes.DateInterval{Start: aws.String("2026-11-01"), End: aws.String("2026-11-30")}

	got, err := getSavingsPlansCoverages(context.Background(), client, period)
	if err != nil {
		t.Fatalf("getSavingsPlansCoverages: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("coverages length = %d, want 2", len(got))
	}
	if service := got[0].Attributes["SERVICE"]; service != "Amazon EC2" {
		t.Errorf("first service = %q, want Amazon EC2", service)
	}
	if service := got[1].Attributes["SERVICE"]; service != "Amazon RDS" {
		t.Errorf("second service = %q, want Amazon RDS", service)
	}
	if len(client.savingsCoverageInputs) != 2 {
		t.Fatalf("calls = %d, want 2", len(client.savingsCoverageInputs))
	}
	if firstInput := client.savingsCoverageInputs[0].NextToken; firstInput != nil {
		t.Errorf("first NextToken = %q, want nil", ptrStr(firstInput))
	}
	if next := ptrStr(client.savingsCoverageInputs[1].NextToken); next != "page-2" {
		t.Errorf("second NextToken = %q, want page-2", next)
	}
}

// TestGetSavingsPlansCoveragesStopsAtLastPage は最終ページの NextToken が nil のときと空文字の
// ときの両方で取得を止めることを固定する。
func TestGetSavingsPlansCoveragesStopsAtLastPage(t *testing.T) {
	tests := []struct {
		name      string
		nextToken *string
	}{
		{name: "nil", nextToken: nil},
		{name: "empty string", nextToken: aws.String("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeReservationAPI{
				savingsCoverageOutputs: []*costexplorer.GetSavingsPlansCoverageOutput{{NextToken: tt.nextToken}},
			}
			period := &cetypes.DateInterval{Start: aws.String("2026-11-01"), End: aws.String("2026-11-30")}

			got, err := getSavingsPlansCoverages(context.Background(), client, period)
			if err != nil {
				t.Fatalf("getSavingsPlansCoverages: %v", err)
			}
			if len(got) != 0 {
				t.Errorf("coverages length = %d, want 0", len(got))
			}
			if len(client.savingsCoverageInputs) != 1 {
				t.Errorf("calls = %d, want 1", len(client.savingsCoverageInputs))
			}
		})
	}
}

// TestGetSavingsPlansUtilizationDetailsPaginates は NextToken を辿って 2 ページ目も取得し、
// ARN ごとの詳細を連結することを固定する。MaxResults の既定は 20 のため、ページを辿らないと
// 21 件目以降が欠落する。
func TestGetSavingsPlansUtilizationDetailsPaginates(t *testing.T) {
	first := &costexplorer.GetSavingsPlansUtilizationDetailsOutput{
		SavingsPlansUtilizationDetails: []cetypes.SavingsPlansUtilizationDetail{{
			SavingsPlanArn: aws.String("arn:sp-1"),
		}},
		NextToken: aws.String("page-2"),
	}
	second := &costexplorer.GetSavingsPlansUtilizationDetailsOutput{
		SavingsPlansUtilizationDetails: []cetypes.SavingsPlansUtilizationDetail{{
			SavingsPlanArn: aws.String("arn:sp-2"),
		}},
	}
	client := &fakeReservationAPI{savingsUtilizationDetailsOutputs: []*costexplorer.GetSavingsPlansUtilizationDetailsOutput{first, second}}
	period := &cetypes.DateInterval{Start: aws.String("2026-11-01"), End: aws.String("2026-11-30")}

	got, err := getSavingsPlansUtilizationDetails(context.Background(), client, period)
	if err != nil {
		t.Fatalf("getSavingsPlansUtilizationDetails: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("details length = %d, want 2", len(got))
	}
	if arn := ptrStr(got[0].SavingsPlanArn); arn != "arn:sp-1" {
		t.Errorf("first ARN = %q, want arn:sp-1", arn)
	}
	if arn := ptrStr(got[1].SavingsPlanArn); arn != "arn:sp-2" {
		t.Errorf("second ARN = %q, want arn:sp-2", arn)
	}
	if len(client.savingsUtilizationDetailsInputs) != 2 {
		t.Fatalf("calls = %d, want 2", len(client.savingsUtilizationDetailsInputs))
	}
	if firstInput := client.savingsUtilizationDetailsInputs[0].NextToken; firstInput != nil {
		t.Errorf("first NextToken = %q, want nil", ptrStr(firstInput))
	}
	if next := ptrStr(client.savingsUtilizationDetailsInputs[1].NextToken); next != "page-2" {
		t.Errorf("second NextToken = %q, want page-2", next)
	}
}

// TestGetSavingsPlansUtilizationDetailsStopsAtLastPage は最終ページの NextToken が nil のときと
// 空文字のときの両方で取得を止めることを固定する。
func TestGetSavingsPlansUtilizationDetailsStopsAtLastPage(t *testing.T) {
	tests := []struct {
		name      string
		nextToken *string
	}{
		{name: "nil", nextToken: nil},
		{name: "empty string", nextToken: aws.String("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeReservationAPI{
				savingsUtilizationDetailsOutputs: []*costexplorer.GetSavingsPlansUtilizationDetailsOutput{{NextToken: tt.nextToken}},
			}
			period := &cetypes.DateInterval{Start: aws.String("2026-11-01"), End: aws.String("2026-11-30")}

			got, err := getSavingsPlansUtilizationDetails(context.Background(), client, period)
			if err != nil {
				t.Fatalf("getSavingsPlansUtilizationDetails: %v", err)
			}
			if len(got) != 0 {
				t.Errorf("details length = %d, want 0", len(got))
			}
			if len(client.savingsUtilizationDetailsInputs) != 1 {
				t.Errorf("calls = %d, want 1", len(client.savingsUtilizationDetailsInputs))
			}
		})
	}
}

// TestReservationSummariesAreNonNilWhenEmpty は取得結果が空のとき、リストのフィールドが
// null ではなく空配列になることを固定する。
func TestReservationSummariesAreNonNilWhenEmpty(t *testing.T) {
	query := ReservationQuery{
		Profile:     "prod",
		Region:      "ap-northeast-1",
		Service:     ReservationServiceEC2,
		Start:       "2026-11-01",
		End:         "2026-12-01",
		Granularity: "DAILY",
	}
	reservation, err := getReservationSummary(context.Background(), &fakeReservationAPI{}, query, emptyReservedInstances)
	if err != nil {
		t.Fatalf("getReservationSummary: %v", err)
	}
	if reservation.Coverage == nil || reservation.Utilization == nil || reservation.UtilizationDetails == nil || reservation.ReservedInstances == nil {
		t.Errorf("reservation lists must be non-nil: coverage=%v utilization=%v utilization_details=%v reserved=%v",
			reservation.Coverage, reservation.Utilization, reservation.UtilizationDetails, reservation.ReservedInstances)
	}

	savings, err := getSavingsPlansSummary(context.Background(), &fakeReservationAPI{}, "2026-11-01", "2026-12-01", emptySavingsPlans)
	if err != nil {
		t.Fatalf("getSavingsPlansSummary: %v", err)
	}
	if savings.Coverage == nil || savings.UtilizationDetails == nil || savings.SavingsPlans == nil {
		t.Errorf("savings plans lists must be non-nil: coverage=%v utilization_details=%v savings_plans=%v",
			savings.Coverage, savings.UtilizationDetails, savings.SavingsPlans)
	}
}

func TestReservationSummaryPropagatesErrors(t *testing.T) {
	query := ReservationQuery{
		Profile:     "prod",
		Region:      "ap-northeast-1",
		Service:     ReservationServiceEC2,
		Start:       "2026-11-01",
		End:         "2026-12-01",
		Granularity: "DAILY",
	}

	t.Run("reservation coverage", func(t *testing.T) {
		wantErr := errors.New("coverage failed")
		client := &fakeReservationAPI{coverageErr: wantErr}
		_, err := getReservationSummary(context.Background(), client, query, emptyReservedInstances)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
	})

	t.Run("reservation utilization", func(t *testing.T) {
		wantErr := errors.New("utilization failed")
		client := &fakeReservationAPI{utilizationErr: wantErr}
		_, err := getReservationSummary(context.Background(), client, query, emptyReservedInstances)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
	})

	t.Run("reservation utilization detail", func(t *testing.T) {
		wantErr := errors.New("utilization detail failed")
		client := &fakeReservationAPI{utilizationDetailErr: wantErr}
		_, err := getReservationSummary(context.Background(), client, query, emptyReservedInstances)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
	})

	t.Run("savings plans coverage", func(t *testing.T) {
		wantErr := errors.New("savings coverage failed")
		client := &fakeReservationAPI{savingsCoverageErr: wantErr}
		_, err := getSavingsPlansSummary(context.Background(), client, "2026-11-01", "2026-12-01", emptySavingsPlans)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
	})

	t.Run("savings plans utilization", func(t *testing.T) {
		wantErr := errors.New("savings utilization failed")
		client := &fakeReservationAPI{savingsUtilizationErr: wantErr}
		_, err := getSavingsPlansSummary(context.Background(), client, "2026-11-01", "2026-12-01", emptySavingsPlans)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
	})

	t.Run("savings plans utilization details", func(t *testing.T) {
		wantErr := errors.New("savings utilization details failed")
		client := &fakeReservationAPI{savingsUtilizationDetailsErr: wantErr}
		_, err := getSavingsPlansSummary(context.Background(), client, "2026-11-01", "2026-12-01", emptySavingsPlans)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
	})
}

func assertDateInterval(t *testing.T, got *cetypes.DateInterval, start, end string) {
	t.Helper()
	if got == nil {
		t.Fatal("TimePeriod is nil")
	}
	if ptrStr(got.Start) != start || ptrStr(got.End) != end {
		t.Errorf("TimePeriod = (%q, %q), want (%q, %q)", ptrStr(got.Start), ptrStr(got.End), start, end)
	}
}

func assertServiceFilter(t *testing.T, got *cetypes.Expression, service string) {
	t.Helper()
	if got == nil || got.Dimensions == nil {
		t.Fatal("Filter.Dimensions is nil")
	}
	if got.Dimensions.Key != cetypes.DimensionService {
		t.Errorf("Filter dimension = %q, want %q", got.Dimensions.Key, cetypes.DimensionService)
	}
	if diff := cmp.Diff([]string{service}, got.Dimensions.Values); diff != "" {
		t.Errorf("Filter values mismatch (-want +got):\n%s", diff)
	}
	if len(got.Dimensions.MatchOptions) != 0 {
		t.Errorf("Filter MatchOptions = %v, want empty", got.Dimensions.MatchOptions)
	}
}

func assertDimensionGroupBy(t *testing.T, got []cetypes.GroupDefinition, key string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("GroupBy length = %d, want 1", len(got))
	}
	if got[0].Type != cetypes.GroupDefinitionTypeDimension {
		t.Errorf("GroupBy type = %q, want %q", got[0].Type, cetypes.GroupDefinitionTypeDimension)
	}
	if gotKey := ptrStr(got[0].Key); gotKey != key {
		t.Errorf("GroupBy key = %q, want %q", gotKey, key)
	}
}
