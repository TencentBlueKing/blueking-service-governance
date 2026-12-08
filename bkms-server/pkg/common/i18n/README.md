# i18n 使用指南

## 背景

`i18n` 以 gettext 的方式提供面向用户文案的国际化：源码中的英文原文就是翻译的 key（msgid），译文放在 `locales/<lang>.po`。
错误文案由 `bkerrs` 在出口统一翻译，规则见 [`pkg/common/bkerrs/README.md`](../bkerrs/README.md)；本文说明通用规则与非错误文案。

## 语言协商

- 中间件按 `blueking_language` cookie → `Accept-Language` → 英文 的顺序协商语言，结果放入请求的 `context`。
  浏览器总会携带语言信息；CLI、脚本等调用方通常不带，默认英文保持与引入 i18n 前一致，也避免非 UTF-8 终端乱码
- 业务代码只需传递 `ctx`，不要自行解析语言

## 文案资源

- 源码中的文案即英文（源语言），只有中文需要翻译文件 `locales/zh-cn.po`，启动时内嵌加载
- 原文是 printf 格式串，参数沿用原文中的动词；译文需要调整参数顺序时使用 `%[n]s`：

```po
#: pkg/core/env/apierrs/apierrs.go
msgid "cluster %s namespace %s is already bound to environment %q in workspace %s"
msgstr "集群 %[1]s 的命名空间 %[2]s 已被工作空间 %[4]s 下的环境 %[3]q 绑定"
```

以下情况会直接启动失败：

- 同一个 msgid 重复
- 译文与原文的参数不一致（参数序号与动词须一一对应；同一参数被重复引用时动词也须相同）

msgstr 为空或标记为 `fuzzy` 的条目视为未翻译，运行时回退到原文。修改原文等于换了 key，原有译文随之失效，需要重新翻译。
出现在 `.po` 中的 msgid（无论是否已翻译）即面向用户的文案，英文下直接返回原文，补充中文译文不会改变英文响应。

## 维护流程

1. 在代码中写英文原文；会展示给用户的原文用 `i18n.Msg("...")` 显式标记
2. 运行 `make i18n`：扫描代码中被标记的原文，把 `.po` 中缺少的追加为待翻译条目（msgstr 留空），并列出已不再使用的条目
3. 填写 msgstr，删除不再使用的条目

`make i18n` 只提取显式标记的原文，未标记的文案视为面向开发者，不提取、也不翻译：

| 位置 | 原文 |
| - | - |
| `i18n.Msg("...")` | 被标记的字符串字面量 |
| `i18n.T` / `Translate` | `format` / `msgid` 的字符串字面量 |
| `store.Meta` 的 `NotFound` / `Duplicate` | 对应哨兵错误 `errors.New` 的文本 |

### 标记错误文案

错误出口翻译最外层 `bkerrs.Error` 的原文，因此只需标记会成为最外层的文案，通常是 handler 传给 `bkerrs.AbortWithErr` 的规则与直接返回的错误：

```go
bkerrs.WhenIs(model.ErrUnknownSwitch, bkerrs.ErrCodeInvalidArgument, i18n.Msg("unknown cfg switch key"))
bkerrs.Wrapf(err, bkerrs.ErrCodeInvalidRequest, i18n.Msg("environment has %d deployed apps, cannot delete"), n)

// 会被外层再次包装、或错误码为内部错误的文案不展示给用户，不需要标记
bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "create default env")
```

- `i18n.Msg` 是 `string` 的类型别名，`i18n.Msg("...")` 仍是字符串常量，`go vet` 照常检查格式串与参数
- 未标记的原文没有译文，中文下返回"错误码的默认文案：完整的错误信息"，完整错误信息放入详情（见 [`bkerrs` 错误出口](../bkerrs/README.md#错误出口)）
- 本包的 `usage_test.go` 检查 `.po` 中每条已翻译的原文都仍被代码引用，且代码中标记的每条原文都已有中文译文

## 谁来翻译

先按文案归属决定：

- **跟着界面交互走的文案**（如「卸载成功」这类操作结果提示、按钮、表单提示）：由前端 i18n 负责，后端不返回、也不翻译
- **跟着后端数据走的文案**（如随代码发布的内置插件描述）：由后端翻译，避免前端跟着后端的定义同步维护一份
- **用户输入的内容**：不翻译。即使初始值由系统写入，只要用户可以修改（如环境展示名），也按用户输入处理；例外是系统预置、名称未被修改的内置策略（如应用默认告警策略），仅在展示层按请求语言翻译，同步到远端系统的内容（如蓝鲸监控中的策略名与通知标题）仍保持存储值不翻译
- **不随代码发布的数据**（如部署时自行配置的内容）：无法保证有翻译，不走 i18n，直接展示原文

## 后端翻译非错误文案

成功响应不经过统一出口，翻译只在组装返回数据的地方做（handler / serializer，或直接生成用户可见内容的 service），model 与 store 不依赖 i18n。

- `i18n.T(ctx, format, args...)`：翻译并格式化，没有译文时使用原文
- `i18n.Translate(ctx, msgid)`：需要按是否有译文走不同分支时使用，没有译文时返回 `false`
