package aws

import (
	"context"
	"fmt"
	"strings"
	"time"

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
)

// listReservedInstances は指定したサービスの購入済み RI のうち、State が active のものを
// 取得する。RI はリージョン単位のため、呼び出し元が指定したリージョンのクライアントを使う。
func listReservedInstances(ctx context.Context, profile, region string, service ReservationService) ([]ReservedInstanceResource, error) {
	switch service {
	case ReservationServiceEC2:
		return listEC2ReservedInstances(ctx, profile, region)
	case ReservationServiceRDS:
		return listRDSReservedInstances(ctx, profile, region)
	case ReservationServiceElastiCache:
		return listElastiCacheReservedInstances(ctx, profile, region)
	case ReservationServiceOpenSearch:
		return listOpenSearchReservedInstances(ctx, profile, region)
	default:
		return nil, fmt.Errorf("%w: %q", ErrInvalidReservationService, service)
	}
}

// ec2ReservedInstancesAPI は EC2 の購入済み RI 取得に必要な操作の集合。
// テストでは手書きフェイクを差し込む。
type ec2ReservedInstancesAPI interface {
	DescribeReservedInstances(ctx context.Context, params *ec2.DescribeReservedInstancesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeReservedInstancesOutput, error)
}

// rdsReservedInstancesPaginator は RDS の購入済み RI の paginator が満たす操作の集合。
type rdsReservedInstancesPaginator interface {
	HasMorePages() bool
	NextPage(ctx context.Context, optFns ...func(*rds.Options)) (*rds.DescribeReservedDBInstancesOutput, error)
}

// elastiCacheReservedInstancesPaginator は ElastiCache の購入済み RI の paginator が満たす操作の集合。
type elastiCacheReservedInstancesPaginator interface {
	HasMorePages() bool
	NextPage(ctx context.Context, optFns ...func(*elasticache.Options)) (*elasticache.DescribeReservedCacheNodesOutput, error)
}

// openSearchReservedInstancesPaginator は OpenSearch の購入済み RI の paginator が満たす操作の集合。
type openSearchReservedInstancesPaginator interface {
	HasMorePages() bool
	NextPage(ctx context.Context, optFns ...func(*opensearch.Options)) (*opensearch.DescribeReservedInstancesOutput, error)
}

// savingsPlansListerAPI は購入済み Savings Plans の取得に必要な操作の集合。
type savingsPlansListerAPI interface {
	DescribeSavingsPlans(ctx context.Context, params *savingsplans.DescribeSavingsPlansInput, optFns ...func(*savingsplans.Options)) (*savingsplans.DescribeSavingsPlansOutput, error)
}

// collectPaged は hasMore が true の間 next を呼び、結果を連結する。next がエラーを
// 返したら部分的な結果を返さずエラーを返す。
func collectPaged[T any](ctx context.Context, hasMore func() bool, next func(context.Context) ([]T, error)) ([]T, error) {
	items := make([]T, 0)
	for hasMore() {
		page, err := next(ctx)
		if err != nil {
			return nil, err
		}
		items = append(items, page...)
	}
	return items, nil
}

// isActiveReservationState は予約の状態が active かを返す。AWS は小文字で返すが、
// 大文字小文字を区別せずに判定する。
func isActiveReservationState(state string) bool {
	return strings.EqualFold(state, "active")
}

// mapReservedInstances は SDK の RI のスライスを、State が active のリソースのスライスへ写す。
// 入力が空でも nil ではなく空のスライスを返す。
func mapReservedInstances[T any](items []T, convert func(T) ReservedInstanceResource) []ReservedInstanceResource {
	resources := make([]ReservedInstanceResource, 0, len(items))
	for _, item := range items {
		resource := convert(item)
		if !isActiveReservationState(resource.State) {
			continue
		}
		resources = append(resources, resource)
	}
	return resources
}

