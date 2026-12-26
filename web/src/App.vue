<script setup lang="ts">
import { ref, computed, onMounted, watch } from "vue";
import { NDrawer, NDrawerContent, NConfigProvider, zhCN } from "naive-ui";
import {
  LibraryBig,
  Settings2,
  FolderOpen,
  History,
  Archive,
  ChevronLeft,
  ChevronRight,
  Plus,
  RefreshCw,
  Search,
  Check,
  ArrowRight,
  Radio,
  Rss,
  Play,
  Inbox,
  Trash2,
  Power,
  Menu,
  X,
  ArrowUpRight,
  BookOpen,
  Download,
  TriangleAlert,
  SlidersHorizontal,
} from "lucide-vue-next";
import Scene from "./Scene.vue";
import Cover from "./Cover.vue";
import QuarterPicker from "./QuarterPicker.vue";
import MikanPicker from "./MikanPicker.vue";
import {
  type Snapshot,
  type Config,
  type Rule,
  type Preview,
  type Catalog,
  type Episode,
  type Show,
  kindNames,
  blank,
  missing,
  eps,
  done,
  watched,
  resume,
  playText,
  playable,
  statuses,
  status,
  samples,
  fmt,
  quarter,
  label,
} from "./model";
const session =
  location.hash.slice(1) || sessionStorage.getItem("tracker") || "";
if (location.hash) {
  sessionStorage.setItem("tracker", session);
  history.replaceState({}, "", location.pathname);
}
const data = ref<Snapshot>(),
  loginRequired = ref(false),
  passcode = ref(""),
  playing = ref<{
    url: string;
    title: string;
    id: string;
    num: number;
    started: boolean;
  }>(),
  videoError = ref(false),
  page = ref("list"),
  q = ref(""),
  tab = ref("all"),
  search = ref(""),
  searchTab = ref("all"),
  searchInput = ref<HTMLInputElement>(),
  drawer = ref(""),
  sel = ref(""),
  demo = ref(false),
  busy = ref(false),
  pickingFolder = ref(false),
  selectingSource = ref(false),
  readingDate = ref(false),
  quarterEdited = ref(false),
  detectedQuarter = ref(""),
  premiere = ref(""),
  totalEdited = ref(false),
  menu = ref(false);
const error = ref(""),
  toast = ref(""),
  closed = ref(""),
  cfg = ref<Config>(),
  rule = ref<Rule>(blank("")),
  preview = ref<Preview>(),
  back = ref<number[]>([]),
  paused = ref(false),
  confirmed = ref(false),
  testResult = ref("");
let timer = 0,
  poll = 0;
async function api<T = unknown>(op: string, body: object = {}): Promise<T> {
  const res = await fetch("/api/v1/" + op, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Tracker": session },
    body: JSON.stringify(body),
  });
  if (res.status === 401) {
    loginRequired.value = true;
    playing.value = undefined;
    drawer.value = "";
    data.value = undefined;
    cfg.value = undefined;
    throw Error("请登录服务器");
  }
  if (res.status === 403)
    throw Error(
      data.value?.server
        ? "请通过正确的 SSH 隧道访问"
        : "请双击 AnimeTracker.exe 重新打开管理页",
    );
  const d = await res.json();
  if (!res.ok) throw Error(d.error || "操作失败");
  return d;
}
async function reload() {
  if (loginRequired.value) return;
  try {
    const d = await api<Snapshot>("state");
    if (loginRequired.value) return;
    if (!q.value || (q.value === data.value?.quarter && !drawer.value))
      q.value = d.quarter;
    data.value = d;
    closed.value = "";
  } catch (e) {
    closed.value =
      e instanceof Error && e.message.includes("AnimeTracker")
        ? e.message
        : data.value?.server
          ? "无法连接服务器，请检查 SSH 隧道"
          : "无法连接后台，请检查服务是否已启动";
  }
}
function say(s: string) {
  toast.value = s;
  clearTimeout(timer);
  timer = window.setTimeout(() => (toast.value = ""), 3000);
}
async function task(f: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await f();
  } catch (e) {
    error.value = e instanceof Error ? e.message : "操作未完成";
  } finally {
    busy.value = false;
  }
}
onMounted(async () => {
  await reload();
  poll = window.setInterval(reload, 5000);
});
const nav = [
  { key: "list", text: "我的追番", icon: LibraryBig },
  { key: "archive", text: "归档记录", icon: Archive },
  { key: "log", text: "运行记录", icon: History },
  { key: "settings", text: "设置", icon: Settings2 },
];
function go(key: string) {
  menu.value = false;
  demo.value = false;
  page.value = key;
  tab.value = "all";
  search.value = "";
  error.value = "";
  drawer.value = "";
  testResult.value = "";
  cfg.value = undefined;
  if (key === "settings" && data.value) {
    cfg.value = { ...data.value.settings };
    if (!data.value.configured) cfg.value.Auth = "key";
  }
}
const canReuse = computed(() => {
  const c = cfg.value,
    s = data.value?.settings;
  return !!(
    c &&
    s &&
    data.value?.configured &&
    c.Address === s.Address &&
    c.Auth === s.Auth &&
    (c.Auth === "key" || c.User === s.User)
  );
});
watch(
  cfg,
  () => {
    testResult.value = "";
    if (page.value === "settings") error.value = "";
  },
  { deep: true },
);
async function detect() {
  await task(async () => {
    const c = cfg.value;
    const addr = await api<string>("detect");
    if (!c || c !== cfg.value) return;
    if (c.Address !== addr) {
      c.Password = "";
      c.APIKey = "";
      c.Address = addr;
    }
    say("已从 qB 配置读取 " + addr);
  });
}
function changeAuth(mode: Config["Auth"]) {
  const c = cfg.value;
  if (!c || c.Auth === mode) return;
  c.Password = "";
  c.APIKey = "";
  c.Auth = mode;
}
const demoRows = computed(() => samples(q.value));
const searchKey = (text: string) =>
  text.normalize("NFKC").toLowerCase().replace(/\s+/g, "");
