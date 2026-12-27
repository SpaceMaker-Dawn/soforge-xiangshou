package application

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/geo"
	"guard-care/internal/shared/kernel/id"
	appctx "guard-care/internal/shared/kernel/appctx"
)

// CaregiverFulfillmentService implements the five fulfilment write endpoints of the caregiver slice
// (docs/API契约与接口清单.md §2.6, docs/数据库设计.md §3.6). It composes the A 段 task service for the
// response payload instead of re-mapping the order: checkin / tasks / records all answer with the
// same CaregiverTask the read surface returns.
type CaregiverFulfillmentService struct {
	tasks     *CaregiverService
	store     CaregiverStore
	fulfil    FulfillmentStore
	idem      IdempotencyStore
	tx        FulfillmentTxRunner
	incidents *IncidentService
	audit     AuditRecorder
}

func NewCaregiverFulfillment(
	tasks *CaregiverService,
	store CaregiverStore,
	fulfil FulfillmentStore,
	idem IdempotencyStore,
	tx FulfillmentTxRunner,
	incidents *IncidentService,
	audit AuditRecorder,
) *CaregiverFulfillmentService {
	return &CaregiverFulfillmentService{
		tasks: tasks, store: store, fulfil: fulfil, idem: idem, tx: tx, incidents: incidents, audit: audit,
	}
}

const (
	// maxFulfillmentNoteRunes caps service/handover text; the handover sheet renders on one screen and
	// 1000 runes matches the incident description ceiling already registered in 《工程规范与约定》§3.3.
	maxFulfillmentNoteRunes = 500
	minHandoverNoteRunes    = 5
	maxNotifyWayRunes       = 32
	checkinAuditAction      = "ORDER_CHECKIN"
	handoverAuditAction     = "ORDER_HANDOVER"
)

func caregiverActor(p appctx.Principal) actor.Actor {
	return actor.Actor{
		Type: actor.TypeCaregiver, ID: p.UserID, Name: p.Name,
		RoleCode: p.RoleCode, CountyID: p.CountyID, Channel: "caregiver",
	}
}

// notFoundOrder hides "no such order" and "order assigned to another caregiver" behind one answer.
func notFoundOrder() error {
	return errs.NotFound("订单不存在或不属于你")
}

// orderStateInvalid is the shared 422 / 42001 refusal used by every fulfilment write.
func orderStateInvalid(message string) error {
	return errs.New(errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity, message, nil)
}

// mustOwnOrder resolves the order through the caregiver-scoped read surface: a row only exists when
// the caller has an ACCEPTED invitation on it, so a foreign id yields 404 (never 403).
func (s *CaregiverFulfillmentService) mustOwnOrder(ctx context.Context, cgID, orderID string) (*CustomerOrderRow, error) {
	row, err := s.store.GetCaregiverOrder(ctx, strings.TrimSpace(orderID), cgID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFoundOrder()
	}
	// The task read accepts OFFERED invitations too; fulfilment writes require the live ACCEPTED
	// assignment, so a reassigned or never-accepted order answers the same 404.
	owned, err := s.fulfil.CaregiverOnOrder(ctx, row.ID, cgID)
	if err != nil {
		return nil, err
	}
	if !owned {
		return nil, notFoundOrder()
	}
	return row, nil
}

// rejectUnsupportedPhotos keeps the photo contract honest: files/presign lands in C 段, so a
// photoFileId cannot be persisted yet and must not be silently dropped.
func rejectUnsupportedPhotos(photoFileID string) error {
	if strings.TrimSpace(photoFileID) == "" {
		return nil
	}
	return validationField("照片上传将在文件切片开放，请先用文字说明", "photoFileId", "not accepted yet")
}

func clipNote(field, raw string, minRunes int) (string, error) {
	note := strings.TrimSpace(raw)
	if minRunes > 0 && utf8.RuneCountInString(note) < minRunes {
		return "", validationField(
			fmt.Sprintf("请填写说明（至少 %d 个字）", minRunes), field, fmt.Sprintf("too short (min %d characters)", minRunes))
	}
	if utf8.RuneCountInString(note) > maxFulfillmentNoteRunes {
		return "", validationField("说明过长（最多 500 字）", field, "too long (max 500 characters)")
	}
	return note, nil
}

