# MEMORY.md — OpenBar 项目长期记忆

## MyGo（github.com/egoist/mygo）的关键行为

- **`ui.Dynamic` / `DynamicOn` 每次运行替换整个子树**，没有键复用；要保住元素用
  `ui.For` / `ForStore`（按键复用）或样式里的反应式绑定。
- **反应式样式传"纯闭包"= 一次性绑定**：`Top(func() float32)`、`Background(func() Color)`、
  `Collapse(func() bool)` 等最终都是 `reactive.Bind(fn, …)`（`ui/styleattrs.go` `BindEval`），
  **fn 只在它读到的 signal/memo 变化时重跑**。挂载时算一次就不动了。
  → 要让元素跟着每帧的值走，func 里必须 `sig.Get()` 一次建立依赖
  （见 `mt5FollowsPaint`、`alerts.go` 的 `LivePose(func(){ x.Get() })`）。
- `ui.LivePose` / `ui.LiveOpacity`：绘制期变换，不重建、不布局，命中测试跟着显示位置走。
- `Element.Hidden(v)` 用 `bindBool`（对普通 `func() bool` 不会失效），不要拿它做逐帧状态。
- 指针：`PassThrough(true)` 让指针穿过元素（但其中的子元素仍可接收）；穿过的东西不进
  hover 链，这类"要自己判悬停"的元素用绘制期记录的矩形判断（`mt5KeepPointerBox`）。

## 测试习惯

- UI/图表改动用 `ui.Tester`，`testApp()` 打桩所有 HTTP 与图标；绝不联网。
- 真实点击一律 `click(t, tt, name)`（move+down+up 之间没有帧）；手工 Press/frames/Release 会被
  按下期间的元素换代吃掉。
- 新测试必须**反向验证一次**：把修复临时改回去，确认测试变红，再还原。
- `go test ./...` 里 `TestChartCanvasCrosshair` / `TestChartCanvasSyncedCells` /
  `TestRenderGradientQuads` 是 upstream 自带红，只有这三条红就算绿。

## MT5 线的画法（2026-12-12 重写后）

- 四种线（持仓 / 止损止盈 / 减仓·全平 / 挂单与画线挂单）**共用一份实现**：
  `work/mt5_lines.go`。各 painter 只往 `s.Lines` 追加，`mt5LineColumn()` 一次性
  `mt5LinePass` + `mt5Painted`。**pass 必须在最后一个往列里追加的 painter 之后**
  （画线挂单那一对在 `draw.go` 里追加）。
- 标签一律走 `mt5TagRow`：绝对定位 + `LivePose` 跟随 + `PassThrough` + `DrawOver` 记盒子。
  要直接收 hover 的标签（订单、草稿、拖动中的幽灵行）只从列里取位置，外壳自己建。
- `s.Lines` 是**全 app 一份**，只有 MT5 bar 所在单元能清（`mt5ChartVisible()`）；
  别的单元清它 = 标签站到没有线的地方去（上一轮的 nil map panic 是同一类错）。
- 集合变了（`mt5PaintedShape`）要 `postBumpMT5Forced`：普通 bump 会被"指针在面板上"扣留，
  取消隐藏后标签就再也回不来。
- **列是"就近落位"，不是"一路往下"**：`mt5LinePass(lines, pane)` 里每个标签先站自己线上，
  撞了才 `mt5TagAside` 左右交替找最近的空行，**线在锚（第一个落位者）上方就先往上、
  下方就先往下、正在锚上按奇偶交替**（否则九条线挤一个价位会变成一根上百像素的塔，
  止损标签还会印到 pill 下面去）。出 pane 的位置不算候选；`mt5TagAside` 的循环不能用
  `len(taken)` 当上界（三行高的标签要跨三行）。容差：两顶差 ≥ 高度-1 即不冲突，
  所以测试断言要用 `>= mt5TagStep-1`（25），不是 26。
- **`s.HoverPill` 只由 `mt5UpdateHover` 写，而它是拿上一帧的盒子判指针**：
  一次"没找到盒子"的读（build 与 paint 之间盒子被 `mt5DropPointerBoxes` 删掉）**不能**
  当成指针离开——只有指针站在 `mt5PillBox()` 外面、或 `a.ptrIn == false` 才清；
  而且留着的这一路也要 `changed = true` 让列重建（否则守卫压掉重建 → 盒子永不再画 → 死锁，
  见 `TestMT5PillIsNotShutByAReadThatFoundNothing`）。`a.ptrIn` 不可靠判 pill：
  pill 的按钮自己会吃掉指针，那种情况要用 `mt5PointerOnBox()`（不看 ptrIn）。
- `ui.Tester` 复现不了 pill 悬停抖动：悬停时 bump 被扣留，`zzBuilds == 0`，
  左右扫 240px 都稳。这类"真机才抖"的问题靠**改判据**（宁可留、不可误清）而不是复现。

## 行尾：`work/*.go` 必须 LF

- `.gitattributes` 是 `* text=auto eol=lf`，但工作区里被写入 CRLF 的情况反复出现
  （Edit 工具与脚本都会）。`mt5_close_test.go` 那种"读源码找 `\n}\n`"的测试会因此假红，
  报 `does not end`，看起来像函数被改坏了。
- 判定用 python：`b'\r\n' in open(f,'rb').read()`。
  **`grep -c $'\r$'` 在这里数是 0，MSYS 的文本模式把 CR 吃掉了，会骗人。**
