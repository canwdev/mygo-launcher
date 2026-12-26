# 触摸与滚动支持

本文记录鼠标滚轮、触摸板和触摸屏在 MyGo Launcher 里的行为，以及它们来自 MyGo 的哪一层。
结论按 `go.mod` 的 MyGo 发布版（`v1.0.0-beta.16`）整理，发布平台是 Windows。

## 结论

| 输入 | 主窗口的网格 | 设置、文件夹面板等列表 |
| --- | --- | --- |
| 鼠标滚轮 | 切页（设置 → 行为 → 滚轮切换页面，默认开）；Shift 滚动网格 | 滚动，带平滑减速 |
| 触摸板双指滑动 | 竖直切页；Shift 滚动网格 | 滚动，带惯性 |
| 触摸板捏合 | 无反应（`ui.InputZoom` 没人接） | 同左 |
| 触屏轻点 | 点击：启动条目、展开文件夹面板、按按钮 | 同左 |
| 触屏单指滑动 | **滚动网格，不切页**，松手有惯性 | 滚动，松手有惯性 |
| 触屏按住条目或页面胶囊 ≥0.5 秒 | 拾起拖动源；移动就是拖动，原地松手打开右键菜单 | 文件夹面板行打开系统的右键菜单 |
| 触屏按住其它有菜单的位置 ≥0.5 秒 | 打开右键菜单 | 同左 |
| 触屏双指 | 捏合（`ui.InputZoom`，没人接） | 同左 |

触屏的单击在抬手时生效，但落在可滚动内容上的按下会等 100ms 再算点击；在这期间移动超过 8 DIP
就变成滑动，不触发点击。

## MyGo 的 Windows 触摸（平台层）

- `internal/windows/pointer.go` 接管 `WM_POINTERDOWN/UPDATE/UP`：笔的消息仍交给
  `DefWindowProc` 变成鼠标消息；手指的消息由 Windows 后端自己处理，落在嵌入网页或标题栏拖动区
  上的除外。
- 每根手指除了发原始的 `TouchDown/TouchMove/TouchUp`（`sendFinger`，供 `Element.OnTouch`
  听），主手指还会发 **`Touch: true` 的 `PointerMove/PointerDown/PointerUp/PointerLeave`**，
  和手机、浏览器一样；两根手指改为发 `PointerZoom`，主手指的按下会被取消。系统带走手指时发
  `PointerUp`（`Canceled: true`）。
- `ui/touch_windows.go` 在窗口收到第一根 `Touch: true` 的事件时按需打开 MyGo 的触摸引擎
  （`ui/touch.go`），此前它和普通桌面窗口一样。触摸引擎负责：按下延迟、8 DIP 的触摸阈值、
  长按（默认 500ms，有 `OnLongPress`、文本输入/可选文本或 `ContextMenu` 的地方）、同方向的
  `ScrollView` / `List` 滚动与松手的惯性、`DragAxis` / `Draggable` 跟随手指、双指捏合、控件
  上的点按，以及把 `Drag` 源长按抬起后拖动。
- 滚轮/触摸板的 `PointerScroll` 没有变化：默认一格不是精确滚动，触摸板的滚动带 `Precise`；
  它们由 `ui.ScrollView` 自己处理，滚轮现在会平滑减速到目标位置。

## 启动器里怎么用

- `src/view_touch.go` 只剩 `onTouch`：把原始 `TouchDown/Up/Cancel` 记进 `touchIDs` /
  `touchHolds`。`wheelScroll` / `turnPage` 仍用它们在精确滚动到来时兜底不切页，`restOnChip` /
  `restOnChipAgain` 用它们避免手指停在页面胶囊上时按悬停切页。手指的移动本身已由 MyGo 的触摸
  引擎直接滚 `ScrollView`，不再产生精确滚动事件。
- 条目、空白格和页面胶囊的拖拽**不再自己实现**：它们早就用 `Drag(...)` 和 `OnDrop` /
  `OnDragMove` / `OnDragOver` 处理鼠标拖动，手指长按 500ms 后 MyGo 的触摸引擎把 `Drag` 源抬起，
  之后的移动和松手走同一条 `Drag` 路径，所以 `dragSource`、`dragMark`、`chipDragging`、
  `chipOver` 以及用 `cellRect` / `tabRects` 算出的落点、插入线、半透明源格都照常工作；跟着手指的
  副本由 MyGo 画，不用自己维护 `ui.Overlay`。
- 页面拖动也能落在胶囊条末尾的空白处：`view_header.go` 给横向滚动条 `nav` 挂了 `dragTab` 的
  `OnDragMove` / `OnDragOver` / `OnDrop`，落到最后一张胶囊之后。
- **别只用 `OnPointer` 做按下通知**：MyGo 的触摸引擎把有 `OnPointer` 的元素当成跟随手指的控件，
  会让它上面的手指不能滑动 `ScrollView`、也不能进入长按拖动。按下的副作用（隐藏 tooltip、
  `pointerBack`）用 `OnPress`；右键菜单用 `ContextMenu`。文件夹面板行的 shell 菜单就挂在空的
  `ContextMenu` 构建器上：构建器只把 `showEntryMenu` 排进 `later`，MyGo 看到空菜单不会自己弹一个。
- 其它会拦截触摸的文件放置区、`OnFileDrop` / `OnFileDragOver` 没变。

## 限制

- Windows 的 `overscrollKind` 是 `overscrollNone`：滚到头不回弹，但松手的惯性照常。
- 双指捏合没有消费者；要缩放网格得自己接 `ui.InputZoom`。
- 长按阈值、滑动手感、惯性曲线由 MyGo 的触摸引擎决定，启动器里不再有可调的 500ms 常量。

## 测试

`src/view_touch_test.go` 用 helper 模拟 Windows 后端同时发出的两套事件：
`fingerDown/Move/Up/Cancel` 先发 `Tester.Touch`（原始 `TouchDown/Move/Up/Cancel`），再发
`Tester.FingerDown/Move/Up/Cancel`（`Touch: true` 的指针事件和滚动引擎）。只发 `Tester.Touch`
只会到 `OnTouch`，驱动不了 MyGo 的触摸引擎；`FingerDown` 只打开该 `Tester` 窗口的触摸引擎，
和 Windows 实际路径一致。按住不动要 `tt.Advance(600ms)` 让 MyGo 的长按计时器到点，再发
`FingerMove` / `FingerUp`。

`src/appearance_test.go` 等用 `Wheel` 滚动的测试在 MyGo beta.15 之后会平滑滑向目标，点击被滚到
的控件前先 `for tt.Animating() { tt.Frame() }`，再补一帧。
