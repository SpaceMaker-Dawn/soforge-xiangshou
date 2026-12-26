package com.guardcare.data.demo

import com.guardcare.data.model.ContractDoc
import com.guardcare.data.model.ContractSection
import com.guardcare.data.model.CustomerNotification
import com.guardcare.data.model.CustomerOrder
import com.guardcare.data.model.CustomerProfile
import com.guardcare.data.model.HandoverSheet
import com.guardcare.data.model.HandoverTask
import com.guardcare.data.model.Hospital
import com.guardcare.data.model.OrderStatus
import com.guardcare.data.model.OrderTimelineItem
import com.guardcare.data.model.Patient
import com.guardcare.data.model.ServicePhoto
import com.guardcare.data.model.ServiceSku

/** 演示数据：人物、订单、合同与消息口径对齐 design/client 与 design/caregiver（青禾县 · 2026-12）。 */
internal object DemoCustomerFixtures {
    val profile = CustomerProfile(
        id = "01J9Z5X8K3M2N7P4Q6R8S0T2V4",
        name = "陈晓燕",
        phoneMasked = "138****6021",
        relationLabel = "女儿",
        cityLine = "在杭州工作",
        countyId = DemoSupport.COUNTY_ID,
        countyName = DemoSupport.COUNTY_NAME,
        defaultHospitalName = "青禾县人民医院",
        avatarText = "燕",
    )

    val patients = listOf(
        Patient(
            id = "01J9Z5X8K3M2N7P4Q6R8S0T3B1",
            name = "李桂兰",
            relation = "母亲",
            gender = "女",
            birthYear = 1958,
            age = 68,
            countyName = DemoSupport.COUNTY_NAME,
            defaultHospital = "青禾县人民医院",
            note = "耳背，请说方言。",
            idCardMasked = "330825********2418",
            authorized = true,
            authorizationScope = "下单、取号、陪同检查、取药、取报告",
            authorizationValidUntil = "2027-06-30",
            isDefault = true,
        ),
    )

    val skus = listOf(
        ServiceSku(
            code = "escort_half",
            name = "半天陪诊",
            categoryLabel = "陪同就医",
            shortDesc = "4 小时内 · 取号、陪同检查、取药取报告、记录医嘱",
            priceCents = 12800,
            priceSuffix = "/ 半天",
            includes = "取号引导、陪同候诊与检查、取药取报告、记录医嘱、向家属汇报。",
            excludes = "判读检查结果、医疗建议、调整用药、替代家属签字。",
            unitLabel = "次",
        ),
        ServiceSku(
            code = "escort_full",
            name = "全天陪诊",
            categoryLabel = "陪同就医",
            shortDesc = "8 小时内 · 含出入院代办、全天检查陪同",
            priceCents = 21800,
            priceSuffix = "/ 全天",
            includes = "8 小时内取号、陪同检查、取药取报告、记录医嘱、代办出入院、向家属汇报。",
            excludes = "判读检查结果、医疗建议、调整用药、替代家属签字。",
            unitLabel = "次",
        ),
        ServiceSku(
            code = "inpatient_day",
            name = "住院陪护 · 白班",
            categoryLabel = "住院陪护",
            shortDesc = "08:00–18:00 · 床边生活照护、翻身擦洗、喂食如厕、交接记录",
            priceCents = 18000,
            priceSuffix = "/ 天",
            includes = "08:00–18:00 床边生活照护（翻身擦洗、喂食如厕）、夜间交接、异常报告护士、交接记录。",
            excludes = "吸痰、导尿、换药等医疗护理与 ICU 特护。",
            unitLabel = "天",
        ),
        ServiceSku(
            code = "transport",
            name = "合规接送代办",
            categoryLabel = "合规接送",
            shortDesc = "代叫合规网约车 / 出租 / 包车 · 行程同步、上下车交接",
            priceCents = 1200,
            priceSuffix = "起",
            includes = "代叫合规网约车 / 出租 / 包车、行程同步、上下车交接。",
            excludes = "私家车收费载客、担架或卧式转运、救护车转运；车费按实际行程另计。",
            unitLabel = "次",
        ),
    )

    val hospitals = listOf(
        Hospital("h_rmyy", "青禾县人民医院", "门诊楼"),
        Hospital("h_zyy", "青禾县中医院", "住院部"),
    )

    private val activePhotos = listOf(
        ServicePhoto("09:42", "检验科"),
        ServicePhoto("09:18", "挂号窗"),
    )

