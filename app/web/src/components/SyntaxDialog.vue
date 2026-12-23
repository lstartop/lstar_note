<script setup lang="ts">
/**
 * Offline Markdown cheat sheet. The whole reference ships with the app, so the
 * settings entry never opens a browser (the machine may be offline).
 */
import { computed, ref, watch } from 'vue'
import { Copy, X } from 'lucide-vue-next'
import { toast } from '@/stores/ui'
import { copyText } from '@/utils/clipboard'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ (e: 'update:open', value: boolean): void }>()

interface Item {
  syntax: string
  desc: string
  multiline?: boolean
}

interface Group {
  title: string
  items: Item[]
}

const groups: Group[] = [
  {
    title: '标题与段落',
    items: [
      { syntax: '# 一级标题\n## 二级标题\n### 三级标题', desc: '支持 1–6 级，工具栏的「标题」按钮会自动补全井号', multiline: true },
      { syntax: '段落之间空一行', desc: '单个换行不会分段，空行才产生新段落' },
      { syntax: '---', desc: '分割线' },
      { syntax: '> 引用内容', desc: '引用块，可嵌套使用 >>' }
    ]
  },
  {
    title: '文字样式',
    items: [
      { syntax: '**加粗**', desc: '加粗，快捷键 Ctrl + B' },
      { syntax: '*斜体*', desc: '斜体，快捷键 Ctrl + I' },
      { syntax: '~~删除线~~', desc: '删除线' },
      { syntax: '==高亮==', desc: '亮黄色高亮，工具栏的荧光笔按钮会自动包裹选区' },
      { syntax: '~下标~', desc: '下标，例如 H~2~O' },
      { syntax: '^上标^', desc: '上标，例如 x^2^' },
      { syntax: '`行内代码`', desc: '反引号包裹，适合命令、变量名' }
    ]
  },
  {
    title: '列表与任务',
    items: [
      { syntax: '- 无序列表\n- 第二项\n  - 缩进两个空格得到子项', desc: '无序列表', multiline: true },
      { syntax: '1. 有序列表\n2. 第二项', desc: '有序列表', multiline: true },
      { syntax: '- [ ] 待办事项\n- [x] 已完成事项', desc: '任务列表，预览区可勾选显示', multiline: true }
    ]
  },
  {
    title: '链接、图片与表格',
    items: [
      { syntax: '[链接文字](https://example.com)', desc: '外部链接，预览时点击会在浏览器打开' },
      { syntax: '![图片说明](../../assets/demo.png)', desc: '相对路径引用工作区内的图片' },
      {
        syntax: '| 列 1 | 列 2 |\n| --- | --- |\n| 内容 | 内容 |',
        desc: '表格，第二行决定对齐方式（:--- 左对齐、---: 右对齐、:---: 居中）',
        multiline: true
      }
    ]
  },
  {
    title: '代码块',
    items: [
      {
        syntax: '```go\nfunc main() {\n    fmt.Println("hello")\n}\n```',
        desc: '在开头的三个反引号后写语言名，即按该语言高亮；本应用内置 highlight.js 全量语言，离线可用',
        multiline: true
      },
      { syntax: '```js / ts / go / python / java / rust / sql / bash / json / yaml …', desc: '常用语言标识，写错时按纯文本显示' }
    ]
  },
  {
    title: '公式与图表',
    items: [
      { syntax: '$E = mc^2$', desc: '行内 KaTeX 公式，离线渲染' },
      { syntax: '$$\n\\int_0^1 x^2 dx\n$$', desc: '块级公式，独占一行并居中', multiline: true },
      {
        syntax: '```mermaid\ngraph TD\n  A[开始] --> B{判断}\n  B -->|是| C[结束]\n```',
        desc: 'Mermaid 流程图，还支持时序图 sequenceDiagram、甘特图 gantt 等',
        multiline: true
      }
    ]
  },
  {
    title: '图片上传规则',
    items: [
      { syntax: '拖拽或粘贴图片到编辑区', desc: '自动保存到 assets/ 下，目录结构与文章所在目录一致' },
      { syntax: '1699999999999-a1b2c3.png', desc: '文件名 = 文章 ID（13 位时间戳）+ 6 位随机串，改标题也不会失联' },
      { syntax: 'png / jpg / jpeg / gif / webp / svg', desc: '支持的格式，单张上限 10 MB' }
    ]
  }
]

