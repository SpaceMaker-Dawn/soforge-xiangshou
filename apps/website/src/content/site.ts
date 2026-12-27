import type { IconName } from "../components/Icon";

export interface NavLinkItem {
  href: string;
  label: string;
}

export const NAV_LINKS: NavLinkItem[] = [
  { href: "#services", label: "服务与边界" },
  { href: "#flow", label: "怎么服务" },
  { href: "#price", label: "价格公示" },
  { href: "#trust", label: "合规与保障" },
  { href: "#partner", label: "合作申请" },
];

export const MOBILE_NAV_LINKS: NavLinkItem[] = [
  { href: "#services", label: "服务" },
  { href: "#flow", label: "流程" },
  { href: "#price", label: "价格公示" },
  { href: "#boundary", label: "边界" },
  { href: "#trust", label: "保障" },
  { href: "#partner", label: "合作" },
];

export const HERO = {
  plate: "县域就医陪护 · 青禾县",
  plateSmall: "已开通 1 个县",
  titleLead: "你不在场，",
  titleEmphasis: "我们替你在场。",
  lede: "守伴在青禾县，替在外工作的子女陪父母看病、住院照护、叫合规的车、订一口热饭。每一单有合同、有保险、有签到和照片；做什么、不做什么，都写在明处。",
  ctaPrimary: "选择下单方式",
  ctaSecondary: "先看服务与价格公示",
  trust: [
    { icon: "shield", label: "持证上岗 · 每单投保" },
    { icon: "pin", label: "到院 500m 内签到" },
    { icon: "camera", label: "记录带时间水印" },
  ] as Array<{ icon: IconName; label: string }>,
};

export const SIGNBOARD = {
  kicker: "守伴值守牌 · 今日",
  live: "陪诊进行中",
  title: "门诊楼 3F · 陪同候检",
  subtitle: "李桂兰 半天陪诊 · 陪护员 周春梅 · 09:12 已到院签到（42m）",
  rows: [
    { name: "陪同就医", value: "¥128", unit: "起 / 半天" },
    { name: "住院陪护", value: "¥180", unit: "起 / 天" },
    { name: "合规接送", value: "调度费 ¥12", unit: "车费实报" },
    { name: "餐点代办", value: "代订费 ¥6", unit: "/ 单" },
  ],
  slogan: "你不在场，我们替你在场。",
  clock: "09:42",
};

export const STATS = [
  { value: "1", unit: "个县", lines: ["首站青禾县", "已开通服务"] },
  { value: "2", unit: "家", lines: ["已签书面准入", "合作医院"] },
  { value: "12", unit: "人", lines: ["在册持证", "陪诊员 / 护理员"] },
  { value: "100", unit: "%", lines: ["订单投保", "合同与同意书版本化"] },
];

export interface TextPart {
  text: string;
  strong?: boolean;
}

export interface FlowStop {
  time: string;
  title: string;
  parts: TextPart[];
}

export const FLOW_STOPS: FlowStop[] = [
  {
    time: "第 1 站 · 约 3 分钟",
    title: "选服务，签明白",
    parts: [
      { text: "选服务、患者与时间，拿到" },
      { text: "服务端报价", strong: true },
      { text: "；逐项阅读并签署风险告知、敏感信息单独同意与服务合同，再支付。" },
    ],
  },
  {
    time: "第 2 站 · 5 分钟内",
    title: "派单，找对的人",
    parts: [
      { text: "运营人工派单与本地陪护员抢单池并行。上岗前系统硬校验" },
      { text: "健康证、培训、护理员证、保险与休息间隔", strong: true },
      { text: "，不达标派不出去。" },
    ],
  },
  {
    time: "第 3 站 · 服务进行中",
    title: "到院签到，全程留痕",
    parts: [{ text: "到院 500 米内才能签到；任务清单逐项打勾，照片自动带时间地点水印，定位只在服务窗口开启。" }],
  },
  {
    time: "第 4 站 · 服务结束",
    title: "交接单，等你确认",
    parts: [{ text: "陪护员提交交接单，你核对记录照片后确认；24 小时未确认自动确认，有异议转客服并暂缓结算。" }],
  },
];

export const TRUST_CARDS: Array<{ icon: IconName; title: string; text: string }> = [
  {
    icon: "shield",
    title: "先过审，再派单",
    text: "健康证、岗前培训考核、医疗护理员证、保险，任一项过期或失效，系统自动停止派单与接单。",
  },
  {
    icon: "pin",
    title: "到院 500 米内签到",
    text: "签到校验位置围栏；定位只在已接单、前往、服务中三个状态开启，页面常驻提示，结束后停止采集。",
  },
  {
    icon: "camera",
    title: "记录带时间水印",
    text: "任务逐项打勾，服务照片自动附加时间地点水印，上传到私有存储，仅授权家属与值班调度可查看。",
  },
  {
    icon: "lock",
    title: "敏感信息单独同意",
    text: "健康信息与行踪轨迹属敏感个人信息，单独同意、加密存储、最小权限，查看与导出均留访问日志。",
  },
];

