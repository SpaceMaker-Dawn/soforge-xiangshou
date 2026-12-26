import { useCallback, useEffect, useState } from "react";
import type { CreateStaffInput, ListStaffResult, StaffItem } from "@guard-care/contracts";
import { SoAlert, SoButton, SoCard } from "soforge-design";
import { APP_CONFIG } from "../../config";
import { api, errorMessage } from "../../lib/api";
import { AccountTable } from "./components/AccountTable";
import { ChangeRoleModal } from "./components/ChangeRoleModal";
import { CreateAccountModal } from "./components/CreateAccountModal";
import { RoleMatrixPanel } from "./components/RoleMatrixPanel";

export function AccountsPage() {
  const [items, setItems] = useState<StaffItem[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [createError, setCreateError] = useState("");
  const [roleTarget, setRoleTarget] = useState<StaffItem | null>(null);
  const [roleError, setRoleError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const loadFirst = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await api.get<ListStaffResult>("/admin/staff-users", { query: { limit: 20 } });
      setItems(res.items);
      setNextCursor(res.nextCursor);
      setHasMore(res.hasMore);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, []);

  const loadMore = useCallback(async () => {
    if (!nextCursor) return;
    setLoading(true);
    try {
      const res = await api.get<ListStaffResult>("/admin/staff-users", { query: { limit: 20, cursor: nextCursor } });
      setItems((prev) => [...prev, ...res.items]);
      setNextCursor(res.nextCursor);
      setHasMore(res.hasMore);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [nextCursor]);

  useEffect(() => {
    void loadFirst();
  }, [loadFirst]);

  async function handleCreate(input: CreateStaffInput) {
    setSubmitting(true);
    setCreateError("");
    try {
      await api.post<StaffItem>("/admin/staff-users", input);
      setCreateOpen(false);
      await loadFirst();
    } catch (e) {
      setCreateError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  async function handleChangeRole(roleCode: string, reason: string) {
    if (!roleTarget) return;
    setSubmitting(true);
    setRoleError("");
    try {
      await api.patch<StaffItem>(`/admin/staff-users/${roleTarget.id}/role`, { roleCode, reason });
      setRoleTarget(null);
      await loadFirst();
    } catch (e) {
      setRoleError(errorMessage(e));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">系统与审计 · IAM</div>
          <h1>账号与权限</h1>
          <p>管理身份与 Casbin 角色绑定；首个超管由系统初始化创建且受保护；系统身份写入 system_actors，不占员工席位、不登录。</p>
        </div>
        <div className="page-actions">
          <SoButton variant="secondary" loading={loading} onClick={() => void loadFirst()}>
            刷新
          </SoButton>
          <SoButton
            variant="primary"
            onClick={() => {
              setCreateError("");
              setCreateOpen(true);
            }}
          >
            新建账号
          </SoButton>
        </div>
      </div>

      {error && (
        <SoAlert
          type="error"
          title="账号列表加载失败"
          description={error}
          action={
            <SoButton size="small" variant="ghost" onClick={() => void loadFirst()}>
              重试
            </SoButton>
          }
        />
      )}

      <SoCard
        title="后台账号"
        description="超管 / 经理 / 运营 / 客服 / 财务；ops_read 仅作只读权限底座，不单列为登录身份。"
      >
        <AccountTable
          items={items}
          loading={loading}
          hasMore={hasMore}
          onLoadMore={() => void loadMore()}
          onOpenRole={(item) => {
            setRoleError("");
            setRoleTarget(item);
          }}
        />
      </SoCard>

      <SoCard title="角色权限矩阵（摘要）" description="两层校验：Casbin 判角色能否调用该路由，应用层再判县区 / 资源归属（DataScope）。">
        <RoleMatrixPanel />
      </SoCard>

      <CreateAccountModal
        open={createOpen}
        submitting={submitting}
        error={createError}
        defaultCountyId={APP_CONFIG.defaultCountyId}
        onOpenChange={(open) => {
          setCreateOpen(open);
          if (!open) setCreateError("");
        }}
        onSubmit={(input) => void handleCreate(input)}
      />
      <ChangeRoleModal
        target={roleTarget}
        submitting={submitting}
        error={roleError}
        onClose={() => {
          setRoleTarget(null);
          setRoleError("");
        }}
        onSubmit={(role, reason) => void handleChangeRole(role, reason)}
      />
    </div>
  );
}
