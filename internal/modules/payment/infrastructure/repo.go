package infrastructure

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"

	paymentapp "guard-care/internal/modules/payment/application"
	"guard-care/internal/shared/integration/outbox"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/id"
)

func clockNow() int64 { return clock.NowMillis() }

type Repo struct{ DB *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{DB: db} }

func (r *Repo) scanChannels(ctx context.Context, where string, args ...any) ([]paymentapp.ChannelRecord, error) {
	var rows []struct {
		ID                string `gorm:"column:id"`
		Channel           string `gorm:"column:channel"`
		Env               string `gorm:"column:env"`
		Enabled           bool   `gorm:"column:enabled"`
		MerchantID        string `gorm:"column:merchant_id"`
		AppID             string `gorm:"column:app_id"`
		TradeTypes        string `gorm:"column:trade_types"`
		CertSerialNo      string `gorm:"column:cert_serial_no"`
		SecretsEnc        string `gorm:"column:secrets_enc"`
		NotifyURL         string `gorm:"column:notify_url"`
		LastValidatedAt   int64  `gorm:"column:last_validated_at"`
		LastValidateOk    bool   `gorm:"column:last_validate_ok"`
		SandboxVerifiedAt int64  `gorm:"column:sandbox_verified_at"`
		Version           int    `gorm:"column:version"`
		UpdatedBy         string `gorm:"column:updated_by"`
		UpdatedByName     string `gorm:"column:updated_by_name"`
		UpdatedAt         int64  `gorm:"column:updated_at"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT c.id, c.channel, c.env, c.enabled, c.merchant_id, c.app_id,
		c.trade_types::text AS trade_types, c.cert_serial_no, c.secrets_enc::text AS secrets_enc, c.notify_url,
		c.last_validated_at, c.last_validate_ok, c.sandbox_verified_at, c.version, c.updated_by,
		COALESCE(s.name, '') AS updated_by_name, c.updated_at
		FROM payment_channel_configs c LEFT JOIN staff_users s ON s.id = c.updated_by
		WHERE `+where, args...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]paymentapp.ChannelRecord, 0, len(rows))
	for _, row := range rows {
		rec := paymentapp.ChannelRecord{
			ID: row.ID, Channel: row.Channel, Env: row.Env, Enabled: row.Enabled,
			MerchantID: row.MerchantID, AppID: row.AppID, CertSerialNo: row.CertSerialNo,
			NotifyURL: row.NotifyURL, LastValidatedAt: row.LastValidatedAt, LastValidateOk: row.LastValidateOk,
			SandboxVerifiedAt: row.SandboxVerifiedAt, Version: row.Version, UpdatedBy: row.UpdatedBy,
			UpdatedByName: row.UpdatedByName, UpdatedAt: row.UpdatedAt, SecretsEnc: map[string]string{},
		}
		_ = json.Unmarshal([]byte(row.TradeTypes), &rec.TradeTypes)
		_ = json.Unmarshal([]byte(row.SecretsEnc), &rec.SecretsEnc)
		if rec.SecretsEnc == nil {
			rec.SecretsEnc = map[string]string{}
		}
		out = append(out, rec)
	}
	return out, nil
}

func (r *Repo) ChannelList(ctx context.Context) ([]paymentapp.ChannelRecord, error) {
	return r.scanChannels(ctx, "c.deleted_at = 0 ORDER BY c.channel ASC, c.env DESC")
}