// listEC2ReservedInstances は EC2 の購入済み RI を取得する。DescribeReservedInstances は
// ページを持たず全件を 1 回の応答で返すため、paginator を使わない。
func listEC2ReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error) {
	client, err := newEC2Client(ctx, profile, region)
	if err != nil {
		return nil, err
	}
	return collectEC2ReservedInstances(ctx, client)
}

// collectEC2ReservedInstances は生成済みクライアントで EC2 の購入済み RI を取得する。
func collectEC2ReservedInstances(ctx context.Context, client ec2ReservedInstancesAPI) ([]ReservedInstanceResource, error) {
	out, err := client.DescribeReservedInstances(ctx, &ec2.DescribeReservedInstancesInput{})
	if err != nil {
		return nil, fmt.Errorf("describe ec2 reserved instances: %w", err)
	}
	return mapReservedInstances(out.ReservedInstances, reservedInstanceFromEC2), nil
}

// listRDSReservedInstances は RDS の購入済み RI を全ページ取得する。
func listRDSReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error) {
	client, err := newRDSClient(ctx, profile, region)
	if err != nil {
		return nil, err
	}
	paginator := rds.NewDescribeReservedDBInstancesPaginator(client, &rds.DescribeReservedDBInstancesInput{})
	return collectRDSReservedInstances(ctx, paginator)
}

// collectRDSReservedInstances は paginator を辿って RDS の購入済み RI を取得する。
func collectRDSReservedInstances(ctx context.Context, paginator rdsReservedInstancesPaginator) ([]ReservedInstanceResource, error) {
	items, err := collectPaged(ctx, paginator.HasMorePages, func(ctx context.Context) ([]rdstypes.ReservedDBInstance, error) {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describe rds reserved instances: %w", err)
		}
		return page.ReservedDBInstances, nil
	})
	if err != nil {
		return nil, err
	}
	return mapReservedInstances(items, reservedInstanceFromRDS), nil
}

// listElastiCacheReservedInstances は ElastiCache の購入済み RI を全ページ取得する。
func listElastiCacheReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error) {
	client, err := newElastiCacheClient(ctx, profile, region)
	if err != nil {
		return nil, err
	}
	paginator := elasticache.NewDescribeReservedCacheNodesPaginator(client, &elasticache.DescribeReservedCacheNodesInput{})
	return collectElastiCacheReservedInstances(ctx, paginator)
}

// collectElastiCacheReservedInstances は paginator を辿って ElastiCache の購入済み RI を取得する。
func collectElastiCacheReservedInstances(ctx context.Context, paginator elastiCacheReservedInstancesPaginator) ([]ReservedInstanceResource, error) {
	items, err := collectPaged(ctx, paginator.HasMorePages, func(ctx context.Context) ([]cachetypes.ReservedCacheNode, error) {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describe elasticache reserved nodes: %w", err)
		}
		return page.ReservedCacheNodes, nil
	})
	if err != nil {
		return nil, err
	}
	return mapReservedInstances(items, reservedInstanceFromElastiCache), nil
}

// listOpenSearchReservedInstances は OpenSearch の購入済み RI を全ページ取得する。
func listOpenSearchReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error) {
	client, err := newOpenSearchClient(ctx, profile, region)
	if err != nil {
		return nil, err
	}
	paginator := opensearch.NewDescribeReservedInstancesPaginator(client, &opensearch.DescribeReservedInstancesInput{})
	return collectOpenSearchReservedInstances(ctx, paginator)
}

// collectOpenSearchReservedInstances は paginator を辿って OpenSearch の購入済み RI を取得する。
func collectOpenSearchReservedInstances(ctx context.Context, paginator openSearchReservedInstancesPaginator) ([]ReservedInstanceResource, error) {
	items, err := collectPaged(ctx, paginator.HasMorePages, func(ctx context.Context) ([]ostypes.ReservedInstance, error) {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describe opensearch reserved instances: %w", err)
		}
		return page.ReservedInstances, nil
	})
	if err != nil {
		return nil, err
	}
	return mapReservedInstances(items, reservedInstanceFromOpenSearch), nil
}