const keyword = ref('')

watch(
  () => props.open,
  (open) => {
    if (open) keyword.value = ''
  }
)

const filtered = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return groups
  return groups
    .map((group) => ({
      title: group.title,
      items: group.items.filter(
        (item) => item.syntax.toLowerCase().includes(q) || item.desc.toLowerCase().includes(q)
      )
    }))
    .filter((group) => group.items.length > 0)
})

async function copySyntax(text: string) {
  const ok = await copyText(text)
  toast(ok ? 'positive' : 'negative', ok ? '已复制语法' : '复制失败')
}
</script>

<template>
  <q-dialog
    :model-value="open"
    @update:model-value="(v: boolean) => emit('update:open', v)"
  >
    <q-card class="dialog-card syntax-card">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="emit('update:open', false)">
        <X :size="16" />
      </button>
      <q-card-section class="syntax-head">
        <div>
          <div class="dialog-title">Markdown 语法手册</div>
          <div class="empty-text" style="font-size: 12px; margin-top: 4px">
            内置离线文档 · 点击任意语法即可复制
          </div>
        </div>
      </q-card-section>

      <q-card-section class="q-pt-none" style="padding-bottom: 0">
        <q-input v-model="keyword" outlined dense clearable placeholder="搜索语法，例如 表格 / mermaid / 高亮" />
      </q-card-section>

      <div class="syntax-body">
        <section v-for="group in filtered" :key="group.title" class="syntax-group">
          <div class="syntax-group__title">{{ group.title }}</div>
          <div v-for="item in group.items" :key="item.syntax" class="syntax-row">
            <button
              class="syntax-code"
              :class="{ 'syntax-code--block': item.multiline }"
              type="button"
              title="点击复制"
              @click="copySyntax(item.syntax)"
            >
              <pre>{{ item.syntax }}</pre>
              <Copy :size="12" class="syntax-copy" />
            </button>
            <div class="syntax-desc">{{ item.desc }}</div>
          </div>
        </section>
        <div v-if="!filtered.length" class="empty-text" style="padding: 22px">没有匹配的语法</div>
      </div>
    </q-card>
  </q-dialog>
</template>

<style scoped>
.syntax-card {
  width: 820px;
  max-width: 94vw;
  display: flex;
  flex-direction: column;
  max-height: 82vh;
}
/* Keep the header rows at their natural height, otherwise flex shrinks them and
   the scrolling body paints over the search box. */
.syntax-card > .q-card__section {
  flex: 0 0 auto;
}
.syntax-head {
  padding: 14px 18px 6px;
}
.syntax-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px 18px 18px;
}
.syntax-group {
  margin-bottom: 18px;
}
.syntax-group__title {
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.6px;
  text-transform: uppercase;
  color: var(--muted);
  padding-bottom: 6px;
  margin-bottom: 6px;
  border-bottom: 1px solid var(--border);
}
.syntax-row {
  display: grid;
  grid-template-columns: minmax(0, 300px) minmax(0, 1fr);
  gap: 14px;
  align-items: start;
  padding: 7px 0;
}
.syntax-code {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  padding: 6px 8px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-2);
  color: var(--text);
  font-family: var(--mono-font);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}
.syntax-code:hover {
  border-color: var(--primary);
  background: var(--surface);
}
.syntax-code pre {
  margin: 0;
  flex: 1;
  min-width: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: inherit;
  line-height: 1.5;
}
.syntax-copy {
  flex: none;
  opacity: 0;
  color: var(--muted);
}
.syntax-code:hover .syntax-copy {
  opacity: 1;
}
.syntax-desc {
  font-size: 12.5px;
  line-height: 1.7;
  color: var(--muted);
  padding-top: 3px;
}
@media (max-width: 767px) {
  .syntax-row {
    grid-template-columns: 1fr;
    gap: 4px;
  }
}
</style>
