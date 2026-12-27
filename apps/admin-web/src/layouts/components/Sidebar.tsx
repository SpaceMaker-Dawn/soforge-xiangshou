import { NavLink } from "react-router-dom";
import { BrandMark } from "../../components/brand/BrandLogo";
import { MENU_GROUPS } from "../../router/routes";
import { useAuth } from "../../stores/auth";

export function Sidebar() {
  const { user } = useAuth();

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
    </aside>
  );
}
