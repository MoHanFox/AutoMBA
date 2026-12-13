# AutoMBA 10 组无控制流 MBA 混淆 · 化简结果与等价性

## 验证方法

1. 样本全部是无控制流的直筒代码（只有赋值与 `*a1 += ...` 写入），32 位。
2. 化简走真实用户路径：`automba-cli -cli -w 32`，模式分别为 `normal` / `deep+cse` / `refs+cse`（keep 全部输出变量）/ `refs+cse+dead`，并额外跑 `z3` 形式化证明。
3. **等价性不靠引擎自证**：原始片段与每个化简结果都用 gcc 编译成独立程序，2000 组确定性随机输入，对全部输出变量与 4 个内存槽做 FNV 哈希比对；哈希一致才算等价。

| # | 混淆类型 | 模式 | gcc 差分(2000 组) | 化简 | 规范化字节 | 引擎验证 |
|---|---|---|---|---|---|---|
| S1 | classic or/and -> add/xor | normal | 等价 | 变短 | 50→34 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S1 | classic or/and -> add/xor | deep+cse | 等价 | 变短 | 50→34 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S1 | classic or/and -> add/xor | refs+cse | 等价 | 变短 | 50→34 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S1 | classic or/and -> add/xor | refs+cse+dead | 等价 | 变短 | 50→34 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S1 | classic or/and -> add/xor | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S2 | masked byte mix + negate | normal | 等价 | 变短 | 79→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S2 | masked byte mix + negate | deep+cse | 等价 | 变短 | 79→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S2 | masked byte mix + negate | refs+cse | 等价 | 变短 | 79→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S2 | masked byte mix + negate | refs+cse+dead | 等价 | 变短 | 79→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S2 | masked byte mix + negate | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S3 | subtract via xor/and | normal | 等价 | 变短 | 45→32 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S3 | subtract via xor/and | deep+cse | 等价 | 变短 | 45→24 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S3 | subtract via xor/and | refs+cse | 等价 | 变短 | 45→32 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S3 | subtract via xor/and | refs+cse+dead | 等价 | 变短 | 45→32 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S3 | subtract via xor/and | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S4 | duplicate subexpression (CSE) | normal | 等价 | 变短 | 43→23 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S4 | duplicate subexpression (CSE) | deep+cse | 等价 | 变短 | 43→19 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S4 | duplicate subexpression (CSE) | refs+cse | 等价 | 变短 | 43→23 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S4 | duplicate subexpression (CSE) | refs+cse+dead | 等价 | 变短 | 43→23 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S4 | duplicate subexpression (CSE) | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S5 | shift/multiply + zero term | normal | 等价 | 变短 | 51→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S5 | shift/multiply + zero term | deep+cse | 等价 | 变短 | 51→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S5 | shift/multiply + zero term | refs+cse | 等价 | 变短 | 51→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S5 | shift/multiply + zero term | refs+cse+dead | 等价 | 变短 | 51→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S5 | shift/multiply + zero term | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S6 | nested bitwise identity | normal | 等价 | 变短 | 40→21 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S6 | nested bitwise identity | deep+cse | 等价 | 变短 | 40→21 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S6 | nested bitwise identity | refs+cse | 等价 | 变短 | 40→21 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S6 | nested bitwise identity | refs+cse+dead | 等价 | 变短 | 40→21 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S6 | nested bitwise identity | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S7 | constant-pool mix | normal | 等价 | 变短 | 91→45 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S7 | constant-pool mix | deep+cse | 等价 | 变短 | 91→42 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S7 | constant-pool mix | refs+cse | 等价 | 变短 | 91→45 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S7 | constant-pool mix | refs+cse+dead | 等价 | 变短 | 91→45 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S7 | constant-pool mix | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S8 | signed arithmetic | normal | 等价 | 变短 | 43→35 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S8 | signed arithmetic | deep+cse | 等价 | 变短 | 43→35 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S8 | signed arithmetic | refs+cse | 等价 | 变短 | 43→35 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S8 | signed arithmetic | refs+cse+dead | 等价 | 变短 | 43→35 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S8 | signed arithmetic | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S9 | comparison/logical mix | normal | 等价 | 变短 | 42→19 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S9 | comparison/logical mix | deep+cse | 等价 | 变短 | 42→15 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S9 | comparison/logical mix | refs+cse | 等价 | 变短 | 42→19 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S9 | comparison/logical mix | refs+cse+dead | 等价 | 变短 | 42→19 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S9 | comparison/logical mix | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |
| S10 | dead temps + zero identity | normal | 等价 | 变短 | 60→40 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S10 | dead temps + zero identity | deep+cse | 等价 | 变短 | 60→31 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S10 | dead temps + zero identity | refs+cse | 等价 | 变短 | 60→40 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S10 | dead temps + zero identity | refs+cse+dead | 等价 | 变短 | 60→40 | passed (256 cases) 已通过 256 组确定性抽样差分校验 |
| S10 | dead temps + zero identity | z3(deep+cse) | — | - | - | passed (1 cases) Z3 proved equivalence |

