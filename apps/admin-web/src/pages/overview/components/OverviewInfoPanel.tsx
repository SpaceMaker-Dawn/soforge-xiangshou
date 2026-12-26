import { SoAlert, SoCard, SoTable, SoTag } from "soforge-design";
import { SYSTEM_ACTORS } from "@guard-care/contracts";

const columns = [
  { title: "系统岗位码", dataIndex: "code", width: 140 },
  {
    title: "日志显示名",
    dataIndex: "name",
    width: 160,
    render: (_: unknown, row: (typeof SYSTEM_ACTORS)[number]) => <span className="mono">{row.name}</span>,
  },
];

export function OverviewInfoPanel() {
  return (
    <div className="overview-panels">
      <SoCard title="本迭代已接通（认证闭环）" description="Go 后端 + PostgreSQL + Redis + Casbin，真实读写。">
        <ul className="plain-list">
          <li>员工登录：账号密码 + 图形验证码 → MFA 6 位动态码（首次绑定向导）</li>
          <li>会话：access 15 分钟、refresh 168 小时轮换，可吊销（登出 / 改密 / 重置密码）</li>
          <li>找回密码三步：验证账号 → 短信验证 → 设置新密码（dev 环境回显验证码）</li>
          <li>账号与权限：超管查看 / 新建账号、调整角色；内置超管受保护</li>
          <li>审计与概览：只追加审计日志（含 SYSTEM 岗位）、经营概览实时统计</li>
        </ul>
        <SoAlert
          type="info"
          title="业务模块占位"
          description="订单工作台、派单调度、陪护员与资质、结算对账、事故工单、合作方、价目表、合同与模板已挂路由与侧栏入口，业务接口待对应模块落码后接入。"
        />
      </SoCard>
      <SoCard title="系统身份（SYSTEM）" description="与员工账号同构的操作者身份，但不可登录、不进 Casbin；自动动作落日志时记录「系统 · 岗位名」。">
        <SoTable rowKey="code" columns={columns} data={[...SYSTEM_ACTORS]} size="small" />
        <div className="card-foot-note">
          <SoTag tone="warning" size="small">安全红线</SoTag>
          强制完成、人工审核通过、退款审批、发布价目表/合同、角色调整不得以 SYSTEM 代替。
        </div>
      </SoCard>
    </div>
  );
}
