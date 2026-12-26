import { SoButton, SoSelect } from "soforge-design";

const OPTIONS = [
  { label: "全部操作者身份", value: "ALL" },
  { label: "系统身份 SYSTEM", value: "SYSTEM" },
  { label: "管理身份 STAFF", value: "STAFF" },
  { label: "用户端 CUSTOMER", value: "CUSTOMER" },
  { label: "守护端 CAREGIVER", value: "CAREGIVER" },
];

interface Props {
  actorType: string;
  loading: boolean;
  onChange: (value: string) => void;
  onRefresh: () => void;
}

export function AuditFilterBar({ actorType, loading, onChange, onRefresh }: Props) {
  return (
    <div className="filter-bar">
      <div className="filter-field">
        <span className="filter-label">操作者身份</span>
        <SoSelect
          options={OPTIONS}
          value={actorType || "ALL"}
          onValueChange={(v) => onChange(String(v ?? "ALL"))}
          size="small"
        />
      </div>
      <SoButton variant="secondary" size="small" loading={loading} onClick={onRefresh}>
        刷新
      </SoButton>
    </div>
  );
}
