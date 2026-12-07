export const MESSAGE_STATUS_MAP: Record<string, string> = {
  pending: "待发送",
  sending: "发送中",
  sent: "已发送",
  failed: "失败",
  delivered: "已送达",
  unknown: "未知"
};

export function messageStatusTag(status: string) {
  return (
    ({ pending: "info", sending: "warning", sent: "success", failed: "danger", delivered: "", unknown: "info" }) as Record<
      string,
      "" | "success" | "warning" | "info" | "danger"
    >
  )[status] ?? "info";
}

export function canResendMessage(status: string) {
  return ["pending", "sending", "failed", "unknown"].includes(status);
}
