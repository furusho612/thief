// 対応する要求: FR-33 (AWS の RI と Savings Plans の状況)。
// このファイルは issue 0247 が追加した購入済み RI と Savings Plans の取得層を検証する。
// 実 AWS へ接続できないため、SDK 型からリソースへの変換と、購入済み一覧の取得関数を
// 注入したときの統合を固定する。
package aws

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	cachetypes "github.com/aws/aws-sdk-go-v2/service/elasticache/types"
	"github.com/aws/aws-sdk-go-v2/service/opensearch"
	ostypes "github.com/aws/aws-sdk-go-v2/service/opensearch/types"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/aws/aws-sdk-go-v2/service/savingsplans"
	sptypes "github.com/aws/aws-sdk-go-v2/service/savingsplans/types"
	"github.com/google/go-cmp/cmp"
)

func TestReservedInstanceFromEC2(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	// End を Start + Duration (1 年) からずらし、実装が End ではなく Start + Duration を
	// 使ったときに赤になるようにする。
	end := start.AddDate(2, 0, 0)
	ri := ec2types.ReservedInstances{
		ReservedInstancesId: aws.String("ri-123"),
		InstanceType:        ec2types.InstanceTypeM5Large,
		InstanceCount:       aws.Int32(3),
		State:               ec2types.ReservedInstanceStateActive,
		OfferingType:        ec2types.OfferingTypeValuesAllUpfront,
		Scope:               ec2types.ScopeRegional,
		ProductDescription:  ec2types.RIProductDescriptionLinuxUnix,
		Start:               &start,
		End:                 &end,
		Duration:            aws.Int64(31536000),
		FixedPrice:          aws.Float32(100.5),
		UsagePrice:          aws.Float32(0.25),
		CurrencyCode:        ec2types.CurrencyCodeValuesUsd,
	}
	want := ReservedInstanceResource{
		ID:              "ri-123",
		InstanceType:    "m5.large",
		Count:           3,
		State:           "active",
		OfferingType:    "All Upfront",
		Scope:           "Region",
		Platform:        "Linux/UNIX",
		StartTime:       start.Format(time.RFC3339),
		EndTime:         end.Format(time.RFC3339),
		DurationSeconds: 31536000,
		FixedPrice:      100.5,
		UsagePrice:      0.25,
		Currency:        "USD",
	}
	if diff := cmp.Diff(want, reservedInstanceFromEC2(ri)); diff != "" {
		t.Errorf("ec2 reserved instance mismatch (-want +got):\n%s", diff)
	}
}

func TestReservedInstanceFromRDS(t *testing.T) {
	start := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	ri := rdstypes.ReservedDBInstance{
		ReservedDBInstanceId: aws.String("rds-ri-1"),
		DBInstanceClass:      aws.String("db.m5.large"),
		DBInstanceCount:      aws.Int32(2),
		State:                aws.String("active"),
		OfferingType:         aws.String("All Upfront"),
		ProductDescription:   aws.String("postgresql"),
		MultiAZ:              aws.Bool(true),
		StartTime:            &start,
		Duration:             aws.Int32(31536000),
		FixedPrice:           aws.Float64(200.75),
		UsagePrice:           aws.Float64(0.1),
		CurrencyCode:         aws.String("USD"),
	}
	want := ReservedInstanceResource{
		ID:              "rds-ri-1",
		InstanceType:    "db.m5.large",
		Count:           2,
		State:           "active",
		OfferingType:    "All Upfront",
		Platform:        "postgresql",
		MultiAZ:         true,
		StartTime:       start.Format(time.RFC3339),
		EndTime:         start.Add(31536000 * time.Second).Format(time.RFC3339),
		DurationSeconds: 31536000,
		FixedPrice:      200.75,
		UsagePrice:      0.1,
		Currency:        "USD",
	}
	if diff := cmp.Diff(want, reservedInstanceFromRDS(ri)); diff != "" {
		t.Errorf("rds reserved instance mismatch (-want +got):\n%s", diff)
	}
}

