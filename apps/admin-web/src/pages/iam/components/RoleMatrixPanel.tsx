import { useMemo } from "react";
import { SoTable, SoTag, type SoTableColumn } from "soforge-design";

interface MatrixRow {
  action: string;
  platform_admin: boolean;
  county_manager: boolean;
  dispatcher: boolean;
  finance: boolean;
  customer_service: boolean;
  ops_read: boolean;
}

const ROWS: MatrixRow[] = [
  { action: "查看本县订单与时间线", platform_admin: true, county_manager: true, dispatcher: true, finance: true, customer_service: true, ops_read: true },
  { action: "指派 / 改派陪护员", platform_admin: true, county_manager: true, dispatcher: true, finance: false, customer_service: false, ops_read: false },
  { action: "建事故工单 / 冻结结算", platform_admin: true, county_manager: true, dispatcher: true, finance: false, customer_service: true, ops_read: false },
  { action: "发起退款 / 登记打款回单", platform_admin: true, county_manager: true, dispatcher: false, finance: true, customer_service: false, ops_read: false },
  { action: "审核 / 暂停陪护员", platform_admin: true, county_manager: true, dispatcher: false, finance: false, customer_service: false, ops_read: false },
  { action: "发布价目表 / 合同模板", platform_admin: true, county_manager: true, dispatcher: false, finance: false, customer_service: false, ops_read: false },
  { action: "管理员工账号与角色（staff-users）", platform_admin: true, county_manager: false, dispatcher: false, finance: false, customer_service: false, ops_read: false },
  { action: "查看经营概览", platform_admin: true, county_manager: true, dispatcher: true, finance: true, customer_service: true, ops_read: true },
];

function cell(v: boolean) {
  return v ? <SoTag tone="success" size="small">允许</SoTag> : <span className="cell-dash">—</span>;
}

export function RoleMatrixPanel() {
  const columns = useMemo<SoTableColumn<MatrixRow>[]>(
    () => [
      { title: "关键操作", dataIndex: "action", width: 250 },
      { title: "超管 platform_admin", dataIndex: "platform_admin", align: "center", render: (v) => cell(Boolean(v)) },
      { title: "经理 county_manager", dataIndex: "county_manager", align: "center", render: (v) => cell(Boolean(v)) },
      { title: "运营 dispatcher", dataIndex: "dispatcher", align: "center", render: (v) => cell(Boolean(v)) },
      { title: "财务 finance", dataIndex: "finance", align: "center", render: (v) => cell(Boolean(v)) },
      { title: "客服 customer_service", dataIndex: "customer_service", align: "center", render: (v) => cell(Boolean(v)) },
      { title: "只读底座 ops_read", dataIndex: "ops_read", align: "center", render: (v) => cell(Boolean(v)) },
    ],
    [],
  );
  return (
    <div>
      <SoTable<MatrixRow> rowKey="action" columns={columns} data={ROWS} size="small" minWidth={980} />
      <p className="panel-note">
        摘要以 <code>config/casbin/policy.csv</code> 为准 · 默认拒绝；路由级权限由 Casbin 中间件执行，县区数据范围与资源归属由应用层 DataScope 再校验。ops_read 为各管理身份继承的只读底座，不单独作为登录身份。
      </p>
    </div>
  );
}
