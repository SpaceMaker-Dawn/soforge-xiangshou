import { SoAvatar } from "soforge-design";
import { AVATAR_PRESETS, type StaffProfile } from "../../stores/profile";

interface Props {
  profile: StaffProfile | null;
  size?: number;
  className?: string;
}

/** Renders the staff avatar from the local profile (image upload or preset initial). */
export function ProfileAvatar({ profile, size = 36, className }: Props) {
  const avatar = profile?.avatar ?? { type: "initial" as const, text: "员", preset: "amber" as const };
  if (avatar.type === "image") {
    return <SoAvatar src={avatar.src} alt={profile?.realName || "头像"} size={size} className={className} />;
  }
  const preset = AVATAR_PRESETS[avatar.preset] ?? AVATAR_PRESETS.amber;
  return (
    <SoAvatar
      fallback={avatar.text}
      alt={profile?.realName || "头像"}
      size={size}
      className={className}
      style={{ background: preset.bg, color: preset.color, fontWeight: 800 }}
    />
  );
}
