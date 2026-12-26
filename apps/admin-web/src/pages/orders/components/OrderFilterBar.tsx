import { SoButton, SoCheckbox, SoSelect } from "soforge-design";
import { ORDER_STATUSES } from "@guard-care/contracts";

const STATUS_OPTIONS = [
  { label: "全部状态", value: "ALL" },
  ...ORDER_STATUSES.map((s) => ({ label: `${s.label}（${s.code}）`, value: s.code })),
];

interface Props {
  status: string;
  overdue: boolean;
  loading: boolean;
  total: number;
  onStatusChange: (v: string) => void;
  onOverdueChange: (v: boolean) => void;
  onRefresh: () => void;
}

export function OrderFilterBar({ status, overdue, loading, total, onStatusChange, onOverdueChange, onRefresh }: Props) {
  return (
    <div className="filter-bar">
      <div className="filter-field">
        <span className="filter-label">订单状态</span>
        <SoSelect
          options={STATUS_OPTIONS}
          value={status || "ALL"}
          onValueChange={(v) => onStatusChange(String(v ?? "ALL"))}
          size="small"
        />
      </div>
      <SoCheckbox
        checked={overdue}
        onCheckedChange={(v) => onOverdueChange(v === true)}
        label="仅超时未指派（>5 分钟）"
      />
      <span className="filter-label">当前 {total} 条</span>
      <SoButton variant="secondary" size="small" loading={loading} onClick={onRefresh}>
        刷新
      </SoButton>
    </div>
  );
}
