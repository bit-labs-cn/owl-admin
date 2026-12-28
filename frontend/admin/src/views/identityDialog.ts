import { confirmation } from "@bit-labs.cn/owl-ui/ui";
import "./identityDialog.scss";

export async function confirmIdentityAction(
  title: string,
  message: string,
  action: string,
  reason = false
): Promise<string | null> {
  try {
    const result = await confirmation.open({
      title, message, type: "warning",
      customClass: "identity-confirm",
      appendTo: document.body,
      closeOnClickModal: false,
      closeOnPressEscape: false,
      showCancelButton: true,
      cancelButtonText: "取消",
      confirmButtonText: action,
      confirmButtonClass: "el-button--danger",
      showInput: reason,
      inputType: "textarea",
      inputPlaceholder: "撤销原因（可选），例如员工离职、权限调整",
      autofocus: reason
    });
    return typeof result === "object" ? result.value?.trim() ?? "" : "";
  } catch (error) {
    if (error === "cancel" || error === "close") return null;
    throw error;
  }
}
