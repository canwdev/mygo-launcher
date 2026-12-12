# 交接：MyGo 1.0 迁移（分支 `mygo-1.0`）

写于 2026-12-12。接手前先读这一份，再看 `docs/MIGRATION-1.0.md`（分阶段计划与失败分类）。

## 一句话状态

界面层已经从 0.x 的「每帧重建」改到 1.0 的「一次构建 + 信号」模型，**能编译、能运行**；
CI 的其它门禁（gofmt、`go vet`、`i18n check`、`go mod tidy -diff`、Linux 桩编译）全绿，
只剩 `go test ./src`：**149 通过 / 40 失败 / 1 跳过**（190 个顶层用例；跳过的是要
`MYGO_WINDOW_STRESS=1` 的压力用例）。分支不可合并，但可以 `go tool mygo dev` 冒烟。

`master` 仍停在 v0.11.1，构建、测试全绿，是随时可发布/可回退的版本。

```sh
git log --oneline -6            # 分支上的迁移提交
go build -o build ./src         # 只编译，不要在根目录 go build ./...
go vet ./src                    # 编译测试 + 静态检查
go test ./src                   # 现在：149 通过、40 失败
go test ./src -run TestFingerHold -v   # 单挑一组
go tool mygo dev                # 冒烟：窗口、切页、启动、右键菜单、设置窗口
```

## 提交历史与回滚

| 提交 | 内容 |
|---|---|
| `4c732474` | 升到 `v1.0.0-beta.9` + `migrate-ui` 机械改写（25 文件） |
| `068670b6` | 阶段 1：`ui_kit.go` 改样式属性 + 迁移文档 |
| `b4ef17c3` | 整个界面层改到信号模型，`go build`/`go vet` 通过 |
| `9bfaa1fd`、`b7294167` | 测试适配（补 `v.refresh()`、Tester API）与剩余失败分类 |

放弃迁移：`git checkout master`（分支留着或删掉都不影响 master）。没有改动 master 的任何文件。

## 现在的架构（改代码前必须知道）

0.x 的约定是「视图是状态的函数，每帧重跑」。1.0 的视图只跑一次，所以这里用一层薄适配把它
还原成原来的写法，**不要拆掉它，也别以为它是临时脚手架**：

- `src/view.go:355` `view()`：`view()` 只建一次，体内 `ui.Dynamic(func(){ v.build() })`。
- `src/view.go:368` `build()`：开头 `v.rev.Get()` 订阅修订号，其余照 0.x 的写法读普通字段、
  用普通 `if`/`for` 搭界面。因为整段是 `Dynamic`，rev 一变就整棵重来。
- `src/view.go:330` `refresh()`：`v.rev.Update(n+1)`。0.x 里「动作后必须 refresh」的规则原样
  有效，只是它现在真的会重建（`c.Invalidate()` 在 1.0 只重绘，不跑视图）。
- `src/view.go:322` `later()` + `drain()`：仍是「不在构建集合的循环里改集合」的通道。
- 对话框的开关是 `*ui.Signal[bool]`（`editOpen`/`searchOpen`/`pickerOpen`/`confirmOpen`/
  `titleOpen`/`renameOpen`/`runtimeOpen`/`customAccentOpen`/`shortcutRecording`），因为
  `ui.Dialog`/`ui.Popover`/`ui.AlertDialog` 只收信号；其余状态仍是普通字段。
- `src/ui_bindings.go`：`bindStr`/`bindBool`/`bindInt`/`bindFloat` 把普通字段包成控件要的信号
  （控件改 → `ui.Watch` 写回字段）；`switchTo`/`switchFunc`/`sliderTo` 是「改完再跑回调」的
  快捷写法。
- 每个滚动容器自己拿着状态：`ui.NewScrollState()` + `TrackScroll`（页签条在
  `view_header.go`、网格在 `pageState`、文件夹面板在 `openFolderMenu`）。读取用
  `MaxY()`/`Y()`，滚动用 `ScrollTo(x, y)`。
- 悬停与按下全靠样式：`s.Hover(...)`、`s.Pressed(...)`；`Hovered()`/`Pressed()` 在 1.0 不存在。
- 输入：`page.OnScroll` → `wheelScroll`（`view_tabs.go:233`，滚轮切页 + 手指移动），
  `page.OnPointer` → 指针位置与 `pointerBack`，`page.OnTouch` → `onTouch`
  （`view_touch.go:109`，按住/拖拽手势机）。窗口快捷键 `ui.Shortcut` 在
  `view_keyboard.go`。

## 已经踩过的坑（换个人大概会再踩一遍）

