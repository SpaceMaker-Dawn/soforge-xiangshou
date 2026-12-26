import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { TokenResult, UserDTO } from "@guard-care/contracts";
import { api } from "../lib/api";
import { tokenStore } from "../lib/tokenStore";

type AuthStatus = "loading" | "authenticated" | "anonymous";

interface AuthContextValue {
  status: AuthStatus;
  user: UserDTO | null;
  loginWithTokens: (res: TokenResult) => void;
  logout: () => Promise<void>;
  clearSession: () => void;
  reloadMe: () => Promise<UserDTO | null>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>("loading");
  const [user, setUser] = useState<UserDTO | null>(null);

  const clearSession = useCallback(() => {
    tokenStore.clear();
    setUser(null);
    setStatus("anonymous");
  }, []);

  const reloadMe = useCallback(async (): Promise<UserDTO | null> => {
    try {
      const me = await api.get<UserDTO>("/admin/me");
      setUser(me);
      setStatus("authenticated");
      return me;
    } catch {
      tokenStore.clear();
      setUser(null);
      setStatus("anonymous");
      return null;
    }
  }, []);

  useEffect(() => {
    if (tokenStore.getAccessToken()) {
      void reloadMe();
    } else {
      setStatus("anonymous");
    }
  }, [reloadMe]);

  useEffect(() => {
    return tokenStore.subscribe(() => {
      if (!tokenStore.getAccessToken()) {
        setUser(null);
        setStatus("anonymous");
      }
    });
  }, []);

  const loginWithTokens = useCallback((res: TokenResult) => {
    tokenStore.setTokens({ accessToken: res.accessToken, refreshToken: res.refreshToken });
    setUser(res.user);
    setStatus("authenticated");
  }, []);

  const logout = useCallback(async () => {
    const refreshToken = tokenStore.getRefreshToken();
    try {
      if (refreshToken) {
        await api.post("/admin/auth/logout", { refreshToken });
      }
    } catch {
      // 即使后端吊销失败，本地也必须清会话
    } finally {
      clearSession();
    }
  }, [clearSession]);

  const value = useMemo<AuthContextValue>(
    () => ({ status, user, loginWithTokens, logout, clearSession, reloadMe }),
    [status, user, loginWithTokens, logout, clearSession, reloadMe],
  );
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used within AuthProvider");
  return ctx;
}
