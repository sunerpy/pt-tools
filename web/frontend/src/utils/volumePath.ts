/** 校验的是下载器里的路径。保留盘符与 UNC 写法，不让浏览器按网址解析和规范化。 */
export function validVolumePath(raw: string): boolean {
  const path = raw.trim();
  if ([...path].length > 500 || /\p{Cc}/u.test(path)) return false;
  const unc = path.startsWith("\\\\");
  const drive = /^[a-zA-Z]:[\\/]/.test(path);
  if (!unc && !drive && (!path.startsWith("/") || path.includes("\\"))) return false;
  const rest = path.slice(unc ? 2 : drive ? 3 : 1).replaceAll("\\", "/");
  if (!rest) return !unc;
  const parts = rest.replace(/\/$/, "").split("/");
  if (unc && parts.length < 2) return false;
  return parts.every(
    (part) =>
      part !== "" &&
      part !== "." &&
      part !== ".." &&
      (!(drive || unc) || !/[<>:"|?*]|[. ]$/.test(part)),
  );
}
