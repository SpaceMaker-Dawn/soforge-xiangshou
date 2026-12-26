import { Outlet } from "react-router-dom";
import { Sidebar } from "./components/Sidebar";
import { Topbar } from "./components/Topbar";

export function AppLayout() {
  return (
    <div className="wb-shell">
      <Sidebar />
      <div className="wb-main">
        <Topbar />
        <main className="wb-content">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
