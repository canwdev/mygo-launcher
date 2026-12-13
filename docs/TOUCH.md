# 触摸与滚动支持

本文记录鼠标滚轮、触摸板和触摸屏在 MyGo Launcher 里的行为，以及它们来自 MyGo 的哪一层。
结论按 `go.mod` 的 MyGo 发布版（`v1.0.0-beta.9`）整理，发布平台是 Windows。平台层的那几条
结论（下面「MyGo 的 Windows 触摸」一节）与 0.x 时相同，视图这一侧在 1.0 改成了事件回调加信号
（见「启动器里怎么用」）。

## 结论

| 输入 | 主窗口的网格 | 设置、文件夹面板等列表 |
| --- | --- | --- |
| 鼠标滚轮 | 切页（设置 → 行为 → 滚轮切换页面，默认开）；Shift 滚动网格 | 滚动 |
| 触摸板双指滑动 | 竖直切页；Shift 滚动网格 | 滚动，带惯性 |
| 触摸板捏合 | 无反应（`ui.InputZoom` 没人接） | 同左 |
| 触屏轻点 | 点击：启动条目、展开文件夹面板、按按钮 | 同左 |
| 触屏单指滑动 | **滚动网格，不切页** | 滚动 |
| 触屏按住 ≥0.5 秒后松手 | 在按下的位置打开右键菜单（条目、空白格、页面胶囊） | 文件夹面板的行打开系统的右键菜单 |
| 触屏按住 ≥0.5 秒后移动 | **拖动**：条目换位、拖到另一个页面的胶囊上移到该页末尾；页面胶囊换顺序 | —— |
| 触屏双指 | 捏合（`ui.InputZoom`，没人接）；两指一起移动同样报成滚动 | 同左 |

「按下的位置」都指手指落下的地方：MyGo 的触摸手势在手指抬起时才补发一次按下和一次抬起。

## MyGo 的 Windows 触摸（平台层）

- `internal/windows/pointer.go` 接管 `WM_POINTERDOWN/UPDATE/UP`：手指的消息不再由
  `DefWindowProc` 变成鼠标消息（笔的、以及落在网页或标题栏拖动区上的手指除外），而是交给
  `internal/platform/touch.go` 的 `TouchGesture`。
- `TouchGesture` 只做四件事：移动小于 `TouchSlop`（8 DIP）且按住不到 `LongPress`（500ms）的算
  轻点，抬起时补一次左键按下和抬起，位置是落点；按住满 500ms 的补右键；移动超过 8 DIP 的只发
  精确滚动（`Precise`，没有 `Momentum`）；两根手指的距离发 `PointerZoom`。
- 所以触屏上**没有指针移动**：驱动不了 `Drag`/`Dragged`，`Element.LongPressed()` 也不会为真——
  `ui/touch.go` 那套桌面与手机通用的触摸处理只在 ios/android/js 的 `init()` 里由 `enableTouch`
  打开，Windows 桌面没有开启。
- 每个手指的 `TouchDown/TouchMove/TouchUp` 照常送到 `ui`，1.0 里由 `OnTouch` 交给视图；
  视图自己按 `t.ID` 记着落下过的手指（`v.touchIDs`），这是启动器认出「手指」的唯一依据。
  1.0 没有 `Element.Touches()`。
- 手指的点按和滚动**没有** `Touch` 标记（`SurfaceEvent.Touch` 只在移动端置位），于是框架把手指
  当鼠标看：悬停跟着手指走，tooltip 照样可能弹。

## 启动器里怎么用

`src/view_tabs.go`：

- `wheelScroll` 挂在整页的 `OnScroll` 上，只把「没有手指按着」的精确滚动当触摸板：有手指时
  竖直滚动原样留给网格（`onFingerScroll` 交给滚动），并清掉 `wheelSum`。滚轮的一格不是精确
  滚动，所以鼠标永远切页。
- 精确滚动的切页要等到下一帧（`turnPage` → `view.go` 的 `turnPendingPage`）才执行：平台在一条
  消息里先发手指的移动、再发它滚动，而帧要等 `WM_PAINT`，手指可能已经动了很远。等帧里看过
  `touchHolds` 之后，是手指就丢掉这一页，只当滚动。滚轮的一格不经过这一步。
- 页面胶囊的 200ms 悬停切页要求 `!v.touchHolds`：手指没有悬停，停在那里是长按的开始。

