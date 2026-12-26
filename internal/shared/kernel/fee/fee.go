// Package fee 是平台抽成计算的唯一真相：费率取值域、四舍五入口径、计提基数折算规则。
//
// 两处消费方必须走同一批函数，不得各算一遍（docs/API契约与接口清单.md §2.7.5）：
//   - settlement 计提：写 caregiver_earnings / ledger_entries 的 platform_fee_cents；
//   - order 接单端收益展示：GET /api/v1/caregiver/earnings 的 platformFeeCents 试算。
//
// 费率数值本身来自库内单活行 platform_fee_settings（migrations/000017），由调用方各自的 FeeSource
// 端口读取；本包只做纯计算，不触库、不读配置，因此可被任意模块 import（AGENTS.md §3.1 依赖方向）。
// 金额一律整数「分」（AGENTS.md §6）。
package fee

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	// BpsBase 是基点分母：10000 bps = 100%。
	BpsBase = 10000
	// MinBps / MaxBps 是费率的合法闭区间，与 chk_platform_fee_bps（000017）同字面：
	// 100% 抽成没有业务意义，负值只会把账算反。
	MinBps = 0
	MaxBps = BpsBase - 1
	// DefaultBps 是仓内兜底费率（20%），与 config.yaml 的 settlement.platformFeeBps 缺省值同字面。
	// 它只在「库里还没有活行且 config 也没给值」时生效，不是运行期权威。
	DefaultBps = 2000
)

// ValidBps 报告 bps 是否落在可持久化区间内（0~9999）。
func ValidBps(bps int) bool {
	return bps >= MinBps && bps <= MaxBps
}

// Cents 返回平台抽成（分）= base × bps / 10000，四舍五入到分。
// 实现自 settlement 模块的 FeeCents 原样迁入（同一算式、同一舍入常数），以保证双端逐分一致。
// base ≤ 0 或 bps ≤ 0 时为 0：代收代付行（TRANSPORT/MEAL）与零费率订单都不产生抽成。
func Cents(baseCents int64, bps int) int64 {
	if baseCents <= 0 || bps <= 0 {
		return 0
	}
	return (baseCents*int64(bps) + BpsBase/2) / BpsBase
}

// AccrualBaseCents 把订单金额折算成计提基数（后台结算与接单端共用，docs/数据库设计.md §3.8.5）：
// 服务行合计（代收代付行已由 SQL 排除）先按实收/应付比例折算，再扣除已退款部分，负值归零。
// totalCents ≤ 0 视为「无应付依据」，直接沿用 serviceCents（历史脏数据不让整条计提失败）。
func AccrualBaseCents(serviceCents, totalCents, paidCents, refundedCents int64) int64 {
	gross := serviceCents
	if totalCents > 0 && paidCents < totalCents {
		gross = gross * paidCents / totalCents
	}
	if refundedCents > 0 && totalCents > 0 {
		gross = gross * (totalCents - refundedCents) / totalCents
	}
	if gross < 0 {
		gross = 0
	}
	return gross
}

// PercentLabel 把基点渲染成百分比文本（整数运算，不引入浮点）：2000→"20"、1250→"12.5"、1→"0.01"、0→"0"。
// 两端（运营工作台 / 接单端）都用它，避免出现第二份「除以 100」的格式化口径。
func PercentLabel(bps int) string {
	if bps < 0 {
		bps = 0
	}
	out := strconv.Itoa(bps / 100)
	if frac := bps % 100; frac != 0 {
		out = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%s.%02d", out, frac), "0"), ".")
	}
	return out
}