const keyword = computed(() => searchKey(search.value));
const globalSearch = computed(
  () => page.value === "list" && !demo.value && !!keyword.value,
);
const searchLabel = computed(() =>
  page.value === "archive"
    ? "搜索归档记录"
    : demo.value
      ? "搜索示例番剧"
      : "搜索全部番剧",
);
// Search has its own status filter. Clearing it restores the previous view.
const activeTab = computed({
  get: () => (keyword.value ? searchTab.value : tab.value),
  set: (value: string) => {
    if (keyword.value) searchTab.value = value;
    else tab.value = value;
  },
});
watch(keyword, (term) => {
  if (!term) searchTab.value = "all";
});
function clearSearch() {
  search.value = "";
  searchInput.value?.focus();
}
const list = computed(() => {
  const rows = demo.value ? demoRows.value : data.value?.shows || [];
  const term = keyword.value;
  return rows.filter((s) => {
    if (term && !searchKey(s.Name).includes(term)) return false;
    if (page.value === "archive")
      return ["archived", "removed"].includes(s.State);
    if (globalSearch.value) return s.State !== "removed";
    return !["archived", "removed"].includes(s.State) && s.Quarter === q.value;
  });
});
const current = computed(() => list.value.find((s) => s.ID === sel.value));
const catalog = ref<Record<string, Catalog>>({});
const nextRequest = new Map<string, number>();
async function fetchCatalog(
  key: string | undefined,
  body: { ID?: string; Preview?: string },
) {
  if (!key || Date.now() < (nextRequest.get(key) || 0)) return;
  nextRequest.set(key, Date.now() + 60000);
  try {
    const info = await api<Catalog>("catalog", body);
    catalog.value[key] = info;
    nextRequest.set(key, Date.now() + (info.Cover ? 86400000 : 600000));
  } catch {
    // A slow or unavailable poster must not prevent preview, save or playback.
  }
}
watch(
  list,
  (rows, _, onCleanup) => {
    const loadCovers = () => {
      for (const s of rows) void fetchCatalog(s.CatalogKey, { ID: s.ID });
    };
    if (!keyword.value) return loadCovers();
    // Match names immediately, but skip cover requests for intermediate keystrokes.
    const delay = window.setTimeout(loadCovers, 300);
    onCleanup(() => window.clearTimeout(delay));
  },
  { immediate: true },
);
watch(preview, (p) => {
  if (p) void fetchCatalog(p.catalogKey, { Preview: p.key });
});
const infoFor = (s: Show) => catalog.value[s.CatalogKey || ""];
const total = (s: Show) => s.Total || infoFor(s)?.Total || 0;
const previewInfo = computed(
  () => catalog.value[preview.value?.catalogKey || ""],
);
const episodeNumbers = computed(() => {
  const s = current.value;
  if (!s) return [];
  const end = Math.max(total(s), s.Highest, ...eps(s).map((e) => e.Num));
  return Array.from({ length: end }, (_, j) => j + 1);
});
const marking = ref(false);
watch(drawer, () => (marking.value = false));
function cloudText(ep: Episode) {
  return ep.Cloud
    ? {
        pending: "等待上传",
        preparing: "准备视频中",
        uploading: "正在上传 OSS",
        failed: "上传失败",
        ready: "可在线播放",
      }[ep.Cloud]
    : "";
}
function pendingText(s: Show) {
  const pending = eps(s).filter((e) => e.Status === "done" && !playable(e));
  if (!pending.length) return "";
  return cloudText(
    pending.find((e) => e.Cloud === "failed") ||
      pending.find((e) => e.Cloud !== "pending") ||
      pending[0]!,
  );
}
function episodeHint(ep?: Episode) {
  if (!ep) return "暂无下载";
  if (ep.Cloud && !playable(ep)) return ep.CloudError || cloudText(ep);
  if (ep.Status === "done")
    return (
      (ep.Watched ? "已看完 · " : "") +
      (marking.value ? (ep.Watched ? "取消标记" : "标为看完") : "点击播放")
    );
  return (
    statuses[ep.Status] +
    (ep.Status === "downloading"
      ? " " + Math.floor(ep.Progress * 100) + "%"
      : "")
  );
}
async function media(s: Show, op: "play" | "open-folder" | "watched", n = 0) {
  if (demo.value) return;
  await task(async () => {
    const value = !s.Episodes[n]?.Watched;
    const result = await api<string | boolean>(op, {
      ID: s.ID,
      Num: n,
      Watched: value,
    });
    if (op === "play" && typeof result === "string") {
      videoError.value = false;
      playing.value = {
        url: result,
        id: s.ID,
        num: n,
        started: false,
        title:
          s.Name +
          (s.ResolvedKind === "movie" ? " · 正片" : " · 第 " + n + " 集"),
      };
      return;
    }
    if (op === "open-folder") return;
    await reload();
    say(
      op === "play"
        ? s.ResolvedKind === "movie"
          ? "已打开正片"
          : "已打开第 " + n + " 集"
        : value
          ? "已标为看完"
          : "已取消看完标记",
    );
  });
}
function showPlayer(el: unknown) {
  if (el instanceof HTMLDialogElement && !el.open) el.showModal();
}
async function onPlaying() {
  const v = playing.value;
  if (!v || v.started) return;
  v.started = true;
  try {
    await api("played", { ID: v.id, Num: v.num });
    await reload();
  } catch {
    v.started = false;
    say("观看记录保存失败");
  }
}
async function retryUpload(id: string, n: number) {
  await task(async () => {
    await api("retry-upload", { ID: id, Num: n });
    await reload();
    say("已重新安排上传");
  });
}
async function loginServer() {
  await task(async () => {
    await api("login", { Password: passcode.value });
    passcode.value = "";
    loginRequired.value = false;
    await reload();
  });
}
async function logoutServer() {
  await task(async () => {
    await api("logout");
    location.reload();
  });
}
const tabs = computed(() =>
  page.value === "archive"
    ? ["all", "archived", "removed"]
    : [
        "all",
        "active",
        "downloading",
        "review",
        "done",
        "paused",
        ...(globalSearch.value ? ["archived"] : []),
      ],
);
const by = (t: string) =>
  list.value.filter(
    (s) =>
      t === "all" ||
      (t === "active"
        ? s.State === "active"
        : t === "downloading"
          ? eps(s).some((e) => e.Status === "downloading")
          : status(s) === t),
  );
