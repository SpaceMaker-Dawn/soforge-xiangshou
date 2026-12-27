import { message } from "soforge-design";
import { SITE_CONFIG } from "../../../config";
import {
  PRICE_BOOK_VERSION,
  PRICE_NOTE,
  PRICE_ROWS,
  PRICE_RULES,
  REFUND_RULE,
} from "../../../content/services";

export function PriceSection() {
  return (
    <section className="section" id="price">
      <div className="wrap">
        <div className="sec-head">
          <div>
            <span className="plate">价格公示 · {PRICE_BOOK_VERSION}</span>
            <h2>
              价格写在明处，<em>加价也有规矩。</em>
            </h2>
          </div>
          <p>以下为青禾县当前生效价目表的公示价。车费、餐费由平台按合规承运方与合作食堂实价代收代付，不加价。</p>
        </div>
        <div className="price-card">
          <table className="price-table">
            <thead>
              <tr>
                <th>服务</th>
                <th>计价单位</th>
                <th>公示价</th>
                <th>说明</th>
              </tr>
            </thead>
            <tbody>
              {PRICE_ROWS.map((row) => (
                <tr key={row.code}>
                  <td className="svc-name">
                    {row.name}
                    <small>{row.code}</small>
                  </td>
                  <td>{row.unit}</td>
                  <td className="p">
                    {row.price}
                    {row.priceUnit && <small>{row.priceUnit}</small>}
                  </td>
                  <td className="note">{row.note}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="price-foot">
            <p>{PRICE_NOTE}</p>
            <button
              type="button"
              className="foot-link"
              onClick={() => message.info(`客服电话：${SITE_CONFIG.contactPhone}，每日 08:00–20:00`)}
            >
              对价格有疑问？问县站客服 →
            </button>
          </div>
        </div>
        <details className="price-details">
          <summary>加价与退款规则（哪些情况会加价、取消怎么退）</summary>
          <div className="body">
            {PRICE_RULES.map((rule) => (
              <span key={rule.label}>
                <b>{rule.label}</b>
                {rule.text}
              </span>
            ))}
            <br />
            <b>{REFUND_RULE.label}</b>
            {REFUND_RULE.text}
          </div>
        </details>
      </div>
    </section>
  );
}
