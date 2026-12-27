import { useState } from "react";
import { BOUNDARY } from "../../../content/site";
import { Icon } from "../../../components/Icon";
import { DomeWindow3D } from "../../../components/scenes/DomeWindow3D";
import type { DomeVisualState } from "../../../components/scenes/domeScene";

export function BoundarySection() {
  const [domeState, setDomeState] = useState<DomeVisualState>("idle");

  return (
    <section className="boundary" id="boundary">
      <div className="wrap">
        <div className="boundary-panel">
          <div className="boundary-head">
            <div className="boundary-copy">
              <span className="plate">{BOUNDARY.plate}</span>
              <h2>
                {BOUNDARY.titleLead}
                <em>{BOUNDARY.titleEm}</em>
              </h2>
              <p>{BOUNDARY.intro}</p>
            </div>
            <DomeWindow3D state={domeState} />
          </div>
          <div className="boundary-cols">
            <div
              className="b-col do"
              tabIndex={0}
              onPointerEnter={() => setDomeState("do")}
              onPointerLeave={() => setDomeState("idle")}
              onPointerDown={() => setDomeState("do")}
              onFocus={() => setDomeState("do")}
              onBlur={() => setDomeState("idle")}
            >
              <h3>
                {BOUNDARY.doTitle} <span>{BOUNDARY.doTag}</span>
              </h3>
              <ul>
                {BOUNDARY.doItems.map((item) => (
                  <li key={item.lead}>
                    <Icon name="check" />
                    <span>
                      <b>{item.lead}</b>
                      {item.text}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
            <div
              className="b-col dont"
              tabIndex={0}
              onPointerEnter={() => setDomeState("dont")}
              onPointerLeave={() => setDomeState("idle")}
              onPointerDown={() => setDomeState("dont")}
              onFocus={() => setDomeState("dont")}
              onBlur={() => setDomeState("idle")}
            >
              <h3>
                {BOUNDARY.dontTitle} <span>{BOUNDARY.dontTag}</span>
              </h3>
              <ul>
                {BOUNDARY.dontItems.map((item) => (
                  <li key={item.lead}>
                    <Icon name="x" />
                    <span>
                      <b>{item.lead}</b>
                      {item.text}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
