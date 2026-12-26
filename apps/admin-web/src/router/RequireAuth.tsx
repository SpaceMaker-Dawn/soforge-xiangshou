import type { ReactNode } from "react";
import { Navigate } from "react-router-dom";
import { useAuth } from "../stores/auth";

export function RequireAuth({ children }: { children: ReactNode }) {
  const { status } = useAuth();
  if (status !== "authenticated") return null;
  return <>{children}</>;
}

export function HomeRedirect() {
  return <Navigate to="/overview" replace />;
}
