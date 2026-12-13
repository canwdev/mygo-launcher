# 交接：MyGo 1.0 迁移（分支 `mygo-1.0`）

写于 2026-12-12。这份文档同时是背景、现状和重写计划（原先分开的 `docs/MIGRATION-1.0.md`
已并入这里）。

> **状态（2026-12-13 补记）：B0–B7 已完成，分支已并入 `master`。** 下面是写文档那一刻的现状，
> 保留下来当记录；与今天的差异见本节末尾的「落地后的偏差」。今天的事实是：`go test ./src`
> **210 通过 / 1 跳过（211 个顶层用例）**，`gofmt`、`go vet`、`i18n check`、`go mod tidy -diff`、
> Linux 桩编译全绿；交互路径（选中、悬停、手指拖动）仍是 0 次重建、0–2 次分配。
>
> 落地后的偏差（照本文施工会踩的地方）：
>
> - 本文的「149 通过 / 40 失败」是 panic 截断后的计数，整包是 210/211（B6 补了 `TestAnchorOf`）；
>   逐个见 B5/B6 的验收列。
> - 本文的 ns/op 是在另一台机器上量的，与本机差约 2.6 倍；`allocs` 一致，跨机只比 allocs。
> - **`Tester.Click` 会先发一次指针移动**，所以 `pointerX/Y` 在点击时是新鲜的；B6 说的「锚点
>   只能落到 pointerX/Y，Click 不产生移动」不成立。文件夹面板改成「指针还在格子里就用它，不在
>   就用 `cellRect` 的中心」（`anchorOf`），两条路都对。
> - **`Window.Invalidate` 在 1.0 只重画、不跑视图**：`App.refresh` 原来在有窗口时什么都不建，
>   消息条、运行中的高亮都不会出现。B7 改成 `win.Update(func(){ view.refresh() })`，
>   无窗口（测试）仍直接建。
> - 两条「toast 要说清原因」的断言原来读 `app.takeMessages()`，而消息条在建树时就被
>   `showMessages` 取走了：改读主窗口屏上的那条 toast。另外，同一个 view 上留两棵 Tester 的树时
>   消息条会被先建的那棵取走，换 Tester 前要 `tt.Close()`。
> - 对话框、设置、搜索的草稿现在是 `view` 里建一次的信号（B5/B6），不再是普通字段；测试改这些
>   值时用 `.Set(…)`/`.Peek()`。直接改 store/prefs 仍要 `v.refresh()`（坑 9）。

当天改过一次方向：先前是「用 `rev` 信号把整棵树重建一遍」的过渡写法，现在改为**按 1.0 的
信号模型重写界面层**，计划是下面的 B0–B7。

- 过渡写法拿到的：能编译、能运行、149 个用例通过、空闲帧零成本。
- 过渡写法没拿到的：**改一处只更新一处**。一次悬停、一次选中、时长出现，都是整棵树重建
  （数字见下）。这既是 1.0 存在的理由，也是剩下 40 个失败的共同根因（重建即重置）。
- 新计划：`refresh()` 的语义收窄到「结构变了」，细节一律走绑定；网格和胶囊用 `ui.For`
  保住行的身份；几何自己算，不再从元素反读。

## 一句话状态

界面层已迁到 1.0 API，`gofmt`、`go vet`、`i18n check`、`go mod tidy -diff`、Linux 桩编译全绿；
`go test ./src` = **149 通过 / 40 失败 / 1 跳过**（190 个顶层用例，跳过的是要
`MYGO_WINDOW_STRESS=1` 的压力用例）。`TestWindowPickerAddsProgram` 还会 panic（见 B6）。

版本已升到 **0.3.0**（`mygo.json` 的 `version` 与 `src/version.go` 的 `appVersion`），B0–B7 都在这条
版本线上做；`master` 仍是应用 `0.2.10` + MyGo `v0.11.1`，构建与测试全绿，随时可发布、可回退。

**成本基线**（`go test ./src -run=^$ -bench Benchmark -benchmem`，i7-1165G7，beta.9）：

