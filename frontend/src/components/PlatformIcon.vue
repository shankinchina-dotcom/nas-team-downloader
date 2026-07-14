<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  name: string
  size?: number | string
}>()

// 简化单色 logo 轮廓（官方 logo 抽象），fill=currentColor 继承父级品牌色。
const paths: Record<string, string> = {
  // 小红书：圆角书形 + 内嵌「小」字笔画
  xhs: 'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zm3 5v8h2.2v-2.6h3.6V16H16V8h-2.2v2.6H10.2V8z',
  // 抖音：音符「d」形态
  douyin: 'M16 3c.4 2.3 1.8 3.9 4 4.2V11c-1.5 0-2.9-.5-4-1.3V15a5 5 0 1 1-5-5c.3 0 .7 0 1 .1v3a2 2 0 1 0 1 1.7V3z',
  // 微信：双气泡对话
  wechat: 'M9 4C5.1 4 2 6.6 2 9.8c0 1.8 1 3.4 2.6 4.4L4 16l2.4-1.2c.8.2 1.6.3 2.6.3.2 0 .4 0 .6-.1-.2-.6-.3-1.2-.3-1.8 0-3.1 2.9-5.6 6.4-5.6.2 0 .5 0 .7.1C15.7 5.7 12.7 4 9 4zm-2.4 3.4a1 1 0 1 1 0 2 1 1 0 0 1 0-2zm4.8 0a1 1 0 1 1 0 2 1 1 0 0 1 0-2zm7.4 2.7c-3.1 0-5.6 2.3-5.6 5.2 0 2.9 2.5 5.2 5.6 5.2 1 0 2-.3 2.8-.7L22 21l-.6-1.7c1.2-.8 2-2.1 2-3.6 0-2.9-2.5-5.2-5.6-5.2zm-1.9 3.1a.9.9 0 1 1 0 1.8.9.9 0 0 1 0-1.8zm3.8 0a.9.9 0 1 1 0 1.8.9.9 0 0 1 0-1.8z',
  // B站：电视机 + 双耳天线 + 双眼
  bilibili: 'M7 3l2 2h6l2-2 2 1-1 2h1a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3v-8a3 3 0 0 1 3-3h1L5 4zm-1 7v6h2v-6zm12 0v6h2v-6z'
}

const d = computed(() => paths[props.name] || '')
const dim = computed(() => (props.size == null ? '16px' : typeof props.size === 'number' ? `${props.size}px` : props.size))
</script>

<template>
  <svg
    class="platform-icon"
    :width="dim"
    :height="dim"
    viewBox="0 0 24 24"
    fill="currentColor"
    aria-hidden="true"
  ><path :d="d" /></svg>
</template>

<style scoped>
.platform-icon {
  display: inline-block;
  vertical-align: -2px;
  flex: none;
}
</style>
