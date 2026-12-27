import { useEffect, useState } from "react";
import { SoButton, SoCard, SoInput, SoTag, message } from "soforge-design";
import { ProfileAvatar } from "../../../components/account/ProfileAvatar";
import { CameraIcon } from "../../../components/icons";
import { useProfile, type RealNameStatus, type StaffProfile } from "../../../stores/profile";

interface Props {
  profile: StaffProfile;
  onEditAvatar: () => void;
  onEditRealName: () => void;
}

const NICKNAME_RE = /^[\u4e00-\u9fa5A-Za-z0-9_·]+$/;

function realStatusTone(status: RealNameStatus): "success" | "warning" | "default" {
  if (status === "已认证") return "success";
  if (status === "待复核") return "warning";
  return "default";
}

export function BasicInfoPanel({ profile, onEditAvatar, onEditRealName }: Props) {
  const { updateProfile } = useProfile();
  const [nickname, setNickname] = useState(profile.nickname);

  useEffect(() => {
    setNickname(profile.nickname);
  }, [profile.nickname]);

  const trimmed = nickname.trim();
  const dirty = trimmed !== profile.nickname;
  let nickError = "";
  if (dirty) {
    if (!trimmed) nickError = "昵称不能为空";
    else if (trimmed.length < 2 || trimmed.length > 20) nickError = "昵称需为 2–20 个字符";
    else if (!NICKNAME_RE.test(trimmed)) nickError = "仅支持中文、字母、数字、下划线与间隔号";
  }

  function saveNickname() {
    if (!dirty || nickError) return;
    updateProfile({ nickname: trimmed });
    message.success("昵称已更新（本地预览）");
  }

  return (
    <SoCard title="基本资料" description="昵称显示在右上角账号菜单；实名信息变更后需重新核验" className="profile-panel">
      <div className="profile-rows">
        <div className="profile-row">
          <div className="profile-row-label">头像</div>
          <div className="profile-row-value">
            <div className="profile-avatar-row">
              <ProfileAvatar profile={profile} size={42} />
              <div>
                <div className="profile-row-main">JPG / PNG，建议 1:1 正方形</div>
                <div className="profile-row-hint">不超过 2MB；保存后同步到右上角账号菜单与个人中心（本地预览）</div>
              </div>
            </div>
          </div>
          <div className="profile-row-action">
            <SoButton variant="secondary" size="small" leftIcon={<CameraIcon size={14} />} onClick={onEditAvatar}>
              更换头像
            </SoButton>
          </div>
        </div>

        <div className="profile-row">
          <div className="profile-row-label">昵称</div>
          <div className="profile-row-value">
            <div className="profile-nick-edit">
              <SoInput
                id="profile-nickname"
                value={nickname}
                onValueChange={setNickname}
                maxLength={20}
                autoComplete="off"
                invalid={Boolean(nickError)}
                aria-label="昵称"
              />
              <span className="profile-nick-count mono">{nickname.length}/20</span>
            </div>
            <div className="profile-row-hint">2–20 个字符，支持中文、字母、数字与下划线；保存后同步显示在右上角账号菜单。</div>
            {nickError && <div className="profile-nick-error">{nickError}</div>}
          </div>
          <div className="profile-row-action">
            <SoButton variant="primary" size="small" disabled={!dirty || Boolean(nickError)} onClick={saveNickname}>
              保存昵称
            </SoButton>
          </div>
        </div>

        <div className="profile-row">
          <div className="profile-row-label">实名信息</div>
          <div className="profile-row-value">
            <div className="profile-inline">
              <b>{profile.realName || "未登记"}</b>
              <SoTag tone={realStatusTone(profile.realStatus)} size="small">
                {profile.realStatus}
              </SoTag>
            </div>
            <div className="profile-row-hint">
              {profile.idMasked ? (
                <>
                  证件号 <span className="mono">{profile.idMasked}</span> · 仅脱敏展示；修改后需重新完成实名核验
                </>
              ) : (
                "尚未登记实名信息；登记后仅脱敏保存与展示证件号"
              )}
            </div>
          </div>
          <div className="profile-row-action">
            <SoButton variant="secondary" size="small" onClick={onEditRealName}>
              修改实名信息
            </SoButton>
          </div>
        </div>
      </div>
    </SoCard>
  );
}