| 场景 | ns/op | B/op | allocs/op |
|---|---|---|---|
| 空闲帧，75 项 `BenchmarkFrame75` | 5 950 | 0 | 0 |
| 一次 `refresh()`，75 项 `BenchmarkRefresh75` | 3 724 410 | 1 029 092 | 7 144 |
| 一次 `refresh()`，200 项 `BenchmarkRefresh200` | 9 164 480 | 2 679 434 | 18 643 |

折算下来**每格约 45 µs、约 95 次分配**。也就是说 200 项时，指针停到一个格子上（今天还是
`refresh()`）就是一次 9 ms 的重建。这份数字是后面每一块的验收尺子，不是参考值。

```sh
git log --oneline -6            # 分支上的迁移提交
go build -o build ./src         # 只编译，不要在根目录 go build ./...
go vet ./src
go test ./src                   # 现在：149 通过、40 失败
go test ./src -run TestFingerHold -v          # 单挑一组
go test ./src -run=^$ -bench 'Frame|Refresh' -benchmem -benchtime=10x
go tool mygo dev                # 冒烟：窗口、切页、启动、右键菜单、设置窗口
```

## 0.x 与 1.0 的差别（为什么这不是一次依赖升级）

`go.mod` 指向 `github.com/egoist/mygo v1.0.0-beta.9`。1.0 把 `ui` 从「每帧重建的即时模式」
换成了「保留式 + 信号」：

| 0.x（本项目的旧写法） | 1.0 |
|---|---|
| `func(c *ui.Context)` 每帧整棵树重建 | `func()` 只跑一次，只有绑定了信号的属性会更新 |
| `v.refresh()` 让下一帧重新构建 | 改信号，读它的属性自己更新 |
| 普通字段读出来的值当帧有效 | 普通字段只在构建时读一次，之后不再看 |
| `el.Hovered()` / `Pressed()` 当帧轮询 | `s.Hover(…)` / `s.Pressed(…)` 样式状态 |
| `ui.Handle` 保留跨帧身份 | 元素本身留在树上；`.Ref(&el)` 取到它 |
| `c.MeasureText` | `ui.ShapeText(str, style, width)` |
| `HandleInput` 一个回调处理所有输入 | `OnPointer` / `OnKey` / `OnScroll` / `OnTouch` / `OnPinch` |

所以 `src/view*.go` 这一层（约 9k 行）的**构建模型**变了，`src/view_test.go` 等（约 3k 行）用的
`ui.Tester` API 也变了（新写法见「坑」第 10 条）。

`go tool mygo migrate-ui -write ./src` 已经把能机械替换的部分做完了（25 个文件）：`c` 参数、
链式样式改属性、`ui.Color` → `style.Color`、`Clicked()` → `OnClick`、`ui.Scroll` →
`ui.ScrollView`、`plugins/updater/native` 并入 `plugins/updater` 等。它留下 357 处
`// TODO(mygo 1.0)`，是必须做判断的地方；现在剩 153 处（见 B7）。

## 决定的依据

`ui.Dynamic` 是 1.0 官方支持的写法（`ui/flow.go:133` 的注释明说「for a part of a view easier
written with plain if and for over signals than with Show and For」），所以现在这套不是脚手架，
是**粗粒度 Dynamic**。它只在两处不够 1.0：

1. **粒度是整棵树**：`rev` 一变，网格、图标、菜单闭包、无障碍树全部重建。
2. **该绑定的细节在用重建表达**：选中、悬停、时长、拖拽指示、格子位置（`touchCells`）都靠
   「重新构建一遍」出现或消失，于是新元素的 `Bounds()` 是零、按键焦点被换掉、拖动身份丢失
   ——40 个失败里 20 多个是这一类。

于是计划的目标形态就是把这两处收窄，而不是推倒重来：**不从 `master` 重开分支**（那会丢掉
149 个通过的用例当护栏、丢掉 `ui.Tester` 的适配和 `migrate-ui` 的 25 文件产物，然后在不能
编译的分支上待好几天），而是在本分支上**一块一块**改成信号式。

