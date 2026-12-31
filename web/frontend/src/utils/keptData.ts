/**
 * 连数据删以后只删了种子、留下数据的那几个（#933）：数据确实还被这台下载器里别的种子用着（例如辅种），
 * 或者读不到文件列表、没法确认有没有别的种子用着。提示接在「完成：成功 N，失败 M」后面；都没有时为空。
 */
export function keptDataSummary(results: { success: boolean; message?: string }[]): string {
  const kept = results.filter((r) => r.success && r.message?.includes("留下数据"));
  if (kept.length === 0) return "";
  const unsure = kept.filter((r) => r.message?.includes("没法确认")).length;
  const parts: string[] = [];
  if (kept.length > unsure) parts.push(`${kept.length - unsure} 个的数据还被别的种子用着`);
  if (unsure > 0) parts.push(`${unsure} 个读不到文件列表、没法确认有没有别的种子用着`);
  return `；${parts.join("，")}，只删了种子、留下数据`;
}