    private val activeHandover = HandoverSheet(
        orderNo = "GC2612250142",
        dateLabel = "2026-12-25",
        patientLine = "李桂兰（68 岁）",
        caregiverLine = "周春梅 · 陪诊员 / 护理员",
        timeRange = "09:12 — 12:10",
        durationLabel = "2 小时 58 分",
        tasks = listOf(
            HandoverTask("取号", "09:18"),
            HandoverTask("陪同候诊", "09:26"),
            HandoverTask("检验科采血陪同", "09:42"),
            HandoverTask("取报告 2 份，已交家属", "11:20"),
            HandoverTask("取药 3 盒，用药说明已拍照", "11:48"),
            HandoverTask("记录医嘱并上传", "11:55"),
            HandoverTask("电话向家属汇报", "12:08"),
        ),
        photos = listOf(
            ServicePhoto("09:42", "检验科"),
            ServicePhoto("11:48", "取药窗"),
            ServicePhoto("11:55", "医嘱单"),
        ),
        note = "阿姨耳背，已用方言沟通。采血后按压 5 分钟，无不适。下周三取病理报告，已提醒家属，并写入下次预约备注。",
        signerName = "周春梅",
        signedAtLabel = "2026-12-25 12:10",
        locationLine = "青禾县人民医院 · 门诊楼",
        statusLabel = "待家属确认",
    )

