# bkms-cli app rainbow Reference

`bkms-cli app rainbow` 用于管理应用的七彩石入口（页面地址），与页面「业务配置 → 配置七彩石」一致。包含以下子命令：

- `view`：查看应用当前的七彩石页面地址。
- `set`：首次配置或修改应用的七彩石页面地址。
- `disable`：删除应用的七彩石入口，应用回到未配置状态。

七彩石入口是应用级别的配置，通过 `--app` 指定应用，不提供 `--env` 参数。

使用约束：

- 地址仅支持 `https`，不能带用户名或密码，长度不超过 2048 字符；不合法时本地报错、不发请求。
- URL 常含 `&`、`?` 等 shell 特殊字符，请用单引号或双引号把 URL 括起来，避免被 shell 截断成多条命令。
- 应用所在空间需已开启七彩石开关，否则命令失败（需联系平台管理员）。
- 需要应用的编辑权限，无权限时需申请成为开发者或联系空间管理员。
- 未配置时 `view` 返回的 `url` 为空；`disable` 对未配置的应用同样成功（幂等）。

## view

`view` 命令查看指定应用当前的七彩石页面地址。未配置时明确提示未配置。

### 返回字段

| 字段 | 说明 |
|------|------|
| `url` | 七彩石页面地址，未配置时为空 |
| `updater` | 最近修改人，未配置时为空 |
| `updatedAt` | 最近修改时间，未配置时为 null |

### 常用场景

```bash
# 查看应用的七彩石页面地址
bkms-cli app rainbow view --app my-app

# JSON 格式输出
bkms-cli app rainbow view --app my-app -o json

# YAML 格式输出
bkms-cli app rainbow view --app my-app -o yaml
```

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID 或名称 |

## set

`set` 命令首次配置或修改应用的七彩石页面地址。地址在本地校验，不合法时不发请求。

设置成功后输出：

```
✓ Rainbow tconf configured successfully
  URL: https://rainbow.example.com/app
```

### 常用场景

```bash
# 首次配置或修改应用的七彩石页面地址
# URL 含 & ? 等特殊字符，务必用引号括起来
bkms-cli app rainbow set --app my-app --url 'https://rainbow.example.com/app?group_id=123&group_name=abc'
```

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID 或名称 |
| `--url` | 是 | 七彩石页面地址，仅支持 https、不带用户名/密码、长度不超过 2048 |

## disable

`disable` 命令删除应用的七彩石入口，应用回到未配置状态。未配置时再执行同样成功（幂等）。

删除成功后输出：

```
✓ Rainbow tconf disabled successfully
```

### 常用场景

```bash
# 删除应用的七彩石入口
bkms-cli app rainbow disable --app my-app
```

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID 或名称 |
