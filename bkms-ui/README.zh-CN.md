1.注意:VSCode打开项目时，如果出现很多文件标红，可以只打开前端文件目录（bkms-govern\apps下的ui）

2.@blueking/table使用Setting表格设置注意事项，可参考应用管理-构建列表 '~/pages/application/detail/build.vue'
  2.1. 引入tippy样式
  /**
    import 'tippy.js/dist/tippy.css';
    import 'tippy.js/themes/light.css';
   */
  2.2.Table处show-settings设为true
  2.3.Table处settings配置checked,disabled用于字段设置;配置size用于高级设置,表格行高需搭配@setting-change事件使用
  2.4. style增加 .action-tab-wrapper { overflow-y: auto !important } 用于隐藏Tab滚动条（如果有需要的话）

3. yaml文件
   - 安装 VSCode 插件：[YAML (Red Hat)](https://marketplace.visualstudio.com/items?itemName=redhat.vscode-yaml)
   - 该插件可自动检测 YAML 文件中的重复 key、格式错误等问题

4. 页面 URL query 同步（use-url-query-sync.ts）
   - 页面状态与 URL query 双向同步（如 Tab 锚点），推荐优先使用该 hook，避免手写 route.query 读写
   - 特殊场景：
     - 数组模式：default 传 string[] 支持多值参数（如 envNames）
     - override 返回空串：该字段不参与 URL 同步，挂载时从 URL 移除
     - hook 卸载只清理本页声明字段，外部注入参数（如 envName）由消费页自行清理
     - 跨页保留 query：同菜单切换应用由 detail.vue 的 push 携带；跨菜单切换不沿用，走页面默认值

5. 回车事件的输入法守卫（use-ime-enter.ts）
   - bkui-vue 的 Input 在输入法组合中按 Enter 上屏时也会触发 @enter（组件内部先抛 enter 再判断组合态），原生 @keydown.enter 同理，表现为选词回车直接提交/搜索
   - 用法：把 handler 交给 `useImeEnterGuard`，模板绑它返回的版本，不要自己包
     - 固定 handler：`const handleSubmitEnter = useImeEnterGuard(handleSubmit)` + `@enter="handleSubmitEnter"`
     - 原生输入框：`const handleEnter = useImeEnterGuard(executeSearch)` + `@keydown.enter="handleEnter"`
     - 行内逐条参数（`$event` 只是组件抛出的值，事件对象在第二个实参）：`const handleRowEnter = useImeEnterGuard(saveRow)` + `@enter="(...args: unknown[]) => handleRowEnter(row, ...args)"`
   - 两条硬约束（都会静默出错）：
     - 模板事件值必须是**监听器**，不能是返回监听器的调用表达式。`@enter="xxx(handler)"` 会被编译成 `$event => (xxx(handler))`，每次事件只创建监听器并丢弃，handler 不执行也不报错
     - bkui-vue 的 Input 上不要写 `@keydown.enter` 修饰符：它把 keydown 也按组件事件重抛（值在前、事件在后），修饰符拿到值会抛 TypeError
   - 上游自 bkui-vue 3.x 起已修复（eventHandler 开头判 isComposing）；本项目锁 2.0.2-beta.97，升级前不要移除守卫
   - 上游自 bkui-vue 3.x 起已修复（eventHandler 开头判 isComposing）；本项目锁 2.0.2-beta.97，升级前不要移除守卫