func (r *Repo) ChannelGet(ctx context.Context, channel, env string) (*paymentapp.ChannelRecord, error) {
	rows, err := r.scanChannels(ctx, "c.channel = ? AND c.env = ? AND c.deleted_at = 0 LIMIT 1", channel, env)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *Repo) ChannelUpsert(ctx context.Context, rec *paymentapp.ChannelRecord) error {
	tt, _ := json.Marshal(rec.TradeTypes)
	se, _ := json.Marshal(rec.SecretsEnc)
	now := rec.UpdatedAt
	return r.DB.WithContext(ctx).Exec(`
		INSERT INTO payment_channel_configs
		(id, channel, env, enabled, merchant_id, app_id, trade_types, cert_serial_no, secrets_enc, notify_url,
		 last_validated_at, last_validate_ok, sandbox_verified_at, version, updated_by, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (channel, env) WHERE deleted_at = 0 DO UPDATE SET
		 enabled = EXCLUDED.enabled, merchant_id = EXCLUDED.merchant_id, app_id = EXCLUDED.app_id,
		 trade_types = EXCLUDED.trade_types, cert_serial_no = EXCLUDED.cert_serial_no,
		 secrets_enc = EXCLUDED.secrets_enc, notify_url = EXCLUDED.notify_url,
		 last_validated_at = EXCLUDED.last_validated_at, last_validate_ok = EXCLUDED.last_validate_ok,
		 sandbox_verified_at = EXCLUDED.sandbox_verified_at, version = EXCLUDED.version,
		 updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
		id.New(), rec.Channel, rec.Env, rec.Enabled, rec.MerchantID, rec.AppID, string(tt), rec.CertSerialNo,
		string(se), rec.NotifyURL, rec.LastValidatedAt, rec.LastValidateOk, rec.SandboxVerifiedAt,
		rec.Version, rec.UpdatedBy, now, now).Error
}

func (r *Repo) ChannelSaveValidation(ctx context.Context, channel, env string, ok bool, sandboxPassed bool, now int64) error {
	if sandboxPassed {
		return r.DB.WithContext(ctx).Exec(`UPDATE payment_channel_configs
			SET last_validated_at = ?, last_validate_ok = ?, sandbox_verified_at = ?, updated_at = ?
			WHERE channel = ? AND env = ? AND deleted_at = 0`, now, ok, now, now, channel, env).Error
	}
	return r.DB.WithContext(ctx).Exec(`UPDATE payment_channel_configs
		SET last_validated_at = ?, last_validate_ok = ?, updated_at = ?
		WHERE channel = ? AND env = ? AND deleted_at = 0`, now, ok, now, channel, env).Error
}

const serviceCentsExpr = `CASE WHEN COALESCE(ops.snapshot ->> 'skuCode', '') IN ('TRANSPORT', 'MEAL') THEN 0
	ELSE COALESCE((ops.snapshot ->> 'totalCents')::bigint,
	              (SELECT COALESCE(SUM(oi.amount_cents), 0) FROM order_items oi WHERE oi.order_id = o.id AND oi.deleted_at = 0)) END`

func (r *Repo) OrderPayFacts(ctx context.Context, orderID string) (*paymentapp.OrderPayFacts, error) {
	var rows []struct {
		OrderID       string `gorm:"column:order_id"`
		CustomerID    string `gorm:"column:customer_id"`
		CountyID      string `gorm:"column:county_id"`
		OrderNo       string `gorm:"column:order_no"`
		Status        string `gorm:"column:status"`
		PaymentStatus string `gorm:"column:payment_status"`
		TotalCents    int64  `gorm:"column:total_cents"`
		PaidCents     int64  `gorm:"column:paid_cents"`
		RefundedCents int64  `gorm:"column:refunded_cents"`
		ServiceCents  int64  `gorm:"column:service_cents"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT o.id AS order_id, o.customer_id, o.county_id, o.order_no, o.status, o.payment_status,
		o.total_cents, o.paid_cents, o.refunded_cents, `+serviceCentsExpr+` AS service_cents
		FROM orders o LEFT JOIN order_price_snapshots ops ON ops.order_id = o.id
		WHERE o.id = ? AND o.deleted_at = 0 LIMIT 1`, orderID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &paymentapp.OrderPayFacts{
		OrderID: row.OrderID, CustomerID: row.CustomerID, CountyID: row.CountyID, OrderNo: row.OrderNo,
		Status: row.Status, PaymentStatus: row.PaymentStatus, TotalCents: row.TotalCents, PaidCents: row.PaidCents,
		RefundedCents: row.RefundedCents, ServiceCents: row.ServiceCents,
	}, nil
}

func (r *Repo) CustomerIDByUser(ctx context.Context, userID string) (string, error) {
	var rows []struct {
		ID string `gorm:"column:id"`
	}
	if err := r.DB.WithContext(ctx).Raw("SELECT id FROM customers WHERE user_id = ? AND deleted_at = 0 LIMIT 1", userID).Scan(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", nil
	}
	return rows[0].ID, nil
}

func (r *Repo) HasActivePayment(ctx context.Context, orderID string) (bool, error) {
	var n int64
	err := r.DB.WithContext(ctx).Raw(`SELECT COUNT(*) FROM payment_orders
		WHERE order_id = ? AND status IN ('PENDING','SUCCESS') AND deleted_at = 0`, orderID).Scan(&n).Error
	return n > 0, err
}

func (r *Repo) CreatePaymentOrder(ctx context.Context, po *paymentapp.PaymentOrder) error {
	now := r.nowMs()
	return r.DB.WithContext(ctx).Exec(`INSERT INTO payment_orders
		(id, order_id, out_trade_no, channel, trade_type, env, amount_cents, status, prepay_id, pay_params, transaction_id, paid_at, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'PENDING', '', ?::jsonb, '', 0, ?, ?, 0)`,
		po.ID, po.OrderID, po.OutTradeNo, po.Channel, po.TradeType, po.Env, po.AmountCents, po.PayParams, now, now).Error
}

func (r *Repo) nowMs() int64 { return clockNow() }

func (r *Repo) FindPaymentOrder(ctx context.Context, outTradeNo string) (*paymentapp.PaymentOrder, error) {
	var rows []paymentapp.PaymentOrder
	err := r.DB.WithContext(ctx).Raw(`SELECT id, order_id, out_trade_no, channel, trade_type, env, amount_cents, status,
		COALESCE(pay_params::text, '{}') AS pay_params, transaction_id, paid_at
		FROM payment_orders WHERE out_trade_no = ? AND deleted_at = 0 LIMIT 1`, outTradeNo).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *Repo) FindLatestPaidPaymentOrder(ctx context.Context, orderID string) (*paymentapp.PaymentOrder, error) {
	var rows []paymentapp.PaymentOrder
	err := r.DB.WithContext(ctx).Raw(`SELECT id, order_id, out_trade_no, channel, trade_type, env, amount_cents, status,
		COALESCE(pay_params::text, '{}') AS pay_params, transaction_id, paid_at
		FROM payment_orders WHERE order_id = ? AND status = 'SUCCESS' AND deleted_at = 0
		ORDER BY paid_at DESC, id DESC LIMIT 1`, orderID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *Repo) InsertWebhook(ctx context.Context, channel, eventType, eventKey, payload string, now int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(`INSERT INTO webhook_events (id, channel, event_type, event_key, payload, status, processed_at, created_at)
		VALUES (?, ?, ?, ?, ?::jsonb, 'RECEIVED', 0, ?) ON CONFLICT (event_key) DO NOTHING`,
		id.New(), channel, eventType, eventKey, payload, now)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *Repo) MarkWebhookProcessed(ctx context.Context, eventKey string, now int64) error {
	return r.DB.WithContext(ctx).Exec("UPDATE webhook_events SET status = 'PROCESSED', processed_at = ? WHERE event_key = ?", now, eventKey).Error
}

func (r *Repo) MarkPaymentSuccess(ctx context.Context, paymentOrderID, transactionID string, amountCents int64, now int64) (string, int64, int64, error) {
	var orderID string
	var totalCents, serviceCents int64
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			OrderID     string `gorm:"column:order_id"`
			AmountCents int64  `gorm:"column:amount_cents"`
			Status      string `gorm:"column:status"`
			Channel     string `gorm:"column:channel"`
			OutTradeNo  string `gorm:"column:out_trade_no"`
		}
		if err := tx.Raw("SELECT order_id, amount_cents, status, channel, out_trade_no FROM payment_orders WHERE id = ? AND deleted_at = 0 FOR UPDATE", paymentOrderID).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 || rows[0].Status != "PENDING" {
			return nil
		}
		po := rows[0]
		orderID = po.OrderID
		if err := tx.Exec("UPDATE payment_orders SET status = 'SUCCESS', transaction_id = ?, paid_at = ?, updated_at = ? WHERE id = ?",
			transactionID, now, now, paymentOrderID).Error; err != nil {
			return err
		}
		var orders []struct {
			TotalCents int64  `gorm:"column:total_cents"`
			Status     string `gorm:"column:status"`
		}
		if err := tx.Raw("SELECT total_cents, status FROM orders WHERE id = ? AND deleted_at = 0 FOR UPDATE", orderID).Scan(&orders).Error; err != nil {
			return err
		}
		if len(orders) > 0 && (orders[0].Status == "PENDING_PAY" || orders[0].Status == "DRAFT") {
			if err := tx.Exec(`UPDATE orders SET status = 'PAID', payment_status = 'PAID', paid_cents = ?, updated_at = ?, version = version + 1
				WHERE id = ? AND deleted_at = 0`, po.AmountCents, now, orderID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO order_status_logs (id, order_id, from_status, to_status, operator_type, operator_id, operator_name, channel, reason, request_id, created_at)
				VALUES (?, ?, ?, 'PAID', 'SYSTEM', 'sys.pay', '系统支付', 'webhook', '支付成功', '', ?)`,
				id.New(), orderID, orders[0].Status, now).Error; err != nil {
				return err
			}
			// T8（2026-12-27）：支付回调事务内写 Outbox 事件（与订单置 PAID 原子），
			// worker 中继投递到 Redis Streams（docs/后端DDD架构.md §7）。
			ev, evErr := outbox.New("order", orderID, outbox.EventTypePaymentSucceeded, map[string]any{
				"orderId": orderID, "paymentOrderId": paymentOrderID, "transactionId": transactionID,
				"channel": po.Channel, "outTradeNo": po.OutTradeNo, "amountCents": po.AmountCents, "paidAt": now,
			}, now)
			if evErr != nil {
				return evErr
			}
			if err := outbox.NewGormStore(nil).EnqueueTx(tx, ev); err != nil {
				return err
			}
			totalCents = po.AmountCents
		}
		if err := tx.Exec(`INSERT INTO payment_txns (id, payment_order_id, out_trade_no, transaction_id, channel, amount_cents, raw, verified, created_at)
			VALUES (?, ?, ?, ?, ?, ?, '{}'::jsonb, TRUE, ?) ON CONFLICT (transaction_id) DO NOTHING`,
			id.New(), paymentOrderID, po.OutTradeNo, transactionID, po.Channel, amountCents, now).Error; err != nil {
			return err
		}
		var sc []struct {
			V int64 `gorm:"column:v"`
		}
		if err := tx.Raw(`SELECT `+serviceCentsExpr+` AS v FROM orders o LEFT JOIN order_price_snapshots ops ON ops.order_id = o.id
			WHERE o.id = ? LIMIT 1`, orderID).Scan(&sc).Error; err == nil && len(sc) > 0 {
			serviceCents = sc[0].V
		}
		return nil
	})
	return orderID, totalCents, serviceCents, err
}

