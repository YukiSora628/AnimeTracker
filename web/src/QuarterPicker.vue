<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { ChevronLeft, ChevronRight } from "lucide-vue-next";
const value = defineModel<string>({ required: true });
const props = defineProps<{
  title: string;
  current: string;
  inForm?: boolean;
}>();
const months = ["01", "04", "07", "10"];
const year = computed(() => value.value.slice(0, 4));
const draft = ref(year.value);
const valid = computed(() => /^[1-9]\d{3}$/.test(draft.value));
watch(year, (y) => (draft.value = y));
function changeYear(text: string) {
  draft.value = text;
  if (valid.value) value.value = text + value.value.slice(4);
}
function step(delta: number) {
  const next = Number(year.value) + delta;
  if (next >= 1000 && next <= 9999) changeYear(String(next));
}
function leave() {
  if (!props.inForm && !valid.value) draft.value = year.value;
}
function choose(month: string) {
  if (valid.value) value.value = draft.value + "-" + month;
}
</script>
<template>
  <div class="period" role="group" :aria-label="title">
    <div class="year-step">
      <button
        type="button"
        title="上一年"
        aria-label="上一年"
        :disabled="year === '1000'"
        @click="step(-1)"
      >
        <ChevronLeft />
      </button>
      <input
        type="text"
        inputmode="numeric"
        pattern="[1-9][0-9]{3}"
        maxlength="4"
        title="输入四位年份"
        required
        :value="draft"
        :aria-label="title + '年份'"
        :aria-invalid="!valid"
        @input="changeYear(($event.target as HTMLInputElement).value)"
        @focus="($event.target as HTMLInputElement).select()"
        @keydown.up.prevent="step(1)"
        @keydown.down.prevent="step(-1)"
        @keydown.enter.prevent="($event.target as HTMLInputElement).blur()"
        @blur="leave"
      />
      <span>年</span>
      <button
        type="button"
        title="下一年"
        aria-label="下一年"
        :disabled="year === '9999'"
        @click="step(1)"
      >
        <ChevronRight />
      </button>
    </div>
    <div class="seasons">
      <button
        v-for="month in months"
        :key="month"
        type="button"
        :aria-pressed="value.slice(-2) === month"
        :disabled="!valid"
        :aria-current="year + '-' + month === current ? 'date' : undefined"
        @click="choose(month)"
      >
        {{ Number(month) }} 月番
      </button>
    </div>
    <span v-if="!valid && inForm" role="alert" class="year-error"
      >请输入四位年份</span
    >
  </div>
</template>
<style scoped>
.period {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  min-width: 0;
}
.year-step,
.seasons {
  display: flex;
  align-items: center;
  border-radius: 9px;
  min-height: 41px;
}
.year-step {
  border: 1px solid #dfe2ea;
  background: white;
  overflow: hidden;
  padding: 2px;
  gap: 1px;
}
.period button {
  font-size: 13px;
  border: 0;
  background: none;
  border-radius: 6px;
  height: 33px;
  padding: 0 12px;
}
.year-step button {
  padding: 0 6px;
  color: #646d7f;
}
.year-step button:hover {
  color: var(--pink);
  background: var(--blush);
}
.year-step span {
  font-size: 13px;
  margin-right: 5px;
}
.year-step input[type="text"] {
  width: 49px;
  padding: 3px 1px;
  text-align: center;
  border: 0;
  border-radius: 5px;
  font-size: 16px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}
.year-step input:focus {
  outline: 1px solid var(--pink);
  outline-offset: 0;
}
.year-step:has(input:invalid) {
  border-color: var(--pink);
}
.year-error {
  color: var(--pink);
  font-size: 12px;
  flex-basis: 100%;
}
.seasons {
  background: #f4f5f9;
  flex: 1;
  padding: 4px;
  gap: 2px;
}
.seasons button {
  flex: 1;
  color: #606779;
}
.seasons button:hover {
  background: #fff9fa;
  color: var(--pink);
}
.seasons button[aria-pressed="true"] {
  color: #ce3d54;
  background: #fff;
  font-weight: 650;
  box-shadow: 0 1px 4px #20243218;
}
@media (max-width: 1050px) {
  .seasons button {
    padding-inline: 9px;
  }
}
@media (max-width: 650px) {
  .period {
    width: 100%;
  }
  .seasons {
    flex-basis: 100%;
  }
  .year-step {
    flex: 1;
    justify-content: space-between;
  }
  .year-step button {
    padding: 0 15px;
  }
  .year-step input[type="text"] {
    margin-left: auto;
  }
  .year-step span {
    margin-right: auto;
  }
}
</style>
