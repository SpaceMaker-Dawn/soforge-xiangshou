import { useState, type KeyboardEvent } from "react";
import { SERVICES, type ServiceKey } from "../../../content/services";
import { ServicePanel } from "./ServicePanel";

export function ServicesSection() {
  const [active, setActive] = useState<ServiceKey>(SERVICES[0].key);
  const current = SERVICES.find((s) => s.key === active) ?? SERVICES[0];

  function handleKeyDown(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const keys = ["ArrowDown", "ArrowUp", "ArrowRight", "ArrowLeft", "Home", "End"];
    if (!keys.includes(event.key)) return;
    event.preventDefault();
    let nextIndex = index;
    if (event.key === "Home") nextIndex = 0;
    else if (event.key === "End") nextIndex = SERVICES.length - 1;
    else {
      const step = event.key === "ArrowDown" || event.key === "ArrowRight" ? 1 : -1;
      nextIndex = (index + step + SERVICES.length) % SERVICES.length;
    }
    const next = SERVICES[nextIndex];
    setActive(next.key);
    document.getElementById(`svc-tab-${next.key}`)?.focus();
  }

  return (
    <section className="section" id="services">
      <div className="wrap">
        <div className="sec-head">
          <div>
            <span className="plate">提供什么</span>
            <h2>
              四项服务，<em>各有各的边界。</em>
            </h2>
          </div>
          <p>点左边切换服务，看每一项包含什么、不做什么、参考价多少。具体以服务当日价目表与签署的合同为准。</p>
        </div>
        <div className="svc-grid">
          <div className="svc-rail" role="tablist" aria-label="服务列表" aria-orientation="vertical">
            {SERVICES.map((service, index) => (
              <button
                key={service.key}
                id={`svc-tab-${service.key}`}
                type="button"
                className="svc-tab"
                role="tab"
                aria-selected={service.key === active}
                aria-controls="svcPanel"
                tabIndex={service.key === active ? 0 : -1}
                onClick={() => setActive(service.key)}
                onKeyDown={(event) => handleKeyDown(event, index)}
              >
                <span className="no">{service.no}</span>
                <span>
                  <b>{service.name}</b>
                  <small>{service.short}</small>
                </span>
                <span className="arr" aria-hidden="true">
                  →
                </span>
              </button>
            ))}
          </div>
          <ServicePanel service={current} />
        </div>
      </div>
    </section>
  );
}
