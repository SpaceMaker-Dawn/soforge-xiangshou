import type { CaptchaResult } from "@guard-care/contracts";
import { SoField, SoInput } from "soforge-design";

interface Props {
  captcha: CaptchaResult | null;
  captchaLoading: boolean;
  code: string;
  onCodeChange: (v: string) => void;
  onRefresh: () => void;
  error?: string;
}

export function CaptchaField({ captcha, captchaLoading, code, onCodeChange, onRefresh, error }: Props) {
  return (
    <SoField label="图形验证码" error={error} required>
      <div className="captcha-row">
        <SoInput
          id="captcha-code"
          value={code}
          onValueChange={onCodeChange}
          placeholder="输入右侧 4 位验证码"
          autoComplete="off"
          maxLength={4}
          invalid={Boolean(error)}
        />
        <button
          type="button"
          className="captcha-img"
          onClick={onRefresh}
          disabled={captchaLoading || !captcha}
          aria-label="刷新图形验证码"
          title="点击刷新图形验证码"
        >
          {captchaLoading || !captcha ? (
            <span className="captcha-placeholder">加载中…</span>
          ) : (
            <img src={captcha.imageDataUrl} alt="图形验证码" width={132} height={44} />
          )}
        </button>
      </div>
    </SoField>
  );
}
