import { useCallback, useEffect, useState } from "react";
import { SoAlert, SoButton, SoCard, SoField, SoInput, SoModal, SoSelect, SoTable, SoTag, message, type SoTableColumn } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { APP_CONFIG } from "../../config";
import { ErrorAlert, PageHead, formatDate, labelOf, statusTone } from "./shared";

interface CredentialItem {
  id: string;
  type: string;
  numberMasked?: string;
  issuer?: string;
  level?: string;
  note: string;
  verified: boolean;
  verifiedAt: number;
  expiresAt: number;
  status: string;
}

interface CaregiverItem {
  id: string;
  name: string;
  countyId: string;
  status: string;
  rating: number;
  completedOrders: number;
  credentials: { type: string; verified: boolean; expiresAt: number }[];
}

interface CaregiverProfile {
  id: string;
  name: string;
  phoneMasked: string;
  countyId: string;
  status: string;
  rating: number;
  completedOrders: number;
  credentials: CredentialItem[];
  account: { status: string; lastLoginAt: number };
  createdAt: number;
}

interface ExpiringItem {
  source: string;
  ownerId: string;
  ownerName: string;
  type: string;
  expiresAt: number;
  daysLeft: number;
  expired: boolean;
}

const CRED_TYPES = [
  { label: "健康证", value: "HEALTH_CERT" },
  { label: "岗前培训", value: "TRAINING_PASS" },
  { label: "医疗护理员证", value: "CARE_AIDE_LEVEL" },
  { label: "保险", value: "INSURANCE" },
];

