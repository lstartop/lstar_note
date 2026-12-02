<script setup lang="ts">
import ConfirmDialog from './ConfirmDialog.vue'
import { answerSharedAccess, grantPromptOpen } from '@/stores/notesFolder'
</script>

<template>
  <ConfirmDialog
    :open="grantPromptOpen"
    title="需要「所有文件访问」权限"
    message="Android 11 起，App 只能写自己的目录。笔记固定保存在 Documents/lstarnote（文件管理器、数据线和同步工具都能直接访问），需要先在系统设置里为本应用打开「所有文件访问权限」，返回后会自动继续。不开启这个权限就无法创建笔记目录。"
    confirm-text="去开启"
    cancel-text="稍后再说"
    show-cancel
    @update:open="(v: boolean) => { if (!v) answerSharedAccess(false) }"
    @confirm="answerSharedAccess(true)"
  />
</template>
