import { useCallback, useRef, useState, type KeyboardEvent } from "react";
import { FLOW_STOPS } from "../../../content/site";
import { FlowBoard3D, type FlowBoardHandle } from "../../../components/scenes/FlowBoard3D";

export function FlowSection() {
  const sectionRef = useRef<HTMLElement>(null);
  const boardRef = useRef<FlowBoardHandle>(null);
  const [activeIndex, setActiveIndex] = useState(0);

  const handleActiveChange = useCallback((index: number) => {
    setActiveIndex(index);
  }, []);

  const activeStop = FLOW_STOPS[activeIndex] ?? FLOW_STOPS[0];
  const readout = `第 ${activeIndex + 1} 站 · ${activeStop.title}`;

  const onStopKeyDown = (event: KeyboardEvent<HTMLDivElement>, index: number) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      boardRef.current?.togglePin(index);
    }
  };

  return (
    <section className="section" id="flow" ref={sectionRef}>
      <div className="wrap">
        <div className="sec-head">
          <div>
            <span className="plate">怎么服务</span>
            <h2>
              从下单到确认，<em>四站路。</em>
            </h2>
          </div>
          <p>每一步都有记录：谁派的单、几点到的院、做了什么、拍了什么、谁确认的。你在外地，也能沿着这条路线看完全程。</p>
        </div>
        <FlowBoard3D
          ref={boardRef}
          activeIndex={activeIndex}
          readout={readout}
          onActiveChange={handleActiveChange}
          sectionRef={sectionRef}
        />
        <div className="flow-track">
          {FLOW_STOPS.map((stop, index) => (
            <div
              className={`flow-stop${activeIndex === index ? " is-active" : ""}`}
              key={stop.title}
              tabIndex={0}
              onPointerEnter={() => boardRef.current?.setHover(index)}
              onPointerLeave={() => boardRef.current?.setHover(-1)}
              onFocus={() => boardRef.current?.setHover(index)}
              onBlur={() => boardRef.current?.setHover(-1)}
              onClick={() => boardRef.current?.togglePin(index)}
              onKeyDown={(event) => onStopKeyDown(event, index)}
            >
              <span className="time">{stop.time}</span>
              <h3>{stop.title}</h3>
              <p>
                {stop.parts.map((part, idx) =>
                  part.strong ? <strong key={idx}>{part.text}</strong> : <span key={idx}>{part.text}</span>,
                )}
              </p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
