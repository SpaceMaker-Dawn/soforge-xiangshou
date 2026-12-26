import { useCallback, useEffect, useState } from "react";
import type { OrderDetail, OrderListItem, OrderListResult, OverviewDTO } from "@guard-care/contracts";
import { canDispatchRole, isDispatchOverdue } from "@guard-care/domain-rules";
import { SoAlert, SoButton, SoCard, message } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { OrderDetailModal } from "../../components/order/OrderDetailModal";
import { OrderTable } from "../../components/order/OrderTable";
import { AssignOrderModal, type AssignSubmit } from "../orders/components/AssignOrderModal";
import { DispatchSummary } from "./components/DispatchSummary";

export function DispatchPage() {
  const { user } = useAuth();
  const canDispatch = canDispatchRole(user?.roleCode);

  const [items, setItems] = useState<OrderListItem[]>([]);
  const [overview, setOverview] = useState<OverviewDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [detail, setDetail] = useState<{ open: boolean; loading: boolean; error: string; data: OrderDetail | null }>({
    open: false,
    loading: false,
    error: "",
    data: null,
  });
  const [assignOrder, setAssignOrder] = useState<OrderListItem | null>(null);
  const [assignSubmitting, setAssignSubmitting] = useState(false);
  const [assignError, setAssignError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [paid, dispatching, overviewRes] = await Promise.all([
        api.get<OrderListResult>("/admin/orders", { query: { status: "PAID", limit: 50 } }),
        api.get<OrderListResult>("/admin/orders", { query: { status: "DISPATCHING", limit: 50 } }),
        api.get<OverviewDTO>("/admin/dashboard/overview").catch(() => null),
      ]);
      const merged = new Map<string, OrderListItem>();
      for (const o of [...paid.items, ...dispatching.items]) merged.set(o.id, o);
      const queue = [...merged.values()].sort((a, b) => a.createdAt - b.createdAt);
      setItems(queue);
      if (overviewRes) setOverview(overviewRes);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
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

  async function handleAssignSubmit(input: AssignSubmit) {
    if (!assignOrder) return;
    setAssignSubmitting(true);
    setAssignError("");
    try {
      await api.post<OrderDetail>(`/admin/orders/${assignOrder.id}/assign`, {
        caregiverId: input.caregiverId,
        reason: input.reason || undefined,
      });
      message.success("指派成功，已向陪护员发起 90 秒邀约");
      setAssignOrder(null);
      void load();
    } catch (e) {
      setAssignError(errorMessage(e));
    } finally {
      setAssignSubmitting(false);
    }
  }

  const overdueCount = items.filter((o) => isDispatchOverdue(o.createdAt, o.status, Date.now())).length;

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">值守工作台 · Dispatch</div>
          <h1>派单调度</h1>
          <p>
            待派单队列按创建时间升序（越早越靠前）；指派前服务端做上岗资格硬校验，并向陪护员发起 90 秒邀约；
            超过 5 分钟未指派标记超时告警。
          </p>
        </div>
        <SoButton variant="secondary" loading={loading} onClick={() => void load()}>
          刷新队列
        </SoButton>
      </div>

      {error && (
        <SoAlert
          type="error"
          title="派单队列加载失败"
          description={error}
          action={
            <SoButton size="small" variant="ghost" onClick={() => void load()}>
              重试
            </SoButton>
          }
        />
      )}

      <DispatchSummary overview={overview} queueCount={items.length} overdueCount={overdueCount} />

      {!canDispatch && (
        <SoAlert
          type="info"
          title="当前身份为只读"
          description="指派 / 改派需运营（dispatcher）、经理或超管执行（Casbin 路由权限 + 应用层县区数据范围双重校验）。"
        />
      )}

      <SoCard title="待派单队列" description="支付完成（PAID）与派单中（DISPATCHING）订单；点击订单号查看详情与时间线。">
        <OrderTable
          items={items}
          loading={loading}
          hasMore={false}
          onOpenDetail={(row) => void openDetail(row)}
          canDispatch={canDispatch}
          onAssign={(row) => {
            setAssignError("");
            setAssignOrder(row);
          }}
        />
      </SoCard>

      <OrderDetailModal
        open={detail.open}
        detail={detail.data}
        loading={detail.loading}
        error={detail.error}
        onClose={() => setDetail({ open: false, loading: false, error: "", data: null })}
      />

      <AssignOrderModal
        open={Boolean(assignOrder)}
        mode="assign"
        order={assignOrder}
        submitting={assignSubmitting}
        error={assignError}
        onClose={() => setAssignOrder(null)}
        onSubmit={(input) => void handleAssignSubmit(input)}
      />
    </div>
  );
}
