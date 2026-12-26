import type { OrderListItem } from "@guard-care/contracts";
import { ASSIGNMENT_STATUS_LABELS } from "@guard-care/contracts";
import { formatTimeShort, formatYuan, isDispatchOverdue } from "@guard-care/domain-rules";
import { SoButton, SoTable, SoTag, type SoTableColumn } from "soforge-design";
import { OrderStatusTag } from "./OrderStatusTag";

interface Props {
  items: OrderListItem[];
  loading: boolean;
  hasMore: boolean;
  onLoadMore?: () => void;
  onOpenDetail: (row: OrderListItem) => void;
  canDispatch: boolean;
  onAssign?: (row: OrderListItem) => void;
  onReassign?: (row: OrderListItem) => void;
}

export function OrderTable({ items, loading, hasMore, onLoadMore, onOpenDetail, canDispatch, onAssign, onReassign }: Props) {
  const now = Date.now();
  const columns: SoTableColumn<OrderListItem>[] = [
    {
      title: "订单 / 县区",
      dataIndex: "orderNo",
      width: 200,
      render: (_v, row) => (
        <button type="button" className="order-link" onClick={() => onOpenDetail(row)}>
          <span className="cell-main mono">{row.orderNo}</span>
          <span className="cell-sub">{row.countyName || row.countyId.slice(0, 10) + "…"}</span>
        </button>
      ),
    },
    {
      title: "服务",
      dataIndex: "skuName",
      width: 190,
      render: (_v, row) => (
        <div>
          <div className="cell-main">{row.skuName}</div>
          <div className="cell-sub mono">{row.skuCode} · {row.category}</div>
        </div>
      ),
    },
    {
      title: "预约时段",
      dataIndex: "scheduledStartAt",
      width: 190,
      render: (_v, row) => (
        <span className="mono cell-sub">
          {formatTimeShort(row.scheduledStartAt)} ~ {formatTimeShort(row.scheduledEndAt)}
        </span>
      ),
    },
    {
      title: "金额",
      dataIndex: "totalCents",
      width: 120,
      align: "right",
      render: (_v, row) => (
        <div>
          <div className="cell-main mono">{formatYuan(row.totalCents)}</div>
          <div className="cell-sub mono">{formatYuan(row.paidCents)}</div>
        </div>
      ),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 190,
      render: (_v, row) => (
        <div className="order-status-cell">
          <OrderStatusTag status={row.status} />
          {isDispatchOverdue(row.createdAt, row.status, now) && (
            <SoTag tone="danger" size="small" dot>超时 &gt;5min</SoTag>
          )}
        </div>
      ),
    },
    {
      title: "派单",
      dataIndex: "caregiverName",
      width: 180,
      render: (_v, row) => {
        if (!row.caregiverId) return <span className="cell-dash">待指派</span>;
        const extra: string[] = [];
        if (row.assignmentStatus === "OFFERED" && row.assignmentExpiresAt > now) {
          extra.push(`邀约剩 ${Math.max(1, Math.ceil((row.assignmentExpiresAt - now) / 1000))}s`);
        }
        if (row.assignmentStatus && row.assignmentStatus !== "OFFERED") {
          extra.push(ASSIGNMENT_STATUS_LABELS[row.assignmentStatus] ?? row.assignmentStatus);
        }
        return (
          <div>
            <div className="cell-main">{row.caregiverName}</div>
            {extra.length > 0 && <div className="cell-sub">{extra.join(" · ")}</div>}
          </div>
        );
      },
    },
    {
      title: "操作",
      dataIndex: "id",
      width: 200,
      align: "right",
      render: (_v, row) => {
        const assignEnabled = canDispatch && Boolean(onAssign) && (row.status === "PAID" || row.status === "DISPATCHING");
        const reassignEnabled = canDispatch && Boolean(onReassign) && (row.status === "ASSIGNED" || row.status === "ACCEPTED");
        return (
          <div className="order-row-actions">
            {assignEnabled && (
              <SoButton size="small" variant="secondary" onClick={() => onAssign?.(row)}>
                指派
              </SoButton>
            )}
            {reassignEnabled && (
              <SoButton size="small" variant="secondary" onClick={() => onReassign?.(row)}>
                改派
              </SoButton>
            )}
            <SoButton size="small" variant="ghost" onClick={() => onOpenDetail(row)}>
              详情
            </SoButton>
          </div>
        );
      },
    },
  ];

  return (
    <div>
      <SoTable<OrderListItem>
        rowKey="id"
        columns={columns}
        data={items}
        loading={loading}
        emptyText="没有符合条件的订单"
        size="small"
        striped
        hover
        minWidth={1160}
      />
      {hasMore && (
        <div className="load-more">
          <SoButton variant="ghost" size="small" onClick={onLoadMore} loading={loading}>
            加载更多
          </SoButton>
        </div>
      )}
    </div>
  );
}
