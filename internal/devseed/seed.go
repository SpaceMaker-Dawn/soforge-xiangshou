// Package devseed inserts deterministic demo data for local development and staging.
// It must never run in production (cmd/seed enforces the environment guard).
package devseed

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var cst = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}()

// sid maps a short tag to a deterministic 26-char ULID-shaped identifier (Crockford-safe characters).
func sid(tag string) string {
	replacer := strings.NewReplacer("I", "1", "L", "1", "O", "0", "U", "V")
	base := "01SEED" + replacer.Replace(strings.ToUpper(tag))
	for len(base) < 26 {
		base += "0"
	}
	return base[:26]
}

func fakePhoneHash(tag string) string {
	sum := sha256.Sum256([]byte("guard-care-seed:" + tag))
	return hex.EncodeToString(sum[:])
}

// phoneHashOf mirrors iam/infrastructure Security.PhoneHash exactly (HMAC-SHA256 over the
// normalized phone, keyed with sha256("guard-care:phone-hash:"+GC_JWT_SECRET)): it MUST stay in
// sync with the production derivation or seeded caregivers cannot log in. devseed 只在 dev/staging。
func phoneHashOf(jwtSecret, phone string) string {
	key := sha256.Sum256([]byte("guard-care:phone-hash:" + jwtSecret))
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte(strings.TrimSpace(phone)))
	return hex.EncodeToString(mac.Sum(nil))
}

type skuSeed struct {
	code             string
	category         string
	name             string
	description      string
	unit             string
	requiresCareAide bool
	priceCents       int64
	included         []string
	excluded         []string
}

var demoSkus = []skuSeed{
	{
		code: "ESCORT_HALF", category: "ESCORT", name: "陪诊（半天）", unit: "次",
		description: "4 小时内院内陪同就诊、排队取号协助与就诊过程记录", priceCents: 12800,
		included: []string{"院内陪同就诊", "排队取号协助", "就诊过程记录"}, excluded: []string{"挂号费", "药费", "检查费"},
	},
	{
		code: "ESCORT_FULL", category: "ESCORT", name: "陪诊（全天）", unit: "次",
		description: "8 小时内院内陪同就诊与检查引导", priceCents: 22800,
		included: []string{"院内陪同就诊", "检查引导", "取药协助"}, excluded: []string{"挂号费", "药费", "检查费"},
	},
	{
		code: "INPATIENT_DAY", category: "INPATIENT_CARE", name: "住院陪护（日间 12 小时）", unit: "日",
		description: "日间住院生活照护与交接记录（不含医疗护理操作）", priceCents: 26000, requiresCareAide: true,
		included: []string{"生活照护", "进食协助", "翻身拍背协助", "交接单记录"}, excluded: []string{"医疗护理操作", "药品", "住院费用"},
	},
	{
		code: "TRANSPORT_PICKUP", category: "TRANSPORT", name: "合规接送代办", unit: "次",
		description: "由持证合作方车辆完成院前院后合规接送", priceCents: 4800,
		included: []string{"合作方合规车辆", "院内至住所单程接送"}, excluded: []string{"急救转运", "过路费"},
	},
	{
		code: "MEAL_ORDER", category: "MEAL", name: "餐点代办", unit: "次",
		description: "按约定口味与禁忌代订餐点并送达", priceCents: 1500,
		included: []string{"餐点代订", "送达床边"}, excluded: []string{"餐费"},
	},
}

func skuByCode(code string) skuSeed {
	for _, s := range demoSkus {
		if s.code == code {
			return s
		}
	}
	return skuSeed{code: code, category: "ESCORT", name: code, unit: "次"}
}

type logSpec struct {
	from, to     string
	operatorType string
	operatorID   string
	operatorName string
	channel      string
	reason       string
	at           int64
}

type assignSpec struct {
	caregiverIndex int // 0 张守兰, 1 李桂芳, 2 王秀英
	status         string
	offeredAt      int64
	expiresAt      int64
	acceptedAt     int64
}

type orderSpec struct {
	id             string
	customerKey    string
	patientKey     string
	skuCode        string
	status         string
	paymentStatus  string
	totalCents     int64
	paidCents      int64
	refundedCents  int64
	scheduledStart int64
	scheduledEnd   int64
	actualCheckin  int64
	actualCheckout int64
	createdAt      int64
	updatedAt      int64
	logs           []logSpec
	assignment     *assignSpec
	hasAssignment  bool
}

