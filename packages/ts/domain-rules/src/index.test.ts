import test from "node:test";
import assert from "node:assert/strict";
import {
  DISPATCH_DELAY_MS,
  canAssignOrder,
  canDispatchRole,
  canForceCompleteOrder,
  canForceCompleteRole,
  canReassignOrder,
  feePercentLabel,
  formatDateTime,
  formatYuan,
  isDispatchOverdue,
  maskPhone,
  orderStatusLabel,
  orderStatusTone,
  passwordPolicyError,
  passwordStrength,
  validPhone,
  validUsername,
} from "./index.js";

test("passwordPolicyError", () => {
  assert.equal(passwordPolicyError("Admin12345"), "");
  assert.notEqual(passwordPolicyError("abc"), "");
  assert.notEqual(passwordPolicyError("abcdefgh"), "");
  assert.notEqual(passwordPolicyError("has space1"), "");
});

test("passwordStrength", () => {
  assert.equal(passwordStrength("").score, 0);
  assert.equal(passwordStrength("abc12345").label, "中");
  assert.equal(passwordStrength("Abcd1234!@#$").score, 4);
});

test("username and phone validators", () => {
  assert.equal(validUsername("ops.01"), true);
  assert.equal(validUsername("A"), false);
  assert.equal(validPhone("13900000001"), true);
  assert.equal(validPhone("1390000000"), false);
});

test("maskPhone", () => {
  assert.equal(maskPhone("13900000001"), "139****0001");
});

test("formatDateTime converts UTC ms to Asia/Shanghai", () => {
  const ms = Date.UTC(2026, 11, 25, 0, 0, 0);
  assert.equal(formatDateTime(ms), "2026-12-25 08:00:00");
  assert.equal(formatDateTime(0), "—");
});

test("formatYuan uses integer cents", () => {
  assert.equal(formatYuan(12800), "¥128.00");
  assert.equal(formatYuan(16640), "¥166.40");
  assert.equal(formatYuan(123456789), "¥1,234,567.89");
});

test("order status labels and role/status guards", () => {
  assert.equal(orderStatusLabel("DISPATCHING"), "派单中");
  assert.equal(orderStatusLabel("UNKNOWN"), "UNKNOWN");
  assert.equal(orderStatusTone("COMPLETED"), "success");
  assert.equal(orderStatusTone("UNKNOWN"), "default");

  assert.equal(canAssignOrder("PAID"), true);
  assert.equal(canAssignOrder("DISPATCHING"), true);
  assert.equal(canAssignOrder("ASSIGNED"), false);
  assert.equal(canReassignOrder("ASSIGNED"), true);
  assert.equal(canReassignOrder("ACCEPTED"), true);
  assert.equal(canReassignOrder("DISPATCHING"), false);
  assert.equal(canForceCompleteOrder("IN_SERVICE"), true);
  assert.equal(canForceCompleteOrder("PENDING_CONFIRM"), true);
  assert.equal(canForceCompleteOrder("COMPLETED"), false);

  assert.equal(canDispatchRole("dispatcher"), true);
  assert.equal(canDispatchRole("county_manager"), true);
  assert.equal(canDispatchRole("platform_admin"), true);
  assert.equal(canDispatchRole("finance"), false);
  assert.equal(canDispatchRole("customer_service"), false);
  assert.equal(canForceCompleteRole("county_manager"), true);
  assert.equal(canForceCompleteRole("platform_admin"), true);
  assert.equal(canForceCompleteRole("dispatcher"), false);

  const now = 100_000_000;
  assert.equal(isDispatchOverdue(now - DISPATCH_DELAY_MS - 1, "DISPATCHING", now), true);
  assert.equal(isDispatchOverdue(now - DISPATCH_DELAY_MS, "DISPATCHING", now), false);
  assert.equal(isDispatchOverdue(now - DISPATCH_DELAY_MS - 1, "PAID", now), true);
  assert.equal(isDispatchOverdue(now - DISPATCH_DELAY_MS - 1, "ASSIGNED", now), false);
});

test("feePercentLabel matches the server-side PercentLabel", () => {
  // 与 internal/shared/kernel/fee.PercentLabel 逐值对齐：整数百分数不留 .0，小数最多两位。
  assert.equal(feePercentLabel(2000), "20");
  assert.equal(feePercentLabel(1250), "12.5");
  assert.equal(feePercentLabel(1), "0.01");
  assert.equal(feePercentLabel(0), "0");
  assert.equal(feePercentLabel(9999), "99.99");
  assert.equal(feePercentLabel(null), "");
});
