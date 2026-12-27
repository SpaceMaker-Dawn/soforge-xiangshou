import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { SoAlert, SoButton } from "soforge-design";
import { LogoutConfirmModal } from "../../components/account/LogoutConfirmModal";
import { LogoutIcon } from "../../components/icons";
import { useAuth } from "../../stores/auth";
import { useProfile } from "../../stores/profile";
import { AvatarModal } from "./components/AvatarModal";
import { BasicInfoPanel } from "./components/BasicInfoPanel";
import { ContactModal } from "./components/ContactModal";
import { ProfileCard } from "./components/ProfileCard";
import { RealNameModal } from "./components/RealNameModal";
import { SecurityPanel } from "./components/SecurityPanel";

export function ProfilePage() {
  const { logout } = useAuth();
  const { profile } = useProfile();
  const navigate = useNavigate();
  const [avatarOpen, setAvatarOpen] = useState(false);
  const [realOpen, setRealOpen] = useState(false);
  const [contactMode, setContactMode] = useState<"email" | "phone" | null>(null);
  const [logoutOpen, setLogoutOpen] = useState(false);
  const [loggingOut, setLoggingOut] = useState(false);

  if (!profile) return null;

  async function handleLogout() {
    setLoggingOut(true);
    try {
      await logout();
      setLogoutOpen(false);
      navigate("/login", { replace: true });
    } finally {
      setLoggingOut(false);
    }
  }

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">我的账号 · Profile</div>
          <h1>个人中心</h1>
          <p>维护头像、昵称、实名信息与联系方式；敏感信息仅脱敏展示，修改密码与退出登录仍走服务端真实接口。</p>
        </div>
        <div className="page-actions">
          <SoButton variant="secondary" leftIcon={<LogoutIcon size={15} />} onClick={() => setLogoutOpen(true)}>
            退出登录
          </SoButton>
        </div>
      </div>

      <SoAlert
        type="info"
        title="本地预览说明"
        description="后端个人资料自助修改接口尚未上线：头像、昵称、实名信息、邮箱与手机号的修改仅保存在本机浏览器（localStorage），不会同步到服务端账号或登录凭证；接入后端后改为服务端校验与审计留痕。"
      />

      <div className="profile-layout">
        <div className="profile-side">
          <ProfileCard profile={profile} onEditAvatar={() => setAvatarOpen(true)} />
          <SoAlert
            type="info"
            description="实名信息与联系方式仅用于账号安全与审计追溯；证件号、手机号仅脱敏展示，页面不回显完整号码。"
          />
        </div>
        <div className="profile-main">
          <BasicInfoPanel
            profile={profile}
            onEditAvatar={() => setAvatarOpen(true)}
            onEditRealName={() => setRealOpen(true)}
          />
          <SecurityPanel
            profile={profile}
            onEditEmail={() => setContactMode("email")}
            onEditPhone={() => setContactMode("phone")}
          />
        </div>
      </div>

      <AvatarModal open={avatarOpen} profile={profile} onOpenChange={setAvatarOpen} />
      <RealNameModal open={realOpen} profile={profile} onOpenChange={setRealOpen} />
      <ContactModal mode={contactMode} profile={profile} onClose={() => setContactMode(null)} />
      <LogoutConfirmModal
        open={logoutOpen}
        loading={loggingOut}
        onOpenChange={setLogoutOpen}
        onConfirm={() => void handleLogout()}
      />
    </div>
  );
}