func TestReservedInstanceFromElastiCache(t *testing.T) {
	start := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	ri := cachetypes.ReservedCacheNode{
		ReservedCacheNodeId: aws.String("cache-ri-1"),
		CacheNodeType:       aws.String("cache.m5.large"),
		CacheNodeCount:      aws.Int32(4),
		State:               aws.String("active"),
		OfferingType:        aws.String("Heavy Utilization"),
		ProductDescription:  aws.String("redis"),
		StartTime:           &start,
		Duration:            aws.Int32(94608000),
		FixedPrice:          aws.Float64(300),
		UsagePrice:          aws.Float64(0.05),
	}
	want := ReservedInstanceResource{
		ID:              "cache-ri-1",
		InstanceType:    "cache.m5.large",
		Count:           4,
		State:           "active",
		OfferingType:    "Heavy Utilization",
		Platform:        "redis",
		StartTime:       start.Format(time.RFC3339),
		EndTime:         start.Add(94608000 * time.Second).Format(time.RFC3339),
		DurationSeconds: 94608000,
		FixedPrice:      300,
		UsagePrice:      0.05,
	}
	if diff := cmp.Diff(want, reservedInstanceFromElastiCache(ri)); diff != "" {
		t.Errorf("elasticache reserved instance mismatch (-want +got):\n%s", diff)
	}
}

func TestReservedInstanceFromOpenSearch(t *testing.T) {
	start := time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)
	ri := ostypes.ReservedInstance{
		ReservedInstanceId: aws.String("os-ri-1"),
		InstanceType:       ostypes.OpenSearchPartitionInstanceTypeM5LargeSearch,
		InstanceCount:      1,
		State:              aws.String("active"),
		PaymentOption:      ostypes.ReservedInstancePaymentOptionAllUpfront,
		StartTime:          &start,
		Duration:           31536000,
		FixedPrice:         aws.Float64(400),
		UsagePrice:         aws.Float64(0.02),
		CurrencyCode:       aws.String("USD"),
	}
	want := ReservedInstanceResource{
		ID:              "os-ri-1",
		InstanceType:    "m5.large.search",
		Count:           1,
		State:           "active",
		OfferingType:    "ALL_UPFRONT",
		StartTime:       start.Format(time.RFC3339),
		EndTime:         start.Add(31536000 * time.Second).Format(time.RFC3339),
		DurationSeconds: 31536000,
		FixedPrice:      400,
		UsagePrice:      0.02,
		Currency:        "USD",
	}
	if diff := cmp.Diff(want, reservedInstanceFromOpenSearch(ri)); diff != "" {
		t.Errorf("opensearch reserved instance mismatch (-want +got):\n%s", diff)
	}
}