## S1 — classic or/and -> add/xor

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x | y) + (x & y);
v5 = (x | y) - (x & y);
v6 = v4 ^ v5;
*a1 += v4 + v5;
```


> 混合 MBA 识别生效：`(x|y)+(x&y)` → `x + y`，`(x|y)-(x&y)` → `x ^ y`；`v6 = v4 ^ v5` 保持变量形式（normal 不跨语句）。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = x ^ y;
v6 = v4 ^ v5;
*a1 += v4 + v5;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = x ^ y;
v6 = v4 ^ v5;
*a1 += v4 + v5;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = x ^ y;
v6 = v4 ^ v5;
*a1 += v4 + v5;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = x ^ y;
v6 = v4 ^ v5;
*a1 += v4 + v5;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = x + y;
v5 = x ^ y;
v6 = v4 ^ v5;
*a1 += v4 + v5;
```

## S2 — masked byte mix + negate

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x & 0x0F0F0F0F | ~x & 0xF0F0F0F0) + (x & 0xF0F0F0F0) - (x & 0xF0F0F0F0);
v5 = ~v4 + 1;
v6 = v5 + x;
```


> 掩码混合归约成 `x ^ 0xF0F0F0F0`，`~v4 + 1` 折叠成 `-v4`。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0xF0F0F0F0;
v5 = -v4;
v6 = v5 + x;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0xF0F0F0F0;
v5 = -v4;
v6 = v5 + x;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0xF0F0F0F0;
v5 = -v4;
v6 = v5 + x;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0xF0F0F0F0;
v5 = -v4;
v6 = v5 + x;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = x ^ 0xF0F0F0F0;
v5 = -v4;
v6 = v5 + x;
```

## S3 — subtract via xor/and

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x ^ y) - 2 * (~x & y);
v5 = (x - y) - v4;
v6 = v4 + y;
*a2 = v5;
```


> `(x^y) - 2*(~x&y)` → `x - y`；deep 传播后 `v5` 归 0、`v6` 归 `x`。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x - y;
v5 = x - y - v4;
v6 = v4 + y;
*a2 = v5;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x - y;
v5 = 0;
v6 = x;
*a2 = v5;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x - y;
v5 = x - y - v4;
v6 = v4 + y;
*a2 = v5;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x - y;
v5 = x - y - v4;
v6 = v4 + y;
*a2 = v5;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = x - y;
v5 = 0;
v6 = x;
*a2 = v5;
```

## S4 — duplicate subexpression (CSE)

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x + y) - 2 * (x & y);
v5 = (x + y) - 2 * (x & y);
v6 = v4 ^ v5;
```


> 三项恒等式 `a + b - 2*(a&b) == a ^ b` 生效；deep 进一步把 `v6` 归 0。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ y;
v5 = x ^ y;
v6 = v4 ^ v5;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ y;
v5 = x ^ y;
v6 = 0;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ y;
v5 = x ^ y;
v6 = v4 ^ v5;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ y;
v5 = x ^ y;
v6 = v4 ^ v5;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = x ^ y;
v5 = x ^ y;
v6 = 0;
```

## S5 — shift/multiply + zero term

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x << 3) + (x << 1);
v5 = (y << 2) - (y << 2);
v6 = v4 ^ v5;
*a1 += v4;
```


> 移位合并：`(x<<3)+(x<<1)` → `0xA * x`（即 `x*10`）；`(y<<2)-(y<<2)` → 0。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 0xA * x;
v5 = 0;
v6 = v4 ^ v5;
*a1 += v4;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 0xA * x;
v5 = 0;
v6 = v4 ^ v5;
*a1 += v4;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 0xA * x;
v5 = 0;
v6 = v4 ^ v5;
*a1 += v4;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 0xA * x;
v5 = 0;
v6 = v4 ^ v5;
*a1 += v4;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = 0xA * x;
v5 = 0;
v6 = v4 ^ v5;
*a1 += v4;
```