// decodeTaskTemplate accepts both shapes the catalog carries today: an array of titles
// (internal/devseed/seed.go) or an array of {title,hint} objects.
func decodeTaskTemplate(raw string) []TaskItem {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var plain []string
	if err := json.Unmarshal([]byte(raw), &plain); err == nil {
		out := make([]TaskItem, 0, len(plain))
		for i, title := range plain {
			if t := strings.TrimSpace(title); t != "" {
				out = append(out, TaskItem{ID: fmt.Sprintf("t%d", i+1), Title: t})
			}
		}
		return out
	}
	var objs []struct {
		Title string `json:"title"`
		Hint  string `json:"hint"`
		Name  string `json:"name"`
	}
	if err := json.Unmarshal([]byte(raw), &objs); err != nil {
		return nil
	}
	out := make([]TaskItem, 0, len(objs))
	for i, o := range objs {
		title := strings.TrimSpace(o.Title)
		if title == "" {
			title = strings.TrimSpace(o.Name)
		}
		if title == "" {
			continue
		}
		out = append(out, TaskItem{ID: fmt.Sprintf("t%d", i+1), Title: title, Hint: strings.TrimSpace(o.Hint)})
	}
	return out
}

func decodeTasks(raw string) []TaskItem {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var items []TaskItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	return items
}

func encodeTasks(items []TaskItem) []byte {
	if len(items) == 0 {
		return []byte("[]")
	}
	data, err := json.Marshal(items)
	if err != nil {
		return []byte("[]")
	}
	return data
}

// Checkin implements POST /api/v1/caregiver/orders/:id/checkin.
// The 500m fence is evaluated server-side from the reported coordinates: CheckinInput.DistanceM is
// only compared for divergence, never used as the gate. Since C 段 the two fence outcomes are separate
// refusals: an out-of-range point answers 43010, and a service place with no coordinate on record
// answers 43011 (the check-in is not written; 《工程规范与约定》§3.3). Both refusal paths leave an
// ORDER_CHECKIN audit row behind with detail.result="refused" so ops can see the attempt.
func (s *CaregiverFulfillmentService) Checkin(
	ctx context.Context, p appctx.Principal, orderID string, in CheckinInput, meta RequestMeta,
) (*CaregiverTaskDTO, error) {
	if err := rejectUnsupportedPhotos(in.PhotoFileID); err != nil {
		return nil, err
	}
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	order, err := s.mustOwnOrder(ctx, cgID, orderID)
	if err != nil {
		return nil, err
	}
	if !geo.ValidCoordinates(in.Lat, in.Lng) {
		return nil, validationField("签到需要上报定位坐标，请开启定位权限后重试", "lat", "valid coordinates required")
	}
	centre, err := s.fulfil.FenceCentre(ctx, order.CountyID, order.HospitalName, order.HospitalID)
	if err != nil {
		return nil, err
	}
	centreFound := centre != nil && geo.ValidCoordinates(centre.Lat, centre.Lng)
	centreName := ""
	if centre != nil {
		centreName = centre.Name
	}
	verdict := domain.EvaluateFence(centreFound, centreValue(centre, true), centreValue(centre, false), in.Lat, in.Lng, centreName)
	if !centreFound {
		// Degraded pass-through (B 段) is withdrawn: without a recorded centre the arrival claim is
		// unverifiable, so the endpoint refuses and asks ops for the master data instead of silently
		// stamping fence_checked=false onto a completed check-in.
		s.recordCheckinRefusedAudit(ctx, p, order, in, meta, centreName)
		return nil, errs.New(errs.CodeCheckinGeofenceUnavailable, http.StatusUnprocessableEntity,
			"该服务地点尚未录入定位基准，暂时无法核验到院位置，请联系运营", map[string]any{
				"reason": "fence-centre-missing", "hospitalName": order.HospitalName, "canManualReview": true,
			})
	}
	if !verdict.Inside {
		return nil, errs.New(errs.CodeCheckinOutOfGeofence, http.StatusUnprocessableEntity,
			"签到位置距离服务地点超过 500 米，请到院后重试或联系运营", map[string]any{
				"distanceM":       verdict.DistanceMeters,
				"limitM":          domain.CheckinRadiusMeters,
				"canManualReview": true,
			})
	}
	now := clock.NowMillis()
	err = s.tx.WithinFulfillmentTx(ctx, func(tx FulfillmentTx) error {
		locked, err := tx.LockOrder(ctx, order.ID)
		if err != nil {
			return err
		}
		if locked == nil {
			return notFoundOrder()
		}
		owned, err := tx.CaregiverAssignmentOwned(ctx, order.ID, cgID)
		if err != nil {
			return err
		}
		if !owned {
			return notFoundOrder()
		}
		if _, ok := domain.CheckinPath(locked.Status); !ok {
			return orderStateInvalid("订单当前状态不允许签到")
		}
		hops, ok, err := tx.CheckinAdvance(ctx, order.ID, locked.Version, verdict.DistanceMeters, now)
		if err != nil {
			return err
		}
		if !ok {
			return orderStateInvalid("订单状态已变化，请刷新后重试")
		}
		from := locked.Status
		for _, hop := range hops {
			if err := tx.InsertStatusLog(ctx, caregiverStatusLog(order.ID, from, hop, p, checkinReason(verdict, hops), meta.RequestID, now)); err != nil {
				return err
			}
			from = string(hop)
		}
		rec, err := tx.LockServiceRecord(ctx, order.ID)
		if err != nil {
			return err
		}
		if rec != nil && rec.CheckinAt > 0 {
			return orderStateInvalid("该订单已完成到院签到")
		}
		items, err := s.initialTasks(ctx, order.SkuCode, rec)
		if err != nil {
			return err
		}
		row := &ServiceRecordRow{
			ID: id.New(), OrderID: order.ID, CaregiverID: cgID, Status: StatusRecordCheckedIn,
			CheckinAt: now, CheckinLat: in.Lat, CheckinLng: in.Lng, CheckinAccuracyM: in.AccuracyM,
			CheckinDistanceM: verdict.DistanceMeters, FenceChecked: verdict.Checked,
			TasksRaw: string(encodeTasks(items)), CreatedAt: now, UpdatedAt: now,
		}
		if rec != nil {
			row.ID = rec.ID
		}
		return tx.InsertServiceRecord(ctx, row)
	})
	if err != nil {
		return nil, err
	}
	s.recordCheckinAudit(ctx, p, order, in, verdict, meta)
	return s.taskPayload(ctx, cgID, order.ID)
}

