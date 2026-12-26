import { useCallback, useEffect, useState } from "react";
import type { OrderDetail, OrderListItem, OrderListResult } from "@guard-care/contracts";
import { canDispatchRole, canForceCompleteRole } from "@guard-care/domain-rules";
import { SoAlert, SoButton, SoCard, message } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { OrderDetailModal } from "../../components/order/OrderDetailModal";
import { OrderTable } from "../../components/order/OrderTable";
import { AssignOrderModal, type AssignMode, type AssignSubmit } from "./components/AssignOrderModal";
import { ForceCompleteModal } from "./components/ForceCompleteModal";
import { OrderFilterBar } from "./components/OrderFilterBar";

interface DetailState {
  open: boolean;
  loading: boolean;
  error: string;
  data: OrderDetail | null;
}

const IDLE_DETAIL: DetailState = { open: false, loading: false, error: "", data: null };

export function OrdersPage() {
  const { user } = useAuth();
  const canDispatch = canDispatchRole(user?.roleCode);
  const canForce = canForceCompleteRole(user?.roleCode);

  const [status, setStatus] = useState("ALL");
  const [overdue, setOverdue] = useState(false);
  const [items, setItems] = useState<OrderListItem[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [detail, setDetail] = useState<DetailState>(IDLE_DETAIL);
  const [action, setAction] = useState<{ mode: AssignMode; order: OrderListItem } | null>(null);
  const [actionSubmitting, setActionSubmitting] = useState(false);
  const [actionError, setActionError] = useState("");
  const [forceTarget, setForceTarget] = useState<OrderListItem | null>(null);
  const [forceSubmitting, setForceSubmitting] = useState(false);
  const [forceError, setForceError] = useState("");

  const load = useCallback(
    async (append: boolean, cursor?: string) => {
      setLoading(true);
      setError("");
      try {
        const res = await api.get<OrderListResult>("/admin/orders", {
          query: {
            limit: 20,
            status: status === "ALL" ? undefined : status,
            overdue: overdue ? "1" : undefined,
            cursor: append ? cursor : undefined,
          },
        });
        setItems((prev) => (append ? [...prev, ...res.items] : res.items));
        setNextCursor(res.nextCursor);
        setHasMore(res.hasMore);
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        setLoading(false);
      }
    },
    [status, overdue],
  );

  useEffect(() => {
    void load(false);
  }, [load]);

  async function openDetail(row: OrderListItem) {
    setDetail({ open: true, loading: true, error: "", data: null });
    try {
      const data = await api.get<OrderDetail>(`/admin/orders/${row.id}`);
      setDetail({ open: true, loading: false, error: "", data });
    } catch (e) {
      setDetail({ open: true, loading: false, error: errorMessage(e), data: null });
    }
  }

  function openAction(mode: AssignMode, order: OrderListItem) {
    setDetail((prev) => ({ ...prev, open: false }));
    setActionError("");
    setAction({ mode, order });
  }

  function openForce(order: OrderListItem) {
    setDetail((prev) => ({ ...prev, open: false }));
    setForceError("");
    setForceTarget(order);
  }

  async function handleActionSubmit(input: AssignSubmit) {
    if (!action) return;
    setActionSubmitting(true);
    setActionError("");
    try {
      const path = `/admin/orders/${action.order.id}/${action.mode}`;
      const body =
        action.mode === "assign"
          ? { caregiverId: input.caregiverId, reason: input.reason || undefined }
          : { caregiverId: input.caregiverId || undefined, reason: input.reason };
      await api.post<OrderDetail>(path, body);
      message.success(action.mode === "assign" ? "指派成功，已向陪护员发起 90 秒邀约" : "改派成功");
      setAction(null);
      void load(false);
    } catch (e) {
      setActionError(errorMessage(e));
    } finally {
      setActionSubmitting(false);
    }
  }

  async function handleForceSubmit(reason: string, confirm: boolean) {
    if (!forceTarget) return;
    setForceSubmitting(true);
    setForceError("");
    try {
      await api.post<OrderDetail>(`/admin/orders/${forceTarget.id}/force-complete`, { reason, confirm });
      message.success("订单已强制完成，写入了审计与状态日志");
      setForceTarget(null);
      void load(false);
    } catch (e) {
      setForceError(errorMessage(e));
    } finally {
      setForceSubmitting(false);
    }
  }

  const detailActions = detail.data ? (
    <div className="order-detail-actions">
      {canDispatch && (detail.data.status === "PAID" || detail.data.status === "DISPATCHING") && (
        <SoButton size="small" variant="secondary" onClick={() => openAction("assign", detail.data!)}>
          指派
        </SoButton>
      )}
      {canDispatch && (detail.data.status === "ASSIGNED" || detail.data.status === "ACCEPTED") && (
        <SoButton size="small" variant="secondary" onClick={() => openAction("reassign", detail.data!)}>
          改派 / 释放
        </SoButton>
      )}
      {canForce && (detail.data.status === "IN_SERVICE" || detail.data.status === "PENDING_CONFIRM") && (
        <SoButton size="small" variant="danger" onClick={() => openForce(detail.data!)}>
          强制完成
        </SoButton>
      )}
    </div>
  ) : undefined;

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">值守工作台 · Orders</div>
          <h1>订单工作台</h1>
          <p>
            全渠道订单与状态时间线；指派 / 改派需运营（经理、超管继承），强制完成仅经理与超管；
            数据范围按县区过滤，服务端二次校验。
          </p>
        </div>
      </div>

      {error && (
        <SoAlert
          type="error"
          title="订单列表加载失败"
          description={error}
          action={
            <SoButton size="small" variant="ghost" onClick={() => void load(false)}>
              重试
            </SoButton>
          }
        />
      )}

      <SoCard
        title="订单列表"
        description="按创建时间倒序（created_at DESC, id DESC）游标分页；点击订单号查看详情、快照与时间线。"
        extra={
          <OrderFilterBar
            status={status}
            overdue={overdue}
            loading={loading}
            total={items.length}
            onStatusChange={setStatus}
            onOverdueChange={setOverdue}
            onRefresh={() => void load(false)}
          />
        }
      >
        <OrderTable
          items={items}
          loading={loading}
          hasMore={hasMore}
          onLoadMore={() => void load(true, nextCursor)}
          onOpenDetail={(row) => void openDetail(row)}
          canDispatch={canDispatch}
          onAssign={(row) => openAction("assign", row)}
          onReassign={(row) => openAction("reassign", row)}
        />
      </SoCard>

      <OrderDetailModal
        open={detail.open}
        detail={detail.data}
        loading={detail.loading}
        error={detail.error}
        actions={detailActions}
        onClose={() => setDetail(IDLE_DETAIL)}
      />

      <AssignOrderModal
        open={Boolean(action)}
        mode={action?.mode ?? "assign"}
        order={action?.order ?? null}
        submitting={actionSubmitting}
        error={actionError}
        onClose={() => setAction(null)}
        onSubmit={(input) => void handleActionSubmit(input)}
      />

      <ForceCompleteModal
        open={Boolean(forceTarget)}
        order={forceTarget}
        submitting={forceSubmitting}
        error={forceError}
        onClose={() => setForceTarget(null)}
        onSubmit={(reason, confirm) => void handleForceSubmit(reason, confirm)}
      />
    </div>
  );
}