## S6 — nested bitwise identity

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x | y) - (~x & y);
v5 = (x & y) + (x ^ y);
v6 = v4 ^ v5;
```


> `(x|y)-(~x&y)` → `x`，`(x&y)+(x^y)` → `x | y`。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x;
v5 = x | y;
v6 = v4 ^ v5;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x;
v5 = x | y;
v6 = v4 ^ v5;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x;
v5 = x | y;
v6 = v4 ^ v5;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x;
v5 = x | y;
v6 = v4 ^ v5;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = x;
v5 = x | y;
v6 = v4 ^ v5;
```

## S7 — constant-pool mix

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = ((x ^ 0x79D0A2C0) & ~x) | (x & 0x862F5D3F);
v5 = ~(v4 & 0x862F5D3F) | v4 & 0x79D0A2C0;
v6 = (v4 ^ v5) + (v4 & v5);
```


> 位运算恒等式识别（`((x^c)&~x)|(x&m)` → `x^c`）；deep 把 `(v4^v5)+(v4&v5)` 归约到 `-1`。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0x79D0A2C0;
v5 = ~(v4 & 0x862F5D3F);
v6 = v4 | v5;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0x79D0A2C0;
v5 = ~(v4 & 0x862F5D3F);
v6 = -1;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0x79D0A2C0;
v5 = ~(v4 & 0x862F5D3F);
v6 = v4 | v5;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x ^ 0x79D0A2C0;
v5 = ~(v4 & 0x862F5D3F);
v6 = v4 | v5;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = x ^ 0x79D0A2C0;
v5 = ~(v4 & 0x862F5D3F);
v6 = -1;
```

## S8 — signed arithmetic

**原始（32 位 signed，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = -1 >> 1;
v5 = (x >> 1) + (x >> 1);
v6 = v4 ^ v5;
*a1 += v6;
```


> signed 语义正确：`-1 >> 1` → `-1`，`(x>>1)+(x>>1)` → `2 * (x>>1)`。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = -1;
v5 = 2 * (x >> 1);
v6 = v4 ^ v5;
*a1 += v6;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = -1;
v5 = 2 * (x >> 1);
v6 = v4 ^ v5;
*a1 += v6;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = -1;
v5 = 2 * (x >> 1);
v6 = v4 ^ v5;
*a1 += v6;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = -1;
v5 = 2 * (x >> 1);
v6 = v4 ^ v5;
*a1 += v6;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = -1;
v5 = 2 * (x >> 1);
v6 = v4 ^ v5;
*a1 += v6;
```

## S9 — comparison/logical mix

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x == y) | (x != y);
v5 = (x < y) ^ (y <= x);
v6 = v4 & v5;
```


> 谓词互补建模：`(x==y)|(x!=y)` → 1，`(x<y)^(y<=x)` → 1，deep 后 `v6` 也是 1。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 1;
v5 = 1;
v6 = v4 & v5;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 1;
v5 = 1;
v6 = 1;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 1;
v5 = 1;
v6 = v4 & v5;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = 1;
v5 = 1;
v6 = v4 & v5;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = 1;
v5 = 1;
v6 = 1;
```

## S10 — dead temps + zero identity

**原始（32 位 unsigned，输出契约：v4, v5, v6 + 4 个内存槽）**

```c
v4 = (x & y) + (x | y);
v5 = v4 - (x + y);
v6 = (x ^ y) ^ (x ^ y);
*a1 += v4;
*a2 = v5 ^ v6;
```


> `(x&y)+(x|y)` → `x + y`，`v6` 归 0，`v5` 保持 `v4 - x - y` 形式。

- **normal**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = v4 - x - y;
v6 = 0;
*a1 += v4;
*a2 = v5 ^ v6;
```

- **deep+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = 0;
v6 = 0;
*a1 += v4;
*a2 = 0;
```

- **refs+cse**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = v4 - x - y;
v6 = 0;
*a1 += v4;
*a2 = v5 ^ v6;
```

- **refs+cse+dead**：gcc 差分 `等价`；化简 `变短`；引擎 `passed (256 cases) 已通过 256 组确定性抽样差分校验`

```c
v4 = x + y;
v5 = v4 - x - y;
v6 = 0;
*a1 += v4;
*a2 = v5 ^ v6;
```

- **z3(deep+cse)**：gcc 差分 `—`；化简 `-`；引擎 `passed (1 cases) Z3 proved equivalence`

```c
v4 = x + y;
v5 = 0;
v6 = 0;
*a1 += v4;
*a2 = 0;
```
