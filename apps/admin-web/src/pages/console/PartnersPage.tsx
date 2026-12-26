import { useCallback, useEffect, useState } from "react";
import { SoAlert, SoButton, SoCard, SoField, SoInput, SoModal, SoSelect, SoTable, SoTag, message, type SoTableColumn } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { APP_CONFIG } from "../../config";
import { ErrorAlert, PageHead, formatDate, labelOf, statusTone } from "./shared";

interface PartnerRow {
  id: string;
  countyId: string;
  type: string;
  name: string;
  status: string;
  licenseSummary: string;
  keyLicenseType: string;
  keyLicenseExpiresAt: number;
  warning: boolean;
  createdAt: number;
}

interface LicenseItem {
  id: string;
  type: string;
  issuer: string;
  expiresAt: number;
  verified: boolean;
  status: string;
}

interface PartnerDetail extends PartnerRow {
  licenses: LicenseItem[];
  vehicles: { id: string; plateNo: string; vehicleType: string; transportCertNo: string; insuranceExpiresAt: number; status: string }[];
  drivers: { id: string; name: string; qualificationNo: string; qualifiedExpiresAt: number; status: string }[];
}

const TYPE_LABELS: Record<string, string> = { HOSPITAL: "医院", TRANSPORT: "合规车队", FOOD: "餐饮合作方", CARE_COMPANY: "护理公司" };
const LICENSE_OPTIONS = [
  { label: "医院书面准入协议", value: "HOSPITAL_ACCESS" },
  { label: "道路运输经营许可证", value: "ROAD_TRANSPORT_PERMIT" },
  { label: "食品经营许可证", value: "FOOD_BUSINESS_LICENSE" },
  { label: "营业执照", value: "BUSINESS_LICENSE" },
  { label: "车辆运输证", value: "VEHICLE_TRANSPORT_CERT" },
  { label: "驾驶员资格证", value: "DRIVER_QUALIFICATION" },
  { label: "保险", value: "INSURANCE" },
];

