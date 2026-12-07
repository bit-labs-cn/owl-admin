import { ref } from "vue";
import { ElMessage } from "element-plus";
import { smsProviderAPI, type SmsProviderRow } from "../api/sms/provider";
import { pickPageList } from "../utils/page";

/** 加载服务商下拉选项（雪花 ID 使用 string） */
export function useSmsProviderOptions() {
  const providerOptions = ref<SmsProviderRow[]>([]);
  const loading = ref(false);

  async function loadProviderOptions() {
    loading.value = true;
    try {
      const res = await smsProviderAPI.list({ page: 1, pageSize: 500 });
      providerOptions.value = pickPageList<SmsProviderRow>(res).list;
    } catch {
      providerOptions.value = [];
      ElMessage.error("加载服务商列表失败");
    } finally {
      loading.value = false;
    }
  }

  return { providerOptions, loading, loadProviderOptions };
}