## 目标形态：五条铁律

1. **`refresh()` 只表示「结构变了」**：换页、槽位增删、集合重排、对话框开合、主题/强调色。
   选中、悬停、时长、拖拽指示、消息条一概不走它。
2. **集合用 `ui.For`，条件用 `ui.Show`，可见性用 `Hidden(func() bool)`**。`For` 的键取槽位
   下标，行在重排之间保住身份（MyGo 会把留在键上的行「移到条目的新位置」），拖动因此不会
   因为一次重排而断掉。
3. **状态住进 `view` 的信号，一次建好**：控件吃这些信号；不再在每次 build 里 `NewSignal` 再
   包一层（`bindStr` 那套的 Signal 每次重建都换身份，输入框的 caret、输入法组合串、滚动位置
   都跟着换）。
4. **几何自己算，不从元素反读**：格子矩形 = `gridMargin` + `gridCols` + `cellWidth/Height`
   + `gridScroll.Y()`；胶囊矩形 = 缓存量过的宽度 + 条上滚动位置。`Bounds()` 在新元素上是零，
   这是「触屏落点找不到格子」的根因。
5. **块内不混模型**：一块要么全信号、要么整块留在 `Dynamic` 里，跨块之间只有一个重建边界。
   现在这 40 个失败全出在「半保留半重建」上。

## 1.0 的 API 对应（施工时查）

| 要做的 | 1.0 里的写法 |
|---|---|
| 会变的状态 | `*ui.Signal[T]`：`.Get()`（订阅）、`.Peek()`（不订阅）；跨帧跟随即 `ui.Watch(get, apply)` |
| 集合 | `ui.For(items, key, row)`；要按 store 绑定的项用 `ui.ForStore(items, key, row)`（行给 `*ui.Store[T]`） |
| 条件 / 可见性 | `ui.Show(cond, then, otherwise…)` 增删元素；只隐藏用 `el.Hidden(func() bool)`（`ui/engine.go:1597`），元素留在树上 |
| 整段重算 | `ui.Dynamic(fn)`；只跟一个键用 `ui.DynamicOn(key, fn)` |
| 只跟一个属性 | `Text`/`Background`/`TextColor`/`Opacity`/`Width` 等都收 `func()` 或信号（`StringValue`/`ColorValue`/`NumberValue`） |
| 悬停与按下 | `s.Hover(...)`、`s.Pressed(...)`、`el.OnHover(func(bool))`；没有 `Hovered()`/`Pressed()` |
| 量文本 | `ui.ShapeText(str, attrs, width)` |
| 滚动 | `st := ui.NewScrollState()` + `.TrackScroll(st)`；`st.X()`/`Y()`/`MaxY()`、`st.ScrollTo(x, y)`（末尾 `math.MaxFloat32`）；**零值不可用** |
| 输入 | `OnPointer`（`ui.PointerEvent`）、`OnKey`、`OnScroll`（`DX`/`DY`/`Precise`/`Momentum`/`Mods`/`X`/`Y`）、`OnTouch`、`OnPinch` |
| 拖放 | 源 `el.Drag(v)`；收 `el.OnDrop(func(v T, at ui.Point))`、`el.OnDragOver(func(v T, over bool))`、`OnFileDrop`、`OnFileDragOver` |
| 对话框与弹出层 | `ui.Dialog(open *Signal[bool], fn)`、`ui.Popover(anchor, open, fn, place…)`、`ui.AttachTo(target, place, fn)`、`ui.AlertDialog(…)` |
| 键盘 | `ui.Shortcut`（窗口级，不依赖焦点）；录制要 `OnKey`，`OnTextKey` 收不到功能键 |
| 图片 | `ui.Image(func() ui.ImageSource { return src })`；`Grayscale` 在 `Style` 之前 |
| 窗口信息 | `c.Size()`/`c.Vibrancy()`/`c.Locale()` 是 `Reader`：`.Get()` 订阅、`.Peek()` 不订阅 |

