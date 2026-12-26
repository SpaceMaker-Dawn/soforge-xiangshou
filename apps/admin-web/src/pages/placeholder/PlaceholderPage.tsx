import { Link } from "react-router-dom";
import { SoResult } from "soforge-design";

interface Props {
  title: string;
  description: string;
}

export function PlaceholderPage({ title, description }: Props) {
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <div className="page-kicker">后台壳 · 占位视图</div>
          <h1>{title}</h1>
          <p>路由、侧栏入口与页面壳已就绪，业务接口尚未接入。</p>
        </div>
      </div>
      <div className="placeholder-panel">
        <SoResult
          status="info"
          title={`${title} · 待业务模块接入`}
          description={description}
          extra={
            <Link className="text-btn" to="/overview">
              返回经营总览
            </Link>
          }
        />
      </div>
    </div>
  );
}