type Summary struct {
	Inserted int
	Skipped  bool
}

type seeder struct {
	db      *gorm.DB
	now     int64
	inserts int
	// jwtSecret 与 GC_JWT_SECRET 同值：caregiver_accounts.phone_hash 的 HMAC 派生需要它，
	// 否则 seeded 陪护员无法登录（phoneHashOf 与 iam Security.PhoneHash 必须同 key）。
	jwtSecret string
	// staff operator (built-in super admin created by cmd/bootstrap)
	staffID, staffName, staffRole string
}

func (s *seeder) insert(table string, row map[string]any) error {
	res := s.db.WithContext(context.Background()).Table(table).Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	if res.Error != nil {
		return fmt.Errorf("insert %s: %w", table, res.Error)
	}
	s.inserts += int(res.RowsAffected)
	return nil
}

func (s *seeder) json(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// Run inserts demo counties, catalog, caregivers, customers/patients and orders.
// It is idempotent: every row uses a deterministic ID and ON CONFLICT DO NOTHING.
func Run(ctx context.Context, db *gorm.DB, jwtSecret string) (*Summary, error) {
	var adminRows []struct {
		ID   string `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if err := db.WithContext(ctx).
		Raw("SELECT id, name FROM staff_users WHERE is_builtin = TRUE AND deleted_at = 0 ORDER BY created_at ASC LIMIT 1").
		Scan(&adminRows).Error; err != nil {
		return nil, err
	}
	if len(adminRows) == 0 {
		return nil, errors.New("seed: built-in super admin not found; run cmd/bootstrap first")
	}
	// Backfill a demo email for the built-in super admin (databases created before 000004).
	if err := db.WithContext(ctx).Table("staff_users").
		Where("id = ? AND email = ''", adminRows[0].ID).
		Updates(map[string]any{"email": "admin@example.com", "updated_at": time.Now().UnixMilli()}).Error; err != nil {
		return nil, fmt.Errorf("seed: backfill admin email: %w", err)
	}
	s := &seeder{
		db: db, now: time.Now().UnixMilli(), jwtSecret: jwtSecret,
		staffID: adminRows[0].ID, staffName: adminRows[0].Name, staffRole: "platform_admin",
	}

	countyID := sid("county")
	if err := s.insert("counties", map[string]any{
		"id": countyID, "code": "QINGHE", "name": "青禾县", "province": "示例省", "city": "示例市",
		"status": "ACTIVE", "created_at": s.now - days(30), "updated_at": s.now - days(30), "deleted_at": 0,
	}); err != nil {
		return nil, err
	}

	if err := s.seedCatalog(); err != nil {
		return nil, err
	}
	caregivers, accounts, err := s.seedCaregivers(countyID)
	if err != nil {
		return nil, err
	}
	customers, patients, err := s.seedCustomers(countyID)
	if err != nil {
		return nil, err
	}
	if err := s.seedOrders(caregivers, accounts, customers, patients); err != nil {
		return nil, err
	}
	return &Summary{Inserted: s.inserts}, nil
}

func days(n int) int64 { return int64(n) * 24 * 3600 * 1000 }

func (s *seeder) dayStart(offsetDays int) int64 {
	t := time.UnixMilli(s.now).In(cst)
	return time.Date(t.Year(), t.Month(), t.Day()+offsetDays, 0, 0, 0, 0, cst).UnixMilli()
}

func (s *seeder) seedCatalog() error {
	priceBookID := sid("pricebook1")
	if err := s.insert("price_books", map[string]any{
		"id": priceBookID, "county_id": sid("county"), "version": "v1", "status": "PUBLISHED",
		"effective_from": s.now - days(7), "published_at": s.now - days(7),
		"created_at": s.now - days(7), "updated_at": s.now - days(7), "deleted_at": 0,
	}); err != nil {
		return err
	}
	for _, sku := range demoSkus {
		if err := s.insert("service_skus", map[string]any{
			"id": sid("sku-" + sku.code), "code": sku.code, "category": sku.category, "name": sku.name,
			"description": sku.description, "unit": sku.unit,
			"task_template":      s.json([]string{"确认患者身份", "核对服务内容", "服务过程留痕", "提交交接单"}),
			"requires_care_aide": sku.requiresCareAide, "status": "ACTIVE",
			"created_at": s.now - days(30), "updated_at": s.now - days(30), "deleted_at": 0,
		}); err != nil {
			return err
		}
		if err := s.insert("price_book_items", map[string]any{
			"id": sid("pbi-" + sku.code), "price_book_id": priceBookID, "sku_code": sku.code,
			"price_cents": sku.priceCents, "included": s.json(sku.included), "excluded": s.json(sku.excluded),
			"created_at": s.now - days(7), "updated_at": s.now - days(7), "deleted_at": 0,
		}); err != nil {
			return err
		}
	}
	return nil
}

type caregiverSeed struct {
	key, id, name, status string
	phone                 string
	rating, completed     int64
	creds                 map[string]int64 // type -> expires offset from now (ms)
	accountID             string
	hasAccount            bool
}

func (s *seeder) caregiverSeeds() []caregiverSeed {
	valid := map[string]int64{
		"HEALTH_CERT": s.now + days(90), "TRAINING_PASS": s.now + days(365),
		"CARE_AIDE_LEVEL": s.now + days(180), "INSURANCE": s.now + days(60),
	}
	liExpired := map[string]int64{
		"HEALTH_CERT":   s.now - days(1), // expired yesterday -> becomes ineligible for dispatch demo
		"TRAINING_PASS": s.now + days(200), "INSURANCE": s.now + days(45),
	}
	zhaoExpired := map[string]int64{
		"HEALTH_CERT": s.now - days(20), "TRAINING_PASS": s.now + days(100), "INSURANCE": s.now + days(10),
	}
	return []caregiverSeed{
		// phone：dev 可登录手机号（T4 补测 / Android 远程联调），phone_hash 与 iam Security.PhoneHash 同
		// HMAC 派生（key = sha256("guard-care:phone-hash:"+GC_JWT_SECRET)），password = Guard1234（bcrypt）。
		// 凭证与 GC_JWT_SECRET 绑定，换 secret 需重种（详见 docs/数据库设计.md §3.5）。
		{key: "zhang", id: sid("cg-zhang"), name: "张守兰", status: "ACTIVE", phone: "13800000001", rating: 48, completed: 12, creds: valid, accountID: sid("cga-zhang"), hasAccount: true},
		{key: "li", id: sid("cg-li"), name: "李桂芳", status: "ACTIVE", phone: "13800000002", rating: 46, completed: 8, creds: liExpired, hasAccount: true, accountID: sid("cga-li")},
		{key: "wang", id: sid("cg-wang"), name: "王秀英", status: "ACTIVE", phone: "13800000003", rating: 49, completed: 15, creds: valid, accountID: sid("cga-wang"), hasAccount: true},
		{key: "zhao", id: sid("cg-zhao"), name: "赵敏", status: "SUSPENDED", phone: "13800000004", rating: 40, completed: 3, creds: zhaoExpired},
	}
}

func (s *seeder) seedCaregivers(countyID string) ([]caregiverSeed, []string, error) {
	list := s.caregiverSeeds()
	accounts := make([]string, len(list))
	for i, cg := range list {
		accounts[i] = cg.id // logical index -> caregiver id; account ids resolved in seedOrders from list
		if err := s.insert("caregivers", map[string]any{
			"id": cg.id, "name": cg.name, "phone_enc": "", "phone_hash": fakePhoneHash(cg.id),
			"county_id": countyID, "status": cg.status, "rating": cg.rating, "completed_orders": cg.completed,
			"created_at": s.now - days(20), "updated_at": s.now - days(2), "deleted_at": 0,
		}); err != nil {
			return nil, nil, err
		}
		for _, credType := range []string{"HEALTH_CERT", "TRAINING_PASS", "CARE_AIDE_LEVEL", "INSURANCE"} {
			expiresAt, ok := cg.creds[credType]
			if !ok {
				continue
			}
			verified := true
			if err := s.insert("caregiver_credentials", map[string]any{
				"id": sid("cred-" + cg.key + "-" + credType), "caregiver_id": cg.id, "type": credType,
				"number_enc": "", "issuer": "示例发证机构", "level": "", "verified": verified,
				"verified_at": s.now - days(18), "verified_by": nil, "expires_at": expiresAt,
				"created_at": s.now - days(20), "updated_at": s.now - days(2), "deleted_at": 0,
			}); err != nil {
				return nil, nil, err
			}
		}
		if cg.hasAccount {
			accounts[i] = cg.accountID
			pwd, err := bcrypt.GenerateFromPassword([]byte("Guard1234"), bcrypt.DefaultCost)
			if err != nil {
				return nil, nil, fmt.Errorf("seed: hash caregiver password: %w", err)
			}
			// upsert 而非 insert-on-conflict-do-nothing：手机号哈希绑定 GC_JWT_SECRET，
			// 换 secret 重种时必须覆盖旧行，否则演示陪护员永远无法登录（T4 补测实踩）。
			if err := s.db.WithContext(context.Background()).Exec(`INSERT INTO caregiver_accounts
				 (id, caregiver_id, phone_hash, phone_enc, password_hash, status, activated_at, last_login_at, created_at, updated_at, deleted_at)
				 VALUES (?, ?, ?, '', ?, 'ACTIVE', ?, ?, ?, ?, 0)
				 ON CONFLICT (id) DO UPDATE SET
					 phone_hash = EXCLUDED.phone_hash,
					 password_hash = EXCLUDED.password_hash,
					 status = 'ACTIVE',
					 updated_at = EXCLUDED.updated_at`,
				cg.accountID, cg.id, phoneHashOf(s.jwtSecret, cg.phone), string(pwd),
				s.now-days(15), s.now-hours(1), s.now-days(18), s.now-hours(1)).Error; err != nil {
				return nil, nil, err
			}
		} else {
			accounts[i] = ""
		}
	}
	return list, accounts, nil
}

func hours(n int) int64   { return int64(n) * 3600 * 1000 }
func minutes(n int) int64 { return int64(n) * 60 * 1000 }

type customerSeed struct {
	customerID, userID, name, phoneHash, email, password string
}

type patientSeed struct {
	patientID, customerID, name, gender, riskLevel string
	birthYear                                      int
}

func maskName(name string) string {
	rs := []rune(name)
	if len(rs) == 0 {
		return "**"
	}
	return string(rs[:1]) + "**"
}

func (s *seeder) seedCustomers(countyID string) (map[string]customerSeed, map[string]patientSeed, error) {
	customers := map[string]customerSeed{
		"chen": {customerID: sid("cust-chen"), userID: sid("user-chen"), name: "陈晓梅", phoneHash: fakePhoneHash("cust-chen"), email: "chen.xiaoyan@example.com", password: "Guard1234"},
		"zhou": {customerID: sid("cust-zhou"), userID: sid("user-zhou"), name: "周建国", phoneHash: fakePhoneHash("cust-zhou"), email: "zhou.jianguo@example.com", password: "Guard1234"},
	}
	// users table backs CUSTOMER actor_id; email + bcrypt password enable /api/v1/app/auth/email/login in dev.
	for _, c := range customers {
		hash, err := bcrypt.GenerateFromPassword([]byte(c.password), bcrypt.DefaultCost)
		if err != nil {
			return nil, nil, fmt.Errorf("seed: hash customer password: %w", err)
		}
		if err := s.insert("users", map[string]any{
			"id": c.userID, "phone_hash": fakePhoneHash(c.userID), "phone_enc": "",
			"wechat_openid": "", "wechat_unionid": "", "status": "ACTIVE",
			"email": c.email, "password_hash": string(hash),
			"failed_attempts": 0, "locked_until": 0, "last_login_at": 0,
			"created_at": s.now - days(25), "updated_at": s.now - days(25), "deleted_at": 0,
		}); err != nil {
			return nil, nil, err
		}
		// Existing databases seeded before 000003: fill demo email credentials once.
		if err := s.db.WithContext(context.Background()).Table("users").
			Where("id = ? AND email = ''", c.userID).
			Updates(map[string]any{"email": c.email, "password_hash": string(hash), "updated_at": s.now}).Error; err != nil {
			return nil, nil, fmt.Errorf("seed: update customer email: %w", err)
		}
		if err := s.insert("customers", map[string]any{
			"id": c.customerID, "user_id": c.userID, "name": c.name, "phone_enc": "", "phone_hash": c.phoneHash,
			"county_id": countyID, "created_at": s.now - days(25), "updated_at": s.now - days(25), "deleted_at": 0,
		}); err != nil {
			return nil, nil, err
		}
	}
	patients := map[string]patientSeed{
		"li":   {patientID: sid("pat-li"), customerID: customers["chen"].customerID, name: "李秀兰", gender: "F", riskLevel: "NORMAL", birthYear: 1942},
		"zhou": {patientID: sid("pat-zhou"), customerID: customers["zhou"].customerID, name: "周德明", gender: "M", riskLevel: "HIGH", birthYear: 1938},
	}
	for _, p := range patients {
		if err := s.insert("patients", map[string]any{
			"id": p.patientID, "customer_id": p.customerID, "name": p.name, "gender": p.gender,
			"birth_year": p.birthYear, "county_id": countyID, "default_hospital_id": "", "risk_level": p.riskLevel,
			"created_at": s.now - days(25), "updated_at": s.now - days(25), "deleted_at": 0,
		}); err != nil {
			return nil, nil, err
		}
	}
	return customers, patients, nil
}

func (s *seeder) seedOrders(caregivers []caregiverSeed, accounts []string, customers map[string]customerSeed, patients map[string]patientSeed) error {
	chen, zhou := customers["chen"], customers["zhou"]
	d := func(offset int, hour, minute int) int64 {
		return s.dayStart(offset) + int64(hour)*3600*1000 + int64(minute)*60*1000
	}
	adminLog := func(from, to, reason string, at int64) logSpec {
		return logSpec{from: from, to: to, operatorType: "STAFF", operatorID: s.staffID, operatorName: s.staffName, channel: "admin", reason: reason, at: at}
	}
	sysLog := func(sysCode, sysName, from, to, reason string, at int64) logSpec {
		return logSpec{from: from, to: to, operatorType: "SYSTEM", operatorID: sysCode, operatorName: sysName, channel: "internal", reason: reason, at: at}
	}
	custLog := func(c customerSeed, from, to, reason string, at int64) logSpec {
		return logSpec{from: from, to: to, operatorType: "CUSTOMER", operatorID: c.userID, operatorName: maskName(c.name), channel: "mini", reason: reason, at: at}
	}
	cgLog := func(idx int, from, to, reason string, at int64) logSpec {
		return logSpec{from: from, to: to, operatorType: "CAREGIVER", operatorID: accounts[idx], operatorName: maskName(caregivers[idx].name), channel: "caregiver", reason: reason, at: at}
	}
	baseLogs := func(c customerSeed, createdAt int64) []logSpec {
		return []logSpec{
			custLog(c, "DRAFT", "PENDING_PAY", "提交订单", createdAt+minutes(1)),
			sysLog("sys.pay", "系统支付", "PENDING_PAY", "PAID", "支付回调验签成功入账", createdAt+minutes(2)),
			sysLog("sys.pay", "系统支付", "PAID", "DISPATCHING", "支付成功，进入派单队列", createdAt+minutes(3)),
		}
	}

	orders := []orderSpec{
		{
			id: sid("order-01"), customerKey: "chen", patientKey: "li", skuCode: "ESCORT_HALF",
			status: "PAID", paymentStatus: "PAID", totalCents: 12800, paidCents: 12800,
			scheduledStart: d(1, 9, 0), scheduledEnd: d(1, 13, 0),
			createdAt: s.now - minutes(2), updatedAt: s.now - minutes(1),
			logs: []logSpec{
				custLog(chen, "DRAFT", "PENDING_PAY", "提交订单", s.now-minutes(2)+1000),
				sysLog("sys.pay", "系统支付", "PENDING_PAY", "PAID", "支付回调验签成功入账", s.now-minutes(1)),
			},
		},
		{
			id: sid("order-02"), customerKey: "zhou", patientKey: "zhou", skuCode: "INPATIENT_DAY",
			status: "DISPATCHING", paymentStatus: "PAID", totalCents: 26000, paidCents: 26000,
			scheduledStart: d(2, 8, 0), scheduledEnd: d(2, 20, 0),
			createdAt: s.now - minutes(8), updatedAt: s.now - minutes(5),
			logs: baseLogs(zhou, s.now-minutes(8)),
		},
		{
			id: sid("order-03"), customerKey: "chen", patientKey: "li", skuCode: "ESCORT_FULL",
			status: "DISPATCHING", paymentStatus: "PAID", totalCents: 22800, paidCents: 22800,
			scheduledStart: d(3, 8, 0), scheduledEnd: d(3, 16, 0),
			createdAt: s.now - minutes(16), updatedAt: s.now - minutes(13),
			logs: baseLogs(chen, s.now-minutes(16)),
		},
		{
			id: sid("order-04"), customerKey: "zhou", patientKey: "zhou", skuCode: "ESCORT_HALF",
			status: "ASSIGNED", paymentStatus: "PAID", totalCents: 12800, paidCents: 12800,
			scheduledStart: d(1, 14, 0), scheduledEnd: d(1, 18, 0),
			createdAt: s.now - minutes(30), updatedAt: s.now - minutes(10),
			logs: append(baseLogs(zhou, s.now-minutes(30)),
				adminLog("DISPATCHING", "ASSIGNED", "人工指派：张守兰（健康证/培训/保险/护理员证有效）", s.now-minutes(10))),
			hasAssignment: true,
			assignment:    &assignSpec{caregiverIndex: 0, status: "OFFERED", offeredAt: s.now - minutes(10), expiresAt: s.now + minutes(1)},
		},
		{
			id: sid("order-05"), customerKey: "zhou", patientKey: "zhou", skuCode: "INPATIENT_DAY",
			status: "ACCEPTED", paymentStatus: "PAID", totalCents: 26000, paidCents: 26000,
			scheduledStart: d(1, 8, 0), scheduledEnd: d(1, 20, 0),
			createdAt: s.now - minutes(45), updatedAt: s.now - minutes(35),
			logs: append(baseLogs(zhou, s.now-minutes(45)),
				adminLog("DISPATCHING", "ASSIGNED", "人工指派：王秀英（健康证/培训/保险/护理员证有效）", s.now-minutes(42)),
				cgLog(2, "ASSIGNED", "ACCEPTED", "陪护员确认接单", s.now-minutes(40))),
			hasAssignment: true,
			assignment:    &assignSpec{caregiverIndex: 2, status: "ACCEPTED", offeredAt: s.now - minutes(42), expiresAt: s.now - minutes(40), acceptedAt: s.now - minutes(40)},
		},
		{
			id: sid("order-06"), customerKey: "chen", patientKey: "li", skuCode: "ESCORT_HALF",
			status: "IN_SERVICE", paymentStatus: "PAID", totalCents: 12800, paidCents: 12800,
			scheduledStart: s.now - hours(1), scheduledEnd: s.now + hours(3), actualCheckin: s.now - minutes(55),
			createdAt: s.now - days(1) - hours(2), updatedAt: s.now - minutes(55),
			logs: append(baseLogs(chen, s.now-days(1)-hours(2)),
				adminLog("DISPATCHING", "ASSIGNED", "人工指派：张守兰", s.now-days(1)-hours(1)),
				cgLog(0, "ASSIGNED", "ACCEPTED", "陪护员确认接单", s.now-days(1)-hours(1)+minutes(2)),
				cgLog(0, "ACCEPTED", "EN_ROUTE", "已出发前往医院", s.now-days(1)-hours(1)+minutes(10)),
				cgLog(0, "EN_ROUTE", "IN_SERVICE", "到达签到成功，距服务地点 38m（围栏 500m 内）", s.now-minutes(55))),
			hasAssignment: true,
			assignment:    &assignSpec{caregiverIndex: 0, status: "ACCEPTED", offeredAt: s.now - days(1) - hours(1), expiresAt: s.now - days(1) - hours(1) + minutes(2), acceptedAt: s.now - days(1) - hours(1) + minutes(2)},
		},
		{
			id: sid("order-07"), customerKey: "zhou", patientKey: "zhou", skuCode: "INPATIENT_DAY",
			status: "PENDING_CONFIRM", paymentStatus: "PAID", totalCents: 26000, paidCents: 26000,
			scheduledStart: s.now - hours(8), scheduledEnd: s.now + hours(4), actualCheckin: s.now - hours(8) + minutes(5), actualCheckout: s.now - minutes(10),
			createdAt: s.now - days(2), updatedAt: s.now - minutes(10),
			logs: append(baseLogs(zhou, s.now-days(2)),
				adminLog("DISPATCHING", "ASSIGNED", "人工指派：王秀英", s.now-days(2)+minutes(10)),
				cgLog(2, "ASSIGNED", "ACCEPTED", "陪护员确认接单", s.now-days(2)+minutes(12)),
				cgLog(2, "ACCEPTED", "EN_ROUTE", "已出发前往医院", s.now-days(2)+minutes(20)),
				cgLog(2, "EN_ROUTE", "IN_SERVICE", "到达签到成功，距服务地点 22m（围栏 500m 内）", s.now-hours(8)+minutes(5)),
				cgLog(2, "IN_SERVICE", "PENDING_CONFIRM", "服务完成并提交交接单，等待家属确认", s.now-minutes(10))),
			hasAssignment: true,
			assignment:    &assignSpec{caregiverIndex: 2, status: "ACCEPTED", offeredAt: s.now - days(2) + minutes(10), expiresAt: s.now - days(2) + minutes(12), acceptedAt: s.now - days(2) + minutes(12)},
		},
		{
			id: sid("order-08"), customerKey: "chen", patientKey: "li", skuCode: "ESCORT_HALF",
			status: "COMPLETED", paymentStatus: "PAID", totalCents: 12800, paidCents: 12800,
			scheduledStart: s.now - days(2) - hours(4), scheduledEnd: s.now - days(2), actualCheckin: s.now - days(2) - hours(4) + minutes(6), actualCheckout: s.now - days(2) - minutes(5),
			createdAt: s.now - days(3), updatedAt: s.now - days(1),
			logs: append(baseLogs(chen, s.now-days(3)),
				adminLog("DISPATCHING", "ASSIGNED", "人工指派：张守兰", s.now-days(3)+minutes(8)),
				cgLog(0, "ASSIGNED", "ACCEPTED", "陪护员确认接单", s.now-days(3)+minutes(10)),
				cgLog(0, "ACCEPTED", "EN_ROUTE", "已出发前往医院", s.now-days(3)+minutes(20)),
				cgLog(0, "EN_ROUTE", "IN_SERVICE", "到达签到成功，距服务地点 35m（围栏 500m 内）", s.now-days(2)-hours(4)+minutes(6)),
				cgLog(0, "IN_SERVICE", "PENDING_CONFIRM", "服务完成并提交交接单，等待家属确认", s.now-days(2)-minutes(5)),
				sysLog("sys.timeout", "系统超时", "PENDING_CONFIRM", "COMPLETED", "家属 24 小时未确认，系统自动确认完成", s.now-days(1)-minutes(5))),
			hasAssignment: true,
			assignment:    &assignSpec{caregiverIndex: 0, status: "ACCEPTED", offeredAt: s.now - days(3) + minutes(8), expiresAt: s.now - days(3) + minutes(10), acceptedAt: s.now - days(3) + minutes(10)},
		},
		{
			id: sid("order-09"), customerKey: "chen", patientKey: "li", skuCode: "ESCORT_HALF",
			status: "CANCELLED", paymentStatus: "UNPAID", totalCents: 12800, paidCents: 0,
			scheduledStart: d(2, 9, 0), scheduledEnd: d(2, 13, 0),
			createdAt: s.now - hours(5), updatedAt: s.now - hours(4),
			logs: []logSpec{
				custLog(chen, "DRAFT", "PENDING_PAY", "提交订单", s.now-hours(5)+minutes(1)),
				custLog(chen, "PENDING_PAY", "CANCELLED", "行程变更，取消订单（未支付无退款）", s.now-hours(4)),
			},
		},
		{
			id: sid("order-10"), customerKey: "chen", patientKey: "li", skuCode: "MEAL_ORDER",
			status: "PENDING_PAY", paymentStatus: "UNPAID", totalCents: 1500, paidCents: 0,
			scheduledStart: d(1, 12, 0), scheduledEnd: d(1, 12, 30),
			createdAt: s.now - minutes(10), updatedAt: s.now - minutes(10),
			logs: []logSpec{
				custLog(chen, "DRAFT", "PENDING_PAY", "提交订单", s.now-minutes(10)),
			},
		},
	}

	datePart := time.UnixMilli(s.now).In(cst).Format("060102")
	for i, o := range orders {
		cust := customers[o.customerKey]
		pat := patients[o.patientKey]
		sku := skuByCode(o.skuCode)
		orderNo := fmt.Sprintf("GC%s%04d", datePart, i+1)
		if err := s.insert("orders", map[string]any{
			"id": o.id, "order_no": orderNo, "customer_id": cust.customerID, "county_id": sid("county"),
			"sku_code": sku.code, "category": sku.category, "status": o.status, "payment_status": o.paymentStatus,
			"total_cents": o.totalCents, "paid_cents": o.paidCents, "refunded_cents": o.refundedCents,
			"scheduled_start_at": o.scheduledStart, "scheduled_end_at": o.scheduledEnd,
			"actual_checkin_at": o.actualCheckin, "actual_checkout_at": o.actualCheckout,
			"version": 0, "created_at": o.createdAt, "updated_at": o.updatedAt, "deleted_at": 0,
		}); err != nil {
			return err
		}
		if err := s.insert("order_items", map[string]any{
			"id": sid(fmt.Sprintf("oi-%02d", i+1)), "order_id": o.id, "sku_code": sku.code, "name": sku.name,
			"quantity": 1, "unit_price_cents": o.totalCents, "amount_cents": o.totalCents,
			"created_at": o.createdAt, "updated_at": o.createdAt, "deleted_at": 0,
		}); err != nil {
			return err
		}
		if err := s.insert("order_patient_snapshots", map[string]any{
			"order_id": o.id, "patient_id": pat.patientID,
			"snapshot": s.json(map[string]any{
				"patientId": pat.patientID, "name": maskName(pat.name), "gender": pat.gender,
				"birthYear": pat.birthYear, "riskLevel": pat.riskLevel, "relation": "子女",
				"note": "患者信息为脱敏快照，敏感字段不随订单明文展示",
			}),
			"created_at": o.createdAt,
		}); err != nil {
			return err
		}
		if err := s.insert("order_price_snapshots", map[string]any{
			"order_id": o.id, "price_book_id": sid("pricebook1"), "price_book_version": "v1",
			"snapshot": s.json(map[string]any{
				"skuCode": sku.code, "skuName": sku.name, "unitPriceCents": o.totalCents, "quantity": 1,
				"totalCents": o.totalCents, "included": sku.included, "excluded": sku.excluded,
			}),
			"created_at": o.createdAt,
		}); err != nil {
			return err
		}
		for j, l := range o.logs {
			if l.operatorID == "" {
				continue
			}
			if err := s.insert("order_status_logs", map[string]any{
				"id": sid(fmt.Sprintf("log-%02d-%02d", i+1, j+1)), "order_id": o.id,
				"from_status": l.from, "to_status": l.to, "operator_type": l.operatorType,
				"operator_id": l.operatorID, "operator_name": l.operatorName, "channel": l.channel,
				"reason": l.reason, "request_id": "", "created_at": l.at,
			}); err != nil {
				return err
			}
		}
		if o.hasAssignment && o.assignment != nil {
			a := o.assignment
			cg := caregivers[a.caregiverIndex]
			if err := s.insert("order_assignments", map[string]any{
				"id": sid(fmt.Sprintf("asg-%02d", i+1)), "order_id": o.id, "caregiver_id": cg.id,
				"status": a.status, "offered_at": a.offeredAt, "expires_at": a.expiresAt,
				"accepted_at": a.acceptedAt, "created_at": a.offeredAt, "updated_at": a.acceptedAt,
			}); err != nil {
				return err
			}
		}
	}
	// T4 真库冒烟修复（2026-12-27）：seed 直接写 GC+日期+0001..0010 的 order_no，但未初始化
	// order_no_counters，导致 API 新单当日从 0001 起号必然撞 uq_orders_order_no_active → 50000。
	// 这里把当日计数器推到已用序号数（GREATEST 保幂等：已更大的计数器不回退），与
	// NextOrderNo 的 upsert 同形制（prefix = GC + yymmdd）。
	if err := s.db.WithContext(context.Background()).Exec(
		`INSERT INTO order_no_counters (prefix, last_seq) VALUES (?, ?)
		 ON CONFLICT (prefix) DO UPDATE SET last_seq = GREATEST(order_no_counters.last_seq, EXCLUDED.last_seq)`,
		"GC"+datePart, int64(len(orders))).Error; err != nil {
		return fmt.Errorf("seed: align order_no_counters for prefix GC%s: %w", datePart, err)
	}
	_ = adminLog
	return nil
}