## 重写顺序 B0–B7

| 块 | 文件 | 做什么 | 验收（用例） |
|---|---|---|---|
| B0 | `view_bench_test.go` | 尺子：`BenchmarkRefresh75/200` 已落；B2/B3 各自再加交互基准 | 数字与上表可比 |
| B1 | `view.go`、`view_header.go`、`view_tabs.go` | 收窄骨架：`rev` 只表示结构，`refresh()` 的调用点逐个审 | 切页、启动、右键菜单、设置窗口冒烟 |
| B2 | `view_grid.go`、`view_item.go`、`view_touch.go`（落点） | 网格 `ui.For` + 选中/悬停/时长/拖拽指示全绑定 + 格子矩形改算 | 9 个拖放用例、3 个时长用例、`TestHoverChoosesAndArrowsContinue` |
| B3 | `view_tabs.go` | 胶囊 `ui.For`、悬停计时、胶囊拖动、`tabRects` 改算 | `TestViewDragsItemToTab`、`TestViewDragOverTabShowsIt`、`TestViewDragHidesOtherPages`、`TestViewDropsItemInAnotherPage`、`TestWheelOverTabsKeepsPage` |
| B4 | `view_touch.go` | 手势机状态进信号，`onTouch` 不再 `refresh()`；拖动副本 `ui.Overlay` 绑信号 | 10 个 `TestFinger*` |
| B5 | `view_dialogs.go`、`view_settings.go`、`view_appearance.go`、`shortcut.go`、`ui_bindings.go` | 草稿字段 → 长期信号；开关写信号并回滚；快捷键录制改 `OnKey`；灰度/可见性绑定 | 设置 5 例、图标 3 例、`TestDialogsFitNarrowWindow`、`TestViewRuntimeDialogAdjustsByHour` |
| B6 | `view_folder.go`、`view_search.go`、`view_window_picker.go`、`view_menu.go` | 面板锚点与定位改算；`pickerScroll` 改 `NewScrollState()` | `TestViewFolderPanelListsContents`、`TestViewFolderPanelExplains`、`TestWindowPickerAddsProgram`、`TestViewSearch` |
| B7 | 全仓 | 删 153 条过时 `TODO(mygo 1.0)`、重写 `AGENTS.md` 界面节、合回 `master` | 全绿 + `gofmt`/`vet`/`i18n check` |

每块结束都要：`go build ./src && go vet ./src && go test ./src`，跑一遍基准，然后单独提交。

### B0 尺子

`BenchmarkRefresh*` 量的是「整棵树重建」的价，它衡量的是 B1 之后的**结构变化**成本，不再
衡量悬停与选中。所以每块落地时再加一条**交互基准**，让「改了是指数掉下来」可验证：

- B2：`BenchmarkSelect75`——设选中信号 + `Frame()`，目标 0 分配、< 50 µs（今天是 3.7 ms / 7144）。
- B2：`BenchmarkHover75`——指针进格子（`OnHover` 那条）+ `Frame()`，同上。
- B4：`BenchmarkTouchMove`——按住后拖一格，量一次 `OnTouch` 的 `refresh()` 次数（目标 0）。

### B1 骨架收窄

- `view.rev` 改名为「结构版本」，注释写清它管什么：`App.store` 换了、页面增删、槽位增删、
  集合重排、对话框开合。其余一切都不许 `refresh()`。
- `build()` 里逐个审 `c.Size().Get()`、`c.Vibrancy().Get()`、`c.Locale()`：这三处读会订阅，
  窗口尺寸/材质变化重建整棵树可以接受（布局本来就变了），但**在交互里会变的值不许在
  `build()` 里读**——要么 `Peek()` 进字段，要么绑成属性。
- `v.states = v.app.state()`、`v.pal`、`v.material` 这类每帧派生的字段保留，它们读的是普通
  字段或已 Peek 的值，不订阅。
- 这一步不改界面表现，只为后面两块腾出干净的边界。

### B2 网格（最大块，收益也最大）

