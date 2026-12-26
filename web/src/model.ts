export interface Config {
  Address: string;
  User: string;
  Password: string;
  Auth: "password" | "key";
  APIKey: string;
  Interval: number;
  Root: string;
  Auto: boolean;
}
export const kindNames = {
  tv: "TV 动画",
  movie: "剧场版 / 电影",
  special: "OVA / 特别篇",
};
type Kind = keyof typeof kindNames;
export interface Rule {
  Kind: Kind | "auto";
  Name: string;
  Source: string;
  Quarter: string;
  Folder: string;
  Quality: string;
  Language: string;
  Include: string;
  Exclude: string;
  Start: number;
  Total: number;
  Offset: number;
}
export interface Episode {
  Cloud?: "pending" | "preparing" | "uploading" | "failed" | "ready";
  CloudError?: string;
  Cleanup?: "pending" | "done" | "retained";
  CleanupError?: string;
  Watched?: boolean;
  Num: number;
  Status: string;
  Title: string;
  Note: string;
  Progress: number;
  Actual: string;
}
export interface Item {
  Title: string;
  Num: number;
  Reason: string;
}
export interface Show extends Rule {
  ResolvedKind?: Kind;
  LastPlayed?: number;
  CatalogKey?: string;
  ID: string;
  Revision: number;
  Highest: number;
  State: string;
  Checked: number;
  Success: number;
  Next: number;
  Error: string;
  Items: Item[];
  Episodes: Record<number, Episode>;
}
export interface Snapshot {
  server?: boolean;
  shows: Show[];
  settings: Config;
  configured: boolean;
  quarter: string;
  version: string;
  problem: string;
  busy: boolean;
  logs: { At: number; Name: string; Message: string }[];
}
export interface Preview {
  kind: Kind;
  catalogKey?: string;
  mixed: boolean;
  key: string;
  groups: {
    Num: number;
    Selected: number;
    Recommended: number;
    Versions: { Index: number; Title: string; Language: string }[];
  }[];
  excluded: Item[];
  highest: number;
  start: number;
  path: string;
}
export const blank = (q: string): Rule => ({
  Kind: "auto",
  Name: "",
  Source: "",
  Quarter: q,
  Folder: "",
  Quality: "",
  Language: "",
  Include: "",
  Exclude: "",
  Start: 1,
  Total: 0,
  Offset: 0,
});
export function samples(q: string): Show[] {
  return [
    "夏末列车",
    "放学后的天文部",
    "风吹过群青海岸",
    "星屑邮局",
    "昨日的回声",
  ].map((name, i) => {
    const high = [9, 7, 10, 12, 8][i]!;
    const episodes: Record<number, Episode> = {};
    for (let n = 1; n <= high; n++) {
      if (i === 2 && n === 8) continue;
      const dl = i === 1 && n === high;
      episodes[n] = {
        Num: n,
        Title:
          "[示例字幕组] " +
          name +
          " - " +
          String(n).padStart(2, "0") +
          " [1080p][CHS]",
        Status: dl ? "downloading" : "done",
        Note: "",
        Progress: dl ? 0.62 : 1,
        Actual: "",
      };
    }
    return {
      ...blank(q),
      Name: name,
      ID: "demo" + i,
      Highest: high,
      Start: 1,
      Total: i === 2 ? 24 : 12,
      Language: "简中",
      Quality: "1080p",
      Revision: 1,
      State: i === 3 ? "done" : i === 4 ? "paused" : "active",
      Checked: Date.now() / 1000,
      Success: Date.now() / 1000,
      Next: 0,
      Error: "",
      Episodes: episodes,
      Items: [],
      Folder: "示例目录",
    };
  });
}
export function missing(s: Show) {
  const ns: number[] = [];
  for (let n = s.Start; n <= s.Highest; n++) if (!s.Episodes[n]) ns.push(n);
  return ns;
}
export const eps = (s: Show) =>
  Object.values(s.Episodes).sort((a, b) => b.Num - a.Num);
export const done = (s: Show) =>
  eps(s).filter((e) => e.Status === "done").length;
export interface Catalog {
  Title: string;
  Cover: string;
  Total: number;
  Weekday: string;
  Bangumi: string;
}
export const watched = (s: Show) => eps(s).filter((e) => e.Watched).length;
export function playable(e?: Episode) {
  return e?.Status === "done" && (!e.Cloud || e.Cloud === "ready");
}
export function resume(s: Show) {
  const last = s.LastPlayed || 0;
  const available = eps(s)
    .filter((e) => playable(e) && !e.Watched)
    .reverse();
  return available.find((e) => e.Num >= last)?.Num || available[0]?.Num || 0;
}
export function playText(s: Show) {
  const n = resume(s);
  if (s.ResolvedKind === "movie") return n ? "播放正片" : "正片已看完";
  if (!n) return "已看完已下载集数";
  return (s.LastPlayed || watched(s) ? "继续观看" : "播放") + "第 " + n + " 集";
}
export const statuses: Record<string, string> = {
  active: "在追",
  paused: "已暂停",
  archived: "已归档",
  done: "已完结",
  removed: "已移除",
  queued: "待提交",
  verifying: "核对中",
  downloading: "下载中",
  review: "需处理",
  skipped: "已跳过",
};
export function status(s: Show) {
  if (s.State !== "active") return s.State;
  if (s.Error || missing(s).length || eps(s).some((e) => e.Status === "review"))
    return "review";
  return (
    eps(s).find(
      (e) =>
        e.Status === "downloading" ||
        e.Status === "verifying" ||
        e.Status === "queued",
    )?.Status || "active"
  );
}
export const fmt = (x: number) =>
  x
    ? new Date(x * 1000).toLocaleString("zh-CN", {
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        hour12: false,
      })
    : "尚未检查";
export function quarter(q: string, shift = 0) {
  const d = new Date(
    Number(q.slice(0, 4)),
    Number(q.slice(-2)) - 1 + shift * 3,
    1,
  );
  return d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0");
}
export const label = (q: string) =>
  q.slice(0, 4) + " 年 " + Number(q.slice(-2)) + " 月番";
