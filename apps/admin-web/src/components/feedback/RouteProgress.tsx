import { useEffect, useRef, useState } from "react";
import { useLocation } from "react-router-dom";

/**
 * 路由切换顶部进度条「值守灯带」：仅做视觉反馈（2px 松绿→琥珀渐变），不阻塞交互。
 */
export function RouteProgress() {
  const location = useLocation();
  const [active, setActive] = useState(false);
  const [progress, setProgress] = useState(0);
  const firstRef = useRef(true);
  const timersRef = useRef<number[]>([]);

  useEffect(() => {
    if (firstRef.current) {
      firstRef.current = false;
      return;
    }
    for (const t of timersRef.current) window.clearTimeout(t);
    timersRef.current = [];

    setActive(true);
    setProgress(14);
    timersRef.current.push(
      window.setTimeout(() => setProgress(68), 80),
      window.setTimeout(() => setProgress(100), 420),
      window.setTimeout(() => setActive(false), 760),
      window.setTimeout(() => setProgress(0), 1040),
    );
  }, [location.pathname, location.search]);

  useEffect(
    () => () => {
      for (const t of timersRef.current) window.clearTimeout(t);
    },
    [],
  );

  return (
    <div className={`route-progress${active ? " is-active" : ""}`} aria-hidden="true">
      <div className="route-progress-bar" style={{ width: `${progress}%` }} />
    </div>
  );
}