1. **行身份**：`For` 的键只拿 item，所以要下标就得把槽位包一层。

   ```go
   type slotRef struct { i int; guid *string }   // guid 为 nil 就是空白
   ui.For(func() []slotRef { return v.slotsOf(tab) },
          func(s slotRef) int { return s.i },
          func(s slotRef) { v.gridCell(tab, s.i, s.guid, m) })
   ```

   键取**槽位下标**（格子是位置，空白也要有行）；行内读 `s.guid` 建卡片。重排后 `For` 把
   留下的行挪到新位置，拖动中的按下不会丢。
2. **选中**：`v.sel *ui.Signal[cellKey]`（`newView` 里建一次）。卡片的选中底色**用一个绝对
   定位的子层 + `Hidden(func() bool)`**，别直接给卡片绑 `s.Background(func() Color)`——空
   `Color` 在绑定里的语义要先验一次，这层子层没这个风险。`keySelTab/keySel` 退成读信号的
   访问器，键盘导航照旧读它。
3. **悬停**：视觉交给 `s.Hover(p.hover)`；`OnHover` 只写 `v.hover *ui.Signal[cellKey]`，**不
   `refresh()`**（踩过：悬停重建会把右键的按下弄丢）。时长字段、键盘互斥都读这个信号。
4. **时长**：`v.runtimeField(...).Hidden(func() bool { return !show })`，`show` 由
   `v.hover.Get() == key`、`st.Running`、`AutoTime` 在闭包里算。`Hidden` 收 `BoolValue`
   （`ui/engine.go:1597`），元素留在树上，拖放半区的 ID 与顺序不变。
5. **拖拽指示**：`v.dragMark *ui.Signal[dragMark{tab, slot, after}]`（`OnDragOver` 只写它）、
   `v.dragSource *ui.Signal[dragSource{guid}]`（`OnDragging` 只写它，`LiveOpacity(0.4)` 换
   `s.Opacity(func() float64)`）。插入线按信号画，不再靠重建。
6. **落点不读 `Bounds()`**：`OnDrop` 的 `at.X > b.W/2` 改成拿 `v.cellRect(pv, slot, m)` 判前后。
   同一个函数供触屏的 `touchDropAt`/`touchGrabAt` 用，`noteTouchCell`/`touchCells` 删除。
7. **菜单保持惰性**：`contextMenu` 收函数、`Popup` 打开时才建，这条已经对了，别动。

验收：`TestViewDropsBesideTarget`、`TestViewGridDragReorders`、`TestViewDropsItemOnBlank`、
`TestViewBlankLightsOnlyForDrops`、`TestViewDragsBlankCell`、`TestViewGridShowsRuntimeOnHover`、
`TestViewRuntimeFieldIsClickable`、`TestViewHidesRuntimeForNonPrograms`、
`TestHoverChoosesAndArrowsContinue`。

### B3 胶囊条

- `ui.For(func() []CategoryNode`, 键 `GUID`, 行=胶囊)；悬停 200 ms 切页的计时不动，但「指针
  停在胶囊上」用信号而不是重建。
- `tabRects` 改算：胶囊宽度量一次缓存（`ui.ShapeText`），位置 = 条上 `navScroll.X()` 累加；
  不再「上一帧的矩形」。`touchChipDropAt`、`centerNav`、`TestFingerOnChipKeepsThePage` 都受益。
- 胶囊拖动（鼠标的 `Drag` 与手指的 `touchGrabChip`）写同一个 `v.dragMark`，落点都按算出来的
  中线判断。

### B4 触屏手势

- `touchState`、`touchGrab`、`touchDrag` 进信号（或一个 `*ui.Signal[touchGrabber]` 结构体），
  `onTouch` 里**不调 `refresh()`**；`endTouch` 只写信号。
- 按住武装的计时仍用 `c.After(touchHold, fn)`，但闭包里要检查 `grab := v.touchGrabAt(x, y)`
  ——B2 之后它算的是真矩形，不会再落空。
