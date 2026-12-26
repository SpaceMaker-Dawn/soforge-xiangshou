import { useCallback, useEffect, useState } from "react";
import type { OverviewDTO } from "@guard-care/contracts";
import { formatDateTime } from "@guard-care/domain-rules";
import { SoAlert, SoButton } from "soforge-design";
import { GuardLoader } from "../../components/feedback/GuardLoader";
import { api, errorMessage } from "../../lib/api";
import { useAuth } from "../../stores/auth";
import { OverviewInfoPanel } from "./components/OverviewInfoPanel";
import { OverviewKpiGrid } from "./components/OverviewKpiGrid";

export function OverviewPage() {
  const { user } = useAuth();
  const [data, setData] = useState<OverviewDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const countyId = user?.roleCode === "platform_admin" ? undefined : user?.countyId || undefined;
      const res = await api.get<OverviewDTO>("/admin/dashboard/overview", { query: { countyId } });
      setData(res);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [user?.roleCode, user?.countyId]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">值守总览 · Overview</div>
          <h1>经营总览</h1>
          <p>实时读取数据库统计；业务数据为空时返回 0，不展示占位假数。</p>
        </div>
        <SoButton variant="secondary" loading={loading} onClick={() => void load()}>
          刷新数据
        </SoButton>
      </div>

      {error && (
        <SoAlert
          type="error"
          title="概览加载失败"
          description={error}
          action={
            <SoButton size="small" variant="ghost" onClick={() => void load()}>
              重试
            </SoButton>
          }
        />
      )}

      {loading && !data && !error && (
        <div className="loader-panel">
          <GuardLoader variant="block" label="正在读取值守数据…" sub="经营总览 · 实时统计" />
        </div>
      )}

      {data && (
        <>
          <div className="meta-strip">
            <span>统计日：{data.date}</span>
            <span>范围：{data.countyId ? `县区 ${data.countyId}` : "全部县区"}</span>
            <span>生成时间：{formatDateTime(data.generatedAt)}</span>
          </div>
          <OverviewKpiGrid data={data} />
        </>
      )}

      <OverviewInfoPanel />
    </div>
  );
}
