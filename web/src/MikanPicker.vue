<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Search, ChevronRight, Check, X } from "lucide-vue-next";

type Series = { ID: number; Title: string };
type Group = { Name: string; Updated: string; Source: string };
type GroupResult = {
  Total: number;
  Premiere: string;
  Quarter: string;
  Groups: Group[];
};
const emit = defineEmits<{
  suggest: [total: number, quarter: string, premiere: string];
}>();
const props = defineProps<{
  api: <T>(op: string, body: object) => Promise<T>;
  editing: boolean;
  disabled: boolean;
}>();
const name = defineModel<string>("name", { required: true });
const source = defineModel<string>("source", { required: true });
const selecting = defineModel<boolean>("selecting", { required: true });
const readingDate = defineModel<boolean>("readingDate", { required: true });
const matches = ref<Series[]>([]);
const series = ref<Series>();
const details = ref<GroupResult>();
const groups = computed(() => details.value?.Groups ?? []);
const chosen = ref<Group & { info: GroupResult }>();
const pasted = ref<GroupResult>();
// Reuse search metadata for a chosen group. For a pasted RSS URL the backend
// validates the source and sends only its public series ID to Mikan.
watch([source, chosen, selecting], ([url, group, browsing], _, onCleanup) => {
  pasted.value = undefined;
  readingDate.value = false;
  if (
    props.editing ||
    browsing ||
    group?.Source === url ||
    !/[?&]bangumiid=\d+(&|$)/i.test(url)
  )
    return;
  readingDate.value = true;
  let cancelled = false;
  const timer = window.setTimeout(async () => {
    try {
      const info = await props.api<GroupResult>("mikan-groups", {
        Source: url,
      });
      if (!cancelled) pasted.value = info;
    } catch {
      // Missing metadata must never prevent previewing a working feed.
    } finally {
      if (!cancelled) readingDate.value = false;
    }
  }, 300);
  onCleanup(() => {
    cancelled = true;
    window.clearTimeout(timer);
  });
});
// While browsing, suggest the highlighted series. Cancel restores the chosen feed.
watch(
  () =>
    selecting.value ? details.value : (chosen.value?.info ?? pasted.value),
  (info) =>
    emit(
      "suggest",
      info?.Total ?? 0,
      info?.Quarter ?? "",
      info?.Premiere ?? "",
    ),
);
const filter = ref("");
const notice = ref("");
const loading = ref("");
const groupList = computed(() =>
  groups.value.filter((g) =>
    g.Name.toLowerCase().includes(filter.value.trim().toLowerCase()),
  ),
);
let generation = 0;
function close() {
  generation++;
  selecting.value = false;
  loading.value = "";
  notice.value = "";
  filter.value = "";
}
function reset() {
  close();
  details.value = undefined;
  matches.value = [];
  series.value = undefined;
}
function message(err: unknown) {
  return err instanceof Error ? err.message : "读取失败，请稍后重试";
}
async function search() {
  const query = name.value.trim();
  if (loading.value || props.disabled) return;
  if (chosen.value?.Source === source.value) {
    source.value = "";
    chosen.value = undefined;
  }
  reset();
  if (!query) {
    notice.value = "请先输入番剧名称";
    return;
  }
  selecting.value = true;
  const id = generation;
  loading.value = "正在搜索蜜柑…";
  try {
    const results = await props.api<Series[]>("mikan-search", { Name: query });
    if (id !== generation) return;
    matches.value = results;
    if (!results.length)
      notice.value = "未找到对应番剧，试试缩短番名或换用其他译名。";
    if (results.length === 1) await showGroups(results[0]!);
  } catch (err) {
    if (id === generation) notice.value = message(err);
  } finally {
    if (id === generation) loading.value = "";
  }
}
async function showGroups(item: Series) {
  const id = ++generation;
  series.value = item;
  details.value = undefined;
  filter.value = "";
  notice.value = "";
  loading.value = "正在读取字幕组…";
  try {
    const results = await props.api<GroupResult>("mikan-groups", {
      BangumiID: item.ID,
    });
    if (id !== generation) return;
    details.value = results;
    if (!results.Groups.length) notice.value = "这部番暂时没有可选的字幕组。";
  } catch (err) {
    if (id === generation) notice.value = message(err);
  } finally {
    if (id === generation) loading.value = "";
  }
}
function back() {
  ++generation;
  series.value = undefined;
  details.value = undefined;
  loading.value = "";
  notice.value = "";
}
function selectGroup(group: Group) {
  if (!series.value || !details.value) return;
  if (!props.editing) name.value = series.value.Title;
  source.value = group.Source;
  chosen.value = { ...group, info: details.value };
  close();
}
function onNameInput() {
  if (selecting.value || notice.value) reset();
}
function enter(event: KeyboardEvent) {
  if (event.isComposing) return;
  event.preventDefault();
  void search();
}
</script>