- 拖动的副本（`touchPreview`）由 `ui.Show`/信号绑的 `ui.Overlay` 画，位置绑 `drag.x/y` 的信号。
- 「精确滚动切页要等下一帧」（`turnPendingPage`）保持原样，它已经是 `OnScroll` 的时序问题，
  与重建无关。

### B5 对话框与设置

- `ui_bindings.go` 的 `bindStr`/`bindBool`/`bindInt`/`bindFloat` 退成「草稿信号住在 view 里、
  控件直接吃」：`v.draftName *ui.Signal[string]`，打开对话框时 `Set` 一次，提交时读 `Peek()`。
- `switchTo` 失败要回滚：`TestViewSettingsKeepsOpenAtLoginOnFailure` 现在是「写了字段、信号
  没回写」。改成写信号 → 失败时把信号 `Set` 回原值。
- 快捷键录制（`shortcut.go`）改 `OnKey`：`OnTextKey` 收不到 F1 这类功能键。
- 设置里条件出现的行（更新器那几行、`v.app.updates` 为真才有）用 `ui.Show`，别靠 `if` 在建树
  时决定——否则得整块重建才出现。

### B6 面板

- `pickerScroll` 是零值 `ui.ScrollState`，`TrackScroll` 写它未初始化的内部 `Signal` 直接 panic
  （`ui/scrollstate.go:210`）。改成 `pickerScroll *ui.ScrollState` + `NewScrollState()`。
- 文件夹面板与窗口选择器用 `ui.AttachTo(anchor, ui.Placement{...})` 时，锚点要真存在：面板
  挂在条目的格子上，而 `v.pointerX/Y` 只在指针移动时更新，`Tester.Click` 不产生移动 →
  打开时用锚点格子的矩形中心兜底，不要直接用 `pointerX/Y`。
- `TestViewSearch` 的占位符只进无障碍名（`AccessNamed`），不进 `Texts()`：改测试去读无障碍名，
  比给输入框塞可见文本更接近 1.0 的意图。

### B7 收尾

- 删掉 153 条 `// TODO(mygo 1.0)`：绝大多数是「样式属性只能设一次」「这个 if 只跑一次」的旧
  提示，在信号模型下不成立。**别照着它改**。
- 重写 `AGENTS.md` 的「界面」整节：现在写的「窗口每一帧都从状态重新构建」「`HandleInput`」
  「`Hovered()`」都不成立了，要改成 B1–B4 的模型（信号、`For`、`Hidden(func)`、几何自己算）。
- `README.md`/`README-en.md` 若不提模型则不动；讲界面模型的地方要同步。
- 合并回 `master`。

## 反模式（会把这些失败重新造出来）

- 在 `build()` 里读「交互中会变」的值：会订阅，于是每次改都重建整棵树。
- 用 `refresh()` 表达「样式变了」：那是绑定的活。判据很简单——这次变化改的是**有哪些元素**，
  还是**元素的某个属性**？后者永远不 `refresh()`。
- 用 `Hidden(!x)` 传常量、指望下一次重建翻过来：要么传 `func() bool`，要么 `ui.Show`。
- 从 `Bounds()` 反读几何：新元素是零。唯一例外是「本帧已经量过」的地方（`keySelX/Y` 那种）。
- 在 build 里 `NewSignal` 再交给控件：信号每次换身份，控件跟着换（输入法、caret、滚动位置）。
- 在 `For` 的行里建菜单/闭包并每帧新建一整套：`contextMenu` 的惰性函数保持不变。

## 仍然有效的坑（换个人会再踩一遍）

1. **悬停不要 `refresh()`**：重建会把「右键按下」弄丢，菜单再也开不出来。
2. **`applyPalette` 不能在 `build()` 里跑**：它会 `c.SetTheme`，而 build 订阅主题 → 「effects
   keep waking each other」panic。现在在 `view()` 里调一次。
3. **对话框的 open 必须是长期存在的信号**：每次 build 新建 `ui.NewSignal(true)` 传给它，对话框
   不显示。
