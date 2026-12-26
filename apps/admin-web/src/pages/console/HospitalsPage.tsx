import { useCallback, useEffect, useState } from "react";
import {
  SoAlert,
  SoButton,
  SoCard,
  SoField,
  SoInput,
  SoModal,
  SoSelect,
  SoTable,
  SoTag,
  message,
  type SoTableColumn,
} from "soforge-design";
import type { HospitalItem, HospitalUpsertInput } from "@guard-care/contracts";
import { api, errorMessage } from "../../lib/api";
import { APP_CONFIG } from "../../config";
import { ErrorAlert, PageHead, formatDateTime, labelOf, statusTone } from "./shared";

const PAGE_SIZES = [
  { label: "每页 20 条", value: "20" },
  { label: "每页 50 条", value: "50" },
  { label: "每页 100 条", value: "100" },
];

const STATUS_OPTIONS = [
  { label: "全部状态", value: "" },
  { label: "营业中（ACTIVE）", value: "ACTIVE" },
  { label: "已暂停（SUSPENDED）", value: "SUSPENDED" },
];

interface FormState {
  countyId: string;
  name: string;
  level: string;
  address: string;
  lat: string;
  lng: string;
  status: string;
}

const emptyForm = (): FormState => ({
  countyId: APP_CONFIG.defaultCountyId,
  name: "",
  level: "",
  address: "",
  lat: "",
  lng: "",
  status: "ACTIVE",
});

const formOf = (row: HospitalItem): FormState => ({
  countyId: row.countyId,
  name: row.name,
  level: row.level || "",
  address: row.address || "",
  lat: row.locationLat ? String(row.locationLat) : "",
  lng: row.locationLng ? String(row.locationLng) : "",
  status: row.status || "ACTIVE",
});

function parseCoord(text: string): number | undefined {
  const t = text.trim();
  if (!t) return undefined;
  const n = Number(t);
  return Number.isFinite(n) ? n : NaN;
}

/**
 * 与服务端同一口径的预校验（`geo.ValidCoordinates` + 成对约束）：规则真相在后端，
 * 这里只负责在提交前把「只填一个坐标 / 0,0 / 超范围」这类必然 42200 的输入挡住。
 */
function buildInput(form: FormState, editing: boolean): { input?: HospitalUpsertInput; error?: string } {
  const name = form.name.trim();
  if (!name) return { error: "请填写医院名称" };
  if (!editing && !form.countyId.trim()) return { error: "请填写所属县区 ID（新建后不可迁移）" };
  if (name.length > 128) return { error: "医院名称最多 128 字" };

  const lat = parseCoord(form.lat);
  const lng = parseCoord(form.lng);
  if (Number.isNaN(lat) || Number.isNaN(lng)) return { error: "坐标需为十进制经纬度数字" };
  const hasLat = lat !== undefined;
  const hasLng = lng !== undefined;
  if (hasLat !== hasLng) return { error: "纬度与经度必须同时填写（同时留空表示沿用现有中心点）" };
  if (editing && !hasLat && !hasLng) {
    return { input: { countyId: form.countyId, name, level: form.level.trim(), address: form.address.trim(), status: form.status } };
  }
  if (!hasLat || !hasLng) return { error: "请填写签到围栏中心点（纬度 / 经度）" };
  if (lat === 0 && lng === 0) return { error: "坐标不能是 0,0（该值会使陪护员签到直接返回 43011）" };
  if (lat < -90 || lat > 90) return { error: "纬度需在 −90 ~ 90 之间" };
  if (lng < -180 || lng > 180) return { error: "经度需在 −180 ~ 180 之间" };
  return {
    input: {
      countyId: form.countyId.trim(),
      name,
      level: form.level.trim(),
      address: form.address.trim(),
      locationLat: lat,
      locationLng: lng,
      status: form.status,
    },
  };
}

