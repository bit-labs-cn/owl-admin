import { ref } from "vue";
import { notify } from "@bit-labs.cn/owl-ui/ui";
import { smsChannelAPI, type SmsChannelRow } from "../api/sms/channel";
import { pickPageList } from "../utils/page";

/** 加载短信通道下拉选项 */
export function useSmsChannelOptions() {
  const channelOptions = ref<SmsChannelRow[]>([]);
  const loading = ref(false);

  async function loadChannelOptions() {
    loading.value = true;
    try {
      const res = await smsChannelAPI.list({ page: 1, pageSize: 500 });
      channelOptions.value = pickPageList<SmsChannelRow>(res).list.filter(c => c.isEnabled);
    } catch {
      channelOptions.value = [];
      notify.error("加载通道列表失败");
    } finally {
      loading.value = false;
    }
  }

  return { channelOptions, loading, loadChannelOptions };
}
