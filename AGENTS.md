---
description:
alwaysApply: true
---

# MyGo Launcher

## 项目概览

面向 Windows 的便携式桌面启动器，用 Go 和 [MyGo](https://github.com/egoist/mygo) 的原生 UI
编写：窗口由 Go 直接绘制，没有 WebView、HTML 或前端构建。它把程序、文件和文件夹连同图标与
累计运行时长列在页面里，可以启动、停止；界面参照 MyGo Music，顶部分页导航，设置放在独立窗口。
`README.md` 是面向用户的主要文档。

源码（含测试）都在 `src/`，入口由 `mygo.json` 的 `"main": "./src"` 指定。

## 语言

- 仓库文档一律用中文（`README.md`、`CHANGELOG.md`、`AGENTS.md`、`docs/`），命令、标识符和
  API 名称保持原文。唯一例外是 `README-en.md`：`README.md` 的英文版，两份要同步改。
- 代码注释不限语言，同一文件内保持一致。

## 工具链

Go 1.27+（`go.mod`）；MyGo 用 `go.mod` 里的发布版模块，不从本机检出替换；CLI 是 `go tool mygo`。
不需要 C 编译器、bun/npm 或 WebView2。

```sh
go tool mygo dev                     # 开发，改代码自动重启
go tool mygo build                   # build/windows-amd64/ 里的 exe 与 NSIS 安装包
go build -o build ./src              # 只编译；直接 go build ./... 会在根目录生成 src.exe
go test ./...                        # 含无头界面测试
go vet ./...
go tool mygo generate                # 改了 locales/*.json 后重新生成文案访问函数
go tool mygo i18n check              # 检查各语言的键与参数
GOOS=linux go build -o build/launcher-linux ./src   # _other.go 桩必须能编译
```

- 门禁：`.github/workflows/ci.yml` 在 push master 和 PR 时跑 gofmt、`go vet`、`i18n check`、
  `go mod tidy -diff`、`go test ./...` 与 Linux 桩编译；`-diff` 不改文件，只要求提交前 tidy 过。
  打 `v*` tag 由 `release.yml` 打包，它在 build 前也会跑一遍 `go test`。
- CI 发布 Windows 10/11 的 x64 与 arm64。Windows 386 能编译但运行时退出，Go 1.27 也不再支持
  Windows 7/8。
- UPX 曾试过，因内存从约 50MB 涨到约 90MB 且要维护 MyGo 补丁而弃用（`docs/UPDATES.md`）。

## 界面

界面是 MyGo 1.0 的**保留式**：`src/view.go` 的 `view.view()` 只跑一次，把整棵树建出来；
之后只有绑了信号的属性会更新，元素本身留在树上。`v.build()` 也只在**结构变了**的时候
再跑一遍（`v.refresh()`），它读普通字段时读到的是那一次建树的值。判据只有一句：

> 这次变化改的是「有哪些元素」，还是「某个元素的属性」？后者永远不 `refresh()`，走绑定。

由此的硬规则：

- **集合用 `ui.For`，条件用 `ui.Show`，只隐藏用 `el.Hidden(func() bool)`**。网格的行键取
  **槽位下标**（格子是位置，空白也有行），胶囊的键取页面的 GUID：重排时 MyGo 把留下的行挪到
  新位置，所以拖动、按下、焦点都不因为一次重排而断。
- **会变的状态住进 `view` 的信号，建一次**：控件直接吃这些信号（对话框的草稿、搜索的查询、
  选中、悬停、拖拽标记、打开着的对话框）。别在 build 里 `ui.NewSignal` 再交给控件——信号
  每次换身份，输入框的 caret、输入法组合串、滚动位置都跟着换。
- **几何自己算，不从元素反读**：格子矩形 `cellRect`（页边距＋列数＋列宽＋滚动位置）、胶囊
  矩形 `tabRects`（量过的名字宽度累加）、条的位置 `navStrip`。新造的元素 `Bounds()` 是零
  （跨帧的元素是上一帧的框），落点、锚点、滚动一律不用它。
- **`refresh()` 只表示结构变了**：store 被换掉、页面或槽位增删、集合重排、主题或强调色、
  顶栏尺码变化等。选中、悬停、时长出现、拖拽指示、消息条、开关、查询以及主窗口对话框/搜索层的
  开合一概不走它（对话框层跟着 `*Open` 信号）。写它之前先看 `BenchmarkRefresh*`：一次 75 项的
  重建是 10000 次分配、几毫秒，交互里一次都不该发生。主窗口读 `structRev`，设置窗口读
  `settingsRev`；`App.refresh` 分别通过两个窗口自己的 `Update` 重建，切设置页只走
  `v.refreshSettings()`，不重建主窗口，也不在主窗口的上下文里跑设置页的 Dynamic。
- **`build()` 里只有这几处允许订阅**：`structRev`、材质、locale，以及 `applyPalette`
  读的主题与桌面偏好（明暗、字号变了要重画）。窗口尺寸不在 `build()` 里订阅：网格列数用
  `s.Columns` 绑定、对话框宽高上限也绑定尺寸，背景与导航条的几何由 `view()` 里的尺寸 `Effect`
  更新。别的 `.Get()` 会让每一次交互或缩放都重建整棵树（要值就 `.Peek()` 进字段）。
- **帧之间执行的动作不能改正在建的集合**：增删、重排走 `v.later(fn)`，它把动作作为 posted
  事件处理器运行（不在 build 的只读作用域里）；打开对话框只写 `*Open` 信号。
- **`mygo.Theme.SetSource` 不能在帧内运行**：它向主线程投递任务，无头 `ui.Tester` 里会死锁。
  主题先存偏好，再交给 `app.dispatch` 在帧后执行；无窗口（测试）时不改主题。
- **系统对话框会阻塞**：`mygo.Dialog.Open`、`PickIconDlg`、CLaunch 迁移都在 goroutine 上跑，
  测试里同步执行或用包级变量替换。添加文件必须用自己的打开对话框
  （`src/open_dialog_windows.go`）：MyGo 的会解引用 `.lnk`，让快捷方式变成目标程序并丢参数。
- `app.win` 在 `WhenReady` 之前和测试里都是 nil，窗口操作统一走 `app.dispatch` /
  `App.refresh` / `minimize` / `restore`。`App.refresh` 会请窗口重建一次视图（`win.Update`
  里 `view.refresh`）——`Invalidate` 在 1.0 只重画、不再跑视图，运行状态等结构变化靠这一次
  重建；忙碌条走 `v.busy` 信号（`App.setBusy` 只写它，不重建），消息条走 posted 的
  `flushToasts`（body 里不能写信号）。文件监听到自己的写入或没变化时不要 `refresh()`。
- **测试的 Tester 打开了就是一个窗口**：同一个 view 上同时有两棵在跑的树时，消息条只被先建的
  那棵取走。换 Tester 前先 `tt.Close()`（`view_test.go` 的 `TestItemMenuReportsMissingFileActions`）。
- **样式状态只能是常量**：`s.Hover(...)`、`s.Pressed(...)`、`s.Enter(...)` 里的属性必须是常量，
  把 `ui.LiveOpacity` 这类活值放进去会 panic（`style: ui.LiveOpacity inside s.Hover`）——搜索
  结果行曾因此在真窗口里一输入内容就闪退。要「悬停时出现」就用 `s.Opacity(0)` +
  `s.Hover(s.Opacity(1))`，两者都是常量。
- **滑块这类连续控件只重画，不重建**：拖动时一次 `refresh()` 会把控件换成新元素，拖动当场断
  掉。改的只是「画出来的东西」（背景图透明度、窗口自己画的透明度）就走 `App.invalidate`
  （`window_opacity.go`），别走 `App.refresh`。
- **窗口首帧前要有底色**：`mygo.NewWindow` 拿 `BackgroundColor: windowBackgroundColor(prefs)`
  （`src/theme.go`），否则视图建出来之前系统露一段白，看着像白屏启动。有材质时不设，露出材质。


### 配色与主题

`src/theme.go` 的 `palette` 给浅色/深色两套背景、侧栏、文字、分隔线、悬停色。**每个窗口在自己
的 build 里调 `applyPalette(accent, themePref)`**：它给出这个窗口的 MyGo Theme，返回这一帧的
`palette`（`v.pal`）。所以主窗口和设置窗口各自拿到同一套主题，换强调色时两个都重建、都跟上。

- `themeFor` 从 `ui.LightTheme()` / `ui.DarkTheme()` 起，用 `WithPreferences` 跟随桌面的字号与
  对比度（强调色仍用应用的），再把 `Accent`、`AccentText`、`AccentHover`、`AccentPressed`、
  `InactiveAccent`、`Selection`、`Focus`、`Background`、`Inverse`、`InverseText` 写成调色板的
  （只设 `Accent` 的话，按钮悬停或窗口失焦会闪回 MyGo 默认的蓝色；不设 `Background` 时
  `ui.AlertDialog`、文本框、弹出面板会画 MyGo 自己的底色）。
- 主题对按强调色缓存（`themesFor`，键是强调色＋桌面偏好）：**同一个 build 每次都交回同一批指针**，
  `SetTheme` 因此是空操作，不会自己把自己再唤醒一次。
- 明暗：偏好 `dark` / `light` 用 `c.SetTheme(...)` 钉死；`auto` 用 `c.SetThemes(light, dark)` 让
  窗口跟着系统走。**别对 auto 用 SetTheme**——那会把 `engine.themeSet` 置上，窗口从此不再跟随
  系统外观（主界面「切明暗没反应」就是这么来的）。
- 明暗的真正切换仍由 `mygo.Theme.SetSource` 通知原生标题栏、菜单与 WebView；窗口画的部分由
  MyGo 的 ThemeChanged 回调重挑 `SetThemes` 里的那一个，`build` 读 `Theme()` 因此重建。
- 强调色来自 `launcher-settings.json` 的 `accent`（`bang-1`…`bang-5`，即 MyGO!!!!! 五位成员的配色，
  各有明暗两套；或自定义 `#rrggbb`），`accentText` 按亮度选字色。

### 背景材质

设置 → 外观的「背景材质」（`launcher-settings.json` 的 `window_material`：空 / `mica` / `acrylic`）让
Windows 11 在窗口背后画系统材质（Mica、Acrylic）；Win10 没有，MyGo 报告没材质。

- 窗口创建时带 `Transparent` + `Vibrancy`，所以改材质要重启才生效（设置里换材质直接
  `mygo.App.Relaunch()`，不提示「重启后生效」）。
- `c.Vibrancy()` 报告本帧是否真有材质。有材质时根节点和顶栏都是透明的，材质原样露出来；**只有内容
  列**（`body()` 外面那层 `ui.Column`）画半透明底色 `v.windowFill(p.bg)`（`src/window_material.go`，
  透明度是 `materialTintAlpha`，调它即可更透或更实），网格里的字才有已知的明暗可依。
  **别把根节点或内容列都设成透明**——那样谁也画不出这层底色，内容区就完全裸在材质上，鲜艳壁纸下字
  看不清（踩过两次：「底色消失」的根因就是根节点被设成 `ui.Transparent`）。
- 有材质时窗格（`v.surface(...)`）返回 `ui.Transparent`：顶栏、`body()` 里每页的绝对定位层都走它，
  这样露出来的才是材质本身；漏一个就在磨砂背景上留一块纯色（当初内容区那片白就是页面层直接画
  `v.pal.bg` 造成的）。内容列是唯一例外，它画 `windowFill`。
- `Theme.Background` 仍是调色板底色（不透明）：它是 MyGo 自己的对话框（`coreModal`）、弹出面板
  （`stylePanel`）、输入框的底色，设成透明会让这些面板没有底。tooltip 与 toast 另走
  `t.Inverse` / `t.InverseText`（见下）。
- tooltip / toast 取色是 `ui.(*Theme).inverse()`：`Inverse` 和 `InverseText` 都必须显式设成调色板
  的浮层色（`p.sidebar` / `p.text`），否则 MyGo 回退到「反色」——浅色主题下就是一颗深色胶囊，跟不
  随主题；只设 `InverseText` 而 `Background` 透明时更会变成「黑胶囊 + 看不见的字」。
- 主窗口的对话框都走 `v.modal(...)`（`src/view_modal.go`），它和 `ui.Modal` 一样用
  `ui.DialogBase`，只是面板画调色板底色。设置窗口的对话框仍可直接用 `ui.Modal`（那边没有材质）。
- 设置窗口不参与（单独创建，没有材质），调色板按 `material=false` 应用。

### 自绘窗口边框

设置 → 外观的「自绘窗口边框」（`launcher-settings.json` 的 `custom_window_frame`，默认开启，无
`omitempty`，所以关掉必须显式写 `false`）让主窗口使用 `mygo.TitleBarHidden` +
`mygo.WindowOptions.HideWindowButtons`，由视图自己画标题栏、最小化 / 最大化 / 关闭按钮以及
窗口外框（`src/window_frame.go`）；设置窗口始终使用系统标题栏，不跟随这个开关。窗口选项只在创建
时读取，所以开关一动就 `relaunchApp()`；`applyWindowFrame` 只用于主窗口。

- 主窗口的控制按钮放在顶栏末尾，和左边的搜索按钮一样走 `iconButton`：16 DIP 图标＋16 DIP
  命中区的圆形按钮（共 32 DIP）、`p.muted` 同色、同样的圆形悬停与按下回弹；关闭按钮不做红色悬停。
  `navStrip` 计算页面条宽度时要扣掉每个控制按钮的 32 DIP 和各自前面的一个 `headerGap`，顶栏两端
  内边距仍是 `headerPadX`。最大化按钮标 `MaximizeButton()` 获得 Windows 11 贴靠布局，点击切换
  最大化 / 还原（双击 `DragWindow` 的顶栏仍可缩放）。
- 「不在任务栏显示」（`TrayOnly`）时窗口不能最小化，主窗口的自绘控件不画最小化按钮（剩最大化与
  关闭）；`frameControlCount`、`frameControlsWidth` 与顶栏按钮必须同时按 `TrayOnly` 调整。
- 主窗口自绘标题栏最左边显示窗口图标（`v.aboutIconImage()`，`frameWindowIconBox` 为 24 DIP），
  它是 `ButtonBase` 按钮，点击（或 `Ctrl+L`）切换分页 / 卷轴视图并写回偏好，Tooltip 为
  「切换布局 (Ctrl+L)」；顶栏其余空白处仍是 `DragWindow` 拖拽把手。
- 在标题栏右键会调用 `showWindowSystemMenu` 打开系统菜单（`window_frame_windows.go`：
  `GetSystemMenu` + `WM_INITMENU` + `TrackPopupMenuEx`，选中的命令以 `WM_SYSCOMMAND` 发回；
  其他平台是空实现，测试替换这个变量）。右键挂的是 `bar.ContextMenu` 且回调里 `ctx.Post` 打开菜单：
  不能给标题栏加 `OnPointer`，那会被标成 clickable 而破坏 `DragWindow`；回调返回空菜单，所以不会
  弹出 MyGo 的菜单。系统菜单按窗口样式禁用最小化/最大化/还原/移动/大小，`TrayOnly` 与设置窗口
  因此也自动禁用对应项。
  `navStrip` 的起点与宽度要扣掉它和后面的一个 `headerGap`。窗口图标和顶栏右侧图标（搜索、设置、
  最小化、最大化、关闭）的 Tooltip 走 `view_tooltip.go` 的自绘 `headerTip` 层（`attachHeaderTip`，
  悬停 600ms 后出现在下方，无 Escape 处理）。
- 设置窗口不能最大化 / 最小化，始终使用系统标题栏，里面仍是侧栏和内容。只有主窗口的根节点在有
  自绘边框时用 `DrawOver` 画一圈 1 DIP 的 `p.hairline` 外框，关掉时清掉回调。
- 无边框/自绘标题栏仍保留 MyGo 的系统阴影、圆角与缩放边缘，`WindowMaterial` 与它兼容。

### 布局

- store 的 `categories` 在界面叫「页面」，`slots` 里的 `null` 叫「空白」；内部标识符仍是
  tab / slots。
- 窗口纵向：50 DIP 顶栏（`src/view_header.go`）+ 内容区 + 底部忙碌条。顶栏从左到右是页面胶囊
  与「新建页面」、搜索、设置，没有品牌和大标题。卷轴视图（`launcher-settings.json` 的 `scroll_view`，
  默认关闭）下顶栏不显示页面胶囊，改由 `ui.Spacer()` 占位。
- **所有页面常挂**：`body()` 用 `ui.For` 按页面 GUID 建每个页面，页面自己按 `shownTab()` 绑定
  `Hidden`、`Opacity` 与 `IgnoreInput`。换页只是写 `active` 信号，不建也不重排——拖着一个条目去
  另一页时，它的格子还在树上，拖动不会断。拖动源所在页在拖动期间不设 `Hidden`（改为透明并
  `IgnoreInput`），否则 MyGo 1.0 的拖动预览会因源节点隐藏而消失。
- **卷轴视图**（`src/view_scroll.go`）：所有页面放进一个 `ui.ScrollView`（`v.scrollState`），
  每页一个普通页标题（高 28 DIP、左对齐、无底色，底部有一条细线）加网格，标题不吸顶；组间没有
  间隙、每节网格边距 `8, 8, 8, 8`（底部与左右一致，最后一行离下一组有留白），整体底部留 68 DIP
  给 FAB。点击页标题滚到该节、右键弹页面菜单、拖到另一节标题上按前后位置重排页面；自绘边框时顶栏
  左侧图标右边显示窗口标题，使用系统标题栏时不在下面重复标题。几何由 `scrollSectionTop` / `scrollSlotAt` / `scrollHeadTop` 自己按列数和
  槽位数算，`cellRect` 等命中函数按 `v.prefs.ScrollView` 分支；滚轮自然滚动不切页；当前节按滚动
  位置回写 `prefs.ActiveTab`（Effect 只写普通字段，不写信号）；卷轴视图下 FAB 菜单额外提供
  「新建页面」。
- 页面胶囊悬停 200ms 自动切换（`restOnChip` 的 `c.After`）；拖动中的条目走更长的
  `dragTabHoverDelay`（400ms），`restOnChip` 在 `dragSource` 活动时不武装（MyGo 拖拽期间会持续
  重算 hover）。页面多时用横向原生滚动条，胶囊宽度量一次记在 `chipWidths`，位置算在 `tabRects`
  （`navStrip`），新建页面后按它把当前胶囊滚到中间（`centerStrip`/`centerNav`）。
- 搜索浮层（`src/view_search.go`）是模态框：MyGo Music 风格的圆角搜索框，放大镜内嵌、聚焦时
  强调色描边与光晕、有输入时右侧圆形清除按钮；只在有查询时显示结果，空查询只留搜索框。
  查询是 `v.searchQuery` 信号，框、内边距、清除按钮和结果列表都读它。
- 结果是**一整条滚动列表**（`ui.ScrollView` + `TrackScroll(v.searchScroll)`），不是「只画前
  几行」：命中再多也是每行一个元素，列表只留整行的高度（一屏、或窗口剩下的地方），方向键由
  `chooseHit` 写选择并把选中的行 `ScrollIntoView`——只画前 8 行时，第 9 个命中按方向键永远够
  不着。**行不带悬停底色**：指针停在行上就把它选中（`OnHover` 写 `searchChosen`），键盘与指针
  因此只有一行带强调色；以前另加一层 `s.Hover(p.hover)`，指针停着的行和键盘选中的行会同时亮。
- 内容区是网格，右下角有圆形 `+` FAB，点击弹系统原生菜单（「运行中的窗口」「系统位置」各有
  二级菜单，带图标与已添加位置的勾选；「选择文件 / 手动创建」）。FAB 绝对定位悬浮在内容之上：网格是
  `ui.ScrollView` + `TrackScroll(pv.gridScroll)`，**滚动内容末尾留 68 DIP**、网格边距
  `8, 8, 68, 8`，这样最后一行不会被 FAB 盖住；这段留白不能放回滚动容器，否则内容提前被裁掉。
- 网格单元之间没有间隙也不画卡片底色：`gridBody` 按窗口宽度算列数（`pv.gridCols`、
  `pv.gridTrack`），用 `s.Columns(s.Repeat(cols, s.Fr(1)))` 排，行是 `ui.For` 按槽位下标建的
  格子。悬停的底色由卡片自己的 `s.Hover(p.hover)` 画。名称自动换行居中、最多两行；管理员条目
  在图标左下角画盾牌（`view_item.go` 的 `adminBadge`）；缺失的条目图标 `Grayscale()` 去色、
  名称用 muted 色。
- **名称的位置与字号**（`view_item.go`）：图标用 `Margin` 钉在 `titleTop` 的高度上，名称占住
  `titleRoom`（两行）的固定高度、在框内顶端对齐，所以名字折行只是往下长，不会把图标顶上去；
  不要给卡片加 `Padding`——绝对定位的文件拖放半区和时长字段是按内容盒摆的，会被一起推下去。
  名字一行放不下时由 `titleFit` 先**收紧字距**（负数 `LetterSpacing`，最多 `titleTight`＝0.04
  倍字号，字母之间仍留缝），不够再把字号缩小（最小 `titleMinSize`＝10），两者都由实测宽度定；
  收到最小字号仍放不下就按两行排。这一手由设置 → 外观 → 自定义的「名称适应宽度」控制
  （`launcher-settings.json` 的 `item_name_fit`，**默认关闭**，关着时就是格子字号＋两行）。量过的名字缓存
  在 `view.titles`（字号＋字距），一次建树不重复量。
- **悬停与键盘选中各是一个绝对定位的子层**：悬停层读 `hover`/`keyboardNav`，只在指针停着且不是
  键盘导航时画 `p.hover`；键盘选中层读 `keyboardNav`/`sel`，画 `p.selection()`（强调色按明暗取
  0.20 / 0.28）加 1.5 DIP 强调色描边，两者一眼分开。别把它们画在卡片自己的 `s.Background` 上
  ——那样每个格子的底色都会跟着重算。指针停到一个格子上时由它的 `OnHover` 写 `hover` 并
  `choose`（键盘与搜索也走同一处写 `sel`），所以跨格的旧选中、旧悬停都是绑定，不是重建。
- **空白格不参与选中**：指针停在空白上不清任何东西，也不画底色——和键盘一致（方向键与字母键
  都跳过空白，永远停不到空白上）；只有当它有东西可落（条目拖动、手指拖动、资源管理器拖进来的
  文件压在 `fileDropHalf` 上）时，才把 `dragMark`/`fileOver` 画成 `p.hover`，否则拖动时看不出
  哪里能放。这几条都是 `box.Style(s.Background(func() s.Color {…}))` 读信号，不重建。
- 单元左上角的时长默认不画：`Hidden(func() bool { return !v.showsRuntime(key, item, st) })`，
  悬停该单元或进程运行中才出现。计时字段必须在文件拖放的两个半区**之后**构建（否则点击落在
  半区），它自己也注册成文件放置区，并始终构建以保证元素 ID 稳定。
- 图标与单元格大小由 `icon_size`（`small` / `medium` / `large`）决定，见 `src/icon_size.go`。
- **右键菜单只通过右键打开**，没有 ⋯ 按钮：网格单元、空白和页面胶囊各自用 `src/view_menu.go` 的
  `contextMenu` 挂 `ui.Element.ContextMenu`，由 MyGo 交给系统的原生菜单（弹出位置、屏幕边缘的
  翻转与滚动都由系统处理，不再在窗口里自绘滚动面板）；菜单项图标用 `mygo.NewMenuIconSVG` 从现有
  SVG 做一次并缓存。FAB 的添加菜单同走系统的原生菜单（`Element.Menu` + `Submenu`）。例外是文件夹
  条目的面板——那是「打开文件夹」，所以单击展开。触屏上按住半秒
  松手就是右键（MyGo 的触摸手势在抬起时补右键），菜单在手指下也能开。
- **菜单项惰性构建**：`contextMenu` 收的是返回 `[]menuEntry` 的函数，`ContextMenu` 的构建回调只在
  菜单打开时才跑。别改回先建好再传——那会给每个格子每次建树都建一套菜单和闭包。条目对话框的
  「图标操作」是图标行末尾 MyGo 自绘的 `PopoverMenuButton`，菜单里有「清除」「更新图标」；原
  按钮行最左侧的「更多操作」菜单保留路径转换。清除只改对话框草稿。
- 条目菜单始终有「插入空白」；菜单项不预先查磁盘，路径不存在时由 `App.reveal` /
  `App.updateIcon` 返回 `PathMissing` 再提示。
- 单元单击即启动（文件夹条目例外，单击开 `src/view_folder.go` 的面板：逐层进入、文件用系统
  程序打开、右键弹系统原生菜单、点外面或 Escape 关闭；目录在 goroutine 上读，图标只对可见行
  异步取，面板打开期间滚轮交给它）。面板锚在格子上：指针还在格子里就用它，不在就用
  `cellRect` 算出的格子中间（`anchorOf`）。
- 对话框宽度用 `dialogWidth(preferred)` 按窗口宽度收缩，高度由 `dialogBodyMax()` 控制，放不下
  的字段在对话框内滚动。对话框和搜索的层在 build 里无条件注册，由各自的 `*Open` 信号开关，打开
  与关闭都**不**走 `v.refresh()`；回调里的字段在打开时才读。
- `page` 挂 `OnScroll(v.wheelScroll)`：开启「滚轮切换页面」时竖直滚轮被吃掉并切页，Shift
  则滚动网格；一次事件最多切一页。指针停在胶囊上滚轮切页时，用 `hoverIgnoredTab` 压掉它的
  200ms 悬停切换。
- **手指不是滚轮**：Windows 上 MyGo 把每根手指同时发成原始 `Touch` 事件和 `Touch: true` 的
  指针事件，移动由 MyGo 的触摸引擎直接滚 `ScrollView`，不再产生精确滚动事件；`page.OnTouch`
  只把手指记进 `touchIDs` / `touchHolds`，供滚轮切页兜底（`turnPage`、`wheelScroll` 的
  `Precise && touchHolds`）和 `restOnChip` / `restOnChipAgain` 抑制悬停切页（细节见
  `docs/TOUCH.md`）。测试用 `src/view_touch_test.go` 的 `fingerDown/Move/Up/Cancel`（原始
  `Tester.Touch` 加 `Tester.FingerDown/Move/Up/Cancel`，模拟后端同时发的两套事件）；按住不动
  要 `tt.Advance(600ms)`。
- **触屏拖拽走 MyGo Drag**：条目、空白格、页面胶囊按住 500ms 由 MyGo 的触摸引擎抬起 `Drag` 源，
  移动与松手走普通 `Drag` / `OnDrop`（和鼠标同一条路径，`dragSource`、`dragMark`、
  `chipDragging`、`chipOver` 照常工作），原地松手打开右键菜单；拖动副本由 MyGo 画，落点几何仍用
  `cellRect` / `tabRects`。**别只用 `OnPointer` 做按下通知**：有 `OnPointer` 的元素会被触摸引擎当成
  跟随手指，挡住 `ScrollView` 滑动和长按拖动；按下的副作用用 `OnPress`，右键菜单用
  `ContextMenu`（文件夹面板行的 shell 菜单挂在空构建器上排进 `later`）。`src/view_touch.go` 只剩
  `onTouch` 记账；胶囊条末尾的空白落点挂在 `nav` 的 `dragTab` 拖放回调上。

### 键盘与 Tooltip

按键由 `src/view_keyboard.go` 用 `ui.Shortcut(mods, key, fn)` 在窗口级声明，不依赖焦点；模态
或浮层打开时（`overlayOpen()` 兜底）根视图的快捷键不再注册，只留 `Ctrl+F` 和 `Ctrl+,`。

- 选中项是 `sel` 信号（`cellRef{tab, slot}`），空白不参与；`keySel`/`keySelTab` 是它的镜像，
  只给「走格子」的代码读（它们只在 `choose` 里写）。方向键到边缘时 `switchPageKey` 翻页。
  键盘经 `keyboardTab()` 决定作用于哪一页：优先选中项所在页（卷轴视图里选中格还在屏幕内时），
  否则用卷轴顶端/当前页。卷轴视图的上下键走 `moveSelectionScroll`，按列跨组（进入相邻组
  第一行或最后一行时选最接近原列的条目），空页 / 空行跳过，不整组跳回第一个条目。
- 悬停等同选中（`pointerOn` 在写 `hover` 的同时 `choose`），但键盘导航（`keyboardNav`）期间
  不画悬停、指针也不夺选中，鼠标一动或一按就 `pointerBack` 交还给它停着的那个格子。
- 键盘选中时，被选的格子里放一个 0×0 的 `key-focus` 盒子（`FocusBind(v.keyFocus, key)`）抢
  焦点，让回车落到选中条目，而不是之前点过的按钮。
- 回车等同单击。Tab / PgUp / PgDn / Home / End / 1~9 翻页，切页后选中第一个条目；Esc 按后台
  运行开关隐藏或最小化。
- 条目字母按**槽位下标**分配（`itemKeyKeys` 依次 QWERTYUIOPASDFGHJKLZXCVBNM），空白也占字母，
  超过 26 个槽位没有字母；字母只选择、不启动。
- Tooltip：搜索/设置显示 `搜索 (Ctrl+F)`、`设置 (Ctrl+,)`，加速键是字面量（`searchAccelerator`、
  `settingsAccelerator`）不进文案；条目只显示名称。条目的名称 Tooltip 由 `view_tooltip.go`
  自己画（`itemTip` + `AttachTo` 层）：MyGo 的 tooltip 层带 `layerEscape`，会先吞掉 Esc 而不是走
  `escapeMain`，所以卡片上不要改回 `card.Tooltip(...)`。

### 拖放

- 一个元素只接收**一种**拖动值：`OnDrop`/`OnDragOver` 在元素状态上只存一个 `accepts`，后一次
  覆盖前一次。页面内胶囊的里面收 `dragItem`，外面那层收 `dragTab`，不要混在同一个元素上。
- **空白格自己也能拖**（把空位挪到别处），走的是同一个 `dragItem`，靠 `blank` 字段区分：它没有
  条目，`guid` 为空，分页时落点只在自己的页面内换位（跨页、胶囊都忽略），卷轴视图里可以跨组移动。不给空白另起一个类型，是因为
  一个格子只存一个 `accepts`，加了第二个类型就得再包一层。拖动时空白画一个 `p.muted` 圆角描边
  作副本（空白本身什么都没画），源格 `s.Opacity(func() … 0.4)` 淡出；**指针还压在自己格上时不
  算落点**，否则会点亮自己并画出插到自己的线，看着像能落在原地。
- 没有落点就落到当前页面末尾（整个 `page` 也收 `dragItem`）；拖回原页面胶囊什么都不做。
- 插入线是格子/胶囊里的两个绝对定位细条（`dropLines`、`chipLines`），
  `Hidden(func() bool { return !v.dropLineAt(key, after) })` 读 `dragMark`；两半用
  `dropLineInset` 把线摆在两个格或两个胶囊的正中间：格子无间距，线骑在边界上；胶囊的线落在
  `chipGap` 的中央。线统一 2.5 DIP 宽、圆头，格子上下各留 10 DIP，胶囊高 20 DIP。原生的文件
  拖入用 `fileMark` 信号记录当前半格/胶囊的键，`fileDropLine` 的线按绑定显示；不能写成
  `fileOver` map + `v.refresh()`：重建会换掉 MyGo 持有的放置目标，旧目标收不到 `over=false`，
  就会出现多条消不掉的 `|`。线都不设 border，不占空间、不随圆角弯曲；**正在拖动的元素自己不画线**，
  否则会带到跟着指针的预览上。
- 页面全都常挂（见「布局」），所以指针停到另一页的胶囊上切页时，源元素不会被卸载，按下状态和
  拖动都还在。跟着指针的那份预览由 MyGo 从被拖的格子画；手指的预览是自绘的 `ui.Overlay`。
- 原生文件拖入：每个条目用左右两个透明绝对定位盒子（`fileDropHalf`，带固定 `Key`）区分插在前
  还是后；卡片里子元素数量一变就会让两半的 ID 错位。调 `OnFileDrop` / `OnFileDragOver` 才算
  注册成放置目标，事件只写 `fileMark` 信号、绝不重建，盒子自己报「文件是否在其上」，空白据此
  点亮。

### 图标

`writeIcon` 写缓存、`ui.DecodeImage` 读成图片；没有手工提取图标的路径。
指向 `cached-icons/` 的算自动图标（`isAutoIcon`）：更新时从草稿的 `link` / `path` / `args` 重画；
自定义图标在 `custom-icons/` 里则不动。

- 添加或更新时先试 `contentIcon`：图片（含 SVG）按 `normalizeIconImage` 缩小、`.ico` 用
  `extractIconResource`，都存进 cached-icons；取不到才 `writeIcon`。`writeIcon` 对程序、库和
  `.ico` 直接用 `extractIconResource`（`SHDefExtractIconW` / `ExtractIconExW`），别改回只走
  `mygo.Shell.FileIcon`：Shell 的图片工厂给某些旧图标缩放时会加一圈浅色边框，Rust Launcher 没有。
- 裸命令路径用 `resolveLaunchPath`（`exec.LookPath` + PATHEXT）解析；`pwsh` 命中的
  `WindowsApps\pwsh.exe` 是应用执行别名，`resolveIconPath` 读 `IO_REPARSE_TAG_APPEXECLINK`
  找到包内真实 exe，Shell 对别名本身只给通用图标。
- Chrome 应用（`chrome_proxy.exe --app-id=…`）在 `.lnk` 不在时由 `chromeAppIcon` 从 Chrome 配置的
  `Web Applications/_crx_<id>/` 或 `Manifest Resources/<id>/Icons/` 取应用图标，存进
  cached-icons；Chrome 的 `.ico`/PNG 目录由 `--profile-directory` 和 `--user-data-dir` 定位。
- 快捷方式图标取自 `.lnk` 本身（Explorer 画的那张带徽标的），取不到才退回目标程序；`.lnk`
  记在条目的 `link` 字段。`.url` 添加时解析 `URL=`，条目直接打开网址。
- 编辑条目图标行的「浏览」选中后立刻用 `customIcon` 收进 `custom-icons/` 并把相对路径写进草稿；
  「更新图标」用草稿字段按 `cachedIconFor` 重新生成到 cached-icons，不等保存就改草稿。
- 只有 `custom-icons/` 和 `cached-icons/` 里的图标会显示（`allowedIcon`），外部路径保存时会被
  复制进来；删除只在两个目录里删，绝不删用户原件。`pruneIcons` 清理无人引用的文件。
- 回收站这类状态图标放内存里的 `App.dynamicIcons`，不写缓存；用户换自定义图标时清掉。
- 图标选择器：`PickIconDlg`（shell32 未公开导出）弹出 Windows 自己的「更改图标」，返回文件和
  序号；返回的 `%SystemRoot%` 这类路径原样存，读之前 `expandPath` 展开。
- 自定义背景 `customBackground` 按显示器尺寸缩到最长边 1280~2560，不透明存 JPEG(90)、带透明
  存 PNG；`drawBackground` 按**整窗** cover 算源矩形，顶栏和内容各画自己那块，所以是一张连续
  的图。

### 特殊条目与 shell 操作

- `src/special_items_*.go` 的注册表描述「不只是启动」的条目（目前只有回收站）：`Menu` 加额外
  右键项，`RefreshIcon` 给新的状态图标。回收站空/满由 `SHQueryRecycleBin` 判断，清空走自己的
  确认框 + `SHEmptyRecycleBin`；只在窗口可见且该页是当前页时刷新（显示/聚焦/切页立即一次，
  之后 5 秒轮询）。
- 「属性」和「系统菜单」对所有文件和 shell 位置可用（UWP 与网址除外）：属性用
  `ShellExecuteEx` + `SEE_MASK_INVOKEIDLIST`；系统菜单用 `IShellFolder::GetUIObjectOf`
  + `TrackPopupMenuEx` + `InvokeCommand`，会阻塞主线程直到关闭，属预期。`IContextMenu2/3`
  的 owner-draw 没处理，个别扩展项可能与资源管理器不同。

### 应用图标

`src/app_icon.go` 用 `resources/` 里的三张图（浅色底、暗色底、强调色遮罩）按当前
强调色合成主窗口与设置窗口 256px、托盘 64px 的图标。更新时机：启动、强调色变化（180ms
去抖）、主题切换、系统外观变化、打开设置窗口。改了 `icon.svg` 要跑
`docs/generate-icon-assets.ps1` 和 `generate-icon.ps1`。

### 绘制与内存

`main()` 在开窗前按 `launcher-settings.json` 的 `gpu` 设 `MYGO_GPU`（**默认 `1`**，显卡绘制；关掉是内存
绘制、占用低一些；显式环境变量优先），切换后要新进程才生效，所以设置里一动开关就
`relaunchApp()`（`src/view_settings.go` 的包级变量，测试里替换成计数器，同背景材质）。`gpu` 在
`launcher-settings.json` 里不 omitempty：默认值是「真」，键省略会被读成「真」，关掉必须显式写 `false`。
内存绘制时这个窗口常驻约 40MB，GPU 约 86MB。窗口离屏（关到托盘、自动隐藏）时 `releaseMemory`
调 `debug.FreeOSMemory`。

### 多语言

- 文案在 `locales/en.json`（源语言）和 `locales/zh-Hans.json`，改完跑 `go tool mygo generate`
  生成 `locales/catalog_gen.go`（**不要手改**）。
- **帧内文案走 `v.msgs()`**，不要直接调包级 `locales.X()`——那读的是应用语言。无头
  `ui.Tester` 的语言是 `""`（英语），测试才能稳定断言英文。应用层提示、对话框标题和错误文字
  用包级函数。
- 语言偏好是 `launcher-settings.json` 的 `language`（`auto` / `en` / `zh-Hans`），启动时
  `applyLanguage` 调一次 `mygo.App.SetLocale`；`MYGO_LOCALE` 设置时优先。
- 运行时长不翻译：`formatRuntime` 直接写 `1h30m`，没有时长返回空串。
- **语义相同的文案共用一个键**，别为不同位置各加一条；只有中文同字、英文语义不同的才分开
  （`path`/`paths`、`icon`/`icons`）。没人用的键删掉。

## 设置窗口

- `src/view_settings.go`：`openSettings` 首次创建、之后只显示并聚焦；独立窗口 780×640（最小
  640×420），无最大/最小化，标题「设置 - <标题>」。设置窗口不做持久化（没有 `StateKey`）：
  主窗口可见时弹在它旁边（`placeSettingsNearMain` 自动选尽量不遮住主窗口的一边，留在工作区内）；
  没有可见主窗口时遵循 `window_position`（`fallbackSettingsPosition`，`last` 用主窗口上次的矩形，
  没有记录退回指针处）。
  设置窗口注册 `Cmd+W` 与 Esc 关闭（`closeSettingsWindow`）；对话框、弹出层等子层先被 MyGo 的
  `layerEscape` 收走，有子层时 Esc 只关子层。
- `window-state.json` 只记主窗口几何；旧版本给设置窗口留下的 `settings` 与
  `settings-sections` 两个键在 `windowStateStore.LoadWindowStates` 读取时清掉。
- 左侧 180 DIP 导航 + 右侧内容页，当前页存在 `view.settingsPage`。`app.win` 为 nil 时
  `openSettings` 返回，测试用 `ui.NewTester(v.settingsView, 780, 640)` + `openSettingsPage`。
- **每一页的滚动位置存在 `view.settingsScroll`**（按页 id，`settingsScrollOf`）：这一页会因为
  任何显示的东西变了而重建（一个开关、一个对话框），新列表默认回到顶部，那会把用户弹回去。
- 开关用 `switchOn`（`ui_bindings.go`）：`ui.Switch` 的 label 会被画成轨道右边的文字，而行本身
  已经写着这项叫什么，所以 label 只作无障碍名（`ui.Switch(on, "").Label(label)`）。
- `App.refresh` 分别请主窗口和设置窗口重建（各自的 `win.Update` 里 `v.refresh` /
  `v.refreshSettings`），设置窗口开着时跟着重画；
  1.0 的 `Invalidate` 只重画、不跑视图。页面：外观（第一张卡不设小标题：语言、主题、强调色、
  背景材质、窗口透明度、背景与背景透明度；第二张小标题「自定义」：视图（分页 / 卷轴分段）、图标大小、
  名称适应宽度、程序图标、窗口标题）、
  行为（启动与窗口：开机自启动、快捷键、窗口位置、置顶；操作：启动条目后最小化、滚轮切页、
  计时器；后台与性能：GPU 绘制、关闭后在托盘运行、不在任务栏显示）、数据（路径与数据两组）、
  关于（图标、版本、GitHub、更新、重启、退出）。
  GPU 改动后直接重启应用，不提示「重启后生效」。

## 启动参数与窗口位置

- `src/launch_args.go` 解析 `--silent`（静默）和 `--position last|cursor|center`（本次启动的
  位置，空格与 `=` 都行）；未知参数忽略，`--silent` 压过位置，不打印任何内容。
- `launcher-settings.json` 的 `window_position`（`last` / `cursor` / `center`，默认 `cursor`）决定窗口
  每次被唤出时开在哪里：上次位置、指针中心，或**鼠标所在那块屏幕**的中央。启动、托盘点击与
  托盘「打开」、全局快捷键都走 `showMainAtPreference`；`--position` 压过它。设置窗口没有可见的
  主窗口可依附时也按它摆。
- 「上次位置」之外的两种先 `Hidden` 再在 `OnReadyToShow` 里 `showMainAt` 定位显示，避免在旧
  位置闪一下。定位是 `src/window_place.go` 的纯函数（`placeWindowAtCursor` /
  `placeWindowInCenter`），窗口比工作区大时贴左上角。已经最大化的窗口唤出时保持最大化、不重摆
  （`showMainNeedsPlace`），最小化中的最大化窗口由 `Restore` 还原回最大化。
- 第二次启动由 `src/singleton_windows.go` 按安装目录互斥认出，直接 `SetWindowPos` 把已有窗口
  摆到 `--position` 指定的位置（未指定为指针处，`last` 不动）并聚焦，不需要进程间通信；
  `--silent` 与登录时的启动只退出。

## 全局快捷键

`launcher-settings.json` 的 `shortcut` 由 `src/shortcut.go` 在 `WhenReady` 里注册，改变时先解绑再注册，
失败则保留旧值并提示。录制用只读 `TextInput` + `OnTextKey`：普通键必须带 Ctrl/Alt/Super，
F1–F12 可单独用。按下时主窗口可见且聚焦就隐藏，否则 `showMainAtPreference`。测试要把
`registerShortcut` / `unregisterShortcut` 换成假函数——真注册需要 message loop。

## 开机自启动

设置 → 行为的开关调用 mygo 的 `App.SetOpenAtLogin`，Windows 上写用户的 Run 项，值名是
`mygo.json` 的 identifier（`com.canwdev.golauncher`），命令带 `--mygo-opened-at-login`。
开关状态不另存：打开设置窗口时用 `App.OpenAtLogin()` 读真实状态（任务管理器「启动」里的停用
会如实反映），`src/open_at_login.go` 的 `setOpenAtLogin` / `openAtLogin` 在测试里替换。

`--silent` 与登录启动都不显示窗口：`main` 用 `App.WasOpenedAtLogin()` 认出登录启动，窗口以
`Hidden` 创建，**不能注册 `OnReadyToShow`**——MyGo 对 `Hidden` 窗口也会触发它，在回调里
`showMainAt` 会把窗口弹出来。静默的二次启动（`--silent` 或登录）只退出，其他二次启动按
`--position` / 指针摆放已有窗口，所以窗口藏在后台也能唤出。mygo 在包初始化时就把登录参数从
`os.Args` 移除。卸载器只删除指向 `$INSTDIR` 的 Run 项，便携副本的注册项保留。

## 自动更新

`src/updates.go` 的 `useUpdater` 在 `App.Run` 前启用 MyGo 的原生更新插件；设置 → 关于 只在
`app.updates` 为真时显示更新项，测试用 `fakeUpdater` 替换包级函数（没启用时直接调用会 panic）。
启动约 10 秒后检查一次、之后每天一次，状态存在 MyGo 用户目录的 `updater.json`。
更新源 `src/updates_source.go` 用 `SetSource` 直接读 GitHub：正式版走 `releases/latest/download`，
测试版读 `releases.atom` 选最高版本再走 `releases/download/<tag>`，不走未登录 GitHub REST API
（每 IP 每小时 60 次，共享代理会 403）。

发布：推 `v<version>` 标签触发 CI 的 draft Release，两种架构各生成签名更新包，
`CHANGELOG.md` 必须有 `## <version>` 小节。流程与密钥见 `docs/UPDATES.md`。

## 托盘与后台运行

- 开关是 store 的 `background_on_close`（默认开）。关掉后不创建托盘，关窗即退出。
- `src/tray.go` 的 `syncTray` 按开关创建/销毁托盘；`handleClose` 在开关打开且不在退出流程时
  `PreventDefault` + `Hide`，否则关窗即退出并清掉残留托盘与设置窗口。关掉开关时若窗口正隐藏，
  先 `showMain` 再移除托盘。
- 「不在任务栏显示」（`tray_only`）用 `SkipTaskbar` + `DisableMinimize`，依赖托盘存在，所以
  后台关闭时禁用；它只去掉任务栏按钮，**Alt+Tab 里仍有窗口**。
- 托盘悬停提示只显示窗口标题，不带安装路径；`findMainWindow` 因此不按标题找窗口。
- 托盘右键菜单在打开时现场生成（`OnRightClick` → `SetMenu` → `PopUpMenu` → `SetMenu(nil)`），
  只在打开前按当前数据构建，不在启动/改名/数据变化时维护。托盘菜单把页面都放在「启动」一个
  子菜单下（设置了窗口标题时用标题作子菜单名），页面是条目的子菜单，点击条目启动单个条目。MyGo 没有子菜单懒加载接口，所以打开时
  仍会构建整棵树；Linux 的 AppIndicator 收不到点击，仍是在 `syncTray` 里直接 `SetMenu`。

## Win32 回调

`syscall.NewCallback` 占的是 Go 运行时回调表里的**一个永久槽位**，表大小 2000，没有归还的
API。所以回调必须做成包级变量（`src/running_windows.go` 的 `enumWindowsCallback` /
`enumChildCallback`），每次枚举复用，状态走包级变量（`windowScanNow` / `childScanNow`，各带
一把锁）。**别在函数里现建回调**——`listRunningWindows` 每打开一次窗口选择器就跑一次，两千次
就把进程打死在 `too many callback functions` 上。`TestListRunningWindowsKeepsOneCallback`
跑满 2100 轮看着这条（`-short` 下跳过）。

## 数据

- 都在 `mygo-launcher-data/`，位置由 `src/data_root.go` 决定：安装版在
  `%LOCALAPPDATA%\MyGo Launcher\`（按卸载项的 `InstallLocation` 判断），便携版和开发构建在 exe
  旁。旧版留在安装目录的数据由 `migrateDataDir` 首次启动迁走，卸载器默认保留用户数据。
- 内容：`launcher-data.json`（`version` 2 / `apps` / `categories`，不含设置；条目的 id 就是
  `apps` 的键，文件里不再重复写 `guid`）、`launcher-settings.json`（`settings` 下平铺所有行为与
  窗口设置）、`window-state.json`（仅主窗口几何）、`cached-icons/`、`custom-icons/`、
  `session-YYYYMMDD-HHMMSS.log`（仅崩溃或卡死时留下；旧的 `crash-` 时间戳日志启动时改名）。
- **旧文件自动升级**（`src/storage_migrate.go`，启动时在 `prepareDataBase` 后运行）：
  `go-launcher-data.json` 与 `ui-state.json` 自动改成新文件并删除；新文件已存在时不覆盖，只有
  对应新文件都写成功后才删旧数据文件。损坏的旧数据/偏好文件改名为 `.corrupt-<时间戳>` 留底；
  卸载器仍按原样处理数据目录。
- **崩溃日志**（`src/crash_log.go`）：`WhenReady` 里调用 `installCrashLog`，用
  `debug.SetCrashOutput` 指向本次运行的数据目录 `session-YYYYMMDD-HHMMSS.log`（旧的 `crash-` 时间戳日志先改名），覆盖 MyGo 默认的用户日志目录（dev 也会写）；
  正常退出时 `discardEmptyCrashLog` 删掉空文件，只有崩溃或卡死写入过内容才保留；
  未处理 panic / 致命错误由 Go 运行时追加。主窗口卡死由 `startHangWatch` 每 2 秒用
  `IsHungAppWindow` 轮询本进程窗口，连续 3 次（约 6 秒）才判定，写时间戳、版本和全部 goroutine
  栈，同一次卡死只写一次；文件超过 1 MB 时清空后留下新的一份。
- 数据经 `App.save` → `writeStoreAtomic`，设置经 `App.writeSettings` → `writeSettingsAtomic`，各自
  记录指纹；监听器（`src/store_watch.go`）监视数据目录里的这两个 JSON（目录监视，忽略其余文件），
  据此区分自己的写入和手工编辑。数据页的「刷新」按钮已删除，手改 JSON 自动应用。
- **格式版本**在数据文件的 `version` 字段（`storeVersion`，目前 2），每次写入都带；没有这个字段
  的文件读成 0，旧版在升级时迁移。改动字段含义、删字段或拆分存储时递增版本。
- **设置项**：`Settings` 是行为设置与窗口偏好的合并结构，`launcher-settings.json` 把它平铺写在
  `settings` 下；`parseSettings` 从默认值开始读，缺键取默认、显式 `false` 保持关闭，随后做取值校验。
  `storedSettings` 只留给旧数据文件升级时读取旧的五个行为键。新增设置项加在 `Settings` 的 JSON 字段里。
- 非法 JSON 的两条路径不同：运行中手改到一半，`reloadStoreIfChanged` / `reloadSettingsIfChanged`
  返回 `storeReloadInvalid`，保留当前状态并弹提示；**启动时**遇到非法数据 JSON，`loadStore` 调
  `quarantineStore` 把文件改名为 `launcher-data.json.corrupt-<时间戳>`（改名失败则复制留底），
  再以默认 store 启动，不提示——原来的字节留在数据目录里，之后的保存只写新文件。
- 条目路径相对 `absBase`（除非开了「新条目使用绝对路径」），图标路径**始终**相对数据文件夹，
  `convertItemPaths` 不转换图标路径。
- 「转为便携」（`toStoredPath`）：数据目录内是普通相对路径，落在已知用户目录时用最长匹配的
  `%APPDATA%` 这类变量，其余相对 `absBase`。`expandPath` 展开变量，字段里保留原样。
- 启动 `.exe` 用 `CreateProcessW` + `CreateEnvironmentBlock` 取当前环境，所以用户之后改的环境
  变量对新进程立即生效；`.bat` / 提权 / shell 目标仍走 `ShellExecuteEx`。
- `CreateEnvironmentBlock` 只按注册表拼环境，**不带 `USERNAME` / `USERDOMAIN` 这类登录会话变量**
  （它们由 Windows 在登录时放进环境，不落注册表）。`withSessionEnv` 补这两项：先取启动器自己的
  副本，没有再从 `USERPROFILE` 推 `USERNAME`。少了 `USERNAME`，捆绑 Python 的程序会在
  `getpass.getuser()` 里退到 Unix 才有的 `pwd` 模块，启动即崩（Anki 就是这样，报
  `ModuleNotFoundError: No module named 'pwd'`）。新增会话变量也走这里，别在启动处另拼环境块。
- 计时器默认关闭，只在开启时跟踪可执行程序（`startTracked`）；关闭时清空 `running`、不结束
  进程、不画时长。`timeableItem` 按扩展名判断，不读磁盘。
- 可用性检查把缺失条目记在内存 `App.missing`（不写 store），网格据此置灰。

## 从 CLaunch 迁移

`src/claunch.go` 只读 `CLaunch.ini`（UTF-16LE 或 UTF-8）：`[Page###]` 变成页面，`[SubMenu###]`
在父按钮位置展开，`Type` 映射见 `docs/MIGRATION.md`；`IconIndex` 无法还原。shell 目标
（`ms-settings:`、`shell:AppsFolder\…`、`::{GUID}`）由 `isShellTarget` 识别，路径函数不改写
它们。入口在设置 → 数据，文件对话框在 goroutine 上跑。

## 测试界面

`src/view_test.go` 用 `ui.NewTester` 无头驱动真实视图：

- 先 `tt.SetFocused(true)`，否则第一次点击只聚焦；测试结束时 `tt.Close()`——同一个 view 上
  留下两棵树时，消息条会被先建的那棵取走。
- 弹出菜单画在窗口内，按普通元素点击；`Tester.Menu()` 只用于原生系统菜单。
- **`v.refresh()` 是同步重建**（Dynamic 的 effect 当场跑），但**布局要等一帧**：刚建出来的元素
  没有框，`Click` 会点到别处。所以「重建 → Frame → 点」三步不能省；`Click`/`Key`/`Type`
  自己结尾跑一帧，只重建不点的那种中间态则要显式 `tt.Frame()`。
- **测试直接改 store/prefs 之后要 `v.refresh()`**（设置窗口的树用 `v.refreshSettings()`，或
  调用 `app.refresh()` 两者都刷）：选图、加槽位、加页面、改更新状态都是结构或 build 时才读的
  值，不 refresh 就不会出现在树上（`TestViewFolderPanelExplains`、`TestWheelShiftSwapsPagesAndScroll`、
  `TestSettingsUpdates` 都守着这条）。
- 状态已经是信号的（`v.editIcon`、`v.runtimeMinutes`、`v.searchQuery`、各 `*Open`）用
  `.Set(…)` 写、`.Peek()` 读，不要再写普通字段。
- `Tester` 的 1.0 写法：`Access`→`AccessNamed`、`Move`→`MoveTo`、`ClickAt`/`Press`/`Release`/
  `Scroll`/`Wheel`/`Touch` 收 `ui.Point`、`SetSize`→`Resize`；手指事件用 helper
  `fingerDown/Move/Up/Cancel`（原始 `Tester.Touch` 加 `Tester.FingerDown/Move/Up/Cancel`），
  只发 `Touch` 到不了 MyGo 的触摸引擎。滚轮滚动的测试在点击被滚到的控件前先
  `for tt.Animating() { tt.Frame() }` 再补一帧。
- 输入框的 placeholder 不进 `Texts()`，要读无障碍树（`AccessByRole(ui.RoleTextField, "")` 的
  `Placeholder`）；label 与控件同名时用 `AccessNamed`。
- 拖动用 `PressButton` / `MoveTo` / `ReleaseButton`（或 `Drag`）；`tt.Type` 是追加。
- 设置窗口单独测（`newTestSettings` + `openSettingsPage`）。不要在测试里点主题，`SetSource`
  会阻塞；要测明暗就直接改 `v.prefs.Theme` 再 `v.refresh()`（view 的 build 会把主题按偏好设给
  窗口），强调色可以点色板上的成员名。
- 更新插件、全局快捷键、`openEntryFile` 都要在测试里替换。
- `newTestApp` 把 `absBase` 指向临时目录，测试不碰真实数据。
- 测试默认英语，要测中文用 `tt.SetLocale("zh-Hans")`，不要点语言控件（会落盘）。

## 变更日志

`CHANGELOG.md` 只记用户能感知的变化，一事一条，最新在上；分组按需出现
（`破坏性变更` / `界面` / `功能` / `修复` / `工程`），`工程` 只放影响构建、打包、测试的内容，
内部重构不记。每条以粗体标签开头（`- **运行时**：……`），不列文件名。版本号要在 `mygo.json`
的 `version` 和 `src/version.go` 的 `appVersion` 两处一致。

## Git

提交信息不要添加 `Co-authored-by` trailer，提交只属于仓库作者本人。

## 目录结构

| 路径 | 作用 |
| --- | --- |
| `mygo.json` | 应用名、标识、版本、入口包 `./src`、输出目录、更新公钥 |
| `src/main.go` | 单实例、`WindowOptions`、`ui.View(v.view)`、文件拖入、store 监听 |
| `src/app.go` | `App`：store、运行中的进程、启动/停止、图标、toast、`dispatch`、设置窗口 |
| `src/store.go` / `src/store_watch.go` | 数据文件与结构、原子写入、文件监听与重载 |
| `src/theme.go` / `src/ui_kit.go` | 调色板与强调色；共享控件（图标按钮、分段控件） |
| `src/view*.go` | 界面各块：入口、顶栏、页面胶囊、卷轴、网格、条目、键盘、对话框、搜索、文件夹面板、设置、外观、添加面板 |
| `src/items.go` / `src/commands.go` | 页面与条目操作；菜单和按钮实际执行的动作 |
| `src/background.go` / `src/view_background.go` | 背景图归一化、解码缓存与整窗绘制 |
| `src/icons*.go` / `src/icon_extract_*.go` / `src/icon_pick_*.go` | 条目与窗口图标、图标资源提取、系统图标选择器 |
| `src/app_icon.go` | 按强调色与主题合成窗口和托盘图标 |
| `src/special_items_*.go` / `src/recycle_bin_windows.go` | 特殊条目注册表；回收站状态、清空与图标刷新 |
| `src/shell_actions_*.go` | 文件与 shell 位置的「属性」和原生系统菜单 |
| `src/running_*.go` / `src/system_locations_*.go` | 枚举运行中的窗口；系统位置列表 |
| `src/tray.go` | 托盘图标、菜单，以及关闭窗口时隐藏到托盘的拦截 |
| `src/store.go` / `src/storage_migrate.go` | 数据文件与结构、原子写入、旧数据文件和 ui-state.json 升级 |
| `src/ui_state.go` / `src/window_state_store.go` | `launcher-settings.json` 设置；`window-state.json` 主窗口几何 |
| `src/window_place.go` / `src/window_opacity.go` | 窗口位置（指针、屏幕中央、上次）与窗口透明度 |
| `src/launch_*.go` / `src/lnk_*.go` / `src/singleton_*.go` / `src/open_dialog_*.go` | 进程启动与提权、`.lnk` / `.url` 解析、按安装目录单实例、添加文件的打开对话框 |
| `src/claunch.go` / `src/utils.go` / `src/version.go` | CLaunch 迁移；路径与时长辅助；`appVersion` |
| `src/updates.go` / `src/shortcut.go` / `src/data_root*.go` | 更新插件、全局快捷键、数据目录选择与迁移 |
| `installer/installer.nsh` | 安装器钩子：搬走旧版残留数据，卸载时询问是否删除 |
| `locales/` | `en.json` / `zh-Hans.json` 与生成的 `catalog_gen.go` |
| `docs/` | `ICON.md`、`UPDATES.md`、`MIGRATION.md`、`TOUCH.md`、`TODO.md`、截图与图标脚本 |
| `resources/` | 应用图标源文件，`resources.go` 嵌入二进制供托盘使用 |

没有前端：新增一个操作意味着在 `view` 或 `App` 上加方法，再从菜单或按钮调用。