func TestReservedEndTime(t *testing.T) {
	start := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	zero := time.Time{}
	tests := []struct {
		name      string
		start     *time.Time
		duration  int32
		wantEmpty bool
		want      string
	}{
		{name: "nil start", start: nil, duration: 3600, wantEmpty: true},
		{name: "zero start", start: &zero, duration: 3600, wantEmpty: true},
		{name: "zero duration", start: &start, duration: 0, wantEmpty: true},
		{name: "negative duration", start: &start, duration: -1, wantEmpty: true},
		{name: "valid", start: &start, duration: 3600, want: start.Add(time.Hour).Format(time.RFC3339)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := reservedEndTime(tt.start, tt.duration)
			if tt.wantEmpty {
				if got != "" {
					t.Fatalf("reservedEndTime = %q, want empty string", got)
				}
				return
			}
			if got != tt.want {
				t.Errorf("reservedEndTime = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSavingsPlanFromSDK(t *testing.T) {
	sp := sptypes.SavingsPlan{
		SavingsPlanId:          aws.String("sp-123"),
		SavingsPlanArn:         aws.String("arn:aws:savingsplans::123:savingsplan/sp-123"),
		SavingsPlanType:        sptypes.SavingsPlanTypeCompute,
		State:                  sptypes.SavingsPlanStateActive,
		Commitment:             aws.String("100.5"),
		Currency:               sptypes.CurrencyCodeUsd,
		PaymentOption:          sptypes.SavingsPlanPaymentOptionAllUpfront,
		TermDurationInSeconds:  31536000,
		Start:                  aws.String("2026-01-01T00:00:00Z"),
		End:                    aws.String("2027-01-01T00:00:00Z"),
		Region:                 aws.String("us-east-1"),
		Ec2InstanceFamily:      aws.String("m5"),
		UpfrontPaymentAmount:   aws.String("50.25"),
		RecurringPaymentAmount: aws.String("4.5"),
		Description:            aws.String("1 year compute savings plan"),
	}
	want := SavingsPlanResource{
		ID:                "sp-123",
		ARN:               "arn:aws:savingsplans::123:savingsplan/sp-123",
		Type:              "Compute",
		State:             "active",
		Commitment:        100.5,
		Currency:          "USD",
		PaymentOption:     "All Upfront",
		TermSeconds:       31536000,
		StartTime:         "2026-01-01T00:00:00Z",
		EndTime:           "2027-01-01T00:00:00Z",
		Region:            "us-east-1",
		EC2InstanceFamily: "m5",
		UpfrontPayment:    50.25,
		RecurringPayment:  4.5,
		Description:       "1 year compute savings plan",
	}
	if diff := cmp.Diff(want, savingsPlanFromSDK(sp)); diff != "" {
		t.Errorf("savings plan mismatch (-want +got):\n%s", diff)
	}
}

// TestGetReservationSummaryInjectsReservedInstances は購入済み一覧の取得関数を注入し、
// 注入した関数が返した一覧が ReservedInstances に入ることと、サービスが渡ることを固定する。
func TestGetReservationSummaryInjectsReservedInstances(t *testing.T) {
	query := ReservationQuery{
		Profile:     "prod",
		Region:      "ap-northeast-1",
		Service:     ReservationServiceRDS,
		Start:       "2026-11-01",
		End:         "2026-12-01",
		Granularity: "DAILY",
	}
	var called ReservationService
	list := func(_ context.Context, service ReservationService) ([]ReservedInstanceResource, error) {
		called = service
		return []ReservedInstanceResource{{ID: "ri-1", InstanceType: "db.m5.large"}}, nil
	}

	got, err := getReservationSummary(context.Background(), &fakeReservationAPI{}, query, list)
	if err != nil {
		t.Fatalf("getReservationSummary: %v", err)
	}
	if called != ReservationServiceRDS {
		t.Errorf("list service = %q, want %q", called, ReservationServiceRDS)
	}
	want := []ReservedInstanceResource{{ID: "ri-1", InstanceType: "db.m5.large"}}
	if diff := cmp.Diff(want, got.ReservedInstances); diff != "" {
		t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
	}
}

// TestGetReservationSummaryListError は購入済み一覧の取得が失敗したとき、カバレッジと
// 使用率が取れていても全体がエラーになることを固定する。
func TestGetReservationSummaryListError(t *testing.T) {
	query := ReservationQuery{
		Profile:     "prod",
		Region:      "ap-northeast-1",
		Service:     ReservationServiceEC2,
		Start:       "2026-11-01",
		End:         "2026-12-01",
		Granularity: "DAILY",
	}
	wantErr := errors.New("list failed")
	list := func(context.Context, ReservationService) ([]ReservedInstanceResource, error) {
		return nil, wantErr
	}

	got, err := getReservationSummary(context.Background(), &fakeReservationAPI{}, query, list)
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want wrapped %v", err, wantErr)
	}
	if diff := cmp.Diff(ReservationSummary{}, got); diff != "" {
		t.Errorf("summary mismatch (-want +got):\n%s", diff)
	}
}

// TestGetSavingsPlansSummaryInjectsSavingsPlans は購入済み一覧の取得関数を注入し、
// 注入した関数が返した一覧が SavingsPlans に入ることを固定する。
func TestGetSavingsPlansSummaryInjectsSavingsPlans(t *testing.T) {
	list := func(context.Context) ([]SavingsPlanResource, error) {
		return []SavingsPlanResource{{ID: "sp-1", Type: "Compute"}}, nil
	}

	got, err := getSavingsPlansSummary(context.Background(), &fakeReservationAPI{}, "2026-11-01", "2026-12-01", list)
	if err != nil {
		t.Fatalf("getSavingsPlansSummary: %v", err)
	}
	want := []SavingsPlanResource{{ID: "sp-1", Type: "Compute"}}
	if diff := cmp.Diff(want, got.SavingsPlans); diff != "" {
		t.Errorf("savings plans mismatch (-want +got):\n%s", diff)
	}
}

// TestGetSavingsPlansSummaryListError は購入済み一覧の取得が失敗したとき、カバレッジと
// 使用率が取れていても全体がエラーになることを固定する。
func TestGetSavingsPlansSummaryListError(t *testing.T) {
	wantErr := errors.New("list failed")
	list := func(context.Context) ([]SavingsPlanResource, error) {
		return nil, wantErr
	}

	got, err := getSavingsPlansSummary(context.Background(), &fakeReservationAPI{}, "2026-11-01", "2026-12-01", list)
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want wrapped %v", err, wantErr)
	}
	if diff := cmp.Diff(SavingsPlansSummary{}, got); diff != "" {
		t.Errorf("summary mismatch (-want +got):\n%s", diff)
	}
}

// TestReservationInventoryListsAreNonNilWhenEmpty は購入済み一覧の取得関数が nil を返した
// ときも、JSON のフィールドが null ではなく空配列になることを固定する。
func TestReservationInventoryListsAreNonNilWhenEmpty(t *testing.T) {
	query := ReservationQuery{
		Profile:     "prod",
		Region:      "ap-northeast-1",
		Service:     ReservationServiceEC2,
		Start:       "2026-11-01",
		End:         "2026-12-01",
		Granularity: "DAILY",
	}
	reservation, err := getReservationSummary(context.Background(), &fakeReservationAPI{}, query,
		func(context.Context, ReservationService) ([]ReservedInstanceResource, error) { return nil, nil })
	if err != nil {
		t.Fatalf("getReservationSummary: %v", err)
	}
	if reservation.ReservedInstances == nil {
		t.Error("reserved instances is nil, want empty slice")
	} else if len(reservation.ReservedInstances) != 0 {
		t.Errorf("len(reserved instances) = %d, want 0", len(reservation.ReservedInstances))
	}

	savings, err := getSavingsPlansSummary(context.Background(), &fakeReservationAPI{}, "2026-11-01", "2026-12-01",
		func(context.Context) ([]SavingsPlanResource, error) { return nil, nil })
	if err != nil {
		t.Fatalf("getSavingsPlansSummary: %v", err)
	}
	if savings.SavingsPlans == nil {
		t.Error("savings plans is nil, want empty slice")
	} else if len(savings.SavingsPlans) != 0 {
		t.Errorf("len(savings plans) = %d, want 0", len(savings.SavingsPlans))
	}
}

// fakeEC2ReservedInstancesAPI は ec2ReservedInstancesAPI の手書きフェイク。
type fakeEC2ReservedInstancesAPI struct {
	output *ec2.DescribeReservedInstancesOutput
	err    error
}

func (f *fakeEC2ReservedInstancesAPI) DescribeReservedInstances(_ context.Context, _ *ec2.DescribeReservedInstancesInput, _ ...func(*ec2.Options)) (*ec2.DescribeReservedInstancesOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.output, nil
}

func TestCollectEC2ReservedInstances(t *testing.T) {
	t.Run("keeps only active items", func(t *testing.T) {
		client := &fakeEC2ReservedInstancesAPI{output: &ec2.DescribeReservedInstancesOutput{
			ReservedInstances: []ec2types.ReservedInstances{
				{ReservedInstancesId: aws.String("ri-active"), State: ec2types.ReservedInstanceStateActive},
				{ReservedInstancesId: aws.String("ri-retired"), State: ec2types.ReservedInstanceStateRetired},
			},
		}}
		got, err := collectEC2ReservedInstances(context.Background(), client)
		if err != nil {
			t.Fatalf("collectEC2ReservedInstances: %v", err)
		}
		want := []ReservedInstanceResource{{ID: "ri-active", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("returns empty when no item is active", func(t *testing.T) {
		client := &fakeEC2ReservedInstancesAPI{output: &ec2.DescribeReservedInstancesOutput{
			ReservedInstances: []ec2types.ReservedInstances{
				{ReservedInstancesId: aws.String("ri-retired"), State: ec2types.ReservedInstanceStateRetired},
				{ReservedInstancesId: aws.String("ri-pending"), State: ec2types.ReservedInstanceStatePaymentPending},
			},
		}}
		got, err := collectEC2ReservedInstances(context.Background(), client)
		if err != nil {
			t.Fatalf("collectEC2ReservedInstances: %v", err)
		}
		if diff := cmp.Diff([]ReservedInstanceResource{}, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("propagates error", func(t *testing.T) {
		wantErr := errors.New("describe failed")
		client := &fakeEC2ReservedInstancesAPI{err: wantErr}
		got, err := collectEC2ReservedInstances(context.Background(), client)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
		if got != nil {
			t.Errorf("reserved instances = %v, want nil", got)
		}
	})
}

// fakeRDSPaginator は rdsReservedInstancesPaginator の手書きフェイク。
type fakeRDSPaginator struct {
	pages []*rds.DescribeReservedDBInstancesOutput
	err   error
	index int
}

func (f *fakeRDSPaginator) HasMorePages() bool { return f.index < len(f.pages) }

func (f *fakeRDSPaginator) NextPage(_ context.Context, _ ...func(*rds.Options)) (*rds.DescribeReservedDBInstancesOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	page := f.pages[f.index]
	f.index++
	return page, nil
}

func TestCollectRDSReservedInstances(t *testing.T) {
	t.Run("concatenates two pages", func(t *testing.T) {
		paginator := &fakeRDSPaginator{pages: []*rds.DescribeReservedDBInstancesOutput{
			{ReservedDBInstances: []rdstypes.ReservedDBInstance{{ReservedDBInstanceId: aws.String("rds-1"), State: aws.String("active")}}},
			{ReservedDBInstances: []rdstypes.ReservedDBInstance{{ReservedDBInstanceId: aws.String("rds-2"), State: aws.String("active")}}},
		}}
		got, err := collectRDSReservedInstances(context.Background(), paginator)
		if err != nil {
			t.Fatalf("collectRDSReservedInstances: %v", err)
		}
		want := []ReservedInstanceResource{{ID: "rds-1", State: "active"}, {ID: "rds-2", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
		if paginator.index != 2 {
			t.Errorf("pages read = %d, want 2", paginator.index)
		}
	})

	t.Run("keeps only active items", func(t *testing.T) {
		paginator := &fakeRDSPaginator{pages: []*rds.DescribeReservedDBInstancesOutput{
			{ReservedDBInstances: []rdstypes.ReservedDBInstance{
				{ReservedDBInstanceId: aws.String("rds-active"), State: aws.String("active")},
				{ReservedDBInstanceId: aws.String("rds-retired"), State: aws.String("retired")},
			}},
		}}
		got, err := collectRDSReservedInstances(context.Background(), paginator)
		if err != nil {
			t.Fatalf("collectRDSReservedInstances: %v", err)
		}
		want := []ReservedInstanceResource{{ID: "rds-active", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("propagates error", func(t *testing.T) {
		wantErr := errors.New("describe failed")
		paginator := &fakeRDSPaginator{pages: []*rds.DescribeReservedDBInstancesOutput{{}}, err: wantErr}
		got, err := collectRDSReservedInstances(context.Background(), paginator)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
		if got != nil {
			t.Errorf("reserved instances = %v, want nil", got)
		}
	})
}

// fakeElastiCachePaginator は elastiCacheReservedInstancesPaginator の手書きフェイク。
type fakeElastiCachePaginator struct {
	pages []*elasticache.DescribeReservedCacheNodesOutput
	err   error
	index int
}

func (f *fakeElastiCachePaginator) HasMorePages() bool { return f.index < len(f.pages) }

func (f *fakeElastiCachePaginator) NextPage(_ context.Context, _ ...func(*elasticache.Options)) (*elasticache.DescribeReservedCacheNodesOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	page := f.pages[f.index]
	f.index++
	return page, nil
}

func TestCollectElastiCacheReservedInstances(t *testing.T) {
	t.Run("concatenates two pages", func(t *testing.T) {
		paginator := &fakeElastiCachePaginator{pages: []*elasticache.DescribeReservedCacheNodesOutput{
			{ReservedCacheNodes: []cachetypes.ReservedCacheNode{{ReservedCacheNodeId: aws.String("cache-1"), State: aws.String("active")}}},
			{ReservedCacheNodes: []cachetypes.ReservedCacheNode{{ReservedCacheNodeId: aws.String("cache-2"), State: aws.String("active")}}},
		}}
		got, err := collectElastiCacheReservedInstances(context.Background(), paginator)
		if err != nil {
			t.Fatalf("collectElastiCacheReservedInstances: %v", err)
		}
		want := []ReservedInstanceResource{{ID: "cache-1", State: "active"}, {ID: "cache-2", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
		if paginator.index != 2 {
			t.Errorf("pages read = %d, want 2", paginator.index)
		}
	})

	t.Run("keeps only active items", func(t *testing.T) {
		paginator := &fakeElastiCachePaginator{pages: []*elasticache.DescribeReservedCacheNodesOutput{
			{ReservedCacheNodes: []cachetypes.ReservedCacheNode{
				{ReservedCacheNodeId: aws.String("cache-active"), State: aws.String("active")},
				{ReservedCacheNodeId: aws.String("cache-retired"), State: aws.String("retired")},
			}},
		}}
		got, err := collectElastiCacheReservedInstances(context.Background(), paginator)
		if err != nil {
			t.Fatalf("collectElastiCacheReservedInstances: %v", err)
		}
		want := []ReservedInstanceResource{{ID: "cache-active", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("propagates error", func(t *testing.T) {
		wantErr := errors.New("describe failed")
		paginator := &fakeElastiCachePaginator{pages: []*elasticache.DescribeReservedCacheNodesOutput{{}}, err: wantErr}
		got, err := collectElastiCacheReservedInstances(context.Background(), paginator)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
		if got != nil {
			t.Errorf("reserved instances = %v, want nil", got)
		}
	})
}

// fakeOpenSearchPaginator は openSearchReservedInstancesPaginator の手書きフェイク。
type fakeOpenSearchPaginator struct {
	pages []*opensearch.DescribeReservedInstancesOutput
	err   error
	index int
}

func (f *fakeOpenSearchPaginator) HasMorePages() bool { return f.index < len(f.pages) }

func (f *fakeOpenSearchPaginator) NextPage(_ context.Context, _ ...func(*opensearch.Options)) (*opensearch.DescribeReservedInstancesOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	page := f.pages[f.index]
	f.index++
	return page, nil
}

func TestCollectOpenSearchReservedInstances(t *testing.T) {
	t.Run("concatenates two pages", func(t *testing.T) {
		paginator := &fakeOpenSearchPaginator{pages: []*opensearch.DescribeReservedInstancesOutput{
			{ReservedInstances: []ostypes.ReservedInstance{{ReservedInstanceId: aws.String("os-1"), State: aws.String("active")}}},
			{ReservedInstances: []ostypes.ReservedInstance{{ReservedInstanceId: aws.String("os-2"), State: aws.String("active")}}},
		}}
		got, err := collectOpenSearchReservedInstances(context.Background(), paginator)
		if err != nil {
			t.Fatalf("collectOpenSearchReservedInstances: %v", err)
		}
		want := []ReservedInstanceResource{{ID: "os-1", State: "active"}, {ID: "os-2", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
		if paginator.index != 2 {
			t.Errorf("pages read = %d, want 2", paginator.index)
		}
	})

	t.Run("keeps only active items", func(t *testing.T) {
		paginator := &fakeOpenSearchPaginator{pages: []*opensearch.DescribeReservedInstancesOutput{
			{ReservedInstances: []ostypes.ReservedInstance{
				{ReservedInstanceId: aws.String("os-active"), State: aws.String("active")},
				{ReservedInstanceId: aws.String("os-retired"), State: aws.String("retired")},
			}},
		}}
		got, err := collectOpenSearchReservedInstances(context.Background(), paginator)
		if err != nil {
			t.Fatalf("collectOpenSearchReservedInstances: %v", err)
		}
		want := []ReservedInstanceResource{{ID: "os-active", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("propagates error", func(t *testing.T) {
		wantErr := errors.New("describe failed")
		paginator := &fakeOpenSearchPaginator{pages: []*opensearch.DescribeReservedInstancesOutput{{}}, err: wantErr}
		got, err := collectOpenSearchReservedInstances(context.Background(), paginator)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
		if got != nil {
			t.Errorf("reserved instances = %v, want nil", got)
		}
	})
}

// fakeSavingsPlansListerAPI は savingsPlansListerAPI の手書きフェイク。
type fakeSavingsPlansListerAPI struct {
	pages []*savingsplans.DescribeSavingsPlansOutput
	err   error
	index int
}

func (f *fakeSavingsPlansListerAPI) DescribeSavingsPlans(_ context.Context, _ *savingsplans.DescribeSavingsPlansInput, _ ...func(*savingsplans.Options)) (*savingsplans.DescribeSavingsPlansOutput, error) {
	if f.err != nil {
		return nil, f.err
	}
	page := f.pages[f.index]
	f.index++
	return page, nil
}

// TestCollectSavingsPlans は 2 ページを連結し、最終ページの NextToken が nil と空文字の
// どちらでも停止することを固定する。あわせて State が active のものだけを返すことを固定する。
func TestCollectSavingsPlans(t *testing.T) {
	tests := []struct {
		name      string
		lastToken *string
	}{
		{name: "nil token stops", lastToken: nil},
		{name: "empty token stops", lastToken: aws.String("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeSavingsPlansListerAPI{pages: []*savingsplans.DescribeSavingsPlansOutput{
				{
					SavingsPlans: []sptypes.SavingsPlan{{SavingsPlanId: aws.String("sp-1"), State: sptypes.SavingsPlanStateActive}},
					NextToken:    aws.String("page-2"),
				},
				{
					SavingsPlans: []sptypes.SavingsPlan{{SavingsPlanId: aws.String("sp-2"), State: sptypes.SavingsPlanStateActive}},
					NextToken:    tt.lastToken,
				},
			}}
			got, err := collectSavingsPlans(context.Background(), client)
			if err != nil {
				t.Fatalf("collectSavingsPlans: %v", err)
			}
			want := []SavingsPlanResource{{ID: "sp-1", State: "active"}, {ID: "sp-2", State: "active"}}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("savings plans mismatch (-want +got):\n%s", diff)
			}
			if client.index != 2 {
				t.Errorf("pages read = %d, want 2", client.index)
			}
		})
	}

	t.Run("keeps only active plans", func(t *testing.T) {
		client := &fakeSavingsPlansListerAPI{pages: []*savingsplans.DescribeSavingsPlansOutput{
			{
				SavingsPlans: []sptypes.SavingsPlan{
					{SavingsPlanId: aws.String("sp-active"), State: sptypes.SavingsPlanStateActive},
					{SavingsPlanId: aws.String("sp-retired"), State: sptypes.SavingsPlanStateRetired},
				},
			},
		}}
		got, err := collectSavingsPlans(context.Background(), client)
		if err != nil {
			t.Fatalf("collectSavingsPlans: %v", err)
		}
		want := []SavingsPlanResource{{ID: "sp-active", State: "active"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("savings plans mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("returns empty when no plan is active", func(t *testing.T) {
		client := &fakeSavingsPlansListerAPI{pages: []*savingsplans.DescribeSavingsPlansOutput{
			{
				SavingsPlans: []sptypes.SavingsPlan{
					{SavingsPlanId: aws.String("sp-retired"), State: sptypes.SavingsPlanStateRetired},
					{SavingsPlanId: aws.String("sp-failed"), State: sptypes.SavingsPlanStatePaymentFailed},
				},
			},
		}}
		got, err := collectSavingsPlans(context.Background(), client)
		if err != nil {
			t.Fatalf("collectSavingsPlans: %v", err)
		}
		if diff := cmp.Diff([]SavingsPlanResource{}, got); diff != "" {
			t.Errorf("savings plans mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("propagates error", func(t *testing.T) {
		wantErr := errors.New("describe failed")
		client := &fakeSavingsPlansListerAPI{err: wantErr}
		got, err := collectSavingsPlans(context.Background(), client)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
		if got != nil {
			t.Errorf("savings plans = %v, want nil", got)
		}
	})
}

// TestCollectPagedError は next がエラーを返したとき、部分的な結果を返さずエラーになることを
// 固定する。
func TestCollectPagedError(t *testing.T) {
	wantErr := errors.New("next failed")
	calls := 0
	hasMore := func() bool { return calls < 2 }
	next := func(context.Context) ([]int, error) {
		calls++
		if calls == 2 {
			return []int{2}, wantErr
		}
		return []int{1}, nil
	}

	got, err := collectPaged(context.Background(), hasMore, next)
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want wrapped %v", err, wantErr)
	}
	if got != nil {
		t.Errorf("items = %v, want nil", got)
	}
}

// TestIsActiveReservationState は active の判定が大文字小文字を区別しないことを固定する。
func TestIsActiveReservationState(t *testing.T) {
	tests := []struct {
		name  string
		state string
		want  bool
	}{
		{name: "lowercase active", state: "active", want: true},
		{name: "uppercase active", state: "ACTIVE", want: true},
		{name: "mixed case active", state: "Active", want: true},
		{name: "retired", state: "retired", want: false},
		{name: "payment pending", state: "payment-pending", want: false},
		{name: "empty", state: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isActiveReservationState(tt.state); got != tt.want {
				t.Errorf("isActiveReservationState(%q) = %t, want %t", tt.state, got, tt.want)
			}
		})
	}
}

// TestMapReservedInstances は State が active の RI だけを写し、すべて active 以外のときも
// nil ではなく空のスライスを返すことを固定する。
func TestMapReservedInstances(t *testing.T) {
	type item struct {
		id    string
		state string
	}
	convert := func(it item) ReservedInstanceResource {
		return ReservedInstanceResource{ID: it.id, State: it.state}
	}
	tests := []struct {
		name  string
		items []item
		want  []ReservedInstanceResource
	}{
		{
			name:  "keeps active and drops retired",
			items: []item{{id: "a", state: "active"}, {id: "r", state: "retired"}},
			want:  []ReservedInstanceResource{{ID: "a", State: "active"}},
		},
		{
			name:  "returns empty when no item is active",
			items: []item{{id: "r", state: "retired"}, {id: "f", state: "payment-failed"}},
			want:  []ReservedInstanceResource{},
		},
		{
			name:  "returns empty for empty input",
			items: nil,
			want:  []ReservedInstanceResource{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, mapReservedInstances(tt.items, convert)); diff != "" {
				t.Errorf("reserved instances mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// TestReservedInstanceNilDurationLeavesEndEmpty は RDS と ElastiCache で開始日と予約期間が
// nil のとき、期限が空文字で DurationSeconds が 0 になることを固定する。
func TestReservedInstanceNilDurationLeavesEndEmpty(t *testing.T) {
	t.Run("rds", func(t *testing.T) {
		got := reservedInstanceFromRDS(rdstypes.ReservedDBInstance{ReservedDBInstanceId: aws.String("rds-nil")})
		if got.StartTime != "" {
			t.Errorf("StartTime = %q, want empty string", got.StartTime)
		}
		if got.EndTime != "" {
			t.Errorf("EndTime = %q, want empty string", got.EndTime)
		}
		if got.DurationSeconds != 0 {
			t.Errorf("DurationSeconds = %d, want 0", got.DurationSeconds)
		}
	})

	t.Run("elasticache", func(t *testing.T) {
		got := reservedInstanceFromElastiCache(cachetypes.ReservedCacheNode{ReservedCacheNodeId: aws.String("cache-nil")})
		if got.StartTime != "" {
			t.Errorf("StartTime = %q, want empty string", got.StartTime)
		}
		if got.EndTime != "" {
			t.Errorf("EndTime = %q, want empty string", got.EndTime)
		}
		if got.DurationSeconds != 0 {
			t.Errorf("DurationSeconds = %d, want 0", got.DurationSeconds)
		}
	})
}
