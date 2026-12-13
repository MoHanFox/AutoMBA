# AutoMBA

[English](README.md) | **简体中文**

**版本 1.1.0** · [下载 Windows x64](https://github.com/MoHanFox/AutoMBA/releases/tag/v1.1.0)

一个用 Go + WebView2 编写的桌面版 MBA（Mixed Boolean-Arithmetic，混合布尔算术）反混淆器。

左侧粘贴反编译风格的 C 代码或 MBA 表达式，右侧得到化简结果。算法参考 GAMBA 的线性 MBA 分解和位级化简，但针对反编译代码片段做了适配。

![AutoMBA 设置](docs/screenshot.png)

## 功能

- 深色双栏 IDE 界面，CLion/Darcula 风格 C 语法高亮。
- MBA 化简：算术恒等式、项合并、精确位级 ANF、位切片真值表和少量变量的最优布尔公式。
- 化简模式：普通、再次化简、跨语句数据流深层化简。
- 根变量合并：在输入面板的根变量图标中设置 `a1;a2;a3`，把局部标量定义合并到写入这些根变量的语句。
- 保持副作用：保留调用/内存读取临时变量，避免激进内联改变求值顺序。
- 非纯函数标注：在函数图标中列出不允许内联的调用，例如 `sub_140006120;sub_140006140`。
- 点击标注：在输入区点击真实变量或函数调用，可直接勾选“保持为根变量”或“标记为非纯函数”；点击的 token 会高亮。
- 自动简化：停止输入后自动执行化简。
- 死代码删除：删除之后不再使用的纯标量赋值。
- 跨语句 CSE：把稳定且重复出现的纯子表达式提取为临时变量。
- 有符号算术：算术右移、负数除法/取模、比较运算使用显式有符号语义。
- 完整 C 表达式：`?:`、比较/逻辑运算、复杂 cast、成员访问、数组下标、指针算术。
- 等价性检查：`None`、`Sampled` 抽样差分、`Z3 / SMT` 形式化证明。
- Diff、警告面板、化简步骤：结果标题旁的图标可查看行级差异、警告/验证状态和逐语句前后变化。
- 设置持久化到程序目录的 `config.json`。

## 环境要求

- Windows 10/11 + WebView2 Runtime。
- Go 1.24 或更新版本。
- CGO 构建需要 MinGW-w64 GCC（测试使用 GCC 16.2.0）。
- Z3 模式需要以下任意一种：
  - `PATH` 中的 `z3` / `z3.exe`
  - `Z3_EXE` 指向 Z3 可执行文件
  - 程序目录下的 `z3.exe`
  - Python 的 `z3-solver` 模块（支持 `py -3.15`、`py -3.14`、`py -3.13`、`py -3`、`python`）

## 构建

```powershell
.\build.bat
```

生成：

- `AutoMBA.exe`：GUI 构建（`-H=windowsgui`）
- `automba-cli.exe`：命令行构建

手动构建：

```powershell
go build -trimpath -ldflags "-s -w -H=windowsgui" -o AutoMBA.exe .
go build -trimpath -ldflags "-s -w" -o automba-cli.exe .
```

如果 Go 模块代理不可达：

```powershell
$env:GOPROXY = "https://goproxy.cn,direct"
```

## 使用

### GUI

1. 在 **C / MBA Input** 中粘贴 C 代码或 MBA 表达式。
2. 点击 **Simplify**，或 **Simplify Again** 迭代化简。
3. 使用输入标题旁的根变量和函数图标设置根变量与非纯函数；也可以直接点击输入中的变量/函数调用。
4. 点击齿轮设置位宽、语言、等价性检查和其他分析选项。

结果标题旁有三个工具：

- **Steps**：逐语句的 `before → after` 和原因。
- **Diff**：原始代码与化简结果的左右对照。
- **Warnings**：验证状态和化简警告，在结果面板内部显示。

### CLI

```powershell
Get-Content examples\sample.c -Raw | .\automba-cli.exe -cli -w 32 -keep "a1;a2;a3"
```

| 参数 | 含义 |
| --- | --- |
| `-cli` | 从 stdin 读取 C，输出结果后退出 |
| `-w 32` | 位宽：8 / 16 / 32 / 64 |
| `-deep` | 数据流深层化简 |
| `-keep "a1;a2;a3"` | 根变量合并 |
| `-verify-mode none\|sampled\|z3` | 等价性检查模式 |
| `-z3 "C:\Python313"` | Z3 可执行文件、Python 根目录或 Z3 目录 |
| `-verify` | 已弃用，等价于 `-verify-mode sampled` |
| `-preserve` | 保留调用/读取临时变量 |
| `-dead` | 删除死代码 |
| `-cse` | 跨语句公共子表达式消除 |
| `-extended` | 化简三元/比较/逻辑表达式（默认 true） |
| `-signed` | 右移/除法/取模/比较使用有符号语义（默认 true） |
| `-impure "sub_...;sub_..."` | 不允许内联的调用 |

## 配置

`config.json` 位于 `AutoMBA.exe` 同目录：

```json
{
  "width": 32,
  "language": "en",
  "verifyMode": "none",
  "preserveSideEffects": false,
  "autoSimplify": false,
  "deadCode": false,
  "extendedC": true,
  "signed": true,
  "cse": false
}
```

根变量和非纯函数列表只在当前会话内有效，**不会写入** `config.json`。空的 `z3Path` 也不会写入。

- `width`：位宽。
- `language`：`en` 或 `zh`。
- `verifyMode`：`none`、`sampled` 或 `z3`。
- `z3Path`：可选的 Z3 可执行文件、Python 根目录或 Z3 目录。
- `preserveSideEffects`：保留调用/读取临时变量。
- `autoSimplify`：自动简化。
- `deadCode`：死代码删除。
- `extendedC`：完整 C 表达式化简。
- `signed`：有符号算术。
- `cse`：跨语句 CSE。

## 语义与限制

### 有符号算术

位运算和 `+`、`-`、`*` 使用二补码语义。有符号模式额外影响：

- `>>`：算术右移。
- `/`、`%`：负数按 C 的向零截断。
- `<`、`<=`、`>`、`>=`：有符号比较。

关闭后使用无符号语义。

### 完整 C 表达式

支持 `?:`、比较/逻辑运算、cast、成员访问、数组下标和指针算术。无法处理的构造会保留为原子，而不是丢弃。

### 根变量合并与副作用

默认情况下调用和内存读取可能被内联或复制，适合代数分析，但不保证原程序的求值顺序/次数。开启“保持副作用”后，会保留调用/读取临时变量；列在非纯函数列表中的调用永远不会被内联，对应语句原样保留——否则 `f(x) ^ f(x)` 这类表达式会把两次调用一起消掉，内联又会复制调用。

被折叠的临时变量如果之后失效、而后续语句仍读取它，会原样重新输出（例如 `t = x + 1; x = 4; y = t;`）。合并不会产生片段中并不存在的变量读取：无法安全内联时就保留原始赋值。

Deep / 合并模式的回退（未给根变量、或存在控制流）只降低优化能力，不会再丢掉 `Signed`、`Extended C`：`y = 0xFFFFFFFF >> 1;` 在任何模式下都是 `y = -1;`。

### 混合 MBA 恒等式

加法链化简现在识别反编译器最常见的混合 MBA。每条规则都是 Z/(2^位宽) 上的恒等式，无符号/有符号一致成立：

| 模式 | 结果 |
|---|---|
| `(a\|b) + (a&b)` | `a + b` |
| `(a\|b) - (a&b)` | `a ^ b` |
| `(a&b) + (a^b)` | `a \| b` |
| `(a\|b) - (~a&b)` | `a` |
| `(a^b) + 2*(a&b)` | `a + b` |
| `(a^b) - 2*(~a&b)` | `a - b` |
| `a + b - 2*(a&b)` | `a ^ b` |
| `a + (~a&b)` | `a \| b` |

另外还会折叠：

- **移位**：`(x<<3) + (x<<1)` → `0xA * x`；单独出现的移位保留 `x << n` 写法。
- **按位取反**：`~x + 1` → `-x`（同时生成两种写法，取更短的那个；单独的 `~x` 仍是 `~x`）。
- **互补谓词**：`!=`、`<=`、`>=`、`>` 统一规范化为 `==`/`<` 加 `^ 1`；当位运算表达式的每个操作数都是 0/1 谓词时，按 `{0,1}` 域求值，所以 `(x==y) | (x!=y)` → `1`、`(x<=y) & (x>y)` → `0`。单独出现的比较保持原写法。

规则匹配的是"操作数结构相同的两项或三项加法链"，覆盖反编译器实际生成的形状；匹配不上就保持原样，不做猜测性改写。

### CSE 与死代码

- 死代码删除只删除纯标量赋值；调用和内存读取会保留。引用模式下根变量列表就是输出契约，指定要保留的变量不会被删除；如果某一步会删掉全部语句，则跳过该步并给出警告，而不是返回空结果。
- CSE 只处理出现至少两次、且稳定的纯子表达式。稳定性检查覆盖首次使用到末次使用的**每一条**语句（含首次使用所在语句本身）：临时变量在它之前求值，所以该语句对依赖变量的写入同样会让后续复用失效。生成的临时变量带合适位宽类型，例如 `int __cse1`。只有当提取能抵消声明开销时（`count * cost > cost + count + 4`）才会生成临时变量；被更大候选吞掉、最终没有任何引用的候选不会声明，因此该步骤不会让片段变长，也不会留下未使用的变量。

### 等价性检查

- **None**：不检查。
- **Sampled**：256 组确定性抽样差分执行。调用和内存读取建模为确定性外部值；这是强抽样检查，不是形式化证明。
  - 两个片段能读到的每个标量都按 `(样本序号, 名字)` 播种，因此“赋值前就被读取”的自由标量也会随样本变化；同一组样本里两个片段的初始输入完全一致。
  - 标量输出与内存写入同时参与比较。若化简结果不再定义某个名字，该名字无法比较，会明确列为“未比较”，而不是从比较范围里悄悄消失。
  - 若片段调用了非纯函数列表中的函数，抽样校验返回 `skipped`：确定性抽样无法建模副作用或返回值变化。
  - `unchanged` 表示两段文本相同，没有发生可验证的变换。
- **Z3 / SMT**：导出 QF_AUFBV SMT-LIB 并调用 Z3。调用、数组读取和指针解引用使用未解释函数；`if/else` 使用 `ite` 合并；成员访问（`s.x`、`p->x`）建模为符号内存单元；`switch` 的每个 case 以 `break` 结束时降低为条件分支。
- `while`、`for`、`do` 会展开固定次数，并报告为 **bounded**，不是完整证明。
- `goto`、`return`、`continue`、循环中的 `break`、`switch` fallthrough 仍会明确标记为 `skipped`。
- Z3 证明基于“调用是纯函数”的假设，不建模调用的副作用。

统计栏中的“化简”只统计内容确实发生变化的语句；仅格式整理（例如 `x+1` → `x + 1`）或“能解析”不算化简。

### 安装 Z3 与选择路径

程序不内置 Z3，需要任选一种安装方式：

```powershell
py -3.13 -m pip install z3-solver
```

然后在 **设置 → 等价性检查 → Z3 / SMT** 下会出现 **Z3 路径**：

- 点击文件夹图标：选择 Python 根目录（包含 `python.exe`）或 Z3 安装目录；
- 点击文件图标：直接选择 `z3.exe` 或 `python.exe`；
- 也可以手动输入路径。

支持的路径形式：

- `z3.exe` / `z3` 可执行文件；
- 包含 `z3.exe` 或 `bin/z3.exe` 的 Z3 安装目录；
- 已安装 `z3-solver`、且包含 `python.exe` 的 Python 根目录；
- Python 安装的 `bin` 或 `Scripts` 目录。

路径留空时，程序仍会尝试 `PATH`、`Z3_EXE`、程序目录下的 `z3.exe` 和 `PATH` 中的 Python。选择的路径会保存为 `z3Path`；空路径不会写入配置文件。

CLI 示例：

```powershell
Get-Content examples\sample.c -Raw |
  .\automba-cli.exe -cli -w 32 -keep "a1;a2;a3" -verify-mode z3 -z3 "C:\Python313"
```

### 函数未知时“等价”到底意味着什么

对于 `sub_theFuncYouAdd(x)` 这类调用，Z3 不知道函数体，因此把它声明为**未解释函数（UF）**：

- 同一个函数、相同参数返回相同结果；
- 不同参数可以返回任意结果；
- 结果不依赖全局变量、内存、别名或隐藏状态；
- 调用没有需要保留的副作用。

所以证明是**有条件的**：它证明的是“对所有纯的、确定性的函数实现都等价”，而不是证明原始二进制中的函数真的满足这些假设。如果函数读写全局变量、修改内存、依赖别名或具有非确定性，证明可能失效。应使用非纯函数列表和“保持副作用”，并在需要真实二进制语义时使用二进制级符号执行或差分测试。

循环也只是有界展开：`while`/`for`/`do` 展开固定次数，`bounded` 结果只覆盖该次数内的执行。任意循环/goto 的等价性一般不可判定，需要循环不变式或 CFG 分析。

## 项目结构

```text
main.go                 WebView 入口、绑定、CLI
config.go               config.json 持久化
internal/mba/           lexer、parser、化简、验证
  refs.go               根变量合并与非纯函数
  deep.go               跨语句传播
  process.go            语句处理
  postpass.go           DCE 与 CSE
  verify_code.go        抽样差分验证
  smt.go                Z3/SMT-LIB 导出与调用
  smt_flow.go           if/else、成员访问的 Z3 前端
  analysis.go           定义来源与步骤
web/index.html          UI、i18n、语法高亮
docs/                   截图
examples/               示例输入
```

## 测试

```powershell
go test ./...
```

Z3 测试会在没有 Z3 后端时自动跳过。

## 许可证

[MIT](LICENSE) © 2026 MoHanFox
