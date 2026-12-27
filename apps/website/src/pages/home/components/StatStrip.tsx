import { STATS } from "../../../content/site";

export function StatStrip() {
  return (
    <div className="stat-strip">
      <div className="wrap stat-in">
        {STATS.map((stat) => (
          <div className="stat" key={stat.lines[0]}>
            <b>
              {stat.value}
              <small>{stat.unit}</small>
            </b>
            <span>
              {stat.lines.map((line) => (
                <span key={line}>
                  {line}
                  <br />
                </span>
              ))}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