func centreValue(c *FenceCentreRow, lat bool) float64 {
	if c == nil {
		return 0
	}
	if lat {
		return c.Lat
	}
	return c.Lng
}

// checkinReason is the timeline text for a completed check-in. Since C 段 the fence is always
// verifiable here: the unresolvable-centre case refuses the request before the transaction opens.
func checkinReason(verdict domain.FenceVerdict, hops []domain.Status) string {
	base := fmt.Sprintf("陪护员到院签到（服务端计算距离 %d 米，围栏 %d 米）", verdict.DistanceMeters, domain.CheckinRadiusMeters)
	if len(hops) > 1 {
		base += "；经「前往中」进入服务中"
	}
	return base
}

func caregiverStatusLog(orderID string, from string, to domain.Status, p appctx.Principal, reason, requestID string, now int64) *StatusLogRow {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = "陪护员"
	}
	return &StatusLogRow{
		ID: id.New(), OrderID: orderID, FromStatus: from, ToStatus: string(to),
		OperatorType: string(actor.TypeCaregiver), OperatorID: p.UserID, OperatorName: name,
		Channel: "caregiver", Reason: reason, RequestID: requestID, CreatedAt: now,
	}
}

// recordCheckinAudit writes the arrival trail, including the client-reported distance so a divergent
// device can be spotted later. Coordinates are deliberately not copied into the audit detail.
func (s *CaregiverFulfillmentService) recordCheckinAudit(
	ctx context.Context, p appctx.Principal, order *CustomerOrderRow, in CheckinInput, verdict domain.FenceVerdict, meta RequestMeta,
) {
	if s.audit == nil {
		return
	}
	err := s.audit.Record(ctx, AuditEntry{
		Actor: caregiverActor(p), Action: checkinAuditAction, Resource: "order", ResourceID: order.ID,
		CountyID: order.CountyID, RequestID: meta.RequestID, IP: meta.IP,
		Detail: map[string]any{
			"orderNo":         order.OrderNo,
			"result":          "accepted",
			"distanceM":       verdict.DistanceMeters,
			"clientDistanceM": in.DistanceM,
			"limitM":          domain.CheckinRadiusMeters,
			"fenceChecked":    verdict.Checked,
			"fenceCentre":     verdict.CentreName,
			"accuracyM":       in.AccuracyM,
		},
	})
	if err != nil {
		log.Printf("[audit] record %s failed: %v", checkinAuditAction, err)
	}
}