    val orders: List<CustomerOrder> = listOf(
        CustomerOrder(
            id = "01J9Z5X8K3M2N7P4Q6R8S0T2X1",
            orderNo = "GC2612250142",
            skuCode = "escort_half",
            skuName = "半天陪诊",
            category = "ESCORT",
            status = OrderStatus.IN_SERVICE,
            paymentStatus = "PAID",
            patientId = "01J9Z5X8K3M2N7P4Q6R8S0T3B1",
            patientName = "李桂兰",
            patientRelation = "母亲",
            patientAge = 68,
            patientGender = "女",
            hospitalName = "青禾县人民医院",
            campus = "门诊楼",
            scheduledDateLabel = "12-25",
            scheduledSlotLabel = "上午 08:30–12:00",
            scheduledStartAt = DemoSupport.millis(2026, 12, 25, 8, 30),
            scheduledEndAt = DemoSupport.millis(2026, 12, 25, 12, 0),
            totalCents = 12800,
            paidCents = 12800,
            remark = "老人耳背，请说方言。",
            caregiverId = "01J9Z5X8K3M2N7P4Q6R8S0T4C1",
            caregiverName = "周春梅",
            caregiverTitle = "陪诊员 · 护理员",
            caregiverStats = "服务 128 单 · 评分 4.9 · 青禾县本地",
            caregiverPhoneMasked = "138****2046",
            caregiverTags = listOf("健康证已核验", "培训通过", "护理员证有效", "本单已投保"),
            checkinAt = DemoSupport.millis(2026, 12, 25, 9, 12),
            checkinDistanceM = 42,
            dutyTitle = "门诊楼 3F · 陪同候检",
            dutyFoot = "09:12 已到院签到 · 距离 42m（围栏 500m）",
            dutyTimeLabel = "09:42",
            timeline = listOf(
                OrderTimelineItem("09:12", "到院签到", "距离服务地点 42m，围栏 500m 内；定位仅在本单服务窗口开启。"),
                OrderTimelineItem("09:18", "取号完成", "内科门诊 A031 · 前面 6 位候诊。"),
                OrderTimelineItem("09:26", "陪同候诊", "陪护员已向家属汇报，老人状态平稳。"),
                OrderTimelineItem("09:42", "陪同至检验科采血", "采血后按压 5 分钟；2 张记录照片已上传。", done = false, current = true),
            ),
            handover = activeHandover,
            photos = activePhotos,
            contractVersion = "v2026-12",
            createdAt = DemoSupport.millis(2026, 12, 25, 8, 20),
            updatedAt = DemoSupport.millis(2026, 12, 25, 9, 42),
        ),
        CustomerOrder(
            id = "01J9Z5X8K3M2N7P4Q6R8S0T2X2",
            orderNo = "GC2612170038",
            skuCode = "inpatient_day",
            skuName = "住院陪护（白班）",
            category = "CARE",
            status = OrderStatus.COMPLETED,
            paymentStatus = "PAID",
            patientId = "01J9Z5X8K3M2N7P4Q6R8S0T3B1",
            patientName = "李桂兰",
            patientRelation = "母亲",
            patientAge = 68,
            patientGender = "女",
            hospitalName = "青禾县中医院",
            campus = "住院部",
            scheduledDateLabel = "12-17",
            scheduledSlotLabel = "08:00–18:00",
            scheduledStartAt = DemoSupport.millis(2026, 12, 17, 8, 0),
            scheduledEndAt = DemoSupport.millis(2026, 12, 17, 18, 0),
            totalCents = 18000,
            paidCents = 18000,
            remark = "",
            caregiverId = "01J9Z5X8K3M2N7P4Q6R8S0T4C2",
            caregiverName = "王建国",
            caregiverTitle = "护理员",
            caregiverStats = "服务 96 单 · 评分 4.8 · 青禾县本地",
            caregiverPhoneMasked = "139****3188",
            caregiverTags = listOf("健康证已核验", "培训通过", "护理员证有效", "本单已投保"),
            dutyTitle = "住院部 5F · 床边生活照护",
            dutyFoot = "已完成 · 家属已确认",
            dutyTimeLabel = "18:20",
            timeline = listOf(
                OrderTimelineItem("08:00", "到院签到", "青禾县中医院 住院部 5F；定位窗口开启。"),
                OrderTimelineItem("08:10", "生活照护 · 全天", "翻身擦洗 3 次、午晚餐喂食、如厕协助 4 次；异常 0 起。"),
                OrderTimelineItem("18:02", "提交交接单 · 照片 4 张", "已电话向家属汇报当日进食与睡眠情况。"),
                OrderTimelineItem("18:20", "家属确认完成 · 评价 5 星", "“王师傅很细致，我爸住院这几天多亏他。”"),
            ),
            handover = HandoverSheet(
                orderNo = "GC2612170038",
                dateLabel = "2026-12-17",
                patientLine = "李桂兰（68 岁）",
                caregiverLine = "王建国 · 护理员",
                timeRange = "08:00 — 18:00",
                durationLabel = "10 小时",
                tasks = listOf(
                    HandoverTask("到院签到", "08:00"),
                    HandoverTask("床边生活照护", "18:00"),
                    HandoverTask("异常报告护士", "—"),
                    HandoverTask("提交交接单", "18:02"),
                ),
                photos = listOf(ServicePhoto("10:30", "床旁"), ServicePhoto("17:40", "交接单")),
                note = "白天进食正常，午休 1 小时；按护士交代协助翻身，未发现异常。",
                signerName = "王建国",
                signedAtLabel = "2026-12-17 18:02",
                locationLine = "青禾县中医院 · 住院部 5F",
                statusLabel = "已确认",
            ),
            photos = listOf(ServicePhoto("10:30", "床旁"), ServicePhoto("17:40", "交接单")),
            reviewStars = 5,
            reviewText = "王师傅很细致，我爸住院这几天多亏他。",
            reviewTags = listOf("准时到院", "耐心细致"),
            createdAt = DemoSupport.millis(2026, 12, 17, 7, 40),
            updatedAt = DemoSupport.millis(2026, 12, 17, 18, 20),
        ),
        CustomerOrder(
            id = "01J9Z5X8K3M2N7P4Q6R8S0T2X3",
            orderNo = "GC2612030015",
            skuCode = "escort_half",
            skuName = "半天陪诊",
            category = "ESCORT",
            status = OrderStatus.COMPLETED,
            paymentStatus = "PAID",
            patientId = "01J9Z5X8K3M2N7P4Q6R8S0T3B1",
            patientName = "李桂兰",
            patientRelation = "母亲",
            patientAge = 68,
            patientGender = "女",
            hospitalName = "青禾县人民医院",
            campus = "门诊楼",
            scheduledDateLabel = "12-03",
            scheduledSlotLabel = "上午 08:30–12:00",
            scheduledStartAt = DemoSupport.millis(2026, 12, 3, 8, 30),
            scheduledEndAt = DemoSupport.millis(2026, 12, 3, 12, 0),
            totalCents = 12800,
            paidCents = 12800,
            caregiverId = "01J9Z5X8K3M2N7P4Q6R8S0T4C1",
            caregiverName = "周春梅",
            caregiverTitle = "陪诊员 · 护理员",
            caregiverStats = "服务 128 单 · 评分 4.9 · 青禾县本地",
            caregiverPhoneMasked = "138****2046",
            caregiverTags = listOf("健康证已核验", "培训通过", "护理员证有效", "本单已投保"),
            dutyTitle = "已完成",
            dutyFoot = "已完成 · 家属已确认",
            dutyTimeLabel = "11:50",
            timeline = listOf(
                OrderTimelineItem("08:42", "到院签到", "距离服务地点 35m，围栏 500m 内。"),
                OrderTimelineItem("11:50", "提交交接单 · 家属确认完成", "取号、陪同抽血、取报告与取药均已完成。"),
            ),
            photos = listOf(ServicePhoto("09:10", "抽血窗口"), ServicePhoto("11:30", "取药窗口")),
            reviewStars = 5,
            reviewText = "妈妈耳背，春梅一直用方言跟她讲。",
            reviewTags = listOf("准时到院", "耐心细致", "记录清楚"),
            createdAt = DemoSupport.millis(2026, 12, 3, 8, 0),
            updatedAt = DemoSupport.millis(2026, 12, 3, 11, 50),
        ),
    )

