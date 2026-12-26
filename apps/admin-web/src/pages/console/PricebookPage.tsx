import { useCallback, useEffect, useState } from "react";
import { SoAlert, SoButton, SoCard, SoField, SoInput, SoModal, SoSelect, SoTable, SoTag, message, type SoTableColumn } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { APP_CONFIG } from "../../config";
import { ErrorAlert, PageHead, formatDate, labelOf, statusTone, yuan } from "./shared";

interface PriceBookRow {
  id: string;
  countyId: string;
  countyName?: string;
  version: string;
  status: string;
  effectiveFrom: number;
  publishedAt: number;
  itemCount: number;
  createdAt: number;
}

interface PriceBookDetail extends PriceBookRow {
  items: { skuCode: string; skuName?: string; priceCents: number; included: string[]; excluded: string[] }[];
  surchargeRules: { type: string; valueBps: number; flatCents: number }[];
}

interface PriceBookList {
  items: PriceBookRow[];
  activeSkus: { skuCode: string; skuName?: string }[];
}

const RULE_LABELS: Record<string, string> = {
  HOLIDAY: "法定节假日",
  NIGHT_EMERGENCY: "夜间急单",
  OVERTIME: "超时等候",
  CROSS_COUNTY: "跨县服务（预留）",
};

export function PricebookPage() {
  const [list, setList] = useState<PriceBookList>({ items: [], activeSkus: [] });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [detail, setDetail] = useState<PriceBookDetail | null>(null);

  const [draftOpen, setDraftOpen] = useState(false);
  const [version, setVersion] = useState("");
  const [countyId, setCountyId] = useState(APP_CONFIG.defaultCountyId);
  const [effectiveDate, setEffectiveDate] = useState(new Date().toISOString().slice(0, 10));
  const [prices, setPrices] = useState<Record<string, string>>({});
  const [rules, setRules] = useState<Record<string, string>>({ HOLIDAY: "30", NIGHT_EMERGENCY: "50", OVERTIME: "20" });
  const [draftError, setDraftError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await api.get<PriceBookList>("/admin/price-books", { query: { limit: 50 } });
      setList({ items: res.items || [], activeSkus: res.activeSkus || [] });
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function openDetail(id: string) {
    setError("");
    try {
      const d = await api.get<PriceBookDetail>(`/admin/price-books/${id}`);
      setDetail(d);
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  function openDraft() {
    setDraftError("");
    setVersion("");
    setCountyId(APP_CONFIG.defaultCountyId);
    setEffectiveDate(new Date().toISOString().slice(0, 10));
    const init: Record<string, string> = {};
    list.activeSkus.forEach((s) => { init[s.skuCode] = ""; });
    setPrices(init);
    setRules({ HOLIDAY: "30", NIGHT_EMERGENCY: "50", OVERTIME: "20" });
    setDraftOpen(true);
  }

  async function createDraft() {
    setSubmitting(true);
    setDraftError("");
    try {
      const items = list.activeSkus.map((s) => {
        const yuanInput = Number(prices[s.skuCode]);
        return { skuCode: s.skuCode, priceCents: Math.round((Number.isFinite(yuanInput) ? yuanInput : 0) * 100), included: [], excluded: [] };
      });
      if (items.some((it) => it.priceCents <= 0)) {
        setDraftError("请为全部上架 SKU 填写大于 0 的价格（元）");
        setSubmitting(false);
        return;
      }
      const ts = new Date(effectiveDate + "T00:00:00+08:00").getTime();
      const surchargeRules = Object.entries(rules).map(([type, val]) => ({
        type,
        valueBps: type === "OVERTIME" ? 0 : Math.round(Number(val || 0) * 100),
        flatCents: type === "OVERTIME" ? Math.round(Number(val || 0) * 100) : 0,
        config: {},
      }));
      await api.post("/admin/price-books", { countyId, version: version.trim(), effectiveFrom: ts, items, surchargeRules });
      message.success("草稿已创建");
      setDraftOpen(false);
      void load();
    } catch (e) {
      setDraftError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  async function publish(id: string) {
    try {
      await api.post(`/admin/price-books/${id}/publish`, {});
      message.success("价目表已发布，旧版本自动归档");
      void load();
      if (detail?.id === id) void openDetail(id);
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  const columns: SoTableColumn<PriceBookRow>[] = [
    {
      title: "版本",
      dataIndex: "version",
      render: (_v, row) => (
        <button type="button" className="order-link" onClick={() => void openDetail(row.id)}>
          <span className="cell-main mono">{row.version}</span>
          <span className="cell-sub">{row.countyName || row.countyId}</span>
        </button>
      ),
    },
    { title: "状态", dataIndex: "status", width: 110, render: (_v, row) => <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag> },
    { title: "生效时间", dataIndex: "effectiveFrom", width: 130, render: (_v, row) => <span className="mono cell-sub">{formatDate(row.effectiveFrom)}</span> },
    { title: "发布时间", dataIndex: "publishedAt", width: 130, render: (_v, row) => <span className="mono cell-sub">{formatDate(row.publishedAt)}</span> },
    { title: "SKU 数", dataIndex: "itemCount", width: 80, align: "right" },
    {
      title: "操作",
      dataIndex: "id",
      width: 140,
      align: "right",
      render: (_v, row) => (
        <div className="order-row-actions">
          <SoButton size="small" variant="ghost" onClick={() => void openDetail(row.id)}>详情</SoButton>
          {row.status === "DRAFT" && <SoButton size="small" variant="primary" onClick={() => void publish(row.id)}>发布</SoButton>}
        </div>
      ),
    },
  ];

  return (
    <div className="page">
      <PageHead
        kicker="交易与合规"
        title="价目表"
        desc="县区价目表版本、加价规则与发布；发布后新订单锁新版本，历史订单沿用下单时快照。"
        actions={
          <>
            <SoButton variant="ghost" onClick={() => void load()}>刷新</SoButton>
            <SoButton variant="primary" onClick={openDraft}>新建草稿</SoButton>
          </>
        }
      />
      <ErrorAlert error={error} />
      <SoCard title="版本列表">
        <SoTable<PriceBookRow> rowKey="id" columns={columns} data={list.items} loading={loading} emptyText="暂无价目表版本" size="small" striped hover minWidth={760} />
      </SoCard>

      {detail && (
        <SoCard title={`${detail.version} · ${detail.countyName || detail.countyId} · ${labelOf(detail.status)}`}>
          <SoTable<{ skuCode: string; skuName?: string; priceCents: number; included: string[]; excluded: string[] }>
            rowKey="skuCode"
            size="small"
            data={detail.items}
            columns={[
              { title: "服务", dataIndex: "skuName", render: (_v, r) => <span className="cell-main">{r.skuName || r.skuCode}</span> },
              { title: "SKU", dataIndex: "skuCode", width: 160, render: (_v, r) => <span className="mono cell-sub">{r.skuCode}</span> },
              { title: "价格", dataIndex: "priceCents", width: 120, align: "right", render: (_v, r) => <span className="mono">{yuan(r.priceCents)}</span> },
            ]}
          />
          <div style={{ marginTop: 12 }}>
            {(detail.surchargeRules || []).map((r) => (
              <SoTag key={r.type} tone="primary" size="small" style={{ marginRight: 6 }}>
                {RULE_LABELS[r.type] || r.type}：{r.valueBps > 0 ? `+${r.valueBps / 100}%` : r.flatCents > 0 ? `${yuan(r.flatCents)}/小时` : "预留"}
              </SoTag>
            ))}
          </div>
          {detail.status === "DRAFT" && (
            <div style={{ marginTop: 12 }}>
              <SoButton variant="primary" size="small" onClick={() => void publish(detail.id)}>发布该版本</SoButton>
            </div>
          )}
        </SoCard>
      )}

      <SoModal open={draftOpen} onOpenChange={setDraftOpen} title="新建价目表草稿" size="large" showFooter={false}>
        <div className="modal-form">
          {draftError && <SoAlert type="error" title="创建失败" description={draftError} />}
          <div className="form-grid-2">
            <SoField label="所属县区 ID" required>
              <SoInput value={countyId} onValueChange={setCountyId} placeholder="县区 ULID" />
            </SoField>
            <SoField label="版本号" required hint="形如 v2027.01，同县区唯一">
              <SoInput value={version} onValueChange={setVersion} placeholder="v2027.01" />
            </SoField>
            <SoField label="生效日期" required hint="YYYY-MM-DD，不能晚于当前时间（发布即生效）">
              <SoInput value={effectiveDate} onValueChange={setEffectiveDate} placeholder="YYYY-MM-DD" />
            </SoField>
          </div>
          <div className="cell-main">服务价格（元）</div>
          <div className="form-grid-2">
            {list.activeSkus.map((s) => (
              <SoField key={s.skuCode} label={`${s.skuName || s.skuCode}（${s.skuCode}）`} required>
                <SoInput value={prices[s.skuCode] ?? ""} onValueChange={(v) => setPrices((p) => ({ ...p, [s.skuCode]: v.replace(/[^\d.]/g, "") }))} placeholder="例如 128.00" />
              </SoField>
            ))}
          </div>
          <div className="cell-main">加价规则</div>
          <div className="form-grid-2">
            <SoField label="法定节假日（%）">
              <SoInput value={rules.HOLIDAY} onValueChange={(v) => setRules((r) => ({ ...r, HOLIDAY: v.replace(/[^\d.]/g, "") }))} />
            </SoField>
            <SoField label="夜间急单（%）" hint="正式口径 +50%">
              <SoInput value={rules.NIGHT_EMERGENCY} onValueChange={(v) => setRules((r) => ({ ...r, NIGHT_EMERGENCY: v.replace(/[^\d.]/g, "") }))} />
            </SoField>
            <SoField label="超时等候（元/小时）">
              <SoInput value={rules.OVERTIME} onValueChange={(v) => setRules((r) => ({ ...r, OVERTIME: v.replace(/[^\d.]/g, "") }))} />
            </SoField>
            <SoField label="跨县服务">
              <SoSelect options={[{ label: "首版未开通（预留）", value: "off" }]} value="off" disabled />
            </SoField>
          </div>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setDraftOpen(false)} disabled={submitting}>取消</SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void createDraft()}>创建草稿</SoButton>
          </div>
        </div>
      </SoModal>
    </div>
  );
}
