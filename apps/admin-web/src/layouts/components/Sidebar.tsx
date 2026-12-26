import { NavLink, useNavigate } from "react-router-dom";
import { roleLabel } from "@guard-care/contracts";
import { BrandMark } from "../../components/brand/BrandLogo";
import { MENU_GROUPS } from "../../router/routes";
import { useAuth } from "../../stores/auth";

export function Sidebar() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  async function handleLogout() {
    await logout();
    navigate("/login", { replace: true });
  }

  return (
    <aside className="wb-sidebar">
      <div className="sidebar-brand">
        <BrandMark size={36} variant="tile" className="sidebar-mark" title="" />
        <div>
          <div className="sidebar-title">守伴运营后台</div>
          <div className="sidebar-sub">GUARDCARE OPS</div>
        </div>
      </div>

      <nav className="sidebar-nav" aria-label="运营后台导航">
        {MENU_GROUPS.map((group) => {
          const visible = group.items.filter((item) => !item.meta.roles?.length || item.meta.roles.includes(user?.roleCode ?? ""));
          if (visible.length === 0) return null;
          return (
            <div className="nav-group" key={group.label}>
              <div className="nav-group-title">
                <span className="nav-group-bar" />
                {group.label}
              </div>
              {visible.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  className={({ isActive }) => `nav-item${isActive ? " is-active" : ""}`}
                >
                  {item.label}
                </NavLink>
              ))}
            </div>
          );
        })}
      </nav>

      <div className="sidebar-user">
        <div className="sidebar-avatar">{user?.name?.slice(0, 1) ?? "员"}</div>
        <div className="sidebar-user-meta">
          <div className="sidebar-user-name">{user?.name ?? "—"}</div>
          <div className="sidebar-user-role">
            {roleLabel(user?.roleCode ?? "")} · {user?.countyId ? "县区范围受限" : "平台范围"}
          </div>
        </div>
        <button type="button" className="sidebar-logout" onClick={() => void handleLogout()}>
          退出
        </button>
      </div>
    </aside>
  );
}
