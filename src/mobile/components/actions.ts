/** 底部操作菜单的一项。放在 .ts 里而不是 SFC 里，`<script setup>` 不允许 ES 导出。 */
export interface MAction {
  key: string
  label: string
  hint?: string
  danger?: boolean
  /** 置灰但仍可点：用来给「暂不开放」的功能留入口，点了弹说明而不是没反应 */
  disabled?: boolean
  /** 置灰项右侧的小标签，例如「暂不开放」 */
  badge?: string
}
