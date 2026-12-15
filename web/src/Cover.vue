<script setup lang="ts">
import { useId } from "vue";
defineProps<{ n: number }>();
const id = useId();
const colors = [
  ["#5f92bc", "#ffd0a0"],
  ["#15214e", "#b180bc"],
  ["#228abd", "#afeee9"],
  ["#4c477c", "#fb9663"],
  ["#5a869c", "#d1cfd1"],
];
</script>
<template>
  <svg class="scene" viewBox="0 0 92 118" width="46" height="59">
    <defs>
      <linearGradient :id="id" x2="0" y2="1">
        <stop :stop-color="colors[n][0]" />
        <stop offset="1" :stop-color="colors[n][1]" />
      </linearGradient>
    </defs>
    <path :fill="'url(#' + id + ')'" d="M0 0h92v118H0z" />
    <circle
      :cx="n % 2 ? 28 : 62"
      :cy="n % 2 ? 32 : 56"
      :r="n === 1 ? 12 : 21"
      fill="#fff1c9"
    />
    <g v-if="n === 0">
      <path d="M0 74l26-11 57 12 12-10v60H0z" fill="#594567" />
      <path
        d="M0 25q49 28 100 17M0 18q46 31 99 19M72 20v58"
        stroke="#3b3860"
        fill="none"
        stroke-width="2"
      />
      <path d="M0 67h78v33H0" fill="#ffdfab" />
      <path d="M0 90h78v6H0" fill="#ec5d52" />
      <rect
        v-for="i in 5"
        :x="15 * i - 14"
        y="71"
        width="12"
        height="15"
        fill="#383652"
      />
    </g>
    <g v-else-if="n === 2">
      <path d="M0 37l20-2 12-5 48 11-54-2-26 5z" fill="white" />
      <path d="M0 71h92v47H0z" fill="#32749b" />
      <path d="M0 77l79 4-66 3 31 4 49 4-65 6-35-4z" fill="#a2ece6" />
      <path d="M0 82l19 6 16 21 57-14v24H0z" fill="#275166" />
    </g>
    <g v-else-if="n === 4">
      <path d="M0 87l54-58 41 51v38H0z" fill="#fff9e8" />
      <path d="m0 83 46-43-12 28 24-10 37 29v34H0" fill="#627c94" />
      <path d="M0 75l41 18 51-28v60H0" fill="#263855" />
      <path d="M54 112v-25l6-11 7 12-1 24" fill="#9c4156" />
      <path d="M42 82q18-22 35-1z" fill="#ee795d" />
    </g>
    <g v-else>
      <circle
        v-for="i in 28"
        :cx="(i * 31) % 90"
        :cy="(i * 47) % 69"
        :r="i % 3 === 0 ? 1.4 : 0.65"
        fill="#fff"
      />
      <path d="M0 57L86 10 49 34z" fill="#ffefd3" />
      <path d="M0 88l23-9 36 9 33-19v49H0" fill="#211e48" />
      <path
        v-if="n === 1"
        d="M32 90v-9a20 20 0 0 1 40 0v9M60 64l20-19 4 5-17 21z"
        fill="#282645"
      />
      <path v-else d="M15 105V75l20-21 22 22v32" fill="#663348" />
      <rect
        v-for="i in 4"
        :x="i * 9 + 10"
        y="83"
        width="4"
        height="9"
        fill="#ffbb7f"
      />
    </g>
  </svg>
</template>
