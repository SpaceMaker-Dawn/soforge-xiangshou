import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";
import { useAuth } from "./auth";

export type AvatarPresetKey = "amber" | "green" | "ink" | "blue";

export type ProfileAvatar =
  | { type: "initial"; text: string; preset: AvatarPresetKey }
  | { type: "image"; src: string };

export type RealNameStatus = "未登记" | "待复核" | "已认证";

export interface ProfileOverrides {
  nickname?: string;
  avatar?: ProfileAvatar;
  realName?: string;
  idMasked?: string;
  realStatus?: RealNameStatus;
  email?: string;
  phoneMasked?: string;
}

export interface StaffProfile {
  userId: string;
  username: string;
  roleCode: string;
  roleName: string;
  countyId: string;
  mfaEnabled: boolean;
  nickname: string;
  avatar: ProfileAvatar;
  realName: string;
  idMasked: string;
  realStatus: RealNameStatus;
  email: string;
  phoneMasked: string;
}

export const AVATAR_PRESETS: Record<AvatarPresetKey, { label: string; bg: string; color: string }> = {
  amber: { label: "守夜灯", bg: "#FBF0D6", color: "#7C4D06" },
  green: { label: "松绿", bg: "#0E6B5C", color: "#FFFFFF" },
  ink: { label: "深墨", bg: "#12211D", color: "#E7A53C" },
  blue: { label: "导视蓝", bg: "#2F5F89", color: "#FFFFFF" },
};

export const AVATAR_PRESET_ORDER: AvatarPresetKey[] = ["amber", "green", "ink", "blue"];

const STORAGE_KEY = "gc_admin_profile_overrides_v1";

type OverridesMap = Record<string, ProfileOverrides>;

function readOverrides(): OverridesMap {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    return parsed as OverridesMap;
  } catch {
    return {};
  }
}

function writeOverrides(next: OverridesMap): boolean {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
    return true;
  } catch {
    return false;
  }
}

function initialText(realName: string): string {
  const trimmed = realName.trim();
  return trimmed ? trimmed.slice(-1) : "员";
}

function buildProfile(user: ReturnType<typeof useAuth>["user"], overrides: ProfileOverrides): StaffProfile | null {
  if (!user) return null;
  const realName = overrides.realName ?? user.name ?? "";
  const avatar: ProfileAvatar =
    overrides.avatar && (overrides.avatar.type === "image" ? Boolean(overrides.avatar.src) : Boolean(overrides.avatar.text))
      ? overrides.avatar
      : { type: "initial", text: initialText(realName), preset: "amber" };
  return {
    userId: user.id,
    username: user.username,
    roleCode: user.roleCode,
    roleName: user.roleName,
    countyId: user.countyId,
    mfaEnabled: Boolean(user.mfaEnabled),
    nickname: overrides.nickname ?? user.name ?? user.username,
    avatar,
    realName,
    idMasked: overrides.idMasked ?? "",
    realStatus: overrides.realStatus ?? "未登记",
    email: overrides.email ?? user.email ?? "",
    phoneMasked: overrides.phoneMasked ?? user.phoneMasked ?? "",
  };
}

interface ProfileContextValue {
  profile: StaffProfile | null;
  updateProfile: (patch: Partial<ProfileOverrides>) => void;
}

const ProfileContext = createContext<ProfileContextValue | null>(null);

/**
 * 个人资料本地预览层：后端个人资料自助修改接口尚未上线，
 * 头像 / 昵称 / 实名信息 / 邮箱 / 手机号的修改仅保存在本机 localStorage，
 * 不改变服务端账号与登录凭证；接入后端后由真实接口替换本 Provider 的持久化实现。
 */
export function ProfileProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const [overridesMap, setOverridesMap] = useState<OverridesMap>(() => readOverrides());

  const profile = useMemo(() => buildProfile(user, user ? overridesMap[user.id] ?? {} : {}), [user, overridesMap]);

  const updateProfile = useCallback(
    (patch: Partial<ProfileOverrides>) => {
      if (!user) return;
      setOverridesMap((prev) => {
        const current = buildProfile(user, prev[user.id] ?? {});
        const nextPatch: Partial<ProfileOverrides> = { ...patch };
        if (patch.realName && current && current.avatar.type === "initial") {
          nextPatch.avatar = { ...current.avatar, text: initialText(patch.realName) };
        }
        const next: OverridesMap = {
          ...prev,
          [user.id]: { ...(prev[user.id] ?? {}), ...nextPatch },
        };
        writeOverrides(next);
        return next;
      });
    },
    [user],
  );

  const value = useMemo<ProfileContextValue>(() => ({ profile, updateProfile }), [profile, updateProfile]);
  return <ProfileContext.Provider value={value}>{children}</ProfileContext.Provider>;
}

export function useProfile(): ProfileContextValue {
  const ctx = useContext(ProfileContext);
  if (!ctx) throw new Error("useProfile must be used within ProfileProvider");
  return ctx;
}

export function shortScopeLabel(countyId: string | null | undefined): string {
  if (!countyId) return "平台范围（*）";
  return countyId.length > 8 ? `县区 ${countyId.slice(0, 8)}…` : `县区 ${countyId}`;
}
