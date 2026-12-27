import { useMemo } from "react";
import { SoModal } from "soforge-design";
import { SITE_CONFIG } from "../../config";
import { LEGAL_TABS, LEGAL_VERSION, buildLegalDocs } from "../../content/legal";
import { useSiteUi } from "../../stores/siteUi";

/** 合规文书弹窗：隐私政策 / 敏感个人信息处理规则 / 用户协议 / 投诉与售后，页脚与正文内可切换。 */
export function LegalModal() {
  const { legalOpen, legalKey, openLegal, closeLegal } = useSiteUi();
  const docs = useMemo(() => buildLegalDocs(SITE_CONFIG.contactPhone), []);
  const doc = docs[legalKey];

  return (
    <SoModal
      open={legalOpen}
      onOpenChange={(next) => {
        if (!next) closeLegal();
      }}
      title={doc.title}
      description={`守伴 GuardCare · 当前版本 ${LEGAL_VERSION.version} · 生效 ${LEGAL_VERSION.effective}`}
      showFooter={false}
      className="legal-modal"
    >
      <div className="legal-tabs" role="tablist" aria-label="合规文书">
        {LEGAL_TABS.map((tab) => (
          <button
            key={tab.key}
            type="button"
            role="tab"
            className="legal-tab"
            aria-selected={tab.key === legalKey}
            onClick={() => openLegal(tab.key)}
          >
            {tab.label}
          </button>
        ))}
      </div>
      <div className="legal-body" role="tabpanel" aria-label={doc.title}>
        {doc.sections.map((section) => (
          <section key={section.heading}>
            <h4>{section.heading}</h4>
            {section.paragraphs.map((segments, index) => (
              <p key={index}>
                {segments.map((segment, i) =>
                  segment.strong ? <b key={i}>{segment.text}</b> : <span key={i}>{segment.text}</span>,
                )}
              </p>
            ))}
          </section>
        ))}
      </div>
    </SoModal>
  );
}
