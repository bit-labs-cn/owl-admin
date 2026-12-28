export const SMS_PERMS = {
  provider: {
    list: "sms:SmsProvider:List",
    create: "sms:SmsProvider:Create",
    update: "sms:SmsProvider:Update",
    delete: "sms:SmsProvider:Delete",
    detail: "sms:SmsProvider:Detail",
    types: "sms:SmsProvider:Types"
  },
  template: {
    list: "sms:SmsTemplate:List",
    create: "sms:SmsTemplate:Create",
    update: "sms:SmsTemplate:Update",
    delete: "sms:SmsTemplate:Delete"
  },
  channel: {
    list: "sms:SmsChannel:List",
    create: "sms:SmsChannel:Create",
    update: "sms:SmsChannel:Update",
    delete: "sms:SmsChannel:Delete"
  },
  message: {
    list: "sms:SmsMessage:List",
    delete: "sms:SmsMessage:Delete",
    resend: "sms:SmsMessage:Resend"
  },
  send: {
    send: "sms:SmsSend:Send",
    batchSend: "sms:SmsSend:BatchSend"
  },
  dashboard: {
    summary: "sms:SmsDashboard:Summary"
  },
  groupUsers: "admin:userGroup:GetUsersByGroupID"
} as const;
