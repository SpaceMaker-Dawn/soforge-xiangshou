import { useCallback, useEffect, useRef, useState } from "react";
import { SoAlert, SoButton, SoCard, SoField, SoInput, SoModal, SoSelect, SoTable, SoTag, SoTextarea, message, type SoTableColumn } from "soforge-design";
import { feeConfigSchema, type FeeConfigView } from "@guard-care/contracts";
import { feePercentLabel } from "@guard-care/domain-rules";
import { api, errorMessage, newIdempotencyKey } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { ErrorAlert, PageHead, formatDateTime, formatDate, labelOf, statusTone, yuan } from "./shared";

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

type Tab = "batches" | "earnings" | "recon" | "fee";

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

  const [fee, setFee] = useState<FeeConfigView | null>(null);
  const [feeBps, setFeeBps] = useState("");
  const [feeNote, setFeeNote] = useState("");
  const [feeError, setFeeError] = useState("");
  const [feeSaving, setFeeSaving] = useState(false);
  // 一份草稿对应一把 Idempotency-Key：网络失败后原样重试会命中幂等回放，改数值即换新键。
  const feeKeyRef = useRef<{ draft: string; key: string }>({ draft: "", key: "" });
  // 生成批次与手工对账同样要求 Idempotency-Key（《API契约》:610 / :667）。批次键与它冻结的结算窗口绑在
  // 一起：窗口取点击时刻的 now，重试沿用同一报文，否则重放会因哈希不同而 409。
  const batchIntentRef = useRef<{ body: { periodStart: number; periodEnd: number }; key: string } | null>(null);
  const reconKeyRef = useRef<{ draft: string; key: string }>({ draft: "", key: "" });
  const { user } = useAuth();
  // Casbin（config/casbin/policy.csv）才是权限权威源，这里只把不可写的表单预置为只读。
  const canWriteFee = user?.roleCode === "platform_admin";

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

  // 费率单独加载：某个角色读不到 fee-config 时只影响这一页签，不应把批次/应得/对账一起打空。
  const loadFee = useCallback(async () => {
    try {
      const v = await api.get<FeeConfigView>("/admin/settlements/fee-config");
      setFee(v);
      setFeeBps(String(v.platformFeeBps));
      setFeeNote(v.note || "");
      setFeeError("");
      feeKeyRef.current = { draft: "", key: "" };
    } catch (e) {
      setFeeError(errorMessage(e));
    }
  }, []);

  useEffect(() => {
    void loadFee();
  }, [loadFee]);

  const feeDraft = `${feeBps}|${feeNote.trim()}`;
  const feeCurrent = fee ? `${fee.platformFeeBps}|${(fee.note || "").trim()}` : "";
  const feeDirty = Boolean(fee) && feeDraft !== feeCurrent;
  // 输入即时换算给运营看，服务端仍按 platformFeePercent 返回权威标签（这里只做预校验展示）。
  const feePreview = /^\d{1,4}$/.test(feeBps.trim()) ? `${feePercentLabel(Number(feeBps))}%` : "—";

  function feeIdemKey(): string {
    if (feeKeyRef.current.draft !== feeDraft) {
      feeKeyRef.current = { draft: feeDraft, key: newIdempotencyKey("fee") };
    }
    return feeKeyRef.current.key;
  }

  async function saveFee() {
    if (!/^\d{1,4}$/.test(feeBps.trim())) {
      setFeeError("平台抽成需填 0–9999 之间的整数基点（1% = 100）");
      return;
    }
    const parsed = feeConfigSchema.safeParse({ platformFeeBps: Number(feeBps), note: feeNote.trim() });
    if (!parsed.success) {
      setFeeError(parsed.error.issues[0]?.message ?? "请填写正确的抽成基点与原因");
      return;
    }
    setFeeSaving(true);
    setFeeError("");
    try {
      const res = await api.put<FeeConfigView>("/admin/settlements/fee-config", parsed.data, {
        headers: { "Idempotency-Key": feeIdemKey() },
      });
      setFee(res);
      setFeeBps(String(res.platformFeeBps));
      setFeeNote(res.note || "");
      feeKeyRef.current = { draft: "", key: "" };
      message.success(`平台抽成已调整为 ${feePercentLabel(res.platformFeeBps)}%，此后完成计提的订单按新费率生效`);
      void load();
    } catch (e) {
      setFeeError(errorMessage(e));
    } finally {
      setFeeSaving(false);
    }
  }

  async function createBatch() {
    if (!batchIntentRef.current) {
      const periodEnd = Date.now();
      batchIntentRef.current = {
        body: { periodStart: periodEnd - 7 * 86400000, periodEnd },
        key: newIdempotencyKey("batch"),
      };
    }
    const intent = batchIntentRef.current;
    try {
      const detail = await api.post<BatchDetail>("/admin/settlements/batches", intent.body, {
        headers: { "Idempotency-Key": intent.key },
      });
      batchIntentRef.current = null;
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
    // 同一「账单日 + 渠道」的意图复用一把键：重放会直接返回首次对账结果，不会二次拉渠道账单覆盖当日行。
    const draft = `${reconDate}|${reconChannel}`;
    if (reconKeyRef.current.draft !== draft) {
      reconKeyRef.current = { draft, key: newIdempotencyKey("recon") };
    }
    try {
      const res = await api.post<ReconItem>("/admin/payments/reconciliation/run",
        { billDate: reconDate, channel: reconChannel || undefined },
        { headers: { "Idempotency-Key": reconKeyRef.current.key } });
      reconKeyRef.current = { draft: "", key: "" };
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
                { label: "平台抽成", value: "fee" },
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

        {tab === "fee" && (
          <div className="modal-form">
            <div className="meta-strip">
              <span>当前生效：<b className="mono">{fee ? `${feePercentLabel(fee.platformFeeBps)}%` : "—"}</b>{fee ? <span className="cell-sub">（{fee.platformFeeBps} bps）</span> : null}</span>
              {fee && (
                <span>来源：<SoTag tone={fee.source === "DB" ? "success" : "warning"} size="small">{fee.source === "DB" ? "库内生效行" : "配置缺省"}</SoTag></span>
              )}
              {fee?.source === "DB" && <span>调整人：{fee.updatedByName || fee.updatedBy || "—"}</span>}
              {fee?.source === "DB" && <span>调整时间：<span className="mono">{formatDateTime(fee.updatedAt)}</span></span>}
              {fee?.note && <span>原因：{fee.note}</span>}
            </div>
            <SoAlert
              type="info"
              title="只影响此后完成计提的订单"
              description="平台服务费 = 计提基数 × 基点 / 10000（四舍五入到分）。已计提订单保留当时的费率快照，调整不回溯；config/config.yaml 的 settlement.platformFeeBps 只作首次 seed，库里有生效行后改配置文件不再影响计提。"
            />
            {!canWriteFee && (
              <SoAlert type="info" title="只读视图" description="平台抽成调整仅 platform_admin 可写；其他管理角色可查看当前生效值与调整记录。" />
            )}
            <div className="form-grid-2">
              <SoField label="平台抽成（基点）" required hint={`1% = 100 基点，可填 ${fee?.minBps ?? 0}–${fee?.maxBps ?? 9999}；当前输入 ${feePreview}`}>
                <SoInput value={feeBps} onValueChange={setFeeBps} disabled={!canWriteFee} placeholder="例如 2000" inputMode="numeric" />
              </SoField>
              <SoField label="调整原因" hint="写入审计明细，最多 255 字">
                <SoTextarea value={feeNote} onValueChange={setFeeNote} disabled={!canWriteFee} rows={2} maxLength={255} showCount resize="none" placeholder="例如：县域试点期下调至 15%" />
              </SoField>
            </div>
            {feeError && <SoAlert type="error" title="调整失败" description={feeError} />}
            <div className="modal-actions">
              <SoButton variant="ghost" onClick={() => void loadFee()} disabled={feeSaving}>重新读取</SoButton>
              <SoButton variant="primary" loading={feeSaving} disabled={!canWriteFee || !feeDirty} onClick={() => void saveFee()}>保存费率</SoButton>
            </div>
          </div>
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