`src/view_menu.go` 不需要改：按住松手就是普通右键（`ui.menuPress` → Windows 上等抬起再
`menuRelease`），条目、空白格和页面胶囊的 `ContextMenuBase` 照常打开。

## 触屏拖拽（`src/view_touch.go`）

手指的移动在平台层就变成了滚动，`Drag` 收不到指针移动，所以条目由启动器自己的一条手势拖动，
和手机上的启动器一样先按住：

1. **跟随**（`touchHeld`）：`OnTouch` 里落下的第一根手指被跟上（`v.touchFinger`）。它一动超过
   8 DIP 就交给 MyGo 滚动；按住不动满 500ms 就进入下一步。按住的手指不发事件，帧靠
   `c.After(500ms)` 续。
2. **武装**（`touchArmed`）：按住的落点下面是一个条目格或页面胶囊才算武装（空白格、页面背景不
   拖），被拿起的那一格或那个胶囊画成半透明。武装的判定和 MyGo 补右键的判定是同一个（500ms、
   8 DIP），所以按住松手仍然是平台的右键菜单，按住移动才拖。
3. **拖动**（`touchDragging`）：移动超过 8 DIP 进入拖动，`onFingerScroll` 把所有滚动吃掉，
   网格和胶囊条都不再滚；`ui.Overlay` 在手指下画一份副本（条目是一格，页面是一个胶囊），
   位置与可见性都绑在 `v.touch` 信号上。
4. **落点**：手势每变一次就 `noteTouch` 一次，把 `touchDropAt` 的结果写进 `dragMark`。拖条目
   时：另一个页面的胶囊把它移到那里末尾，当前页的格子按左右半边插在它前面或后面，网格的其余
   部分放到页末。拖页面时只看胶囊条：按各个胶囊的中线决定插在哪个前面，条末尾的空白放到最后。
   格子位置由 `cellRect`（页边距＋列数＋列宽＋滚动位置）算出，不读 `Bounds()`，所以拖动期间
   布局动不动都不影响落点。
5. **落地**：抬手用 `dropTouchDrag` 落到现成的 `dropDragged`/`moveItemToTab`/`moveTab`，和第二根
   手指、`TouchCanceled` 取消时什么都不做。

限制（都是有意留的）：拖到网格边缘不会自动滚；胶囊条也不会因为手指停在边上而滚动；不能把条目
拖到另一个页面的某个格子里（只能经胶囊放到那个页面的末尾）——1.0 里别的页面虽然常挂（`ui.For`
＋`Hidden`），但隐藏的页面不收输入，落点仍按当前页的格子算。

## 不改 MyGo 做不到的

- 滚动的惯性和越界回弹：`TouchGesture` 不发 `Momentum`，桌面的 `ui/touch.go` 没开。
- 双指捏合没有消费者；要缩放网格得自己接 `ui.InputZoom`。
- 手指下的 hover 和 tooltip 照旧（`Touch` 标记没置位）。
- 8 DIP 和 500ms 写死在 `internal/platform/touch.go`，不能调。
- 按住就弹菜单（不等松手）做不到：自己弹会恰好在松手时撞上平台补的那次右键。
- 拖动时跟着手指的副本是启动器画的，不是框架的 `Drag` 预览。

## 如果 MyGo 在 Windows 桌面上打开触摸处理

`ui/touch.go` 一旦在桌面启用，滚动、长按和拖动都由它接管：手指拖 `Drag` 元素会直接拖起来
（`draggableAlong`），长按优先给 `drags()` 的元素进入拖动，滚动带惯性。届时：

- 删掉启动器的 `view_touch.go`、`trackTouches`/`turnPendingPage` 和 `gridBody`/`gridCell` 里的
  触屏钩子，改回框架的 `Drag`；
- 注意它的 `longPress` 对可拖动元素是「按住 → 拖动」优先，按住再松手会当成点击（在 `Tester`
  的移动端路径上实测过），和现在 Windows 平台松手弹菜单不一样。

## 测试

`src/view_touch_test.go` 用 `tt.TouchDown/Move/Up` 加 `tt.Scroll(..., Precise)` 模拟后端发来的
那一串事件。**不要用 `tt.FingerDown`**：它会为整个测试进程打开 `enableTouch`，让后面的测试都跑
在移动端的触摸路径上。按住要一帧一帧地推进（`holdFinger`）：静止的手指不发事件，能看见 500ms
过去的帧来自 `After`，而 Tester 的时钟只有 `Advance` 会走到那里。