export function CaregiversPage() {
  const [items, setItems] = useState<CaregiverItem[]>([]);
  const [expiring, setExpiring] = useState<ExpiringItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [statusFilter, setStatusFilter] = useState("");

  const [profile, setProfile] = useState<CaregiverProfile | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState("");

  const [createOpen, setCreateOpen] = useState(false);
  const [createForm, setCreateForm] = useState({ name: "", phone: "", countyId: APP_CONFIG.defaultCountyId });
  const [createError, setCreateError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const [credType, setCredType] = useState("HEALTH_CERT");
  const [credExpires, setCredExpires] = useState("");
  const [credNote, setCredNote] = useState("");

  const [actionTarget, setActionTarget] = useState<{ id: string; name: string; action: string } | null>(null);
  const [actionReason, setActionReason] = useState("");
  const [actionError, setActionError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await api.get<{ items: CaregiverItem[] }>("/admin/caregivers", {
        query: { limit: 100, status: statusFilter || undefined },
      });
      setItems(res.items || []);
      const exp = await api.get<{ items: ExpiringItem[] }>("/admin/compliance/expiring", { query: { days: 30 } });
      setExpiring((exp.items || []).filter((e) => e.source === "CAREGIVER_CREDENTIAL"));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [statusFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  async function openProfile(id: string) {
    setDetailLoading(true);
    setDetailError("");
    setProfile(null);
    try {
      const p = await api.get<CaregiverProfile>(`/admin/caregivers/${id}`);
      setProfile(p);
    } catch (e) {
      setDetailError(errorMessage(e));
    } finally {
      setDetailLoading(false);
    }
  }

  async function refreshProfile(id: string) {
    try {
      const p = await api.get<CaregiverProfile>(`/admin/caregivers/${id}`);
      setProfile(p);
    } catch (e) {
      setDetailError(errorMessage(e));
    }
    void load();
  }

  async function submitCreate() {
    setSubmitting(true);
    setCreateError("");
    try {
      await api.post("/admin/caregivers", {
        name: createForm.name.trim(),
        phone: createForm.phone.trim(),
        countyId: createForm.countyId.trim(),
      });
      message.success("已创建陪护员（待入驻审核）");
      setCreateOpen(false);
      setCreateForm({ name: "", phone: "", countyId: APP_CONFIG.defaultCountyId });
      void load();
    } catch (e) {
      setCreateError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  async function verifyCaregiver(id: string, decision: "APPROVE" | "REJECT") {
    try {
      await api.post(`/admin/caregivers/${id}/verify`, { decision, reason: decision === "REJECT" ? "资料不完整" : "" });
      message.success(decision === "APPROVE" ? "入驻审核已通过" : "已驳回");
      void refreshProfile(id);
    } catch (e) {
      setDetailError(errorMessage(e));
    }
  }

  async function registerCredential(id: string) {
    const ts = credExpires ? new Date(credExpires + "T23:59:59+08:00").getTime() : NaN;
    if (!credExpires || Number.isNaN(ts)) {
      setDetailError("请按 YYYY-MM-DD 填写证照有效期");
      return;
    }
    try {
      await api.post(`/admin/caregivers/${id}/credentials`, {
        type: credType,
        note: credNote,
        expiresAt: ts,
      });
      message.success("证照已登记，等待人审");
      setCredExpires("");
      setCredNote("");
      void refreshProfile(id);
    } catch (e) {
      setDetailError(errorMessage(e));
    }
  }

  async function verifyCredential(id: string, credentialId: string, decision: "APPROVE" | "REJECT", expiresAt: number) {
    try {
      await api.post(`/admin/caregivers/${id}/credentials/${credentialId}/verify`, {
        decision,
        expiresAt: decision === "APPROVE" ? Math.max(expiresAt, Date.now() + 86400000) : 0,
        reason: decision === "REJECT" ? "证照信息不清晰" : "",
      });
      message.success(decision === "APPROVE" ? "资质已通过核验" : "已驳回该资质");
      void refreshProfile(id);
    } catch (e) {
      setDetailError(errorMessage(e));
    }
  }

  async function submitAction() {
    if (!actionTarget) return;
    if (!actionReason.trim()) {
      setActionError("请填写操作原因");
      return;
    }
    setSubmitting(true);
    setActionError("");
    try {
      await api.post(`/admin/caregivers/${actionTarget.id}/suspend`, { action: actionTarget.action, reason: actionReason.trim() });
      message.success("操作已生效");
      const id = actionTarget.id;
      setActionTarget(null);
      setActionReason("");
      void refreshProfile(id);
    } catch (e) {
      setActionError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  const columns: SoTableColumn<CaregiverItem>[] = [
    {
      title: "陪护员",
      dataIndex: "name",
      width: 180,
      render: (_v, row) => (
        <button type="button" className="order-link" onClick={() => void openProfile(row.id)}>
          <span className="cell-main">{row.name}</span>
          <span className="cell-sub mono">{row.id.slice(0, 12)}…</span>
        </button>
      ),
    },
    { title: "县区", dataIndex: "countyId", width: 150, render: (_v, row) => <span className="mono cell-sub">{row.countyId.slice(0, 12)}…</span> },
    { title: "状态", dataIndex: "status", width: 130, render: (_v, row) => <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag> },
    {
      title: "证照",
      dataIndex: "credentials",
      render: (_v, row) => (
        <div className="order-status-cell">
          {(row.credentials || []).length === 0 && <span className="cell-dash">未登记</span>}
          {(row.credentials || []).map((c, i) => (
            <SoTag key={i} tone={c.verified && c.expiresAt > Date.now() ? "success" : c.expiresAt > 0 && c.expiresAt <= Date.now() ? "danger" : "warning"} size="small">
              {c.type} {formatDate(c.expiresAt)}
            </SoTag>
          ))}
        </div>
      ),
    },
    { title: "评分", dataIndex: "rating", width: 80, align: "right", render: (_v, row) => <span className="mono">{row.rating}</span> },
    { title: "完成单量", dataIndex: "completedOrders", width: 90, align: "right", render: (_v, row) => <span className="mono">{row.completedOrders}</span> },
    {
      title: "操作",
      dataIndex: "id",
      width: 140,
      align: "right",
      render: (_v, row) => (
        <SoButton size="small" variant="ghost" onClick={() => void openProfile(row.id)}>
          档案
        </SoButton>
      ),
    },
  ];

  return (
    <div className="page">
      <PageHead
        kicker="供给与准入"
        title="陪护员与资质"
        desc="在册陪护员、证照有效期与人工资质审核；证照过期自动停止派单，人工不可绕过。"
        actions={
          <>
            <SoButton variant="ghost" onClick={() => void load()}>刷新</SoButton>
            <SoButton variant="primary" onClick={() => { setCreateError(""); setCreateOpen(true); }}>新增陪护员</SoButton>
          </>
        }
      />
      <ErrorAlert error={error} />
      {expiring.length > 0 && (
        <SoAlert
          type="warning"
          title={`${expiring.length} 张证照 30 天内到期或已过期`}
          description={expiring.slice(0, 4).map((e) => `${e.ownerName} · ${e.type} · ${formatDate(e.expiresAt)}${e.expired ? "（已过期）" : ""}`).join("；")}
        />
      )}
      <SoCard
        title="陪护员列表"
        extra={
          <div style={{ minWidth: 160 }}>
            <SoSelect
              options={[
                { label: "全部状态", value: "" },
                { label: "待入驻审核", value: "ONBOARDING" },
                { label: "生效/可接单", value: "ACTIVE" },
                { label: "已暂停", value: "SUSPENDED" },
                { label: "已拉黑", value: "BLACKLISTED" },
              ]}
              value={statusFilter}
              onValueChange={(v) => setStatusFilter(String(v ?? ""))}
            />
          </div>
        }
      >
        <SoTable<CaregiverItem> rowKey="id" columns={columns} data={items} loading={loading} emptyText="暂无陪护员" size="small" striped hover minWidth={980} />
      </SoCard>

      <SoModal open={createOpen} onOpenChange={setCreateOpen} title="新增陪护员（入驻）" size="default" showFooter={false}>
        <div className="modal-form">
          {createError && <SoAlert type="error" title="创建失败" description={createError} />}
          <SoField label="姓名" required>
            <SoInput value={createForm.name} onValueChange={(v) => setCreateForm((f) => ({ ...f, name: v }))} placeholder="真实姓名" />
          </SoField>
          <SoField label="手机号" required hint="同时生成接单账号（待激活），不设初始密码">
            <SoInput value={createForm.phone} onValueChange={(v) => setCreateForm((f) => ({ ...f, phone: v.replace(/\D/g, "").slice(0, 11) }))} placeholder="11 位手机号" />
          </SoField>
          <SoField label="所属县区 ID" required>
            <SoInput value={createForm.countyId} onValueChange={(v) => setCreateForm((f) => ({ ...f, countyId: v }))} placeholder="县区 ULID" />
          </SoField>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setCreateOpen(false)} disabled={submitting}>取消</SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void submitCreate()}>创建</SoButton>
          </div>
        </div>
      </SoModal>

      <SoModal open={Boolean(profile) || detailLoading || Boolean(detailError)} onOpenChange={(open) => { if (!open) { setProfile(null); setDetailError(""); } }} title="陪护员档案与资质" size="large" showFooter={false}>
        <div className="modal-form">
          {detailLoading && <div className="cell-sub">加载中…</div>}
          {detailError && <SoAlert type="error" title="操作失败" description={detailError} />}
          {profile && (
            <>
              <div className="meta-strip">
                <span><b>{profile.name}</b> · {profile.phoneMasked || "手机号未登记"}</span>
                <span>状态：<b>{labelOf(profile.status)}</b></span>
                <span>账号：{labelOf(profile.account.status)}</span>
                <span>评分 {profile.rating} · 完成 {profile.completedOrders} 单</span>
              </div>
              {profile.status === "ONBOARDING" && (
                <div className="page-actions">
                  <SoButton variant="primary" size="small" onClick={() => void verifyCaregiver(profile.id, "APPROVE")}>入驻审核通过</SoButton>
                  <SoButton variant="ghost" size="small" onClick={() => void verifyCaregiver(profile.id, "REJECT")}>驳回</SoButton>
                </div>
              )}
              {profile.status === "ACTIVE" && (
                <div className="page-actions">
                  <SoButton variant="ghost" size="small" onClick={() => { setActionTarget({ id: profile.id, name: profile.name, action: "SUSPEND" }); setActionReason(""); setActionError(""); }}>暂停接单</SoButton>
                  <SoButton variant="ghost" size="small" onClick={() => { setActionTarget({ id: profile.id, name: profile.name, action: "BLACKLIST" }); setActionReason(""); setActionError(""); }}>拉黑</SoButton>
                </div>
              )}
              {profile.status === "SUSPENDED" && (
                <div className="page-actions">
                  <SoButton variant="primary" size="small" onClick={() => { setActionTarget({ id: profile.id, name: profile.name, action: "RESUME" }); setActionReason(""); setActionError(""); }}>恢复接单</SoButton>
                  <SoButton variant="ghost" size="small" onClick={() => { setActionTarget({ id: profile.id, name: profile.name, action: "BLACKLIST" }); setActionReason(""); setActionError(""); }}>拉黑</SoButton>
                </div>
              )}
              <SoCard title="证照与资质">
                <SoTable<CredentialItem>
                  rowKey="id"
                  size="small"
                  data={profile.credentials || []}
                  emptyText="暂未登记证照"
                  columns={[
                    { title: "类型", dataIndex: "type", width: 160 },
                    { title: "有效期", dataIndex: "expiresAt", width: 120, render: (_v, r) => <span className="mono">{formatDate(r.expiresAt)}</span> },
                    { title: "状态", dataIndex: "status", width: 110, render: (_v, r) => <SoTag tone={statusTone(r.status)} size="small">{labelOf(r.status)}</SoTag> },
                    {
                      title: "审核",
                      dataIndex: "id",
                      render: (_v, r) =>
                        r.verified ? (
                          <span className="cell-sub">已核验</span>
                        ) : (
                          <div className="order-row-actions">
                            <SoButton size="small" variant="secondary" onClick={() => void verifyCredential(profile.id, r.id, "APPROVE", r.expiresAt)}>通过</SoButton>
                            <SoButton size="small" variant="ghost" onClick={() => void verifyCredential(profile.id, r.id, "REJECT", 0)}>驳回</SoButton>
                          </div>
                        ),
                    },
                  ]}
                />
                <div className="form-grid-2" style={{ marginTop: 12 }}>
                  <SoField label="登记证照类型">
                    <SoSelect options={CRED_TYPES} value={credType} onValueChange={(v) => setCredType(String(v ?? "HEALTH_CERT"))} />
                  </SoField>
                  <SoField label="有效期至">
                    <SoInput value={credExpires} onValueChange={setCredExpires} placeholder="YYYY-MM-DD" />
                  </SoField>
                  <SoField label="备注">
                    <SoInput value={credNote} onValueChange={setCredNote} placeholder="可选" />
                  </SoField>
                  <div style={{ display: "flex", alignItems: "flex-end" }}>
                    <SoButton variant="secondary" onClick={() => void registerCredential(profile.id)}>登记证照（待人审）</SoButton>
                  </div>
                </div>
              </SoCard>
            </>
          )}
        </div>
      </SoModal>

      <SoModal open={Boolean(actionTarget)} onOpenChange={(open) => { if (!open) setActionTarget(null); }} title={actionTarget ? `${actionTarget.action === "RESUME" ? "恢复接单" : actionTarget.action === "BLACKLIST" ? "拉黑" : "暂停接单"} · ${actionTarget.name}` : ""} size="default" showFooter={false}>
        <div className="modal-form">
          {actionError && <SoAlert type="error" title="操作失败" description={actionError} />}
          <SoField label="操作原因" required>
            <SoInput value={actionReason} onValueChange={setActionReason} placeholder="写入审计日志" />
          </SoField>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setActionTarget(null)} disabled={submitting}>取消</SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void submitAction()}>确认</SoButton>
          </div>
        </div>
      </SoModal>
    </div>
  );
}
