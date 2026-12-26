import { useCallback, useEffect, useState } from "react";
import { SoAlert, SoButton, SoCard, SoField, SoInput, SoModal, SoSelect, SoTable, SoTag, message, type SoTableColumn } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { ErrorAlert, PageHead, formatDateTime, labelOf, statusTone, yuan } from "./shared";

interface IncidentItem {
  id: string;
  orderId: string;
  orderNo: string;
  patientName: string;
  skuName: string;
  caregiverName: string;
  type: string;
  severity: string;
  description: string;
  status: string;
  sos: boolean;
  frozenCents: number;
  createdAt: number;
  closedAt: number;
  closeResult: string;
}

interface IncidentDetail extends IncidentItem {
  resolution: string;
  closedBy: string;
  deductCents: number;
  earningStatus: string;
  netCents: number;
  deductedCents: number;
}

export function IncidentsPage() {
  const [items, setItems] = useState<IncidentItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [detail, setDetail] = useState<IncidentDetail | null>(null);

  const [closeOpen, setCloseOpen] = useState(false);
  const [resolution, setResolution] = useState("");
  const [result, setResult] = useState("UNFREEZE");
  const [deductYuan, setDeductYuan] = useState("");
  const [closeError, setCloseError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await api.get<{ items: IncidentItem[] }>("/admin/incidents", { query: { limit: 50, status: statusFilter || undefined } });
      setItems(res.items || []);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [statusFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  async function openDetail(id: string) {
    try {
      const d = await api.get<IncidentDetail>(`/admin/incidents/${id}`);
      setDetail(d);
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function investigate(id: string) {
    try {
      const d = await api.post<IncidentDetail>(`/admin/incidents/${id}/investigate`, { note: "" });
      setDetail(d);
      message.success("已受理，进入调查中");
      void load();
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  function openClose() {
    setResolution("");
    setResult("UNFREEZE");
    setDeductYuan("");
    setCloseError("");
    setCloseOpen(true);
  }

  async function submitClose() {
    if (!detail) return;
    setSubmitting(true);
    setCloseError("");
    try {
      const deductCents = result === "DEDUCT" ? Math.round(Number(deductYuan || 0) * 100) : 0;
      const d = await api.post<IncidentDetail>(`/admin/incidents/${detail.id}/close`, {
        resolution: resolution.trim(),
        result,
        deductCents,
      });
      setDetail(d);
      setCloseOpen(false);
      message.success("工单已结案，应得冻结已按处理结果更新");
      void load();
    } catch (e) {
      setCloseError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  const columns: SoTableColumn<IncidentItem>[] = [
    {
      title: "工单",
      dataIndex: "id",
      render: (_v, row) => (
        <button type="button" className="order-link" onClick={() => void openDetail(row.id)}>
          <span className="cell-main">{row.type} · {row.patientName || row.orderNo}</span>
          <span className="cell-sub mono">{row.id}</span>
        </button>
      ),
    },
    { title: "订单", dataIndex: "orderNo", width: 170, render: (_v, row) => <span className="mono cell-sub">{row.orderNo}</span> },
    { title: "陪护员", dataIndex: "caregiverName", width: 110, render: (_v, row) => row.caregiverName || "—" },
    { title: "严重程度", dataIndex: "severity", width: 150 },
    { title: "状态", dataIndex: "status", width: 110, render: (_v, row) => <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag> },
    { title: "冻结金额", dataIndex: "frozenCents", width: 110, align: "right", render: (_v, row) => <span className="mono">{yuan(row.frozenCents)}</span> },
    { title: "创建时间", dataIndex: "createdAt", width: 170, render: (_v, row) => <span className="mono cell-sub">{formatDateTime(row.createdAt)}</span> },
    {
      title: "操作",
      dataIndex: "orderId",
      width: 110,
      align: "right",
      render: (_v, row) => (
        <SoButton size="small" variant="ghost" onClick={() => void openDetail(row.id)}>详情</SoButton>
      ),
    },
  ];

  return (
    <div className="page">
      <PageHead
        kicker="交易与合规"
        title="事故工单"
        desc="事故与异常工单的受理、调查与结案；立案即冻结对应订单的真实应得，结案后解冻或按责任扣减。"
        actions={<SoButton variant="ghost" onClick={() => void load()}>刷新</SoButton>}
      />
      <ErrorAlert error={error} />
      <SoCard
        title="工单列表"
        extra={
          <div style={{ minWidth: 160 }}>
            <SoSelect
              options={[
                { label: "全部状态", value: "" },
                { label: "待受理", value: "OPEN" },
                { label: "调查中", value: "INVESTIGATING" },
                { label: "已结案", value: "CLOSED" },
              ]}
              value={statusFilter}
              onValueChange={(v) => setStatusFilter(String(v ?? ""))}
            />
          </div>
        }
      >
        <SoTable<IncidentItem> rowKey="id" columns={columns} data={items} loading={loading} emptyText="暂无事故工单" size="small" striped hover minWidth={980} />
      </SoCard>

      <SoModal open={Boolean(detail)} onOpenChange={(open) => { if (!open) setDetail(null); }} title="事故工单详情" size="large" showFooter={false}>
        {detail && (
          <div className="modal-form">
            <div className="meta-strip">
              <span>工单：<b className="mono">{detail.id}</b></span>
              <span>状态：<b>{labelOf(detail.status)}</b></span>
              <span>订单：<span className="mono">{detail.orderNo}</span></span>
              <span>陪护员：{detail.caregiverName || "—"}</span>
              <span>冻结：<b className="mono">{yuan(detail.frozenCents)}</b>（应得 {yuan(detail.netCents)} / {labelOf(detail.earningStatus)}）</span>
            </div>
            <SoField label="事故类型 / 严重程度">
              <div className="readonly-value">{detail.type} · {detail.severity}{detail.sos ? " · SOS" : ""}</div>
            </SoField>
            <SoField label="事故经过">
              <div className="readonly-value">{detail.description}</div>
            </SoField>
            {detail.status === "OPEN" && (
              <div className="page-actions">
                <SoButton variant="primary" size="small" onClick={() => void investigate(detail.id)}>受理并调查</SoButton>
              </div>
            )}
            {detail.status === "INVESTIGATING" && (
              <div className="page-actions">
                <SoButton variant="primary" size="small" onClick={openClose}>结案处理</SoButton>
              </div>
            )}
            {detail.status === "CLOSED" && (
              <>
                <SoField label="结案说明">
                  <div className="readonly-value">{detail.resolution}</div>
                </SoField>
                <div className="meta-strip">
                  <span>处理结果：<b>{detail.closeResult === "DEDUCT" ? `扣减 ${yuan(detail.deductCents)}` : "解冻应得"}</b></span>
                  <span>结案时间：{formatDateTime(detail.closedAt)}</span>
                </div>
              </>
            )}
          </div>
        )}
      </SoModal>

      <SoModal open={closeOpen} onOpenChange={setCloseOpen} title="事故工单结案" size="default" showFooter={false}>
        <div className="modal-form">
          {closeError && <SoAlert type="error" title="结案失败" description={closeError} />}
          <SoField label="处理结果" required>
            <SoSelect
              options={[
                { label: "解冻全部应得", value: "UNFREEZE" },
                { label: "按责任扣减", value: "DEDUCT" },
              ]}
              value={result}
              onValueChange={(v) => setResult(String(v ?? "UNFREEZE"))}
            />
          </SoField>
          {result === "DEDUCT" && (
            <SoField label="扣减金额（元）" required hint={`不超过冻结金额 ${yuan(detail?.frozenCents ?? 0)}`}>
              <SoInput value={deductYuan} onValueChange={(v) => setDeductYuan(v.replace(/[^\d.]/g, ""))} placeholder="例如 20.00" />
            </SoField>
          )}
          <SoField label="结案说明" required>
            <SoInput value={resolution} onValueChange={setResolution} placeholder="至少 2 个字，写入工单与审计" />
          </SoField>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setCloseOpen(false)} disabled={submitting}>取消</SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void submitClose()}>确认结案</SoButton>
          </div>
        </div>
      </SoModal>
    </div>
  );
}