// recordCheckinRefusedAudit keeps a trace of the 43011 refusal. It reuses the ORDER_CHECKIN action
// (no new enum) and separates the outcome by detail.result / detail.reason, because the compliance
// requirement is "the attempt is auditable", not "a new action exists". Same privacy rule as the
// success path: the reported coordinates are not copied into the audit detail.
// 43010 (outside the radius) deliberately writes nothing — see TestCaregiverCheckinOutsideFenceIs43010.
func (s *CaregiverFulfillmentService) recordCheckinRefusedAudit(
	ctx context.Context, p appctx.Principal, order *CustomerOrderRow, in CheckinInput, meta RequestMeta, centreName string,
) {
	if s.audit == nil {
		return
	}
	err := s.audit.Record(ctx, AuditEntry{
		Actor: caregiverActor(p), Action: checkinAuditAction, Resource: "order", ResourceID: order.ID,
		CountyID: order.CountyID, RequestID: meta.RequestID, IP: meta.IP,
		Detail: map[string]any{
			"orderNo":         order.OrderNo,
			"result":          "refused",
			"reason":          "fence-centre-missing",
			"clientDistanceM": in.DistanceM,
			"limitM":          domain.CheckinRadiusMeters,
			"fenceChecked":    false,
			"fenceCentre":     centreName,
			"accuracyM":       in.AccuracyM,
			"hospitalName":    order.HospitalName,
		},
	})
	if err != nil {
		log.Printf("[audit] record %s refusal failed: %v", checkinAuditAction, err)
	}
}

// recordHandoverAudit stamps the sheet submission (C 段, ORDER_HANDOVER; 动作词表登记在
// docs/工程规范与约定.md §7.4). The note text itself is not
// copied into the audit row — it carries care details, and the record row is the system of record;
// the audit carries the length, the notify channel and the task completion counts.
func (s *CaregiverFulfillmentService) recordHandoverAudit(
	ctx context.Context, p appctx.Principal, order *CustomerOrderRow, ref handoverTxResult, meta RequestMeta,
) {
	if s.audit == nil {
		return
	}
	err := s.audit.Record(ctx, AuditEntry{
		Actor: caregiverActor(p), Action: handoverAuditAction, Resource: "order", ResourceID: order.ID,
		CountyID: order.CountyID, RequestID: meta.RequestID, IP: meta.IP,
		Detail: map[string]any{
			"orderNo": order.OrderNo, "recordId": ref.recordID, "notifyWay": ref.notifyWay,
			"noteRunes": ref.noteRunes, "taskDone": ref.taskDone, "taskTotal": ref.taskTotal,
		},
	})
	if err != nil {
		log.Printf("[audit] record %s failed: %v", handoverAuditAction, err)
	}
}

// initialTasks returns the task snapshot for a record: the existing snapshot wins, otherwise the
// SKU template is materialised at first use (docs/数据库设计.md §3.6).
func (s *CaregiverFulfillmentService) initialTasks(ctx context.Context, skuCode string, rec *ServiceRecordRow) ([]TaskItem, error) {
	if rec != nil {
		if items := decodeTasks(rec.TasksRaw); len(items) > 0 {
			return items, nil
		}
	}
	raw, err := s.fulfil.TaskTemplate(ctx, skuCode)
	if err != nil {
		return nil, err
	}
	return decodeTaskTemplate(raw), nil
}