export const BOUNDARY = {
  plate: "我们的边界",
  titleLead: "边界清楚，",
  titleEm: "才敢托付。",
  intro: "陪诊不是看病，陪护不是护理，接送不是救护车，订餐不是厨房。我们把「不做什么」写进合同，也写进每一次培训考核。",
  doTitle: "我们做的",
  doTag: "写进服务清单",
  doItems: [
    { lead: "陪同就医：", text: "取号引导、陪同检查、取药取报告、记录医嘱、代办出入院、向家属汇报。" },
    { lead: "住院陪护：", text: "翻身擦洗、喂食如厕、夜间陪护、异常报告护士、书面交接。" },
    { lead: "合规接送：", text: "只代叫持证合规的网约车、出租车、包车，行程同步、上下车交接。" },
    { lead: "餐点代办：", text: "只代订医院食堂与证照齐全的合作餐馆，备注忌口、确认送达。" },
  ],
  dontTitle: "我们不做的",
  dontTag: "不承诺、不接单",
  dontItems: [
    { lead: "不判读检查结果", text: "、不给医疗建议、不调整用药、不替代家属签字。" },
    { lead: "不做医疗护理：", text: "吸痰、导尿、换药等由医护人员完成，护工不做。" },
    { lead: "不接私家车载客", text: "、不接担架或卧式转运、不接救护车转运。" },
    { lead: "不自制病号餐", text: "、不宣传食疗功效、不和无证厨房合作。" },
  ],
};

export const PARTNER = {
  plate: "合作申请",
  titleLead: "医院、合规车队、食堂餐馆，",
  titleEm: "一起把服务做扎实。",
  copy: "守伴不自营车辆、餐饮与医疗。我们只和有资质的伙伴合作：医院签书面准入，车队三证齐全，食堂餐馆证照有效；证照到期自动下架。",
  points: [
    { lead: "医院 / 病区：", text: "书面准入协议、陪护证与进出管理、服务留痕对接" },
    { lead: "合规车队：", text: "道路运输资质、车辆与驾驶员证照、保险有效" },
    { lead: "食堂 / 餐馆：", text: "食品经营许可、明码标价、备餐与送达时效" },
  ],
  telLabel: "县站合作直线",
  telSuffix: " 转 1",
  form: {
    typeLabel: "机构类型",
    typeOptions: ["医院 / 医疗机构", "合规车队 / 客运公司", "食堂 / 餐馆", "其他合作"],
    nameLabel: "机构名称",
    namePlaceholder: "请填写证照上的全称",
    contactLabel: "联系人",
    contactPlaceholder: "姓名与职务",
    phoneLabel: "联系电话",
    phonePlaceholder: "手机或座机",
    noteLabel: "想怎么合作（选填）",
    notePlaceholder: "例如：我院有 2 个病区希望引入陪护服务；我队有 8 辆合规网约车。",
    submit: "提交合作申请",
    consent: "提交即表示你同意我们仅为本次合作联系使用以上信息，不会用于其他用途。",
    errors: {
      name: "请填写机构名称（证照上的全称）。",
      contact: "请填写联系人姓名。",
      phone: "请填写可以联系到你的电话。",
    },
    successTitle: "已收到，感谢你愿意一起做。",
    reset: "再提交一份",
  },
};

export const FOOTER = {
  slogan: "你不在场，我们替你在场。",
  serviceLinks: [
    { href: "#services", label: "陪同就医" },
    { href: "#services", label: "住院陪护" },
    { href: "#services", label: "合规接送" },
    { href: "#services", label: "餐点代办" },
  ],
  aboutLinks: [
    { href: "#flow", label: "服务流程" },
    { href: "#price", label: "价格公示" },
    { href: "#boundary", label: "服务边界" },
    { href: "#partner", label: "合作申请" },
  ],
  hours: "每日 08:00–20:00",
  address: "青禾县站 · 解放北路 88 号",
  legalNotice:
    "守伴（GuardCare）· 乡守县域就医陪护服务平台 · 运营主体：青禾县守伴陪护服务有限公司（筹）。守伴提供就医流程协助与住院生活照护，不提供诊疗服务；具体服务内容与责任以签署的合同为准。",
  copyright: "© 2026 守伴 GuardCare · ICP 备案号（上线前办理）",
};
