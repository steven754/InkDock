# 墨舱 · InkDock

Docker 全功能管理台，手机与电脑同一完整界面（飞牛 fnOS 原生应用）。

## 功能

- 总览：Docker 版本、容器/镜像/卷/网络计数、磁盘占用分布、系统清理（停止容器/未用镜像/网络/构建缓存，未用卷单独确认）
- 容器：**镜像更新两步模型**：①镜像有新版本（本地 RepoDigest 对比仓库 distribution digest）→ 拉取新镜像；②镜像已更新但容器未应用（容器创建时镜像 ID 与 tag 当前 ID 不一致，latest 也能区分，列表直接标记并显示短 ID 对比）→ 应用新镜像按原配置重建。一键升级分步执行（拉取→应用），也可只拉取/只应用，单个与全部均可，保留端口/挂载/环境变量/网络/重启策略，失败自动回滚、创建容器、列表筛选/搜索、实时 CPU/内存、启停/重启/暂停/恢复/删除/改名、详情 inspect、实时日志（搜索/下载）、终端 exec（手机快捷键）、编辑重建（失败回滚）、提交为镜像、导出文件系统
- 镜像：列表、**检查镜像更新/拉取更新**（标记镜像有更新与未应用容器数）、拉取进度、Docker Hub 搜索、Dockerfile 构建、tar 导入/导出、打标签、推送、构建历史、删除、清理未用
- Compose：按项目标签分组、整组启停重启、**YAML 部署**（粘贴、从电脑上传或从 NAS 内置文件浏览器选择 .yml/.yaml 读入编辑框，手机端同样可用；.env 同样双来源，NAS 选择只读、仅限 yaml/env 扩展名与 1MiB 大小、拒绝系统敏感目录；支持 ${变量}/${变量:-默认} 替换与 env_file 整表注入；常用字段子集：image/container_name/ports/volumes/environment/env_file/restart/command/depends_on；不支持 build:）、项目保存/重新部署/删除
- 卷/网络：列表、创建、删除、详情、网络连接/断开容器
- 镜像仓库：凭据管理（验证后保存，私有镜像拉取/推送/更新检查自动匹配）
- 事件/审计：Docker 事件 + 本应用写操作审计
- 响应式 UI + PWA，可加主屏幕；无外部 CDN

## 安全

通过 `/var/run/docker.sock` 管理，等同整机最高权限。仅飞牛管理员可经统一网关进入（无需应用密码，桌面入口 allUsers=false + accessPerm=readonly，普通用户看不到入口且访问返回 403）；原生应用不监听任何 TCP 端口。删除类操作二次确认，写操作记审计。

权限声明（0.2.6 起上架版）：`config/privilege` 为 `{"defaults":{"run-as":"package"},"join-groups":["docker"]}`，非 root 包用户 + docker 组访问 Docker Socket，2026-12-26 已在真机验证可出数据。0.1.2–0.2.5 的 root 版仅供手动安装、不能上架应用中心。

注意 `join-groups` 必须放在 privilege 顶层，0.1.0/0.1.1 把它嵌进了 defaults 里，导致 docker 组未生效 permission denied。

## 使用前提

Docker 服务已启动；用飞牛管理员账号打开。

## 构建

```bash
packaging/fnos/build.sh   # 未签名双架构 fpk；签名加 FNPACK_KEY/FNPACK_CRT
go test ./...
```

环境变量：INK_DATA / INK_SOCKET（统一网关）/ INK_DOCKER_SOCK（默认 /var/run/docker.sock）/ INK_TCP_ADDR（仅本地调试，默认关）/ INK_DOCKER_TCP（仅测试）。
