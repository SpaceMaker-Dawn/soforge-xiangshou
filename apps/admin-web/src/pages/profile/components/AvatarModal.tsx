import { useEffect, useRef, useState } from "react";
import { SoAlert, SoButton, SoModal, message } from "soforge-design";
import { ProfileAvatar } from "../../../components/account/ProfileAvatar";
import { CameraIcon } from "../../../components/icons";
import {
  AVATAR_PRESETS,
  AVATAR_PRESET_ORDER,
  useProfile,
  type AvatarPresetKey,
  type ProfileAvatar as ProfileAvatarValue,
  type StaffProfile,
} from "../../../stores/profile";

interface Props {
  open: boolean;
  profile: StaffProfile;
  onOpenChange: (open: boolean) => void;
}

const MAX_BYTES = 2 * 1024 * 1024;

/** Read a JPG/PNG file and center-crop/resize it to a 256px square data URL (keeps localStorage small). */
async function readAvatarFile(file: File): Promise<string> {
  if (!/^image\/(png|jpeg)$/.test(file.type)) throw new Error("仅支持 JPG / PNG 图片");
  if (file.size > MAX_BYTES) throw new Error("图片不能超过 2MB");
  const dataUrl = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(new Error("图片读取失败，请重试"));
    reader.readAsDataURL(file);
  });
  const image = await new Promise<HTMLImageElement>((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("图片解析失败，请更换图片"));
    img.src = dataUrl;
  });
  const side = Math.min(image.width, image.height);
  const sx = (image.width - side) / 2;
  const sy = (image.height - side) / 2;
  const canvas = document.createElement("canvas");
  canvas.width = 256;
  canvas.height = 256;
  const ctx = canvas.getContext("2d");
  if (!ctx) return dataUrl;
  ctx.drawImage(image, sx, sy, side, side, 0, 0, 256, 256);
  return canvas.toDataURL("image/jpeg", 0.86);
}

export function AvatarModal({ open, profile, onOpenChange }: Props) {
  const { updateProfile } = useProfile();
  const [draft, setDraft] = useState<ProfileAvatarValue>(profile.avatar);
  const [fileName, setFileName] = useState("");
  const [error, setError] = useState("");
  const fileRef = useRef<HTMLInputElement>(null);
  const initialLetter = (profile.realName || profile.nickname || "员").trim().slice(-1) || "员";

  useEffect(() => {
    if (!open) return;
    setDraft(profile.avatar);
    setFileName("");
    setError("");
  }, [open, profile.avatar]);

  function selectPreset(preset: AvatarPresetKey) {
    setDraft({ type: "initial", text: initialLetter, preset });
    setFileName("");
    setError("");
  }

  async function handleFile(file: File) {
    setError("");
    try {
      const src = await readAvatarFile(file);
      setDraft({ type: "image", src });
      setFileName(file.name);
    } catch (e) {
      setError(e instanceof Error ? e.message : "图片处理失败，请重试");
    }
  }

  function save() {
    updateProfile({ avatar: draft });
    message.success("头像已更新（本地预览）");
    onOpenChange(false);
  }

  const previewProfile: StaffProfile = { ...profile, avatar: draft };

  return (
    <SoModal
      open={open}
      onOpenChange={onOpenChange}
      title="更换头像"
      description="支持 JPG / PNG，建议 1:1 正方形，不超过 2MB；保存后立即显示在右上角账号菜单与个人中心（本地预览，不上传服务端）。"
      showFooter={false}
    >
      <div className="avatar-modal-body">
        {error && <SoAlert type="error" description={error} />}
        <div className="avatar-edit-box">
          <ProfileAvatar profile={previewProfile} size={76} className="avatar-preview" />
          <div className="avatar-edit-side">
            <div className="avatar-presets" role="group" aria-label="预设头像底色">
              {AVATAR_PRESET_ORDER.map((key) => {
                const preset = AVATAR_PRESETS[key];
                const selected = draft.type === "initial" && draft.preset === key;
                return (
                  <button
                    key={key}
                    type="button"
                    className="avatar-preset"
                    aria-pressed={selected}
                    aria-label={preset.label}
                    title={preset.label}
                    style={{ background: preset.bg, color: preset.color }}
                    onClick={() => selectPreset(key)}
                  >
                    {initialLetter}
                  </button>
                );
              })}
            </div>
            <input
              ref={fileRef}
              type="file"
              accept="image/png,image/jpeg"
              style={{ display: "none" }}
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = "";
                if (file) void handleFile(file);
              }}
            />
            <SoButton
              variant="secondary"
              size="small"
              leftIcon={<CameraIcon size={14} />}
              onClick={() => fileRef.current?.click()}
            >
              选择本地图片
            </SoButton>
            <div className="avatar-edit-hint">
              {fileName ? `已选择 ${fileName} · 保存后生效` : "未选择文件 · 也可以从上方预设底色中选择"}
            </div>
          </div>
        </div>
        <div className="modal-actions">
          <SoButton type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            取消
          </SoButton>
          <SoButton type="button" variant="primary" onClick={save}>
            保存头像
          </SoButton>
        </div>
      </div>
    </SoModal>
  );
}
