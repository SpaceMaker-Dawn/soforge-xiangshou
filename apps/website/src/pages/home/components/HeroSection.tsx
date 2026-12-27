import { SoButton } from "soforge-design";
import { Icon } from "../../../components/Icon";
import { HERO } from "../../../content/site";
import { useSiteUi } from "../../../stores/siteUi";
import { SignBoard } from "./SignBoard";

export function HeroSection() {
  const { openChannel } = useSiteUi();
  return (
    <section className="hero" id="hero">
      <div className="wrap hero-grid">
        <div>
          <span className="plate">
            {HERO.plate} <small>{HERO.plateSmall}</small>
          </span>
          <h1>
            <span>{HERO.titleLead}</span>
            <span>
              <em>{HERO.titleEmphasis}</em>
            </span>
          </h1>
          <p className="hero-lede">{HERO.lede}</p>
          <div className="hero-cta">
            <SoButton className="btn btn-primary" onClick={() => openChannel()}>
              {HERO.ctaPrimary}
              <Icon name="chev-r" className="ico hero-cta-ico" />
            </SoButton>
            <a className="btn btn-ghost hero-cta-link" href="#price">
              {HERO.ctaSecondary}
            </a>
          </div>
          <div className="hero-trust">
            {HERO.trust.map((item) => (
              <span key={item.label}>
                <Icon name={item.icon} />
                {item.label}
              </span>
            ))}
          </div>
        </div>
        <SignBoard />
      </div>
    </section>
  );
}