1. **悬停不要 `refresh()`**。指针进格子时重建会把「右键按下」弄丢，右键菜单再也开不出来
   （`view_grid.go` 的 `OnHover` 只更新 `hoverSlot`/`keySel`，高亮交给 `s.Hover`）。
2. **`applyPalette` 不能在 `build()` 里跑**。它会 `c.SetTheme`，而 build 订阅主题，于是
   「effects keep waking each other」直接 panic。现在在 `view()` 里调一次，改强调色时在
   处理函数里再调一次（`view_settings.go`）。
3. **对话框的 open 必须是长期存在的信号**。每次 build 新建一个 `ui.NewSignal(true)` 传给它，
   对话框不显示（在 `ui.Dynamic` 里试过）。
4. **控件专有的方法要在 `Label`/`Style` 之前**。`Label`/`Style` 返回 `ui.Element`，
   之后 `OnSubmit`/`Placeholder`/`ReadOnly` 就没了（`ui.TextInput(...).OnSubmit(...).Label(...)`）。
5. **`TrackScroll(nil)` 会 panic**：滚动状态懒创建（`if v.navScroll == nil { ... }`）。
6. **`ui.Image` 不收 `ui.ImageSource` 接口值**：写 `ui.Image(func() ui.ImageSource { return src })`；
   `Grayscale` 是 `*ui.ImageElement` 的方法，要在 `Style` 之前。
7. **平台把手指的移动只发成滚动**，`OnTouch` 基本只给 Began/Ended：所以拖拽位置与「按住后
   移动了」都从 `OnScroll` 读（`onFingerScroll`）。原 `docs/TOUCH.md` 的结论仍然成立。
8. **`c.Size()`/`c.Vibrancy()` 返回 `ui.Reader`**：`.Get()` 取；在 `build()` 里读会订阅，
   窗口大小变了会重建（可以接受）。
9. **测试直接改 store/prefs 后必须 `v.refresh()`**：已经批量补过（`app.view.refresh()` 用于
   测试只拿了 app 的情况）。再写新测试时同理。
10. **Tester 的 1.0 写法**：`Access(name)` → `AccessNamed`；`Move` → `MoveTo`；`ClickAt`/
    `Press`/`Release`/`Scroll`/`Wheel`/`Touch*` 收 `ui.Point`；`SetSize` → `Resize`；
    `TouchDown/Move/Up` → `Touch(id, ui.TouchBegan/Moved/Ended, p)`；`TouchCancel` →
    `FingerCancel()`；`NewTester` 的尺寸是 `float32`。
11. **`src/` 里还有 153 条 `// TODO(mygo 1.0)` 注释是噪音**：大部分是「样式属性只能设一次」
    或「这个 if 只跑一次」的旧提示，在本架构下已不成立。收尾时整段删掉即可，别照着它改。

## 剩余 40 个失败，按组

### 1. 拖放（10）

`TestViewDropsBesideTarget`、`TestViewGridDragReorders`、`TestViewDropsItemOnBlank`、
`TestViewBlankLightsOnlyForDrops`、`TestViewDragsBlankCell`、`TestViewDragsItemToTab`、
`TestViewDragOverTabShowsIt`、`TestViewDragHidesOtherPages`、`TestViewDropsItemInAnotherPage`、
`TestWindowPickerAddsProgram`（最后一例其实是下面第 3 组）。

现象：`tt.Drag(from, to)` 之后落点不对或插入线没画。现在的实现用 `v.dragSource`（拖动源 guid）、
`v.dragOver map[cellKey]bool`、`v.blankDragging` 这套「按元素键记状态」代替 0.x 的
`el.Dragging()`/`ui.DragOver`，`OnDrop` 的落点用 `at.X > bounds.W/2` 判断前后。
怀疑：`OnDragging(true)` 与 `OnDragOver` 的调用时机（拖动源在重建后被换掉）、以及
`Bounds()` 在 build 里是上一帧的框。建议先加一个 `-run TestViewGridDragReorders -v` 的调试
用例，把 `dragSource`/`dragOver` 打出来。

### 2. 触屏手势（10）

`TestFingerScrollBeforeTheFrameSeesIt`、`TestTouchpadTurnsPagesAfterAFingerLeaves`、
`TestFingerOnChipKeepsThePage`、`TestFingerHoldDragsAnItem`、`TestFingerHoldLiftKeepsTheItem`、
`TestFingerDragsAnItemToAnotherPage`、`TestFingerDragCancelDropsNothing`、
`TestFingerHoldDragsAPage`、`TestFingerDragsAPageToTheStripEnd`、`TestFingerHoldLiftOnAChipKeepsThePages`。