// UpdateTaskItem implements POST /api/v1/caregiver/orders/:id/tasks/:taskId.
// The service note is merged into this endpoint (PRE-4 定稿): the client has no separate note route.
func (s *CaregiverFulfillmentService) UpdateTaskItem(
	ctx context.Context, p appctx.Principal, orderID, taskID string, in TaskItemInput, meta RequestMeta,
) (*CaregiverTaskDTO, error) {
	if err := rejectUnsupportedPhotos(in.PhotoFileID); err != nil {
		return nil, err
	}
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	order, err := s.mustOwnOrder(ctx, cgID, orderID)
	if err != nil {
		return nil, err
	}
	if !domain.StatusTaskItemAllowed(order.Status) {
		return nil, orderStateInvalid("只有服务进行中（已签到）的任务可以勾选")
	}
	note, err := clipNote("note", in.Note, 0)
	if err != nil {
		return nil, err
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, validationField("缺少任务项", "taskId", "required")
	}
	now := clock.NowMillis()
	var notFound bool
	err = s.tx.WithinFulfillmentTx(ctx, func(tx FulfillmentTx) error {
		owned, err := tx.CaregiverAssignmentOwned(ctx, order.ID, cgID)
		if err != nil {
			return err
		}
		if !owned {
			return notFoundOrder()
		}
		rec, err := tx.LockServiceRecord(ctx, order.ID)
		if err != nil {
			return err
		}
		if rec == nil || rec.CheckinAt <= 0 {
			return orderStateInvalid("请先完成到院签到，再更新任务清单")
		}
		items, err := s.initialTasks(ctx, order.SkuCode, rec)
		if err != nil {
			return err
		}
		hit := false
		for i := range items {
			if items[i].ID != taskID {
				continue
			}
			hit = true
			if items[i].Done != in.Done {
				items[i].Done = in.Done
				// Repeat toggles keep the first timestamp; un-checking clears it.
				if in.Done {
					items[i].DoneAt = now
				} else {
					items[i].DoneAt = 0
				}
			}
			break
		}
		if !hit {
			notFound = true
			return nil
		}
		newNote := rec.Note
		if note != "" {
			newNote = note
		}
		return tx.UpdateServiceRecordTasks(ctx, rec.ID, encodeTasks(items), newNote, now)
	})
	if err != nil {
		return nil, err
	}
	if notFound {
		return nil, validationField("任务项不存在，请刷新任务清单", "taskId", "unknown task id")
	}
	return s.taskPayload(ctx, cgID, order.ID)
}

// UpdateServiceNote implements POST /api/v1/caregiver/orders/:id/records/note (ISS-15): the whole-order
// service note gets a write entry of its own instead of piggy-backing on the first task item of
// tasks/:taskId. Allowed once the caregiver has checked in (IN_SERVICE or later states whose task
// list is editable); the note is stored in service_records.note.
func (s *CaregiverFulfillmentService) UpdateServiceNote(
	ctx context.Context, p appctx.Principal, orderID string, in ServiceNoteInput, meta RequestMeta,
) (*CaregiverTaskDTO, error) {
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	order, err := s.mustOwnOrder(ctx, cgID, orderID)
	if err != nil {
		return nil, err
	}
	if !domain.StatusTaskItemAllowed(order.Status) && order.Status != string(domain.StatusPendingConfirm) {
		return nil, orderStateInvalid("请先完成到院签到，再填写服务备注")
	}
	note, err := clipNote("note", in.Note, 0)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	if err := s.tx.WithinFulfillmentTx(ctx, func(tx FulfillmentTx) error {
		owned, err := tx.CaregiverAssignmentOwned(ctx, order.ID, cgID)
		if err != nil {
			return err
		}
		if !owned {
			return notFoundOrder()
		}
		rec, err := tx.LockServiceRecord(ctx, order.ID)
		if err != nil {
			return err
		}
		if rec == nil || rec.CheckinAt <= 0 {
			return orderStateInvalid("请先完成到院签到，再填写服务备注")
		}
		items, err := s.initialTasks(ctx, order.SkuCode, rec)
		if err != nil {
			return err
		}
		return tx.UpdateServiceRecordTasks(ctx, rec.ID, encodeTasks(items), note, now)
	}); err != nil {
		return nil, err
	}
	return s.taskPayload(ctx, cgID, order.ID)
}

