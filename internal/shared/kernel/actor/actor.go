package actor

type Type string

const (
	TypeStaff     Type = "STAFF"
	TypeCustomer  Type = "CUSTOMER"
	TypeCaregiver Type = "CAREGIVER"
	TypeSystem    Type = "SYSTEM"
)

// SystemCode is written to system_actors.code and used as actor_id for SYSTEM operations.
type SystemCode string

const (
	SysInit    SystemCode = "sys.init"    // 系统初始化
	SysReview  SystemCode = "sys.review"  // 系统审核
	SysVerify  SystemCode = "sys.verify"  // 系统验证
	SysNotify  SystemCode = "sys.notify"  // 系统通知
	SysTimeout SystemCode = "sys.timeout" // 系统超时
	SysExpire  SystemCode = "sys.expire"  // 系统到期
	SysSettle  SystemCode = "sys.settle"  // 系统结算
	SysPay     SystemCode = "sys.pay"     // 系统支付
)

type SystemActorSeed struct {
	Code        SystemCode
	Name        string
	Description string
}

// SystemActorSeeds is the authoritative seed list written idempotently by cmd/bootstrap.
var SystemActorSeeds = []SystemActorSeed{
	{SysInit, "系统初始化", "初始化系统身份与首个超管，写初始化审计"},
	{SysReview, "系统审核", "按明确规则的自动审核（低风险资料完整性、重复校验等）"},
	{SysVerify, "系统验证", "资质/保险有效期、500m 围栏、合同/同意版本、电子签结果等自动核验"},
	{SysNotify, "系统通知", "订阅消息/短信/站内通知发送记录"},
	{SysTimeout, "系统超时", "90 秒邀约过期、5 分钟未响应告警、15 分钟改派/释放、24 小时自动确认、支付超时关单"},
	{SysExpire, "系统到期", "证照/保险/合作方许可到期自动停派、暂停、下架"},
	{SysSettle, "系统结算", "T+7 可结算入账、周结算批次生成"},
	{SysPay, "系统支付", "微信支付/退款回调验签后的入账与订单状态变更"},
}

var systemNames = func() map[SystemCode]string {
	m := make(map[SystemCode]string, len(SystemActorSeeds))
	for _, s := range SystemActorSeeds {
		m[s.Code] = s.Name
	}
	return m
}()

// SystemName returns the Chinese display name of a system job code.
func SystemName(code SystemCode) string {
	if n, ok := systemNames[code]; ok {
		return n
	}
	return "系统"
}

type Actor struct {
	Type     Type   // STAFF / CUSTOMER / CAREGIVER / SYSTEM
	ID       string // 认证主体账号 ULID；SYSTEM 为 system_actors.code
	Name     string // 展示名快照
	RoleCode string // STAFF 为 Casbin 角色 code（不含 role: 前缀）
	CountyID string
	Channel  string // web / ops / mini / app / caregiver；SYSTEM 为 bootstrap / worker / internal
}

// System builds the internal SYSTEM actor. Never use it for HTTP handlers.
func System(code SystemCode) Actor {
	return Actor{
		Type:    TypeSystem,
		ID:      string(code),
		Name:    SystemName(code),
		Channel: "internal",
	}
}
