import { FAQ_ITEMS } from "../../../content/faq";

export function FaqSection() {
  return (
    <section className="section" id="faq">
      <div className="wrap">
        <div className="sec-head">
          <div>
            <span className="plate">常见问题</span>
            <h2>
              下单前，<em>你可能想问。</em>
            </h2>
          </div>
        </div>
        <div className="faq-grid">
          {FAQ_ITEMS.map((item) => (
            <details className="faq-item" key={item.question}>
              <summary>{item.question}</summary>
              <div className="a">{item.answer}</div>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}
