import { useMemo, useState } from "react";
import qrcode from "qrcode-generator";

interface Props {
  secret: string;
  otpauthUri?: string;
}

type CopyTarget = "secret" | "uri";

async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // fall through to legacy path
  }
  try {
    const el = document.createElement("textarea");
    el.value = text;
    el.style.position = "fixed";
    el.style.opacity = "0";
    document.body.appendChild(el);
    el.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(el);
    return ok;
  } catch {
    return false;
  }
}

function buildQrSvg(uri: string): string {
  const qr = qrcode(0, "M");
  qr.addData(uri);
  qr.make();
  return qr.createSvgTag({ cellSize: 5, margin: 2, scalable: true });
}

/**
 * 首次登录绑定 MFA：同时提供「扫码」与「手动密钥」两种添加方式，
 * 二维码内容为 otpauth:// URI（与手动密钥同源）。
 */
export function MfaBindPanel({ secret, otpauthUri }: Props) {
  const [copied, setCopied] = useState<CopyTarget | null>(null);

  const qrSvg = useMemo(() => {
    if (!otpauthUri) return "";
    try {
      return buildQrSvg(otpauthUri);
    } catch {
      return "";
    }
  }, [otpauthUri]);

  async function handleCopy(target: CopyTarget, text: string) {
    const ok = await copyText(text);
    if (!ok) return;
    setCopied(target);
    window.setTimeout(() => setCopied((cur) => (cur === target ? null : cur)), 1800);
  }

  return (
    <div className="mfa-bind-box">
      <div className="mfa-bind-modes">
        <div className="mfa-bind-mode">
          <div className="mfa-bind-label">方式一 · 扫码添加</div>
          <div className="mfa-bind-qr-row">
            {qrSvg ? (
              <div
                className="mfa-qr"
                data-testid="mfa-qr"
                role="img"
                aria-label="MFA 绑定二维码"
                dangerouslySetInnerHTML={{ __html: qrSvg }}
              />
            ) : (
              <div className="mfa-qr mfa-qr-empty">二维码生成失败，请使用下方手动密钥</div>
            )}
            <div className="mfa-bind-tip">打开认证器 App（如 Microsoft Authenticator / Google Authenticator）扫一扫。</div>
          </div>
        </div>

        <div className="mfa-bind-mode">
          <div className="mfa-bind-label">方式二 · 手动输入密钥</div>
          <div className="mfa-secret-row">
            <code className="mfa-secret" data-testid="mfa-secret">
              {secret}
            </code>
            <button
              type="button"
              className="mfa-copy-btn"
              onClick={() => handleCopy("secret", secret)}
            >
              {copied === "secret" ? "已复制" : "复制密钥"}
            </button>
          </div>
          <div className="mfa-bind-tip">在认证器 App 中选择「手动输入密钥」，账户名填 admin，密钥类型选「基于时间」。</div>
          {otpauthUri && (
            <div className="mfa-uri">
              <div className="mfa-uri-row">
                <span>或复制 otpauth URI：</span>
                <button
                  type="button"
                  className="mfa-copy-btn"
                  onClick={() => handleCopy("uri", otpauthUri)}
                >
                  {copied === "uri" ? "已复制" : "复制 URI"}
                </button>
              </div>
              <code>{otpauthUri}</code>
            </div>
          )}
        </div>
      </div>
      <div className="mfa-bind-tip">仅本次展示，请妥善保存；绑定后下次登录只需动态码。</div>
    </div>
  );
}
