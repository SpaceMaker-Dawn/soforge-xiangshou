import type { AuditLogItem } from "@guard-care/contracts";
import { formatDateTime } from "@guard-care/domain-rules";
import { SoButton, SoTable, SoTag, type SoTableColumn } from "soforge-design";

const toneByType: Record<string, "primary" | "success" | "warning" | "info" | "default"> = {
  STAFF: "primary",
  CUSTOMER: "info",
  CAREGIVER: "success",
  SYSTEM: "warning",
};

export function actorLabel(item: AuditLogItem): string {
  if (item.actorType === "SYSTEM") return `系统 · ${item.actorName || item.actorId}`;
  return item.actorName || item.actorId;
}

interface Props {
  items: AuditLogItem[];
  loading: boolean;
  hasMore: boolean;
  onLoadMore: () => void;
}

export function AuditTable({ items, loading, hasMore, onLoadMore }: Props) {
  const columns: SoTableColumn<AuditLogItem>[] = [
    {
      title: "时间（Asia/Shanghai）",
      dataIndex: "createdAt",
      width: 165,
      render: (_v, row) => <span className="mono">{formatDateTime(row.createdAt)}</span>,
    },
    {
      title: "操作人",
      dataIndex: "actorName",
      width: 170,
      render: (_v, row) => (
        <div>
          <div className="cell-main">{actorLabel(row)}</div>
          <div className="cell-sub mono">{row.actorId}</div>
        </div>
      ),
    },
    {
      title: "身份类型",
      dataIndex: "actorType",
      width: 110,
      render: (_v, row) => (
        <SoTag tone={toneByType[row.actorType] ?? "default"} size="small" mono>
          {row.actorType}
        </SoTag>
      ),
    },
    {
      title: "动作",
      dataIndex: "action",
      width: 210,
      render: (_v, row) => <span className="mono">{row.action}</span>,
    },
    {
      title: "对象",
      dataIndex: "resource",
      width: 190,
      render: (_v, row) => (
        <div>
          <div className="cell-main mono">{row.resource}</div>
          <div className="cell-sub mono">{row.resourceId || "—"}</div>
        </div>
      ),
    },
    {
      title: "来源",
      dataIndex: "requestId",
      width: 190,
      render: (_v, row) => (
        <div>
          <div className="cell-sub mono">{row.ip || "—"}</div>
          <div className="cell-sub mono" title={row.requestId}>{row.requestId ? `${row.requestId.slice(0, 12)}…` : "—"}</div>
        </div>
      ),
    },
    {
      title: "详情",
      dataIndex: "detail",
      width: 220,
      render: (_v, row) => {
        const text = JSON.stringify(row.detail ?? {});
        return (
          <span className="cell-sub mono" title={text}>
            {text.length > 42 ? `${text.slice(0, 42)}…` : text}
          </span>
        );
      },
    },
  ];

  return (
    <div>
      <SoTable<AuditLogItem>
        rowKey="id"
        columns={columns}
        data={items}
        loading={loading}
        emptyText="暂无审计记录"
        size="small"
        striped
        minWidth={1220}
      />
      {hasMore && (
        <div className="load-more">
          <SoButton variant="ghost" size="small" loading={loading} onClick={onLoadMore}>
            加载更多
          </SoButton>
        </div>
      )}
    </div>
  );
}
