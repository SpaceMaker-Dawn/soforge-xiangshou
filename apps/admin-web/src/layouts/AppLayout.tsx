import { Outlet } from "react-router-dom";
import { RouteProgress } from "../components/feedback/RouteProgress";
import { IdleGuard } from "../components/idle/IdleGuard";
import { Sidebar } from "./components/Sidebar";
import { Topbar } from "./components/Topbar";

export function AppLayout() {
  return (
    <IdleGuard>
      <div className="wb-shell">
        <RouteProgress />
        <Sidebar />
        <div className="wb-main">
          <Topbar />
          <main className="wb-content">
            <Outlet />
          </main>
        </div>
      </div>
    </IdleGuard>
  );
}
