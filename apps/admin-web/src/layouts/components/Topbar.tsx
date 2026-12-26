import { useLocation, useMatches } from "react-router-dom";
import { roleLabel } from "@guard-care/contracts";
import { formatDateTime } from "@guard-care/domain-rules";
import { useAuth } from "../../stores/auth";
import type { RouteHandle } from "../../router/types";

export function Topbar() {
  const { user } = useAuth();
  const location = useLocation();
  const matches = useMatches();
  const deepest = matches[matches.length - 1];
  const meta = (deepest?.handle as RouteHandle | undefined)?.meta ?? { title: "" };

  return (
    <header className="wb-topbar">
      <div>
        <div className="wb-crumb">
          <span>运营后台</span>
          <span className="sep">/</span>
          <span>{meta.menuGroup ?? "工作台"}</span>
          <span className="sep">/</span>
          <strong>{meta.title}</strong>
        </div>
        <div className="wb-path">
          {location.pathname} · 最近刷新 {formatDateTime(Date.now())}
        </div>
      </div>
      <div className="wb-topbar-right">
        <span className="scope-pill">{user?.countyId ? `县区 ${user.countyId.slice(0, 8)}…` : "平台范围（*）"}</span>
        <span className="identity-pill">
          {user?.name} · {roleLabel(user?.roleCode ?? "")}
        </span>
      </div>
    </header>
  );
}