// listSavingsPlans はアカウント全体の購入済み Savings Plans のうち、State が active のものを
// 全ページ取得する。DescribeSavingsPlans には生成済み paginator が無いため、NextToken を辿って
// 全ページを取得する。Savings Plans はリージョンに依存しないため、クライアントは us-east-1
// 固定で作る。
func listSavingsPlans(ctx context.Context, profile string) ([]SavingsPlanResource, error) {
	client, err := newSavingsPlansClient(ctx, profile)
	if err != nil {
		return nil, err
	}
	return collectSavingsPlans(ctx, client)
}

// collectSavingsPlans は生成済みクライアントで購入済み Savings Plans を NextToken が
// 空になるまで取得する。NextToken は nil と空文字のどちらでも停止する。State が active の
// ものだけを返す。
func collectSavingsPlans(ctx context.Context, client savingsPlansListerAPI) ([]SavingsPlanResource, error) {
	resources := make([]SavingsPlanResource, 0)
	var token *string
	for {
		out, err := client.DescribeSavingsPlans(ctx, &savingsplans.DescribeSavingsPlansInput{NextToken: token})
		if err != nil {
			return nil, fmt.Errorf("describe savings plans: %w", err)
		}
		for _, sp := range out.SavingsPlans {
			resource := savingsPlanFromSDK(sp)
			if !isActiveReservationState(resource.State) {
				continue
			}
			resources = append(resources, resource)
		}
		if out.NextToken == nil || *out.NextToken == "" {
			break
		}
		token = out.NextToken
	}
	return resources, nil
}

// reservedInstanceFromEC2 は EC2 の ReservedInstances をリソースへ写す。期限は API が返す
// End をそのまま使う。
func reservedInstanceFromEC2(ri ec2types.ReservedInstances) ReservedInstanceResource {
	return ReservedInstanceResource{
		ID:              ptrStr(ri.ReservedInstancesId),
		InstanceType:    string(ri.InstanceType),
		Count:           ptrInt32(ri.InstanceCount),
		State:           string(ri.State),
		OfferingType:    string(ri.OfferingType),
		Scope:           string(ri.Scope),
		Platform:        string(ri.ProductDescription),
		StartTime:       formatRFC3339(ri.Start),
		EndTime:         formatRFC3339(ri.End),
		DurationSeconds: ptrInt64(ri.Duration),
		FixedPrice:      float64(ptrFloat32(ri.FixedPrice)),
		UsagePrice:      float64(ptrFloat32(ri.UsagePrice)),
		Currency:        string(ri.CurrencyCode),
	}
}

// reservedInstanceFromRDS は RDS の ReservedDBInstance をリソースへ写す。End は返らないため、
// 開始日と予約期間から期限を算出する。
func reservedInstanceFromRDS(ri rdstypes.ReservedDBInstance) ReservedInstanceResource {
	duration := ptrInt32(ri.Duration)
	return ReservedInstanceResource{
		ID:              ptrStr(ri.ReservedDBInstanceId),
		InstanceType:    ptrStr(ri.DBInstanceClass),
		Count:           ptrInt32(ri.DBInstanceCount),
		State:           ptrStr(ri.State),
		OfferingType:    ptrStr(ri.OfferingType),
		Platform:        ptrStr(ri.ProductDescription),
		MultiAZ:         ptrBool(ri.MultiAZ),
		StartTime:       formatRFC3339(ri.StartTime),
		EndTime:         reservedEndTime(ri.StartTime, duration),
		DurationSeconds: int64(duration),
		FixedPrice:      ptrFloat64(ri.FixedPrice),
		UsagePrice:      ptrFloat64(ri.UsagePrice),
		Currency:        ptrStr(ri.CurrencyCode),
	}
}

