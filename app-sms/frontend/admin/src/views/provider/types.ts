export interface ProviderFormData {
  id?: string;
  name: string;
  code: string;
  config: Record<string, string>;
  isEnabled: boolean;
  remark: string;
}

export function defaultProviderForm(): ProviderFormData {
  return {
    name: "",
    code: "",
    config: {},
    isEnabled: true,
    remark: ""
  };
}