func (r *Repo) CreateRefund(ctx context.Context, rf *paymentapp.RefundItem, paymentOrderID string) error {
	now := clockNow()
	return r.DB.WithContext(ctx).Exec(`INSERT INTO refund_orders
		(id, order_id, payment_order_id, refund_no, channel, amount_cents, reason, status, refund_id, refunded_at, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'PENDING', '', 0, ?, ?, 0)`,
		rf.ID, rf.OrderID, paymentOrderID, rf.RefundNo, rf.Channel, rf.AmountCents, rf.Reason, now, now).Error
}

func (r *Repo) CompleteRefund(ctx context.Context, refundID, channelRefundID string, now int64) (string, int64, int64, int64, error) {
	var orderID string
	var amount, total, service int64
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			OrderID     string `gorm:"column:order_id"`
			AmountCents int64  `gorm:"column:amount_cents"`
			Status      string `gorm:"column:status"`
		}
		if err := tx.Raw("SELECT order_id, amount_cents, status FROM refund_orders WHERE id = ? AND deleted_at = 0 FOR UPDATE", refundID).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 || rows[0].Status != "PENDING" {
			return nil
		}
		rf := rows[0]
		orderID, amount = rf.OrderID, rf.AmountCents
		if err := tx.Exec("UPDATE refund_orders SET status = 'SUCCESS', refund_id = ?, refunded_at = ?, updated_at = ? WHERE id = ?",
			channelRefundID, now, now, refundID).Error; err != nil {
			return err
		}
		// Review M2: the refund must never push refunded_cents past paid_cents. Read-then-write in the
		// service cannot stop two concurrent refunds from both passing their own pre-check, so the cap is
		// part of this UPDATE. Postgres evaluates WHERE against the pre-update row, so a racing second
		// writer gets 0 affected rows and the whole transaction (refund flip included) rolls back.
		guarded := tx.Exec(`UPDATE orders SET refunded_cents = refunded_cents + ?,
			payment_status = CASE WHEN refunded_cents + ? >= paid_cents THEN 'REFUNDED' ELSE 'PARTIAL_REFUND' END,
			updated_at = ?, version = version + 1 WHERE id = ? AND deleted_at = 0 AND refunded_cents + ? <= paid_cents`,
			amount, amount, now, orderID, amount)
		if guarded.Error != nil {
			return guarded.Error
		}
		if guarded.RowsAffected != 1 {
			return paymentapp.ErrRefundCapExceeded
		}
		var facts []struct {
			TotalCents   int64 `gorm:"column:total_cents"`
			ServiceCents int64 `gorm:"column:service_cents"`
		}
		if err := tx.Raw(`SELECT o.total_cents, `+serviceCentsExpr+` AS service_cents
			FROM orders o LEFT JOIN order_price_snapshots ops ON ops.order_id = o.id WHERE o.id = ? LIMIT 1`, orderID).Scan(&facts).Error; err == nil && len(facts) > 0 {
			total, service = facts[0].TotalCents, facts[0].ServiceCents
		}
		return nil
	})
	return orderID, amount, total, service, err
}

