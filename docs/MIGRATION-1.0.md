# 迁移到 MyGo 1.0

> 接手的人先看 [`MIGRATION-1.0-HANDOFF.md`](MIGRATION-1.0-HANDOFF.md)：现状、踩过的坑、
> 剩余失败的定位。这一份留着当分阶段计划与背景。

`go.mod` 现在指向 `github.com/egoist/mygo v1.0.0-beta.9`，工作分支 `mygo-1.0`；`master` 仍是
v0.11.1，构建、测试、`go vet` 全绿。这份文档记录为什么 1.0 不是一次依赖升级，以及打算怎么迁。

## 为什么是重写

MyGo 1.0 把 `ui` 从「每帧重建的即时模式」换成了「保留式 + 信号」：

| 0.x（本项目现有写法） | 1.0 |
|---|---|
| `func(c *ui.Context)` 每帧整棵树重建 | `func()` 只跑一次，只有绑定了信号的属性会更新 |
| `v.refresh()` 让下一帧重新构建 | 改信号，读它的属性自己更新 |
| 普通字段读出来的值当帧有效 | 普通字段只在构建时读一次，之后不再看 |
| `el.Hovered()` / `Pressed()` 当帧轮询 | `s.Hover(…)` / `s.Pressed(…)` 样式状态 |
| `ui.Handle` 保留跨帧身份 | 元素本身留在树上；`.Ref(&el)` 取到它 |
| `c.MeasureText` | `ui.ShapeText(str, style, width)` |
| `HandleInput` 一个回调处理所有输入 | `OnPointer` / `OnKey` / `OnScroll` / `OnTouch` / `OnPinch` |

也就是说 `src/view*.go` 这一层（约 9k 行）的**构建模型**变了，`src/view_test.go` 等（约 3k 行）
用的 `ui.Tester` API 也变了（指针方法收 `ui.Point`，`FingerDown`/`TouchDown` 换成
`Touch`/`FingerCancel`，`NewTester` 的尺寸是 `float32`）。

`go tool mygo migrate-ui -write ./src` 已经把能机械替换的部分做完了：`c` 参数、链式样式改属性、
`ui.Color` → `style.Color`、`Clicked()` → `OnClick`、`ui.Scroll` → `ui.ScrollView`、`plugins/updater/native`
并入 `plugins/updater` 等（25 个文件）。剩下的 `// TODO(mygo 1.0)` 是必须做判断的地方：357 处。

## 目标架构

1. **状态进信号**：`view` 里被界面读到、又会变的东西改成 `*ui.Signal`：`prefs`、`keySel`、
   `hoverSlot`、每个对话框的开关与草稿字段（`ui.Dialog` 本来就要 `*ui.Signal[bool]`、
   `ui.TextInput` 要 `*ui.Signal[string]`）。
2. **集合用 `ui.For`，条件用 `ui.Show`**，需要整段重算的地方用 `ui.Dynamic(func(){ … })`：
   网格改成 `ui.For(tab.Slots, key, cell)`，这一条同时解决三件事——行的身份稳定（拖动不会因为
   悬停刷新而断掉）、悬停只是样式变化（不再需要重建）、选中是信号。
3. **悬停与按下交给样式**：`s.Hover(...)`、`s.Pressed(...)`、`el.OnHover`，删掉所有
   `Hovered()` / `Pressed()` 轮询，`hoverSlot`/`hoverTab` 这类「指针在哪」的状态只留给键盘互斥。
4. **滚动状态自己拿着**：`ui.NewScrollState()` + `.TrackScroll(st)`，`st.X()`/`Y()`/
   `MaxY()` 读取、`st.ScrollTo(x, y)` 滚动（末尾用 `math.MaxFloat32`）。页面网格、页签条、
   搜索列表、文件夹面板、窗口选择器各一个。
5. **输入拆成事件**：`pageInput`/`wheelInput` 拆到根节点的 `OnScroll`（`ui.ScrollEvent` 有
   `DX/DY/Precise/Momentum/Mods`，正好对上原来的 `InputEvent` 字段）、`OnPointer`（`pointerBack`）、
   `OnTouch`（`view_touch.go` 的手势机）。
6. **拖放用一等 API**：`el.Drag(v)` 仍在，接收端 `el.OnDrop(func(v T, at ui.Point))`、
   `el.OnDragOver(func(v T, over bool))`、`el.OnFileDrop`、`el.OnFileDragOver`。
7. **对话框与菜单拿信号**：`ui.Dialog(open, func(panel ui.Element))`、`ui.Popover(anchor, open, fn, placement)`、
   `ui.AlertDialog(open, …, ui.AlertButton{...})`、菜单项 `OnClick`/`OnHighlight`。

## 阶段

