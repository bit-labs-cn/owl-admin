export interface OAuthClientItem {
  id: string | number;
  client_id: string;
  client_type: "confidential" | "public";
  name: string;
  logo?: string;
  redirect_uris: string[];
  post_logout_redirect_uris?: string[];
  backchannel_logout_uri?: string;
  id_token_signed_response_alg?: "RS256" | "HS256";
  allowed_scopes: string;
  grant_types: string;
  skip_consent: boolean;
  status: number;
  active_grant_count?: number;
}

export const scopeLabels: Record<string, string> = {
  openid: "身份标识",
  profile: "基本资料",
  email: "邮箱",
  phone: "手机号",
  offline_access: "离线访问"
};

export function clientDraft(row?: OAuthClientItem) {
  return {
    name: row?.name ?? "",
    logo: row?.logo ?? "",
    client_type: row?.client_type ?? "confidential",
    redirect_uris: row?.redirect_uris?.length ? [...row.redirect_uris] : [""],
    post_logout_redirect_uris: [...(row?.post_logout_redirect_uris ?? [])],
    backchannel_logout_uri: row?.backchannel_logout_uri ?? "",
    id_token_signed_response_alg: row?.id_token_signed_response_alg || "RS256",
    allowed_scopes: (row?.allowed_scopes ?? Object.keys(scopeLabels).join(" ")).split(/\s+/).filter(Boolean),
    grant_types: row?.grant_types ?? "authorization_code refresh_token",
    skip_consent: row?.skip_consent ?? false,
    status: row?.status ?? 1
  };
}

export type ClientDraft = ReturnType<typeof clientDraft>;