func (r *Repo) FailRefund(ctx context.Context, refundID string, now int64) error {
	return r.DB.WithContext(ctx).Exec("UPDATE refund_orders SET status = 'FAILED', updated_at = ? WHERE id = ?", now, refundID).Error
}

func (r *Repo) ListRefunds(ctx context.Context, status, orderID, countyID, cursor string, limit int) ([]paymentapp.RefundItem, string, bool, error) {
	where := "r.deleted_at = 0"
	args := []any{}
	if countyID != "" {
		where += " AND o.county_id = ?"
		args = append(args, countyID)
	}
	if status != "" {
		where += " AND r.status = ?"
		args = append(args, status)
	}
	if orderID != "" {
		where += " AND r.order_id = ?"
		args = append(args, orderID)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("refund_orders").Select("created_at, id").Where("id = ?", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (r.created_at < ? OR (r.created_at = ? AND r.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	args = append(args, limit+1)
	var rows []paymentapp.RefundItem
	err := r.DB.WithContext(ctx).Raw(`SELECT r.id, r.refund_no, r.order_id, COALESCE(o.order_no, '') AS order_no,
		r.channel, r.amount_cents, r.reason, r.status, r.refund_id, r.refunded_at, r.created_at
		FROM refund_orders r LEFT JOIN orders o ON o.id = r.order_id
		WHERE `+where+` ORDER BY r.created_at DESC, r.id DESC LIMIT ?`, args...).Scan(&rows).Error
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return rows, next, hasMore, nil
}

func (r *Repo) GetRefund(ctx context.Context, id, countyID string) (*paymentapp.RefundItem, error) {
	args := []any{id}
	county := ""
	if countyID != "" {
		county = " AND o.county_id = ?"
		args = append(args, countyID)
	}
	var rows []paymentapp.RefundItem
	err := r.DB.WithContext(ctx).Raw(`SELECT r.id, r.refund_no, r.order_id, COALESCE(o.order_no, '') AS order_no,
		r.channel, r.amount_cents, r.reason, r.status, r.refund_id, r.refunded_at, r.created_at
		FROM refund_orders r LEFT JOIN orders o ON o.id = r.order_id WHERE r.id = ?`+county+` AND r.deleted_at = 0 LIMIT 1`, args...).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *Repo) UpsertRecon(ctx context.Context, item *paymentapp.ReconItem) error {
	summary, _ := json.Marshal(item.Summary)
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing []struct {
			ID string `gorm:"column:id"`
		}
		if err := tx.Raw(`SELECT id FROM payment_reconciliation WHERE channel = ? AND env = ? AND bill_date = ?`,
			item.Channel, item.Env, item.BillDate).Scan(&existing).Error; err != nil {
			return err
		}
		if len(existing) > 0 {
			item.ID = existing[0].ID
			return tx.Exec(`UPDATE payment_reconciliation SET status = ?, diff_count = ?, summary = ?::jsonb, created_at = ? WHERE id = ?`,
				item.Status, item.DiffCount, string(summary), item.CreatedAt, item.ID).Error
		}
		return tx.Exec(`INSERT INTO payment_reconciliation (id, channel, env, bill_date, status, diff_count, summary, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?::jsonb, ?)`, item.ID, item.Channel, item.Env, item.BillDate, item.Status, item.DiffCount, string(summary), item.CreatedAt).Error
	})
}

func (r *Repo) ListRecon(ctx context.Context, channel, date string, from, to int64, limit int) ([]paymentapp.ReconItem, error) {
	where := "1 = 1"
	args := []any{}
	if channel != "" {
		where += " AND channel = ?"
		args = append(args, channel)
	}
	if date != "" {
		where += " AND bill_date = ?"
		args = append(args, date)
	}
	args = append(args, limit)
	var rows []struct {
		ID          string `gorm:"column:id"`
		Channel     string `gorm:"column:channel"`
		Env         string `gorm:"column:env"`
		BillDate    string `gorm:"column:bill_date"`
		Status      string `gorm:"column:status"`
		DiffCount   int    `gorm:"column:diff_count"`
		Summary     string `gorm:"column:summary"`
		CreatedAt   int64  `gorm:"column:created_at"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT id, channel, env, bill_date, status, diff_count, summary::text AS summary, created_at
		FROM payment_reconciliation WHERE `+where+` ORDER BY bill_date DESC, channel ASC LIMIT ?`, args...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]paymentapp.ReconItem, 0, len(rows))
	for _, row := range rows {
		it := paymentapp.ReconItem{ID: row.ID, Channel: row.Channel, Env: row.Env, BillDate: row.BillDate, Status: row.Status, DiffCount: row.DiffCount, CreatedAt: row.CreatedAt, Summary: map[string]any{}}
		_ = json.Unmarshal([]byte(row.Summary), &it.Summary)
		it.ChannelTotalCents = int64FromMap(it.Summary, "channelTotalCents")
		it.PlatformReceivedCents = int64FromMap(it.Summary, "platformReceivedCents")
		it.RefundInTransitCents = int64FromMap(it.Summary, "refundInTransitCents")
		it.DiffCents = int64FromMap(it.Summary, "diffCents")
		out = append(out, it)
	}
	return out, nil
}

func int64FromMap(m map[string]any, key string) int64 {
	if v, ok := m[key]; ok {
		switch t := v.(type) {
		case float64:
			return int64(t)
		case int64:
			return t
		}
	}
	return 0
}

func (r *Repo) GetRecon(ctx context.Context, id string) (*paymentapp.ReconItem, error) {
	var rows []struct {
		ID        string `gorm:"column:id"`
		Channel   string `gorm:"column:channel"`
		Env       string `gorm:"column:env"`
		BillDate  string `gorm:"column:bill_date"`
		Status    string `gorm:"column:status"`
		DiffCount int    `gorm:"column:diff_count"`
		Summary   string `gorm:"column:summary"`
		CreatedAt int64  `gorm:"column:created_at"`
	}
	err := r.DB.WithContext(ctx).Raw(`SELECT id, channel, env, bill_date, status, diff_count, summary::text AS summary, created_at
		FROM payment_reconciliation WHERE id = ? LIMIT 1`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	it := &paymentapp.ReconItem{ID: row.ID, Channel: row.Channel, Env: row.Env, BillDate: row.BillDate, Status: row.Status, DiffCount: row.DiffCount, CreatedAt: row.CreatedAt, Summary: map[string]any{}}
	_ = json.Unmarshal([]byte(row.Summary), &it.Summary)
	it.ChannelTotalCents = int64FromMap(it.Summary, "channelTotalCents")
	it.PlatformReceivedCents = int64FromMap(it.Summary, "platformReceivedCents")
	it.RefundInTransitCents = int64FromMap(it.Summary, "refundInTransitCents")
	it.DiffCents = int64FromMap(it.Summary, "diffCents")
	return it, nil
}

func (r *Repo) ReconFacts(ctx context.Context, channel string, dayStart, dayEnd int64) (int64, int, int64, int, error) {
	var paid struct {
		Total int64 `gorm:"column:total"`
		Cnt   int   `gorm:"column:cnt"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT COALESCE(SUM(amount_cents), 0) AS total, COUNT(*) AS cnt
		FROM payment_txns WHERE channel = ? AND verified = TRUE AND created_at >= ? AND created_at < ?`,
		channel, dayStart, dayEnd).Scan(&paid).Error; err != nil {
		return 0, 0, 0, 0, err
	}
	var refund struct {
		Total int64 `gorm:"column:total"`
		Cnt   int   `gorm:"column:cnt"`
	}
	if err := r.DB.WithContext(ctx).Raw(`SELECT COALESCE(SUM(amount_cents), 0) AS total, COUNT(*) AS cnt
		FROM refund_orders WHERE channel = ? AND status = 'PENDING' AND deleted_at = 0 AND created_at >= ? AND created_at < ?`,
		channel, dayStart, dayEnd).Scan(&refund).Error; err != nil {
		return 0, 0, 0, 0, err
	}
	return paid.Total, paid.Cnt, refund.Total, refund.Cnt, nil
}

// FindLatestPaymentOrder returns the newest payment order of an order (any status), so the
// customer payment-status endpoint can report PENDING / SUCCESS / FAILED / CLOSED.
func (r *Repo) FindLatestPaymentOrder(ctx context.Context, orderID string) (*paymentapp.PaymentOrder, error) {
	var rows []paymentapp.PaymentOrder
	err := r.DB.WithContext(ctx).Raw(`SELECT id, order_id, out_trade_no, channel, trade_type, env, amount_cents, status,
		COALESCE(pay_params::text, '{}') AS pay_params, COALESCE(transaction_id, '') AS transaction_id, paid_at, created_at
		FROM payment_orders WHERE order_id = ? AND deleted_at = 0
		ORDER BY created_at DESC, id DESC LIMIT 1`, orderID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}
