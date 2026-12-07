export type SendMode = "single" | "batch" | "group";

export interface SmsSendForm {
  templateCode: string;
  phone: string;
  groupId: string;
  variables: Record<string, string>;
}

export function defaultSendForm(): SmsSendForm {
  return {
    templateCode: "",
    phone: "",
    groupId: "",
    variables: {}
  };
}
