# htmlrender 编码规范

[English](coding-standards.md)

本文维护 Go、原生桥接、脚本和注释的编码与审查规则；修改规则时同步[开发指南](development.zh-CN.md)和检查入口。模块与依赖以[架构](../ARCHITECTURE.md)为准。

通用规则取自 [AlonaBot e40045a 的编码规范](https://github.com/AlonaBot/AlonaBot/blob/e40045a228aa5ccfb9e47915e47a8572434fe5a8/docs/coding-standards.zh-CN.md)，按渲染库职责维护；本页与仓内技能提供完整规则，外部链接记录来源。后续规则调整在本仓审查和更新。

## 风格与命名

- Go 遵循 Google [Style Guide](https://google.github.io/styleguide/go/)、[Style Decisions](https://google.github.io/styleguide/go/decisions) 和 [Best Practices](https://google.github.io/styleguide/go/best-practices)，使用项目声明的 Go 版本与 `gofmt`。代码让只有 Go 基础的工程师也能读懂。
- 产品与主库包称为 `htmlrender`，命令称为 `h2i`。新概念先确定角色，再命名。
- 领域术语只用下列名字，代码、注释与文档保持一致：
  - **Engine**：完成 HTML 布局并返回图像的渲染实现（Blitz、Chromium）；Go 接口为 `Engine`。避免：Backend、后端。
  - **EngineName**：调用方选择、Renderer 登记引擎时使用的名字，如 `htmlrender.Blitz`。避免：裸 `string` 引擎名。
  - **Renderer**：登记引擎、调度请求并统一裁剪编码的共享入口。
  - **Request**：调用方提交的 HTML 或 Markdown、资源与 `Options`；**Result**：编码后的图片字节、物理像素尺寸与实际引擎。
  - **Page**：Renderer 完成 Markdown 转换、默认值补齐与校验后交给 Engine 的输入。避免：Document。
  - **Concurrency**：一个引擎可并行执行的渲染数，也是 Renderer 为它创建的引擎实例数。避免：Worker、slot、任务槽。
  - **Assets**：随请求传递、按相对路径加载的字体、CSS 与图片。
  - **Viewport**：以 CSS 像素表示的页面布局区域；输出图片尺寸为物理像素，二者不共用字段名。
- 名字表达实际职责，避免 `Kind`、万能区分字段 `Type`、`Info`、`Data`、`Item`、`Object`、`Manager`、`Helper`、`Util`、`Common`、`Misc`、`Impl`。包名使用简短小写名词。
- 字段、导出符号与大作用域变量写完整单词，例如 `ImageBytes`、`DeviceScaleFactor`、`RuntimeDirectory`；`ID`、`URL`、`HTTP` 等首字母缩写保持全大写。几行内的局部变量可以使用 `ctx`、`err`、`ok`、`i`、`req` 等 Go 惯例短名，方法接收者保持简短一致。
- 第三方 API、C ABI 名字与布局遵循各自契约。HTTP JSON 字段使用对应 Go 字段名的 snake case，必要时追加单位后缀，如 `resource_timeout_ms`。Go 专用命名和包文档规则应用于 Go；原生桥接与脚本遵循本页的通用错误、注释和所有权规则。

## 职责与依赖

- 类型、方法、校验与专属常量跟随同一语义所有者；按资源、Markdown、渲染、编码等实际操作组织文件。包依赖遵循架构地图。
- 连接、mutex、channel、引擎实例和生命周期状态由实现持有。文件拆分以操作、状态归属和调用者使用方式为依据。
- 优先标准库、已有具体类型与真实消费边界的小接口。新增依赖先说明必要性与替代方案，取得维护者明确同意。
- 根目录维护工程与部署入口及主库包 `htmlrender`；其他 Go 实现位于 `client`、`server`、`engine`、`internal`、`cmd`、`tests` 或 `scripts`。`cmd/h2i` 负责参数、输入输出与装配，渲染和服务状态归各自实现。

## 校验、错误与资源

- 校验集中在 HTTP／库请求、用户配置、文件系统、C ABI 和外部响应等信任边界；内部调用遵循既有类型与前置条件。
- `context.Context` 放在需要取消的函数首参并向下传递。每个 goroutine、连接、锁、临时服务和原生分配都有所有者与结束路径。
- Go 使用 `%w`、`Unwrap` 和 `errors.Join` 保留原始原因；原生错误跨 C ABI 时保留完整原因文本。部分结果与错误一起返回，关闭资源的真实失败交给有处理权的一层。
- 服务日志使用 `slog` 包函数和默认 Logger，日志正文明确组件、动作、结果与原因，结构化字段辅助检索。凭据继续由既有受保护入口传递。
- 限额、截断、超时、重试、默认值和降级须有现行契约或可复现故障依据，定义在执行它们的所有者处。
- 有业务含义的尺寸、质量、期限、退出码、状态、文件名和协议值使用命名常量；同一契约值只定义一次。无业务含义的 0、1、标准库约定参数与测试期望值直接表达。
- 内部签名、公开字段或语义变化时同步全部调用方、示例、测试和文档；已发布接口与持久化格式的变化记录版本影响并维护现有数据含义。

## 语言与注释

- 日志、错误、CLI 输出与测试失败消息使用英文；错误小写开头、句末省略句号。代码注释、仓库技能与内部维护说明使用简体中文；公共使用与开发指南中英同步。
- 每个生产 Go 包只保留一处包文档，紧贴 `package`，第一句以 `Package 名称` 开头说明职责。命令包以命令名开头。多文件包用 Go 文档链接列出主要入口、资源与生命周期。
- 导出类型、函数、方法、常量与变量的注释以标识符开头，接动作或保证；按实际需要写清副作用、错误、取消、并发与零值。
- 字段只补充名字和类型表达不了的单位、可选性、零值、锁保护和所有权。私有函数在有前置条件、顺序要求或不明显取舍时补充说明。
- 多个明确阶段的函数在各阶段前写 `// 1. ...`、`// 2. ...`，说明目的和先后原因。简单转发与 getter 保持直接。编号从 1 起逐一递增，分支或回调里另起一组时从 1 重新开始，回调也可接着外层编号。
- 函数体里做不同事情的语句组之间空一行；注释紧贴它介绍的代码，前面空一行，上一行以 `{`、`(` 或标签冒号结尾时不空。一大组同用途的顶层声明可用 `//region <摘要>` … `//endregion` 归组，标记与文档注释或声明之间空一行；函数体内不用 region。提交前钩子与 CI 用 Core 的[注释检查](https://github.com/AlonaBot/AlonaBot/blob/main/scripts/commentcheck/main.go)核对编号、step 注释空行与文档注释写法。
- channel 交接、锁顺序、原生线程绑定和原子计数旁说明顺序原因；复杂生命周期先在类型或包文档中讲清整体归属。
- 注释描述当前行为、限制与原因。临时取舍使用 `shortcut: <限制>，<替换条件>`，条件具体可判断。
- 保留 build tag、cgo、embed、生成指令、shebang 和 Docker 解析指令的位置。工作流、脚本与配置在工具指令后用一行中文说明用途；生成文件和第三方许可保留原有内容。

## 测试与审查

- 长期 Go 行为测试集中在 `tests/integration`，通过公开入口验证协作方；复用现有中文卡片与资源。普通 HTTP 边界测试可用合成像素，真实引擎验收使用 Blitz／Chromium。
- 保留 CLI 凭据帮助断言与现有原生尺寸边界检查。单元、穷举和一次性 Go 验证写在被忽略的 `*_local_test.go`，其他临时验证放在 `tmp/test/`。
- 新提交的测试覆盖主路径或实际故障。同类场景合并，多个测试在 PR 说明各自的必要性与测试新增行数。
- 格式、全量 golangci-lint、构建和既有测试由工具检查；命名、注释、依赖方向、信任边界和测试范围由审查者逐项核对。
- 并发、取消和生命周期变化运行相关 race 检查；跨模块变更使用独立审查，分别核对行为契约与本规范。
- 测试通过后，仅有新改动、失败或未解决问题才扩大或重跑。交付记录实际命令、平台、结果和影响验收的缺口，区分合成像素、真实引擎与真实容器。
