import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";
import type { LegalDocKey } from "../content/legal";

interface SiteUiValue {
  /** 下单方式弹窗是否打开 */
  channelOpen: boolean;
  /** 预选的服务名（从服务面板点「用 X 下单」进入时展示） */
  channelPreset: string | null;
  openChannel: (preset?: string) => void;
  closeChannel: () => void;
  /** 合规文书弹窗是否打开 */
  legalOpen: boolean;
  legalKey: LegalDocKey;
  openLegal: (key?: LegalDocKey) => void;
  closeLegal: () => void;
}

const SiteUiContext = createContext<SiteUiValue | null>(null);

/** 官网全局浮层状态：下单方式弹窗 + 合规文书弹窗（由 SiteLayout 统一渲染）。 */
export function SiteUiProvider({ children }: { children: ReactNode }) {
  const [channelOpen, setChannelOpen] = useState(false);
  const [channelPreset, setChannelPreset] = useState<string | null>(null);
  const [legalOpen, setLegalOpen] = useState(false);
  const [legalKey, setLegalKey] = useState<LegalDocKey>("privacy");

  const openChannel = useCallback((preset?: string) => {
    setChannelPreset(preset ?? null);
    setChannelOpen(true);
  }, []);
  const closeChannel = useCallback(() => setChannelOpen(false), []);
  const openLegal = useCallback((key?: LegalDocKey) => {
    if (key) setLegalKey(key);
    setLegalOpen(true);
  }, []);
  const closeLegal = useCallback(() => setLegalOpen(false), []);

  const value = useMemo<SiteUiValue>(
    () => ({ channelOpen, channelPreset, openChannel, closeChannel, legalOpen, legalKey, openLegal, closeLegal }),
    [channelOpen, channelPreset, openChannel, closeChannel, legalOpen, legalKey, openLegal, closeLegal],
  );

  return <SiteUiContext.Provider value={value}>{children}</SiteUiContext.Provider>;
}

export function useSiteUi(): SiteUiValue {
  const ctx = useContext(SiteUiContext);
  if (!ctx) throw new Error("useSiteUi 必须在 SiteUiProvider 内使用");
  return ctx;
}
