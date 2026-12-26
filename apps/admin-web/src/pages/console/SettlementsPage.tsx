import { useCallback, useEffect, useState } from "react";
import { SoAlert, SoButton, SoCard, SoField, SoInput, SoModal, SoSelect, SoTable, SoTag, message, type SoTableColumn } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { ErrorAlert, PageHead, formatDate, formatDateTime, labelOf, statusTone, yuan } from "./shared";

interface BatchRow {
  id: string;
  batchNo: string;
  countyId: string;
  periodStart: number;
  periodEnd: number;
  status: string;
  totalCents: number;
  itemCount: number;
  createdByName: string;
  paidAt: number;
  payoutRef: string;
  createdAt: number;
}

interface BatchDetail extends BatchRow {
  items: { id: string; caregiverId: string; caregiverName: string; amountCents: number; itemCount: number; status: string; payoutRef: string; paidAt: number }[];
}

interface EarningItem {
  id: string;
  orderNo: string;
  skuName: string;
  caregiverName: string;
  completedAt: number;
  grossCents: number;
  platformFeeCents: number;
  netCents: number;
  deductedCents: number;
  payableCents: number;
  status: string;
  availableAt: number;
  frozenReason: string;
}

interface ReconItem {
  id: string;
  channel: string;
  env: string;
  billDate: string;
  status: string;
  channelTotalCents: number;
  platformReceivedCents: number;
  refundInTransitCents: number;
  diffCents: number;
  diffCount: number;
  summary?: Record<string, unknown>;
}

type Tab = "batches" | "earnings" | "recon";

