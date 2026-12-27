import { SITE_CONFIG, telHref } from "../config";
import { FOOTER } from "../content/site";
import { LEGAL_TABS } from "../content/legal";
import { useSiteUi } from "../stores/siteUi";
import { BrandMark } from "./BrandMark";

export function SiteFooter() {
  const { openLegal } = useSiteUi();
  return (
    <footer className="site-foot">
      <div className="wrap">
        <div className="foot-top">
          <div className="foot-brand">
            <BrandMark className="brand" label="守伴 GuardCare" />
            <div className="foot-slogan">{FOOTER.slogan}</div>
          </div>
          <div className="foot-cols">
            <div>
              <h4>服务</h4>
              {FOOTER.serviceLinks.map((link) => (
                <a key={link.label} href={link.href}>
                  {link.label}
                </a>
              ))}
            </div>
            <div>
              <h4>了解守伴</h4>
              {FOOTER.aboutLinks.map((link) => (
                <a key={link.label} href={link.href}>
                  {link.label}
                </a>
              ))}
            </div>
            <div>
              <h4>联系我们</h4>
              <a className="num" href={telHref(SITE_CONFIG.contactPhone)}>
                {SITE_CONFIG.contactPhone}
              </a>
              <span>{FOOTER.hours}</span>
              <span>{FOOTER.address}</span>
            </div>
          </div>
        </div>
        <div className="foot-bottom">
          <p>{FOOTER.legalNotice}</p>
          <div className="foot-bottom-right">
            <span>{FOOTER.copyright}</span>
            <div className="foot-legal-links">
              {LEGAL_TABS.map((tab) => (
                <button key={tab.key} type="button" onClick={() => openLegal(tab.key)}>
                  {tab.label}
                </button>
              ))}
            </div>
          </div>
        </div>
      </div>
    </footer>
  );
}
