import { Outlet } from "react-router-dom";
import { IconSprite } from "../components/IconSprite";
import { SiteFooter } from "../components/SiteFooter";
import { SiteNav } from "../components/SiteNav";
import { ChannelModal } from "../components/modals/ChannelModal";
import { LegalModal } from "../components/modals/LegalModal";
import { SiteUiProvider } from "../stores/siteUi";

/** 官网布局壳：吸顶导航 + 页面主体（<Outlet/>）+ 页脚 + 全局弹窗。 */
export function SiteLayout() {
  return (
    <SiteUiProvider>
      <div className="site" id="site">
        <IconSprite />
        <SiteNav />
        <main id="top">
          <Outlet />
        </main>
        <SiteFooter />
      </div>
      <ChannelModal />
      <LegalModal />
    </SiteUiProvider>
  );
}
