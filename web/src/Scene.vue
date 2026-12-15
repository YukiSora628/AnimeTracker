<script setup lang="ts">
import { useId } from "vue";
const id = useId().replace(/:/g, "");
defineProps<{ tone?: number }>();
</script>
<template>
  <svg
    viewBox="0 0 520 280"
    class="scene"
    xmlns="http://www.w3.org/2000/svg"
    :style="{ filter: 'hue-rotate(' + (tone || 0) + 'deg)' }"
  >
    <defs>
      <linearGradient :id="id + 's'" x2="0" y2="1">
        <stop stop-color="#a5c6ec" />
        <stop offset=".56" stop-color="#ffe0d6" />
        <stop offset="1" stop-color="#ffc29a" />
      </linearGradient>
      <linearGradient :id="id + 'g'" x2="0.1" y2="1">
        <stop stop-color="#9499c3" />
        <stop offset="1" stop-color="#464978" />
      </linearGradient>
      <clipPath :id="id + 'c'">
        <path d="M30 251V157a230 145 0 0 1 460 0v94z" />
      </clipPath>
    </defs>
    <g :clip-path="'url(#' + id + 'c)'">
      <path :fill="'url(#' + id + 's)'" d="M0 0h520v252H0z" />
      <circle cx="301" cy="117" r="49" fill="#fff6da" />
      <g fill="#fff6ed" opacity=".86">
        <path
          d="M22 107q20-11 47-9 32-32 61-13 26-8 45 11 13-7 48 6l-64 3 35 3zM340 65l46-5q15-19 27-12 26-24 58 3l71 9zM230 46l36-3 9-5 28 5 34 3z"
        />
        <path d="M92 126h148l-50 5-102-1zM315 136l141-5v6z" />
      </g>
      <path
        fill="#c4afbf"
        d="M0 164l83-26 98 37 62-18 41 17 95-33 66 14 91-35v141H0"
      />
      <path
        fill="#9096b6"
        d="M0 143l89 24 15-8 89 17 76 19 171-49 93 37v70H0"
      />
      <g fill="#6e759c">
        <path
          v-for="n in 28"
          :key="n"
          :transform="
            'translate(' + n * 18 + ',' + (170 + ((n * 7) % 23)) + ')'
          "
          d="M0 40V0h6v-5h3v5h6v40"
        />
      </g>
      <path fill="#48496e" d="M0 216h520v41H0z" />
      <g stroke="#4c4b68" fill="none">
        <path
          d="M0 30Q164 114 375 73L530 49 M-5 46Q166 131 375 92L530 70 M0 71Q187 141 375 107L520 81"
          stroke-width="1.6"
        />
        <path d="M376 55v177M117 76v144" stroke-width="6" />
        <path
          d="M352 73h46m-43 19h40m-59 31h46M96 94h44m-49 19h40m-19 17h43"
          stroke-width="4"
        />
        <path d="m339 123 37 21m-259 4 36-18M0 134L530 118" />
      </g>
      <g transform="translate(54 160)">
        <path fill="#474768" d="M15 38H400V58H15z" />
        <g
          v-for="n in 3"
          :key="n"
          :transform="'translate(' + (n - 1) * 132 + ',0)'"
        >
          <rect x="18" y="-5" width="46" height="9" rx="3" fill="#747493" />
          <rect width="130" height="51" rx="6" fill="#fff3e4" />
          <path d="M0 34h130v9H0z" fill="#ef6d66" />
          <g fill="#49496e">
            <rect
              v-for="j in 6"
              :key="j"
              :x="j * 20 - 14"
              y="7"
              width="17"
              height="20"
              rx="2"
            />
          </g>
          <path d="M27 51V4h18v47M86 51V4h18v47" fill="none" stroke="#76728a" />
          <path d="M0 47h130v4H0z" fill="#747391" />
        </g>
        <path d="M378 3h10l4 25h-13z" fill="#4d4860" />
        <circle cx="387" cy="37" r="3" fill="#fff1a7" />
      </g>
      <path d="M0 220h520v5H0z" fill="#f5b9a1" />
      <path
        :fill="'url(#' + id + 'g)'"
        d="M0 192l24 9 27-3 17 18 54 12 68 4 35 14 92-4 110-23 60-28 50-7v96H0"
      />
      <g fill="#363955">
        <path
          d="m0 64 49-3 35 30 16 54 1 34 19 22 12 51H0zM520 36l-37 20-23 31 8 63-23 32-7 37-40 38h122z"
        />
        <circle
          v-for="n in 40"
          :key="n"
          :cx="n % 2 ? 45 + ((n * 7) % 46) : 480 - ((n * 11) % 42)"
          :cy="(n * 17) % 200"
          :r="(n % 5) + 8"
        />
      </g>
    </g>
    <g fill="#fb9caa">
      <circle
        v-for="n in 70"
        :key="n"
        :cx="n % 2 ? 27 + ((n * 7) % 110) : 485 - ((n * 11) % 85)"
        :cy="38 + ((n * 17) % 59)"
        :r="(n % 8) + 6"
      />
    </g>
    <g fill="#ffc0c7">
      <circle
        v-for="n in 60"
        :key="n"
        :cx="n % 2 ? 32 + ((n * 7) % 130) : 490 - ((n * 11) % 97)"
        :cy="32 + ((n * 17) % 42)"
        :r="(n % 9) + 4"
      />
    </g>
    <g fill="#ec768e">
      <ellipse
        v-for="n in 22"
        :key="n"
        :cx="70 + ((n * 73) % 392)"
        :cy="42 + ((n * 37) % 182)"
        rx="3.7"
        ry="1.8"
        :transform="
          'rotate(-24 ' +
          (70 + ((n * 73) % 392)) +
          ' ' +
          (42 + ((n * 37) % 182)) +
          ')'
        "
      />
    </g>
    <path
      d="M4 252h506"
      stroke="#393856"
      stroke-width="3"
      stroke-linecap="round"
    />
  </svg>
</template>
