export type LegalDocKey = "privacy" | "sensitive" | "terms" | "complaint";

export interface LegalSegment {
  text: string;
  strong?: boolean;
}

export interface LegalSection {
  heading: string;
  paragraphs: LegalSegment[][];
}

export interface LegalDoc {
  key: LegalDocKey;
  title: string;
  sections: LegalSection[];
}

export const LEGAL_TABS: Array<{ key: LegalDocKey; label: string }> = [
  { key: "privacy", label: "隐私政策" },
  { key: "sensitive", label: "敏感个人信息处理规则" },
  { key: "terms", label: "用户协议" },
  { key: "complaint", label: "投诉与售后" },
];

export const LEGAL_VERSION = {
  version: "v2026-12",
  effective: "2026-12-01",
};

function seg(...parts: Array<string | { strong: string }>): LegalSegment[] {
  return parts.map((part) => (typeof part === "string" ? { text: part } : { text: part.strong, strong: true }));
}

/** 合规文书正文；联系客服电话来自站点配置（__SITE_CONFIG__.contactPhone），不硬编码。 */
export function buildLegalDocs(contactPhone: string): Record<LegalDocKey, LegalDoc> {
  return {
    privacy: {
      key: "privacy",
      title: "隐私政策",
      sections: [
        {
          heading: "我们收集哪些信息",
          paragraphs: [
            seg(
              "为完成下单与服务履约，收集委托人手机号、患者基础信息（姓名、性别、出生年、就诊医院）、服务地址与订单记录；健康信息与行踪轨迹属于敏感个人信息，",
              { strong: "单独同意后" },
              "才处理。",
            ),
          ],
        },
        {
          heading: "怎么使用",
          paragraphs: [
            seg("仅用于报价、派单、履约留痕、客服与售后、结算开票；不用于与陪护无关的推荐。涉及保险报案时，只在必要范围内向保险服务方提供。"),
          ],
        },
        {
          heading: "怎么保护",
          paragraphs: [seg("敏感字段加密存储；按角色与县区范围最小授权；查看、导出记录访问日志；日志与合同留存不少于法定期限。")],
        },
        {
          heading: "你的权利",
          paragraphs: [
            seg(
              `可查询、更正、撤回同意或申请删除个人信息；撤回不影响撤回前已进行的处理。可致电 ${contactPhone} 或通过 App / 小程序内「联系客服」提出。`,
            ),
          ],
        },
        {
          heading: "未成年人",
          paragraphs: [seg("本服务面向成年人及其家属；如患者为未成年人，须由监护人代为下单与授权。")],
        },
      ],
    },
    sensitive: {
      key: "sensitive",
      title: "敏感个人信息处理规则",
      sections: [
        {
          heading: "单独同意，不捆绑",
          paragraphs: [
            seg("健康信息（病历摘要、过敏史、行动能力）与行踪轨迹（服务窗口内的定位）属于敏感个人信息，我们在下单前以单独页面征得同意，不与服务合同打包。"),
          ],
        },
        {
          heading: "最小必要",
          paragraphs: [seg("病历摘要等只在服务期间对本单陪护员与值班调度可见；过期或撤回后按保留期限删除或脱敏。")],
        },
        {
          heading: "定位窗口",
          paragraphs: [seg("定位只在「已接单 / 前往 / 服务中」三个状态开启，页面常驻提示；离开服务状态后立即停止采集并清理后续上报。")],
        },
        {
          heading: "访问与审计",
          paragraphs: [seg("敏感字段加密存储、按角色最小授权，查看与导出记录访问日志；管理后台导出需审批。")],
        },
      ],
    },
    terms: {
      key: "terms",
      title: "用户协议",
      sections: [
        {
          heading: "平台角色",
          paragraphs: [seg("守伴是县域就医陪护服务平台，提供信息匹配、流程协助、留痕与结算服务；平台不自营车辆、餐饮与医疗，只与证照齐全的合作方合作。")],
        },
        {
          heading: "服务边界",
          paragraphs: [
            seg(
              "陪同就医只做取号、陪同检查、取药取报告、记录医嘱、代办出入院与向家属汇报；住院陪护只做生活照护；不判读检查结果、不提供医疗建议、不调整用药、不替代家属签署医疗文书，不做吸痰、导尿、换药等医疗护理。",
            ),
          ],
        },
        {
          heading: "下单与支付",
          paragraphs: [seg("服务内容、价格与取消规则以提交订单时的服务端报价与签署的合同版本为准；平台自营收款并开具发票，不设可提现余额。")],
        },
        {
          heading: "账号与行为规范",
          paragraphs: [seg("不得提供虚假信息、绕过平台私下交易或要求陪护员从事超出服务边界的事项；陪护员不得私下收费或转单。")],
        },
        {
          heading: "争议处理",
          paragraphs: [seg("服务争议通过 App / 小程序内「售后与投诉」提交，平台建工单核实，必要时冻结对应结算；涉及人身安全的，先由现场医护人员处置。")],
        },
      ],
    },
    complaint: {
      key: "complaint",
      title: "投诉与售后",
      sections: [
        {
          heading: "怎么提交",
          paragraphs: [
            seg("委托人在 App / 小程序订单详情点「申请售后」，或在公众号 / 官网底部联系客服：", { strong: contactPhone }, "（每日 08:00–20:00）。"),
          ],
        },
        {
          heading: "怎么处理",
          paragraphs: [
            seg("提交后系统建立售后工单并暂缓本单结算。客服在 10 分钟内联系你核实；一般投诉 24 小时内给出处理方案，涉及事故的按事故流程由值班负责人牵头，必要时启动保险报案。"),
          ],
        },
        {
          heading: "结算冻结与解冻",
          paragraphs: [seg("核实期间对应陪护员应得冻结；核实无责解冻并顺延到下一批结算，有责按规则处理并反馈双方。")],
        },
        {
          heading: "其他渠道",
          paragraphs: [seg("对处理结果不满意，可向属地市场监管部门 12315 或卫生健康、交通运输、网信等主管部门反映；我们配合提供合同、服务记录与留痕材料。")],
        },
      ],
    },
  };
}
