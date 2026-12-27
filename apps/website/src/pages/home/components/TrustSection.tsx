import { Icon } from "../../../components/Icon";
import { TRUST_CARDS } from "../../../content/site";

export function TrustSection() {
  return (
    <section className="section" id="trust">
      <div className="wrap">
        <div className="sec-head">
          <div>
            <span className="plate">合规与保障</span>
            <h2>
              敢托付，<em>靠的是这些硬约束。</em>
            </h2>
          </div>
          <p>不是靠一句「放心」。资质、保险、定位、隐私与留痕，都由服务端硬校验与留档来保证。</p>
        </div>
        <div className="trust-grid">
          {TRUST_CARDS.map((card) => (
            <div className="trust-card" key={card.title}>
              <span className="ti">
                <Icon name={card.icon} />
              </span>
              <h3>{card.title}</h3>
              <p>{card.text}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
