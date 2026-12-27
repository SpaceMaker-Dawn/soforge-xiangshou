import { useNavigate } from "react-router-dom";
import { roleLabel } from "@guard-care/contracts";
import { SoButton, SoCard, SoTag, message } from "soforge-design";
import { MailIcon } from "../../../components/icons";
import { shortScopeLabel, type StaffProfile } from "../../../stores/profile";

interface Props {
  profile: StaffProfile;
  onEditEmail: () => void;
  onEditPhone: () => void;
}

export function SecurityPanel({ profile, onEditEmail, onEditPhone }: Props) {
  const navigate = useNavigate();

  return (
    <SoCard
      title="账号与安全"
      description="邮箱与手机号变更需验证码校验（本地预览）；修改密码与退出登录走真实接口"
      className="profile-panel"
    >
      <div className="profile-rows">
        <div className="profile-row">
          <div className="profile-row-label">邮箱</div>
          <div className="profile-row-value">
            <div className="profile-inline">
              <span>{profile.email || "未绑定"}</span>
              <SoTag tone={profile.email ? "success" : "default"} size="small">
                {profile.email ? "当前邮箱" : "未绑定"}
              </SoTag>
            </div>
            <div className="profile-row-hint">用于登录、找回密码与接收安全通知</div>
          </div>
          <div className="profile-row-action">
            <SoButton variant="secondary" size="small" leftIcon={<MailIcon size={14} />} onClick={onEditEmail}>
              更换邮箱
            </SoButton>
          </div>
        </div>

        <div className="profile-row">
          <div className="profile-row-label">手机号</div>
          <div className="profile-row-value">
            <div className="profile-inline">
              <span className="mono">{profile.phoneMasked || "未绑定"}</span>
              <SoTag tone={profile.phoneMasked ? "success" : "default"} size="small">
                {profile.phoneMasked ? "已绑定" : "未绑定"}
              </SoTag>
            </div>
            <div className="profile-row-hint">用于找回密码短信验证与紧急联系</div>
          </div>
          <div className="profile-row-action">
            <SoButton variant="secondary" size="small" onClick={onEditPhone}>
              更换手机号
            </SoButton>
          </div>
        </div>

        <div className="profile-row">
          <div className="profile-row-label">登录密码</div>
          <div className="profile-row-value">
            <div className="profile-row-main">修改后其他会话全部失效</div>
            <div className="profile-row-hint">8–64 位且同时包含字母与数字；修改成功需重新登录（真实接口）</div>
          </div>
          <div className="profile-row-action">
            <SoButton variant="secondary" size="small" onClick={() => navigate("/change-password")}>
              修改密码
            </SoButton>
          </div>
        </div>

        <div className="profile-row">
          <div className="profile-row-label">两步验证（MFA）</div>
          <div className="profile-row-value">
            <div className="profile-inline">
              <span>{profile.mfaEnabled ? "已开启 · TOTP 动态码" : "未开启"}</span>
              <SoTag tone={profile.mfaEnabled ? "success" : "warning"} size="small">
                {profile.mfaEnabled ? "已绑定" : "未绑定"}
              </SoTag>
            </div>
            <div className="profile-row-hint">重置后需重新扫码绑定，旧动态码立即失效；重置入口由平台管理员处理</div>
          </div>
          <div className="profile-row-action">
            <SoButton
              variant="secondary"
              size="small"
              onClick={() => message.info("MFA 重置需由平台管理员处理（后端接口待上线）")}
            >
              重置 MFA
            </SoButton>
          </div>
        </div>

        <div className="profile-row">
          <div className="profile-row-label">当前会话</div>
          <div className="profile-row-value">
            <div className="profile-inline">
              <span>{profile.username}</span>
              <SoTag size="small" tone="info">
                {roleLabel(profile.roleCode)}
              </SoTag>
              <SoTag size="small">{shortScopeLabel(profile.countyId)}</SoTag>
            </div>
            <div className="profile-row-hint">操作者名称按写入时快照记录；修改昵称或实名不影响历史审计日志</div>
          </div>
          <div className="profile-row-action" />
        </div>
      </div>
    </SoCard>
  );
}
