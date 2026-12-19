import type { SiteConfig } from "@/api";

/**
 * 打开站点用的地址：网页地址（M-Team 这类接口地址与网页分开的站点）优先，
 * 其次是首选地址（#1001），再是站点内置的第一个地址；都没有时为 undefined，调用方再退到登录状态里的地址。
 */
export function siteHomeUrl(
  site?: Pick<SiteConfig, "web_url" | "preferred_url" | "urls"> | null,
): string | undefined {
  if (!site) return undefined;
  return site.web_url || site.preferred_url || site.urls?.[0] || undefined;
}
