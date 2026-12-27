import { HeroSection } from "./components/HeroSection";
import { StatStrip } from "./components/StatStrip";
import { ServicesSection } from "./components/ServicesSection";
import { FlowSection } from "./components/FlowSection";
import { PriceSection } from "./components/PriceSection";
import { BoundarySection } from "./components/BoundarySection";
import { TrustSection } from "./components/TrustSection";
import { PartnerSection } from "./components/PartnerSection";
import { FaqSection } from "./components/FaqSection";

/** 官网首页（单页 + 锚点）：按 design/website/index.html 的版块顺序组合。 */
export function HomePage() {
  return (
    <>
      <HeroSection />
      <StatStrip />
      <ServicesSection />
      <FlowSection />
      <PriceSection />
      <BoundarySection />
      <TrustSection />
      <PartnerSection />
      <FaqSection />
    </>
  );
}
