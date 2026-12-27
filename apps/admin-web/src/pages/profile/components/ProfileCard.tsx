import { roleLabel } from "@guard-care/contracts";
import { SoButton, SoTag } from "soforge-design";
import { ProfileAvatar } from "../../../components/account/ProfileAvatar";
import { CameraIcon } from "../../../components/icons";
import type { RealNameStatus, StaffProfile } from "../../../stores/profile";

interface Props {
  profile: StaffProfile;
  onEditAvatar: () => void;
}

function realStatusTone(status: RealNameStatus): "success" | "warning" | "default" {
  if (status === "已认证") return "success";
  if (status === "待复核") return "warning";
  return "default";
}

export function ProfileCard({ profile, onEditAvatar }: Props) {
  return (
    <div className="profile-card">
      <div className="profile-cover">
        <span className="profile-cover-plate">STAFF · {profile.countyId ? "县区账号" : "平台账号"}</span>
        <span className="profile-cover-en">OPS · PROFILE</span>
      </div>
      <div className="profile-card-body">
        <div className="profile-avatar-wrap">
          <ProfileAvatar profile={profile} size={80} className="profile-avatar" />
          <button type="button" className="profile-avatar-edit" aria-label="更换头像" onClick={onEditAvatar}>
            <CameraIcon size={13} />
          </button>
        </div>
        <h3>{profile.nickname}</h3>
        <div className="profile-account mono">账号 {profile.username}</div>
        <div className="profile-real">
          实名：<b>{profile.realName || "未登记"}</b>
          <SoTag tone={realStatusTone(profile.realStatus)} size="small">
            {profile.realStatus}
          </SoTag>
        </div>
        <div className="profile-tags">
          <SoTag tone="info" size="small" mono>
            role:{profile.roleCode}
          </SoTag>
          <SoTag size="small" mono>
            ops_read
          </SoTag>
        </div>
        <div className="profile-meta">
          <div>
            <span>账号</span>
            <b className="mono">{profile.username}</b>
          </div>
          <div>
            <span>数据范围</span>
            <b>{profile.countyId ? "县区范围" : "平台范围（*）"}</b>
          </div>
          <div>
            <span>角色</span>
            <b>{roleLabel(profile.roleCode)}</b>
          </div>
          <div>
            <span>两步验证</span>
            <b>{profile.mfaEnabled ? "已开启" : "未开启"}</b>
          </div>
        </div>
        <SoButton variant="secondary" block leftIcon={<CameraIcon size={15} />} onClick={onEditAvatar}>
          更换头像
        </SoButton>
      </div>
    </div>
  );
}
