import { Icon } from "../../../components/Icon";
import { SITE_CONFIG } from "../../../config";
import { PARTNER } from "../../../content/site";
import { PartnerForm } from "./PartnerForm";

export function PartnerSection() {
  return (
    <section className="section" id="partner">
      <div className="wrap partner-grid">
        <div className="partner-copy">
          <span className="plate">{PARTNER.plate}</span>
          <h2 className="partner-title">
            {PARTNER.titleLead}
            <br />
            <em>{PARTNER.titleEm}</em>
          </h2>
          <p>{PARTNER.copy}</p>
          <ul className="partner-list">
            {PARTNER.points.map((point) => (
              <li key={point.lead}>
                <Icon name="check" />
                <span>
                  <b>{point.lead}</b>
                  {point.text}
                </span>
              </li>
            ))}
          </ul>
          <div className="partner-tel">
            <small>{PARTNER.telLabel}</small>
            <b className="num">
              {SITE_CONFIG.contactPhone}
              {PARTNER.telSuffix}
            </b>
          </div>
        </div>
        <PartnerForm />
      </div>
    </section>
  );
}
