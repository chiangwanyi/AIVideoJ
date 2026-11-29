/** 底部操作菜单的一项。放在 .ts 里而不是 SFC 里，`<script setup>` 不允许 ES 导出。 */
export interface MAction {
  key: string
  label: string
  hint?: string
  danger?: boolean
}