const filtered = computed(() => by(activeTab.value));
const queued = computed(() => {
  const s = current.value,
    r = rule.value;
  const pending = new Set<number>();
  if (
    s &&
    !r.Source &&
    s.Start === preview.value?.start &&
    (s.ResolvedKind || "tv") === preview.value?.kind &&
    s.Total === (preview.value?.kind === "movie" ? 1 : r.Total) &&
    s.Language === r.Language &&
    s.Quality === r.Quality &&
    s.Include === r.Include &&
    s.Exclude === r.Exclude
  ) {
    for (const e of eps(s)) if (e.Status === "queued") pending.add(e.Num);
  }
  for (const v of preview.value?.groups || []) {
    if (
      (v.Num >= preview.value!.start || back.value.includes(v.Num)) &&
      (!s?.Episodes[v.Num] || s.Episodes[v.Num].Status === "queued")
    )
      pending.add(v.Num);
  }
  return pending.size;
});
watch(queued, () => (confirmed.value = false));
function recorded(n: number) {
  const ep = current.value?.Episodes[n];
  return ep && ep.Status !== "queued";
}
const connection = computed(() =>
  data.value?.version
    ? "已连接"
    : data.value?.problem
      ? "连接异常"
      : data.value?.configured
        ? "等待连接"
        : "未配置",
);
const last = computed(() => Math.max(0, ...list.value.map((s) => s.Checked)));
watch(q, () => {
  search.value = "";
  tab.value = "all";
});
watch(drawer, () => (error.value = ""));
function edit(s?: Show) {
  selectingSource.value = false;
  readingDate.value = false;
  quarterEdited.value = false;
  detectedQuarter.value = "";
  premiere.value = "";
  totalEdited.value = !!s?.Total;
  sel.value = s?.ID || "";
  rule.value = blank(q.value);
  if (s) {
    for (const k of Object.keys(rule.value) as (keyof Rule)[])
      Object.assign(rule.value, { [k]: s[k] });
    rule.value.Kind ||= "auto";
    rule.value.Folder = s.Folder.split(/[\\/]/).pop() || s.Name;
  }
  preview.value = undefined;
  back.value = [];
  paused.value = false;
  confirmed.value = false;
  drawer.value = "edit";
}
function suggest(total: number, period: string, date: string) {
  if (!totalEdited.value) rule.value.Total = total;
  if (sel.value) return;
  detectedQuarter.value = period;
  premiere.value = date;
  if (!quarterEdited.value) rule.value.Quarter = period || q.value;
}
function chooseQuarter(period: string, manual = true) {
  quarterEdited.value = manual;
  rule.value.Quarter = period;
}
// Keep the official title for display even when it contains Windows path separators.
const defaultFolder = computed(() =>
  rule.value.Name.replace(/[<>:"/\\|?*]/g, "_").replace(/[ .]+$/, ""),
);
async function inspect() {
  if (selectingSource.value || readingDate.value) return;
  await task(async () => {
    const p = await api<Preview>("preview", {
      ...rule.value,
      Folder: rule.value.Folder || defaultFolder.value,
      ID: sel.value,
      Revision: current.value?.Revision,
    });
    if (p.kind !== "movie") rule.value.Start = p.start;
    paused.value = p.mixed;
    preview.value = p;
    back.value = [];
    confirmed.value = false;
  });
}
async function save() {
  await task(async () => {
    await api("save", {
      Preview: preview.value!.key,
      Choices: Object.fromEntries(
        preview
          .value!.groups.filter(
            (g) => g.Versions.length > 1 && !recorded(g.Num),
          )
          .map((g) => [g.Num, g.Selected]),
      ),
      Start: preview.value!.start,
      Pause: paused.value,
      Backfill: back.value,
      Confirm: confirmed.value,
    });
    const target = rule.value.Quarter;
    go("list");
    q.value = target;
    await reload();
    say("已保存追番");
  });
}
async function action(s: Show, Action: string, Num?: number, Index?: number) {
  if (
    ["retry", "removed", "skip", "queue"].includes(Action) &&
    !confirm(
      (
        {
          retry: "请确认 qB 中没有本集任务。重新提交？",
          removed: "移到已移除列表？本地文件和 qB 任务都会保留。",
          skip: "跳过这一集？",
          queue: "确认提交所选资源到下载队列？",
        } as Record<string, string>
      )[Action],
    )
  )
    return;
  await task(async () => {
    await api("action", {
      ID: s.ID,
      Revision: s.Revision,
      Action,
      Num,
      Index,
      Name: Index == null ? "" : s.Items[Index]?.Title,
    });
    await reload();
    if (!current.value) drawer.value = "";
    say("已更新");
  });
}
async function check(id = "") {
  await task(async () => {
    await api("check", { ID: id });
    say("已安排检查");
    await reload();
  });
}
async function chooseFolder() {
  const form = cfg.value;
  if (!form) return;
  await task(async () => {
    pickingFolder.value = true;
    try {
      const selected = await api<string>("pick-folder", { Folder: form.Root });
      if (selected && form === cfg.value) form.Root = selected;
    } finally {
      pickingFolder.value = false;
    }
  });
}
async function settings(test: boolean) {
  await task(async () => {
    testResult.value = "";
    if (test)
      testResult.value =
        "连接成功 · " + (await api<string>("test", { Config: cfg.value }));
    else {
      await api("settings", { Config: cfg.value });
      await reload();
      go("settings");
      say("设置已保存");
    }
  });
}
async function quit() {
  if (confirm("退出后将停止自动检查。确定退出后台？")) {
    clearInterval(poll);
    await api("quit");
    closed.value = "后台已退出，双击 AnimeTracker.exe 可再次启动";
  }
}
</script>
<template>
  <n-config-provider
    :locale="zhCN"
    :theme-overrides="{
      common: {
        primaryColor: '#e55360',
        fontFamily: 'Segoe UI, Microsoft YaHei, sans-serif',
      },
    }"
  >
    <div v-if="loginRequired" class="server-login">
      <form class="form" @submit.prevent="loginServer">
        <div class="brand">
          <span><Play fill="currentColor" /></span>AnimeTracker
        </div>
        <h2>登录私人番剧库</h2>
        <label
          >服务器口令<input
            required
            autofocus
            type="password"
            autocomplete="current-password"
            v-model="passcode"
            placeholder="请输入登录口令"
        /></label>
        <div class="warn" v-if="error">{{ error }}</div>
        <button type="submit" class="primary" :disabled="busy">登录</button>
      </form>
    </div>
    <div v-else-if="closed" class="center">{{ closed }}</div>
    <div v-else-if="data" class="shell">
      <div v-if="menu" class="shade" @click="menu = false"></div>
      <aside :class="{ open: menu }">
        <div class="brand">
          <span><Play :size="19" fill="currentColor" /></span>AnimeTracker
        </div>
        <div class="navtitle">资料库</div>
        <button
          v-for="v in nav"
          :key="v.key"
          :class="{ selected: page === v.key }"
          @click="go(v.key)"
        >
          <component :is="v.icon" :size="19" />{{ v.text
          }}<i
            v-if="
              v.key === 'list' && data.shows.some((s) => s.State === 'active')
            "
            >{{ data.shows.filter((s) => s.State === "active").length }}</i
          >
        </button>
        <div class="bottom">
          <button @click="go('settings')" class="connection">
            <Radio :size="19" /><span
              >qBittorrent<small
                ><b :class="{ on: data.version }"></b>{{ connection }}</small
              ></span
            ><ChevronRight :size="14" />
          </button>
          <button v-if="data.server" @click="logoutServer" class="quit">
            <Power :size="15" />退出登录 <small>服务器版</small>
          </button>
          <button v-else @click="quit" class="quit">
            <Power :size="15" />退出后台 <small>v0.5.3</small>
          </button>
        </div>
      </aside>
      <main>
        <header>
          <button class="mobile plain" @click="menu = true"><Menu /></button>
          <h1>{{ nav.find((v) => v.key === page)?.text }}</h1>
          <span class="tag" v-if="demo">示例模式</span>
          <div class="grow"></div>
          <template v-if="page === 'list'">
            <button v-if="demo" @click="go('list')"><X />退出示例</button>
            <template v-else>
              <button
                class="quiet"
                @click="check()"
                :disabled="
                  busy ||
                  data.busy ||
                  !data.shows.some((s) => s.State === 'active')
                "
              >
                <RefreshCw :class="{ spin: data.busy }" /><span>立即检查</span>
              </button>
              <button class="primary" @click="edit()"><Plus />添加追番</button>
            </template></template
          >
        </header>
        <div v-if="error && !drawer" class="warn">{{ error }}</div>
        <template v-if="page === 'list' || page === 'archive'">
          <section class="bar">
            <div v-if="globalSearch" class="row">
              <strong role="status">全部季度 · {{ list.length }} 部</strong>
              <button class="link" @click="clearSearch">
                <ChevronLeft :size="15" />返回 {{ label(q) }}
              </button>
            </div>
            <template v-else-if="page === 'list'">
              <QuarterPicker
                v-model="q"
                title="浏览季度"
                :current="data.quarter"
              />
              <div class="arrows">
                <button
                  title="上一季"
                  aria-label="上一季"
                  :disabled="q === '1000-01'"
                  @click="q = quarter(q, -1)"
                >
                  <ChevronLeft /></button
                ><button
                  title="下一季"
                  aria-label="下一季"
                  :disabled="q === '9999-10'"
                  @click="q = quarter(q, 1)"
                >
                  <ChevronRight />
                </button>
              </div>
              <button
                v-if="q !== data.quarter"
                class="link"
                @click="q = data.quarter"
              >
                回到本季
              </button>
            </template>
            <div class="grow"></div>
            <div class="search" role="search">
              <Search /><input
                ref="searchInput"
                v-model="search"
                :placeholder="searchLabel"
                :aria-label="searchLabel"
                @keydown.esc="!$event.isComposing && clearSearch()"
              />
              <button
                v-if="search"
                type="button"
                class="clear-search"
                aria-label="清空搜索"
                @click="clearSearch"
              >
                <X />
              </button>
            </div>
          </section>
          <div class="tabs">
            <button
              v-for="t in tabs"
              :key="t"
              :class="{ chosen: activeTab === t }"
              @click="activeTab = t"
            >
              {{ statuses[t] || "全部" }} <small>{{ by(t).length }}</small>
            </button>
          </div>
          <div v-if="demo" class="hint">
            <BookOpen />以下是本地示例，点击番名可查看分集。示例不会保存或下载。
          </div>
          <div v-if="keyword && !list.length" class="center">
            {{ globalSearch ? "所有季度都没有匹配的番剧" : "没有匹配的番剧" }}
            <button class="link" @click="clearSearch">退出搜索</button>
          </div>
          <div v-else-if="!list.length" class="empty">
            <Scene />
            <h2>
              {{
                page === "archive" ? "还没有归档记录" : "这一季，想追哪部番？"
              }}
            </h2>
            <template v-if="page === 'list'"
              ><p>添加单番 RSS 订阅，新集发布后自动交给 qBittorrent。</p>
              <div class="row">
                <button class="primary" @click="edit()"><Plus />添加追番</button
                ><button
                  class="plain"
                  @click="
                    demo = true;
                    tab = 'all';
                    search = '';
                  "
                >
                  查看示例<ArrowRight />
                </button></div
            ></template>
            <p v-else>归档和移除的番剧会保留在这里。</p>
          </div>
          <div v-else-if="!filtered.length" class="center">
            没有符合条件的番剧<button class="link" @click="activeTab = 'all'">
              清除筛选
            </button>
          </div>
          <div v-else class="table">
            <div class="line titles">
              <span>番剧</span><span>更新</span><span>下载与观看</span
              ><span>状态</span><span>播放</span><span />
            </div>
            <div v-for="s in filtered" :key="s.ID" class="line library-line">
              <button
                class="name"
                @click="
                  sel = s.ID;
                  drawer = 'detail';
                "
                :aria-label="'查看' + s.Name + '详情'"
              >
                <span class="thumb">
                  <Cover v-if="demo" :n="Number(s.ID.slice(-1))" />
                  <img
                    v-else-if="infoFor(s)?.Cover"
                    :src="infoFor(s)?.Cover"
                    alt=""
                  />
                  <span v-else>{{ s.Name.charAt(0) }}</span>
                </span>
                <span class="name-text">
                  <strong>{{ s.Name }}</strong>
                  <small>{{
                    [
                      globalSearch || page === "archive"
                        ? label(s.Quarter)
                        : null,
                      globalSearch && s.State === "archived" ? "已归档" : null,
                      s.ResolvedKind === "movie"
                        ? "剧场版"
                        : s.ResolvedKind === "special"
                          ? "OVA / 特别篇"
                          : null,
                      s.Quality,
                      s.Language,
                    ]
                      .filter(Boolean)
                      .join(" · ") || "单番订阅"
                  }}</small>
                  <small class="mobile-progress"
                    >已下载 {{ done(s) }} · 看完 {{ watched(s) }}
                    {{ s.ResolvedKind === "movie" ? "部" : "集" }}</small
                  >
                </span>
              </button>
              <div class="release-info">
                {{
                  s.Highest
                    ? s.ResolvedKind === "movie"
                      ? "正片"
                      : "第 " + s.Highest + " 集"
                    : "—"
                }}<small
                  v-if="s.ResolvedKind !== 'movie' && infoFor(s)?.Weekday"
                  >每{{ infoFor(s)?.Weekday }}</small
                >
              </div>
              <div class="progress">
                {{ done(s) }}
                <small
                  >/ {{ total(s) || "—" }}
                  {{ s.ResolvedKind === "movie" ? "部" : "集" }}</small
                >
                <div>
                  <b
                    :style="{
                      width:
                        Math.min(
                          100,
                          (done(s) * 100) / (total(s) || s.Highest || 1),
                        ) + '%',
                    }"
                  ></b>
                </div>
                <small
                  >看完 {{ watched(s) }}
                  {{ s.ResolvedKind === "movie" ? "部" : "集" }}</small
                >
              </div>
              <div class="library-status">
                <span class="state" :class="status(s)"
                  >{{ statuses[status(s)] }}
                  {{
                    status(s) === "downloading"
                      ? Math.floor(
                          (eps(s).find((e) => e.Status === "downloading")
                            ?.Progress || 0) * 100,
                        ) + "%"
                      : ""
                  }}
                </span>
                <small>{{ fmt(s.Checked) }}</small>
              </div>
              <button
                v-if="!demo && resume(s)"
                class="quick-play"
                @click="media(s, 'play', resume(s))"
                :disabled="busy"
                :aria-label="playText(s)"
              >
                <Play :size="13" fill="currentColor" /><span
                  v-if="s.ResolvedKind === 'movie'"
                  >播放正片</span
                ><span v-else
                  >{{ s.LastPlayed || watched(s) ? "续看第" : "播放第" }}
                  {{ resume(s) }} 集</span
                >
              </button>
              <small v-else class="no-play">{{
                demo
                  ? "示例"
                  : pendingText(s) || (done(s) ? "已看完" : "待下载")
              }}</small>
              <ChevronRight />
            </div>
          </div>
          <footer v-if="page === 'list' && !demo">
            <span><Radio />每 {{ data.settings.Interval }} 分钟检查一次</span
            ><span v-if="last">最近检查 {{ fmt(last) }}</span
            ><button v-if="!data.version" class="link" @click="go('settings')">
              配置下载器 <ArrowUpRight />
            </button>
          </footer>
        </template>
        <template v-if="page === 'log'">
          <p>最近 100 条记录 · 保留 30 天</p>
          <div v-if="!data.logs.length" class="center">
            <Inbox />尚无运行记录
          </div>
          <div class="log" v-for="l in data.logs">
            <small>{{ fmt(l.At) }}</small><strong>{{ l.Name }}</strong
            ><span>{{ l.Message }}</span>
          </div>
        </template>
        <form
          v-if="page === 'settings' && cfg"
          class="form settings"
          @submit.prevent="settings(false)"
        >
          <h2>
            qBittorrent
            <span class="state" :class="{ active: data.version }">{{
              connection
            }}</span>
          </h2>
          <template v-if="!data.server"
            ><p>
              在 qB 的「工具 → 选项 → Web
              UI」启用网页用户界面。自动检测只读取本机配置中的地址与端口。
            </p>
            <div v-if="data.problem" class="warn">{{ data.problem }}</div>
            <div class="endpoint">
              <label
                >Web UI 地址<input
                  required
                  v-model.trim="cfg.Address"
                  placeholder="http://127.0.0.1:8080"
                  :disabled="busy"
              /></label>
              <button type="button" @click="detect" :disabled="busy">
                <Radio />自动检测
              </button>
            </div>
            <div class="auth-switch" role="group" aria-label="认证方式">
              <button
                type="button"
                :aria-pressed="cfg.Auth === 'key'"
                @click="changeAuth('key')"
                :disabled="busy"
              >
                API Key
              </button>
              <button
                type="button"
                :aria-pressed="cfg.Auth === 'password'"
                @click="changeAuth('password')"
                :disabled="busy"
              >
                账号密码
              </button>
            </div>
            <template v-if="cfg.Auth === 'key'">
              <label
                >API Key<input
                  type="password"
                  autocomplete="new-password"
                  spellcheck="false"
                  v-model.trim="cfg.APIKey"
                  :disabled="busy"
                  :placeholder="
                    canReuse
                      ? '已保存，留空保留原密钥'
                      : '粘贴 qbt_ 开头的 32 位密钥'
                  "
              /></label>
              <p>
                qB 5.2 及以上版本支持。在 Web UI 设置的 API Key
                区域生成并复制。已有密钥时请直接使用，重新生成会让旧密钥失效。
              </p>
            </template>
            <div v-else class="pair">
              <label>用户名<input required v-model.trim="cfg.User" /></label
              ><label
                >密码<input
                  type="password"
                  autocomplete="new-password"
                  v-model="cfg.Password"
                  :placeholder="
                    canReuse ? '已保存，留空保留原密码' : 'Web UI 密码'
                  "
              /></label>
            </div>
          </template>
          <template v-else>
            <p>
              独立 qB 服务 · {{ cfg.Address }}<br />网页播放使用私有
              OSS。上传并校验成功后，自动删除本服务提交的 qB
              任务和下载文件，停止做种。云端只保留播放用的 MP4。
            </p>
            <div v-if="data.problem" class="warn">{{ data.problem }}</div>
          </template>
          <div class="row">
            <button type="button" :disabled="busy" @click="settings(true)">
              <Radio />测试连接</button
            ><span class="ok">{{
              testResult ||
              (canReuse && !cfg.APIKey && !cfg.Password ? data.version : "")
            }}</span>
          </div>
          <h2>存储与自动检查</h2>
          <div class="endpoint">
            <label
              >新追番的下载根目录
              <input
                v-model.trim="cfg.Root"
                :disabled="pickingFolder || data.server"
                required
              />
            </label>
            <button
              v-if="!data.server"
              type="button"
              @click="chooseFolder"
              :disabled="busy"
            >
              <FolderOpen />{{ pickingFolder ? "选择中…" : "选择文件夹" }}
            </button>
          </div>
          <div class="pair">
            <label
              >检查间隔（分钟）<input
                type="number"
                min="10"
                max="120"
                required
                v-model.number="cfg.Interval" /></label
            ><label v-if="!data.server" class="check"
              ><input type="checkbox" v-model="cfg.Auto" />登录 Windows
              后静默启动</label
            >
          </div>
          <p>
            退出浏览器不会停止检查。请保持 qB
            运行，关机期间的更新会在下次启动时检查。
          </p>
          <button class="primary" :disabled="busy"><Check />保存设置</button>
        </form>
      </main>
      <n-drawer
        :show="!!drawer"
        @update:show="
          (v) => {
            if (!v) drawer = '';
          }
        "
        width="min(540px, 100vw)"
        :mask-closable="!busy"
      >
        <n-drawer-content
          :title="
            drawer === 'edit' ? (sel ? '编辑订阅' : '添加追番') : current?.Name
          "
          closable
        >
          <div v-if="drawer === 'edit'" class="form">
            <div class="steps">
              <strong :class="{ pink: !preview }">01　订阅与筛选</strong
              ><ChevronRight /><strong :class="{ pink: preview }"
                >02　预览与确认</strong
              >
            </div>
            <form v-show="!preview" class="form" @submit.prevent="inspect">
              <MikanPicker
                v-model:name="rule.Name"
                v-model:source="rule.Source"
                v-model:selecting="selectingSource"
                v-model:reading-date="readingDate"
                @suggest="suggest"
                :api="api"
                :editing="!!sel"
                :disabled="busy"
              />
              <div class="quarter-field">
                <div class="quarter-caption">
                  <span
                    >加入季度
                    <small v-if="readingDate">正在读取首播日期…</small>
                    <small v-else-if="premiere && !quarterEdited"
                      >按 {{ premiere }} 自动识别</small
                    >
                    <small
                      v-else-if="
                        !sel &&
                        !selectingSource &&
                        rule.Source &&
                        !quarterEdited
                      "
                      >未获取到首播日期，可手动选择</small
                    >
                  </span>
                  <button
                    v-if="quarterEdited && detectedQuarter"
                    type="button"
                    class="link"
                    @click="chooseQuarter(detectedQuarter, false)"
                  >
                    按首播日期
                  </button>
                  <button
                    v-if="!sel && rule.Quarter !== data.quarter"
                    class="link"
                    type="button"
                    @click="chooseQuarter(data.quarter)"
                  >
                    回到本季
                  </button>
                </div>
                <QuarterPicker
                  v-if="!sel"
                  :model-value="rule.Quarter"
                  @update:model-value="chooseQuarter($event)"
                  title="加入季度"
                  :current="data.quarter"
                  in-form
                />
                <span v-else>{{ label(rule.Quarter) }}</span>
              </div>
              <div class="pair">
                <label
                  >番剧类型
                  <select v-model="rule.Kind">
                    <option value="auto">自动识别</option>
                    <option
                      v-for="(name, type) in kindNames"
                      :key="type"
                      :value="type"
                    >
                      {{ name }}
                    </option>
                  </select>
                </label>
                <label v-if="rule.Kind === 'movie'"
                  >总集数<input value="1 部正片" disabled
                /></label>
                <label v-else
                  >总集数（0 表示不限）<input
                    type="number"
                    v-model.number="rule.Total"
                    @input="totalEdited = true"
                    @blur="rule.Total = rule.Total || 0"
                    min="0"
                    max="999"
                /></label>
              </div>
              <label v-if="!sel"
                >文件夹名<input
                  v-model.trim="rule.Folder"
                  :placeholder="defaultFolder || '默认使用番剧名称'"
              /></label>
              <div class="pair">
                <label
                  >分辨率<select v-model="rule.Quality">
                    <option value="">不限</option>
                    <option v-for="v in ['720p', '1080p', '2160p']">
                      {{ v }}
                    </option>
                  </select></label
                >
                <label
                  >字幕<select v-model="rule.Language">
                    <option value="">不限</option>
                    <option>简中</option>
                    <option>繁中</option>
                  </select></label
                >
              </div>
              <details>
                <summary>更多筛选与集数设置</summary>
                <div class="form">
                  <label v-if="rule.Kind !== 'movie'"
                    >起始集数（默认下载全部匹配的正片）
                    <input
                      type="number"
                      required
                      min="1"
                      max="1000"
                      v-model.number="rule.Start"
                    />
                  </label>
                  <label
                    >包含全部关键词<input
                      v-model="rule.Include"
                      placeholder="多个词以空格隔开"
                  /></label>
                  <label
                    >排除任意关键词<input
                      v-model="rule.Exclude"
                      placeholder="多个词以空格隔开"
                  /></label>
                  <label v-if="rule.Kind !== 'movie'"
                    >集数偏移<input
                      type="number"
                      v-model.number="rule.Offset"
                      min="-999"
                      max="999"
                  /></label>
                  <p v-if="rule.Kind !== 'movie'">
                    例如第 13 集对应本季第 1 集，填写 -12。
                  </p>
                </div>
              </details>
              <div v-if="error" class="warn">{{ error }}</div>
              <button
                class="primary"
                :disabled="busy || selectingSource || readingDate"
              >
                <Rss />{{ busy || readingDate ? "正在读取…" : "预览订阅" }}
              </button>
            </form>
            <template v-if="preview">
              <div v-if="previewInfo" class="series-head">
                <img
                  v-if="previewInfo.Cover"
                  class="thumb"
                  :src="previewInfo.Cover"
                  alt=""
                />
                <div>
                  <strong>{{ previewInfo.Title }}</strong>
                  <p>
                    蜜柑计划
                    {{
                      preview.kind !== "movie" && previewInfo.Weekday
                        ? " · 每" + previewInfo.Weekday + "更新"
                        : ""
                    }}
                    {{
                      preview.kind !== "movie" && previewInfo.Total
                        ? " · 全 " + previewInfo.Total + " 集"
                        : ""
                    }}
                  </p>
                </div>
              </div>
              <div>
                <strong
                  >{{ rule.Name }} ·
                  {{ rule.Kind === "auto" ? "自动识别为" : ""
                  }}{{ kindNames[preview.kind] }}</strong
                >
                <p>
                  {{
                    preview.kind === "movie"
                      ? "匹配 " +
                        (preview.groups[0]?.Versions.length || 0) +
                        " 个版本"
                      : "匹配 " + preview.groups.length + " 集"
                  }}
                  · {{ rule.Language || "字幕不限" }} ·
                  {{ rule.Quality || "分辨率不限" }}
                  <template v-if="preview.kind !== 'movie'">
                    · 从第 {{ preview.start }} 集开始</template
                  >
                </p>
                <p>加入季度 · {{ label(rule.Quarter) }}</p>
                <p>{{ current?.Folder || preview.path }}</p>
              </div>
              <div v-if="preview.mixed" class="warn">
                检测到多个番名或字幕组，只能保存为暂停。请改用单番单字幕组链接或调整筛选。
              </div>
              <div v-else-if="!preview.groups.length" class="warn">
                没有匹配的正片。请查看排除原因，或返回修改番剧类型和筛选条件。
              </div>
              <p v-else-if="preview.groups.some((g) => g.Versions.length > 1)">
                {{
                  preview.kind === "movie" ? "正片" : "每集"
                }}只下载一个版本，点击标题可切换。{{
                  rule.Language
                    ? "优先选择" + rule.Language + "，简繁版也可选。"
                    : ""
                }}
              </p>
              <div v-if="preview.groups.length" class="items preview-groups">
                <fieldset
                  v-for="group in preview.groups"
                  :key="group.Num"
                  class="episode-group"
                >
                  <legend>
                    {{
                      preview.kind === "movie"
                        ? "正片"
                        : "第 " + group.Num + " 集"
                    }}
                    <span v-if="recorded(group.Num)">已有记录</span>
                    <span v-else-if="group.Versions.length > 1"
                      >{{ group.Versions.length }} 个版本</span
                    >
                  </legend>
                  <label
                    class="check"
                    v-if="
                      group.Num < preview.start &&
                      !recorded(group.Num) &&
                      !preview.mixed
                    "
                  >
                    <input type="checkbox" :value="group.Num" v-model="back" />
                    补下本集
                  </label>
                  <label
                    class="item version-option"
                    v-for="v in group.Versions"
                    :key="v.Index"
                    :class="{
                      selectable:
                        group.Versions.length > 1 &&
                        !recorded(group.Num) &&
                        !preview.mixed,
                      chosen:
                        group.Selected === v.Index &&
                        group.Versions.length > 1 &&
                        !recorded(group.Num) &&
                        !preview.mixed,
                    }"
                  >
                    <input
                      v-if="
                        group.Versions.length > 1 &&
                        !recorded(group.Num) &&
                        !preview.mixed
                      "
                      type="radio"
                      :name="'episode-' + group.Num"
                      :value="v.Index"
                      v-model="group.Selected"
                    />
                    <span
                      ><b
                        class="recommend"
                        v-if="
                          preview.kind !== 'tv' &&
                          !preview.mixed &&
                          !recorded(group.Num) &&
                          group.Versions.length > 1 &&
                          v.Index === group.Recommended
                        "
                        >推荐</b
                      >{{ v.Title }}</span
                    >
                  </label>
                </fieldset>
              </div>
              <details v-if="preview.excluded.length">
                <summary>
                  已排除 {{ preview.excluded.length }} 条 · 查看原因
                </summary>
                <div class="items">
                  <div
                    class="item"
                    v-for="(it, index) in preview.excluded"
                    :key="index"
                  >
                    <div>
                      {{ it.Title }}<small>{{ it.Reason }}</small>
                    </div>
                  </div>
                </div>
              </details>
              <label class="check">
                <input
                  type="checkbox"
                  v-model="paused"
                  :disabled="preview.mixed"
                />保存为暂停
              </label>
              <label class="check" v-if="queued > 5 && !paused"
                ><input type="checkbox" v-model="confirmed" />确认将
                {{ queued }} 集加入队列</label
              >
              <div class="hint">
                保存后加入下载队列 {{ paused ? 0 : queued }}
                {{ preview.kind === "movie" ? "部" : "集"
                }}{{ !data.configured ? "，配置 qB 后才会提交" : "" }}
              </div>
              <div v-if="error" class="warn">{{ error }}</div>
              <div class="row">
                <button @click="preview = undefined">返回修改</button
                ><button
                  class="primary"
                  :disabled="
                    busy ||
                    (!paused &&
                      (!preview.groups.length || (queued > 5 && !confirmed)))
                  "
                  @click="save"
                >
                  保存订阅
                </button>
              </div>
            </template>
          </div>
          <template v-if="drawer === 'detail' && current">
            <div class="form">
              <div class="series-head">
                <div class="thumb hero-cover">
                  <Cover v-if="demo" :n="Number(current.ID.slice(-1))" />
                  <img
                    v-else-if="infoFor(current)?.Cover"
                    :src="infoFor(current)?.Cover"
                    :alt="current.Name + '封面'"
                  />
                  <span v-else>{{ current.Name.charAt(0) }}</span>
                </div>
                <div class="series-info">
                  <div class="row">
                    <span class="state" :class="status(current)">{{
                      statuses[status(current)]
                    }}</span>{{ label(current.Quarter) }}
                  </div>
                  <p>
                    {{
                      [
                        kindNames[current.ResolvedKind || "tv"],
                        current.ResolvedKind !== "movie" &&
                        infoFor(current)?.Weekday
                          ? "每" + infoFor(current)?.Weekday + "更新"
                          : "",
                        current.ResolvedKind !== "movie" && total(current)
                          ? "全 " + total(current) + " 集"
                          : "",
                        current.Quality,
                        current.Language,
                      ]
                        .filter(Boolean)
                        .join(" · ")
                    }}
                  </p>
                  <strong v-if="current.ResolvedKind === 'movie'"
                    >{{ done(current) ? "正片已下载" : "正片未下载" }} ·
                    {{ watched(current) ? "已看完" : "未看完" }}</strong
                  >
                  <strong v-else
                    >已下载 {{ done(current) }} 集 · 已看完
                    {{ watched(current) }} 集</strong
                  >
                  <p
                    v-if="
                      current.ResolvedKind !== 'movie' && current.LastPlayed
                    "
                  >
                    上次播放到第 {{ current.LastPlayed }} 集
                  </p>
                  <div class="row" v-if="!demo">
                    <button
                      class="primary"
                      v-if="resume(current)"
                      :disabled="busy"
                      @click="media(current, 'play', resume(current))"
                    >
                      <Play fill="currentColor" />{{ playText(current) }}
                    </button>
                    <button
                      v-if="!data.server"
                      @click="media(current, 'open-folder')"
                      :disabled="busy"
                      :title="current.Folder"
                    >
                      <FolderOpen />打开目录
                    </button>
                  </div>
                </div>
              </div>
              <div v-if="data.server && pendingText(current)" class="hint">
                {{ pendingText(current) }} · 请展开下方进度查看详情
              </div>
              <div v-if="error || current.Error" class="warn">
                {{ error || current.Error }}
              </div>
              <section
                v-if="
                  episodeNumbers.length &&
                  !demo &&
                  current.ResolvedKind !== 'movie'
                "
                class="watch-section"
              >
                <div class="watch-title">
                  <h3>{{ marking ? "标记看完" : "选集播放" }}</h3>
                  <button
                    class="link"
                    v-if="done(current)"
                    :aria-pressed="marking"
                    @click="marking = !marking"
                  >
                    {{ marking ? "完成标记" : "标记看完" }}
                  </button>
                </div>
                <p v-if="marking">点击集数标记看完，再点一次取消。</p>
                <div class="watch-grid">
                  <button
                    v-for="n in episodeNumbers"
                    :key="n"
                    :disabled="
                      busy ||
                      (marking
                        ? current.Episodes[n]?.Status !== 'done'
                        : !playable(current.Episodes[n]))
                    "
                    :class="{
                      seen: current.Episodes[n]?.Watched,
                      last: current.LastPlayed === n,
                      ready: playable(current.Episodes[n]),
                    }"
                    :title="episodeHint(current.Episodes[n])"
                    :aria-label="
                      '第 ' + n + ' 集，' + episodeHint(current.Episodes[n])
                    "
                    :aria-pressed="
                      marking ? !!current.Episodes[n]?.Watched : undefined
                    "
                    @click="media(current, marking ? 'watched' : 'play', n)"
                  >
                    {{ String(n).padStart(2, "0")
                    }}<Check v-if="current.Episodes[n]?.Watched" :size="13" />
                    <small v-if="current.Episodes[n]?.Status === 'downloading'"
                      >{{
                        Math.floor((current.Episodes[n]?.Progress || 0) * 100)
                      }}%</small
                    >
                  </button>
                </div>
                <p class="watch-caption" v-if="!marking">
                  {{
                    data.server
                      ? "点击集数在线播放"
                      : "点击集数用默认播放器打开"
                  }}
                  · ✓ 已看完 · 灰色暂不可播
                </p>
              </section>
              <button
                v-if="
                  current.ResolvedKind === 'movie' && !demo && done(current)
                "
                :disabled="busy"
                @click="media(current, 'watched', 1)"
              >
                {{ watched(current) ? "取消看完标记" : "标记正片已看完" }}
              </button>
              <div class="subscription-info">
                <h3>订阅管理</h3>
                <p>{{ current.Folder }}</p>
                <p>
                  <template v-if="current.ResolvedKind !== 'movie'"
                    >从第 {{ current.Start }} 集开始 · </template
                  >最近成功检查
                  {{ fmt(current.Success) }}
                </p>
              </div>
              <div class="row" v-if="!demo">
                <button @click="edit(current)">
                  <SlidersHorizontal />{{
                    current.State === "active" ? "编辑订阅" : "预览并恢复"
                  }}
                </button>
                <template v-if="current.State === 'active'"
                  ><button @click="check(sel)">检查</button
                  ><button @click="action(current, 'paused')">暂停</button
                  ><button @click="action(current, 'done')">
                    完结
                  </button></template
                >
                <button
                  v-if="!['archived', 'removed'].includes(current.State)"
                  @click="action(current, 'archived')"
                >
                  归档
                </button>
                <button
                  v-if="current.State !== 'removed'"
                  title="移除"
                  @click="action(current, 'removed')"
                >
                  <Trash2 />
                </button>
              </div>
              <div v-if="missing(current).length" class="warn">
                缺集或待选择 · {{ missing(current).join("、") }}
                <div v-if="!demo" class="row">
                  <button
                    v-for="n in missing(current).slice(0, 8)"
                    @click="action(current, 'skip', n)"
                  >
                    跳过第 {{ n }} 集
                  </button>
                </div>
              </div>
              <div class="detail-lists" :key="current.ID">
                <details>
                  <summary>
                    <template v-if="current.ResolvedKind === 'movie'"
                      >正片进度</template
                    ><template v-else
                      >分集进度
                      <small>{{ eps(current).length }} 集</small></template
                    >
                  </summary>
                  <p v-if="!eps(current).length">尚未加入下载队列</p>
                  <div class="item" v-for="ep in eps(current)" :key="ep.Num">
                    <button
                      v-if="!demo && playable(ep)"
                      :disabled="busy"
                      :aria-label="
                        current.ResolvedKind === 'movie'
                          ? '播放正片'
                          : '播放第 ' + ep.Num + ' 集'
                      "
                      @click="media(current, 'play', ep.Num)"
                    >
                      <Play :size="13" />{{
                        current.ResolvedKind === "movie"
                          ? "正片"
                          : String(ep.Num).padStart(2, "0")
                      }}
                    </button>
                    <b v-else>{{
                      current.ResolvedKind === "movie"
                        ? "正片"
                        : String(ep.Num).padStart(2, "0")
                    }}</b>
                    <div class="grow">
                      {{ ep.Title
                      }}<small>{{
                        ep.CloudError ||
                        ep.CleanupError ||
                        (ep.Cleanup === "done"
                          ? "已清理服务器源文件和 qB 任务"
                          : ep.Cleanup === "pending"
                            ? "等待清理服务器源文件"
                            : ep.Note || ep.Actual)
                      }}</small>
                    </div>
                    <small>{{
                      ep.Watched
                        ? "已看完"
                        : ep.Status === "done"
                          ? cloudText(ep) || "已下载"
                          : statuses[ep.Status]
                    }}</small><button
                      v-if="ep.Status === 'review'"
                      @click="action(current, 'retry', ep.Num)"
                    >
                      重试
                    </button>
                    <button
                      v-if="ep.Cloud === 'failed'"
                      @click="retryUpload(current.ID, ep.Num)"
                      :disabled="busy"
                    >
                      重试上传
                    </button>
                  </div>
                </details>
                <details v-if="!demo">
                  <summary>
                    最新 RSS 条目
                    <small>{{ current.Items?.length || 0 }} 条</small>
                  </summary>
                  <p v-if="!current.Items?.length">暂无 RSS 条目</p>
                  <div class="item" v-for="(it, j) in current.Items" :key="j">
                    <div class="grow">
                      {{ it.Title
                      }}<small>{{
                        it.Reason.startsWith("同集") && current.Episodes[it.Num]
                          ? current.Episodes[it.Num].Title === it.Title
                            ? "已选版本"
                            : "其他版本"
                          : it.Reason || "匹配正片"
                      }}</small>
                    </div>
                    <button
                      v-if="
                        current.State === 'active' &&
                        !current.Episodes[it.Num] &&
                        (!it.Reason || it.Reason.startsWith('同集'))
                      "
                      @click="action(current, 'queue', it.Num, j)"
                    >
                      选这集
                    </button>
                  </div>
                </details>
              </div>
            </div>
          </template>
        </n-drawer-content></n-drawer
      >
      <div v-if="toast" class="toast"><Check />{{ toast }}</div>
      <Teleport to="body">
        <dialog
          v-if="playing"
          class="web-player"
          :ref="showPlayer"
          @cancel.prevent="playing = undefined"
          @click.self="playing = undefined"
        >
          <section>
            <header>
              <strong>{{ playing.title }}</strong><button
                aria-label="关闭播放器"
                @click="playing = undefined"
              >
                <X />
              </button>
            </header>
            <video
              :src="playing.url"
              autoplay
              playsinline
              controls
              preload="metadata"
              @playing="onPlaying"
              @error="videoError = true"
            ></video>
            <p v-if="videoError" role="alert">
              视频加载失败，请检查网络和 OSS 文件，或重新登录。
            </p>
          </section>
        </dialog>
      </Teleport>
    </div>
  </n-config-provider>
</template>