4. **控件专有的方法要在 `Label`/`Style` 之前**：`Label`/`Style` 返回 `ui.Element`，之后
   `OnSubmit`/`Placeholder`/`ReadOnly` 就没了。
5. **`TrackScroll(nil)` 会 panic，零值 `ui.ScrollState` 也会**：滚动状态懒创建，且必须是
   `ui.NewScrollState()`（见 B6 的 picker）。
6. **`ui.Image` 不收 `ui.ImageSource` 接口值**：写 `ui.Image(func() ui.ImageSource { return src })`；
   `Grayscale` 要在 `Style` 之前。
7. **平台把手指的移动只发成滚动**：`OnTouch` 基本只给 Began/Ended，移动位置从 `OnScroll` 读。
   `docs/TOUCH.md` 的结论仍然成立。
8. **`c.Size()`/`c.Vibrancy()` 返回 `ui.Reader`**：`.Get()` 取（在 build 里取会订阅）、
   `.Peek()` 不订阅。
9. **测试直接改 `store`/`prefs` 后必须 `v.refresh()`**：已经批量补过，新测试同理。B2 之后
   改槽位仍要 refresh（结构变了），改选中/悬停不该再有这个要求。
10. **Tester 的 1.0 写法**：`Access`→`AccessNamed`；`Move`→`MoveTo`；`ClickAt`/`Press`/
    `Release`/`Scroll`/`Wheel`/`Touch*` 收 `ui.Point`；`SetSize`→`Resize`；
    `TouchDown/Move/Up`→`Touch(id, ui.TouchBegan/Moved/Ended, p)`；`TouchCancel`→`FingerCancel()`；
    `NewTester` 的尺寸是 `float32`。别用 `Tester.FingerDown`（会给整个测试进程开移动端触摸路径）。
11. **`Bounds()` 是上一帧的框**（对已经布局过的元素）。新造的元素是零。别用它算落点。

## 不做的事

- **不从 `master` 重开分支重写全量**：会丢掉 149 个通过的用例、Tester 适配和 `migrate-ui` 产物，
  然后在不能编译的分支上待几天。同样到终点，代价高一个数量级。
- **不把 `Dynamic` 拆成一条条 `For`/`Show` 的保留式重写**：整棵 9k 行不要一次动；一次动一块。
- **不在 `.winc/` 里提交东西**：那里是本地运行配置和迁移时的临时脚本，都是丢弃物。
- **不在 `master` 上做这些改动**。

## 历史与回滚

旧的阶段计划（0–8）里 0–2 已完成，3–8 被 B0–B7 取代：

| 旧阶段 | 现状 |
|---|---|
| 0 建分支、升 beta.9、`migrate-ui -write`（25 文件） | ✅ |
| 1 `ui_kit.go` 基础层（`ShapeText`、`s.Hover`/`s.Pressed`、`Animate`） | ✅ |
| 2 视图骨架（`rev` + `ui.Dynamic`、页签条滚动状态、`c.After` 悬停计时、`OnScroll` 滚轮） | ✅（B1 收窄它） |
| 3 网格 → B2；4 键盘 → B1/`view_keyboard.go` 的余量；5 触屏 → B4 | — |
| 6 对话框与设置 → B5；7 面板 → B6；8 测试与文档 → B7 | — |

| 提交 | 内容 |
|---|---|
| `4c732474` | 升到 `v1.0.0-beta.9` + `migrate-ui` 机械改写（25 文件） |
| `068670b6` | 阶段 1：`ui_kit.go` 改样式属性 + 迁移文档 |
| `b4ef17c3` | 整个界面层改到 1.0 信号模型，`go build`/`go vet` 通过 |
| `9bfaa1fd`、`b7294167` | 测试适配与剩余失败分类 |
| `2435a62f`、`0596f176` | 交接文档、`.winc/run.json` 与临时文件整理 |

放弃迁移：`git checkout master`（分支留着或删掉都不影响 master）。`master` 的应用版本 0.2.10、
MyGo `v0.11.1`，全绿。
