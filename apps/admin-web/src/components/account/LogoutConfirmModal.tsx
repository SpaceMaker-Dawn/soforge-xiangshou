import { SoButton, SoModal } from "soforge-design";

interface Props {
  open: boolean;
  loading?: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}

/** Shared logout confirmation used by the topbar account menu and the profile page. */
export function LogoutConfirmModal({ open, loading = false, onOpenChange, onConfirm }: Props) {
  return (
    <SoModal
      open={open}
      onOpenChange={onOpenChange}
      title="退出当前账号？"
      description="退出后将清除本机会话与未保存的资料修改；下次登录仍需账号或邮箱 + 密码 + 图形验证码 + MFA 两步验证。"
      showFooter={false}
      size="small"
    >
      <div className="modal-actions">
        <SoButton type="button" variant="ghost" onClick={() => onOpenChange(false)} disabled={loading}>
          取消
        </SoButton>
        <SoButton type="button" variant="danger" loading={loading} onClick={onConfirm}>
          退出登录
        </SoButton>
      </div>
    </SoModal>
  );
}
