# MyGo 1.0 分支现状

本分支（`mygo-1.0`）是 **应用 0.3.0 + MyGo 1.0（`v1.0.0-beta.9`）** 的界面重写，已完成。
`master` 停在 **0.2.10 + MyGo `v0.11.1`**，不要在 master 上做 1.0 的改动。

## 现在的状态

- `go test ./src` = **221 通过 / 1 跳过**（勾选 `MYGO_WINDOW_STRESS=1` 才跑压力用例）。
- `gofmt`、`go vet`、`go tool mygo i18n check`、`go mod tidy -diff`、Linux 桩编译全绿。
- 交互路径（选中、悬停、手指拖动、搜索方向键）**0 次重建、0 分配**。

```sh
go tool mygo dev                    # 开发，改代码自动重启
go build -o build ./src             # 只编译；别直接 go build ./...（会在根目录生成 src.exe）
go test ./src                       # 含无头界面测试
go tool mygo generate               # 改了 locales/*.json 之后
```

## 界面模型（硬规则）

1. **窗口是保留式的**：`view.view()` 只跑一次，之后只有绑了信号的属性会更新。
   `v.refresh()` 只表示**结构变了**（store 换了、页面/槽位增删、重排、对话框开合、主题/强调色）；
   选中、悬停、时长、拖拽指示、开关、查询一律走绑定。
   判据：这次变化改的是「有哪些元素」还是「某个元素的属性」？后者永远不 `refresh()`。
2. **集合 `ui.For`、条件 `ui.Show`、只隐藏 `Hidden(func() bool)`**。网格行的键是**槽位下标**
   （空白也有行），胶囊的键是页面 GUID。
3. **会变的状态住进 `view` 的信号，建一次**：对话框草稿、搜索查询与选中、`sel`/`hover`/`dragMark`、
   各 `*Open`。别在 build 里 `NewSignal` 再交给控件（信号换身份，caret / 输入法 / 滚动位置都跟着换）。
4. **几何自己算，不从元素反读**：格子 `cellRect`、胶囊 `tabRects`、滚动 `*ScrollState`
   （设置页也有每页一份的 `settingsScroll`）。新元素的 `Bounds()` 是零。
5. **`build()` 里只允许订阅这几处**：`structRev`、窗口尺寸、材质、locale，以及 `applyPalette`
   读的主题与桌面偏好；其余要用 `.Peek()`。

## 踩过、别再踩

- **样式状态只能是常量**：`s.Hover/Pressed` 里放 `ui.LiveOpacity` 会 panic（搜索一输入就闪退过）。
- **窗口的主题由应用自己给**：每个窗口在 build 里 `applyPalette(accent, 偏好)`；`auto` 必须用
  `SetThemes(light, dark)`，用 `SetTheme` 会把窗口钉死（系统换明暗不再跟着走）。
- **菜单面板要 `s.Overflow(s.Scroll)`**：窗口给它的地方不够时 MyGo 只切面板高度，行会画到面板底
  色外面去。
- **搜索结果是滚动列表**：`ScrollView` + `chooseHit` 的 `ScrollIntoView`；行不画悬停底色，指针停
  上去就选中。
- **滑块这类连续控件只重画**：`App.invalidate()`，不要 `refresh()`，否则控件在拖动中被换掉。
- **对话框的层是建树时做的**：打开/关闭都要 `v.refresh()`（各 opener 自己调）。
- **菜单项惰性构建**：`contextMenu` / `PopupMenuButton` 收函数，打开时才建。
- **`App.refresh` 走 `win.Update` 里的 `view.refresh`**：1.0 的 `Invalidate` 只重画、不跑视图。
- **系统对话框会阻塞**：goroutine + `app.dispatch`；`mygo.Theme.SetSource` 不在帧内跑。
- **窗口首帧前要有底色**（`BackgroundColor: windowBackgroundColor(prefs)`），否则启动白一下。
- 测试：`v.refresh()` 是同步重建，但**布局要等一帧**；测试直接改 store/prefs 后要补 `refresh`；
  一个 view 上换 `ui.Tester` 前先 `tt.Close()`。

## 还没做

- **`cmd.exe` 启动后没有窗口**：启动 `%SystemRoot%\System32\cmd.exe` 不开控制台，输出反而落到应用
  日志里（`app │ Microsoft Windows [版本 10.0.26300.9711]`、`app │ (c) Microsoft Corporation…`）。
  `createProcessFreshEnv` 用的是空的 `StartupInfo`，子进程沿用父进程的标准句柄；`go tool mygo dev`
  下启动器继承的是 CLI 的隐藏控制台与管道，于是 cmd 既不弹窗、输出还进了日志。待查：给控制台程序
  加 `CREATE_NEW_CONSOLE` 是否就恢复「自己开一个窗口」，以及安装版（父进程没有控制台）是否本正常；
  同类条目还有 `powershell.exe`、`.bat`。
- **和 0.x 的性能对比**：`BenchmarkRefresh*`、`Select`、`Hover` 只有 1.0 自己的数，还没在**同机**
  对比 0.2.10（`master`，用 worktree 一起跑）的帧耗时、重建分配与内存占用——AGENTS.md 里
  「交互 0 重建」是相对 1.0 自己的建树而言，缺一个对 0.x 的横比结论。
- **右键菜单的滚动条**：窗口放不下时现在是裁进面板并出现滚动条（MyGo 的做法），0.x 没有滚动条。
  要么按可用空间排（次要项收进二级菜单、放不下就翻到指针上方），要么干脆用系统的原生右键菜单
  （`showShellMenu` 那条路已经走通，只是当前只挂在「系统菜单…」一项上）。
- `fileOver`（资源管理器拖入）、精确滚轮切页（`turnPendingPage`）各有一处 rebuild，都是时序需要。
- `switchTo`/`switchFunc`/`sliderTo` 仍每次建树新建信号；`prefs`/`store` 仍是普通字段，改动走 `refresh`。
- `CHANGELOG.md` 的 0.3.0 条目已按用户可见变化补齐；发版前还要打 `v*` tag。

界面与项目的完整说明在 `AGENTS.md`（界面、布局、拖放、键盘、设置窗口各节都已按 1.0 重写）；
触摸的细节在 `docs/TOUCH.md`。
