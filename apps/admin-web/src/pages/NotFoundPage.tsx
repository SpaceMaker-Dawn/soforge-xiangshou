import { Link } from "react-router-dom";
import { SoResult } from "soforge-design";

export function NotFoundPage() {
  return (
    <div className="boot-screen">
      <div className="placeholder-panel">
        <SoResult
          status="404"
          title="页面不存在"
          description="请检查地址是否正确，或返回经营总览继续值守。"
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