export function HospitalsPage() {
  const [items, setItems] = useState<HospitalItem[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [hasMore, setHasMore] = useState(false);
  const [limit, setLimit] = useState("50");
  const [statusFilter, setStatusFilter] = useState("");
  const [loading, setLoading] = useState(true);
  const [appending, setAppending] = useState(false);
  const [error, setError] = useState("");

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<HospitalItem | null>(null);
  const [form, setForm] = useState<FormState>(emptyForm());
  const [formError, setFormError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(
    async (cursor: string, append: boolean) => {
      if (append) setAppending(true);
      else setLoading(true);
      setError("");
      try {
        const res = await api.get<{ items: HospitalItem[]; nextCursor: string; hasMore: boolean }>("/admin/hospitals", {
          query: { limit: Number(limit), cursor: cursor || undefined, status: statusFilter || undefined },
        });
        const rows = res.items || [];
        setItems((prev) => (append ? [...prev, ...rows] : rows));
        setNextCursor(res.nextCursor || "");
        setHasMore(Boolean(res.hasMore));
      } catch (e) {
        setError(errorMessage(e));
        if (!append) {
          setItems([]);
          setNextCursor("");
          setHasMore(false);
        }
      } finally {
        setLoading(false);
        setAppending(false);
      }
    },
    [limit, statusFilter],
  );

  useEffect(() => {
    void load("", false);
  }, [load]);

  function openCreate() {
    setEditing(null);
    setForm(emptyForm());
    setFormError("");
    setFormOpen(true);
  }

  function openEdit(row: HospitalItem) {
    setEditing(row);
    setForm(formOf(row));
    setFormError("");
    setFormOpen(true);
  }

  async function submit() {
    const { input, error: invalid } = buildInput(form, Boolean(editing));
    if (invalid || !input) {
      setFormError(invalid || "请检查表单");
      return;
    }
    setSubmitting(true);
    setFormError("");
    try {
      if (editing) {
        await api.put(`/admin/hospitals/${editing.id}`, input);
        message.success("医院信息已更新");
      } else {
        await api.post("/admin/hospitals", input);
        message.success("医院已新建，围栏中心点已生效");
      }
      setFormOpen(false);
      await load("", false);
    } catch (e) {
      setFormError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  const fenceGaps = items.filter((r) => !r.fenceReady);

  const columns: SoTableColumn<HospitalItem>[] = [
    {
      title: "医院",
      dataIndex: "name",
      width: 220,
      render: (_v, row) => (
        <div className="order-status-cell">
          <span className="cell-main">{row.name}</span>
          <span className="cell-sub mono">{row.id.slice(0, 12)}…</span>
        </div>
      ),
    },
    { title: "县区", dataIndex: "countyId", width: 150, render: (_v, row) => <span className="mono cell-sub">{row.countyId}…</span> },
    { title: "等级", dataIndex: "level", width: 110, render: (_v, row) => <span>{row.level || "—"}</span> },
    {
      title: "围栏中心点",
      dataIndex: "locationLat",
      width: 200,
      render: (_v, row) =>
        row.fenceReady ? (
          <span className="mono cell-sub">
            {row.locationLat.toFixed(6)}, {row.locationLng.toFixed(6)}
          </span>
        ) : (
          <span className="cell-dash">未录入</span>
        ),
    },
    {
      title: "签到围栏",
      dataIndex: "fenceReady",
      width: 130,
      render: (_v, row) =>
        row.fenceReady ? (
          <SoTag tone="success" size="small">
            生效中
          </SoTag>
        ) : (
          <SoTag tone="danger" size="small">
            不可用（43011）
          </SoTag>
        ),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 110,
      render: (_v, row) => (
        <SoTag tone={statusTone(row.status)} size="small">
          {labelOf(row.status)}
        </SoTag>
      ),
    },
    { title: "地址", dataIndex: "address", minWidth: 200, ellipsis: true, render: (_v, row) => <span>{row.address || "—"}</span> },
    { title: "更新时间", dataIndex: "updatedAt", width: 160, render: (_v, row) => <span className="cell-sub">{formatDateTime(row.updatedAt)}</span> },
    {
      title: "操作",
      dataIndex: "id",
      width: 96,
      render: (_v, row) => (
        <SoButton size="small" variant="ghost" onClick={() => openEdit(row)}>
          编辑
        </SoButton>
      ),
    },
  ];

  return (
    <div className="page">
      <PageHead
        kicker="供给与准入"
        title="医院主数据"
        desc="签到围栏中心点的唯一来源：坐标未录入或为脏值的医院，陪护员到院签到会被服务端拒绝（43011）。"
        actions={
          <>
            <SoButton variant="ghost" onClick={() => void load("", false)}>
              刷新
            </SoButton>
            <SoButton variant="primary" onClick={openCreate}>
              新建医院
            </SoButton>
          </>
        }
      />
      <ErrorAlert error={error} />
      {!loading && fenceGaps.length > 0 && (
        <SoAlert
          type="warning"
          title={`${fenceGaps.length} 家医院缺少可用坐标`}
          description={`这些医院当前无法作为围栏基准：${fenceGaps.slice(0, 4).map((r) => r.name).join("、")}${fenceGaps.length > 4 ? " 等" : ""}。请编辑并录入十进制经纬度。`}
        />
      )}
      <SoCard
        title="医院列表"
        extra={
          <div className="filter-bar">
            <SoSelect options={STATUS_OPTIONS} value={statusFilter} onValueChange={(v) => setStatusFilter(String(v ?? ""))} />
            <SoSelect options={PAGE_SIZES} value={limit} onValueChange={(v) => setLimit(String(v ?? "50"))} />
          </div>
        }
      >
        <SoTable<HospitalItem>
          rowKey="id"
          columns={columns}
          data={items}
          loading={loading}
          emptyText="暂无医院主数据"
          size="small"
          striped
          hover
          stickyHeader
          maxHeight={520}
          minWidth={1180}
        />
        <div className="card-foot-note">
          <span className="cell-sub">
            已加载 {items.length} 条{hasMore ? "，仍有更多" : ""}
          </span>
          {hasMore && (
            <SoButton variant="secondary" size="small" loading={appending} onClick={() => void load(nextCursor, true)}>
              加载更多
            </SoButton>
          )}
        </div>
      </SoCard>

      <SoModal
        open={formOpen}
        onOpenChange={(open) => {
          setFormOpen(open);
          if (!open) setFormError("");
        }}
        title={editing ? `编辑医院：${editing.name}` : "新建医院（含围栏中心点）"}
        size="default"
        showFooter={false}
      >
        <div className="modal-form">
          {formError && <SoAlert type="error" title="保存失败" description={formError} />}
          <SoField label="所属县区 ID" required hint={editing ? "县区不可迁移（改他县需新建并停用旧行）" : "县区 ULID，决定数据范围归属"}>
            <SoInput
              value={form.countyId}
              disabled={Boolean(editing)}
              onValueChange={(v) => setForm((f) => ({ ...f, countyId: v }))}
              placeholder="县区 ULID"
            />
          </SoField>
          <SoField label="医院名称" required hint="同县区同名会返回 40900（部分唯一索引）">
            <SoInput value={form.name} onValueChange={(v) => setForm((f) => ({ ...f, name: v }))} placeholder="如：青禾县人民医院" />
          </SoField>
          <SoField label="等级">
            <SoInput value={form.level} onValueChange={(v) => setForm((f) => ({ ...f, level: v }))} placeholder="如：三级综合（最长 32 字）" />
          </SoField>
          <SoField label="地址">
            <SoInput value={form.address} onValueChange={(v) => setForm((f) => ({ ...f, address: v }))} placeholder="最长 255 字" />
          </SoField>
          <SoField label="纬度 / 经度" required hint="十进制，如 30.123456 / 120.123456；两者必须同时提供，编辑时同时留空表示沿用现有中心点">
            <div className="form-grid-2">
              <SoInput value={form.lat} onValueChange={(v) => setForm((f) => ({ ...f, lat: v }))} placeholder="locationLat" />
              <SoInput value={form.lng} onValueChange={(v) => setForm((f) => ({ ...f, lng: v }))} placeholder="locationLng" />
            </div>
          </SoField>
          <SoField label="状态" required>
            <SoSelect
              options={[
                { label: "营业中（ACTIVE）", value: "ACTIVE" },
                { label: "已暂停（SUSPENDED）", value: "SUSPENDED" },
              ]}
              value={form.status}
              onValueChange={(v) => setForm((f) => ({ ...f, status: String(v ?? "ACTIVE") }))}
            />
          </SoField>
          <div className="modal-actions">
            <SoButton variant="ghost" onClick={() => setFormOpen(false)} disabled={submitting}>
              取消
            </SoButton>
            <SoButton variant="primary" loading={submitting} onClick={() => void submit()}>
              {editing ? "保存修改" : "创建医院"}
            </SoButton>
          </div>
        </div>
      </SoModal>
    </div>
  );
}
