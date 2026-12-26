import { useCallback, useEffect, useState } from "react";
import { SoAlert, SoButton, SoCard, SoField, SoInput, SoModal, SoSelect, SoTable, SoTag, message, type SoTableColumn } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { ErrorAlert, PageHead, formatDateTime, labelOf, statusTone } from "./shared";

interface TemplateItem {
  id: string;
  code: string;
  name: string;
  version: string;
  scene: string;
  content: string;
  status: string;
  effectiveFrom: number;
  publishedAt: number;
  publishedByName: string;
  signedCount: number;
  createdAt: number;
}

const CODE_LABELS: Record<string, string> = {
  SERVICE_CONTRACT: "服务合同",
  RISK_NOTICE: "风险告知与应急预案",
  PRIVACY_SENSITIVE_CONSENT: "隐私政策与敏感信息单独同意",
  AUTHORIZATION: "代办授权与取药取报告授权书",
};

export function ContractsPage() {
  const [items, setItems] = useState<TemplateItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [detail, setDetail] = useState<TemplateItem | null>(null);
  const [editing, setEditing] = useState<TemplateItem | null>(null);
  const [formOpen, setFormOpen] = useState(false);
  const [form, setForm] = useState({ code: "SERVICE_CONTRACT", name: "", version: "", scene: "", content: "" });
  const [formError, setFormError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await api.get<{ items: TemplateItem[] }>("/admin/contracts/templates");
      setItems(res.items || []);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function openCreate() {
    setEditing(null);
    setForm({ code: "SERVICE_CONTRACT", name: "", version: "", scene: "", content: "" });
    setFormError("");
    setFormOpen(true);
  }

  function openEdit(t: TemplateItem) {
    setEditing(t);
    setForm({ code: t.code, name: t.name, version: t.version, scene: t.scene, content: t.content });
    setFormError("");
    setFormOpen(true);
  }

  async function submitForm() {
    setSubmitting(true);
    setFormError("");
    try {
      if (editing) {
        await api.put(`/admin/contracts/templates/${editing.id}`, { name: form.name.trim(), scene: form.scene.trim(), content: form.content });
        message.success("模板草稿已更新");
      } else {
        await api.post("/admin/contracts/templates", { ...form, name: form.name.trim(), version: form.version.trim(), scene: form.scene.trim() });
        message.success("模板草稿已创建");
      }
      setFormOpen(false);
      void load();
    } catch (e) {
      setFormError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  async function publish(t: TemplateItem) {
    try {
      await api.post(`/admin/contracts/templates/${t.id}/publish`, {});
      message.success("模板已发布，旧版本自动归档");
      void load();
      if (detail?.id === t.id) setDetail(null);
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  const columns: SoTableColumn<TemplateItem>[] = [
    {
      title: "模板",
      dataIndex: "name",
      render: (_v, row) => (
        <button type="button" className="order-link" onClick={() => setDetail(row)}>
          <span className="cell-main">{row.name}</span>
          <span className="cell-sub">{CODE_LABELS[row.code] || row.code} · {row.code}</span>
        </button>
      ),
    },
    { title: "版本", dataIndex: "version", width: 110, render: (_v, row) => <span className="mono">{row.version}</span> },
    { title: "状态", dataIndex: "status", width: 100, render: (_v, row) => <SoTag tone={statusTone(row.status)} size="small">{labelOf(row.status)}</SoTag> },
    { title: "适用场景", dataIndex: "scene", width: 160, render: (_v, row) => row.scene || "—" },
    { title: "已签署", dataIndex: "signedCount", width: 80, align: "right", render: (_v, row) => <span className="mono">{row.signedCount}</span> },
    { title: "发布时间", dataIndex: "publishedAt", width: 150, render: (_v, row) => <span className="mono cell-sub">{row.publishedAt ? formatDateTime(row.publishedAt) : "—"}</span> },
    {
      title: "操作",
      dataIndex: "id",
      width: 170,
      align: "right",
      render: (_v, row) => (
        <div className="order-row-actions">
          <SoButton size="small" variant="ghost" onClick={() => setDetail(row)}>预览</SoButton>
          {row.status === "DRAFT" && <SoButton size="small" variant="secondary" onClick={() => openEdit(row)}>编辑</SoButton>}
          {row.status === "DRAFT" && <SoButton size="small" variant="primary" onClick={() => void publish(row)}>发布</SoButton>}
        </div>
      ),
    },
  ];

  return (
    <div className="page">
      <PageHead
        kicker="交易与合规"
        title="合同与模板"
        desc="服务合同、风险告知、隐私与敏感信息同意、代办授权书版本化管理；发布为高敏操作，需二次确认并写审计。本迭代仅后台模板管理，委托人端在线签署后续接入。"
        actions={
          <>
            <SoButton variant="ghost" onClick={() => void load()}>刷新</SoButton>
            <SoButton variant="primary" onClick={openCreate}>新建草稿</SoButton>
          </>
        }
      />
      <ErrorAlert error={error} />
      <SoCard title="模板版本">
        <SoTable<TemplateItem> rowKey="id" columns={columns} data={items} loading={loading} emptyText="暂无合同模板" size="small" striped hover minWidth={900} />
      </SoCard>

      <SoModal open={Boolean(detail)} onOpenChange={(open) => { if (!open) setDetail(null); }} title={detail ? `${detail.name} · ${detail.version}` : "模板预览"} size="large" showFooter={false}>
        {detail && (
          <div className="modal-form">
            <div className="meta-strip">
              <span>编码：<span className="mono">{detail.code}</span></span>
              <span>状态：<b>{labelOf(detail.status)}</b></span>
              <span>适用场景：{detail.scene || "—"}</span>
              <span>已签署：{detail.signedCount}</span>
            </div>
            <div className="readonly-value" style={{ whiteSpace: "pre-wrap", maxHeight: 420, overflow: "auto" }}>{detail.content || "（正文为空）"}</div>
          </div>
        )}
      </SoModal>

      <SoModal open={formOpen} onOpenChange={setFormOpen} title={editing ? `编辑草稿 · ${editing.version}` : "新建合同/同意书模板草稿"} size="large" showFooter={false}>
        <div className="modal-form">
          {formError && <SoAlert type="error" title="保存失败" description={formError} />}
          <div className="form-grid-2">
            <SoField label="模板编码" required>
              <SoSelect
                options={Object.entries(CODE_LABELS).map(([value, label]) => ({ label, value }))}
                value={form.code}
                disabled={Boolean(editing)}
                onValueChange={(v) => setForm((f) => ({ ...f, code: String(v ?? "SERVICE_CONTRACT") }))}
              />
            </SoField>
            <SoField label="版本号" required hint="形如 v2027-01">
              <SoInput value={form.version} onValueChange={(v) => setForm((f) => ({ ...f, version: v }))} disabled={Boolean(editing)} placeholder="v2027-01" />
            </SoField>
            <SoField label="模板名称" required>
              <SoInput value={form.name} onValueChange={(v) => setForm((f) => ({ ...f, name: v }))} />
            </SoField>
            <SoField label="适用场景">
              <SoInput value={form.scene} onValueChange={(v) => setForm((f) => ({ ...f, scene: v }))} placeholder="例如 下单前签署" />
            </SoField>
          </div>
          <SoField label="模板正文" required hint="不得出现禁用词（治疗、疗效、包好、包挂号、专家号保底、替代医生）">
            <textarea
              value={form.content}
              onChange={(e) => setForm((f) => ({ ...f, content: e.target.value }))}
              rows={10}
              style={{ width: "100%", borderRadius: 8, border: "1px solid var(--gc-line, #d9e2de)", padding: 10, fontFamily: "inherit", fontSize: 13 }}
              placeholder="模板正文（纯文本 / Markdown）"
            />
          </SoField>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setFormOpen(false)} disabled={submitting}>取消</SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void submitForm()}>{editing ? "保存草稿" : "创建草稿"}</SoButton>
          </div>
        </div>
      </SoModal>
    </div>
  );
}
