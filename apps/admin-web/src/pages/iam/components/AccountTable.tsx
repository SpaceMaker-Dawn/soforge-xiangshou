import type { StaffItem } from "@guard-care/contracts";
import { roleLabel } from "@guard-care/contracts";
import { formatDateTime } from "@guard-care/domain-rules";
import { SoButton, SoTable, SoTag, type SoTableColumn } from "soforge-design";

interface Props {
  items: StaffItem[];
  loading: boolean;
  hasMore: boolean;
  onLoadMore: () => void;
  onOpenRole: (item: StaffItem) => void;
}

export function AccountTable({ items, loading, hasMore, onLoadMore, onOpenRole }: Props) {
  const columns: SoTableColumn<StaffItem>[] = [
    {
      title: "姓名 / 账号",
      dataIndex: "name",
      width: 180,
      render: (_v, row) => (
        <div>
          <div className="cell-main">
            {row.name}
            {row.isBuiltin && (
              <SoTag tone="warning" size="small" className="ml-4">
                内置超管 · 受保护
              </SoTag>
            )}
          </div>
          <div className="cell-sub mono">{row.username}</div>
          <div className="cell-sub">{row.email || "未绑定邮箱"}</div>
        </div>
      ),
    },
    {
      title: "管理身份（Casbin 角色）",
      dataIndex: "roleCode",
      width: 200,
      render: (_v, row) => (
        <div>
          <SoTag tone={row.roleCode === "platform_admin" ? "warning" : "primary"} size="small">
            {roleLabel(row.roleCode)}
          </SoTag>
          <div className="cell-sub mono">role:{row.roleCode}</div>
        </div>
      ),
    },
    {
      title: "县区范围",
      dataIndex: "countyId",
      width: 200,
      render: (_v, row) =>
        row.countyId ? (
          <span className="mono" title={row.countyId}>
            {row.countyId.slice(0, 10)}…
          </span>
        ) : (
          <span>全部县区（*）</span>
        ),
    },
    {
      title: "MFA",
      dataIndex: "mfaEnabled",
      width: 120,
      render: (_v, row) =>
        row.mfaEnabled ? (
          <SoTag tone="success" size="small">已开启</SoTag>
        ) : (
          <SoTag tone="default" size="small">待绑定</SoTag>
        ),
    },
    {
      title: "最近登录",
      dataIndex: "lastLoginAt",
      width: 170,
      render: (_v, row) => <span className="mono">{formatDateTime(row.lastLoginAt)}</span>,
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 90,
      render: (_v, row) => (
        <SoTag tone={row.status === "ACTIVE" ? "success" : "danger"} size="small">
          {row.status === "ACTIVE" ? "启用" : row.status}
        </SoTag>
      ),
    },
    {
      title: "操作",
      dataIndex: "id",
      width: 130,
      align: "right",
      render: (_v, row) =>
        row.isBuiltin ? (
          <span className="cell-sub">受保护</span>
        ) : (
          <SoButton size="small" variant="ghost" onClick={() => onOpenRole(row)}>
            调整角色
          </SoButton>
        ),
    },
  ];

  return (
    <div>
      <SoTable<StaffItem>
        rowKey="id"
        columns={columns}
        data={items}
        loading={loading}
        emptyText="暂无后台账号"
        striped
        hover
        minWidth={1040}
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