<template>
  <div class="mikan-picker">
    <div class="search-name">
      <label
        >番剧名称
        <input
          required
          v-model.trim="name"
          placeholder="输入番名，按回车搜索"
          @keydown.enter="enter"
          @input="onNameInput"
          :disabled="disabled"
        />
      </label>
      <button
        type="button"
        class="find"
        :disabled="disabled || !!loading"
        @click="search"
      >
        <Search :size="16" />搜蜜柑
      </button>
    </div>
    <section v-if="selecting" class="results" aria-label="蜜柑搜索结果">
      <div class="results-head">
        <strong
          >{{ series?.Title || "选择番剧"
          }}{{ details?.Total ? " · 全 " + details.Total + " 集" : "" }}</strong
        >
        <button
          v-if="series && matches.length > 1"
          class="link"
          type="button"
          @click="back"
        >
          重选番剧
        </button>
        <button
          class="link dismiss"
          type="button"
          aria-label="关闭搜索"
          @click="close"
        >
          <X :size="17" />
        </button>
      </div>
      <p v-if="loading || notice" role="status">{{ loading || notice }}</p>
      <div v-else-if="!series" class="options">
        <button
          type="button"
          v-for="item in matches"
          :key="item.ID"
          @click="showGroups(item)"
        >
          <span>{{ item.Title }}</span><small>#{{ item.ID }}</small
          ><ChevronRight :size="15" />
        </button>
      </div>
      <template v-else>
        <input
          v-if="groups.length > 8"
          v-model="filter"
          aria-label="筛选字幕组"
          placeholder="筛选字幕组"
          @keydown.enter.prevent
        />
        <div class="list-head">
          <span>选择字幕组 · {{ groupList.length }} 个</span
          ><span>最近更新</span>
        </div>
        <div class="options">
          <button
            type="button"
            v-for="g in groupList"
            :key="g.Source"
            :title="g.Source"
            :class="{ active: g.Source === source }"
            @click="selectGroup(g)"
          >
            <span>{{ g.Name }}</span><small>{{ g.Updated || "—" }}</small>
            <Check v-if="g.Source === source" :size="15" /><ChevronRight
              v-else
              :size="15"
            />
          </button>
          <p v-if="!groupList.length">没有匹配的字幕组</p>
        </div>
      </template>
    </section>
    <p v-else-if="notice" role="status">{{ notice }}</p>
    <div
      v-else-if="chosen && chosen.Source === source && series && groups.length"
      class="chosen-group"
    >
      <Check :size="16" /><span>{{ series.Title }} · {{ chosen.Name }}</span>
      <button
        type="button"
        class="link"
        :disabled="disabled"
        @click="selecting = true"
      >
        更换字幕组
      </button>
    </div>
    <label
      >单番 RSS 地址
      <input
        :required="!editing"
        v-model.trim="source"
        type="url"
        :disabled="disabled"
        @input="
          reset();
          chosen = undefined;
        "
        :placeholder="
          editing ? '留空沿用原订阅地址' : '选择字幕组后自动填入，也可手动粘贴'
        "
      />
    </label>
  </div>
</template>
<style scoped>
.mikan-picker {
  display: grid;
  gap: 12px;
  min-width: 0;
}
.search-name,
.results-head,
.options button,
.chosen-group,
.list-head {
  display: flex;
  align-items: center;
  gap: 9px;
}
.search-name {
  align-items: flex-end;
}
.search-name label,
.results-head strong,
.options span,
.chosen-group span {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
  white-space: normal;
  text-align: left;
}
.find {
  padding: 9px 13px;
  color: var(--pink);
  background: var(--blush);
  border-color: transparent;
  gap: 6px;
}
.results {
  border: 1px solid var(--line);
  border-radius: 10px;
  overflow: hidden;
}
.results-head {
  padding: 9px 12px;
  background: var(--side);
}
.results .dismiss {
  padding: 4px;
  color: var(--muted);
}
.mikan-picker .results input[aria-label] {
  width: calc(100% - 24px);
  margin: 10px 12px 0;
  padding: 6px 10px;
  font-size: 13px;
}
.list-head {
  justify-content: space-between;
  font-size: 12px;
  color: var(--muted);
  padding: 10px 36px 6px 12px;
}
.options {
  max-height: 246px;
  overflow: auto;
  overscroll-behavior: contain;
}
.options button {
  border: 0;
  border-radius: 0;
  border-top: 1px solid var(--line);
  padding: 10px 12px;
  width: 100%;
  font-size: 13px;
}
.options button:hover,
.options button.active {
  background: var(--blush);
  color: var(--pink);
}
.options small,
.options svg {
  color: var(--muted);
  flex: none;
}
.options small {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.results p {
  padding: 14px 12px;
  color: var(--muted);
}
.chosen-group {
  font-size: 13px;
  color: var(--ink);
}
.chosen-group svg {
  color: #168763;
  flex: none;
}
</style>
