import { SoButton } from "soforge-design";
import { SITE_CONFIG, telHref } from "../config";
import { MOBILE_NAV_LINKS, NAV_LINKS } from "../content/site";
import { useSiteUi } from "../stores/siteUi";
import { BrandMark } from "./BrandMark";

export function SiteNav() {
  const { openChannel } = useSiteUi();
  return (
    <header className="site-nav">
      <div className="wrap nav-in">
        <BrandMark />
        <nav className="nav-links" aria-label="页面导航">
          {NAV_LINKS.map((link) => (
            <a key={link.href} href={link.href}>
              {link.label}
            </a>
          ))}
        </nav>
        <div className="nav-right">
          <a className="nav-tel" href={telHref(SITE_CONFIG.contactPhone)}>
            {SITE_CONFIG.contactPhone}
            <small>每日 08:00–20:00 · 县站客服</small>
          </a>
          <SoButton className="btn btn-primary btn-nav" onClick={() => openChannel()}>
            开始下单
          </SoButton>
        </div>
      </div>
      <nav className="m-nav" aria-label="移动端快捷导航">
        {MOBILE_NAV_LINKS.map((link) => (
          <a key={link.href} href={link.href}>
            {link.label}
          </a>
        ))}
      </nav>
    </header>
  );
}
