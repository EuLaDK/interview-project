package workspace

import "testing"

func TestBudgetThresholds(test *testing.T) {
	// 多个小额请求先合计，再按微元判断临界值。预警线为 1 元的 80%。
	for _, example := range []struct {
		cost      int64
		state     string
		remaining int64
	}{
		{799999, "NORMAL", 200001}, {800000, "WARNING", 200000},
		{999999, "WARNING", 1}, {1000000, "EXHAUSTED", 0}, {1000001, "EXHAUSTED", 0},
	} {
		budget := monthlyBudget{Version: 1, LimitCents: 100, WarnPercent: 80}
		budget.calculate([]usageRow{{CostMicros: 1}, {CostMicros: example.cost - 1}})
		if budget.State != example.state || budget.RemainingMicros != example.remaining {
			test.Fatalf("费用 %d 的预算状态不正确 %+v", example.cost, budget)
		}
	}
}
