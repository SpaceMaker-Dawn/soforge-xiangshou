import { Outlet } from "react-router-dom";
import { BrandLockup } from "../components/brand/BrandLogo";
import { LoginScene3D } from "../components/brand/LoginScene3D";

export function AuthLayout() {
  return (
    <div className="auth-shell">
      <aside className="auth-brand">
        <div className="auth-scene" aria-hidden="true">
          <LoginScene3D />
        </div>
        <div className="auth-brand-inner">
          <div className="auth-brand-head">
            <BrandLockup size={42} variant="tile" tone="dark" subtitle="GUARDCARE OPS" />
            <div className="brand-plaque">
              <span className="brand-dot" />
              值守导视 · 运营工作台
            </div>
          </div>
          <div className="brand-copy">
            <h1>值班之前，先确认是你。</h1>
            <p>县站运营、客服、财务与管理员都从这里登录。两步验证、登录留痕、县区数据范围，一个都不少。</p>
          </div>
          <ul className="brand-rules">
            <li>账号密码后强制第二步验证（MFA 6 位动态码）</li>
            <li>连续 5 次失败锁定 15 分钟，需负责人解锁</li>
            <li>登录写审计：账号、IP、设备与结果</li>
            <li>员工账号由管理员开通，不开放自助注册</li>
          </ul>
          <div className="brand-foot">守伴 · 县域就医陪护服务平台 · 值守导视</div>
        </div>
      </aside>
      <section className="auth-main">
        <div className="auth-panel">
          <Outlet />
        </div>
        <p className="auth-legal">
          登录即表示同意《员工账号使用规范》与《数据安全承诺》；所有操作写入审计日志，敏感数据访问另行留痕。
        </p>
      </section>
    </div>
  );
}
