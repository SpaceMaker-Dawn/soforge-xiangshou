import type { IconName } from "../components/Icon";

export type ServiceKey = "escort" | "inpatient" | "transport" | "meal";

export interface ServiceInfo {
  key: ServiceKey;
  no: string;
  name: string;
  short: string;
  icon: IconName;
  sub: string;
  price: string;
  unit: string;
  note: string;
  doList: string[];
  dontList: string[];
  foot: string;
}

/** 服务说明与公示价（口径对齐 design/website/index.html「价格公示 · v2026.12」；后端公开价目接口上线后切换为接口数据）。 */
export const SERVICES: ServiceInfo[] = [
  {
    key: "escort",
    no: "A",
    name: "陪同就医",
    short: "取号、陪同检查、取药取报告、记录医嘱",
    icon: "escort",
    sub: "半天 ¥128 / 全天 ¥218 · 按次计费",
    price: "¥128",
    unit: "起 / 半天",
    note: "全天 ¥218 · 08:00–18:00 内 8 小时",
    doList: [
      "取号引导、陪同候诊",
      "陪同检查、取药取报告",
      "记录医嘱并拍照上传",
      "代办出入院、向家属汇报",
      "半天 4 小时内 / 全天 8 小时内",
    ],
    dontList: ["不判读检查结果、不给医疗建议", "不调整用药、不替代家属签字", "不吸痰、导尿、换药等医疗护理"],
    foot: "适用于复诊、检查、取报告、出入院等需要有人跑前跑后的场景。",
  },
  {
    key: "inpatient",
    no: "B",
    name: "住院陪护",
    short: "床边生活照护、夜间陪护、交接记录",
    icon: "bed",
    sub: "白班 ¥180 / 夜班 ¥220 · 按班计费",
    price: "¥180",
    unit: "起 / 白班",
    note: "夜班 ¥220 · 20:00–08:00",
    doList: ["翻身擦洗、喂食如厕等生活照护", "夜间陪护、定时查看", "异常情况第一时间报告护士", "书面交接单 + 家属线上确认"],
    dontList: ["不做吸痰、导尿、换药等医疗护理", "不接 ICU 特护", "不替代护士执行护理操作"],
    foot: "仅安排持医疗护理员证或培训合格的护理员；24h 班后强制休息不少于 8 小时。",
  },
  {
    key: "transport",
    no: "C",
    name: "合规接送",
    short: "代叫合规车辆、行程同步、上下车交接",
    icon: "car",
    sub: "调度费 ¥12 / 次 · 车费实报",
    price: "¥12",
    unit: "调度费 / 次",
    note: "车费按合规承运方实际行程另计",
    doList: ["代叫合规网约车 / 出租 / 包车", "行程同步给家属，上下车有人交接", "核对车辆与司机证照、车牌", "协助搬拿行李、交接给院方"],
    dontList: ["不接私家车收费载客", "不接担架、卧式转运", "不接救护车转运"],
    foot: "只调用已签约、三证齐全的合规承运方，平台不自营车辆。",
  },
  {
    key: "meal",
    no: "D",
    name: "餐点代办",
    short: "代订医院食堂 / 合作餐馆、忌口备注",
    icon: "bowl",
    sub: "代订费 ¥6 / 单 · 餐费实报",
    price: "¥6",
    unit: "代订费 / 单",
    note: "餐费按合作食堂 / 餐馆实价另计",
    doList: ["代订医院食堂或合作餐馆", "记录忌口、软烂等备注", "确认送达并反馈给家属", "合作餐馆证照到期自动下架"],
    dontList: ["不自制病号餐", "不宣传食疗功效", "不与无证厨房合作"],
    foot: "平台不自建厨房，只做代订与送达确认。",
  },
];

export interface PriceRow {
  name: string;
  code: string;
  unit: string;
  price: string;
  priceUnit?: string;
  note: string;
}

export const PRICE_BOOK_VERSION = "v2026.12";

export const PRICE_ROWS: PriceRow[] = [
  {
    name: "半天陪诊",
    code: "ESCORT_HALF",
    unit: "次 · 4 小时内",
    price: "¥128.00",
    note: "取号引导、陪同候诊与检查、取药取报告、记录医嘱、向家属汇报。",
  },
  {
    name: "全天陪诊",
    code: "ESCORT_FULL",
    unit: "次 · 8 小时内",
    price: "¥218.00",
    note: "半天陪诊内容，加代办出入院与全天检查陪同。",
  },
  {
    name: "住院陪护 · 白班",
    code: "INPATIENT_DAY",
    unit: "班 · 08:00–18:00",
    price: "¥180.00",
    note: "床边生活照护、翻身擦洗、喂食如厕、异常报告护士、交接记录。",
  },
  {
    name: "住院陪护 · 夜班",
    code: "INPATIENT_NIGHT",
    unit: "班 · 20:00–08:00",
    price: "¥220.00",
    note: "夜间陪护、定时翻身、异常报告护士、次日晨间交接。",
  },
  {
    name: "合规接送代办",
    code: "TRANSPORT",
    unit: "次",
    price: "¥12.00",
    priceUnit: "调度费",
    note: "代叫合规网约车 / 出租 / 包车，行程同步与上下车交接；车费按实际行程另计。",
  },
  {
    name: "餐点代办",
    code: "MEAL",
    unit: "单",
    price: "¥6.00",
    priceUnit: "代订费",
    note: "代订医院食堂或合作餐馆，忌口备注与送达确认；餐费按实价另计。",
  },
];

export const PRICE_NOTE = "公示价含平台服务费。提交订单时服务端重新报价并写入价格快照，已有订单不受价目表更新影响。";

export const PRICE_RULES: Array<{ label: string; text: string }> = [
  { label: "法定节假日：", text: "按服务开始日判断，服务费 +30%。" },
  { label: "夜间急单：", text: "20:00–06:00 下单并当日服务，+20%。" },
  { label: "超时等候：", text: "超过约定开始时间 30 分钟后，按 ¥20/小时计。" },
  { label: "跨县服务：", text: "首版未开通。" },
];

export const REFUND_RULE = {
  label: "取消与退款：",
  text: "服务开始前取消，由服务端按合同约定试算退款金额，原路退回；服务开始后不中断已开始的照护，争议走售后与事故工单流程。平台自营收款并开具发票，不设可提现余额。",
};
