# 平台基础镜像 Tag 排序索引

新增全局集合 `runtime_image_tag_orders`（`TenantScoped: false`），存放平台基础镜像下各 Tag 的展示顺序数组，与 `runtime_images` 保持同一全局口径（平台管理员或维护命令写入，各租户只读共享）。

- `imageID_1`（unique）
  支撑按基础镜像 ID（`runtime_images._id`）唯一查询、幂等 upsert 与覆盖更新，保证每个基础镜像记录最多只有一份排序配置。