export function PartnersPage() {
  const [items, setItems] = useState<PartnerRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [detail, setDetail] = useState<PartnerDetail | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState({ countyId: APP_CONFIG.defaultCountyId, type: "HOSPITAL", name: "", contactName: "", contactPhone: "" });
  const [createError, setCreateError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const [licType, setLicType] = useState("HOSPITAL_ACCESS");
  const [licIssuer, setLicIssuer] = useState("");
  const [licExpires, setLicExpires] = useState("");

  const [vehicle, setVehicle] = useState({ plateNo: "", vehicleType: "", transportCertNo: "", insuranceExpiresAt: "" });
  const [driver, setDriver] = useState({ name: "", qualificationNo: "", qualifiedExpiresAt: "" });
  const [actionError, setActionError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await api.get<{ items: PartnerRow[] }>("/admin/partners", { query: { limit: 100, type: typeFilter || undefined } });
      setItems(res.items || []);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [typeFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  async function openDetail(id: string) {
    setActionError("");
    try {
      const d = await api.get<PartnerDetail>(`/admin/partners/${id}`);
      setDetail(d);
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function refreshDetail(id: string) {
    await openDetail(id);
    void load();
  }

  async function createPartner() {
    setSubmitting(true);
    setCreateError("");
    try {
      await api.post("/admin/partners", { ...form, name: form.name.trim() });
      message.success("合作方已创建（待登记并核验证照）");
      setCreateOpen(false);
      void load();
    } catch (e) {
      setCreateError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  async function registerLicense(id: string) {
    const ts = licExpires ? new Date(licExpires + "T23:59:59+08:00").getTime() : NaN;
    if (!licExpires || Number.isNaN(ts)) {
      setActionError("请按 YYYY-MM-DD 填写证照有效期");
      return;
    }
    try {
      await api.post(`/admin/partners/${id}/licenses`, { type: licType, issuer: licIssuer, expiresAt: ts });
      message.success("证照已登记，等待核验");
      setLicIssuer("");
      setLicExpires("");
      void refreshDetail(id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function verifyLicense(id: string, licenseId: string, decision: "APPROVE" | "REJECT", expiresAt: number) {
    try {
      await api.post(`/admin/partners/${id}/licenses/${licenseId}/verify`, {
        decision,
        expiresAt: decision === "APPROVE" ? Math.max(expiresAt, Date.now() + 86400000) : 0,
        reason: decision === "REJECT" ? "证照信息不完整" : "",
      });
      message.success(decision === "APPROVE" ? "证照已核验通过" : "已驳回");
      void refreshDetail(id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function changeStatus(id: string, action: "SUSPEND" | "RESUME" | "DISABLE") {
    try {
      await api.post(`/admin/partners/${id}/suspend`, { action, reason: action === "RESUME" ? "证照续期完成，恢复合作" : "运营人工处理" });
      message.success("状态已更新");
      void refreshDetail(id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function addVehicle(id: string) {
    const ts = vehicle.insuranceExpiresAt ? new Date(vehicle.insuranceExpiresAt + "T23:59:59+08:00").getTime() : NaN;
    if (!vehicle.plateNo.trim() || Number.isNaN(ts)) {
      setActionError("请填写车牌号与保险有效期（YYYY-MM-DD）");
      return;
    }
    try {
      await api.post(`/admin/partners/${id}/vehicles`, { ...vehicle, plateNo: vehicle.plateNo.trim().toUpperCase(), insuranceExpiresAt: ts });
      message.success("车辆已登记");
      setVehicle({ plateNo: "", vehicleType: "", transportCertNo: "", insuranceExpiresAt: "" });
      void refreshDetail(id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function addDriver(id: string) {
    const ts = driver.qualifiedExpiresAt ? new Date(driver.qualifiedExpiresAt + "T23:59:59+08:00").getTime() : NaN;
    if (!driver.name.trim() || Number.isNaN(ts)) {
      setActionError("请填写驾驶员姓名与资格有效期（YYYY-MM-DD）");
      return;
    }
    try {
      await api.post(`/admin/partners/${id}/drivers`, { ...driver, name: driver.name.trim(), qualifiedExpiresAt: ts });
      message.success("驾驶员已登记");
      setDriver({ name: "", qualificationNo: "", qualifiedExpiresAt: "" });
      void refreshDetail(id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  const columns: SoTableColumn<PartnerRow>[] = [
    {
      title: "合作方",
      dataIndex: "name",
      render: (_v, row) => (
        <button type="button" className="order-link" onClick={() => void openDetail(row.id)}>
          <span className="cell-main">{row.name}</span>
          <span className="cell-sub">{TYPE_LABELS[row.type] || row.type}</span>
        </button>
      ),
    },
    { title: "类型", dataIndex: "type", width: 120, render: (_v, row) => TYPE_LABELS[row.type] || row.type },
    { title: "证照", dataIndex: "licenseSummary", width: 200 },
    { title: "关键证照有效期", dataIndex: "keyLicenseExpiresAt", width: 140, render: (_v, row) => <span className="mono cell-sub">{formatDate(row.keyLicenseExpiresAt)}</span> },
    {
      title: "状态",
      dataIndex: "status",
      width: 160,
      render: (_v, row) => (
        <div className="order-status-cell">
          <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag>
          {row.warning && <SoTag tone="warning" size="small">需处理</SoTag>}
        </div>
      ),
    },
    {
      title: "操作",
      dataIndex: "id",
      width: 100,
      align: "right",
      render: (_v, row) => (
        <SoButton size="small" variant="ghost" onClick={() => void openDetail(row.id)}>档案</SoButton>
      ),
    },
  ];

  return (
    <div className="page">
      <PageHead
        kicker="供给与准入"
        title="合作方与准入"
        desc="医院书面准入、车队三证齐全、餐饮证照到期自动下架；证照到期自动停用，人工不可绕过。"
        actions={
          <>
            <SoButton variant="ghost" onClick={() => void load()}>刷新</SoButton>
            <SoButton variant="primary" onClick={() => { setCreateError(""); setCreateOpen(true); }}>新增合作方</SoButton>
          </>
        }
      />
      <ErrorAlert error={error} />
      <SoCard
        title="合作方列表"
        extra={
          <div style={{ minWidth: 160 }}>
            <SoSelect
              options={[
                { label: "全部类型", value: "" },
                { label: "医院", value: "HOSPITAL" },
                { label: "合规车队", value: "TRANSPORT" },
                { label: "餐饮合作方", value: "FOOD" },
                { label: "护理公司", value: "CARE_COMPANY" },
              ]}
              value={typeFilter}
              onValueChange={(v) => setTypeFilter(String(v ?? ""))}
            />
          </div>
        }
      >
        <SoTable<PartnerRow> rowKey="id" columns={columns} data={items} loading={loading} emptyText="暂无合作方" size="small" striped hover minWidth={900} />
      </SoCard>

      <SoModal open={createOpen} onOpenChange={setCreateOpen} title="新增合作方" size="default" showFooter={false}>
        <div className="modal-form">
          {createError && <SoAlert type="error" title="创建失败" description={createError} />}
          <div className="form-grid-2">
            <SoField label="所属县区 ID" required>
              <SoInput value={form.countyId} onValueChange={(v) => setForm((f) => ({ ...f, countyId: v }))} />
            </SoField>
            <SoField label="类型" required>
              <SoSelect options={Object.entries(TYPE_LABELS).map(([value, label]) => ({ label, value }))} value={form.type} onValueChange={(v) => setForm((f) => ({ ...f, type: String(v ?? "HOSPITAL") }))} />
            </SoField>
            <SoField label="名称" required>
              <SoInput value={form.name} onValueChange={(v) => setForm((f) => ({ ...f, name: v }))} />
            </SoField>
            <SoField label="联系人">
              <SoInput value={form.contactName} onValueChange={(v) => setForm((f) => ({ ...f, contactName: v }))} />
            </SoField>
            <SoField label="联系电话">
              <SoInput value={form.contactPhone} onValueChange={(v) => setForm((f) => ({ ...f, contactPhone: v }))} />
            </SoField>
          </div>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setCreateOpen(false)} disabled={submitting}>取消</SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void createPartner()}>创建</SoButton>
          </div>
        </div>
      </SoModal>

      <SoModal open={Boolean(detail)} onOpenChange={(open) => { if (!open) setDetail(null); }} title={detail ? `${detail.name} · ${TYPE_LABELS[detail.type] || detail.type}` : "合作方档案"} size="large" showFooter={false}>
        {detail && (
          <div className="modal-form">
            {actionError && <SoAlert type="error" title="操作失败" description={actionError} />}
            <div className="meta-strip">
              <span>状态：<b>{labelOf(detail.status)}</b></span>
              <span>证照：{detail.licenseSummary}</span>
              {detail.warning && <span>存在 30 天内到期或已过期证照</span>}
            </div>
            <div className="page-actions">
              {detail.status === "ACTIVE" && <SoButton size="small" variant="ghost" onClick={() => void changeStatus(detail.id, "SUSPEND")}>暂停合作</SoButton>}
              {detail.status === "SUSPENDED" && <SoButton size="small" variant="primary" onClick={() => void changeStatus(detail.id, "RESUME")}>恢复合作</SoButton>}
              {detail.status !== "DISABLED" && <SoButton size="small" variant="ghost" onClick={() => void changeStatus(detail.id, "DISABLE")}>停用</SoButton>}
            </div>
            <SoCard title="证照">
              <SoTable<LicenseItem>
                rowKey="id"
                size="small"
                data={detail.licenses || []}
                emptyText="暂未登记证照"
                columns={[
                  { title: "类型", dataIndex: "type" },
                  { title: "有效期", dataIndex: "expiresAt", width: 120, render: (_v, r) => <span className="mono">{formatDate(r.expiresAt)}</span> },
                  { title: "状态", dataIndex: "status", width: 110, render: (_v, r) => <SoTag tone={statusTone(r.status)} size="small">{labelOf(r.status)}</SoTag> },
                  {
                    title: "操作",
                    dataIndex: "id",
                    width: 150,
                    align: "right",
                    render: (_v, r) =>
                      r.verified ? <span className="cell-sub">已核验</span> : (
                        <div className="order-row-actions">
                          <SoButton size="small" variant="secondary" onClick={() => void verifyLicense(detail.id, r.id, "APPROVE", r.expiresAt)}>核验通过</SoButton>
                          <SoButton size="small" variant="ghost" onClick={() => void verifyLicense(detail.id, r.id, "REJECT", 0)}>驳回</SoButton>
                        </div>
                      ),
                  },
                ]}
              />
              <div className="form-grid-2" style={{ marginTop: 12 }}>
                <SoField label="证照类型">
                  <SoSelect options={LICENSE_OPTIONS} value={licType} onValueChange={(v) => setLicType(String(v ?? "HOSPITAL_ACCESS"))} />
                </SoField>
                <SoField label="发证机关">
                  <SoInput value={licIssuer} onValueChange={setLicIssuer} />
                </SoField>
                <SoField label="有效期至">
                  <SoInput value={licExpires} onValueChange={setLicExpires} placeholder="YYYY-MM-DD" />
                </SoField>
                <div style={{ display: "flex", alignItems: "flex-end" }}>
                  <SoButton variant="secondary" onClick={() => void registerLicense(detail.id)}>登记 / 续期证照</SoButton>
                </div>
              </div>
            </SoCard>
            {detail.type === "TRANSPORT" && (
              <SoCard title="车辆与驾驶员">
                <SoTable
                  rowKey="id"
                  size="small"
                  data={detail.vehicles || []}
                  emptyText="暂未登记车辆"
                  columns={[
                    { title: "车牌", dataIndex: "plateNo" },
                    { title: "运输证号", dataIndex: "transportCertNo" },
                    { title: "保险有效期", dataIndex: "insuranceExpiresAt", render: (_v, r: { insuranceExpiresAt: number }) => <span className="mono">{formatDate(r.insuranceExpiresAt)}</span> },
                  ]}
                />
                <div className="form-grid-2" style={{ marginTop: 8 }}>
                  <SoField label="车牌号"><SoInput value={vehicle.plateNo} onValueChange={(v) => setVehicle((x) => ({ ...x, plateNo: v }))} /></SoField>
                  <SoField label="车辆类型"><SoInput value={vehicle.vehicleType} onValueChange={(v) => setVehicle((x) => ({ ...x, vehicleType: v }))} /></SoField>
                  <SoField label="运输证号"><SoInput value={vehicle.transportCertNo} onValueChange={(v) => setVehicle((x) => ({ ...x, transportCertNo: v }))} /></SoField>
                  <SoField label="保险有效期"><SoInput value={vehicle.insuranceExpiresAt} onValueChange={(v) => setVehicle((x) => ({ ...x, insuranceExpiresAt: v }))} placeholder="YYYY-MM-DD" /></SoField>
                  <div><SoButton variant="secondary" size="small" onClick={() => void addVehicle(detail.id)}>登记车辆</SoButton></div>
                </div>
                <SoTable
                  rowKey="id"
                  size="small"
                  data={detail.drivers || []}
                  emptyText="暂未登记驾驶员"
                  columns={[
                    { title: "姓名", dataIndex: "name" },
                    { title: "资格证号", dataIndex: "qualificationNo" },
                    { title: "资格有效期", dataIndex: "qualifiedExpiresAt", render: (_v, r: { qualifiedExpiresAt: number }) => <span className="mono">{formatDate(r.qualifiedExpiresAt)}</span> },
                  ]}
                />
                <div className="form-grid-2" style={{ marginTop: 8 }}>
                  <SoField label="驾驶员姓名"><SoInput value={driver.name} onValueChange={(v) => setDriver((x) => ({ ...x, name: v }))} /></SoField>
                  <SoField label="资格证号"><SoInput value={driver.qualificationNo} onValueChange={(v) => setDriver((x) => ({ ...x, qualificationNo: v }))} /></SoField>
                  <SoField label="资格有效期"><SoInput value={driver.qualifiedExpiresAt} onValueChange={(v) => setDriver((x) => ({ ...x, qualifiedExpiresAt: v }))} placeholder="YYYY-MM-DD" /></SoField>
                  <div><SoButton variant="secondary" size="small" onClick={() => void addDriver(detail.id)}>登记驾驶员</SoButton></div>
                </div>
              </SoCard>
            )}
          </div>
        )}
      </SoModal>
    </div>
  );
}