// SubmitHandover implements POST /api/v1/caregiver/orders/:id/records (Idempotency-Key required).
// Submitting the sheet moves the order to PENDING_CONFIRM, which is where the client-side
// "family confirms" endpoint (POST /api/v1/app/orders/:id/confirm) takes over. A first-time success
// also stamps an ORDER_HANDOVER audit row; the idempotent replay path returns the stored payload and
// therefore does not stamp a second row (docs/工程规范与约定.md §7.4 履约审计动作).
func (s *CaregiverFulfillmentService) SubmitHandover(
	ctx context.Context, p appctx.Principal, orderID, idemKey, reqHash string, in HandoverInput, meta RequestMeta,
) (json.RawMessage, error) {
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	order, err := s.mustOwnOrder(ctx, cgID, orderID)
	if err != nil {
		return nil, err
	}
	note, err := clipNote("note", in.Note, minHandoverNoteRunes)
	if err != nil {
		return nil, err
	}
	notifyWay := strings.TrimSpace(in.NotifyWay)
	if utf8.RuneCountInString(notifyWay) > maxNotifyWayRunes {
		return nil, validationField("汇报方式过长", "notifyWay", "too long")
	}
	route := "POST /api/v1/caregiver/orders/" + order.ID + "/records"
	now := clock.NowMillis()
	var stamped handoverTxResult
	return withIdempotency(ctx, s.idem, string(actor.TypeCaregiver), cgID, route, idemKey, reqHash, func() (any, error) {
		// The state gate belongs after the replay lookup: a retry of a submission that already succeeded
		// must answer with the stored payload, and by then the order has legitimately left IN_SERVICE.
		if order.Status != string(domain.StatusInService) {
			return nil, orderStateInvalid("订单当前状态不允许提交交接单")
		}
		err := s.tx.WithinFulfillmentTx(ctx, func(tx FulfillmentTx) error {
			owned, err := tx.CaregiverAssignmentOwned(ctx, order.ID, cgID)
			if err != nil {
				return err
			}
			if !owned {
				return notFoundOrder()
			}
			rec, err := tx.LockServiceRecord(ctx, order.ID)
			if err != nil {
				return err
			}
			if rec == nil || rec.CheckinAt <= 0 {
				return orderStateInvalid("请先完成到院签到，再提交交接单")
			}
			if rec.SubmittedAt > 0 {
				return orderStateInvalid("交接单已提交，等待家属确认")
			}
			ok, err := tx.MarkRecordSubmitted(ctx, rec.ID, note, notifyWay, now)
			if err != nil {
				return err
			}
			if !ok {
				return orderStateInvalid("交接单已提交，等待家属确认")
			}
			// Snapshot the audit fields from the locked row, after the conditional update won.
			items := decodeTasks(rec.TasksRaw)
			done := 0
			for _, it := range items {
				if it.Done {
					done++
				}
			}
			stamped = handoverTxResult{
				recordID: rec.ID, notifyWay: notifyWay,
				noteRunes: utf8.RuneCountInString(note), taskDone: done, taskTotal: len(items),
			}
			locked, err := tx.LockOrder(ctx, order.ID)
			if err != nil {
				return err
			}
			if locked == nil {
				return notFoundOrder()
			}
			if locked.Status != string(domain.StatusInService) {
				return orderStateInvalid("订单状态已变化，请刷新后重试")
			}
			advanced, err := tx.AdvanceOrderStatus(ctx, order.ID, locked.Version, domain.StatusInService, domain.StatusPendingConfirm, now)
			if err != nil {
				return err
			}
			if !advanced {
				return orderStateInvalid("订单状态已变化，请刷新后重试")
			}
			if err := tx.InsertStatusLog(ctx, caregiverStatusLog(order.ID, locked.Status, domain.StatusPendingConfirm, p,
				"陪护员提交交接单，等待家属确认", meta.RequestID, now)); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		s.recordHandoverAudit(ctx, p, order, stamped, meta)
		return s.taskPayload(ctx, cgID, order.ID)
	})
}

// handoverTxResult carries the audit fields collected while the fulfilment transaction is open.
type handoverTxResult struct {
	recordID  string
	notifyWay string
	noteRunes int
	taskDone  int
	taskTotal int
}

// ReportIncident implements POST /api/v1/caregiver/orders/:id/incidents. It delegates to the single
// incident producer (shared with the ops endpoint) after the caregiver ownership check. Since PRE-37 that
// producer freezes the order's settlement earning before it writes the ticket, so a ledger failure fails
// the report instead of leaving a ticket with an unbacked frozen_cents=0.
func (s *CaregiverFulfillmentService) ReportIncident(
	ctx context.Context, p appctx.Principal, orderID string, in IncidentInput, meta RequestMeta,
) (*IncidentTicket, error) {
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	order, err := s.mustOwnOrder(ctx, cgID, orderID)
	if err != nil {
		return nil, err
	}
	if s.incidents == nil {
		return nil, errs.Internal("异常上报未配置")
	}
	return s.incidents.report(ctx, incidentTarget{
		OrderID: order.ID, OrderNo: order.OrderNo, CountyID: order.CountyID, TotalCents: order.TotalCents,
	}, caregiverActor(p), in, meta)
}

// SubmitLocations implements POST /api/v1/caregiver/orders/:id/locations.
// The collection window is derived server-side from the fulfilment record; points outside it are
// refused and never persisted (AGENTS.md §2.5 定位采集窗口).
func (s *CaregiverFulfillmentService) SubmitLocations(
	ctx context.Context, p appctx.Principal, orderID string, in LocationBatchInput, meta RequestMeta,
) (*MessageResult, error) {
	cgID, err := caregiverScope(p)
	if err != nil {
		return nil, err
	}
	order, err := s.mustOwnOrder(ctx, cgID, orderID)
	if err != nil {
		return nil, err
	}
	if len(in.Points) == 0 {
		return nil, validationField("没有需要上报的定位点", "points", "empty")
	}
	if len(in.Points) > domain.MaxLocationBatch {
		return nil, validationField(fmt.Sprintf("单次最多上报 %d 个定位点", domain.MaxLocationBatch), "points", "too many")
	}
	rec, err := s.store.ServiceRecord(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	now := clock.NowMillis()
	if rec == nil || rec.CheckinAt <= 0 {
		return nil, orderStateInvalid("请先完成到院签到，再上报定位")
	}
	window := domain.NewLocationWindow(rec.CheckinAt, rec.SubmittedAt, now)
	rows := make([]LocationInsertRow, 0, len(in.Points))
	for i, pt := range in.Points {
		if !geo.ValidCoordinates(pt.Lat, pt.Lng) {
			return nil, validationField("定位坐标不合法", fmt.Sprintf("points[%d].lat", i), "invalid coordinates")
		}
		if !window.Contains(pt.AtMs) {
			return nil, validationField(
				"定位点不在服务期间（签到至交接单提交）内，超窗点位不入库",
				fmt.Sprintf("points[%d].recordedAt", i), "outside collection window")
		}
		rows = append(rows, LocationInsertRow{
			ID: id.New(), OrderID: order.ID, RecordID: rec.ID, CaregiverID: cgID,
			Lat: pt.Lat, Lng: pt.Lng, AccuracyM: pt.AccuracyM,
			RecordedAt: pt.AtMs, ReceivedAt: now, CreatedAt: now,
		})
	}
	err = s.tx.WithinFulfillmentTx(ctx, func(tx FulfillmentTx) error {
		owned, err := tx.CaregiverAssignmentOwned(ctx, order.ID, cgID)
		if err != nil {
			return err
		}
		if !owned {
			return notFoundOrder()
		}
		return tx.InsertLocations(ctx, rows)
	})
	if err != nil {
		return nil, err
	}
	return &MessageResult{Message: fmt.Sprintf("已记录 %d 个定位点", len(rows))}, nil
}

// taskPayload reuses the A 段 read surface so every fulfilment write returns exactly what
// GET /caregiver/orders/:id returns after the write.
func (s *CaregiverFulfillmentService) taskPayload(ctx context.Context, cgID, orderID string) (*CaregiverTaskDTO, error) {
	return s.tasks.taskDetail(ctx, cgID, orderID, clock.NowMillis())
}
