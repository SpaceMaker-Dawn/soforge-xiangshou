-- guard-care 000017_platform_fee_config rollback
-- 费率表是运行期唯一真相：回退前必须先确认应用侧已停止读写该表（否则 GET/PUT fee-config 与
-- 订单完成计提会 50000），回退后 config.yaml 的 settlement.platformFeeBps 重新成为唯一来源。

DROP TABLE IF EXISTS platform_fee_settings;
