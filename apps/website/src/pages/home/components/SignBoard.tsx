import { SIGNBOARD } from "../../../content/site";
import { LampStage3D } from "../../../components/scenes/LampStage3D";

/** 首屏右侧「值守牌」签名元素：顶部灯窗为 three.js 3D 场景，下方为值守信息。 */
export function SignBoard() {
  return (
    <div className="sign-wrap" aria-label="值守牌与守夜灯 3D 示意">
      <div className="signboard">
        <LampStage3D>
          <div className="sign-top">
            <span className="k">{SIGNBOARD.kicker}</span>
            <span className="sign-live">{SIGNBOARD.live}</span>
          </div>
        </LampStage3D>
        <div className="sign-body">
          <div className="sign-title">
            {SIGNBOARD.title}
            <small>{SIGNBOARD.subtitle}</small>
          </div>
          <div className="sign-dir">
            {SIGNBOARD.rows.map((row) => (
              <div className="sign-row" key={row.name}>
                <b>{row.name}</b>
                <i />
                <span>
                  {row.value}
                  <em>{row.unit}</em>
                </span>
              </div>
            ))}
          </div>
          <div className="sign-foot">
            <span className="q">{SIGNBOARD.slogan}</span>
            <span className="t num">{SIGNBOARD.clock}</span>
          </div>
        </div>
      </div>
    </div>
  );
}