// reservedInstanceFromElastiCache は ElastiCache の ReservedCacheNode をリソースへ写す。
// End は返らないため、開始日と予約期間から期限を算出する。
func reservedInstanceFromElastiCache(ri cachetypes.ReservedCacheNode) ReservedInstanceResource {
	duration := ptrInt32(ri.Duration)
	return ReservedInstanceResource{
		ID:              ptrStr(ri.ReservedCacheNodeId),
		InstanceType:    ptrStr(ri.CacheNodeType),
		Count:           ptrInt32(ri.CacheNodeCount),
		State:           ptrStr(ri.State),
		OfferingType:    ptrStr(ri.OfferingType),
		Platform:        ptrStr(ri.ProductDescription),
		StartTime:       formatRFC3339(ri.StartTime),
		EndTime:         reservedEndTime(ri.StartTime, duration),
		DurationSeconds: int64(duration),
		FixedPrice:      ptrFloat64(ri.FixedPrice),
		UsagePrice:      ptrFloat64(ri.UsagePrice),
	}
}

// reservedInstanceFromOpenSearch は OpenSearch の ReservedInstance をリソースへ写す。
// End は返らないため、開始日と予約期間から期限を算出する。支払い方式は PaymentOption を使い、
// プラットフォームは返らないため空文字にする。
func reservedInstanceFromOpenSearch(ri ostypes.ReservedInstance) ReservedInstanceResource {
	return ReservedInstanceResource{
		ID:              ptrStr(ri.ReservedInstanceId),
		InstanceType:    string(ri.InstanceType),
		Count:           ri.InstanceCount,
		State:           ptrStr(ri.State),
		OfferingType:    string(ri.PaymentOption),
		StartTime:       formatRFC3339(ri.StartTime),
		EndTime:         reservedEndTime(ri.StartTime, ri.Duration),
		DurationSeconds: int64(ri.Duration),
		FixedPrice:      ptrFloat64(ri.FixedPrice),
		UsagePrice:      ptrFloat64(ri.UsagePrice),
		Currency:        ptrStr(ri.CurrencyCode),
	}
}

// savingsPlanFromSDK は Savings Plans API の SavingsPlan をリソースへ写す。金額は文字列で
// 返るため costAmount で float64 にする。
func savingsPlanFromSDK(sp sptypes.SavingsPlan) SavingsPlanResource {
	return SavingsPlanResource{
		ID:                ptrStr(sp.SavingsPlanId),
		ARN:               ptrStr(sp.SavingsPlanArn),
		Type:              string(sp.SavingsPlanType),
		State:             string(sp.State),
		Commitment:        costAmount(sp.Commitment),
		Currency:          string(sp.Currency),
		PaymentOption:     string(sp.PaymentOption),
		TermSeconds:       sp.TermDurationInSeconds,
		StartTime:         ptrStr(sp.Start),
		EndTime:           ptrStr(sp.End),
		Region:            ptrStr(sp.Region),
		EC2InstanceFamily: ptrStr(sp.Ec2InstanceFamily),
		UpfrontPayment:    costAmount(sp.UpfrontPaymentAmount),
		RecurringPayment:  costAmount(sp.RecurringPaymentAmount),
		Description:       ptrStr(sp.Description),
	}
}

// reservedEndTime は開始日と予約期間から期限を RFC3339 で返す。開始日が nil またはゼロ、
// 期間が 0 以下のときは空文字を返す。
func reservedEndTime(start *time.Time, durationSeconds int32) string {
	if start == nil || start.IsZero() || durationSeconds <= 0 {
		return ""
	}
	return start.Add(time.Duration(durationSeconds) * time.Second).Format(time.RFC3339)
}

// formatRFC3339 は *time.Time を RFC3339 の文字列にする。nil は空文字を返す。
func formatRFC3339(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

// ptrFloat32 は *float32 を float32 にする。nil は 0 を返す。
func ptrFloat32(f *float32) float32 {
	if f == nil {
		return 0
	}
	return *f
}

// ptrFloat64 は *float64 を float64 にする。nil は 0 を返す。
func ptrFloat64(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}
