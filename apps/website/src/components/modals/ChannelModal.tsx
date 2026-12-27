import { message, SoButton, SoModal, SoTag } from "soforge-design";
import { SITE_CONFIG, telHref } from "../../config";
import { useSiteUi } from "../../stores/siteUi";

function MiniProgramQr() {
  return (
    <svg width="56" height="56" viewBox="0 0 56 56" aria-hidden="true">
      <rect width="56" height="56" rx="6" fill="#fff" />
      <g fill="#12211D">
        <rect x="6" y="6" width="14" height="14" rx="2" />
        <rect x="10" y="10" width="6" height="6" fill="#fff" />
        <rect x="36" y="6" width="14" height="14" rx="2" />
        <rect x="40" y="10" width="6" height="6" fill="#fff" />
        <rect x="6" y="36" width="14" height="14" rx="2" />
        <rect x="10" y="40" width="6" height="6" fill="#fff" />
        <rect x="25" y="8" width="6" height="6" />
        <rect x="25" y="18" width="6" height="6" />
        <rect x="8" y="26" width="6" height="6" />
        <rect x="18" y="26" width="6" height="6" />
        <rect x="28" y="27" width="10" height="10" rx="2" fill="#0E6B5C" />
        <rect x="40" y="26" width="8" height="6" />
        <rect x="26" y="43" width="8" height="6" />
        <rect x="38" y="40" width="10" height="10" rx="2" />
      </g>
    </svg>
  );
}

/** 下单方式弹窗：官网不直接收款下单，只引导到委托人 App / 微信小程序 / 县站客服。 */
export function ChannelModal() {
  const { channelOpen, channelPreset, closeChannel } = useSiteUi();
  const phone = SITE_CONFIG.contactPhone;
  const appUrl = SITE_CONFIG.appDownloadUrl.trim();
  const description = channelPreset
    ? `已为你预选「${channelPreset}」服务，请选择下单方式；进入后可继续选择具体服务与时间。`
    : "推荐用委托人 App 或微信小程序，全程能看到陪护员到院、服务记录与交接单。";

  return (
    <SoModal
      open={channelOpen}
      onOpenChange={(next) => {
        if (!next) closeChannel();
      }}
      title="选择下单方式"
      description={description}
      showFooter={false}
      className="channel-modal"
    >
      <div className="cm-grid">
        <div className="cm-card reco">
          <h4>
            委托人 App <SoTag tone="success" size="small">推荐</SoTag>
          </h4>
          <p>Android 版，适合常在外地的子女。看实时进度、记录照片、确认交接单、开发票都在这里。</p>
          {appUrl ? (
            <a className="btn btn-primary btn-sm" href={appUrl} target="_blank" rel="noreferrer">
              下载 App
            </a>
          ) : (
            <SoButton className="btn btn-primary btn-sm" onClick={() => message.info("App 下载地址即将开放，可先通过县站客服下单")}>
              下载 App
            </SoButton>
          )}
        </div>
        <div className="cm-card">
          <h4>微信小程序</h4>
          <p>不用装应用，适合转发给家里人一起看进度。</p>
          <div className="cm-qr" aria-label="小程序码示意（上线后替换）">
            <MiniProgramQr />
          </div>
          <SoButton className="btn btn-ghost btn-sm" onClick={() => message.info("小程序码上线后在此展示，当前可通过委托人 App 或县站客服下单")}>
            查看小程序码
          </SoButton>
        </div>
        <div className="cm-card">
          <h4>电话找县站客服</h4>
          <p>不习惯用手机操作的老人家属，可以直接打电话，客服协助代客建单。</p>
          <div className="cm-phone num">{phone}</div>
          <a className="btn btn-ghost btn-sm" href={telHref(phone)}>
            拨打客服
          </a>
        </div>
      </div>
      <p className="cm-note">官网不直接收款下单：所有订单都进入委托人 App / 微信小程序或由客服代建，便于签署合同、单独同意与查看服务留痕。</p>
    </SoModal>
  );
}
