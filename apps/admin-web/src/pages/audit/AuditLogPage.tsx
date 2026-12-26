import { useCallback, useEffect, useState } from "react";
import type { AuditLogPage as AuditLogPageData } from "@guard-care/contracts";
import { SoAlert, SoCard } from "soforge-design";
import { api, errorMessage } from "../../lib/api";
import { AuditFilterBar } from "./components/AuditFilterBar";
import { AuditTable } from "./components/AuditTable";

export function AuditLogPage() {
  const [actorType, setActorType] = useState("ALL");
  const [items, setItems] = useState<AuditLogPageData["items"]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(
    async (cursor: string, append: boolean) => {
      setLoading(true);
      setError("");
      try {
        const res = await api.get<AuditLogPageData>("/admin/audit-logs", {
          query: { limit: 20, cursor: cursor || undefined, actorType: actorType === "ALL" ? undefined : actorType },
        });
        setItems((prev) => (append ? [...prev, ...res.items] : res.items));
        setNextCursor(res.nextCursor);
        setHasMore(res.hasMore);
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        setLoading(false);
      }
    },
    [actorType],
  );

  useEffect(() => {
    void load("", false);
  }, [load]);

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">系统与审计 · Audit</div>
          <h1>审计日志</h1>
          <p>只追加、不可修改；记录高危操作、系统自动动作与敏感数据访问。操作者与身份字段为写入时快照。</p>
        </div>
      </div>

      {error && <SoAlert type="error" title="审计日志加载失败" description={error} />}

      <SoCard
        title="操作留痕"
        description="SYSTEM 身份按「系统 · 岗位名」展示（如「系统 · 系统初始化」）；管理员与系统初始化写入的审计也在此可见。"
        extra={<AuditFilterBar actorType={actorType} loading={loading} onChange={setActorType} onRefresh={() => void load("", false)} />}
      >
        <AuditTable items={items} loading={loading} hasMore={hasMore} onLoadMore={() => void load(nextCursor, true)} />
      </SoCard>
    </div>
  );
}