| 阶段 | 内容 | 验收 |
|---|---|---|
| 0 ✅ | 建分支、升到 beta.9、跑 `migrate-ui -write` | 改动记录在案（本次 WIP 提交） |
| 1 ⏳ | 基础层：`ui_kit.go`（图标按钮、分段控件，`ui.ShapeText` 量宽、`s.Hover`/`s.Pressed`、`Animate`）与调用点 | 这两处不再有 1.0 报错 |
| 2 | 视图骨架：`view.go` + `view_header.go` + `view_tabs.go`（`rev` 信号让整棵树下一次重建、`ui.Dynamic`、页签条滚动状态、悬停计时改 `c.After(d, fn)`、滚轮改 `OnScroll`） | 窗口画得出来、能切页 |
| 3 | 网格：`view_grid.go` + `view_item.go`（`ui.For` 行、`s.Hover` 悬停、选中信号、时长字段、拖放、文件拖入半区） | 点击启动、拖动排序、拖文件进入 |
| 4 | 键盘：`view_keyboard.go`（`ui.Shortcut`、`onKey`、选中项信号、翻页） | 方向键/字母/回车/Esc 行为与 `view_keyboard_test.go` 一致 |
| 5 | 触屏：`view_touch.go`（`OnTouch` 重写手势机、拖动副本用 `ui.Overlay`） | `docs/TOUCH.md` 描述的行为不变 |
| 6 | 对话框与设置：`view_dialogs.go`、`view_settings.go`、`view_appearance.go`、`shortcut.go`（字段 → 信号、`ui.Switch/Checkbox/Slider/Select/ColorPicker` 收信号、`Changed()` → `OnChange`） | 每个对话框能改能存 |
| 7 | 面板：`view_folder.go`、`view_search.go`、`view_window_picker.go`、`view_menu.go`、`view_modal.go` | 与 `view_folder_test.go`、`view_window_picker_test.go` 一致 |
| 8 | 测试与文档：测试改用新 `ui.Tester`、`go vet`/`mygo vet` 清零、`AGENTS.md` 的界面章节按新模型重写 | `gofmt`、`go vet`、`go test ./...`、`mygo i18n check` 全绿 |

每个阶段的中间态都允许「分支不编译」：Go 按包编译，界面层要全部改完才能跑，验收靠阶段末尾的
一次 `go build ./src`。

## 当前进度（2026-12-09 晚）

- 依赖：`v1.0.0-beta.9`；`plugins/updater/native` 已并入 `plugins/updater`，`src/updates.go` 改用
  `updater.New(updater.Options{})`。
- 界面层已全部接上 1.0：`go build ./src`、`go vet ./src` 通过，`go test ./src` 编译通过。
- 结构：`view()` 只建一次，体内 `ui.Dynamic(func(){ v.build() })` 读 `view.rev`，`refresh()`
  改它，于是「状态变了再构建一遍」这条老约定照旧成立；对话框/弹出层的开关改成
  `*ui.Signal[bool]`（`ui.Dialog`/`ui.Popover`/`ui.AlertDialog` 要），文本框用
  `bindStr` 这类包装保留普通字段；页签条、网格、文件夹列表各自持有
  `ui.NewScrollState()`；悬停与按下改成 `s.Hover`/`s.Pressed`（不再重建，否则右键按下时
  重建会把菜单的按下弄丢）；手指的移动从 `OnScroll` 读（平台只发滚动）。
- 测试：153 个通过、40 个失败。测试里直接改 `store`/`prefs` 再用例只 `Frame()` 的地方已补上
  `v.refresh()`（1.0 的视图只在 rev 变时重建，这是 0.x「每帧重建」换掉的代价）。
  剩下 40 个失败分四组：
  1. 拖放（10）：`tt.Drag` 之后 `OnDragOver`/`OnDrop` 的落点与插入线，`dragSource`/`dragOver`
     这套按元素键记的状态还要对齐；
  2. 触屏手势（10）：`TouchDown` 之后的 hold 回调取不到 `touchCells`（按下后重建把格子位置清掉了），
     以及滚动接管页面的时机；
  3. 文件夹面板（2）+ 窗口选择器（1）：面板的 `ui.AttachTo` 定位与 `ui.Overlay` 组合、
     指针位置（`v.pointerX/Y` 只在指针移动时更新，`tt.Click` 不移动）；
  4. 其余零散：搜索占位符只进无障碍名不进 `Texts()`、时长字段靠 `Hidden()` 而悬停不再重建、
     设置里开关失败要回退、快捷键录制收不到 F1（`OnTextKey` 不含功能键）、标题字号缓存、
     `TestSettingsUpdates`、`TestItemMenuReportsMissingFileActions`、`TestDialogsFitNarrowWindow`。

## 注意

- 界面层改完前，分支不能跑 `go tool mygo dev`，`view_test.go` 也不能跑。
- `AGENTS.md` 里写的「每帧从状态重建」「动作后必须 `v.refresh()`」等规则是 0.x 的模型，
  阶段 8 要整节重写，别照着它写新代码。