    val notifications = listOf(
        CustomerNotification("n1", "陪护员已到院签到", "周春梅 09:12 在青禾县人民医院门诊楼签到，距离服务地点 42m。", "09:12", read = false, target = "order"),
        CustomerNotification("n2", "服务进度更新", "已取号：内科门诊 A031，前面 6 位候诊。", "09:18", read = false, target = "order"),
        CustomerNotification("n3", "服务进度更新", "陪护员陪同至检验科采血，2 张记录照片已上传。", "09:42", read = false, target = "order"),
        CustomerNotification("n4", "合同与同意书已签署", "服务合同、风险告知与敏感信息单独同意已留存 v2026-12 版本。", "08:56", read = false, target = "contracts"),
        CustomerNotification("n5", "订单已完成", "GC2612170038 已完成，感谢你的评价。", "12-17 18:20", read = true, target = "order-history"),
    )

    val contracts = listOf(
        ContractDoc(
            id = "contract",
            title = "服务合同",
            version = "v2026-12",
            summary = "服务内容、费用与取消退款规则",
            sections = listOf(
                ContractSection("服务内容", "半天陪诊（4 小时内）：取号引导、陪同候诊与检查、取药取报告、记录医嘱、向家属汇报。不含判读结果、医疗建议、调整用药、替代签字。"),
                ContractSection("费用", "服务费 ¥128.00，全额预付至平台对公账户，平台开具发票；不设可提现余额。"),
                ContractSection("取消与退款", "服务开始前取消，按距离服务开始的时间阶梯试算退款；服务开始后不中断已开始的照护，争议走售后与事故工单流程。"),
            ),
        ),
        ContractDoc(
            id = "risk",
            title = "风险告知与应急预案",
            version = "v2026-12",
            summary = "老人跌倒、病情变化、物品遗失等情况的处置流程与联系人",
            sections = listOf(
                ContractSection("我们会怎么做", "老人出现头晕、跌倒、胸闷等情况时，陪护员第一时间呼叫现场医护人员，不擅自搬动或给药；随后同步家属与县站值班调度，并在 10 分钟内提交异常记录。"),
                ContractSection("需要你知道的边界", "陪诊员不是医护人员，不做检查结果判读、不建议或调整用药、不替代家属签署任何医疗文书。"),
                ContractSection("应急联系", "县站值班：400-000-0000 转 2；紧急情况请同时拨打 120。"),
            ),
        ),
        ContractDoc(
            id = "privacy",
            title = "隐私政策与敏感信息单独同意",
            version = "v2026-12",
            summary = "健康信息、行踪轨迹属敏感个人信息，仅用于本次服务",
            sections = listOf(
                ContractSection("收集哪些", "健康信息（病历摘要、过敏史、行动能力）、行踪轨迹（服务窗口内的定位）与证件信息，均为提供本次陪护所必需。"),
                ContractSection("怎么用", "字段加密存储；仅本单陪护员与值班调度在服务期间可查看；查看、导出均记录访问日志。"),
                ContractSection("你的权利", "可随时撤回同意、申请更正或删除；撤回不影响撤回前已进行的处理。单独同意不与其他条款捆绑。"),
            ),
        ),
        ContractDoc(
            id = "auth",
            title = "代办授权与取药取报告授权书",
            version = "v2026-12",
            summary = "授权范围仅限下单、取号、陪同检查、代取药、代取检查报告",
            sections = listOf(
                ContractSection("授权范围", "仅限：下单、取号、陪同检查、代取药、代取检查报告；不包含签署医疗文书、代为决定诊疗方案。"),
                ContractSection("有效期", "2026-12-25 至 2027-06-30，可随时在家人档案中撤回。"),
                ContractSection("证据留存", "授权书编号、签署时间、签署设备与短信存证一并留存，查看与使用均记入访问日志。"),
            ),
        ),
    )
}