现象：按住 500ms 后 `touchState` 变成了 `touchScrolling` 而不是 `touchArmed`。按住回调里
`v.touchGrabAt(x, y)` 依赖 `v.touchCells`，而按下后那次重建在 `gridBody` 开头
`clear(v.touchCells)`，回调跑的时候格子位置可能是空的。建议：`touchCells` 只在**真的换了
一屏布局**时清（或按下时就冻结一份副本给手势用），并且 `touchGrabAt` 失败时不要直接退化成
`touchScrolling`。另外两条与「精确滚动切页要等下一帧」有关（`turnPendingPage` 与
`touchHolds` 的时序）。

### 3. 面板（3）

`TestViewFolderPanelListsContents`、`TestViewFolderPanelExplains`、`TestWindowPickerAddsProgram`。

现象：面板没出现或位置不对。文件夹面板用 `ui.Overlay` + 绝对定位（`view_folder.go`），
窗口选择器改成了 `ui.AttachTo(anchor, ui.Placement{...}, func(panel ui.Element))`。另外
`v.pointerX/Y` 只在指针移动/按下时更新，而 `tt.Click` 不产生移动，定位可能落在 (0,0)。

### 4. 零散（17）

| 测试 | 可能原因 |
|---|---|
| `TestViewSearch` | 占位符现在只进无障碍名（`AccessNamed("Search programs…")`），不进 `Texts()`。改测试或给输入框加可见文本 |
| `TestViewGridShowsRuntimeOnHover`、`TestViewRuntimeFieldIsClickable`、`TestViewHidesRuntimeForNonPrograms` | 时长字段靠 `Hidden()` 切换，而悬停不再重建。建议：给每个格子一个 `*ui.Signal[bool]` 悬停信号，时长用 `ui.Show(悬停信号, ...)`，既不重建又能出现/消失 |
| `TestSettingsShowsAppearanceRows` | 测试直接改 `v.prefs.Background` 后 `Frame()`，缺 `v.refresh()` |
| `TestViewSettingsKeepsOpenAtLoginOnFailure` | 失败时要把开关拨回去（`switchTo` 写字段后失败没回写信号） |
| `TestViewSettingsRecordsFunctionKey`、`TestViewSettingsRejectsTakenShortcut` | 录制快捷键走 `OnTextKey`，功能键（F1）不来；改用 `OnKey` 或在输入框上加 `OnKey` |
| `TestViewShowsIconIndexForPrograms`、`TestViewIconPickerFillsFileAndIndex`、`TestViewOffersUpdateIconOutsideFolders`、`TestItemMenuReportsMissingFileActions`、`TestViewRuntimeDialogAdjustsByHour`、`TestDialogsFitNarrowWindow` | 对话框里的字段/条件在 1.0 下的可见性与宽度（`dialogWidth`/`dialogBodyMax` 读 `c.Size().Get()`），逐个看失败信息 |
| `TestWheelShiftSwapsPagesAndScroll`、`TestWheelOverTabsKeepsPage` | Shift+滚轮：`OnScroll` 先被网格的 `ScrollView` 吃掉，或 `tabAt(ev.X, ev.Y)` 的坐标系不对（`ScrollEvent.X/Y` 是元素内坐标） |
| `TestHoverChoosesAndArrowsContinue` | 悬停不再重建，`keySel` 变了但选中底色要等下一次重建才画 |
| `TestSettingsUpdates` | 更新器的几行（自动检查/下载）没显示，`v.app.updates` 为真才建，看测试是否把它置真后没重建 |

## 建议的收尾顺序

1. 触屏手势（10）：先让 hold 能武装，其余多半一起好转。
2. 拖放（10）：与触屏共用 `touchCells`/落点逻辑，一起改省事。
3. 时长字段悬浮（3）：换成每格一个悬停信号 + `ui.Show`。
4. 面板定位（3）。
5. 零散 17 个，按失败信息逐个。
6. 全绿后：删掉 153 条过时 `TODO(mygo 1.0)`、重写 `AGENTS.md` 的「界面」整节
   （它现在写的「每一帧都从状态重新构建」「`HandleInput`」「`Hovered()`」都不成立了）、
   把 `docs/MIGRATION-1.0.md` 的进度段更新成完成，最后合并回 `master`。

## 别做的事

- 别为了「更像 1.0」把 `ui.Dynamic(func(){ v.build() })` 拆成一条条 `ui.For`/`ui.Show`：
  现在这套是按 0.x 的代码形状能跑通的最小改动，重写成保留式要重写 9k 行和全部测试。
- 别在 `build()` 里写信号（主题、`refresh()` 除外的那条 `deferred` 分支），会循环。
- 别在 `.winc/` 里提交东西：那里有本地运行配置（`run.json`）和这次迁移用的临时改文件脚本
  （`patch.py`、`ptests.py` 等），都是丢弃物。
- 别在 `master` 上做这些改动。
