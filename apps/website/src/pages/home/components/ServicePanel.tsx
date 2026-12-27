import { Icon } from "../../../components/Icon";
import type { ServiceInfo } from "../../../content/services";
import { useSiteUi } from "../../../stores/siteUi";

export function ServicePanel({ service }: { service: ServiceInfo }) {
  const { openChannel } = useSiteUi();
  return (
    <div className="svc-panel" id="svcPanel" role="tabpanel" aria-live="polite" aria-labelledby={`svc-tab-${service.key}`}>
      <div className="svc-panel-top">
        <span className="svc-big-ico">
          <Icon name={service.icon} />
        </span>
        <div>
          <h3>{service.name}</h3>
          <div className="sub">{service.sub}</div>
        </div>
        <div className="svc-price">
          <div className="v">
            {service.price}
            <small>{service.unit}</small>
          </div>
          <div className="n">{service.note}</div>
        </div>
      </div>
      <div className="svc-cols">
        <div className="svc-list do">
          <h4>包含在内的</h4>
          <ul>
            {service.doList.map((item) => (
              <li key={item}>
                <Icon name="check" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className="svc-list dont">
          <h4>不包含、也不做的</h4>
          <ul>
            {service.dontList.map((item) => (
              <li key={item}>
                <Icon name="x" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
      <div className="svc-panel-foot">
        <p>{service.foot}</p>
        <button type="button" className="btn btn-primary btn-sm" onClick={() => openChannel(service.name)}>
          用「{service.name}」下单 →
        </button>
      </div>
    </div>
  );
}
