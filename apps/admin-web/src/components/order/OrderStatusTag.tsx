import type { OrderStatus } from "@guard-care/contracts";
import { orderStatusLabel, orderStatusTone } from "@guard-care/domain-rules";
import { SoTag } from "soforge-design";

interface Props {
  status: OrderStatus | string;
  size?: "small" | "default" | "large";
}

export function OrderStatusTag({ status, size = "small" }: Props) {
  return (
    <SoTag tone={orderStatusTone(status)} size={size}>
      {orderStatusLabel(status)}
    </SoTag>
  );
}