export function SettlementsPage() {
  const [tab, setTab] = useState<Tab>("batches");
  const [batches, setBatches] = useState<BatchRow[]>([]);
  const [earnings, setEarnings] = useState<EarningItem[]>([]);
  const [recon, setRecon] = useState<ReconItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [detail, setDetail] = useState<BatchDetail | null>(null);

  const [payOpen, setPayOpen] = useState(false);
  const [payoutRef, setPayoutRef] = useState("");
  const [payError, setPayError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const [reconDate, setReconDate] = useState(new Date().toISOString().slice(0, 10));
  const [reconChannel, setReconChannel] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [b, e, r] = await Promise.all([
        api.get<{ items: BatchRow[] }>("/admin/settlements", { query: { limit: 50 } }),
        api.get<{ items: EarningItem[] }>("/admin/settlements/earnings", { query: { limit: 100 } }),
        api.get<{ items: ReconItem[] }>("/admin/payments/reconciliation", { query: { limit: 30 } }),
      ]);
      setBatches(b.items || []);
      setEarnings(e.items || []);
      setRecon(r.items || []);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function createBatch() {
    try {
      const now = Date.now();
      const detail = await api.post<BatchDetail>("/admin/settlements/batches", { periodStart: now - 7 * 86400000, periodEnd: now });
      message.success(`已生成批次 ${detail.batchNo}（${detail.itemCount} 名陪护员 / ${yuan(detail.totalCents)}）`);
      void load();
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function openBatch(id: string, forPay = false) {
    try {
      const d = await api.get<BatchDetail>(`/admin/settlements/batches/${id}`);
      setDetail(d);
      if (forPay) {
        setPayoutRef("");
        setPayError("");
        setPayOpen(true);
      }
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  function openPay(b: BatchDetail) {
    setDetail(b);
    setPayoutRef("");
    setPayError("");
    setPayOpen(true);
  }

  async function confirmPaid() {
    if (!detail) return;
    if (!payoutRef.trim()) {
      setPayError("请填写打款回单号");
      return;
    }
    setSubmitting(true);
    setPayError("");
    try {
      await api.post(`/admin/settlements/batches/${detail.id}/confirm-paid`, { payoutRef: payoutRef.trim(), paidAtMs: Date.now() });
      message.success("已登记打款回单，批次与应得状态已更新");
      setPayOpen(false);
      setDetail(null);
      void load();
    } catch (e) {
      setPayError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  async function runRecon() {
    try {
      const res = await api.post<ReconItem>("/admin/payments/reconciliation/run", { billDate: reconDate, channel: reconChannel || undefined });
      message.success(`对账完成：${res.billDate} · ${res.channel} · ${labelOf(res.status)}`);
      void load();
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  const pendingTotal = earnings.filter((e) => e.status === "ACCRUED").reduce((s, e) => s + e.payableCents, 0);
  const frozenTotal = earnings.filter((e) => e.status === "FROZEN").reduce((s, e) => s + e.netCents, 0);
  const payableBatches = batches.filter((b) => b.status === "PENDING");
  const payableTotal = payableBatches.reduce((s, b) => s + b.totalCents, 0);
  const paidTotal = batches.filter((b) => b.status === "PAID").reduce((s, b) => s + b.totalCents, 0);

  const batchColumns: SoTableColumn<BatchRow>[] = [
    {
      title: "批次号",
      dataIndex: "batchNo",
      render: (_v, row) => (
        <button type="button" className="order-link" onClick={() => void openBatch(row.id)}>
          <span className="cell-main mono">{row.batchNo}</span>
          <span className="cell-sub">{formatDate(row.periodStart)} ~ {formatDate(row.periodEnd)}</span>
        </button>
      ),
    },
    { title: "状态", dataIndex: "status", width: 100, render: (_v, row) => <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag> },
    { title: "应付金额", dataIndex: "totalCents", width: 120, align: "right", render: (_v, row) => <span className="mono">{yuan(row.totalCents)}</span> },
    { title: "明细", dataIndex: "itemCount", width: 120, render: (_v, row) => <span className="cell-sub">{row.itemCount} 人</span> },
    { title: "生成人", dataIndex: "createdByName", width: 110 },
    {
      title: "操作",
      dataIndex: "id",
      width: 180,
      align: "right",
      render: (_v, row) => (
        <div className="order-row-actions">
          <SoButton size="small" variant="ghost" onClick={() => void openBatch(row.id)}>明细</SoButton>
          {row.status === "PENDING" && (
            <SoButton
              size="small"
              variant="primary"
              onClick={() => void openBatch(row.id, true)}
            >
              登记回单
            </SoButton>
          )}
        </div>
      ),
    },
  ];

  const earningColumns: SoTableColumn<EarningItem>[] = [
    {
      title: "陪护员 / 订单",
      dataIndex: "caregiverName",
      render: (_v, row) => (
        <div>
          <div className="cell-main">{row.caregiverName || "—"}</div>
          <div className="cell-sub mono">{row.orderNo} · {row.skuName}</div>
        </div>
      ),
    },
    { title: "完成时间", dataIndex: "completedAt", width: 160, render: (_v, row) => <span className="mono cell-sub">{formatDateTime(row.completedAt)}</span> },
    { title: "应得", dataIndex: "netCents", width: 100, align: "right", render: (_v, row) => <span className="mono">{yuan(row.netCents)}</span> },
    { title: "平台服务费", dataIndex: "platformFeeCents", width: 110, align: "right", render: (_v, row) => <span className="mono cell-sub">{yuan(row.platformFeeCents)}</span> },
    { title: "扣减", dataIndex: "deductedCents", width: 90, align: "right", render: (_v, row) => <span className="mono cell-sub">{yuan(row.deductedCents)}</span> },
    {
      title: "状态",
      dataIndex: "status",
      width: 150,
      render: (_v, row) => (
        <div className="order-status-cell">
          <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag>
          {row.frozenReason === "INCIDENT" && <span className="cell-sub">事故冻结</span>}
        </div>
      ),
    },
    { title: "可结算日", dataIndex: "availableAt", width: 120, render: (_v, row) => <span className="mono cell-sub">{formatDate(row.availableAt)}</span> },
  ];

  const reconColumns: SoTableColumn<ReconItem>[] = [
    { title: "对账日期", dataIndex: "billDate", width: 130, render: (_v, row) => <span className="mono">{row.billDate}</span> },
    { title: "渠道", dataIndex: "channel", width: 100 },
    { title: "渠道流水", dataIndex: "channelTotalCents", align: "right", render: (_v, row) => <span className="mono">{yuan(row.channelTotalCents)}</span> },
    { title: "平台实收", dataIndex: "platformReceivedCents", align: "right", render: (_v, row) => <span className="mono">{yuan(row.platformReceivedCents)}</span> },
    { title: "退款在途", dataIndex: "refundInTransitCents", align: "right", render: (_v, row) => <span className="mono">{yuan(row.refundInTransitCents)}</span> },
    { title: "差异", dataIndex: "diffCents", align: "right", render: (_v, row) => <span className="mono">{yuan(row.diffCents)}</span> },
    { title: "状态", dataIndex: "status", width: 110, render: (_v, row) => <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag> },
  ];

  return (
    <div className="page">
      <PageHead
        kicker="交易与合规"
        title="结算对账"
        desc="订单完成即计提；完成满 T+7 进入周结算批次；事故与投诉冻结对应应得；打款方式为线下银行转账并登记回单。"
        actions={
          <>
            <SoButton variant="ghost" onClick={() => void load()}>刷新</SoButton>
            <SoButton variant="primary" onClick={() => void createBatch()}>生成批次</SoButton>
          </>
        }
      />
      <ErrorAlert error={error} />
      <div className="kpi-grid">
        <div className="kpi-card kpi-green"><div className="kpi-label">本周应付（待打款）</div><div className="kpi-value">{yuan(payableTotal)}</div><div className="kpi-hint">{payableBatches.length} 个批次待打款</div></div>
        <div className="kpi-card kpi-amber"><div className="kpi-label">待结算（未入批）</div><div className="kpi-value">{yuan(pendingTotal)}</div><div className="kpi-hint">到期自动可入批</div></div>
        <div className="kpi-card kpi-red"><div className="kpi-label">已冻结</div><div className="kpi-value">{yuan(frozenTotal)}</div><div className="kpi-hint">事故核实中</div></div>
        <div className="kpi-card kpi-blue"><div className="kpi-label">已打款</div><div className="kpi-value">{yuan(paidTotal)}</div><div className="kpi-hint">回单已登记</div></div>
      </div>
      <SoCard
        title="结算视图"
        extra={
          <div style={{ minWidth: 260 }}>
            <SoSelect
              options={[
                { label: "结算批次", value: "batches" },
                { label: "陪护员应得", value: "earnings" },
                { label: "日终对账", value: "recon" },
              ]}
              value={tab}
              onValueChange={(v) => setTab(String(v ?? "batches") as Tab)}
            />
          </div>
        }
      >
        {tab === "batches" && (
          <SoTable<BatchRow> rowKey="id" columns={batchColumns} data={batches} loading={loading} emptyText="暂无结算批次" size="small" striped hover minWidth={780} />
        )}
        {tab === "earnings" && (
          <SoTable<EarningItem> rowKey="id" columns={earningColumns} data={earnings} loading={loading} emptyText="暂无应得记录" size="small" striped hover minWidth={920} />
        )}
        {tab === "recon" && (
          <>
            <div className="filter-bar" style={{ marginBottom: 10 }}>
              <div style={{ width: 150 }}>
                <SoInput value={reconDate} onValueChange={setReconDate} placeholder="YYYY-MM-DD" />
              </div>
              <div style={{ width: 150 }}>
                <SoSelect
                  options={[
                    { label: "全部渠道", value: "" },
                    { label: "微信支付", value: "WECHAT" },
                    { label: "支付宝", value: "ALIPAY" },
                  ]}
                  value={reconChannel}
                  onValueChange={(v) => setReconChannel(String(v ?? ""))}
                />
              </div>
              <SoButton variant="secondary" onClick={() => void runRecon()}>触发日终对账</SoButton>
              <span className="cell-sub">当前渠道适配器为沙箱/模拟模式，渠道账单与本地流水同源；接入真实商户后切换</span>
            </div>
            <SoTable<ReconItem> rowKey="id" columns={reconColumns} data={recon} loading={loading} emptyText="暂无对账记录" size="small" striped hover minWidth={820} />
          </>
        )}
      </SoCard>

      <SoModal open={Boolean(detail)} onOpenChange={(open) => { if (!open) { setDetail(null); setPayOpen(false); } }} title={detail ? `批次 ${detail.batchNo}` : "批次明细"} size="large" showFooter={false}>
        {detail && (
          <div className="modal-form">
            <div className="meta-strip">
              <span>状态：<b>{labelOf(detail.status)}</b></span>
              <span>周期：{formatDate(detail.periodStart)} ~ {formatDate(detail.periodEnd)}</span>
              <span>应付：<b className="mono">{yuan(detail.totalCents)}</b></span>
              <span>明细：{detail.itemCount} 人</span>
              {detail.payoutRef && <span>回单号：<span className="mono">{detail.payoutRef}</span></span>}
            </div>
            <SoTable<{ id: string; caregiverName: string; amountCents: number; itemCount: number; status: string }>
              rowKey="id"
              size="small"
              data={detail.items || []}
              emptyText="暂无明细"
              columns={[
                { title: "陪护员", dataIndex: "caregiverName" },
                { title: "金额", dataIndex: "amountCents", align: "right", render: (_v, r) => <span className="mono">{yuan(r.amountCents)}</span> },
                { title: "笔数", dataIndex: "itemCount", width: 80, align: "right" },
                { title: "状态", dataIndex: "status", width: 100, render: (_v, r) => <SoTag tone={statusTone(r.status)} size="small">{labelOf(r.status)}</SoTag> },
              ]}
            />
            {detail.status === "PENDING" && (
              <div className="page-actions">
                <SoButton variant="primary" size="small" onClick={() => openPay(detail)}>登记打款回单</SoButton>
              </div>
            )}
          </div>
        )}
      </SoModal>

      <SoModal open={payOpen} onOpenChange={setPayOpen} title="登记打款回单" size="default" showFooter={false}>
        <div className="modal-form">
          {payError && <SoAlert type="error" title="登记失败" description={payError} />}
          <SoField label="打款回单号" required hint="线下银行转账回单号；确认后批次置为已打款、应得置为已结算">
            <SoInput value={payoutRef} onValueChange={setPayoutRef} placeholder="例如 PAY-20261226-0001" />
          </SoField>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setPayOpen(false)} disabled={submitting}>取消</SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void confirmPaid()}>确认打款</SoButton>
          </div>
        </div>
      </SoModal>
    </div>
  );
}
